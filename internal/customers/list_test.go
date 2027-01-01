package customers_test

import (
	"testing"
	"time"

	"thuantien/internal/customers"
)

// Câu chuyện 4 tiêu chí 4.1 (bảng khách, lọc Còn nợ), câu chuyện 5 tiêu chí 5.1, 5.2 (thầu: đơn đã dẫn, nợ của
// khách đã dẫn, tự nợ) của specs/003-khach-hang [KH-01].

// orderAt như order, lập lúc t.
func (f *fx) orderAt(code string, cust *customers.Customer, thau int64, t time.Time) int64 {
	f.t.Helper()
	id := f.order(code, cust, thau)
	// Đơn đã lập không đổi được (trigger); đơn vừa ghi trong giao dịch test nên tắt trigger tạm để đặt giờ lập.
	if _, err := f.tx.Exec(f.ctx, `ALTER TABLE sale_orders DISABLE TRIGGER USER`); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE sale_orders SET created_at = $2 WHERE id = $1`, id, t); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `ALTER TABLE sale_orders ENABLE TRIGGER USER`); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) cancel(id int64) {
	f.t.Helper()
	if _, err := f.tx.Exec(f.ctx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2,
		cancel_reason = 'thử', cancel_refund = 0 WHERE id = $1`, id, f.owner.ID); err != nil {
		f.t.Fatal(err)
	}
}

func TestKH4_1_DanhSach(t *testing.T) {
	f := newFx(t)
	a := f.create(f.staff, customers.Input{Name: "Chủ nhà A", Phone: "0915 000 025"})
	b := f.create(f.staff, customers.Input{Name: "Chủ nhà B", Phone: "0915 000 026"})
	c := f.create(f.staff, customers.Input{Name: "Chủ nhà C", Phone: "0915 000 027"})
	th := f.create(f.staff, customers.Input{Name: "Thầu Tư", IsContractor: true, Phone: "0915 000 028"})
	d0 := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	f.orderAt("BH900001", a, 0, d0)                    // A nợ 100.000, mua 20/12
	f.orderAt("BH900002", c, 0, d0.Add(-24*time.Hour)) // C mua 19/12, nợ 100.000
	f.cancel(f.order("BH900003", c, 0))                // C mua hôm nay nhưng hủy: không tính đơn, không tính "mua gần nhất"
	f.orderAt("BH900004", th, 0, d0.Add(24*time.Hour)) // thầu tự kêu đồ 21/12

	// Mới mua gần nhất trước (đơn hủy không tính), chưa mua thì sau; cả thầu.
	p, err := customers.List(f.ctx, f.tx, customers.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := codes(p.Rows), th.Code+","+a.Code+","+c.Code+","+b.Code; got != want || p.Total != 4 || p.Pages != 1 {
		t.Errorf("danh sách = %s (tổng %d, %d trang); muốn %s", got, p.Total, p.Pages, want)
	}
	if r := p.Rows[2]; r.Orders != 1 || r.Debt != 100000 {
		t.Errorf("C: %d đơn, nợ %d; muốn 1 đơn (bỏ đơn hủy), nợ 100.000", r.Orders, r.Debt)
	}
	// Lọc Còn nợ.
	p, _ = customers.List(f.ctx, f.tx, customers.ListQuery{DebtOnly: true})
	if got := codes(p.Rows); got != th.Code+","+a.Code+","+c.Code || p.Total != 3 {
		t.Errorf("còn nợ = %s (%d)", got, p.Total)
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $1,
		cancel_reason = 'thử', cancel_refund = 0 WHERE customer_id = $2 AND status = 'completed'`, f.owner.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	p, _ = customers.List(f.ctx, f.tx, customers.ListQuery{DebtOnly: true, Text: "chu nha"})
	if got := codes(p.Rows); got != a.Code {
		t.Errorf("còn nợ + tìm chu nha = %s, muốn %s (C hủy hết đơn)", got, a.Code)
	}
	// Phân trang.
	p, _ = customers.List(f.ctx, f.tx, customers.ListQuery{PerPage: 3})
	p2, _ := customers.List(f.ctx, f.tx, customers.ListQuery{PerPage: 3, Page: 2})
	if len(p.Rows) != 3 || p.Pages != 2 || len(p2.Rows) != 1 || p2.Rows[0].ID != b.ID || p2.Page != 2 {
		t.Errorf("trang 1: %d dòng, %d trang; trang 2: %s", len(p.Rows), p.Pages, codes(p2.Rows))
	}
	// Trang quá số trang: về trang cuối; trang âm: trang 1.
	if p, _ := customers.List(f.ctx, f.tx, customers.ListQuery{PerPage: 3, Page: 9}); p.Page != 2 || len(p.Rows) != 1 {
		t.Errorf("trang 9: trang %d, %d dòng", p.Page, len(p.Rows))
	}
	if p, _ := customers.List(f.ctx, f.tx, customers.ListQuery{PerPage: 3, Page: -1}); p.Page != 1 {
		t.Errorf("trang -1: trang %d", p.Page)
	}
	// Trang thầu.
	p, _ = customers.List(f.ctx, f.tx, customers.ListQuery{ContractorsOnly: true})
	if got := codes(p.Rows); got != th.Code {
		t.Errorf("thầu = %s", got)
	}
	// Không có ai: một trang rỗng.
	if p, _ := customers.List(f.ctx, f.tx, customers.ListQuery{Text: "khong co ai"}); len(p.Rows) != 0 || p.Total != 0 || p.Page != 1 {
		t.Errorf("không có ai: %+v", p)
	}
}

func TestKH5_ThauDaDan(t *testing.T) {
	f := newFx(t)
	a := f.create(f.staff, customers.Input{Name: "Chủ nhà A", Phone: "0915 000 029"})
	b := f.create(f.staff, customers.Input{Name: "Chủ nhà B", Phone: "0915 000 030"})
	th := f.create(f.staff, customers.Input{Name: "Thầu Tư", IsContractor: true, Phone: "0915 000 031"})
	th2 := f.create(f.staff, customers.Input{Name: "Thầu Năm", IsContractor: true, Phone: "0915 000 032"})
	d0 := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	f.orderAt("BH900001", a, th.ID, d0)
	f.orderAt("BH900002", b, th.ID, d0.Add(time.Hour))
	f.cancel(f.order("BH900003", b, th.ID)) // đơn hủy: không tính
	f.order("BH900004", th, 0)              // thầu tự kêu đồ: tự nợ, không phải đơn đã dẫn
	f.order("BH900005", a, th2.ID)
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO receipts (code, order_id, method, amount, created_at, created_by)
		SELECT 'TN900001', id, 'cash', 30000, now(), $1 FROM sale_orders WHERE code = 'BH900002'`, f.owner.ID); err != nil {
		t.Fatal(err)
	}

	led, err := customers.LedStats(f.ctx, f.tx, []int64{th.ID, th2.ID, a.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := led[th.ID]; got.Orders != 2 || got.Debt != 170000 {
		t.Errorf("thầu Tư: %+v; muốn 2 đơn đã dẫn, nợ của khách đã dẫn 170.000", got)
	}
	if got := led[th2.ID]; got.Orders != 1 || got.Debt != 100000 {
		t.Errorf("thầu Năm: %+v", got)
	}
	if got := led[a.ID]; got.Orders != 0 || got.Debt != 0 {
		t.Errorf("A không dẫn ai: %+v", got)
	}
	own, _ := customers.Get(f.ctx, f.tx, th.ID)
	if own.Debt != 100000 || own.Orders != 1 {
		t.Errorf("thầu Tư tự nợ %d (%d đơn), muốn 100.000 (1 đơn)", own.Debt, own.Orders)
	}
	rows, err := customers.LedDebtOrders(f.ctx, f.tx, th.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Code != "BH900001" || rows[0].CustomerCode != a.Code || rows[0].Debt != 100000 ||
		rows[1].Code != "BH900002" || rows[1].CustomerCode != b.Code || rows[1].Debt != 70000 {
		t.Errorf("đơn đã dẫn còn nợ = %+v", rows)
	}
}
