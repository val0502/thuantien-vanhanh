package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/sales"
	"thuantien/internal/units"
)

type reportFx struct {
	s              *Server
	owner, cashier *client
	pa, pb         int64
}

// newReportFx: bây giờ 20/12/2026 18:00; món SH-2X4-12 giá vốn 80.000; ngày 10/12 bán 10 cây 100.000 (doanh thu
// 1.000.000, giá vốn 800.000), khách lẻ; ngày 11/12 phiếu chi xăng 150.000.
func newReportFx(t *testing.T) *reportFx {
	t.Helper()
	s, owner, cashier := newTestServer(t)
	loadSmall(t, s)
	now := time.Date(2026, 12, 20, 18, 0, 0, 0, vnZone)
	s.Now = func() time.Time { return now }
	f := &reportFx{s: s, owner: owner, cashier: cashier, pa: productID(t, s, "SH-2X4-12"), pb: productID(t, s, "TON-HS-PHANG-4D")}
	ctx := context.Background()
	if _, err := s.DB.Exec(ctx, `INSERT INTO product_stock (product_id, qty, avg_cost) VALUES ($1, 100, 80000)
		ON CONFLICT (product_id) DO UPDATE SET qty = 100, avg_cost = 80000`, f.pa); err != nil {
		t.Fatal(err)
	}
	p := int64(100000)
	if _, err := sales.Create(ctx, s.DB, chuUser(t, s), time.Date(2026, 12, 10, 9, 0, 0, 0, vnZone), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("10"), Price: &p}}, Cash: 1000000}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO payouts (code, kind, amount, method, category_id, created_at, created_by)
		VALUES ('PC000901', 'expense', 150000, 'cash', (SELECT id FROM cash_categories WHERE kind = 'out' AND name = 'Xăng'), $1, $2)`,
		time.Date(2026, 12, 11, 9, 0, 0, 0, vnZone), chuUser(t, s).ID); err != nil {
		t.Fatal(err)
	}
	return f
}

// specs/010-bao-cao câu chuyện 2.1, 2.4, 2.6, 2.7, FR-1003, FR-1009 [QT-03]: trang Lợi nhuận: số tổng, bảng theo kỳ,
// biểu đồ doanh thu và lợi nhuận; lọc khách → chỉ tới lãi gộp, ô chi phí "—"; đổi gộp theo bằng htmx chỉ thay phần
// thân; ngày sai báo; thu ngân không vào được.
func TestQT10_Web_LoiNhuan(t *testing.T) {
	f := newReportFx(t)
	code, body := get(f.owner, "/reports/profit", nil)
	if code != http.StatusOK {
		t.Fatalf("/reports/profit: %d", code)
	}
	mustHave(t, "lợi nhuận tháng này", body, `id="rp-filter"`, `hx-get="/reports/profit"`, `value="2026-12-01"`, `value="2026-12-20"`,
		"Doanh thu", "1.000.000", "Giá vốn", "800.000", "Lãi gộp", "200.000", "20,0%", "Chi phí", "150.000",
		`data-kpi="profit"><small>Lợi nhuận</small><b>50.000</b>`,
		"Tháng 12/2026", `<script type="application/json" data-chart>`, `href="/reports/by`, `href="/reports/expenses`)
	chart := regexp.MustCompile(`data-chart>(.*?)</script>`).FindStringSubmatch(body)
	if chart == nil || !strings.Contains(chart[1], "1000000") || !strings.Contains(chart[1], "50000") || !strings.Contains(chart[1], "Doanh thu") {
		t.Errorf("dữ liệu biểu đồ phải có doanh thu 1000000 và lợi nhuận 50000: %v", chart)
	}

	_, body = get(f.owner, "/reports/profit", url.Values{"kh": {"le"}})
	mustHave(t, "lọc khách lẻ", body, "data-narrowed", "chỉ tính tới <b>lãi gộp</b>", "200.000", `<option value="le" selected`,
		`data-kpi="expense"><small>Chi phí</small><b>—</b>`, `data-kpi="profit"><small>Lợi nhuận</small><b>—</b>`)

	// Câu chuyện 2.5: dòng chưa có giá vốn (món chưa có giá vốn bình quân) bán tháng 11.
	p := int64(120000)
	if _, err := sales.Create(context.Background(), f.s.DB, chuUser(t, f.s), time.Date(2026, 11, 20, 9, 0, 0, 0, vnZone), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: f.pb, Qty: units.MustDecimal("1"), Price: &p}}, Cash: 120000}); err != nil {
		t.Fatal(err)
	}
	_, body = get(f.owner, "/reports/profit", url.Values{"from": {"2026-11-01"}, "to": {"2026-11-30"}})
	mustHave(t, "chưa có giá vốn", body, "data-no-cost", "1 dòng chưa có giá vốn, doanh thu 120.000", "—")

	code, body = get(f.owner, "/reports/profit", url.Values{"by": {"day"}, "from": {"2026-12-09"}, "to": {"2026-12-11"}}, "HX-Request", "true")
	if code != http.StatusOK || strings.Contains(body, "<html") || !strings.Contains(body, `id="rp-body"`) {
		t.Fatalf("htmx đổi gộp theo phải chỉ trả phần thân: %d\n%s", code, body)
	}
	mustHave(t, "theo ngày", body, "9/12", "10/12", "11/12")

	code, body = get(f.owner, "/reports/profit", url.Values{"from": {"2026-12-10"}, "to": {"2026-12-09"}})
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, `role="alert"`) || !strings.Contains(body, "Đến ngày trước từ ngày") {
		t.Errorf("đến trước từ: %d", code)
	}
	if code, _ := get(f.cashier, "/reports/profit", nil); code != http.StatusForbidden {
		t.Errorf("thu ngân vào báo cáo: %d, muốn 403", code)
	}
}

