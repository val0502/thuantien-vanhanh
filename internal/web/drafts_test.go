package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/pricing"
	"thuantien/internal/sales"
)

// Câu chuyện 10 trên web: trang tạm đơn nháp, phiếu tạm tính, thanh toán (contracts/man-hinh.md các địa
// chỉ /drafts…; contracts/phieu-in.md "Phiếu tạm tính"; BH-02).

var draftLoc = regexp.MustCompile(`^/drafts/([0-9]+)$`)

// newDraftWeb tạo nháp qua POST /drafts, trả đường dẫn /drafts/{id}.
func newDraftWeb(t *testing.T, c *client) string {
	t.Helper()
	rec := c.do("POST", "/drafts", url.Values{})
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || !draftLoc.MatchString(loc) {
		t.Fatalf("POST /drafts: %d %s", rec.Code, loc)
	}
	return loc
}

// draftWithPrice: SH-2X4-12 cây giá lẻ 120.000.
func draftWithPrice(t *testing.T) (*Server, *client, *client, int64) {
	t.Helper()
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	p := int64(120000)
	if err := pricing.Set(context.Background(), s.DB, pricing.Op{User: chuUser(t, s)}, id,
		[]pricing.UnitPriceInput{{UnitID: 0, Price: &p}}, nil); err != nil {
		t.Fatal(err)
	}
	return s, owner, staff, id
}

// sellDraftPath: /drafts/{id} → /sell/draft/{id} (mảnh nháp; trang tạm bỏ theo FR-087).
func sellDraftPath(path string) string { return "/sell/draft/" + strings.TrimPrefix(path, "/drafts/") }

func draftOf(t *testing.T, s *Server, path string) *sales.Draft {
	t.Helper()
	var id int64
	fmt.Sscanf(strings.TrimPrefix(path, "/drafts/"), "%d", &id)
	d, err := sales.GetDraft(context.Background(), s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestUS10_NhapQuaWeb(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path := newDraftWeb(t, staff)

	rec := staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"22"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path {
		t.Fatalf("thêm dòng: %d %s %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	d := draftOf(t, s, path)
	if len(d.Lines) != 1 || d.Totals.AmountDue != 2640000 {
		t.Fatalf("nháp = %d dòng, tổng %d; muốn 1, 2.640.000", len(d.Lines), d.Totals.AmountDue)
	}
	line := fmt.Sprintf("%s/lines/%d", path, d.Lines[0].ID)

	// FR-087: trang tạm bỏ; mảnh nháp của màn hình Bán hàng.
	code, body := get(staff, sellDraftPath(path), nil)
	if code != http.StatusOK {
		t.Fatalf("GET nháp: %d", code)
	}
	for _, want := range []string{"SH-2X4-12", "120.000", "2.640.000", `action="` + path + `/pay"`, `action="` + path + `/print"`} {
		if !strings.Contains(body, want) && !strings.Contains(body, strings.Replace(want, "action", "href", 1)) {
			t.Errorf("trang nháp thiếu %q", want)
		}
	}

	// Sửa dòng: số lượng kiểu Việt Nam, giảm đồng, ghi chú.
	rec = staff.do("POST", line, url.Values{"qty": {"20,5"}, "disc": {"10.000"}, "line_note": {"cắt đôi"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sửa dòng: %d %s", rec.Code, rec.Body.String())
	}
	if d := draftOf(t, s, path); d.Lines[0].Amount != 2255000 || d.Lines[0].Note != "cắt đôi" {
		t.Errorf("sau sửa: %+v; muốn 20,5 × 110.000 = 2.255.000", d.Lines[0])
	}
	// Số sai: 422, nháp giữ giá trị cũ.
	for _, form := range []url.Values{{"qty": {"abc"}}, {"qty": {"0"}}, {"qty": {"1"}, "disc": {"200.000"}}, {"qty": {"1"}, "price": {"1"}, "disc": {"1"}}} {
		if rec := staff.do("POST", line, form); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("sửa dòng %v: %d, muốn 422", form, rec.Code)
		}
	}
	if d := draftOf(t, s, path); d.Lines[0].Amount != 2255000 {
		t.Errorf("bị từ chối mà nháp vẫn đổi: %+v", d.Lines[0])
	}

	// Phần đơn: giảm %, hai khoản thu khác, ghi chú.
	rec = staff.do("POST", path, url.Values{"order_disc_pct": {"2"}, "charge_name": {"Phí giao", "Bốc xếp"},
		"charge_amount": {"50.000", "20.000"}, "note": {"giao chiều"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("sửa phần đơn: %d %s", rec.Code, rec.Body.String())
	}
	// 2.255.000 − 45.100 + 70.000 = 2.279.900.
	if d := draftOf(t, s, path); d.Totals.AmountDue != 2279900 || len(d.Charges) != 2 || d.Note != "giao chiều" {
		t.Errorf("phần đơn: %+v, %+v, %q", d.Totals, d.Charges, d.Note)
	}
	if rec := staff.do("POST", path, url.Values{"order_disc": {"1"}, "order_disc_pct": {"1"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("giảm đơn cả đồng lẫn %%: %d, muốn 422", rec.Code)
	}
	if rec := staff.do("POST", path, url.Values{"charge_name": {"Phí giao"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("thu khác thiếu số tiền: %d, muốn 422", rec.Code)
	}

	// Danh sách nháp (FR-087: "Nháp chờ" của màn hình Bán hàng).
	code, body = get(staff, "/sell/waiting", nil)
	if code != http.StatusOK || !strings.Contains(body, "Nháp "+strings.TrimPrefix(path, "/drafts/")+"</b>") ||
		!strings.Contains(body, "thungan") || !strings.Contains(body, "2.279.900") {
		t.Errorf("danh sách nháp: %d\n%s", code, body)
	}

	// Dòng bỏ, rồi thêm lại để thanh toán.
	if rec := staff.do("POST", line+"/delete", nil); rec.Code != http.StatusSeeOther || len(draftOf(t, s, path).Lines) != 0 {
		t.Errorf("bỏ dòng: %d", rec.Code)
	}
	if rec := staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"0"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("thêm số lượng 0: %d, muốn 422", rec.Code)
	}
	staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}})
	// 120.000 − 2% (2.400) + 70.000 = 187.600.

	// Thanh toán: chuyển khoản vượt → 422, nháp giữ nguyên; được → 303 tới /sales/{id}; lần hai cùng hóa đơn.
	if rec := staff.do("POST", path+"/pay", url.Values{"transfer": {"187.601"}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "187.601") {
		t.Errorf("chuyển khoản vượt: %d %s", rec.Code, rec.Body.String())
	}
	if d := draftOf(t, s, path); d.Status != sales.DraftOpen {
		t.Error("bị từ chối mà nháp đã đổi trạng thái")
	}
	rec = staff.do("POST", path+"/pay", url.Values{"cash": {"200.000"}})
	loc := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || !regexp.MustCompile(`^/sales/[0-9]+$`).MatchString(loc) {
		t.Fatalf("thanh toán: %d %s %s", rec.Code, loc, rec.Body.String())
	}
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"200.000"}}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != loc {
		t.Errorf("thanh toán lần hai: %d %s, muốn %s", rec.Code, rec.Header().Get("Location"), loc)
	}
	d = draftOf(t, s, path)
	o, err := sales.Get(context.Background(), s.DB, *d.OrderID)
	if err != nil || o.AmountDue != 187600 || o.PaidCash != 187600 || o.ChangeGiven != 12400 || o.Seller != "thungan" {
		t.Errorf("hóa đơn = %+v, %v", o, err)
	}
	if _, body := get(staff, "/sell/waiting", nil); strings.Contains(body, "Nháp "+strings.TrimPrefix(path, "/drafts/")+"</b>") {
		t.Error("nháp đã thanh toán vẫn trong danh sách")
	}
	// Mở lại nháp đã thanh toán: mảnh hóa đơn đó.
	if code, body := get(staff, sellDraftPath(path), nil); code != http.StatusOK || !strings.Contains(body, `data-doc="sale" data-id="`+strings.TrimPrefix(loc, "/sales/")+`"`) {
		t.Errorf("mở nháp đã thanh toán: %d, muốn mảnh hóa đơn %s", code, loc)
	}
}

// 10.3: phiếu tạm tính có chữ "PHIẾU TẠM TÍNH - CHƯA THANH TOÁN", số nháp, dòng hàng, tổng tới "Khách cần
// trả"; không mã đơn, không QR, không phần đã trả, còn nợ; in nhiều lần, nháp vẫn sửa được.
func TestUS10_AC3_PhieuTamTinh(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path := newDraftWeb(t, staff)
	staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"22"}})
	staff.do("POST", path, url.Values{"charge_name": {"Phí giao"}, "charge_amount": {"50.000"}, "note": {"giao chiều"}})
	for i := 0; i < 2; i++ {
		code, body := get(staff, path+"/print", nil)
		if code != http.StatusOK {
			t.Fatalf("in tạm tính: %d", code)
		}
		for _, want := range []string{"PHIẾU TẠM TÍNH - CHƯA THANH TOÁN", "Nháp #" + strings.TrimPrefix(path, "/drafts/"), "thungan",
			"SH-2X4-12", "cây", "22", "120.000", "2.640.000", "Phí giao", "50.000", "Khách cần trả", "2.690.000", "giao chiều",
			"/static/print.js", "size: A4"} {
			if !strings.Contains(body, want) {
				t.Errorf("phiếu tạm tính thiếu %q", want)
			}
		}
		for _, bad := range []string{"BH0", "<svg", "Đã trả", "Còn nợ", "Tiền thối", "nav-items"} {
			if strings.Contains(body, bad) {
				t.Errorf("phiếu tạm tính không được có %q", bad)
			}
		}
	}
	if rec := staff.do("POST", path, url.Values{"note": {"sửa sau khi in"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("sửa nháp sau khi in: %d", rec.Code)
	}
	if code, _ := get(staff, "/static/print.js", nil); code != http.StatusOK {
		t.Errorf("/static/print.js: %d", code)
	}
	_ = s
}

// Quyền: nhân viên gửi thẳng sửa, xóa, thanh toán nháp của chủ → 403, không đổi gì; chủ xóa nháp nhân
// viên được; nháp không có → 404.
func TestUS10_QuyenNhapQuaWeb(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	op := newDraftWeb(t, owner)
	owner.do("POST", op+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}})
	ln := fmt.Sprintf("%s/lines/%d", op, draftOf(t, s, op).Lines[0].ID)
	for _, r := range []struct {
		path string
		form url.Values
	}{
		{op + "/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}}},
		{ln, url.Values{"qty": {"5"}}},
		{ln + "/delete", nil},
		{op, url.Values{"note": {"x"}}},
		{op + "/pay", url.Values{"cash": {"1"}}},
		{op + "/delete", nil},
	} {
		if rec := staff.do("POST", r.path, r.form); rec.Code != http.StatusForbidden {
			t.Errorf("nhân viên POST %s: %d, muốn 403", r.path, rec.Code)
		}
	}
	if d := draftOf(t, s, op); d.Status != sales.DraftOpen || len(d.Lines) != 1 || d.Note != "" {
		t.Errorf("bị từ chối mà nháp vẫn đổi: %+v", d)
	}
	// Nhân viên vẫn xem được nháp người khác.
	if code, _ := get(staff, sellDraftPath(op), nil); code != http.StatusOK {
		t.Errorf("nhân viên xem nháp của chủ: %d", code)
	}

	sp := newDraftWeb(t, staff)
	if rec := owner.do("POST", sp+"/delete", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/drafts" {
		t.Errorf("chủ xóa nháp nhân viên: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if code, _ := get(staff, sellDraftPath(sp), nil); code != http.StatusGone {
		t.Errorf("nháp đã xóa: %d, muốn 410", code)
	}
	if code, _ := get(staff, "/sell/draft/987654321", nil); code != http.StatusGone && code != http.StatusNotFound {
		t.Errorf("nháp không có: %d, muốn 410 hoặc 404", code)
	}
	if _, body := get(staff, "/", nil); !strings.Contains(body, `href="/sell"`) {
		t.Error("trang chính thiếu liên kết /sell")
	}
	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", "/drafts", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("chưa đăng nhập: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}
