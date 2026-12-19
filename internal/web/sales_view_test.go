package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Câu chuyện 9 trên web: danh sách đơn, xem đơn (contracts/man-hinh.md "GET /sales", "GET /sales/{id}";
// tiêu chí 9.1, 9.2; BH-02).

func TestUS9_DanhSachDonQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	a := debtOrder(t, s, time.Date(2026, 12, 15, 9, 0, 0, 0, vnZone), 300000, 300000)
	b := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)

	code, body := get(staff, "/sales", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /sales: %d", code)
	}
	ia, ib := strings.Index(body, a.Code), strings.Index(body, b.Code)
	if ia < 0 || ib < 0 || ib > ia {
		t.Errorf("danh sách phải có %s rồi %s (mới nhất trước)", b.Code, a.Code)
	}
	for _, want := range []string{"16/12/2026", "chu", "500.000", "400.000", fmt.Sprintf(`href="/sales/%d"`, b.ID)} {
		if !strings.Contains(body, want) {
			t.Errorf("danh sách thiếu %q", want)
		}
	}
	_, body = get(staff, "/sales", url.Values{"status": {"debt"}})
	if strings.Contains(body, a.Code) || !strings.Contains(body, b.Code) {
		t.Errorf("lọc còn nợ: phải có %s, không có %s", b.Code, a.Code)
	}
	_, body = get(staff, "/sales", url.Values{"from": {"2026-12-15"}, "to": {"2026-12-15"}, "product": {"SH-2X4-12"}, "seller": {"chu"}, "code": {"BH"}})
	if !strings.Contains(body, a.Code) || strings.Contains(body, b.Code) {
		t.Errorf("lọc ngày 15: phải có %s, không có %s", a.Code, b.Code)
	}
	for _, q := range []url.Values{{"status": {"la"}}, {"from": {"15/12/2026"}}, {"page": {"x"}}, {"page": {"99999999999999999"}}, {"page": {"9000000000"}}} {
		if code, _ := get(staff, "/sales", q); code != http.StatusUnprocessableEntity {
			t.Errorf("lọc sai %v: %d, muốn 422", q, code)
		}
	}
	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", "/sales", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("chưa đăng nhập: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestUS9_XemDonQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	o := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)
	path := fmt.Sprintf("/sales/%d", o.ID)

	// Thu thêm ngay trên trang đơn: được thì về lại trang đơn; quá nợ thì 422 trên trang đơn.
	rec := staff.do("POST", path+"/receipts", url.Values{"method": {"transfer"}, "amount": {"150.000"}, "back": {"order"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path {
		t.Fatalf("thu thêm từ trang đơn: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	rec = staff.do("POST", path+"/receipts", url.Values{"method": {"cash"}, "amount": {"250.001"}, "back": {"order"}})
	if body := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "250.001") || !strings.Contains(body, o.Code) {
		t.Errorf("thu quá nợ từ trang đơn: %d %s", rec.Code, body)
	}

	code, body := get(staff, path, nil)
	if code != http.StatusOK {
		t.Fatalf("GET %s: %d", path, code)
	}
	for _, want := range []string{o.Code, "16/12/2026 09:00", "chu", "Khách lẻ", "Hoàn thành", "SH-2X4-12", "500.000",
		"Tiền mặt", "100.000", "TN000001", "thungan", "Chuyển khoản", "150.000", "Còn nợ", "250.000", "Nhật ký",
		`action="` + path + `/receipts"`} {
		if !strings.Contains(body, want) {
			t.Errorf("trang đơn thiếu %q", want)
		}
	}
	if code, _ := get(staff, "/sales/987654321", nil); code != http.StatusNotFound {
		t.Errorf("đơn không có: %d, muốn 404", code)
	}
	if code, _ := get(staff, "/sales/abc", nil); code != http.StatusNotFound {
		t.Errorf("mã số sai: %d, muốn 404", code)
	}
	if _, body := get(staff, "/", nil); !strings.Contains(body, `href="/sales"`) {
		t.Error("trang chính thiếu liên kết /sales")
	}
}
