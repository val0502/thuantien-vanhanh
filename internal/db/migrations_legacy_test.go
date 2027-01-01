package db_test

import (
	"context"
	"testing"

	"thuantien/internal/testkit"
)

// specs/011-chuyen-du-lieu (migration 00034), data-model.md: hóa đơn cũ KiotViet nằm trong sale_orders
// (source = 'kiotviet'): không cần người bán, bảng giá; mã HD/HDO; trả dư được; không vào sổ quỹ. Đơn app giữ
// luật cũ. Nợ đầu kỳ NCC: một khoản mỗi NCC.
func TestMigrations_ChuyenDuLieu(t *testing.T) {
	ctx := context.Background()
	tx := testkit.Tx(t)
	var sys, retail int64
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE username = 'he_thong'`).Scan(&sys); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM price_lists WHERE code = 'retail'`).Scan(&retail); err != nil {
		t.Fatal(err)
	}
	try := func(name, sql string, args ...any) error {
		t.Helper()
		if _, err := tx.Exec(ctx, `SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`)
		} else {
			tx.Exec(ctx, `RELEASE SAVEPOINT s`)
		}
		return err
	}
	ins := `INSERT INTO sale_orders (code, source, seller_id, seller_name, price_list_id, price_list_name, goods_total,
		rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, paid_transfer, cash_given, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, 100000, 1, 'nearest', 0, 100000, $7, $8, $7, now() - interval '30 days')`
	// Đơn cũ: không người bán (chữ), không bảng giá, mã HD, HDO, .01; trả dư.
	for _, code := range []string{"HD001385", "HDO1790755284619", "HD000049.01", "HDO1766540000123_1766540000", "HDO1766540000123_1766540000.01"} {
		if err := try(code, ins, code, "kiotviet", nil, "NV cũ", nil, "Bảng giá chung", 120000, 0); err != nil {
			t.Errorf("đơn cũ %s: %v", code, err)
		}
	}
	// Đơn cũ mã sai dạng; đơn app mã HD; đơn app không người bán; đơn app trả dư: chặn.
	for _, tc := range []struct {
		name string
		args []any
	}{
		{"kiotviet mã BH", []any{"BH000001", "kiotviet", nil, "x", nil, "x", 0, 0}},
		{"kiotviet mã lạ", []any{"HD-1", "kiotviet", nil, "x", nil, "x", 0, 0}},
		{"kiotviet HD có gạch dưới", []any{"HD000001_1", "kiotviet", nil, "x", nil, "x", 0, 0}},
		{"app mã HD", []any{"HD000001", "app", sys, nil, retail, nil, 0, 0}},
		{"app không người bán", []any{"BH990101", "app", nil, nil, retail, nil, 0, 0}},
		{"app không bảng giá", []any{"BH990102", "app", sys, nil, nil, nil, 0, 0}},
		{"app trả dư", []any{"BH990103", "app", sys, nil, retail, nil, 120000, 0}},
		{"app có tên người bán chữ", []any{"BH990104", "app", sys, "x", retail, nil, 0, 0}},
		{"nguồn lạ", []any{"BH990105", "khac", sys, nil, retail, nil, 0, 0}},
	} {
		if err := try(tc.name, ins, tc.args...); err == nil {
			t.Errorf("%s: phải bị chặn", tc.name)
		}
	}
	// Đơn app vẫn như cũ.
	if err := try("app", ins, "BH990106", "app", sys, nil, retail, nil, 50000, 50000); err != nil {
		t.Errorf("đơn app: %v", err)
	}
	// Sổ quỹ: đơn cũ không có dòng; đơn app có; phiếu thu nợ của đơn cũ (tiền thu sau ngày chốt) có.
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM cash_entries WHERE code LIKE 'HD%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("sổ quỹ có %d dòng đơn cũ (%v)", n, err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM cash_entries WHERE code = 'BH990106'`).Scan(&n); err != nil || n != 2 {
		t.Errorf("sổ quỹ đơn app: %d dòng (%v), muốn 2", n, err)
	}
	if err := try("thu nợ đơn cũ", `INSERT INTO receipts (code, order_id, method, amount, created_at, created_by)
		VALUES ('TN990101', (SELECT id FROM sale_orders WHERE code = 'HD001385'), 'cash', 1000, now(), $1)`, sys); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM cash_entries WHERE code = 'TN990101'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("phiếu thu nợ đơn cũ: %d dòng sổ quỹ (%v), muốn 1", n, err)
	}
	// Nợ: trả dư thì nợ âm.
	var debt int64
	if err := tx.QueryRow(ctx, `SELECT debt FROM sale_order_balances b JOIN sale_orders o ON o.id = b.order_id WHERE o.code = 'HD000049.01'`).Scan(&debt); err != nil || debt != -20000 {
		t.Errorf("nợ đơn trả dư: %d (%v), muốn -20000", debt, err)
	}
	// Sửa từ: chỉ đơn cũ.
	if err := try("sửa từ", `INSERT INTO sale_orders (code, source, seller_name, price_list_name, goods_total, rounding_step, rounding_mode,
		rounding_adj, amount_due, edited_from_id) VALUES ('HD000050.01', 'kiotviet', 'x', 'x', 0, 1, 'nearest', 0, 0,
		(SELECT id FROM sale_orders WHERE code = 'HD001385'))`); err != nil {
		t.Errorf("đơn sửa: %v", err)
	}
	if err := try("app sửa từ", `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step, rounding_mode,
		rounding_adj, amount_due, edited_from_id) VALUES ('BH990107', $1, $2, 0, 1, 'nearest', 0, 0,
		(SELECT id FROM sale_orders WHERE code = 'HD001385'))`, sys, retail); err == nil {
		t.Error("đơn app có sửa từ: phải bị chặn")
	}
	// Dòng hàng của đơn cũ vào báo cáo (người bán trống).
	if err := try("dòng", `INSERT INTO sale_lines (order_id, position, product_id, product_code, product_name, unit_name,
		qty, unit_price, amount) SELECT (SELECT id FROM sale_orders WHERE code = 'HD001385'), 1, p.id, p.code, p.name, 'cây', 1, 100000, 100000
		FROM products p ORDER BY p.id LIMIT 1`); err != nil {
		t.Errorf("dòng đơn cũ: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM report_sales r JOIN sale_orders o ON o.id = r.order_id WHERE o.code = 'HD001385' AND r.seller_id IS NULL`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	var products int
	tx.QueryRow(ctx, `SELECT count(*) FROM products`).Scan(&products)
	if products > 0 && n != 1 {
		t.Errorf("báo cáo: %d dòng đơn cũ, muốn 1", n)
	}
	// Nợ đầu kỳ NCC: một khoản chưa hủy mỗi NCC.
	if err := try("ncc", `INSERT INTO suppliers (code, name, created_by) VALUES ('NCC990001', 'NCC thử', $1)`, sys); err != nil {
		t.Fatal(err)
	}
	op := `INSERT INTO purchases (code, supplier_id, received_on, freight_mode, goods_total, opening, created_by)
		VALUES ($1, (SELECT id FROM suppliers WHERE code = 'NCC990001'), current_date, 'total', 500000, true, $2)`
	if err := try("nợ đầu kỳ", op, "PN990001", sys); err != nil {
		t.Fatalf("nợ đầu kỳ: %v", err)
	}
	if err := try("nợ đầu kỳ thứ hai", op, "PN990002", sys); err == nil {
		t.Error("nợ đầu kỳ thứ hai: phải bị chặn")
	}
	// Bảng nhập, lệch, phiếu chi cũ, trả hàng cũ có.
	for _, tb := range []string{"legacy_imports", "legacy_diffs", "legacy_expenses", "legacy_returns"} {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+tb).Scan(&n); err != nil {
			t.Errorf("bảng %s: %v", tb, err)
		}
	}
}
