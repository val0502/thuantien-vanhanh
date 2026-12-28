package reports_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"thuantien/internal/reports"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

func nov(d, h int) time.Time { return time.Date(2026, 11, d, h, 0, 0, 0, vn) }

// setCost đặt giá vốn bình quân của món pid (đồng mỗi đơn vị cơ bản; nil = chưa có).
func (f *fx) setCost(pid int64, cost any) {
	f.t.Helper()
	if _, err := f.tx.Exec(f.ctx, `UPDATE product_stock SET avg_cost = $2 WHERE product_id = $1`, pid, cost); err != nil {
		f.t.Fatal(err)
	}
}

// payout ghi thẳng một phiếu chi: kind expense (loại cat), supplier (trả NCC), lúc at; voided: đã hủy.
func (f *fx) payout(at time.Time, kind, cat string, amount int64, voided bool) {
	f.t.Helper()
	code, err := sales.NextCode(f.ctx, f.tx, "PC")
	if err != nil {
		f.t.Fatal(err)
	}
	var sup any
	if kind == "supplier" {
		var id int64
		if err := f.tx.QueryRow(f.ctx, `INSERT INTO suppliers (code, name, created_by) VALUES ('NCC'||lpad(nextval('suppliers_id_seq')::text, 6, '0'), 'NCC bao cao', $1)
			RETURNING id`, f.owner.ID).Scan(&id); err != nil {
			f.t.Fatal(err)
		}
		sup = id
	}
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO payouts (code, kind, supplier_id, amount, method, category_id, created_at, created_by)
		VALUES ($1, $2, $3, $4, 'cash', (SELECT id FROM cash_categories WHERE kind = 'out' AND name = $5), $6, $7) RETURNING id`,
		code, kind, sup, amount, cat, at, f.owner.ID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	if voided {
		if _, err := f.tx.Exec(f.ctx, `INSERT INTO cash_voids (doc_type, doc_id, reason, voided_at, voided_by) VALUES ('payout', $1, 'ghi nhầm', $2, $3)`,
			id, at, f.owner.ID); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *fx) otherIn(at time.Time, amount int64) {
	f.t.Helper()
	code, err := sales.NextCode(f.ctx, f.tx, "PT")
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO other_receipts (code, category_id, amount, method, created_at, created_by)
		VALUES ($1, (SELECT id FROM cash_categories WHERE kind = 'in' AND name = 'Bán phế liệu'), $2, 'cash', $3, $4)`,
		code, amount, at, f.owner.ID); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) profit(q url.Values) *reports.ProfitReport {
	f.t.Helper()
	flt, err := reports.ParseFilter(q, day(28, 12, 0))
	if err != nil {
		f.t.Fatal(err)
	}
	r, err := reports.Profit(f.ctx, f.tx, flt)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func row(r *reports.ProfitReport, label string) reports.ProfitRow {
	for _, x := range r.Rows {
		if x.Label == label {
			return x
		}
	}
	return reports.ProfitRow{Label: "không có " + label}
}

// specs/010-bao-cao câu chuyện 2.1, T3, T7 [QT-03]: tháng 11 doanh thu 10.000.000, giá vốn 8.000.000, phiếu chi xăng
// 300.000, lương 1.000.000 (và một phiếu chi đã hủy, một phiếu trả nhà cung cấp 5.000.000 không tính), thu khác
// 100.000, thu khác trên đơn 50.000: lãi gộp 2.000.000 (20,0%), chi phí 1.300.000, lợi nhuận 850.000.
func TestQT10_2_LoiNhuanThang(t *testing.T) {
	f := newFx(t)
	f.setCost(f.pa, 40000)
	f.sell(nov(10, 9), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("200"), Price: price(50000)}},
		Charges: []sales.ChargeInput{{Name: "Phí xe", Amount: 50000}}, Cash: 10050000})
	f.payout(nov(11, 9), "expense", "Xăng", 300000, false)
	f.payout(nov(12, 9), "expense", "Lương", 1000000, false)
	f.payout(nov(12, 10), "expense", "Lương", 9000000, true)
	f.payout(nov(13, 9), "supplier", "", 5000000, false)
	f.otherIn(nov(14, 9), 100000)
	f.sell(day(2, 9, 0), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(60000)}}, Cash: 60000})

	r := f.profit(url.Values{"from": {"2026-11-01"}, "to": {"2026-12-28"}})
	n := row(r, "Tháng 11/2026")
	if n.Revenue != 10000000 || n.Cost != 8000000 || n.Gross != 2000000 || n.Expense != 1300000 || n.OtherIn != 100000 ||
		n.Charges != 50000 || n.Profit != 850000 {
		t.Errorf("tháng 11: %+v; muốn doanh thu 10.000.000, giá vốn 8.000.000, lãi gộp 2.000.000, chi phí 1.300.000, thu khác 100.000, thu khác trên đơn 50.000, lợi nhuận 850.000", n)
	}
	if p := n.GrossPct(); p != "20,0%" {
		t.Errorf("%% lãi tháng 11 = %q, muốn 20,0%%", p)
	}
	d := row(r, "Tháng 12/2026")
	if d.Revenue != 60000 || d.Gross != 20000 || d.Expense != 0 {
		t.Errorf("tháng 12: %+v", d)
	}
	if len(r.Rows) != 2 || r.Total.Revenue != 10060000 || r.Total.Profit != 870000 || r.Narrowed {
		t.Errorf("cộng: %d kỳ, %+v", len(r.Rows), r.Total)
	}
	if w := f.profit(url.Values{"from": {"2026-11-09"}, "to": {"2026-11-11"}, "by": {"day"}}); len(w.Rows) != 3 || row(w, "10/11").Revenue != 10000000 ||
		row(w, "9/11").Revenue != 0 || row(w, "11/11").Expense != 300000 {
		t.Errorf("theo ngày 9–11/11: %+v", w.Rows)
	}
}

// Câu chuyện 2.2, 2.3, T4: trả hàng trừ vào ngày trả (của khách, món đơn gốc), tháng bán không đổi; đơn hủy mất khỏi
// tháng cũ.
func TestQT10_2_TraHangHuyDon(t *testing.T) {
	f := newFx(t)
	f.setCost(f.pa, 150000)
	o := f.sell(nov(20, 9), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("2"), Price: price(200000)}},
		CustomerID: f.cust, Cash: 400000})
	gone := f.sell(nov(21, 9), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(900000)}}, Cash: 900000})
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, day(3, 9, 0), o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}}, Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, day(2, 9, 0), gone.ID, sales.CancelInput{Reason: "ghi nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	r := f.profit(url.Values{"from": {"2026-11-01"}, "to": {"2026-12-28"}, "kh": {itoa(f.cust)}})
	n, d := row(r, "Tháng 11/2026"), row(r, "Tháng 12/2026")
	if n.Revenue != 400000 || n.Cost != 300000 || d.Revenue != -200000 || d.Cost != -150000 {
		t.Errorf("tháng 11 %+v; tháng 12 %+v; muốn 400.000/300.000 và −200.000/−150.000", n, d)
	}
	if all := f.profit(url.Values{"from": {"2026-11-01"}, "to": {"2026-11-30"}}); all.Total.Revenue != 400000 {
		t.Errorf("đơn hủy còn trong tháng 11: doanh thu %d", all.Total.Revenue)
	}
	if p := (reports.ProfitRow{Revenue: 0, Cost: -150000}).GrossPct(); p != "—" {
		t.Errorf("doanh thu 0 thì %% lãi là —, có %q", p)
	}
}

// Câu chuyện 2.4, 2.5, T5, T7: lọc khách thì chỉ tới lãi gộp; dòng chưa giá vốn: doanh thu có, giá vốn, lãi gộp
// không tính dòng đó, báo số dòng và doanh thu chưa có giá vốn.
func TestQT10_2_LocKhachChuaGiaVon(t *testing.T) {
	f := newFx(t)
	f.sell(day(5, 9, 0), sales.OrderInput{Lines: []sales.LineInput{
		{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(100000)},
		{ProductID: f.pb, Qty: units.MustDecimal("1"), Price: price(120000)},
	}, CustomerID: f.cust, ContractorID: f.thau, Cash: 220000})
	f.sell(day(5, 10, 0), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(50000)}}, Cash: 50000})
	f.payout(day(6, 9, 0), "expense", "Xăng", 300000, false)

	r := f.profit(url.Values{"kh": {itoa(f.cust)}})
	if !r.Narrowed || r.Total.Revenue != 220000 || r.Total.Cost != 30000 || r.Total.Gross != 70000 || r.Total.NoCostLines != 1 ||
		r.Total.NoCostRevenue != 120000 || r.Total.Expense != 0 || r.Total.Profit != 0 {
		t.Errorf("lọc khách: %+v", r.Total)
	}
	if p := r.Total.GrossPct(); p != "70,0%" {
		t.Errorf("%% lãi tính trên doanh thu có giá vốn: %q, muốn 70,0%%", p)
	}
	if w := f.profit(url.Values{"kh": {"le"}}); w.Total.Revenue != 50000 {
		t.Errorf("khách lẻ: %+v", w.Total)
	}
	if w := f.profit(url.Values{"thau": {"khong"}}); w.Total.Revenue != 50000 {
		t.Errorf("không thầu: %+v", w.Total)
	}
	if w := f.profit(url.Values{"mon": {itoa(f.pa)}}); w.Total.Revenue != 150000 || w.Total.NoCostLines != 0 {
		t.Errorf("lọc món A: %+v", w.Total)
	}
	if w := f.profit(url.Values{"nb": {itoa(f.cashier.ID)}}); w.Total.Revenue != 0 {
		t.Errorf("người bán khác: %+v", w.Total)
	}
	all := f.profit(url.Values{})
	if all.Narrowed || all.Total.Expense != 300000 || all.Total.Profit != all.Total.Gross-300000+all.Total.Charges {
		t.Errorf("không lọc: %+v", all.Total)
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// FR-1003, T6: các ô lọc chỉ liệt kê khách, thầu, nhóm, món, người bán có bán trong kỳ (đủ ngắn để chọn), cộng
// "Khách lẻ", "(không thầu)"; món đang chọn vẫn có dù kỳ không bán.
func TestQT10_3_DanhSachLoc(t *testing.T) {
	f := newFx(t)
	f.sell(day(5, 9, 0), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(100000)}},
		CustomerID: f.cust, ContractorID: f.thau, Cash: 100000})
	flt, _ := reports.ParseFilter(url.Values{"from": {"2026-12-01"}, "to": {"2026-12-28"}, "mon": {itoa(f.pb)}}, day(28, 12, 0))
	o, err := reports.FilterOptions(f.ctx, f.tx, flt)
	if err != nil {
		t.Fatal(err)
	}
	has := func(list []reports.Option, id int64, sub string) bool {
		for _, x := range list {
			if x.ID == id && strings.Contains(x.Label, sub) {
				return true
			}
		}
		return false
	}
	if len(o.Customers) != 1 || !has(o.Customers, f.cust, "KH") || len(o.Contractors) != 1 || !has(o.Contractors, f.thau, "") {
		t.Errorf("khách, thầu: %+v %+v", o.Customers, o.Contractors)
	}
	if !has(o.Products, f.pa, "SH-2X4-12") || !has(o.Products, f.pb, "SH-3X6-12") || len(o.Products) != 2 {
		t.Errorf("món: %+v (phải có món bán và món đang chọn)", o.Products)
	}
	if len(o.Categories) != 1 || !has(o.Sellers, f.owner.ID, "chu_bc") || len(o.Sellers) != 1 {
		t.Errorf("nhóm %+v, người bán %+v", o.Categories, o.Sellers)
	}
	flt, _ = reports.ParseFilter(url.Values{"from": {"2026-11-01"}, "to": {"2026-11-30"}}, day(28, 12, 0))
	if o, _ := reports.FilterOptions(f.ctx, f.tx, flt); len(o.Customers)+len(o.Products)+len(o.Sellers) != 0 {
		t.Errorf("tháng 11 không bán gì: %+v", o)
	}
}
