package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/bankacct"
	"thuantien/internal/settings"
)

// addBank thêm tài khoản ngân hàng giả (số giả; số thật không nằm trong repo).
func addBank(t *testing.T, s *Server, code, no, label string) *bankacct.Account {
	t.Helper()
	a, err := bankacct.Add(context.Background(), s.DB, chuUser(t, s), bankacct.Input{BankCode: code, AccountNo: no, Holder: "CUA HANG THUAN TIEN", Label: label})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// specs/009-so-quy câu chuyện 1.1–1.5 [TC-01]: tab Tài khoản ngân hàng ở Thiết lập; thêm, trùng, ngân hàng không QR,
// mặc định, thôi dùng, dùng lại; thu ngân chỉ xem.
func TestTC9_Web_TaiKhoanNganHang(t *testing.T) {
	s, owner, cashier := newTestServer(t)
	code, body := get(owner, "/settings/banks", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /settings/banks: %d", code)
	}
	for _, want := range []string{`href="/settings/store"`, `href="/settings/sales"`, `class="on">Tài khoản ngân hàng`, "Chưa có tài khoản",
		`data-bank-pick`, `"code":"VCB"`, `"short":"Vietcombank"`, `name="account_no"`, `name="holder"`, `name="label"`, "+ Thêm tài khoản"} {
		if !strings.Contains(body, want) {
			t.Errorf("trang tài khoản ngân hàng thiếu %q", want)
		}
	}
	on := 0
	for _, p := range buildNav(siteMenu(false), ownerUser, "/settings/banks").Settings {
		if p.On && p.Label == "Thiết lập cửa hàng" {
			on++
		}
	}
	if on != 1 {
		t.Error("ở tab Tài khoản ngân hàng: ⚙ đánh dấu Thiết lập cửa hàng")
	}
	// Ba ô bank.* cũ không còn ở tab Cửa hàng (plan mục 9).
	if _, store := get(owner, "/settings/store", nil); strings.Contains(store, `name="`+settings.KeyBankAccount+`"`) || !strings.Contains(store, `href="/settings/banks"`) {
		t.Error("tab Cửa hàng: bỏ ô bank.*, có link sang tab Tài khoản ngân hàng")
	}

	type rec struct {
		Code           int
		Body, Location string
	}
	add := func(v url.Values) rec {
		r := owner.do("POST", "/settings/banks", v)
		return rec{r.Code, r.Body.String(), r.Header().Get("Location")}
	}
	if r := add(url.Values{"bank": {"VCB"}, "account_no": {"123"}, "holder": {"cửa hàng"}}); r.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(r.Body, "6 tới 19 chữ số") || !strings.Contains(r.Body, `value="123"`) || !strings.Contains(r.Body, `value="cửa hàng"`) {
		t.Errorf("số sai: %d", r.Code)
	}
	r := add(url.Values{"bank": {"VCB"}, "account_no": {"0000 1111 2222"}, "holder": {"cửa hàng thuận tiến"}, "label": {"VCB công ty"}})
	if r.Code != http.StatusSeeOther {
		t.Fatalf("thêm VCB: %d %s", r.Code, r.Body)
	}
	_, body = get(owner, "/settings/banks", nil)
	if !regexp.MustCompile(`(?s)data-acct="\d+".*Vietcombank.*0000 1111 2222.*CUA HANG THUAN TIEN.*VCB công ty.*mặc định`).MatchString(body) {
		t.Error("dòng VCB phải hiện ngân hàng, số chia nhóm, chủ viết hoa không dấu, tên gọi, mặc định")
	}
	if r := add(url.Values{"bank": {"VCB"}, "account_no": {"000011112222"}, "holder": {"X"}}); r.Code != http.StatusUnprocessableEntity || !strings.Contains(r.Body, "đã có") {
		t.Errorf("trùng: %d", r.Code)
	}
	r = add(url.Values{"bank": {"HSBC"}, "account_no": {"000099998888"}, "holder": {"CUA HANG"}})
	if r.Code != http.StatusSeeOther || !strings.Contains(r.Location, "warn=noqr") {
		t.Fatalf("thêm HSBC: %d %q", r.Code, r.Location)
	}
	if _, b := get(owner, r.Location, nil); !strings.Contains(b, "Ngân hàng này không tạo được mã QR") {
		t.Error("thêm HSBC phải báo không tạo được QR")
	}
	list, _ := bankacct.List(context.Background(), s.DB)
	if len(list) != 2 {
		t.Fatalf("có %d tài khoản", len(list))
	}
	vcb, hsbc := list[0], list[1]
	id := func(a bankacct.Account) string { return id64(a.ID) }

	// Thu ngân xem được, không có ô sửa; gửi thẳng: 403.
	if code, b := get(cashier, "/settings/banks", nil); code != http.StatusOK || strings.Contains(b, `name="account_no"`) || !strings.Contains(b, "0000 1111 2222") {
		t.Errorf("thu ngân xem: %d", code)
	}
	for _, p := range []string{"/settings/banks", "/settings/banks/" + id(hsbc) + "/default", "/settings/banks/" + id(vcb) + "/deactivate"} {
		if rec := cashier.do("POST", p, url.Values{"bank": {"VBA"}, "account_no": {"000011113333"}, "holder": {"A"}}); rec.Code != http.StatusForbidden {
			t.Errorf("thu ngân POST %s: %d", p, rec.Code)
		}
	}

	// Mặc định không thôi dùng được khi còn tài khoản khác.
	if rec := owner.do("POST", "/settings/banks/"+id(vcb)+"/deactivate", nil); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "đặt tài khoản khác làm mặc định trước") {
		t.Errorf("thôi dùng mặc định: %d", rec.Code)
	}
	for _, step := range []string{"/settings/banks/" + id(hsbc) + "/default", "/settings/banks/" + id(vcb) + "/deactivate"} {
		if rec := owner.do("POST", step, nil); rec.Code != http.StatusSeeOther {
			t.Fatalf("%s: %d %s", step, rec.Code, rec.Body.String())
		}
	}
	if got, _ := bankacct.Get(context.Background(), s.DB, vcb.ID); got.Active {
		t.Error("VCB phải thôi dùng")
	}
	_, body = get(owner, "/settings/banks", nil)
	if !strings.Contains(body, `action="/settings/banks/`+id(vcb)+`/reactivate"`) || !strings.Contains(body, "đã thôi dùng") {
		t.Error("tài khoản thôi dùng: ghi đã thôi dùng, có nút Dùng lại")
	}
	if rec := owner.do("POST", "/settings/banks/"+id(vcb)+"/reactivate", nil); rec.Code != http.StatusSeeOther {
		t.Errorf("dùng lại: %d", rec.Code)
	}
	// Sửa tên gọi.
	if rec := owner.do("POST", "/settings/banks/"+id(vcb), url.Values{"bank": {"VCB"}, "account_no": {"000011112222"}, "holder": {"CUA HANG"}, "label": {"VCB mới"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("sửa: %d %s", rec.Code, rec.Body.String())
	}
	if got, _ := bankacct.Get(context.Background(), s.DB, vcb.ID); got.Label != "VCB mới" {
		t.Errorf("sau sửa: %+v", got)
	}
	if rec := owner.do("POST", "/settings/banks/999999/default", nil); rec.Code != http.StatusNotFound {
		t.Errorf("không có tài khoản: %d", rec.Code)
	}
}
