package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 4 trên web: danh sách đơn còn nợ, lập phiếu thu (contracts/man-hinh.md "GET /sales/debts",
// "POST /sales/{id}/receipts"; tiêu chí 4.5–4.8; BH-02).

// debtOrder lưu một đơn SH-2X4-12 khách cần trả due, trả trước cash tiền mặt, lúc at.
func debtOrder(t *testing.T, s *Server, at time.Time, due, cash int64) *sales.Order {
	t.Helper()
	id := productID(t, s, "SH-2X4-12")
	o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), at, sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: id, Qty: units.MustDecimal("1"), Price: &due}}, Cash: cash})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestUS4_DanhSachNoQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	a := debtOrder(t, s, time.Date(2026, 12, 15, 23, 30, 0, 0, vnZone), 1284500, 500000)
	b := debtOrder(t, s, time.Date(2026, 12, 16, 8, 0, 0, 0, vnZone), 1000000, 0)
	paid := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 200000, 200000)

	code, body := get(staff, "/sales/debts", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /sales/debts: %d %s", code, body)
	}
	for _, want := range []string{a.Code, b.Code, "15/12/2026", "16/12/2026", "chu", "1.284.500", "500.000", "784.500",
		"1.000.000", "1.784.500"} {
		if !strings.Contains(body, want) {
			t.Errorf("danh sách nợ thiếu %q", want)
		}
	}
	if strings.Contains(body, paid.Code) {
		t.Errorf("đơn trả đủ %s vẫn trong danh sách nợ", paid.Code)
	}

	_, body = get(staff, "/sales/debts", url.Values{"from": {"2026-12-16"}, "to": {"2026-12-16"}})
	if strings.Contains(body, a.Code) || !strings.Contains(body, b.Code) {
		t.Errorf("lọc ngày 16 (giờ Việt Nam): phải có %s, không có %s", b.Code, a.Code)
	}
	if code, _ := get(staff, "/sales/debts", url.Values{"from": {"16/13/2026"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("ngày sai: %d, muốn 422", code)
	}

	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", "/sales/debts", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("chưa đăng nhập: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestUS4_PhieuThuQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	o := debtOrder(t, s, time.Now(), 1284500, 500000)
	path := fmt.Sprintf("/sales/%d/receipts", o.ID)

	rec := staff.do("POST", path, url.Values{"method": {"cash"}, "amount": {"300.000"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lập phiếu thu: %d %s", rec.Code, rec.Body.String())
	}
	got, err := sales.Get(context.Background(), s.DB, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Debt != 484500 || len(got.Receipts) != 1 || got.Receipts[0].CreatedByName != "thungan" ||
		got.Receipts[0].Method != sales.MethodCash {
		t.Fatalf("sau thu: nợ %d, phiếu %+v", got.Debt, got.Receipts)
	}

	// Gửi thẳng số sai hoặc quá nợ: 422 kèm lời báo, không ghi gì.
	for _, form := range []url.Values{
		{"method": {"transfer"}, "amount": {"484.501"}},
		{"method": {"cash"}, "amount": {"abc"}},
		{"method": {"cash"}, "amount": {""}},
		{"method": {"the"}, "amount": {"1.000"}},
	} {
		rec := staff.do("POST", path, form)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d, muốn 422", form, rec.Code)
		}
	}
	rec = staff.do("POST", path, url.Values{"method": {"transfer"}, "amount": {"484.501"}})
	if body := rec.Body.String(); !strings.Contains(body, "484.501") || !strings.Contains(body, "484.500") {
		t.Errorf("lời báo thu quá nợ thiếu số tiền: %s", body)
	}
	if got, _ := sales.Get(context.Background(), s.DB, o.ID); got.Debt != 484500 || len(got.Receipts) != 1 {
		t.Errorf("bị từ chối mà vẫn ghi: nợ %d, %d phiếu", got.Debt, len(got.Receipts))
	}

	if rec := staff.do("POST", "/sales/987654321/receipts", url.Values{"method": {"cash"}, "amount": {"1"}}); rec.Code != http.StatusNotFound {
		t.Errorf("đơn không có: %d, muốn 404", rec.Code)
	}
	anon := &client{t: t, srv: s}
	if rec := anon.do("POST", path, url.Values{"method": {"cash"}, "amount": {"1"}}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("chưa đăng nhập: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}
