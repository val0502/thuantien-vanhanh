package access

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Vai trò và quyền riêng (specs/007-tai-khoan-phan-quyen câu chuyện 2, đề xuất 17, 18, research R5).

// OverrideState là ô "Tài khoản này" của một quyền: theo vai trò, bật riêng, tắt riêng.
type OverrideState string

const (
	FromRole OverrideState = "role"
	On       OverrideState = "on"
	Off      OverrideState = "off"
)

func (s OverrideState) text() string {
	switch s {
	case On:
		return "Bật riêng"
	case Off:
		return "Tắt riêng"
	}
	return "Theo vai trò"
}

// RoleRow là một dòng trang Vai trò và quyền: số quyền, số tài khoản, số tài khoản có quyền riêng (không tính he_thong).
type RoleRow struct {
	ID         int64
	Name       string
	Director   bool
	Perms      int
	Accounts   int
	Overriders int
}

// Override là một tài khoản có quyền riêng ở một quyền.
type Override struct {
	Username string
	Allow    bool
}

// RoleDetail là trang một vai trò: quyền có, tài khoản dùng, ai có quyền riêng ở từng quyền.
type RoleDetail struct {
	RoleRow
	Has       map[auth.Perm]bool
	Usernames []string
	Overrides map[auth.Perm][]Override
}

const maxRoleName = 60

const roleSelect = `SELECT r.id, r.name, r.is_director,
	(SELECT count(*) FROM role_perms p WHERE p.role_id = r.id AND p.perm = ANY($1)),
	(SELECT count(*) FROM users u WHERE u.role_id = r.id AND lower(u.username) <> $2),
	(SELECT count(*) FROM users u WHERE u.role_id = r.id AND lower(u.username) <> $2
		AND EXISTS (SELECT 1 FROM user_perms o WHERE o.user_id = u.id))
	FROM roles r`

func permCodes() []string {
	codes := make([]string, len(auth.Perms))
	for i, p := range auth.Perms {
		codes[i] = string(p.Code)
	}
	return codes
}

func scanRole(row pgx.Row) (RoleRow, error) {
	var r RoleRow
	err := row.Scan(&r.ID, &r.Name, &r.Director, &r.Perms, &r.Accounts, &r.Overriders)
	if r.Director {
		r.Perms = len(auth.Perms) // Giám đốc luôn có mọi quyền, kể cả quyền thêm về sau
	}
	return r, err
}

// Roles là mọi vai trò theo thứ tự tạo (Giám đốc đầu).
func Roles(ctx context.Context, c db.Conn) ([]RoleRow, error) {
	rows, err := c.Query(ctx, roleSelect+` ORDER BY r.id`, permCodes(), auth.SystemUsername)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (RoleRow, error) { return scanRole(r) })
}

// Role đọc một vai trò.
func Role(ctx context.Context, c db.Conn, id int64) (*RoleDetail, error) {
	r, err := scanRole(c.QueryRow(ctx, roleSelect+` WHERE r.id = $3`, permCodes(), auth.SystemUsername, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d := &RoleDetail{RoleRow: r, Has: map[auth.Perm]bool{}, Overrides: map[auth.Perm][]Override{}}
	_, perms, err := rolePerms(ctx, c, id)
	if err != nil {
		return nil, err
	}
	for _, p := range perms {
		d.Has[p] = true
	}
	rows, err := c.Query(ctx, `SELECT username FROM users WHERE role_id = $1 AND lower(username) <> $2 ORDER BY lower(username)`, id, auth.SystemUsername)
	if err != nil {
		return nil, err
	}
	if d.Usernames, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	rows, err = c.Query(ctx, `SELECT o.perm, u.username, o.allow FROM user_perms o JOIN users u ON u.id = o.user_id
		WHERE u.role_id = $1 ORDER BY lower(u.username)`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		var o Override
		if err := rows.Scan(&p, &o.Username, &o.Allow); err != nil {
			return nil, err
		}
		d.Overrides[auth.Perm(p)] = append(d.Overrides[auth.Perm(p)], o)
	}
	return d, rows.Err()
}

// roleName kiểm tên vai trò (bỏ khoảng trắng hai đầu, không trùng không phân biệt hoa thường, trừ vai trò except).
func roleName(ctx context.Context, c db.Conn, name string, except int64) (string, string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return name, "Ghi tên vai trò", nil
	case utf8.RuneCountInString(name) > maxRoleName:
		return name, "Tên vai trò tối đa 60 ký tự", nil
	}
	var n int
	if err := c.QueryRow(ctx, `SELECT count(*) FROM roles WHERE lower(name) = lower($1) AND id <> $2`, name, except).Scan(&n); err != nil {
		return name, "", err
	}
	if n > 0 {
		return name, "Tên vai trò đã có", nil
	}
	return name, "", nil
}

// CreateRole tạo vai trò name, chép quyền từ vai trò copyFrom (0: trống). Chép từ vai trò có quyền người làm không
// có thì chặn (đề xuất 17).
func CreateRole(ctx context.Context, c db.Conn, actor *auth.User, name string, copyFrom int64) (int64, error) {
	if err := auth.Require(actor, auth.PermManageAccess, "tạo vai trò"); err != nil {
		return 0, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		errs := FieldErrors{}
		name, msg, err := roleName(ctx, tx, name, 0)
		if err != nil {
			return err
		}
		if msg != "" {
			errs["name"] = msg
		}
		var perms []auth.Perm
		if copyFrom != 0 {
			_, perms, err = rolePerms(ctx, tx, copyFrom)
			if errors.Is(err, ErrNotFound) {
				errs["copy"] = "Vai trò để chép không có"
			} else if err != nil {
				return err
			} else if msg := grantError(actor, false, perms); msg != "" {
				errs["copy"] = msg
			}
		}
		if len(errs) > 0 {
			return errs
		}
		if err := tx.QueryRow(ctx, `INSERT INTO roles (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
			return err
		}
		codes := make([]string, len(perms))
		for i, p := range perms {
			codes[i] = string(p)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_perms (role_id, perm) SELECT $1, unnest($2::text[])`, id, codes); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Role, EntityID: id,
			New: audit.Snapshot(fmt.Sprintf("%s (%d quyền)", name, len(perms)), map[string]any{"name": name, "perms": codes})})
	})
	return id, err
}

// editRole đọc vai trò id để sửa: cần Sửa phân quyền; vai trò Giám đốc không sửa, không xóa được.
func editRole(ctx context.Context, c db.Conn, actor *auth.User, id int64, action, refuse string) (*RoleRow, error) {
	if err := auth.Require(actor, auth.PermManageAccess, action); err != nil {
		return nil, err
	}
	r, err := scanRole(c.QueryRow(ctx, roleSelect+` WHERE r.id = $3`, permCodes(), auth.SystemUsername, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if r.Director {
		return nil, &InputError{refuse}
	}
	return &r, nil
}

// RenameRole đổi tên vai trò id.
func RenameRole(ctx context.Context, c db.Conn, actor *auth.User, id int64, name string) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := editRole(ctx, tx, actor, id, "đổi tên vai trò", "Vai trò Giám đốc không sửa được")
		if err != nil {
			return err
		}
		name, msg, err := roleName(ctx, tx, name, id)
		if err != nil {
			return err
		}
		if msg != "" {
			return FieldErrors{"name": msg}
		}
		if name == r.Name {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE roles SET name = $2 WHERE id = $1`, id, name); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Role, EntityID: id,
			Field: "name", Old: audit.Text(r.Name), New: audit.Text(name)})
	})
}

// SetRolePerm bật (on) hay tắt một quyền của vai trò id. Không cấp được quyền người làm không có; không sửa vai trò
// của chính mình (đề xuất 17: sửa vai trò mình là sửa quyền mình).
func SetRolePerm(ctx context.Context, c db.Conn, actor *auth.User, id int64, perm auth.Perm, on bool) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := editRole(ctx, tx, actor, id, "sửa quyền vai trò", "Giám đốc luôn có mọi quyền; không sửa được")
		if err != nil {
			return err
		}
		if !auth.KnownPerm(perm) {
			return &InputError{"Hệ thống không có quyền " + string(perm)}
		}
		if id == actor.RoleID {
			return &InputError{"Không sửa vai trò của chính mình"}
		}
		if on && !auth.Can(actor, perm) {
			return &InputError{"Anh/chị không có quyền " + auth.PermName(perm) + " nên không cấp được"}
		}
		var tag string
		if on {
			tag = `INSERT INTO role_perms (role_id, perm) VALUES ($1, $2) ON CONFLICT DO NOTHING`
		} else {
			tag = `DELETE FROM role_perms WHERE role_id = $1 AND perm = $2`
		}
		res, err := tx.Exec(ctx, tag, r.ID, string(perm))
		if err != nil || res.RowsAffected() == 0 {
			return err
		}
		old, nw := "có", "không"
		if on {
			old, nw = nw, old
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Role, EntityID: id,
			Field: "perm:" + string(perm), Old: audit.Text(old), New: audit.Text(nw)})
	})
}

// DeleteRole xóa vai trò id khi không còn tài khoản nào dùng.
func DeleteRole(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := editRole(ctx, tx, actor, id, "xóa vai trò", "Vai trò Giám đốc không xóa được")
		if err != nil {
			return err
		}
		var all int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE role_id = $1`, id).Scan(&all); err != nil {
			return err
		}
		switch {
		case r.Accounts > 0:
			return &InputError{fmt.Sprintf("Vai trò còn %d tài khoản dùng; đổi vai trò các tài khoản đó trước", r.Accounts)}
		case all > 0:
			return &InputError{"Tài khoản hệ thống he_thong đang dùng vai trò này"}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM roles WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.Role, EntityID: id,
			Old: audit.Snapshot(r.Name, map[string]any{"name": r.Name})})
	})
}

// permTarget đọc tài khoản id để sửa vai trò, quyền riêng: như actOn, thêm không sửa chính mình.
func permTarget(ctx context.Context, c db.Conn, actor *auth.User, id int64, action string) (*auth.User, error) {
	target, err := actOn(ctx, c, actor, id, action)
	if err != nil {
		return nil, err
	}
	if target.ID == actor.ID {
		return nil, &InputError{"Không sửa quyền, vai trò của chính mình"}
	}
	return target, nil
}

func overrideCount(ctx context.Context, c db.Conn, userID int64) (int, error) {
	var n int
	err := c.QueryRow(ctx, `SELECT count(*) FROM user_perms WHERE user_id = $1`, userID).Scan(&n)
	return n, err
}

// SetRole đổi vai trò tài khoản userID: bỏ mọi quyền riêng, đăng xuất mọi máy (câu chuyện 2.6); không làm mất
// Giám đốc đang dùng cuối cùng (đề xuất 18).
func SetRole(ctx context.Context, c db.Conn, actor *auth.User, userID, roleID int64) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		target, err := permTarget(ctx, tx, actor, userID, "đổi vai trò")
		if err != nil {
			return err
		}
		director, perms, err := rolePerms(ctx, tx, roleID)
		if errors.Is(err, ErrNotFound) {
			return &InputError{"Vai trò không có"}
		}
		if err != nil {
			return err
		}
		if msg := grantError(actor, director, perms); msg != "" {
			return &InputError{msg}
		}
		if target.RoleID == roleID {
			return nil
		}
		if target.Director && !director {
			if err := keepDirector(ctx, tx, userID); err != nil {
				return err
			}
		}
		n, err := overrideCount(ctx, tx, userID)
		if err != nil {
			return err
		}
		var newName string
		if err := tx.QueryRow(ctx, `SELECT name FROM roles WHERE id = $1`, roleID).Scan(&newName); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_perms WHERE user_id = $1`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET role_id = $2 WHERE id = $1`, userID, roleID); err != nil {
			return err
		}
		if err := auth.EndSessions(ctx, tx, userID, ""); err != nil {
			return err
		}
		old := string(target.Role)
		if n > 0 {
			old = fmt.Sprintf("%s (%d quyền riêng)", old, n)
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Account, EntityID: userID,
			Field: "role", Old: audit.Text(old), New: audit.Text(newName)})
	})
}

// SetOverride đặt ô "Tài khoản này" của quyền perm cho tài khoản userID. Làm tài khoản có thêm quyền người làm không
// có (bật riêng, hay trả về theo vai trò có quyền đó) thì chặn (đề xuất 17).
func SetOverride(ctx context.Context, c db.Conn, actor *auth.User, userID int64, perm auth.Perm, state OverrideState) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		target, err := permTarget(ctx, tx, actor, userID, "sửa quyền riêng")
		if err != nil {
			return err
		}
		if target.Director {
			return &InputError{"Tài khoản Giám đốc luôn có mọi quyền; không có quyền riêng"}
		}
		if !auth.KnownPerm(perm) || (state != FromRole && state != On && state != Off) {
			return &InputError{"Hệ thống không có quyền " + string(perm)}
		}
		old := FromRole
		var allow bool
		err = tx.QueryRow(ctx, `SELECT allow FROM user_perms WHERE user_id = $1 AND perm = $2`, userID, string(perm)).Scan(&allow)
		switch {
		case err == nil && allow:
			old = On
		case err == nil:
			old = Off
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if old == state {
			return nil
		}
		after := state == On
		if state == FromRole {
			_, perms, err := rolePerms(ctx, tx, target.RoleID)
			if err != nil {
				return err
			}
			for _, p := range perms {
				after = after || p == perm
			}
		}
		if after && !auth.Can(target, perm) && !auth.Can(actor, perm) {
			return &InputError{"Anh/chị không có quyền " + auth.PermName(perm) + " nên không cấp được"}
		}
		if state == FromRole {
			_, err = tx.Exec(ctx, `DELETE FROM user_perms WHERE user_id = $1 AND perm = $2`, userID, string(perm))
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, $2, $3)
				ON CONFLICT (user_id, perm) DO UPDATE SET allow = EXCLUDED.allow`, userID, string(perm), state == On)
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Account, EntityID: userID,
			Field: "perm:" + string(perm), Old: audit.Text(old.text()), New: audit.Text(state.text())})
	})
}

// ClearOverrides bỏ mọi quyền riêng của tài khoản userID (Trả về quyền của vai trò, câu chuyện 2.5).
func ClearOverrides(ctx context.Context, c db.Conn, actor *auth.User, userID int64) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		target, err := permTarget(ctx, tx, actor, userID, "trả về quyền của vai trò")
		if err != nil {
			return err
		}
		n, err := overrideCount(ctx, tx, userID)
		if err != nil || n == 0 {
			return err
		}
		_, perms, err := rolePerms(ctx, tx, target.RoleID)
		if err != nil {
			return err
		}
		var missing []string
		for _, p := range perms {
			if !auth.Can(target, p) && !auth.Can(actor, p) {
				missing = append(missing, auth.PermName(p))
			}
		}
		if len(missing) > 0 {
			return &InputError{"Vai trò " + string(target.Role) + " có quyền anh/chị không có nên không trả về được: " + strings.Join(missing, ", ")}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_perms WHERE user_id = $1`, userID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Account, EntityID: userID,
			Field: "perms", Old: audit.Text(fmt.Sprintf("%d quyền riêng", n)), New: audit.Text("Theo vai trò " + string(target.Role))})
	})
}

// Overrides là quyền riêng của tài khoản userID: quyền → bật (true) hay tắt.
func Overrides(ctx context.Context, c db.Conn, userID int64) (map[auth.Perm]bool, error) {
	rows, err := c.Query(ctx, `SELECT perm, allow FROM user_perms WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[auth.Perm]bool{}
	for rows.Next() {
		var p string
		var allow bool
		if err := rows.Scan(&p, &allow); err != nil {
			return nil, err
		}
		m[auth.Perm(p)] = allow
	}
	return m, rows.Err()
}

// RoleGrantError: lời báo khi actor không gán được vai trò roleID (để làm mờ ô chọn); "" là được.
func RoleGrantError(ctx context.Context, c db.Conn, actor *auth.User, roleID int64) (string, error) {
	director, perms, err := rolePerms(ctx, c, roleID)
	if err != nil {
		return "", err
	}
	return grantError(actor, director, perms), nil
}
