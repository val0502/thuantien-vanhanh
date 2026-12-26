package sales_test

import (
	"testing"

	"thuantien/internal/sales"
)

// bkFx: đơn đặt BH000012 của KH000012 trả trước 2.000.000 và hai hóa đơn phần (research R3, T002):
// -1 lập trước 1.500.000, -2 lập sau 1.000.000. Hàng: tôn 4 dem 5 giá 100.000/mét (15 mét và 10 mét).
type bkFx struct {
	*fx
	booking, a, b, lineA int64
}

func newBkFx(t *testing.T) *bkFx {
	f := &bkFx{fx: newFx(t)}
	ins := func(sql string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := f.tx.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	cust := ins(`INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH000012', 'Khách', now(), $1) RETURNING id`, f.owner.ID)
	retail := `(SELECT id FROM price_lists WHERE code = 'retail')`
	f.booking = ins(`INSERT INTO bookings (code, created_by, customer_id, customer_code, customer_name, customer_phone,
		customer_address, price_list_id, ship_method, ship_address, ship_phone, ship_date, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due) VALUES ('BH000012', $1, $2, 'KH000012', 'Khách', '', '', `+retail+`,
		'own', 'Ấp 3', '0900', '2026-12-18', 2500000, 1, 'down', 0, 2500000) RETURNING id`, f.owner.ID, cust)
	ins(`INSERT INTO booking_payments (code, booking_id, kind, method, amount, created_by) VALUES ('TN000901', $1, 'in', 'cash', 2000000, $2) RETURNING id`, f.booking, f.owner.ID)
	p := f.product("NANO9-394")
	part := func(no int, at string, qty, amount int64) (int64, int64) {
		o := ins(`INSERT INTO sale_orders (code, created_at, seller_id, customer_id, customer_code, customer_name,
			customer_phone, customer_address, price_list_id, goods_total, rounding_step, rounding_mode, rounding_adj,
			amount_due, booking_id, part_no) VALUES ($1, $2, $3, $4, 'KH000012', 'Khách', '', '', `+retail+`, $5, 1,
			'down', 0, $5, $6, $7) RETURNING id`, "BH000012-"+string(rune('0'+no)), at, f.owner.ID, cust, amount, f.booking, no)
		l := ins(`INSERT INTO sale_lines (order_id, position, product_id, product_code, product_name, unit_name, qty,
			unit_price, amount) VALUES ($1, 1, $2, $3, $4, 'mét', $5, 100000, $6) RETURNING id`, o, p.ID, p.Code, p.Name, qty, amount)
		return o, l
	}
	f.a, f.lineA = part(1, "2026-12-18 08:00:00+07", 15, 1500000)
	f.b, _ = part(2, "2026-12-18 09:00:00+07", 10, 1000000)
	return f
}

func (f *bkFx) debts() (int64, int64) {
	f.t.Helper()
	return f.get(f.a).Debt, f.get(f.b).Debt
}

func (f *bkFx) prepaidLeft() int64 {
	f.t.Helper()
	var left int64
	if err := f.tx.QueryRow(f.ctx, `SELECT (SELECT COALESCE(sum(CASE WHEN kind = 'in' THEN amount ELSE -amount END), 0)
		FROM booking_payments WHERE booking_id = $1) - (SELECT COALESCE(sum(b.booking_applied), 0) FROM sale_orders o
		JOIN sale_order_balances b ON b.order_id = o.id WHERE o.booking_id = $1)`, f.booking).Scan(&left); err != nil {
		f.t.Fatal(err)
	}
	return left
}

// Trả trước trừ vào hóa đơn cũ trước: -1 hết nợ, -2 còn 500.000.
func TestDD_T002_TraTruocTruCuTruoc(t *testing.T) {
	f := newBkFx(t)
	if a, b := f.debts(); a != 0 || b != 500000 {
		t.Fatalf("nợ -1 %d, -2 %d; muốn 0, 500.000", a, b)
	}
	if left := f.prepaidLeft(); left != 0 {
		t.Errorf("trả trước còn %d; muốn 0", left)
	}
}

// Hủy hóa đơn cũ (lùi chuyến, giao thiếu): tiền về đơn đặt, trừ sang hóa đơn còn lại; dư thành trả trước còn.
func TestDD_T002_HuyHoaDonTienVeDonDat(t *testing.T) {
	f := newBkFx(t)
	// Review T022: hóa đơn phần chỉ hủy qua sales.CancelPart (Lùi chuyến, Lùi, Giao thiếu); sales.Cancel chặn.
	if err := sales.CancelPart(f.ctx, f.tx, f.owner, f.now, f.a, "Lùi chuyến"); err != nil {
		t.Fatalf("hủy -1: %v", err)
	}
	if a, b := f.debts(); a != 0 || b != 0 {
		t.Fatalf("nợ -1 %d, -2 %d; muốn 0, 0", a, b)
	}
	if left := f.prepaidLeft(); left != 1000000 {
		t.Errorf("trả trước còn %d; muốn 1.000.000", left)
	}
}

// Phiếu thu khách trên hóa đơn mới: không làm nợ âm, không làm mất tiền trả trước.
func TestDD_T002_PhieuThuKhongAm(t *testing.T) {
	f := newBkFx(t)
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.owner, f.now, f.b, sales.ReceiptInput{Method: sales.MethodCash, Amount: 300000}); err != nil {
		t.Fatalf("thu -2: %v", err)
	}
	if a, b := f.debts(); a != 0 || b != 200000 {
		t.Fatalf("nợ -1 %d, -2 %d; muốn 0, 200.000", a, b)
	}
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.owner, f.now, f.b, sales.ReceiptInput{Method: sales.MethodCash, Amount: 200001}); err == nil {
		t.Error("thu quá nợ -2 được; muốn bị chặn")
	}
}

// Trả hàng trên hóa đơn đã trừ trả trước: tiền trả về đơn đặt (giảm nợ hóa đơn khác), không chi tiền mặt.
func TestDD_T002_TraHangTienVeDonDat(t *testing.T) {
	f := newBkFx(t)
	r, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, f.a, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: f.lineA, Qty: rat("5")}}, Reason: "hàng lỗi"})
	if err != nil {
		t.Fatalf("trả 5 mét: %v", err)
	}
	if r.AppliedToDebt != 500000 || r.RefundCash != 0 || r.RefundTransfer != 0 {
		t.Fatalf("trả vào nợ %d, chi mặt %d, chuyển %d; muốn 500.000, 0, 0", r.AppliedToDebt, r.RefundCash, r.RefundTransfer)
	}
	if a, b := f.debts(); a != 0 || b != 0 {
		t.Fatalf("nợ -1 %d, -2 %d; muốn 0, 0", a, b)
	}
}

// Hóa đơn thường (không đơn đặt) không bị đụng.
func TestDD_T002_HoaDonThuongGiuNguyen(t *testing.T) {
	f := newBkFx(t)
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id
		WHERE o.booking_id IS NULL AND b.booking_applied <> 0`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d hóa đơn thường bị trừ trả trước, %v", n, err)
	}
}
