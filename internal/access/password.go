package access

import (
	"context"
	"crypto/rand"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// ChangeOwnPassword: u tự đổi mật khẩu (câu chuyện 1.7, cả khi đang dùng mật khẩu tạm): đúng mật khẩu đang dùng,
// mới đủ luật, gõ lại khớp, khác mật khẩu cũ. Xong thì các máy khác bị đăng xuất, giữ phiên keepToken.
func ChangeOwnPassword(ctx context.Context, c db.Conn, u *auth.User, keepToken, current, next, again string) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		ok, err := auth.PasswordMatches(ctx, tx, u.ID, current)
		if err != nil {
			return err
		}
		errs := FieldErrors{}
		if !ok {
			errs["current"] = "Mật khẩu đang dùng không đúng"
		}
		hash, err := auth.HashPassword(u.Username, next)
		switch {
		case err != nil:
			errs["new"] = "Mật khẩu mới: " + err.Error()
		case next != again:
			errs["again"] = "Gõ lại không khớp mật khẩu mới"
		case ok && next == current && u.MustChange:
			errs["new"] = "Mật khẩu mới phải khác mật khẩu tạm"
		case ok && next == current:
			errs["new"] = "Mật khẩu mới phải khác mật khẩu đang dùng"
		}
		if len(errs) > 0 {
			return errs
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, must_change_password = false WHERE id = $1`, u.ID, hash); err != nil {
			return err
		}
		if err := auth.EndSessions(ctx, tx, u.ID, keepToken); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: u.ID, Action: audit.Update, EntityType: audit.Account, EntityID: u.ID, Field: "password"})
	})
}

// tempAlphabet: chữ dễ đọc, dễ gõ (bỏ 0/O, 1/l/I).
const tempAlphabet = "abcdefghijkmnpqrstuvwxyz23456789"

// SuggestPassword gợi ý một mật khẩu tạm 12 ký tự (đề xuất 20: người tạo gõ hoặc máy gợi ý).
func SuggestPassword() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = tempAlphabet[int(b[i])%len(tempAlphabet)]
	}
	return "Tt-" + string(b[:4]) + "-" + string(b[4:9])
}

// RoleOption là một vai trò trong ô chọn.
type RoleOption struct {
	ID       int64
	Name     string
	Director bool
}

// RoleOptions là các vai trò theo thứ tự tạo (mặc định đứng đầu).
func RoleOptions(ctx context.Context, c db.Conn) ([]RoleOption, error) {
	rows, err := c.Query(ctx, `SELECT id, name, is_director FROM roles ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[RoleOption])
}

// EmployeeOption là một nhân viên đang làm chưa có tài khoản (ô Nhân viên của + Tài khoản). SuggestRoleID: vai trò
// gợi ý theo chức vụ (0 = không gợi ý).
type EmployeeOption struct {
	ID            int64
	Code          string
	Name          string
	Job           string
	SuggestRoleID int64
}

// FreeEmployees là nhân viên đang làm chưa có tài khoản, theo mã.
func FreeEmployees(ctx context.Context, c db.Conn) ([]EmployeeOption, error) {
	rows, err := c.Query(ctx, `SELECT e.id, e.code, e.name, j.name, COALESCE(j.suggest_role_id, 0)
		FROM employees e JOIN jobs j ON j.id = e.job_id
		WHERE e.active AND NOT EXISTS (SELECT 1 FROM users u WHERE u.employee_id = e.id) ORDER BY e.code`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[EmployeeOption])
}
