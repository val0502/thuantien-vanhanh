package catalog

import (
	"context"
	"errors"

	"thuantien/internal/audit"
	"thuantien/internal/db"
)

// ErrConfirmNeeded: ngừng một nguyên liệu còn hàng chế biến đang kinh doanh dùng; gửi lại kèm xác nhận
// mới ngừng (tiêu chí 5.6).
var ErrConfirmNeeded = errors.New("hàng là nguyên liệu của hàng chế biến còn kinh doanh: cần xác nhận")

// MaterialUser là một hàng chế biến dùng hàng đang xét làm nguyên liệu.
type MaterialUser struct {
	ID     int64
	Code   string
	Name   string
	Status Status
}

// lockProduct khóa dòng hàng id tới hết giao dịch rồi đọc hàng (kể cả đã xóa).
func lockProduct(ctx context.Context, c db.Conn, id int64) (*Product, error) {
	if _, err := c.Exec(ctx, `SELECT 1 FROM products WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	return GetProduct(ctx, c, id)
}

// MaterialUsers là các hàng chế biến chưa xóa dùng trực tiếp hàng id làm nguyên liệu, theo mã.
func MaterialUsers(ctx context.Context, c db.Conn, id int64) ([]MaterialUser, error) {
	rows, err := c.Query(ctx, `SELECT p.id, p.code, p.name, p.status FROM product_recipes r
		JOIN products p ON p.id = r.product_id
		WHERE r.material_id = $1 AND p.deleted_at IS NULL ORDER BY p.code COLLATE "C"`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MaterialUser
	for rows.Next() {
		var u MaterialUser
		var st string
		if err := rows.Scan(&u.ID, &u.Code, &u.Name, &st); err != nil {
			return nil, err
		}
		u.Status = Status(st)
		out = append(out, u)
	}
	return out, rows.Err()
}

// Discontinue ngừng kinh doanh hàng id (FR-015). Hàng là nguyên liệu của hàng chế biến còn kinh doanh
// mà chưa confirmed thì không ngừng, trả các hàng đó cùng ErrConfirmNeeded (tiêu chí 5.6). Đã ngừng thì
// thôi. Phải chạy trong giao dịch.
func Discontinue(ctx context.Context, c db.Conn, op Op, id int64, confirmed bool) ([]MaterialUser, error) {
	p, err := lockProduct(ctx, c, id)
	if err != nil {
		return nil, err
	}
	if p.DeletedAt != nil {
		return nil, ErrDeleted
	}
	if p.Status == StatusDiscontinued {
		return nil, nil
	}
	if !confirmed {
		users, err := MaterialUsers(ctx, c, id)
		if err != nil {
			return nil, err
		}
		var active []MaterialUser
		for _, u := range users {
			if u.Status == StatusActive {
				active = append(active, u)
			}
		}
		if len(active) > 0 {
			return active, ErrConfirmNeeded
		}
	}
	return nil, setStatus(ctx, c, op, p, StatusDiscontinued, audit.Discontinue)
}

// Reactivate cho hàng id kinh doanh lại (FR-015). Đang kinh doanh thì thôi.
func Reactivate(ctx context.Context, c db.Conn, op Op, id int64) error {
	p, err := lockProduct(ctx, c, id)
	if err != nil {
		return err
	}
	if p.DeletedAt != nil {
		return ErrDeleted
	}
	if p.Status == StatusActive {
		return nil
	}
	return setStatus(ctx, c, op, p, StatusActive, audit.Reactivate)
}

func setStatus(ctx context.Context, c db.Conn, op Op, p *Product, to Status, action audit.Action) error {
	if _, err := c.Exec(ctx, `UPDATE products SET status = $2, updated_by = $3, updated_at = now() WHERE id = $1`,
		p.ID, string(to), op.ActorID); err != nil {
		return err
	}
	return op.record(ctx, c, audit.Entry{Action: action, EntityType: audit.Product, EntityID: p.ID,
		Field: "status", Old: audit.Text(string(p.Status)), New: audit.Text(string(to))})
}
