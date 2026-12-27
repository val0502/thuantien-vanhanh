package access

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Account là một tài khoản trên trang Tài khoản (câu chuyện 1.2). Overrides: số quyền riêng.
type Account struct {
	ID           int64
	Username     string
	RoleID       int64
	Role         string
	Director     bool
	EmployeeID   *int64
	EmployeeCode string
	EmployeeName string
	Note         string
	Active       bool
	MustChange   bool
	LastLogin    *time.Time
	Overrides    int
}

// UserInput là biểu mẫu + Tài khoản (câu chuyện 1.3). Password là mật khẩu tạm.
type UserInput struct {
	Username   string
	Password   string
	RoleID     int64
	EmployeeID *int64
	Note       string
}

const maxNote = 200

const accountSelect = `SELECT u.id, u.username, u.role_id, r.name, r.is_director, u.employee_id, COALESCE(e.code, ''),
	COALESCE(e.name, ''), u.note, u.active, u.must_change_password, u.last_login_at,
	(SELECT count(*) FROM user_perms p WHERE p.user_id = u.id)
	FROM users u JOIN roles r ON r.id = u.role_id LEFT JOIN employees e ON e.id = u.employee_id`

func scanAccount(row pgx.Row) (Account, error) {
	var a Account
	err := row.Scan(&a.ID, &a.Username, &a.RoleID, &a.Role, &a.Director, &a.EmployeeID, &a.EmployeeCode, &a.EmployeeName,
		&a.Note, &a.Active, &a.MustChange, &a.LastLogin, &a.Overrides)
	return a, err
}

// Users là mọi tài khoản trừ he_thong: đang dùng trước, theo tên đăng nhập.
func Users(ctx context.Context, c db.Conn) ([]Account, error) {
	rows, err := c.Query(ctx, accountSelect+` WHERE lower(u.username) <> $1 ORDER BY u.active DESC, lower(u.username)`, auth.SystemUsername)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Account, error) { return scanAccount(r) })
}

// User đọc một tài khoản (không có he_thong).
func User(ctx context.Context, c db.Conn, id int64) (*Account, error) {
	a, err := scanAccount(c.QueryRow(ctx, accountSelect+` WHERE u.id = $1 AND lower(u.username) <> $2`, id, auth.SystemUsername))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// CreateUser tạo tài khoản với mật khẩu tạm (phải đổi khi đăng nhập lần đầu, đề xuất 20). Sai ô nào báo ô đó
// (FieldErrors), không lưu gì.
func CreateUser(ctx context.Context, c db.Conn, actor *auth.User, in UserInput) (*Account, error) {
	if err := auth.Require(actor, auth.PermManageAccess, "tạo tài khoản"); err != nil {
		return nil, err
	}
	in.Username, in.Note = strings.TrimSpace(in.Username), strings.TrimSpace(in.Note)
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		errs := FieldErrors{}
		if in.Username == "" {
			errs["username"] = "Ghi tên đăng nhập"
		} else if err := auth.CheckUsername(in.Username); err != nil {
			errs["username"] = "Tên đăng nhập " + strings.TrimPrefix(err.Error(), "tên đăng nhập ")
		} else {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE lower(username) = lower($1)`, in.Username).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				errs["username"] = "Tên đăng nhập đã có (không phân biệt hoa thường)"
			}
		}
		hash, err := auth.HashPassword(in.Username, in.Password)
		if err != nil {
			errs["password"] = "Mật khẩu tạm: " + err.Error()
		}
		if in.RoleID == 0 {
			errs["role"] = "Chọn vai trò"
		} else if director, perms, err := rolePerms(ctx, tx, in.RoleID); errors.Is(err, ErrNotFound) {
			errs["role"] = "Vai trò không có"
		} else if err != nil {
			return err
		} else if msg := grantError(actor, director, perms); msg != "" {
			errs["role"] = msg
		}
		if in.EmployeeID != nil {
			if msg, err := employeeFree(ctx, tx, *in.EmployeeID, 0); err != nil {
				return err
			} else if msg != "" {
				errs["employee"] = msg
			}
		}
		if utf8.RuneCountInString(in.Note) > maxNote {
			errs["note"] = "Ghi chú tối đa 200 ký tự"
		}
		if len(errs) > 0 {
			return errs
		}
		err = tx.QueryRow(ctx, `INSERT INTO users (username, password_hash, role_id, employee_id, note, must_change_password)
			VALUES ($1, $2, $3, $4, $5, true) RETURNING id`, in.Username, hash, in.RoleID, in.EmployeeID, in.Note).Scan(&id)
		if pe := (*pgconn.PgError)(nil); errors.As(err, &pe) && pe.Code == "23505" { // hai người tạo cùng tên một lúc
			return FieldErrors{"username": "Tên đăng nhập đã có (không phân biệt hoa thường)"}
		}
		if err != nil {
			return err
		}
		a, err := User(ctx, tx, id)
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Account, EntityID: id,
			New: audit.Snapshot(a.Username+" · "+a.Role, map[string]any{"username": a.Username, "role": a.Role,
				"employee": a.EmployeeCode, "note": a.Note})})
	})
	if err != nil {
		return nil, err
	}
	return User(ctx, c, id)
}

// employeeFree: lời báo nếu nhân viên id không nối được vào tài khoản (không có, đã nghỉ, đã có tài khoản khác
// ngoài exceptUser); "" là được.
func employeeFree(ctx context.Context, c db.Conn, id, exceptUser int64) (string, error) {
	var active bool
	var other *string
	err := c.QueryRow(ctx, `SELECT e.active, (SELECT username FROM users WHERE employee_id = e.id AND id <> $2)
		FROM employees e WHERE e.id = $1`, id, exceptUser).Scan(&active, &other)
	if errors.Is(err, pgx.ErrNoRows) {
		return "Nhân viên không có", nil
	}
	if err != nil {
		return "", err
	}
	if !active {
		return "Nhân viên đã nghỉ", nil
	}
	if other != nil {
		return "Nhân viên này đã có tài khoản " + *other, nil
	}
	return "", nil
}

// ResetPassword đặt mật khẩu tạm mới cho tài khoản id: đăng xuất mọi máy, quên máy quen, lần sau phải đổi (1.5).
func ResetPassword(ctx context.Context, c db.Conn, actor *auth.User, id int64, password string) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		target, err := actOn(ctx, tx, actor, id, "đặt lại mật khẩu")
		if err != nil {
			return err
		}
		if msg := TakeoverError(actor, target); msg != "" {
			return &InputError{msg}
		}
		hash, err := auth.HashPassword(target.Username, password)
		if err != nil {
			return FieldErrors{"password": "Mật khẩu tạm: " + err.Error()}
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, must_change_password = true WHERE id = $1`, id, hash); err != nil {
			return err
		}
		if err := endAll(ctx, tx, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.ResetPassword, EntityType: audit.Account, EntityID: id})
	})
}

// endAll đăng xuất mọi máy, bỏ máy quen của tài khoản id.
func endAll(ctx context.Context, tx pgx.Tx, id int64) error {
	if err := auth.EndSessions(ctx, tx, id, ""); err != nil {
		return err
	}
	return auth.ForgetDevices(ctx, tx, id)
}

// Lock khóa tài khoản id: đăng xuất mọi máy ngay; không tự khóa; luôn còn một Giám đốc đang dùng (1.6, đề xuất 18).
func Lock(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	return setActive(ctx, c, actor, id, false)
}

// Unlock mở khóa tài khoản id.
func Unlock(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	return setActive(ctx, c, actor, id, true)
}

func setActive(ctx context.Context, c db.Conn, actor *auth.User, id int64, active bool) error {
	what, action := "khóa", audit.Lock
	if active {
		what, action = "mở khóa", audit.Unlock
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		target, err := actOn(ctx, tx, actor, id, what)
		if err != nil {
			return err
		}
		if active {
			if msg := TakeoverError(actor, target); msg != "" {
				return &InputError{msg}
			}
		}
		if !active {
			if id == actor.ID {
				return &InputError{"Không tự khóa tài khoản của mình"}
			}
			if err := keepDirector(ctx, tx, id); err != nil {
				return err
			}
		}
		if target.Active == active {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET active = $2 WHERE id = $1`, id, active); err != nil {
			return err
		}
		if err := endAll(ctx, tx, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: action, EntityType: audit.Account, EntityID: id})
	})
}
