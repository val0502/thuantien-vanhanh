// Package access: tài khoản, vai trò, quyền riêng (specs/007-tai-khoan-phan-quyen câu chuyện 1, 2). Mọi việc cần
// quyền Sửa phân quyền và theo luật không tự nâng quyền (đề xuất 17, 18; research R5).
package access

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// ErrNotFound: không có tài khoản (hoặc vai trò) này.
var ErrNotFound = errors.New("không có tài khoản này")

// FieldErrors là lỗi từng ô của biểu mẫu (ô → lời báo).
type FieldErrors map[string]string

func (e FieldErrors) Error() string {
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	msgs := make([]string, len(keys))
	for i, k := range keys {
		msgs[i] = e[k]
	}
	return strings.Join(msgs, "; ")
}

// InputError là lỗi không thuộc ô nào (vd không tự khóa chính mình).
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

// rolePerms đọc vai trò id: có phải Giám đốc không, quyền của vai trò (theo thứ tự danh sách).
func rolePerms(ctx context.Context, c db.Conn, id int64) (director bool, perms []auth.Perm, err error) {
	var got []string
	err = c.QueryRow(ctx, `SELECT r.is_director, ARRAY(SELECT perm FROM role_perms WHERE role_id = r.id)
		FROM roles r WHERE r.id = $1`, id).Scan(&director, &got)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, ErrNotFound
	}
	for _, p := range auth.Perms {
		if director || slices.Contains(got, string(p.Code)) {
			perms = append(perms, p.Code)
		}
	}
	return director, perms, err
}

// grantError: lời báo khi actor không được cấp bộ quyền perms (vai trò Giám đốc khi director); "" là được.
func grantError(actor *auth.User, director bool, perms []auth.Perm) string {
	if director && !actor.Director {
		return "Chỉ Giám đốc gán được vai trò Giám đốc"
	}
	var missing []string
	for _, p := range perms {
		if !auth.Can(actor, p) {
			missing = append(missing, auth.PermName(p))
		}
	}
	if len(missing) > 0 {
		return "Vai trò này có quyền anh/chị không có: " + strings.Join(missing, ", ")
	}
	return ""
}

// actOn kiểm actor được đổi tài khoản targetID không (đặt lại mật khẩu, khóa, mở khóa): cần Sửa phân quyền; tài
// khoản Giám đốc chỉ Giám đốc đổi được (không thì đặt lại mật khẩu rồi đăng nhập thay Giám đốc được). Trả tài
// khoản đó đã đọc.
func actOn(ctx context.Context, c db.Conn, actor *auth.User, targetID int64, action string) (*auth.User, error) {
	if err := auth.Require(actor, auth.PermManageAccess, action); err != nil {
		return nil, err
	}
	target, err := auth.UserByID(ctx, c, targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(target.Username, auth.SystemUsername) {
		return nil, &InputError{"Tài khoản he_thong là của hệ thống, không sửa được"}
	}
	if target.Director && !actor.Director {
		return nil, &auth.ForbiddenError{Perm: auth.PermManageAccess, Action: action + " tài khoản Giám đốc"}
	}
	return target, nil
}

// TakeoverError: lời báo khi actor không được đặt lại mật khẩu, mở khóa tài khoản target vì target có quyền actor
// không có (đặc tả 1.5, anh Dũng chốt 27/12/2026: không lấy tài khoản để đăng nhập thành người quyền cao hơn); "" là
// được.
func TakeoverError(actor, target *auth.User) string {
	var missing []string
	for _, p := range auth.Perms {
		if (target.Director || target.Perms[p.Code]) && !auth.Can(actor, p.Code) { // tài khoản đang khóa vẫn tính quyền
			missing = append(missing, p.Name)
		}
	}
	if len(missing) > 0 {
		return "Tài khoản này có quyền anh/chị không có: " + strings.Join(missing, ", ")
	}
	return ""
}

// keepDirector khóa các dòng tài khoản Giám đốc đang dùng (theo id, thứ tự khóa của plan) rồi báo lỗi nếu bỏ
// targetID ra thì không còn ai (đề xuất 18).
func keepDirector(ctx context.Context, tx pgx.Tx, targetID int64) error {
	rows, err := tx.Query(ctx, `SELECT u.id FROM users u JOIN roles r ON r.id = u.role_id
		WHERE r.is_director AND u.active ORDER BY u.id FOR UPDATE OF u`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if slices.Contains(ids, targetID) && len(ids) == 1 {
		return &InputError{"Phải còn ít nhất một tài khoản Giám đốc đang dùng"}
	}
	return nil
}
