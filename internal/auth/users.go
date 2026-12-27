package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"thuantien/internal/db"
)

// ErrBadLogin: sai tên đăng nhập hoặc mật khẩu (không nói cái nào sai).
var ErrBadLogin = errors.New("sai tên đăng nhập hoặc mật khẩu")

// dummyHash dùng khi không có tài khoản, để thời gian trả lời như khi sai mật khẩu.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("khong-co-tai-khoan"), bcrypt.DefaultCost)

// CreateUser tạo tài khoản; mật khẩu lưu dạng bcrypt.
func CreateUser(ctx context.Context, c db.Conn, username, password string, role Role) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("thiếu tên đăng nhập")
	}
	if utf8.RuneCountInString(username) > maxLogged || clean(username) != username {
		return nil, fmt.Errorf("tên đăng nhập tối đa %d ký tự, không có ký tự lạ", maxLogged)
	}
	if role != RoleOwner && role != RoleStaff {
		return nil, fmt.Errorf("vai trò %q không có (owner hoặc staff)", role)
	}
	if err := CheckPassword(username, password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := &User{Username: username, Role: role, Active: true}
	err = c.QueryRow(ctx, `INSERT INTO users (username, password_hash, role_id) VALUES ($1, $2,
		(SELECT id FROM roles WHERE CASE WHEN $3 = 'owner' THEN is_director ELSE name = 'Thu ngân' END)) RETURNING id`,
		username, string(hash), string(role)).Scan(&u.ID)
	if err != nil {
		return nil, fmt.Errorf("tạo tài khoản %q: %w", username, err)
	}
	return u, nil
}

// UserByID đọc tài khoản theo mã số (để kiểm quyền người ghi khi chỉ có mã, vd lần nhập file).
func UserByID(ctx context.Context, c db.Conn, id int64) (*User, error) {
	u := &User{ID: id}
	var role string
	err := c.QueryRow(ctx, `SELECT username, (SELECT CASE WHEN r.is_director THEN 'owner' ELSE 'staff' END FROM roles r WHERE r.id = u.role_id), active FROM users u WHERE id = $1`, id).Scan(&u.Username, &role, &u.Active)
	if err != nil {
		return nil, fmt.Errorf("tài khoản %d: %w", id, err)
	}
	u.Role = Role(role)
	return u, nil
}

// Authenticate kiểm tên đăng nhập (không phân biệt hoa thường) và mật khẩu.
func Authenticate(ctx context.Context, c db.Conn, username, password string) (*User, error) {
	var u User
	var role, hash string
	err := c.QueryRow(ctx, `SELECT id, username, (SELECT CASE WHEN r.is_director THEN 'owner' ELSE 'staff' END FROM roles r WHERE r.id = u.role_id), active, password_hash
		FROM users u WHERE lower(username) = lower($1)`,
		strings.TrimSpace(username)).Scan(&u.ID, &u.Username, &role, &u.Active, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		// So một băm giả để thời gian trả lời giống nhau.
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return nil, ErrBadLogin
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || !u.Active {
		return nil, ErrBadLogin
	}
	u.Role = Role(role)
	return &u, nil
}

// SetPassword đổi mật khẩu một tài khoản và hủy mọi phiên của nó (tiêu chí 6.4).
func SetPassword(ctx context.Context, c db.Conn, username, password string) error {
	if err := notSystem(username); err != nil {
		return err
	}
	if err := CheckPassword(username, password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return updateUser(ctx, c, username, `UPDATE users SET password_hash = $2 WHERE lower(username) = lower($1) RETURNING id`, string(hash))
}

// SetActive khóa (false) hoặc mở khóa (true) một tài khoản; khóa hay mở đều hủy mọi phiên của nó.
func SetActive(ctx context.Context, c db.Conn, username string, active bool) error {
	if err := notSystem(username); err != nil {
		return err
	}
	return updateUser(ctx, c, username, `UPDATE users SET active = $2 WHERE lower(username) = lower($1) RETURNING id`, active)
}

// SystemUsername là tài khoản của việc máy tự làm (migration 00021): không đăng nhập, không mở khóa, không
// đặt mật khẩu được.
const SystemUsername = "he_thong"

func notSystem(username string) error {
	if strings.EqualFold(strings.TrimSpace(username), SystemUsername) {
		return errors.New("tài khoản he_thong là của hệ thống, không sửa được")
	}
	return nil
}

// updateUser sửa tài khoản, hủy mọi phiên và máy quen của nó trong một giao dịch.
func updateUser(ctx context.Context, c db.Conn, username, sql string, arg any) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, sql, strings.TrimSpace(username), arg).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("không có tài khoản %q", username)
		}
		if err != nil {
			return err
		}
		// Đổi mật khẩu, khóa tài khoản: bỏ mọi máy quen (tiêu chí 6.10).
		if _, err := tx.Exec(ctx, `DELETE FROM trusted_devices WHERE user_id = $1`, id); err != nil {
			return err
		}
		return DeleteUserSessions(ctx, tx, id)
	})
}
