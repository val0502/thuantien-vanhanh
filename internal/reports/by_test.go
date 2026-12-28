package reports_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/reports"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// byFx: tháng 12: đơn 1 ngày 5 (khách, thầu, chủ bán) 2 cây SH-2X4-12 × 100.000 (giá vốn 30.000/cây); đơn 2 ngày 6
// (khách lẻ) 1 SH-3X6-12 × 120.000 (chưa có giá vốn) + 1 SH-2X4-12 × 100.000; đơn 3 ngày 7 (khách, không thầu, thu
// ngân bán) 1 SH-2X4-12 × 50.000. Doanh thu cộng 470.000.
func byFx(t *testing.T) *fx {
	f := newFx(t)
	f.sell(day(5, 9, 0), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("2"), Price: price(100000)}},
		CustomerID: f.cust, ContractorID: f.thau, Cash: 200000})
	f.sell(day(6, 9, 0), sales.OrderInput{Lines: []sales.LineInput{
		{ProductID: f.pb, Qty: units.MustDecimal("1"), Price: price(120000)},
		{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(100000)},
	}, Cash: 220000})
	if _, err := sales.Create(f.ctx, f.tx, f.cashier, day(7, 9, 0), sales.OrderInput{CustomerID: f.cust, Cash: 50000,
		Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(50000)}}}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fx) by(q url.Values) *reports.ByReport {
	f.t.Helper()
	if !q.Has("from") {
		q.Set("from", "2026-12-01")
		q.Set("to", "2026-12-28")
	}
	flt, err := reports.ParseFilter(q, day(28, 12, 0))
	if err != nil {
		f.t.Fatal(err)
	}
	bq, err := reports.ParseBy(q)
	if err != nil {
		f.t.Fatal(err)
	}
	r, err := reports.By(f.ctx, f.tx, flt, bq)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func rowsText(r *reports.ByReport, val func(reports.ByRow) int64) string {
	var out []string
	for _, x := range r.Rows {
		label := x.Label
		if i := strings.Index(label, " · "); i > 0 {
			label = label[:i]
		}
		out = append(out, label+"="+itoa(val(x)))
	}
	return strings.Join(out, " ")
}

func rev(x reports.ByRow) int64 { return x.Revenue }

// specs/010-bao-cao câu chuyện 3.1, 3.2, T6 [QT-03]: theo khách (khách lẻ gộp "Khách lẻ"), theo thầu ("(không
// thầu)"), sắp số đo giảm dần, số đơn đếm đơn khác nhau, dòng Cộng bằng Lợi nhuận cùng lọc; theo món có số lượng quy về
// đơn vị cơ bản; theo người bán là người lập đơn.
func TestQT10_3_BanHangTheo(t *testing.T) {
	f := byFx(t)
	c := f.by(url.Values{"theo": {"customer"}})
	kh := f.custCode()
	if got := rowsText(c, rev); got != kh+"=250000 Khách lẻ=220000" {
		t.Errorf("theo khách: %q", got)
	}
	if c.Rows[0].Orders != 2 || c.Rows[1].Orders != 1 || c.Rows[0].Key != f.cust || c.Rows[1].Key != reports.Walkin {
		t.Errorf("số đơn, mã dòng: %+v", c.Rows)
	}
	p := f.profit(url.Values{"from": {"2026-12-01"}, "to": {"2026-12-28"}})
	if c.Total.Revenue != 470000 || c.Total.Revenue != p.Total.Revenue || c.Total.Gross != p.Total.Gross || c.Total.Orders != 3 {
		t.Errorf("dòng Cộng %+v; Lợi nhuận %+v", c.Total, p.Total)
	}
	if got := rowsText(f.by(url.Values{"theo": {"contractor"}}), rev); got != "(không thầu)=270000 "+f.thauCode()+"=200000" {
		t.Errorf("theo thầu: %q", got)
	}
	m := f.by(url.Values{"theo": {"product"}, "so": {"gross"}})
	if got := rowsText(m, func(x reports.ByRow) int64 { return x.Gross }); got != "SH-2X4-12=230000 SH-3X6-12=0" {
		t.Errorf("theo món, lãi gộp: %q", got)
	}
	if m.Rows[0].Qty != "4" || m.Rows[0].Unit == "" || m.Rows[1].NoCostLines != 1 || m.Rows[0].Orders != 3 {
		t.Errorf("món: %+v", m.Rows)
	}
	if got := rowsText(f.by(url.Values{"theo": {"product"}, "so": {"orders"}}), func(x reports.ByRow) int64 { return int64(x.Orders) }); got != "SH-2X4-12=3 SH-3X6-12=1" {
		t.Errorf("theo món, số đơn: %q", got)
	}
	if got := rowsText(f.by(url.Values{"theo": {"seller"}}), rev); got != "chu_bc=420000 thungan_bc=50000" {
		t.Errorf("theo người bán: %q", got)
	}
	if got := rowsText(f.by(url.Values{"theo": {"customer"}, "nb": {itoa(f.cashier.ID)}}), rev); got != kh+"=50000" {
		t.Errorf("theo khách, lọc người bán: %q", got)
	}
	if g := f.by(url.Values{"theo": {"category"}}); len(g.Rows) == 0 || g.Total.Revenue != 470000 {
		t.Errorf("theo nhóm: %+v", g.Rows)
	}
}

// Câu chuyện 3.3, 3.4, 3.8: tìm không dấu theo mã, tên, số điện thoại; dòng Cộng vẫn là của mọi khách; chưa chọn thì
// biểu đồ 10 cái cao nhất; theo thời gian thì mỗi kỳ một dòng, không tìm, không chọn.
func TestQT10_3_BanHangTheo_TimThoiGian(t *testing.T) {
	f := byFx(t)
	for _, q := range []string{strings.ToLower(f.custCode()), "BAO CAO", "0900 000 101", "khách bảo"} {
		r := f.by(url.Values{"theo": {"customer"}, "q": {q}})
		if len(r.Rows) != 1 || r.Rows[0].Key != f.cust || r.Total.Revenue != 470000 {
			t.Errorf("tìm %q: %+v, cộng %d", q, r.Rows, r.Total.Revenue)
		}
	}
	if r := f.by(url.Values{"theo": {"customer"}, "q": {"zzz"}}); len(r.Rows) != 0 || r.Total.Revenue != 470000 {
		t.Errorf("không khớp: %+v", r.Rows)
	}
	if r := f.by(url.Values{"theo": {"customer"}}); len(r.Top) != 2 || r.Top[0].Key != f.cust || len(r.Series) != 0 {
		t.Errorf("chưa chọn: 10 cao nhất %+v", r.Top)
	}
	tm := f.by(url.Values{"theo": {"time"}, "by": {"day"}, "from": {"2026-12-05"}, "to": {"2026-12-08"}, "q": {"zzz"}, "sel": {"0:0"}})
	if got := rowsText(tm, rev); got != "5/12=200000 6/12=220000 7/12=50000 8/12=0" {
		t.Errorf("theo thời gian (theo thứ tự kỳ, bỏ tìm): %q", got)
	}
	if len(tm.Series) != 0 || tm.Query.Q != "" || len(tm.Query.Sel) != 0 || tm.Rows[1].Orders != 1 {
		t.Errorf("theo thời gian không tìm, không chọn: %+v", tm.Query)
	}
}

// Câu chuyện 3.5, 3.6, T8: chọn món thì biểu đồ đường theo kỳ chỉ có món đó; chọn thêm thì 2 đường, món cũ giữ màu;
// bỏ món cũ thì món còn lại vẫn giữ màu; quá 8 thì báo "Chọn tối đa 8", giữ 8 cái đầu; dòng chọn sáng (Slot).
func TestQT10_3_BanHangTheo_ChonDong(t *testing.T) {
	f := byFx(t)
	q := url.Values{"theo": {"product"}, "by": {"day"}, "from": {"2026-12-05"}, "to": {"2026-12-07"}}
	q["sel"] = []string{itoa(f.pa) + ":0"}
	r := f.by(q)
	if len(r.Series) != 1 || r.Series[0].Key != f.pa || r.Series[0].Slot != 0 || ints(r.Series[0].Values) != "200000 100000 50000" {
		t.Errorf("chọn 1 món: %+v", r.Series)
	}
	if r.Rows[0].Slot != 0 || r.Rows[1].Slot != -1 {
		t.Errorf("dòng chọn sáng: %+v", r.Rows)
	}
	q["sel"] = []string{itoa(f.pa) + ":0", itoa(f.pb) + ":1"}
	if r := f.by(q); len(r.Series) != 2 || ints(r.Series[1].Values) != "0 120000 0" || r.Series[1].Slot != 1 {
		t.Errorf("chọn 2 món: %+v", r.Series)
	}
	q["sel"] = []string{itoa(f.pb) + ":1"}
	if r := f.by(q); len(r.Series) != 1 || r.Series[0].Slot != 1 || r.Series[0].Key != f.pb || len(r.Top) != 0 {
		t.Errorf("bỏ món cũ, món còn lại giữ màu 1: %+v", r.Series)
	}
	if got := reports.NextSlot([]reports.Sel{{ID: f.pb, Slot: 1}}); got != 0 {
		t.Errorf("màu trống đầu tiên = %d, muốn 0", got)
	}
	nine := url.Values{"theo": {"product"}}
	for i := 0; i < 9; i++ {
		nine.Add("sel", itoa(int64(1000+i))+":"+itoa(int64(i%8)))
	}
	bq, err := reports.ParseBy(nine)
	var fe *reports.FilterError
	if !errors.As(err, &fe) || fe.Msg != "Chọn tối đa 8" || len(bq.Sel) != 8 || bq.Sel[7].ID != 1007 {
		t.Errorf("chọn 9: %v, giữ %+v", err, bq.Sel)
	}
	if _, err := reports.ParseBy(url.Values{"theo": {"khac"}}); err == nil {
		t.Error("xem theo lạ phải báo")
	}
	if bq, _ := reports.ParseBy(url.Values{"theo": {"product"}, "sel": {"5:0", "5:1", "x"}}); len(bq.Sel) != 1 {
		t.Errorf("chọn trùng, chọn sai bỏ qua: %+v", bq.Sel)
	}
}

func ints(v []int64) string {
	var out []string
	for _, x := range v {
		out = append(out, itoa(x))
	}
	return strings.Join(out, " ")
}

func (f *fx) custCode() string { return f.code(f.cust) }
func (f *fx) thauCode() string { return f.code(f.thau) }
func (f *fx) code(id int64) string {
	f.t.Helper()
	var c string
	if err := f.tx.QueryRow(f.ctx, `SELECT code FROM customers WHERE id = $1`, id).Scan(&c); err != nil {
		f.t.Fatal(err)
	}
	return c
}
