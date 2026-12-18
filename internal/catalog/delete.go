package catalog

import (
	"context"
	"fmt"
	"strings"
	"sync"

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

// DeleteBlockers là các lý do hàng id không xóa được (có chứng từ, là nguyên liệu…; FR-017); rỗng là
// xóa được. Dùng cho DeleteProduct và bước hỏi lại khi xóa nhiều hàng (T095).
func DeleteBlockers(ctx context.Context, c db.Conn, id int64) ([]string, error) {
	var reasons []string
	for _, check := range usageCheckers() {
		inUse, reason, err := check(ctx, c, id)
		if err != nil {
			return nil, err
		}
		if inUse {
			reasons = append(reasons, reason)
		}
	}
	return reasons, nil
}

// Brief là vài trường của một hàng để liệt kê (ngừng, xóa nhiều hàng; T095).
type Brief struct {
	ID         int64
	Code, Name string
	Status     Status
	Deleted    bool
}

// Briefs đọc các hàng có mã số trong ids (kể cả đã xóa), theo mã số; mã không có thì không có trong kết quả.
func Briefs(ctx context.Context, c db.Conn, ids []int64) (map[int64]Brief, error) {
	rows, err := c.Query(ctx, `SELECT id, code, name, status, deleted_at IS NOT NULL FROM products WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Brief{}
	for rows.Next() {
		var b Brief
		var st string
		if err := rows.Scan(&b.ID, &b.Code, &b.Name, &st, &b.Deleted); err != nil {
			return nil, err
		}
		b.Status = Status(st)
		out[b.ID] = b
	}
	return out, rows.Err()
}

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
	reasons, err := DeleteBlockers(ctx, c, id)
	if err != nil {
		return err
	}
	if len(reasons) > 0 {
		return &InUseError{Code: p.Code, Reasons: reasons}
	}
	// Mã, mã vạch giải phóng cùng lúc với deleted_at (now() của giao dịch): bản sau nếu làm khôi phục
	// biết dòng nào của lần xóa này (0.1.0 không khôi phục, sửa 16/12/2026).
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
