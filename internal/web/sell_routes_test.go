package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// T084: các route màn hình bán hàng (contracts/man-hinh.md "Màn hình bán hàng"; câu chuyện 11). Kiểm ở mức
// HTTP: quyền, mảnh trả về cho htmx, mã trạng thái; giao diện kiểm ở test trình duyệt.

// sellServer: máy chủ thử có danh mục mẫu thật (họ NANO9-FX35 bán theo mét).
func sellServer(t *testing.T) (*Server, *client, *client) {
	t.Helper()
	s, owner, staff := newTestServer(t)
	testkit.LoadSample(t, s.DB, catalog.Op{ActorID: chuUser(t, s).ID})
	return s, owner, staff
}

var hxSell = []string{"HX-Request", "true"}

// docOf trả loại và mã của mảnh chứng từ (<section class="doc" data-doc=… data-id=…>); rỗng nếu không phải mảnh.
func docOf(body string) (kind, id string) {
	i := strings.Index(body, `<section class="doc"`)
	if i < 0 {
		return "", ""
	}
	tag := body[i : i+strings.Index(body[i:], ">")]
	attr := func(name string) string {
		j := strings.Index(tag, name+`="`)
		if j < 0 {
			return ""
		}
		v := tag[j+len(name)+2:]
		return v[:strings.Index(v, `"`)]
	}
	return attr("data-doc"), attr("data-id")
}

func draftNum(t *testing.T, path string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(strings.TrimPrefix(path, "/drafts/"), 10, 64)
	if err != nil {
		t.Fatalf("đường dẫn nháp %q", path)
	}
	return id
}

// Chưa đăng nhập: trang về /login; mảnh (htmx) trả 401 kèm HX-Redirect. Bắt: route mới quên kiểm đăng nhập.
func TestUS11_Sell_PhaiDangNhap(t *testing.T) {
	s, _, _ := newTestServer(t)
	anon := &client{t: t, srv: s}
	for _, p := range []string{"/sell", "/sell/draft/1", "/sell/sale/1", "/sell/returns/1", "/sell/return?order=1",
		"/sell/open?code=BH1", "/sell/pick", "/sell/waiting", "/sell/browse", "/sell/product/1"} {
		if rec := anon.do("GET", p, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
			t.Errorf("GET %s chưa đăng nhập: %d %q", p, rec.Code, rec.Header().Get("Location"))
		}
		if rec := anon.do("GET", p, nil, hxSell...); rec.Code != http.StatusUnauthorized || rec.Header().Get("HX-Redirect") != "/login" {
			t.Errorf("GET %s htmx chưa đăng nhập: %d", p, rec.Code)
		}
	}
	for _, p := range []string{"/drafts/1/lines/1/product", "/drafts/1/lines/1/pieces", "/drafts/1/lines/1/unit"} {
		if rec := anon.do("POST", p, url.Values{}); rec.Code != http.StatusSeeOther {
			t.Errorf("POST %s chưa đăng nhập: %d", p, rec.Code)
		}
	}
}

// 11.1: trang /sell đủ khung (menu, thanh tab, vùng làm việc, sell.js), có mã tài khoản để nhớ tab theo
// tài khoản (11.2); menu có "Bán hàng" trỏ /sell (T085).
func TestUS11_Sell_Trang(t *testing.T) {
	s, _, staff := newTestServer(t)
	code, body := get(staff, "/sell", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /sell: %d", code)
	}
	var uid int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM users WHERE username = 'thungan'`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`id="tabs"`, `id="work"`, `/static/sell.js`, fmt.Sprintf(`data-user="%d"`, uid), `href="/sell"`, "Bán hàng"} {
		if !strings.Contains(body, w) {
			t.Errorf("trang /sell thiếu %s", w)
		}
	}
}

// Mảnh nháp (11.6): đang soạn → mảnh nháp; đã thanh toán → mảnh hóa đơn; đã xóa, hết hạn → 410; không có,
// mã sai → 404. Mảnh không có khung trang (không <html>). Bắt: trả cả trang cho htmx; nháp hết hạn vẫn mở.
func TestUS11_Sell_ManhNhap(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	ctx := context.Background()
	open := draftNum(t, newDraftWeb(t, staff))
	code, body := get(staff, fmt.Sprintf("/sell/draft/%d", open), nil, hxSell...)
	if k, id := docOf(body); code != http.StatusOK || k != "draft" || id != strconv.FormatInt(open, 10) || strings.Contains(body, "<html") {
		t.Errorf("nháp đang soạn: %d, mảnh %q %q, có <html>=%v", code, k, id, strings.Contains(body, "<html"))
	}

	paid := draftNum(t, newDraftWeb(t, staff))
	staff.do("POST", fmt.Sprintf("/drafts/%d/lines", paid), url.Values{"product": {itoa(pid)}, "unit": {"0"}, "qty": {"1"}})
	o, err := sales.Pay(ctx, s.DB, chuUser(t, s), time.Now(), paid, sales.Payment{Cash: 120000})
	if err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, fmt.Sprintf("/sell/draft/%d", paid), nil, hxSell...)
	if k, id := docOf(body); k != "sale" || id != strconv.FormatInt(o.ID, 10) {
		t.Errorf("nháp đã thanh toán: mảnh %q %q, muốn hóa đơn %d", k, id, o.ID)
	}

	gone := draftNum(t, newDraftWeb(t, staff))
	if err := sales.DeleteDraft(ctx, s.DB, chuUser(t, s), time.Now(), gone); err != nil {
		t.Fatal(err)
	}
	old := draftNum(t, newDraftWeb(t, staff))
	if tag, err := s.DB.Exec(ctx, `UPDATE sale_drafts SET updated_at = now() - interval '8 days' WHERE id = $1`, old); err != nil || tag.RowsAffected() != 1 {
		t.Fatal(err)
	}
	for name, id := range map[string]int64{"đã xóa": gone, "hết hạn": old} {
		code, body := get(staff, fmt.Sprintf("/sell/draft/%d", id), nil, hxSell...)
		if code != http.StatusGone || !strings.Contains(body, fmt.Sprintf("Nháp %d", id)) {
			t.Errorf("nháp %s: %d %q; muốn 410 và lời báo nêu Nháp %d", name, code, body, id)
		}
	}
	// Review phase 23/12/2026: sửa, thanh toán nháp đã xóa, hết hạn (gửi kèm HX-Request) cũng 410 kèm lời báo,
	// không 404 (màn hình đóng tab, báo; 404 thì vùng làm việc hiện "404 page not found").
	pid = productID(t, s, "SH-2X4-12")
	for name, id := range map[string]int64{"đã xóa": gone, "hết hạn": old} {
		p := fmt.Sprintf("/drafts/%d", id)
		for _, c := range []struct {
			path string
			form url.Values
		}{{p, url.Values{"note": {"x"}}}, {p + "/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}}},
			{p + "/pay", url.Values{"cash": {"1"}}}} {
			rec := staff.do("POST", c.path, c.form, hxSell...)
			if rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), fmt.Sprintf("Nháp %d", id)) {
				t.Errorf("POST %s (nháp %s): %d; muốn 410 và lời báo", c.path, name, rec.Code)
			}
		}
	}
	// Review phase: sửa nháp vừa thanh toán (máy khác, hoặc F9 rồi sửa ngay): trả mảnh hóa đơn kèm lời báo
	// phần sửa không lưu, mã 422 (không im lặng bỏ).
	paidPath := newDraftWeb(t, staff)
	staff.do("POST", paidPath+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"1"}})
	if rec := staff.do("POST", paidPath+"/pay", url.Values{"cash": {"1.000.000"}}, hxSell...); rec.Code != http.StatusOK {
		t.Fatalf("thanh toán: %d", rec.Code)
	}
	rec := staff.do("POST", paidPath, url.Values{"note": {"sửa muộn"}}, hxSell...)
	if b := rec.Body.String(); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, `data-doc="sale"`) || !strings.Contains(b, "không lưu") {
		t.Errorf("sửa nháp đã thanh toán: %d; muốn 422, mảnh hóa đơn, lời báo phần sửa không lưu", rec.Code)
	}
	for _, p := range []string{"/sell/draft/999999", "/sell/draft/abc", "/sell/sale/999999", "/sell/returns/999999"} {
		if code, _ := get(staff, p, nil, hxSell...); code != http.StatusNotFound {
			t.Errorf("GET %s: %d, muốn 404", p, code)
		}
	}
}

// Hóa đơn, phiếu đổi trả (11.7, 11.9–11.11): mảnh hóa đơn chỉ xem; phiếu đổi trả mới cho đơn; đơn đã hủy
// không lập phiếu đổi trả (422); phiếu đã lưu mở được.
func TestUS11_Sell_HoaDonDoiTra(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()
	order10Clock(s)
	o := order10(t, s, 1000000)
	_, body := get(staff, fmt.Sprintf("/sell/sale/%d", o.ID), nil, hxSell...)
	if k, _ := docOf(body); k != "sale" || !strings.Contains(body, o.Code) {
		t.Errorf("mảnh hóa đơn: %q, có mã %v", k, strings.Contains(body, o.Code))
	}
	_, body = get(staff, fmt.Sprintf("/sell/return?order=%d", o.ID), nil, hxSell...)
	if k, _ := docOf(body); k != "return-new" || !strings.Contains(body, o.Code) {
		t.Errorf("phiếu đổi trả mới: %q", k)
	}
	r, err := sales.CreateReturn(ctx, s.DB, chuUser(t, s), s.Now(), o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}}})
	if err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, fmt.Sprintf("/sell/returns/%d", r.ID), nil, hxSell...)
	if k, id := docOf(body); k != "return" || id != strconv.FormatInt(r.ID, 10) || !strings.Contains(body, r.Code) {
		t.Errorf("phiếu đổi trả đã lưu: %q %q", k, id)
	}
	c := order10(t, s, 0)
	if _, err := sales.Cancel(ctx, s.DB, chuUser(t, s), time.Now(), c.ID, sales.CancelInput{Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	if code, _ := get(staff, fmt.Sprintf("/sell/return?order=%d", c.ID), nil, hxSell...); code != http.StatusUnprocessableEntity {
		t.Errorf("phiếu đổi trả cho đơn đã hủy: %d, muốn 422", code)
	}
	if code, _ := get(staff, "/sell/return?order=999999", nil, hxSell...); code != http.StatusNotFound {
		t.Errorf("phiếu đổi trả cho đơn không có: %d, muốn 404", code)
	}
}

// 11.9: ô Mở đơn: mã BH, TR, chữ thường, bỏ số 0 đầu; không có hoặc mã lạ: 404. Bắt: so khớp một phần (BH1
// mở BH000010); TR mở nhầm đơn gốc.
func TestUS11_Sell_MoDon(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	order10Clock(s)
	var orders []*sales.Order
	for i := 0; i < 10; i++ {
		orders = append(orders, order10(t, s, 1000000))
	}
	r, err := sales.CreateReturn(context.Background(), s.DB, chuUser(t, s), s.Now(), orders[9].ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: orders[9].Lines[0].ID, Qty: units.MustDecimal("1")}}})
	if err != nil {
		t.Fatal(err)
	}
	type hit struct {
		Type string `json:"type"`
		ID   int64  `json:"id"`
	}
	for q, want := range map[string]hit{
		"BH000001": {"sale", orders[0].ID}, "bh1": {"sale", orders[0].ID}, " Bh10 ": {"sale", orders[9].ID},
		"000010": {"sale", orders[9].ID}, "tr1": {"return", r.ID}, r.Code: {"return", r.ID},
	} {
		rec := staff.do("GET", "/sell/open?code="+url.QueryEscape(q), nil)
		var got hit
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got != want {
			t.Errorf("mở %q: %d %s, muốn %+v", q, rec.Code, rec.Body.String(), want)
		}
	}
	for _, q := range []string{"", "BH11", "TR2", "XX1", "BH", "abc", "BH-1"} {
		if rec := staff.do("GET", "/sell/open?code="+url.QueryEscape(q), nil); rec.Code != http.StatusNotFound {
			t.Errorf("mở %q: %d, muốn 404", q, rec.Code)
		}
	}
}

// 11.4: Nháp chờ liệt kê nháp đang soạn của mọi thu ngân, trừ nháp đang mở ở máy này (open=), có "còn N
// ngày"; không có nháp đã thanh toán, đã xóa. Bắt: chỉ liệt kê nháp của mình; bỏ sót tham số open.
func TestUS11_Sell_NhapCho(t *testing.T) {
	s, owner, staff, _ := draftWithPrice(t)
	a := draftNum(t, newDraftWeb(t, staff))
	b := draftNum(t, newDraftWeb(t, owner))
	c := draftNum(t, newDraftWeb(t, staff))
	if err := sales.DeleteDraft(context.Background(), s.DB, chuUser(t, s), time.Now(), c); err != nil {
		t.Fatal(err)
	}
	_, body := get(staff, "/sell/waiting", url.Values{"open": {fmt.Sprint(a)}}, hxSell...)
	if strings.Contains(body, fmt.Sprintf(`data-draft="%d"`, a)) || !strings.Contains(body, fmt.Sprintf(`data-draft="%d"`, b)) ||
		strings.Contains(body, fmt.Sprintf(`data-draft="%d"`, c)) || !strings.Contains(body, "còn 6 ngày") { // vừa tạo: 6 ngày 23 giờ…, ngày làm tròn xuống (timeLeft)
		t.Errorf("Nháp chờ (mở %d ở máy này): %s", a, body)
	}
	_, body = get(staff, "/sell/waiting", url.Values{"open": {"x,,"}}, hxSell...)
	if !strings.Contains(body, fmt.Sprintf(`data-draft="%d"`, a)) {
		t.Error("open sai dạng phải bỏ qua, không lỗi")
	}
}

// Sửa nháp qua htmx (contracts: gửi kèm HX-Request thì trả mảnh): thêm dòng, quy cách, đổi đơn vị, đổi mẫu
// trả 200 + mảnh nháp; lỗi dữ liệu 422 + mảnh nháp có lời báo; không có HX-Request thì vẫn 303 như trang
// tạm. Bắt: route mới quên nhánh htmx; lỗi trả cả trang.
func TestUS11_Sell_SuaNhapHtmx(t *testing.T) {
	s, _, staff := sellServer(t)
	path := newDraftWeb(t, staff)
	id := draftNum(t, path)
	p394, a803 := productID(t, s, "NANO9-394"), productID(t, s, "NANO9-A803")
	rec := staff.do("POST", path+"/lines", url.Values{"product": {itoa(p394)}, "unit": {"0"}, "qty": {"1"}}, hxSell...)
	if k, _ := docOf(rec.Body.String()); rec.Code != http.StatusOK || k != "draft" {
		t.Fatalf("thêm dòng htmx: %d %q", rec.Code, k)
	}
	if rec := staff.do("POST", path+"/lines", url.Values{"product": {itoa(p394)}, "unit": {"0"}, "qty": {"1"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("thêm dòng không htmx: %d, muốn 303", rec.Code)
	}
	line := mustDraft(t, s, id).Lines[0].ID
	lp := fmt.Sprintf("%s/lines/%d", path, line)

	// Quy cách: các ô lặp; số lẻ dấu phẩy.
	rec = staff.do("POST", lp+"/pieces", url.Values{"kind": {"len", "len"}, "len": {"3,3", "1.5"}, "wid": {"", ""}, "hei": {"", ""},
		"count": {"8", "4"}, "label": {"", ""}}, hxSell...)
	if k, _ := docOf(rec.Body.String()); rec.Code != http.StatusOK || k != "draft" {
		t.Fatalf("quy cách htmx: %d %q %s", rec.Code, k, rec.Body.String())
	}
	if l := mustDraft(t, s, id).Lines[0]; len(l.Pieces) != 2 || l.Qty.Cmp(units.MustDecimal("32.4")) != 0 {
		t.Errorf("quy cách: %d đoạn, số lượng %v", len(l.Pieces), l.Qty)
	}
	if !strings.Contains(rec.Body.String(), "3,3m × 8") {
		t.Error("mảnh nháp không hiện quy cách dưới tên hàng")
	}
	rec = staff.do("POST", lp+"/pieces", url.Values{"kind": {"len"}, "len": {"0"}, "count": {"1"}}, hxSell...)
	if k, _ := docOf(rec.Body.String()); rec.Code != http.StatusUnprocessableEntity || k != "draft" || !strings.Contains(rec.Body.String(), "lớn hơn 0") {
		t.Errorf("quy cách sai htmx: %d %q", rec.Code, k)
	}
	// Đổi mẫu.
	rec = staff.do("POST", lp+"/product", url.Values{"product": {itoa(a803)}}, hxSell...)
	if rec.Code != http.StatusOK || mustDraft(t, s, id).Lines[0].ProductCode != "NANO9-A803" {
		t.Errorf("đổi mẫu: %d", rec.Code)
	}
	rec = staff.do("POST", lp+"/product", url.Values{"product": {itoa(productID(t, s, "SH-3X6-12"))}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "cùng họ") {
		t.Errorf("đổi mẫu khác họ: %d", rec.Code)
	}
	// Đổi đơn vị sang tấm: bỏ quy cách, mảnh báo.
	p, _ := catalog.GetProductByCode(context.Background(), s.DB, "NANO9-A803")
	var tam int64
	for _, u := range p.Units {
		if u.Unit == "tấm" {
			tam = u.ID
		}
	}
	rec = staff.do("POST", lp+"/unit", url.Values{"unit": {itoa(tam)}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "bỏ quy cách") || len(mustDraft(t, s, id).Lines[0].Pieces) != 0 {
		t.Errorf("đổi đơn vị: %d, báo bỏ quy cách=%v", rec.Code, strings.Contains(rec.Body.String(), "bỏ quy cách"))
	}
	for name, form := range map[string]url.Values{"đơn vị chữ": {"unit": {"x"}}, "mẫu chữ": {"product": {"x"}}} {
		target := lp + "/unit"
		if _, ok := form["product"]; ok {
			target = lp + "/product"
		}
		if rec := staff.do("POST", target, form, hxSell...); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, muốn 422", name, rec.Code)
		}
	}
	// Thanh toán qua htmx trả mảnh hóa đơn.
	rec = staff.do("POST", path+"/pay", url.Values{"cash": {"10.000.000"}}, hxSell...)
	if k, _ := docOf(rec.Body.String()); rec.Code != http.StatusOK || k != "sale" {
		t.Errorf("thanh toán htmx: %d %q", rec.Code, k)
	}
}
