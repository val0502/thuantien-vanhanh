package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
	"thuantien/internal/vietqr"
)

// Câu chuyện 6 trên web: trang đổi trả, lưu phiếu đổi trả, in phiếu (contracts/man-hinh.md; contracts/phieu-in.md
// "Phiếu đổi trả"; tiêu chí 6.1–6.14, sửa 20/12/2026).

// order10At: lúc lập các đơn order10. order10Clock đặt đồng hồ máy chủ một ngày sau đó, trong hạn trả hàng 7
// ngày: trước 24/12/2026 các test trả hàng dùng giờ thật nên tới ngày 24/12 thì đơn quá hạn (anh Dũng đồng ý
// sửa 24/12/2026).
var order10At = time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone)

func order10Clock(s *Server) { s.Now = func() time.Time { return order10At.Add(24 * time.Hour) } }

// order10: 10 cây SH-2X4-12 × 100.000 = 1.000.000, khách trả cash.
func order10(t *testing.T, s *Server, cash int64) *sales.Order {
	t.Helper()
	return order10For(t, s, cash, 0)
}

// order10For như order10, đơn của khách custID (0: khách lẻ). Khách lẻ đổi hàng phải trả đủ (đặc tả 003 câu
// chuyện 10): test kiểm nợ phần trả thêm dùng đơn có khách (anh Dũng đồng ý sửa test 24/12/2026).
func order10For(t *testing.T, s *Server, cash, custID int64) *sales.Order {
	t.Helper()
	price := int64(100000)
	o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), order10At, sales.OrderInput{CustomerID: custID,
		Lines: []sales.LineInput{{ProductID: productID(t, s, "SH-2X4-12"), Qty: units.MustDecimal("10"), Price: &price}}, Cash: cash})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestUS6_TraHangQuaWeb(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	order10Clock(s)
	o := order10(t, s, 1000000)
	path := fmt.Sprintf("/sales/%d", o.ID)
	line := fmt.Sprint(o.Lines[0].ID)

	// FR-087: khung chi tiết đơn có nút Đổi trả (màn hình bán hàng); phiếu lập trên mảnh đổi trả của /sell.
	if _, body := get(owner, path, nil, hxReq, "true"); !strings.Contains(body, fmt.Sprintf(`href="/sell?mo=return-%d"`, o.ID)) {
		t.Error("khung đơn thiếu nút đổi trả")
	}
	code, body := get(owner, fmt.Sprintf("/sell/return?order=%d", o.ID), nil, hxReq, "true")
	if code != http.StatusOK {
		t.Fatalf("GET mảnh trả hàng: %d", code)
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
	if _, body := get(owner, path, nil, hxReq, "true"); !strings.Contains(body, "TR000001") || !strings.Contains(body, fmt.Sprintf(`data-xem="return-%d"`, got.Returns[0].ID)) {
		t.Error("khung đơn thiếu phiếu trả")
	}
	if _, body := get(owner, fmt.Sprintf("/returns/%d", got.Returns[0].ID), nil, hxReq, "true"); !strings.Contains(body, `href="`+rpath+`"`) {
		t.Error("khung phiếu trả thiếu link in")
	}

	// 6.9: phiếu in đủ trường.
	setSetting(t, s, settings.KeyStoreName, "Cửa hàng VLXD Thuận Tiến") // mặc định trống từ 0.8.0 (đặc tả 007 7.2)
	setSetting(t, s, settings.KeyStoreAddress, "Châu Phú, An Giang")
	code, body = get(staff, rpath, nil)
	if code != http.StatusOK {
		t.Fatalf("GET %s: %d", rpath, code)
	}
	for _, w := range []string{"Cửa hàng VLXD Thuận Tiến", "Châu Phú, An Giang", "PHIẾU TRẢ HÀNG", "TR000001", "chu", o.Code,
		"16/12/2026 09:00", "STT", "Mã hàng", "Tên hàng", "ĐVT", "SL trả", "Giá bán thực", "Tiền trả", "SH-2X4-12", "2,5",
		"100.000", "250.000", "Tổng tiền hàng trả", "Chuyển khoản", "Còn nợ của đơn gốc", `src="/static/print.js"`, "size: A4"} {
		if !strings.Contains(body, w) {
			t.Errorf("phiếu trả in thiếu %q", w)
		}
	}
	for _, zero := range []string{"Phí trả hàng", "Điều chỉnh", "Trừ nợ đơn gốc", "Hàng mới", "Khách trả thêm", "PHIẾU ĐỔI TRẢ", "Lý do", "data-payload"} {
		if strings.Contains(body, zero) {
			t.Errorf("dòng bằng 0 %q vẫn in", zero)
		}
	}
	if code, _ := get(staff, "/returns/987654321/print", nil); code != http.StatusNotFound {
		t.Errorf("phiếu trả không có: %d, muốn 404", code)
	}
}

// 6.9, 6.12–6.14 qua web: đổi 2 cây (200.000) lấy 5 cây mới (500.000), khách đưa 100.000 → trả thêm 300.000,
// nợ đơn gốc 200.000; phiếu in có hàng mới, khách trả thêm, còn nợ đơn gốc kèm QR; hàng mới trả lại được;
// thanh toán nháp không còn ô mã phiếu trả.
func TestUS6_DoiTraQuaWeb(t *testing.T) {
	s, owner, staff, pid := draftWithPrice(t)
	order10Clock(s)
	o := order10For(t, s, 1000000, newCustomer(t, s, customers.Input{Name: "Khách đổi hàng", Phone: "0915 000 038"}).ID)
	path := fmt.Sprintf("/sales/%d", o.ID)
	line := fmt.Sprint(o.Lines[0].ID)
	// Mảnh đổi trả: có ô tìm hàng mới; chọn hàng mới đắt hơn hàng trả thì có ô tiền khách trả thêm.
	retURL := fmt.Sprintf("/sell/return?order=%d", o.ID)
	if _, body := get(owner, retURL, nil, hxReq, "true"); !strings.Contains(body, `data-find`) {
		t.Error("mảnh đổi trả thiếu ô tìm hàng mới")
	}
	rec := owner.do("POST", retURL, url.Values{"line": {line}, "qty": {"2"}, "new_code": {"SH-2X4-12"}, "new_unit": {""},
		"new_qty": {"5"}, "new_price": {"100.000"}}, hxReq, "true")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `name="cash"`) {
		t.Errorf("đổi sang hàng đắt hơn: %d, thiếu ô khách trả thêm", rec.Code)
	}
	for _, form := range []url.Values{
		{"line": {line}, "qty": {"2"}, "new_code": {"KHONG-CO"}, "new_unit": {""}, "new_qty": {"1"}, "new_price": {""}},
		{"line": {line}, "qty": {"2"}, "new_code": {"SH-2X4-12"}, "new_unit": {"thùng"}, "new_qty": {"1"}, "new_price": {""}},
		{"line": {line}, "qty": {"2"}, "new_code": {"SH-2X4-12"}, "new_unit": {""}, "new_qty": {"x"}, "new_price": {""}},
	} {
		if rec := owner.do("POST", path+"/returns", form); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("hàng mới sai %v: %d, muốn 422", form, rec.Code)
		}
	}
	rec = owner.do("POST", path+"/returns", url.Values{"line": {line}, "qty": {"2"}, "cash": {"100.000"},
		"new_code": {"SH-2X4-12", ""}, "new_unit": {"", ""}, "new_qty": {"5", ""}, "new_price": {"100.000", ""}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path {
		t.Fatalf("lập phiếu đổi: %d %s %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	got, _ := sales.Get(context.Background(), s.DB, o.ID)
	if got.Debt != 200000 || len(got.Returns) != 1 {
		t.Fatalf("đơn gốc nợ %d, %d phiếu; muốn 200.000, 1", got.Debt, len(got.Returns))
	}
	ret, _ := sales.GetReturn(context.Background(), s.DB, got.Returns[0].ID)
	if _, body := get(owner, path, nil, hxReq, "true"); !strings.Contains(body, "TR000001") || !strings.Contains(body, "trả thêm 300.000") {
		t.Error("khung đơn thiếu phiếu đổi trả và số khách trả thêm")
	}
	// Hàng mới hiện trong mảnh đổi trả để trả tiếp (6.12).
	if _, body := get(owner, retURL, nil, hxReq, "true"); !strings.Contains(body, `name="line" value="`+fmt.Sprint(ret.NewLines[0].ID)+`"`) {
		t.Error("mảnh đổi trả thiếu hàng mới của phiếu trước")
	}

	setBank(t, s)
	_, body := get(staff, fmt.Sprintf("/returns/%d/print", ret.ID), nil)
	for _, w := range []string{"PHIẾU ĐỔI TRẢ HÀNG", "TR000001", o.Code, "Hàng mới", "Tiền hàng mới", "500.000", "Khách trả thêm",
		"300.000", "Còn nợ của đơn gốc", "200.000",
		`data-payload="` + vietqr.Payload("970403", "0123456789", 200000, o.Code) + `"`} {
		if !strings.Contains(body, w) {
			t.Errorf("phiếu đổi trả in thiếu %q", w)
		}
	}

	d := newDraftWeb(t, staff)
	staff.do("POST", d+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"2"}})
	if _, body := get(staff, d, nil); strings.Contains(body, `name="return_code"`) {
		t.Error("thanh toán nháp còn ô mã phiếu trả")
	}
}
