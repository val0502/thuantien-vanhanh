package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// ErrNoSession: không có phiên, phiên hết hạn hoặc tài khoản đã khóa.
var ErrNoSession = errors.New("chưa đăng nhập")

// Hạn phiên (FR-033): 12 giờ không thao tác, hoặc 7 ngày kể từ lúc đăng nhập.
const (
	SessionIdle   = 12 * time.Hour
	SessionMaxAge = 7 * 24 * time.Hour
	// touchEvery: chỉ ghi last_seen_at khi đã cũ hơn chừng này, để không ghi mỗi lần bấm.
	touchEvery = time.Minute
)

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NewSession tạo phiên cho userID lúc now, trả token (đặt vào cookie). Cơ sở dữ liệu chỉ giữ băm của
// token (data-model.md sessions.token_hash).
func NewSession(ctx context.Context, c db.Conn, userID int64, now time.Time) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	// Dọn phiên đã hết hạn để bảng không lớn mãi.
	if _, err := c.Exec(ctx, `DELETE FROM sessions WHERE expires_at < $1 OR last_seen_at < $2`,
		now.Add(-24*time.Hour), now.Add(-SessionIdle-24*time.Hour)); err != nil {
		return "", err
	}
	_, err := c.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at, created_at, last_seen_at) VALUES ($1, $2, $3, $4, $4)`,
		hashToken(token), userID, now.Add(SessionMaxAge), now)
	if err != nil {
		return "", err
	}
	return token, nil
}

// UserBySession đọc tài khoản của phiên còn hạn lúc now, và ghi nhận phiên vừa được dùng.
func UserBySession(ctx context.Context, c db.Conn, token string, now time.Time) (*User, error) {
	if token == "" {
		return nil, ErrNoSession
	}
	var lastSeen time.Time
	h := hashToken(token)
	u, err := scanUser(c.QueryRow(ctx, userSelect+`, s.last_seen_at
		FROM sessions s JOIN users u ON u.id = s.user_id JOIN roles r ON r.id = u.role_id
		WHERE s.token_hash = $1 AND s.expires_at > $2 AND s.last_seen_at > $3 AND u.active`,
		h, now, now.Add(-SessionIdle)), &lastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	if now.Sub(lastSeen) >= touchEvery {
		// Ghi giờ dùng phiên lỗi thì ghi log, không đẩy người dùng ra.
		if _, err := c.Exec(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE token_hash = $1`, h, now); err != nil {
			log.Printf("ghi giờ dùng phiên: %v", err)
		}
	}
	return u, nil
}

// DeleteSession xóa phiên (đăng xuất).
func DeleteSession(ctx context.Context, c db.Conn, token string) error {
	_, err := c.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token))
	return err
}

// EndSessions đăng xuất mọi máy của tài khoản userID trừ phiên keepToken ("" = không giữ phiên nào; đề xuất 19).
func EndSessions(ctx context.Context, c db.Conn, userID int64, keepToken string) error {
	_, err := c.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, userID, hashToken(keepToken))
	return err
}

// DeleteUserSessions xóa mọi phiên của một tài khoản (đổi mật khẩu, khóa tài khoản).
func DeleteUserSessions(ctx context.Context, c db.Conn, userID int64) error {
	_, err := c.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
	return err
}
