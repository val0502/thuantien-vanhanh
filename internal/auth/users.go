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

// userSelect đọc tài khoản kèm vai trò và quyền đã tính (research R2): quyền vai trò, trừ tắt riêng, cộng bật
// riêng. Câu dùng phải có FROM users u JOIN roles r ON r.id = u.role_id.
const userSelect = `SELECT u.id, u.username, u.active, u.must_change_password, r.id, r.name, r.is_director,
	ARRAY((SELECT perm FROM role_perms WHERE role_id = r.id
		EXCEPT SELECT perm FROM user_perms WHERE user_id = u.id AND NOT allow)
		UNION SELECT perm FROM user_perms WHERE user_id = u.id AND allow)`

// scanUser đọc một dòng userSelect; extra là các cột thêm sau cột quyền.
func scanUser(row pgx.Row, extra ...any) (*User, error) {
	var u User
	var role string
	var perms []string
	dest := append([]any{&u.ID, &u.Username, &u.Active, &u.MustChange, &u.RoleID, &role, &u.Director, &perms}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	u.Role = Role(role)
	u.Perms = make(map[Perm]bool, len(perms))
	for _, p := range perms {
		u.Perms[Perm(p)] = true
	}
	return &u, nil
}

// CheckUsername kiểm tên đăng nhập (đã bỏ dấu cách đầu, cuối): tối đa 64 ký tự, không có ký tự NUL, byte hỏng.
func CheckUsername(username string) error {
	if utf8.RuneCountInString(username) > maxLogged || clean(username) != username {
		return fmt.Errorf("tên đăng nhập tối đa %d ký tự, không có ký tự lạ", maxLogged)
	}
	return nil
}

// CreateUser tạo tài khoản với vai trò tên role; mật khẩu lưu dạng bcrypt.
func CreateUser(ctx context.Context, c db.Conn, username, password string, role Role) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("thiếu tên đăng nhập")
	}
	if err := CheckUsername(username); err != nil {
		return nil, err
	}
	if err := CheckPassword(username, password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	var id int64
	err = c.QueryRow(ctx, `INSERT INTO users (username, password_hash, role_id)
		SELECT $1, $2, id FROM roles WHERE lower(name) = lower($3) RETURNING id`, username, string(hash), string(role)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("vai trò %q không có", role)
	}
	if err != nil {
		return nil, fmt.Errorf("tạo tài khoản %q: %w", username, err)
	}
	return UserByID(ctx, c, id)
}

// UserByID đọc tài khoản theo mã số (để kiểm quyền người ghi khi chỉ có mã, vd lần nhập file).
func UserByID(ctx context.Context, c db.Conn, id int64) (*User, error) {
	u, err := scanUser(c.QueryRow(ctx, userSelect+` FROM users u JOIN roles r ON r.id = u.role_id WHERE u.id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("tài khoản %d: %w", id, err)
	}
	return u, nil
}

// Authenticate kiểm tên đăng nhập (không phân biệt hoa thường) và mật khẩu.
func Authenticate(ctx context.Context, c db.Conn, username, password string) (*User, error) {
	var hash string
	u, err := scanUser(c.QueryRow(ctx, userSelect+`, u.password_hash FROM users u JOIN roles r ON r.id = u.role_id
		WHERE lower(u.username) = lower($1)`, strings.TrimSpace(username)), &hash)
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
	return u, nil
}

// HashPassword kiểm luật mật khẩu của tài khoản username (CheckPassword) rồi băm bcrypt.
func HashPassword(username, password string) (string, error) {
	if err := CheckPassword(username, password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// PasswordMatches cho biết password có đúng mật khẩu đang dùng của tài khoản id không.
func PasswordMatches(ctx context.Context, c db.Conn, id int64, password string) (bool, error) {
	var hash string
	if err := c.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, id).Scan(&hash); err != nil {
		return false, err
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil, nil
}

// ForgetDevices bỏ mọi máy quen của tài khoản userID (đặt lại mật khẩu, khóa: tiêu chí 6.10 của đặc tả 001).
func ForgetDevices(ctx context.Context, c db.Conn, userID int64) error {
	_, err := c.Exec(ctx, `DELETE FROM trusted_devices WHERE user_id = $1`, userID)
	return err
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
