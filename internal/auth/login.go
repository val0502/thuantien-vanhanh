package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// ErrLocked: đăng nhập tạm khóa vì sai quá nhiều lần (FR-031). Lời báo giống nhau dù tên đăng nhập có
// hay không có.
var ErrLocked = errors.New("Đăng nhập tạm khóa, thử lại sau 15 phút")

// Giới hạn đăng nhập sai (FR-031).
const (
	UserMaxFails = 5  // lần sai liên tiếp của một tên đăng nhập
	IPMaxFails   = 20 // lần sai của một địa chỉ mạng
	FailWindow   = 15 * time.Minute
	LockFor      = 15 * time.Minute
)

// Kết quả ghi trong login_events.
const (
	ResultOK          = "ok"
	ResultBadPassword = "bad_password"
	ResultLockedUser  = "locked_user"
	ResultLockedIP    = "locked_ip"
)

// maxLogged: tên đăng nhập, địa chỉ ghi vào nhật ký tối đa chừng này ký tự.
const maxLogged = 64

func clip(s string) string {
	if r := []rune(s); len(r) > maxLogged {
		return string(r[:maxLogged])
	}
	return s
}

// Login là đường đăng nhập duy nhất: kiểm khóa tạm, kiểm mật khẩu, ghi nhật ký đăng nhập, tạo phiên.
// Trả tài khoản và token phiên. Không bao giờ ghi mật khẩu. Chạy trong một giao dịch giữ khóa theo
// tên đăng nhập và theo địa chỉ, để nhiều yêu cầu cùng lúc không vượt giới hạn (tiêu chí 6.1).
func Login(ctx context.Context, c db.Conn, username, password, ip string, now time.Time) (*User, string, error) {
	var (
		u      *User
		token  string
		result error
	)
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		u, token, result = login(ctx, tx, username, password, ip, now)
		if result != nil && !errors.Is(result, ErrBadLogin) && !errors.Is(result, ErrLocked) {
			return result
		}
		return nil // lần sai, lần bị chặn vẫn ghi nhật ký
	})
	if err != nil {
		return nil, "", err
	}
	return u, token, result
}

func login(ctx context.Context, c db.Conn, username, password, ip string, now time.Time) (*User, string, error) {
	name := clip(strings.ToLower(strings.TrimSpace(username)))
	ip = clip(ip)
	// Khóa theo thứ tự cố định (tên rồi địa chỉ) để hai yêu cầu không chờ nhau mãi.
	if _, err := c.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('login-user:' || $1, 0)),
		pg_advisory_xact_lock(hashtextextended('login-ip:' || $2, 0))`, name, ip); err != nil {
		return nil, "", err
	}
	userLock, err := lockedUntil(ctx, c, `SELECT at, result FROM login_events WHERE username = $1 AND at > $2 AND at <= $3
		AND result IN ('ok', 'bad_password') ORDER BY at, id`,
		name, now, UserMaxFails, true)
	if err != nil {
		return nil, "", err
	}
	ipLock, err := lockedUntil(ctx, c, `SELECT at, result FROM login_events WHERE ip = $1 AND at > $2 AND at <= $3
		AND result = 'bad_password' ORDER BY at, id`,
		ip, now, IPMaxFails, false)
	if err != nil {
		return nil, "", err
	}
	var uid *int64
	if id, ok, err := userID(ctx, c, name); err != nil {
		return nil, "", err
	} else if ok {
		uid = &id
	}
	switch {
	case userLock.After(now):
		return nil, "", record(ctx, c, now, name, uid, ip, ResultLockedUser, ErrLocked)
	case ipLock.After(now):
		return nil, "", record(ctx, c, now, name, uid, ip, ResultLockedIP, ErrLocked)
	}
	u, err := Authenticate(ctx, c, username, password)
	if errors.Is(err, ErrBadLogin) {
		return nil, "", record(ctx, c, now, name, uid, ip, ResultBadPassword, ErrBadLogin)
	}
	if err != nil {
		return nil, "", err
	}
	if err := record(ctx, c, now, name, &u.ID, ip, ResultOK, nil); err != nil {
		return nil, "", err
	}
	token, err := NewSession(ctx, c, u.ID, now)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func record(ctx context.Context, c db.Conn, at time.Time, name string, uid *int64, ip, result string, ret error) error {
	if _, err := c.Exec(ctx, `INSERT INTO login_events (at, username, user_id, ip, result) VALUES ($1, $2, $3, $4, $5)`,
		at, name, uid, ip, result); err != nil {
		return err
	}
	return ret
}

func userID(ctx context.Context, c db.Conn, name string) (int64, bool, error) {
	var id int64
	err := c.QueryRow(ctx, `SELECT id FROM users WHERE lower(username) = $1`, name).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return id, true, nil
}

// lockedUntil đọc các lần đăng nhập gần đây (khóa tạm chỉ có thể bắt đầu trong FailWindow + LockFor
// vừa qua) và trả lúc hết khóa: max lần sai liên tiếp trong FailWindow, khóa LockFor tính từ lần sai
// thứ max. Lần bị chặn không tính là lần sai. resetOnOK: lần đúng làm đếm lại từ 0 (theo tên đăng nhập).
func lockedUntil(ctx context.Context, c db.Conn, sql, key string, now time.Time, max int, resetOnOK bool) (time.Time, error) {
	rows, err := c.Query(ctx, sql, key, now.Add(-FailWindow-LockFor), now)
	if err != nil {
		return time.Time{}, err
	}
	defer rows.Close()
	var fails []time.Time
	var until time.Time
	for rows.Next() {
		var at time.Time
		var result string
		if err := rows.Scan(&at, &result); err != nil {
			return time.Time{}, err
		}
		switch result {
		case ResultOK:
			if resetOnOK {
				fails = fails[:0]
			}
		case ResultBadPassword:
			if at.Before(until) {
				continue // đang khóa thì không có lần sai mới (phòng hờ)
			}
			fails = append(fails, at)
			for len(fails) > 0 && at.Sub(fails[0]) > FailWindow {
				fails = fails[1:]
			}
			if len(fails) >= max {
				until = at.Add(LockFor)
				fails = fails[:0]
			}
		}
	}
	return until, rows.Err()
}

// LoginEvent là một dòng nhật ký đăng nhập.
type LoginEvent struct {
	At       time.Time
	Username string
	UserID   *int64
	IP       string
	Result   string
}

// LoginEvents trả limit dòng nhật ký đăng nhập mới nhất.
func LoginEvents(ctx context.Context, c db.Conn, limit int) ([]LoginEvent, error) {
	rows, err := c.Query(ctx, `SELECT at, username, user_id, ip, result FROM login_events ORDER BY at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LoginEvent
	for rows.Next() {
		var e LoginEvent
		if err := rows.Scan(&e.At, &e.Username, &e.UserID, &e.IP, &e.Result); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
