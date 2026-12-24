package customers_test

import (
	"testing"
	"time"

	"thuantien/internal/customers"
)

// Trường hợp biên (spec.md): tìm khách khi có hàng nghìn khách dưới 300 ms. 5.000 khách, 20.000 hóa đơn;
// chữ gõ "kh" khớp mọi mã (trường hợp nặng nhất: phải xếp theo mua gần nhất trên cả 5.000 khách).
func TestKH1_TimNhanhVoi5000Khach(t *testing.T) {
	if testing.Short() {
		t.Skip("đo tốc độ")
	}
	f := newFx(t)
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO customers (code, name, phone, address, created_at, created_by)
		SELECT 'KH' || lpad(g::text, 6, '0'), 'Chủ nhà ' || g, '09' || lpad(g::text, 8, '0'), 'Ấp ' || (g % 50),
			now(), $1 FROM generate_series(1, 5000) g`, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due, paid_cash, cash_given, created_at, customer_id, customer_code, customer_name,
		customer_phone, customer_address)
		SELECT 'BH' || lpad(g::text, 7, '0'), $1, (SELECT id FROM price_lists WHERE code = 'retail'), 100000, 100, 'down', 0,
			100000, CASE WHEN g % 7 = 0 THEN 0 ELSE 100000 END, CASE WHEN g % 7 = 0 THEN 0 ELSE 100000 END,
			now() - (g || ' minutes')::interval, c.id, c.code, c.name, c.phone, c.address
		FROM generate_series(1, 20000) g JOIN customers c ON c.code = 'KH' || lpad((g % 5000 + 1)::text, 6, '0')`, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `ANALYZE customers; ANALYZE sale_orders`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"kh", "chu nha 4", "0900001", "thau"} {
		customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: q}) // lần đầu: nạp bộ nhớ đệm
		start := time.Now()
		got, err := customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: q})
		took := time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		if (len(got) == 0) != (q == "thau") {
			t.Errorf("%q: %d kết quả", q, len(got))
		}
		t.Logf("%q: %d kết quả, %v", q, len(got), took)
		if took > 300*time.Millisecond {
			t.Errorf("tìm %q mất %v, muốn dưới 300 ms", q, took)
		}
	}
}
