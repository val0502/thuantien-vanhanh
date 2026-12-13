package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// ErrNoSession: không có phiên, phiên hết hạn hoặc tài khoản đã khóa.
var ErrNoSession = errors.New("chưa đăng nhập")

// SessionTTL là thời gian một phiên còn hiệu lực.
const SessionTTL = 12 * time.Hour

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NewSession tạo phiên cho userID, trả token (đặt vào cookie). Cơ sở dữ liệu chỉ giữ băm của token
// (data-model.md sessions.token_hash).
func NewSession(ctx context.Context, c db.Conn, userID int64, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	// Dọn phiên đã hết hạn để bảng không lớn mãi.
	if _, err := c.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now() - interval '1 day'`); err != nil {
		return "", err
	}
	_, err := c.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hashToken(token), userID, time.Now().Add(ttl))
	if err != nil {
		return "", err
	}
	return token, nil
}

// UserBySession đọc tài khoản của phiên còn hạn.
func UserBySession(ctx context.Context, c db.Conn, token string) (*User, error) {
	if token == "" {
		return nil, ErrNoSession
	}
	var u User
	var role string
	err := c.QueryRow(ctx, `SELECT u.id, u.username, u.role, u.active
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.active`, hashToken(token)).
		Scan(&u.ID, &u.Username, &role, &u.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	u.Role = Role(role)
	return &u, nil
}

// DeleteSession xóa phiên (đăng xuất).
func DeleteSession(ctx context.Context, c db.Conn, token string) error {
	_, err := c.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token))
	return err
}
