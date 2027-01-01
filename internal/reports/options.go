package reports

import (
	"context"

	"thuantien/internal/db"
)

// Option là một lựa chọn trong ô lọc.
type Option struct {
	ID    int64
	Label string
}

// Options là danh sách cho các ô lọc (FR-1003): chỉ những ai, món nào có bán trong kỳ, cộng món đang chọn.
type Options struct {
	Customers, Contractors, Categories, Products, Sellers []Option
}

// FilterOptions đọc danh sách cho ô lọc theo kỳ của f.
func FilterOptions(ctx context.Context, c db.Conn, f Filter) (*Options, error) {
	o := &Options{}
	for _, q := range []struct {
		dst *[]Option
		sql string
		sel int64
	}{
		{&o.Customers, `SELECT k.id, k.code || ' · ' || k.name FROM customers k WHERE k.id IN (SELECT customer_id FROM r) OR k.id = $3 ORDER BY k.code`, f.Customer},
		{&o.Contractors, `SELECT k.id, k.code || ' · ' || k.name FROM customers k WHERE k.id IN (SELECT contractor_id FROM r) OR k.id = $3 ORDER BY k.code`, f.Contractor},
		{&o.Categories, `SELECT g.id, g.name FROM categories g WHERE g.id IN (SELECT category_id FROM r) OR g.id = $3 ORDER BY g.name`, f.Category},
		{&o.Products, `SELECT p.id, p.code || ' · ' || p.name FROM products p WHERE p.id IN (SELECT product_id FROM r) OR p.id = $3 ORDER BY p.code`, f.Product},
		{&o.Sellers, `SELECT u.id, u.username FROM users u WHERE u.id IN (SELECT seller_id FROM r) OR u.id = $3 ORDER BY u.username`, f.Seller},
	} {
		rows, err := c.Query(ctx, `WITH r AS (SELECT * FROM report_sales WHERE day BETWEEN $1 AND $2) `+q.sql, f.From, f.To, q.sel)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var x Option
			if err := rows.Scan(&x.ID, &x.Label); err != nil {
				rows.Close()
				return nil, err
			}
			*q.dst = append(*q.dst, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return o, nil
}
