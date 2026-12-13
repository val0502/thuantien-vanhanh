package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"thuantien/internal/db"
)

// ErrBadLogin: sai tên đăng nhập hoặc mật khẩu (không nói cái nào sai).
var ErrBadLogin = errors.New("sai tên đăng nhập hoặc mật khẩu")

// dummyHash dùng khi không có tài khoản, để thời gian trả lời như khi sai mật khẩu.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("khong-co-tai-khoan"), bcrypt.DefaultCost)

// MinPasswordLen là độ dài mật khẩu tối thiểu.
const MinPasswordLen = 8

// MaxPasswordBytes: bcrypt chỉ dùng 72 byte đầu.
const MaxPasswordBytes = 72

// CreateUser tạo tài khoản; mật khẩu lưu dạng bcrypt.
func CreateUser(ctx context.Context, c db.Conn, username, password string, role Role) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("thiếu tên đăng nhập")
	}
	if role != RoleOwner && role != RoleStaff {
		return nil, fmt.Errorf("vai trò %q không có (owner hoặc staff)", role)
	}
	if len(password) < MinPasswordLen {
		return nil, fmt.Errorf("mật khẩu phải có ít nhất %d ký tự", MinPasswordLen)
	}
	if len(password) > MaxPasswordBytes {
		return nil, fmt.Errorf("mật khẩu dài quá %d byte", MaxPasswordBytes)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := &User{Username: username, Role: role, Active: true}
	err = c.QueryRow(ctx, `INSERT INTO users (username, password_hash, role) VALUES ($1, $2, $3) RETURNING id`,
		username, string(hash), string(role)).Scan(&u.ID)
	if err != nil {
		return nil, fmt.Errorf("tạo tài khoản %q: %w", username, err)
	}
	return u, nil
}

// Authenticate kiểm tên đăng nhập (không phân biệt hoa thường) và mật khẩu.
func Authenticate(ctx context.Context, c db.Conn, username, password string) (*User, error) {
	var u User
	var role, hash string
	err := c.QueryRow(ctx, `SELECT id, username, role, active, password_hash FROM users WHERE lower(username) = lower($1)`,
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
