package delivery_test

import (
	"testing"

	"thuantien/internal/delivery"
)

// Tiêu chí 1.3, FR-204: địa chỉ giao cũ của khách, mới trước, không trùng, tối đa 8, cả địa chỉ danh bạ [GH-08].
func TestGH1_3_DiaChiCu(t *testing.T) {
	f := newFx(t)
	var a, b int64
	f.tx.QueryRow(f.ctx, `INSERT INTO customers (code, name, phone, address, created_at, created_by) VALUES ('KH000019', 'Chủ nhà A', '0900 000 019', 'Ấp 1', now(), $1) RETURNING id`, f.owner.ID).Scan(&a)
	f.tx.QueryRow(f.ctx, `INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH000020', 'Khách B', now(), $1) RETURNING id`, f.owner.ID).Scan(&b)
	n := 0
	give := func(cust int64, addr, rcv, phone string, day int, cancelled bool) {
		n++
		var id int64
		st, reason, by := "completed", any(nil), any(nil)
		var at any
		if cancelled {
			st, reason, by, at = "cancelled", "nhầm", f.owner.ID, "2026-12-20"
		}
		if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step, rounding_mode,
			rounding_adj, amount_due, customer_id, customer_code, customer_name, customer_phone, customer_address, created_at,
			status, cancel_reason, cancelled_by, cancelled_at, cancel_refund)
			VALUES ('BH8' || lpad($2::text, 5, '0'), $1, (SELECT id FROM price_lists WHERE code = 'retail'), 100, 100, 'down', 0, 100,
			$3, 'X', 'X', '', '', make_date(2026, 12, $4), $5, $6, $7, $8::timestamptz, CASE WHEN $5 = 'cancelled' THEN 0 END) RETURNING id`,
			f.owner.ID, itoa(n), cust, day, st, reason, by, at).Scan(&id); err != nil {
			f.t.Fatal(err)
		}
		f.exec(`INSERT INTO deliveries (order_id, method, address, receiver, phone, ship_date) VALUES ($1, 'own', $2, $3, $4, '2026-12-25')`, id, addr, rcv, phone)
	}
	give(a, "Ấp 5, sau trường", "Chị B", "0900 000 077", 2, false)
	give(a, "Ấp 3, gần cầu sắt", "Chủ nhà A", "0900 000 019", 10, false)
	give(a, "ấp 3,  gần cầu sắt ", "Chủ nhà A", "0900 000 019", 18, false) // trùng (hoa thường, khoảng trắng): giữ lần mới
	give(a, "Ấp 7, đơn đã hủy", "X", "1", 19, true)
	give(b, "Ấp 9, khách khác", "B", "2", 17, false)
	got, err := delivery.PastAddresses(f.ctx, f.tx, a)
	if err != nil {
		t.Fatal(err)
	}
	var addrs []string
	for _, x := range got {
		addrs = append(addrs, x.Address)
	}
	want := []string{"ấp 3,  gần cầu sắt ", "Ấp 5, sau trường", "Ấp 1"}
	if len(addrs) != len(want) {
		t.Fatalf("địa chỉ cũ: %q, muốn %q", addrs, want)
	}
	for i := range want {
		if addrs[i] != want[i] {
			t.Fatalf("địa chỉ cũ: %q, muốn %q", addrs, want)
		}
	}
	if got[1].Receiver != "Chị B" || got[1].Phone != "0900 000 077" || got[2].Receiver != "Chủ nhà A" || got[2].Phone != "0900 000 019" || !got[2].FromCustomer {
		t.Errorf("người nhận, số: %+v", got)
	}
	// Tối đa 8.
	for i := 0; i < 12; i++ {
		give(a, "Nhà số "+itoa(i), "", "1", 3, false)
	}
	if got, _ := delivery.PastAddresses(f.ctx, f.tx, a); len(got) != 8 {
		t.Errorf("số địa chỉ: %d, muốn tối đa 8", len(got))
	}
}
