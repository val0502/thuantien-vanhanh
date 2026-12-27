package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// ErrLocked: đăng nhập tạm khóa vì sai quá nhiều lần (FR-031). Lời báo chung chung, không nói khóa vì
// đâu, bao lâu; giống nhau dù tên đăng nhập có hay không có.
var ErrLocked = errors.New("Đăng nhập tạm khóa, thử lại sau.")

// Giới hạn đăng nhập sai (FR-031, sửa 13/12/2026).
const (
	UserMaxFails = 5 // lớp 1: lần sai liên tiếp của một cặp tên đăng nhập + địa chỉ mạng
	FailWindow   = 15 * time.Minute
	LockFor      = 15 * time.Minute

	AccountMaxFails = 10 // lớp 2: lần sai của một tên đăng nhập, mọi địa chỉ cộng lại
	AccountWindow   = time.Hour
	AccountLockFor  = time.Hour // chặn máy lạ; máy quen vẫn vào

	TrustedFor = 365 * 24 * time.Hour // máy quen tính từ lần đăng nhập đúng gần nhất
)

// Kết quả ghi trong login_events.
const (
	ResultOK            = "ok"
	ResultBadPassword   = "bad_password"
	ResultLockedUser    = "locked_user"    // cặp tên + địa chỉ đang khóa
	ResultLockedAccount = "locked_account" // máy lạ bị chặn vì tài khoản đang bị dò
	ResultLockedIP      = "locked_ip"      // không dùng nữa (khóa theo địa chỉ bỏ 13/12/2026); còn trong dòng cũ
)

// maxLogged: tên đăng nhập, địa chỉ ghi vào nhật ký tối đa chừng này ký tự.
const maxLogged = 64

// clean thay ký tự NUL và byte UTF-8 hỏng (cơ sở dữ liệu không nhận) bằng "�".
func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD")
}

func clip(s string) string {
	if r := []rune(s); len(r) > maxLogged {
		return string(r[:maxLogged])
	}
	return s
}

// Attempt là một lần đăng nhập. Device là mã máy trong cookie của trình duyệt (rỗng: không có).
type Attempt struct {
	Username, Password, IP, Device string
	At                             time.Time
}

// NewDeviceID tạo mã máy mới cho trình duyệt chưa có (32 byte ngẫu nhiên).
func NewDeviceID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ValidDeviceID: mã máy đúng dạng NewDeviceID tạo.
func ValidDeviceID(id string) bool {
	b, err := base64.RawURLEncoding.DecodeString(id)
	return err == nil && len(b) == 32
}

// Login là đường đăng nhập duy nhất: kiểm khóa tạm, kiểm mật khẩu, ghi nhật ký đăng nhập, nhớ máy
// quen, tạo phiên. Trả tài khoản và token phiên. Không bao giờ ghi mật khẩu. Chạy trong một giao dịch
// giữ khóa theo tên đăng nhập, để nhiều yêu cầu cùng lúc không vượt giới hạn.
func Login(ctx context.Context, c db.Conn, a Attempt) (*User, string, error) {
	var (
		u      *User
		token  string
		result error
	)
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		u, token, result = login(ctx, tx, a)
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

func login(ctx context.Context, c db.Conn, a Attempt) (*User, string, error) {
	a.Username, a.IP = clean(a.Username), clean(a.IP)
	ip, now := clip(a.IP), a.At
	// Viết thường bằng lower() của cơ sở dữ liệu, đúng như lúc tra tài khoản, để mọi cách gõ một tên
	// rơi vào cùng một bộ đếm.
	var name string
	if err := c.QueryRow(ctx, `SELECT lower($1)`, clip(strings.TrimSpace(a.Username))).Scan(&name); err != nil {
		return nil, "", err
	}
	// Cả hai lớp khóa đều theo tên đăng nhập: một khóa tranh chấp theo tên là đủ. Khóa này có hiệu lực
	// trên cả cơ sở dữ liệu, nên tính theo schema đang dùng (mỗi gói test một schema riêng).
	if _, err := c.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(coalesce(current_schema(), '') || ':login-user:' || $1, 0))`, name); err != nil {
		return nil, "", err
	}
	pairLock, err := lockedUntil(ctx, c, `SELECT at, result FROM login_events
		WHERE username = $1 AND ip = $2 AND at > $3 AND at <= $4 AND result IN ('ok', 'bad_password') ORDER BY at, id`,
		[]any{name, ip}, now, UserMaxFails, FailWindow, LockFor, true)
	if err != nil {
		return nil, "", err
	}
	accountLock, err := lockedUntil(ctx, c, `SELECT at, result FROM login_events
		WHERE username = $1 AND at > $2 AND at <= $3 AND result = 'bad_password' ORDER BY at, id`,
		[]any{name}, now, AccountMaxFails, AccountWindow, AccountLockFor, false)
	if err != nil {
		return nil, "", err
	}
	var uid *int64
	if id, ok, err := userID(ctx, c, name); err != nil {
		return nil, "", err
	} else if ok {
		uid = &id
	}
	if pairLock.After(now) {
		return nil, "", record(ctx, c, now, name, uid, ip, ResultLockedUser, ErrLocked)
	}
	if accountLock.After(now) {
		trusted, err := isTrusted(ctx, c, a.Device, uid, now)
		if err != nil {
			return nil, "", err
		}
		if !trusted {
			return nil, "", record(ctx, c, now, name, uid, ip, ResultLockedAccount, ErrLocked)
		}
	}
	u, err := Authenticate(ctx, c, a.Username, a.Password)
	if errors.Is(err, ErrBadLogin) {
		return nil, "", record(ctx, c, now, name, uid, ip, ResultBadPassword, ErrBadLogin)
	}
	if err != nil {
		return nil, "", err
	}
	if err := record(ctx, c, now, name, &u.ID, ip, ResultOK, nil); err != nil {
		return nil, "", err
	}
	if _, err := c.Exec(ctx, `UPDATE users SET last_login_at = $2 WHERE id = $1`, u.ID, now); err != nil {
		return nil, "", err
	}
	if a.Device != "" {
		if _, err := c.Exec(ctx, `INSERT INTO trusted_devices (device_hash, user_id, created_at, expires_at)
			VALUES ($1, $2, $3, $4) ON CONFLICT (device_hash, user_id) DO UPDATE SET expires_at = EXCLUDED.expires_at`,
			hashToken(a.Device), u.ID, now, now.Add(TrustedFor)); err != nil {
			return nil, "", err
		}
	}
	token, err := NewSession(ctx, c, u.ID, now)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

// isTrusted: máy (mã máy device) là máy quen của tài khoản uid lúc now.
func isTrusted(ctx context.Context, c db.Conn, device string, uid *int64, now time.Time) (bool, error) {
	if device == "" || uid == nil {
		return false, nil
	}
	var ok bool
	err := c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM trusted_devices WHERE device_hash = $1 AND user_id = $2 AND expires_at > $3)`,
		hashToken(device), *uid, now).Scan(&ok)
	return ok, err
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

// lockedUntil đọc các lần đăng nhập gần đây (khóa chỉ có thể bắt đầu trong window + lockFor vừa qua)
// và trả lúc hết khóa: max lần sai trong window, khóa lockFor tính từ lần sai thứ max. Lần bị chặn
// không tính là lần sai. resetOnOK: lần đúng làm đếm lại từ 0. sql nhận keys rồi tới (từ, tới).
func lockedUntil(ctx context.Context, c db.Conn, sql string, keys []any, now time.Time, max int,
	window, lockFor time.Duration, resetOnOK bool) (time.Time, error) {
	rows, err := c.Query(ctx, sql, append(keys, now.Add(-window-lockFor), now)...)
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
				continue // trong lúc khóa: lần sai của máy quen không kéo dài khóa
			}
			fails = append(fails, at)
			for len(fails) > 0 && at.Sub(fails[0]) > window {
				fails = fails[1:]
			}
			if len(fails) >= max {
				until = at.Add(lockFor)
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
