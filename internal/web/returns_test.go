package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Câu chuyện 6 trên web: trang trả hàng, lưu phiếu trả, in phiếu trả, đổi hàng qua thanh toán nháp
// (contracts/man-hinh.md; contracts/phieu-in.md "Phiếu trả"; tiêu chí 6.1–6.9).

// order10: 10 cây SH-2X4-12 × 100.000 = 1.000.000, khách trả cash.
func order10(t *testing.T, s *Server, cash int64) *sales.Order {
	t.Helper()
	price := int64(100000)
	o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: productID(t, s, "SH-2X4-12"), Qty: units.MustDecimal("10"), Price: &price}}, Cash: cash})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestUS6_TraHangQuaWeb(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	o := order10(t, s, 1000000)
	path := fmt.Sprintf("/sales/%d", o.ID)
	line := fmt.Sprint(o.Lines[0].ID)

	if _, body := get(owner, path, nil); !strings.Contains(body, `href="`+path+`/return"`) {
		t.Error("trang đơn thiếu link trả hàng")
	}
	code, body := get(owner, path+"/return", nil)
	if code != http.StatusOK {
		t.Fatalf("GET trang trả hàng: %d", code)
	}
	for _, w := range []string{o.Code, "SH-2X4-12", `name="line" value="` + line + `"`, `name="qty"`, "10", `action="` + path + `/returns"`} {
		if !strings.Contains(body, w) {
			t.Errorf("trang trả hàng thiếu %q", w)
		}
	}
	// Mặc định chỉ chủ trả: nhân viên gửi thẳng thì 403.
	if rec := staff.do("POST", path+"/returns", url.Values{"line": {line}, "qty": {"1"}}); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên trả hàng: %d, muốn 403", rec.Code)
	}
	// Sai: quá số, chưa chọn hàng, số sai: 422 trên trang trả hàng.
	for _, form := range []url.Values{{"line": {line}, "qty": {"11"}}, {"line": {line}, "qty": {""}}, {"line": {line}, "qty": {"abc"}},
		{"line": {line}, "qty": {"1"}, "refund_cash": {"x"}}} {
		if rec := owner.do("POST", path+"/returns", form); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `action="`+path+`/returns"`) {
			t.Errorf("trả %v: %d, muốn 422 trên trang trả hàng", form, rec.Code)
		}
	}
	rec := owner.do("POST", path+"/returns", url.Values{"line": {line}, "qty": {"2,5"}, "refund_transfer": {"250.000"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path {
		t.Fatalf("trả hàng: %d %s %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	got, _ := sales.Get(context.Background(), s.DB, o.ID)
	if len(got.Returns) != 1 {
		t.Fatalf("đơn có %d phiếu trả, muốn 1", len(got.Returns))
	}
	rpath := fmt.Sprintf("/returns/%d/print", got.Returns[0].ID)
	if _, body := get(owner, path, nil); !strings.Contains(body, "TR000001") || !strings.Contains(body, `href="`+rpath+`"`) {
		t.Error("trang đơn thiếu phiếu trả và link in")
	}

	// 6.9: phiếu in đủ trường.
	setSetting(t, s, settings.KeyStoreAddress, "Châu Phú, An Giang")
	code, body = get(staff, rpath, nil)
	if code != http.StatusOK {
		t.Fatalf("GET %s: %d", rpath, code)
	}
	for _, w := range []string{"Cửa hàng VLXD Thuận Tiến", "Châu Phú, An Giang", "PHIẾU TRẢ HÀNG", "TR000001", "chu", o.Code,
		"16/12/2026 09:00", "STT", "Mã hàng", "Tên hàng", "ĐVT", "SL trả", "Giá bán thực", "Tiền trả", "SH-2X4-12", "2,5",
		"100.000", "250.000", "Tổng tiền hàng trả", "Chuyển khoản", `src="/static/print.js"`, "size: A4"} {
		if !strings.Contains(body, w) {
			t.Errorf("phiếu trả in thiếu %q", w)
		}
	}
	for _, zero := range []string{"Phí trả hàng", "Làm tròn", "Trừ nợ đơn gốc", "Để trừ vào đơn mới", "Lý do"} {
		if strings.Contains(body, zero) {
			t.Errorf("dòng bằng 0 %q vẫn in", zero)
		}
	}
	if code, _ := get(staff, "/returns/987654321/print", nil); code != http.StatusNotFound {
		t.Errorf("phiếu trả không có: %d, muốn 404", code)
	}
}

// 6.8 qua web: phiếu trả giữ tiền, thanh toán nháp bằng mã phiếu trả.
func TestUS6_DoiHangQuaWeb(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	o := order10(t, s, 1000000)
	path := fmt.Sprintf("/sales/%d", o.ID)
	rec := owner.do("POST", path+"/returns", url.Values{"line": {fmt.Sprint(o.Lines[0].ID)}, "qty": {"1"}, "credit": {"100.000"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("trả hàng giữ tiền: %d %s", rec.Code, rec.Body.String())
	}
	d := newDraftWeb(t, staff)
	staff.do("POST", d+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"2"}}) // 240.000
	if _, body := get(staff, d, nil); !strings.Contains(body, `name="return_code"`) {
		t.Error("ô thanh toán thiếu mã phiếu trả")
	}
	if rec := staff.do("POST", d+"/pay", url.Values{"return_code": {"TR999999"}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "TR999999") {
		t.Errorf("mã phiếu trả không có: %d", rec.Code)
	}
	rec = staff.do("POST", d+"/pay", url.Values{"return_code": {"TR000001"}, "cash": {"140.000"}})
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || !regexp.MustCompile(`^/sales/[0-9]+$`).MatchString(loc) {
		t.Fatalf("thanh toán đổi hàng: %d %s %s", rec.Code, loc, rec.Body.String())
	}
	_, body := get(staff, loc, nil)
	for _, w := range []string{"Trừ tiền trả hàng", "TR000001", "100.000"} {
		if !strings.Contains(body, w) {
			t.Errorf("trang đơn đổi thiếu %q", w)
		}
	}
	_, body = get(staff, loc+"/print", nil)
	if !strings.Contains(body, "Trừ tiền trả hàng TR000001") || strings.Contains(body, "Còn nợ") {
		t.Error("hóa đơn đổi phải in dòng \"Trừ tiền trả hàng TR000001\" và không còn nợ")
	}
}
