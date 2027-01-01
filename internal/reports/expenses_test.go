package reports_test

import (
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/reports"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// specs/010-bao-cao câu chuyện 4.1–4.3, T7 [QT-03]: chi phí theo loại: không tính phiếu hủy, không có trả nhà cung cấp;
// nhiều tiền nhất trên cùng; tỷ lệ từng loại; chi phí so doanh thu; ô lọc khách, thầu, món không áp (có ghi).
func TestQT10_4_ChiPhi(t *testing.T) {
	f := newFx(t)
	f.payout(day(5, 9, 0), "expense", "Lương", 38000000, false)
	f.payout(day(6, 9, 0), "expense", "Lương", 38000000, false)
	for i := 0; i < 12; i++ {
		f.payout(day(7+i, 9, 0), "expense", "Xăng", 700000, false)
	}
	f.payout(day(20, 9, 0), "expense", "Xăng", 5000000, true)
	f.payout(day(21, 9, 0), "supplier", "", 9000000, false)
	f.payout(nov(20, 9), "expense", "Xăng", 300000, false) // tháng trước
	f.sell(day(8, 9, 0), sales.OrderInput{Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("10"), Price: price(16880000)}}, Cash: 168800000})

	flt, _ := reports.ParseFilter(url.Values{"from": {"2026-12-01"}, "to": {"2026-12-28"}, "kh": {itoa(f.cust)}}, day(28, 12, 0))
	r, err := reports.Expenses(f.ctx, f.tx, flt)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range r.Rows {
		got = append(got, x.Name+"="+itoa(x.Amount)+"/"+itoa(int64(x.Count))+"/"+x.Pct())
	}
	if strings.Join(got, " ") != "Lương=76000000/2/90,0% Xăng=8400000/12/10,0%" {
		t.Errorf("theo loại: %q", strings.Join(got, " "))
	}
	if r.Total != 84400000 || r.Revenue != 168800000 || r.RevenuePct() != "50,0%" {
		t.Errorf("cộng %d, doanh thu %d (không theo lọc khách), tỷ lệ %q", r.Total, r.Revenue, r.RevenuePct())
	}
	if !r.IgnoredFilter {
		t.Error("đang lọc khách: phải ghi ô lọc không áp cho chi phí")
	}
	if r.Rows[0].CategoryID == 0 {
		t.Error("dòng loại phải có mã loại để mở danh sách phiếu chi")
	}
}
