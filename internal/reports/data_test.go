package reports_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

var vn = time.FixedZone("ICT", 7*3600)

// day: ngày d tháng 12/2026, giờ h:m giờ Việt Nam.
func day(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, vn) }

type fx struct {
	t              *testing.T
	ctx            context.Context
	tx             pgx.Tx
	owner, cashier *auth.User
	pa, pb         int64 // pa có giá vốn 30.000 mỗi đơn vị cơ bản; pb chưa có giá vốn
	cust, thau     int64
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.SampleTx(t)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_bc", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.cashier, err = auth.CreateUser(f.ctx, f.tx, "thungan_bc", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	for i, code := range []string{"SH-2X4-12", "SH-3X6-12"} {
		p, err := catalog.GetProductByCode(f.ctx, f.tx, code)
		if err != nil {
			t.Fatal(err)
		}
		var cost any
		if i == 0 {
			f.pa, cost = p.ID, 30000
		} else {
			f.pb = p.ID
		}
		if _, err := f.tx.Exec(f.ctx, `INSERT INTO product_stock (product_id, qty, avg_cost) VALUES ($1, 100, $2)
			ON CONFLICT (product_id) DO UPDATE SET qty = 100, avg_cost = $2`, p.ID, cost); err != nil {
			t.Fatal(err)
		}
	}
	c, err := customers.Create(f.ctx, f.tx, f.owner, day(1, 7, 0), customers.Input{Name: "Khach bao cao", Phone: "0900000101"})
	if err != nil {
		t.Fatal(err)
	}
	th, err := customers.Create(f.ctx, f.tx, f.owner, day(1, 7, 0), customers.Input{Name: "Thau bao cao", Phone: "0900000102", IsContractor: true})
	if err != nil {
		t.Fatal(err)
	}
	f.cust, f.thau = c.ID, th.ID
	return f
}

func price(v int64) *int64 { return &v }

func (f *fx) sell(at time.Time, in sales.OrderInput) *sales.Order {
	f.t.Helper()
	o, err := sales.Create(f.ctx, f.tx, f.owner, at, in)
	if err != nil {
		f.t.Fatalf("lưu đơn: %v", err)
	}
	return o
}

// rows đọc report_sales của một đơn dạng "ngày món số_lượng doanh_thu giá_vốn khách thầu" theo thứ tự ghi.
func (f *fx) rows(orderID int64) []string {
	f.t.Helper()
	rs, err := f.tx.Query(f.ctx, `SELECT to_char(day, 'DD/MM'), product_id, trim_scale(base_qty)::text, revenue, cost, customer_id, contractor_id, seller_id
		FROM report_sales WHERE order_id = $1 ORDER BY day, return_line_id NULLS FIRST, sale_line_id`, orderID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var d string
		var pid, seller int64
		var qty string
		var rev int64
		var cost, cust, thau *int64
		if err := rs.Scan(&d, &pid, &qty, &rev, &cost, &cust, &thau, &seller); err != nil {
			f.t.Fatal(err)
		}
		if seller != f.owner.ID {
			f.t.Errorf("người bán %d, muốn người lập đơn %d", seller, f.owner.ID)
		}
		out = append(out, fmt.Sprintf("%s %s %s %d %s %s %s", d, f.name(pid), qty, rev, opt(cost), f.who(cust), f.who(thau)))
	}
	return out
}

func (f *fx) name(pid int64) string {
	switch pid {
	case f.pa:
		return "A"
	case f.pb:
		return "B"
	}
	return fmt.Sprint(pid)
}

func (f *fx) who(id *int64) string {
	switch {
	case id == nil:
		return "-"
	case *id == f.cust:
		return "khach"
	case *id == f.thau:
		return "thau"
	}
	return fmt.Sprint(*id)
}

func opt(v *int64) string {
	if v == nil {
		return "null"
	}
	return fmt.Sprint(*v)
}

// charges đọc report_charges của một đơn dạng "ngày số_tiền".
func (f *fx) charges(orderID int64) []string {
	f.t.Helper()
	rs, err := f.tx.Query(f.ctx, `SELECT to_char(day, 'DD/MM'), amount FROM report_charges WHERE order_id = $1 ORDER BY day, amount`, orderID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var d string
		var a int64
		if err := rs.Scan(&d, &a); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s %d", d, a))
	}
	return out
}

func want(t *testing.T, what string, got []string, w ...string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(w) {
		t.Errorf("%s:\n có   %q\n muốn %q", what, got, w)
	}
}

// specs/010-bao-cao plan mục 1–2, data-model report_sales, T3–T6, FR-1007 [QT-03]: mỗi dòng bán một dòng số liệu
// (doanh thu đã trừ phần giảm giá đơn, giá vốn lúc bán, NULL khi chưa có); hàng trả là dòng âm ngày phiếu trả, của
// khách, thầu, người bán đơn gốc; thu khác trên đơn vào report_charges; ngày theo giờ Việt Nam; đơn hủy mất hết dòng;
// report_rebuild cho cùng kết quả.
func TestQT10_1_SoLieuTinhSan(t *testing.T) {
	f := newFx(t)
	o := f.sell(day(1, 10, 0), sales.OrderInput{
		Lines: []sales.LineInput{
			{ProductID: f.pa, Qty: units.MustDecimal("2"), Price: price(100000)},
			{ProductID: f.pb, Qty: units.MustDecimal("1"), Price: price(50000)},
		},
		OrderDisc: price(25000), Charges: []sales.ChargeInput{{Name: "Phí xe", Amount: 30000}},
		CustomerID: f.cust, ContractorID: f.thau, Cash: 300000})
	shareA, shareB := o.Lines[0].OrderDiscountShare, o.Lines[1].OrderDiscountShare
	if shareA+shareB != 25000 || shareA == 0 || shareB == 0 {
		t.Fatalf("giảm giá đơn chia dòng: %d + %d", shareA, shareB)
	}
	want(t, "đơn bán", f.rows(o.ID),
		fmt.Sprintf("01/12 A 2 %d 60000 khach thau", 200000-shareA),
		fmt.Sprintf("01/12 B 1 %d null khach thau", 50000-shareB))
	want(t, "thu khác trên đơn", f.charges(o.ID), fmt.Sprintf("01/12 %d", 30000+o.RoundingAdj))

	r, err := sales.CreateReturn(f.ctx, f.tx, f.owner, day(3, 9, 0), o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}}})
	if err != nil {
		t.Fatalf("trả hàng: %v", err)
	}
	var retAmount int64
	if err := f.tx.QueryRow(f.ctx, `SELECT amount FROM return_lines WHERE return_id = $1`, r.ID).Scan(&retAmount); err != nil {
		t.Fatal(err)
	}
	want(t, "sau trả 1 cây A", f.rows(o.ID),
		fmt.Sprintf("01/12 A 2 %d 60000 khach thau", 200000-shareA),
		fmt.Sprintf("01/12 B 1 %d null khach thau", 50000-shareB),
		fmt.Sprintf("03/12 A -1 %d -30000 khach thau", -retAmount))

	late := f.sell(day(6, 0, 30), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(70000)}}, Cash: 70000})
	want(t, "00:30 giờ Việt Nam là ngày 6", f.rows(late.ID), "06/12 A 1 70000 30000 - -")
	want(t, "đơn không thu khác", f.charges(late.ID))

	gone := f.sell(day(7, 9, 0), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pb, Qty: units.MustDecimal("3"), Price: price(10000)}}, Cash: 30000})
	if len(f.rows(gone.ID)) != 1 {
		t.Fatalf("đơn sắp hủy phải có dòng: %v", f.rows(gone.ID))
	}
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, day(8, 9, 0), gone.ID, sales.CancelInput{Reason: "ghi nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	want(t, "đơn hủy", f.rows(gone.ID))

	before := f.all()
	if _, err := f.tx.Exec(f.ctx, `SELECT report_rebuild()`); err != nil {
		t.Fatal(err)
	}
	if after := f.all(); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("report_rebuild khác số do trigger giữ:\n trước %v\n sau   %v", before, after)
	}
}

// all là toàn bộ hai bảng tính sẵn, dạng chữ, sắp xếp để so.
func (f *fx) all() []string {
	f.t.Helper()
	rs, err := f.tx.Query(f.ctx, `SELECT format('%s %s %s %s %s %s %s %s %s', day, order_id, sale_line_id, return_line_id, product_id,
			base_qty, revenue, cost, customer_id) FROM report_sales
		UNION ALL SELECT format('c %s %s %s %s', day, order_id, return_id, amount) FROM report_charges ORDER BY 1`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var s string
		if err := rs.Scan(&s); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}
