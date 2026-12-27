package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"thuantien/internal/testkit"
)

// specs/008-so-dia-chi-giao (migration 00031): sổ địa chỉ giao, câu chuyện 4 (chuyển địa chỉ đã giao vào sổ).
func TestMigrations_SoDiaChi(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 30); err != nil {
		t.Fatalf("xuống về 00030: %v", err)
	}
	q := func(sql string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	seller := q(`SELECT id FROM users WHERE username = 'he_thong'`)
	cust := func(code, addr string) int64 {
		return q(`INSERT INTO customers (code, name, phone, address, created_at, created_by) VALUES ($1, 'Khách', '0911', $2, now(), $3) RETURNING id`, code, addr, seller)
	}
	a, b := cust("KH900001", "Ấp Hòa Bình"), cust("KH900002", "")
	n := 0
	order := func(c int64, status, addr, phone, at string) {
		n++
		o := q(`INSERT INTO sale_orders (code, seller_id, customer_id, customer_code, customer_name, customer_phone, customer_address, price_list_id, goods_total, discount_amount, charges_total,
			rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, cash_given, created_at)
			VALUES ('BH9000'||lpad($1::int::text, 2, '0'), $2, $3, 'KH', 'Khách', '', '', (SELECT id FROM price_lists WHERE code = 'retail'), 0, 0, 0, 100, 'down', 0, 0, 0, 0, $4::timestamptz)
			RETURNING id`, n, seller, c, at)
		q(`INSERT INTO deliveries (order_id, method, address, receiver, phone, ship_date) VALUES ($1, 'own', $2, '', $3, '2026-12-20') RETURNING order_id`, o, addr, phone)
		if status == "cancelled" {
			q(`UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = 'thử', cancel_refund = 0
				WHERE id = $1 RETURNING id`, o, seller)
		}
	}
	booking := func(c int64, status, addr, phone, at string) {
		n++
		q(`INSERT INTO bookings (code, created_at, created_by, customer_id, customer_code, customer_name, customer_phone, customer_address, price_list_id, ship_method, ship_address, ship_phone,
			ship_date, goods_total, rounding_step, rounding_mode, rounding_adj, amount_due, status)
			VALUES ('BH9000'||lpad($1::int::text, 2, '0'), $2::timestamptz, $3, $4, 'KH', 'Khách', '', '', (SELECT id FROM price_lists WHERE code = 'retail'), 'own', $5, $6,
			'2026-12-20', 0, 100, 'down', 0, 0, 'open') RETURNING id`, n, at, seller, c, addr, phone)
		if status == "no_take" {
			q(`UPDATE bookings SET status = 'no_take', closed_at = now(), closed_by = $2, close_reason = 'thử' WHERE code = 'BH9000'||lpad($1::int::text, 2, '0') RETURNING id`, n, seller)
		}
	}
	order(a, "completed", "Tổ 5, ấp Vĩnh Lợi", "0901", "2026-12-01 08:00+07")
	order(a, "completed", "  tổ 5,  Ấp VĨNH LỢI ", "0902", "2026-12-10 08:00+07") // trùng, mới hơn
	order(a, "cancelled", "Đơn hủy, ấp X", "0903", "2026-12-11 08:00+07")
	booking(a, "open", "Công trình chợ, ấp Bình Phú", "0904", "2026-12-12 08:00+07")
	booking(a, "no_take", "Khách không lấy, ấp Y", "0905", "2026-12-13 08:00+07")
	order(b, "completed", "Nhà con, ấp Z", "0906", "2026-12-05 08:00+07")

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("lên 00031: %v", err)
	}
	rows, err := pool.Query(ctx, `SELECT customer_id, address, phone, used_code, to_char(used_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'DD/MM')
		FROM customer_addresses ORDER BY customer_id, used_at DESC`)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		c                    int64
		addr, phone, code, d string
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.c, &r.addr, &r.phone, &r.code, &r.d); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	want := []row{
		{a, "Công trình chợ, ấp Bình Phú", "0904", "BH900004", "12/12"},
		{a, "tổ 5, Ấp VĨNH LỢI", "0902", "BH900002", "10/12"},
		{b, "Nhà con, ấp Z", "0906", "BH900006", "05/12"},
	}
	if len(got) != len(want) {
		t.Fatalf("sổ sau chuyển = %+v; muốn %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("dòng %d = %+v; muốn %+v", i, got[i], want[i])
		}
	}

	// Không có hai dòng trùng địa chỉ (hoa thường, khoảng trắng) của một khách; khách khác thì được.
	if _, err := pool.Exec(ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_by) VALUES ($1, 'CÔNG TRÌNH  chợ, ấp bình phú', '1', $2)`, a, seller); err == nil {
		t.Error("thêm được dòng trùng địa chỉ")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_by) VALUES ($1, 'Công trình chợ, ấp Bình Phú', '1', $2)`, b, seller); err != nil {
		t.Errorf("khách khác cùng địa chỉ: %v", err)
	}
	for _, bad := range []string{"", "   ", string(make([]byte, 301))} {
		if _, err := pool.Exec(ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_by) VALUES ($1, $2, '1', $3)`, b, bad, seller); err == nil {
			t.Errorf("thêm được địa chỉ sai %q", bad[:min(len(bad), 5)])
		}
	}
	// Xóa khách thì sổ xóa theo.
	c := cust("KH900003", "")
	if _, err := pool.Exec(ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_by) VALUES ($1, 'Ấp 1', '1', $2)`, c, seller); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, c); err != nil {
		t.Errorf("xóa khách có sổ: %v", err)
	}
	if _, err := p.DownTo(ctx, 30); err != nil {
		t.Fatalf("Down: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("lên lại: %v", err)
	}
}
