package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"thuantien/internal/testkit"
)

// specs/009-so-quy (migration 00032), plan mục 2: chuyển khoản không ghi tài khoản thì lấy tài khoản mặc định;
// tài khoản thôi dùng thì báo lỗi; không chuyển khoản thì bỏ tài khoản.
func TestMigrations_SoQuy_TaiKhoanMacDinh(t *testing.T) {
	ctx := context.Background()
	tx := testkit.Tx(t)
	q := func(sql string, args ...any) *int64 {
		t.Helper()
		var id *int64
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	sys := *q(`SELECT id FROM users WHERE username = 'he_thong'`)
	order := *q(`INSERT INTO sale_orders (code, seller_id, customer_code, customer_name, customer_phone, customer_address, price_list_id, goods_total, discount_amount, charges_total,
		rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, cash_given, created_at)
		VALUES ('BH990001', $1, NULL, NULL, NULL, NULL, (SELECT id FROM price_lists WHERE code = 'retail'), 900000, 0, 0, 100, 'down', 0, 900000, 0, 0, now()) RETURNING id`, sys)
	receipt := func(code, method string, acct *int64) (*int64, error) {
		var got *int64
		err := tx.QueryRow(ctx, `INSERT INTO receipts (code, order_id, method, amount, created_at, created_by, bank_account_id)
			VALUES ($1, $2, $3, 1000, now(), $4, $5) RETURNING bank_account_id`, code, order, method, sys, acct).Scan(&got)
		return got, err
	}
	// Chưa có tài khoản nào (T5): chuyển khoản vẫn lưu, không gắn tài khoản.
	if got, err := receipt("TN990001", "transfer", nil); err != nil || got != nil {
		t.Fatalf("chưa có tài khoản: tài khoản = %v, lỗi %v; muốn trống", got, err)
	}
	a := *q(`INSERT INTO bank_accounts (bank_code, account_no, holder, is_default, created_by) VALUES ('VCB', '000011112222', 'CUA HANG', true, $1) RETURNING id`, sys)
	b := *q(`INSERT INTO bank_accounts (bank_code, account_no, holder, created_by) VALUES ('VBA', '000033334444', 'CUA HANG', $1) RETURNING id`, sys)
	if got, err := receipt("TN990002", "transfer", nil); err != nil || got == nil || *got != a {
		t.Errorf("không ghi tài khoản: được %v (%v), muốn mặc định %d", got, err, a)
	}
	if got, err := receipt("TN990003", "transfer", &b); err != nil || got == nil || *got != b {
		t.Errorf("ghi tài khoản B: được %v (%v), muốn %d", got, err, b)
	}
	if got, err := receipt("TN990004", "cash", &b); err != nil || got != nil {
		t.Errorf("tiền mặt: tài khoản = %v (%v), muốn trống", got, err)
	}
	q(`UPDATE bank_accounts SET active = false WHERE id = $1 RETURNING id`, b)
	if _, err := tx.Exec(ctx, `SAVEPOINT s`); err != nil {
		t.Fatal(err)
	}
	if _, err := receipt("TN990005", "transfer", &b); err == nil || !strings.Contains(err.Error(), "thôi dùng") {
		t.Errorf("tài khoản thôi dùng phải báo lỗi, được %v", err)
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`); err != nil {
		t.Fatal(err)
	}
	// Mặc định không thôi dùng được; hai mặc định không được.
	for _, sql := range []string{`UPDATE bank_accounts SET active = false WHERE id = $1`, `UPDATE bank_accounts SET is_default = true WHERE id <> $1`} {
		tx.Exec(ctx, `SAVEPOINT s`)
		if _, err := tx.Exec(ctx, sql, a); err == nil {
			t.Errorf("%s phải bị chặn", sql)
		}
		tx.Exec(ctx, `ROLLBACK TO SAVEPOINT s`)
	}
	// Hủy đơn hoàn chuyển khoản: lấy tài khoản mặc định; chỉ đổi được cột hủy.
	got := q(`UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = 'thử',
		cancel_refund = 900000, cancel_refund_method = 'transfer' WHERE id = $1 RETURNING cancel_refund_account_id`, order, sys)
	if got == nil || *got != a {
		t.Errorf("hoàn hủy đơn: tài khoản = %v, muốn %d", got, a)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM cash_entries WHERE doc_id = $1 AND kind = 'cancel' AND amount = -900000 AND account_id = $2`, order, a).Scan(&n); err != nil || n != 1 {
		t.Errorf("sổ quỹ có %d dòng hoàn hủy đơn (%v), muốn 1", n, err)
	}
}

// T6, T1: quyền mới cho vai trò; loại thu chi mầm; bộ đếm PT, CQ.
func TestMigrations_SoQuy_MamSan(t *testing.T) {
	ctx := context.Background()
	tx := testkit.Tx(t)
	perms := func(role string) string {
		var s string
		if err := tx.QueryRow(ctx, `SELECT coalesce(string_agg(perm, ',' ORDER BY perm), '') FROM role_perms rp JOIN roles r ON r.id = rp.role_id
			WHERE r.name = $1 AND perm IN ('cash_slip', 'manage_cash', 'view_debts')`, role).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := perms("Thu ngân"); got != "cash_slip" {
		t.Errorf("Thu ngân: %q", got)
	}
	if got := perms("Quản lý"); got != "cash_slip,manage_cash,view_debts" {
		t.Errorf("Quản lý: %q", got)
	}
	if got := perms("Thủ kho"); got != "" {
		t.Errorf("Thủ kho: %q", got)
	}
	var out, in, vehicle int
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE kind = 'out'), count(*) FILTER (WHERE kind = 'in'),
		count(*) FILTER (WHERE needs = 'vehicle') FROM cash_categories`).Scan(&out, &in, &vehicle); err != nil {
		t.Fatal(err)
	}
	if out != 9 || in != 2 || vehicle != 2 {
		t.Errorf("loại chi %d, thu %d, cần xe %d; muốn 9, 2, 2", out, in, vehicle)
	}
	for _, p := range []string{"PT", "CQ", "PC"} {
		var last int64
		if err := tx.QueryRow(ctx, `SELECT last FROM doc_counters WHERE prefix = $1`, p).Scan(&last); err != nil {
			t.Errorf("bộ đếm %s: %v", p, err)
		}
	}
}

// Migration 00032 xuống rồi lên lại được, hàm hủy đơn cũ trở lại khi xuống.
func TestMigrations_SoQuy_XuongLen(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 31); err != nil {
		t.Fatalf("xuống về 00031: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name IN ('bank_accounts', 'cash_voids')`).Scan(&n); err != nil || n != 0 {
		t.Errorf("xuống rồi còn %d bảng (%v)", n, err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("lên lại: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM cash_categories`).Scan(&n); err != nil || n != 11 {
		t.Errorf("lên lại có %d loại (%v)", n, err)
	}
	_ = pgx.ErrNoRows
}
