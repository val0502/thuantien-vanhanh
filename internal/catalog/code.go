package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/db"
)

// ChangeCode đổi mã hiện tại của hàng id thành newCode (FR-018, tiêu chí 5.2), trong giao dịch của c:
// dòng `current` cũ thành `former` (mã cũ vẫn tra được, không cấp cho hàng khác), thêm dòng `current`
// mới. newCode là mã cũ của chính hàng thì dòng đó thành `current`. Mã trống, mã đơn vị của chính hàng
// hoặc mã đã thuộc hàng khác thì trả FieldErrors ở ô "new_code". Nhật ký `change_code`.
func ChangeCode(ctx context.Context, c db.Conn, op Op, id int64, newCode string) error {
	p, err := lockProduct(ctx, c, id)
	if err != nil {
		return err
	}
	if p.DeletedAt != nil {
		return ErrDeleted
	}
	newCode = NormalizeCode(newCode)
	if fe, err := checkNewCode(ctx, c, id, newCode); err != nil || fe != nil {
		return errOr(err, fe)
	}
	if newCode == p.Code {
		return FieldErrors{"new_code": "mã " + newCode + " trùng mã đang có"}
	}
	if _, err := c.Exec(ctx, `UPDATE product_codes SET kind = 'former'
		WHERE product_id = $1 AND kind = 'current' AND released_at IS NULL`, id); err != nil {
		return err
	}
	if err := setCurrentCode(ctx, c, id, newCode); err != nil {
		return err
	}
	if _, err := c.Exec(ctx, `UPDATE products SET code = $2, updated_by = $3, updated_at = now() WHERE id = $1`,
		id, newCode, op.ActorID); err != nil {
		return fmt.Errorf("đổi mã %s: %w", newCode, err)
	}
	return op.record(ctx, c, audit.Entry{Action: audit.ChangeCode, EntityType: audit.Product, EntityID: id,
		Field: "code", Old: audit.Text(p.Code), New: audit.Text(newCode)})
}

// checkNewCode kiểm mã mới cho hàng id: không trống, không là mã của hàng chưa xóa khác, không là mã
// đơn vị của chính hàng. Được thì trả nil, nil.
func checkNewCode(ctx context.Context, c db.Conn, id int64, code string) (FieldErrors, error) {
	fe := FieldErrors{}
	if code == "" {
		fe.add("new_code", "chưa có mã mới")
		return fe, nil
	}
	var owner, kind string
	var ownerID int64
	err := c.QueryRow(ctx, `SELECT p.id, p.code, pc.kind FROM product_codes pc JOIN products p ON p.id = pc.product_id
		WHERE pc.code = $1 AND pc.released_at IS NULL`, code).Scan(&ownerID, &owner, &kind)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, err
	case ownerID != id:
		fe.add("new_code", "mã %s đã thuộc hàng %s", code, owner)
	case kind == "kiotviet_unit":
		fe.add("new_code", "mã %s là mã của một đơn vị quy đổi của hàng này", code)
	default:
		return nil, nil
	}
	return fe, nil
}

// errOr trả err nếu có, không thì fe (FieldErrors rỗng coi như không lỗi).
func errOr(err error, fe FieldErrors) error {
	if err != nil {
		return err
	}
	if len(fe) == 0 {
		return nil
	}
	return fe
}

// setCurrentCode ghi code làm mã hiện tại của hàng id: dòng mã cũ chưa giải phóng của chính hàng thì
// đổi thành `current`, chưa có thì thêm.
func setCurrentCode(ctx context.Context, c db.Conn, id int64, code string) error {
	tag, err := c.Exec(ctx, `UPDATE product_codes SET kind = 'current'
		WHERE product_id = $1 AND code = $2 AND kind = 'former' AND released_at IS NULL`, id, code)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	if _, err := c.Exec(ctx, `INSERT INTO product_codes (code, product_id, kind) VALUES ($1, $2, 'current')`, code, id); err != nil {
		return fmt.Errorf("mã %s: %w", code, err)
	}
	return nil
}
