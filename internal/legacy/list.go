package legacy

import (
	"context"
	"time"

	"thuantien/internal/db"
)

// ImportRow là một lần nhập (trang Dữ liệu KiotViet).
type ImportRow struct {
	ID                       int64
	At                       time.Time
	By, File                 string
	Added, Same, Diff        int
	Expenses, Returns, Costs int
}

// Imports đọc các lần nhập, mới nhất trước.
func Imports(ctx context.Context, c db.Conn) ([]ImportRow, error) {
	rows, err := c.Query(ctx, `SELECT i.id, i.created_at, u.username, i.file_name, i.orders_added, i.orders_same, i.orders_diff,
		i.expenses_added, i.returns_added, i.costs_set FROM legacy_imports i JOIN users u ON u.id = i.created_by ORDER BY i.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ImportRow
	for rows.Next() {
		var x ImportRow
		if err := rows.Scan(&x.ID, &x.At, &x.By, &x.File, &x.Added, &x.Same, &x.Diff, &x.Expenses, &x.Returns, &x.Costs); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// DiffRow là một chỗ lệch giữa hóa đơn đã nhập và file (T9).
type DiffRow struct {
	OrderID  int64
	Code     string
	What     string // status, paid, lines
	Old, New string
}

// WhatText: chữ của loại lệch.
func (d DiffRow) WhatText() string {
	return map[string]string{"status": "Trạng thái", "paid": "Đã trả", "lines": "Dòng hàng"}[d.What]
}

// Diffs đọc danh sách lệch của lần nhập mới nhất (lần nhập sau so lại từ đầu).
func Diffs(ctx context.Context, c db.Conn) ([]DiffRow, error) {
	rows, err := c.Query(ctx, `SELECT o.id, o.code, x.what, x.old_value, x.new_value FROM legacy_diffs x JOIN sale_orders o ON o.id = x.order_id
		WHERE x.import_id = (SELECT max(id) FROM legacy_imports) ORDER BY o.code, x.what`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DiffRow
	for rows.Next() {
		var x DiffRow
		if err := rows.Scan(&x.OrderID, &x.Code, &x.What, &x.Old, &x.New); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
