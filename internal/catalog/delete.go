package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/db"
)

// UsageChecker cho biết hàng productID có đang được dùng (chứng từ, công thức…) nên không xóa được, và
// vì sao (data-model.md mục "Kiểm có chứng từ", FR-017). Mỗi đặc tả có chứng từ đăng ký một hàm.
type UsageChecker func(ctx context.Context, c db.Conn, productID int64) (inUse bool, reason string, err error)

var (
	checkersMu sync.Mutex
	checkers   = map[int]UsageChecker{0: materialUsage}
	checkerSeq = 0
)

// RegisterUsageChecker thêm một hàm kiểm; trả hàm gỡ nó ra (dùng trong test).
func RegisterUsageChecker(f UsageChecker) (remove func()) {
	checkersMu.Lock()
	defer checkersMu.Unlock()
	checkerSeq++
	key := checkerSeq
	checkers[key] = f
	return func() {
		checkersMu.Lock()
		defer checkersMu.Unlock()
		delete(checkers, key)
	}
}

func usageCheckers() []UsageChecker {
	checkersMu.Lock()
	defer checkersMu.Unlock()
	out := make([]UsageChecker, 0, len(checkers))
	for i := 0; i <= checkerSeq; i++ {
		if f, ok := checkers[i]; ok {
			out = append(out, f)
		}
	}
	return out
}

// materialUsage: hàng là nguyên liệu của hàng chế biến chưa xóa (tiêu chí 5.6).
func materialUsage(ctx context.Context, c db.Conn, id int64) (bool, string, error) {
	users, err := MaterialUsers(ctx, c, id)
	if err != nil || len(users) == 0 {
		return false, "", err
	}
	codes := make([]string, len(users))
	for i, u := range users {
		codes[i] = u.Code
	}
	return true, "là nguyên liệu của hàng chế biến " + strings.Join(codes, ", "), nil
}

// ErrNotDeleted: khôi phục hàng chưa xóa (vd bấm Khôi phục hai lần).
var ErrNotDeleted = errors.New("hàng chưa xóa")

// InUseError: hàng đang được dùng nên không xóa được (FR-017).
type InUseError struct {
	Code    string
	Reasons []string
}

func (e *InUseError) Error() string {
	return fmt.Sprintf("không xóa được %s: %s. Hàng không bán nữa thì ngừng kinh doanh", e.Code, strings.Join(e.Reasons, "; "))
}

// DeleteProduct xóa mềm hàng id (FR-016): đặt deleted_at, deleted_by; giải phóng mọi mã, mã cũ, mã vạch
// của hàng để dùng lại. Hàng đang được dùng thì trả *InUseError. Nhật ký `delete` chép cả hàng. Phải
// chạy trong giao dịch.
func DeleteProduct(ctx context.Context, c db.Conn, op Op, id int64) error {
	p, err := lockProduct(ctx, c, id)
	if err != nil {
		return err
	}
	if p.DeletedAt != nil {
		return ErrDeleted
	}
	var reasons []string
	for _, check := range usageCheckers() {
		inUse, reason, err := check(ctx, c, id)
		if err != nil {
			return err
		}
		if inUse {
			reasons = append(reasons, reason)
		}
	}
	if len(reasons) > 0 {
		return &InUseError{Code: p.Code, Reasons: reasons}
	}
	// Mã, mã vạch giải phóng cùng lúc với deleted_at (now() của giao dịch): khôi phục chỉ lấy lại các
	// dòng này, không lấy lại mã vạch đã bỏ từ trước.
	if _, err := c.Exec(ctx, `UPDATE products SET deleted_at = now(), deleted_by = $2 WHERE id = $1`, id, op.ActorID); err != nil {
		return err
	}
	if _, err := c.Exec(ctx, `UPDATE product_codes SET released_at = now() WHERE product_id = $1 AND released_at IS NULL`, id); err != nil {
		return err
	}
	if _, err := c.Exec(ctx, `UPDATE barcodes SET released_at = now() WHERE product_id = $1 AND released_at IS NULL`, id); err != nil {
		return err
	}
	return op.record(ctx, c, audit.Entry{Action: audit.Delete, EntityType: audit.Product, EntityID: id,
		Old: audit.Snapshot(p.Code+" "+p.Name, Snapshot(p.Input()))})
}

// RestoreProduct khôi phục hàng đã xóa id về trạng thái trước khi xóa (FR-016, tiêu chí 5.4, 5.7).
// Mã hiện tại đã có hàng khác dùng thì phải có newCode (chưa ai dùng), không thì trả FieldErrors ở ô
// "new_code"; có newCode thì hàng lấy mã đó. Mã cũ, mã vạch đã thuộc hàng khác thì không lấy lại, trả
// danh sách để báo. Hàng thuộc nhóm cùng loại thì lấy tên, nhóm, thương hiệu hiện tại của nhóm và không
// được trùng thuộc tính với hàng khác trong nhóm. Nguyên liệu đã xóa thì từ chối. Nhật ký `restore`
// chép cả hàng (và `change_code` khi đổi mã). Phải chạy trong giao dịch.
func RestoreProduct(ctx context.Context, c db.Conn, op Op, id int64, newCode string) (lost []string, err error) {
	p, err := lockProduct(ctx, c, id)
	if err != nil {
		return nil, err
	}
	if p.DeletedAt == nil {
		return nil, ErrNotDeleted
	}
	deletedAt := *p.DeletedAt
	newCode = NormalizeCode(newCode)
	fe := FieldErrors{}

	// Mã hiện tại.
	var owner string
	err = c.QueryRow(ctx, `SELECT p.code FROM product_codes pc JOIN products p ON p.id = pc.product_id
		WHERE pc.code = $1 AND pc.released_at IS NULL`, p.Code).Scan(&owner)
	codeTaken := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if newCode == p.Code {
		newCode = ""
	}
	if codeTaken && newCode == "" {
		fe.add("new_code", "mã %s đã thuộc hàng %s: nhập mã mới để khôi phục", p.Code, owner)
	}
	if newCode != "" {
		nfe, err := checkNewCode(ctx, c, id, newCode)
		if err != nil {
			return nil, err
		}
		for k, v := range nfe {
			fe.add(k, "%s", v)
		}
		// Mã đơn vị của chính hàng đang giải phóng (lấy lại khi khôi phục) cũng không làm mã hàng được.
		var unitCode bool
		if err := c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_codes WHERE product_id = $1 AND code = $2
			AND kind = 'kiotviet_unit' AND released_at = $3)`, id, newCode, deletedAt).Scan(&unitCode); err != nil {
			return nil, err
		}
		if unitCode && len(nfe) == 0 {
			fe.add("new_code", "mã %s là mã của một đơn vị quy đổi của hàng này", newCode)
		}
	}

	// Nguyên liệu phải còn.
	for _, r := range p.Recipes {
		var del *time.Time
		// FOR SHARE: người khác xóa nguyên liệu cùng lúc phải chờ giao dịch này (rồi thấy hàng này dùng nó).
		if err := c.QueryRow(ctx, `SELECT deleted_at FROM products WHERE id = $1 FOR SHARE`, r.MaterialID).Scan(&del); err != nil {
			return nil, err
		}
		if del != nil {
			fe.add("material", "nguyên liệu %s đã xóa: khôi phục nó trước", r.MaterialCode)
		}
	}

	// Nhóm cùng loại: tên, nhóm, thương hiệu theo nhóm hiện tại; không trùng thuộc tính (FR-009, FR-011).
	if p.FamilyID != nil {
		var other string
		err := c.QueryRow(ctx, `SELECT code FROM products WHERE family_id = $1 AND attr_signature = $2
			AND deleted_at IS NULL AND id <> $3`, *p.FamilyID, AttrSignature(p.Attributes), id).Scan(&other)
		if err == nil {
			fe.add("attributes", "nhóm cùng loại %s đã có hàng %s cùng thuộc tính: sửa hàng đó trước", p.FamilyCode, other)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if len(fe) > 0 {
		return nil, fe
	}

	// Lấy lại mã, mã vạch giải phóng lúc xóa mà chưa ai dùng. Mã hiện tại còn trống mà có newCode thì lấy
	// lại rồi ChangeCode đổi nó thành mã cũ (FR-018: vẫn tra được, không cấp cho hàng khác).
	codeRows, err := releasedAt(ctx, c, `SELECT id, code FROM product_codes WHERE product_id = $1 AND released_at = $2`, id, deletedAt)
	if err != nil {
		return nil, err
	}
	for _, r := range codeRows {
		if r.text == p.Code && codeTaken {
			continue // đã thuộc hàng khác; hàng này lấy mã mới
		}
		ok, err := reclaim(ctx, c, `UPDATE product_codes SET released_at = NULL WHERE id = $1
			AND NOT EXISTS (SELECT 1 FROM product_codes WHERE code = $2 AND released_at IS NULL)`, r.id, r.text)
		if err != nil {
			return nil, err
		}
		if !ok {
			lost = append(lost, r.text)
		}
	}
	barRows, err := releasedAt(ctx, c, `SELECT id, barcode FROM barcodes WHERE product_id = $1 AND released_at = $2`, id, deletedAt)
	if err != nil {
		return nil, err
	}
	for _, r := range barRows {
		ok, err := reclaim(ctx, c, `UPDATE barcodes SET released_at = NULL WHERE id = $1
			AND NOT EXISTS (SELECT 1 FROM barcodes WHERE barcode = $2 AND released_at IS NULL)`, r.id, r.text)
		if err != nil {
			return nil, err
		}
		if !ok {
			lost = append(lost, r.text)
		}
	}
	if codeTaken {
		// Mã cũ đã thuộc hàng khác: hàng lấy mã mới (trước khi bỏ deleted_at, vì mã hàng chưa xóa là duy
		// nhất), không giữ mã kia.
		if err := setCurrentCode(ctx, c, id, newCode); err != nil {
			return nil, err
		}
		if _, err := c.Exec(ctx, `UPDATE products SET code = $2 WHERE id = $1`, id, newCode); err != nil {
			return nil, err
		}
		if err := op.record(ctx, c, audit.Entry{Action: audit.ChangeCode, EntityType: audit.Product, EntityID: id,
			Field: "code", Old: audit.Text(p.Code), New: audit.Text(newCode)}); err != nil {
			return nil, err
		}
	}
	if _, err := c.Exec(ctx, `UPDATE products SET deleted_at = NULL, deleted_by = NULL, updated_by = $2, updated_at = now()
		WHERE id = $1`, id, op.ActorID); err != nil {
		return nil, err
	}
	if p.FamilyID != nil {
		// Nhóm có thể đã sửa khi hàng đang xóa; chữ để tìm ghi lại bên dưới khi đã đọc tên mới.
		if _, err := c.Exec(ctx, `UPDATE products p SET name = f.name, category_id = f.category_id, brand_id = f.brand_id
			FROM product_families f WHERE f.id = p.family_id AND p.id = $1`, id); err != nil {
			return nil, err
		}
	}
	if newCode != "" && !codeTaken {
		if err := ChangeCode(ctx, c, op, id, newCode); err != nil {
			return nil, err
		}
	}
	q, err := GetProduct(ctx, c, id)
	if err != nil {
		return nil, err
	}
	if p.FamilyID != nil {
		if _, err := c.Exec(ctx, `UPDATE products SET search_text = $2 WHERE id = $1`, id, SearchText(q.Name, q.Attributes)); err != nil {
			return nil, err
		}
	}
	return lost, op.record(ctx, c, audit.Entry{Action: audit.Restore, EntityType: audit.Product, EntityID: id,
		New: audit.Snapshot(q.Code+" "+q.Name, Snapshot(q.Input()))})
}

type releasedRow struct {
	id   int64
	text string
}

func releasedAt(ctx context.Context, c db.Conn, sql string, id int64, at time.Time) ([]releasedRow, error) {
	rows, err := c.Query(ctx, sql, id, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []releasedRow
	for rows.Next() {
		var r releasedRow
		if err := rows.Scan(&r.id, &r.text); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func reclaim(ctx context.Context, c db.Conn, sql string, id int64, text string) (bool, error) {
	tag, err := c.Exec(ctx, sql, id, text)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
