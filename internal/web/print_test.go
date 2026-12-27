package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/bankacct"
	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
	"thuantien/internal/vietqr"
)

// Câu chuyện 5: in hóa đơn mẫu mặc định (contracts/phieu-in.md; tiêu chí 5.1, 5.2, 5.4; BH-12).

const noBankInfo = "Chưa có thông tin tài khoản để tạo mã QR"

func setSetting(t *testing.T, s *Server, key, value string) {
	t.Helper()
	if err := settings.Set(context.Background(), s.DB, chuUser(t, s), key, value); err != nil {
		t.Fatalf("thiết lập %s: %v", key, err)
	}
}

// setBank nhập tài khoản nhận chuyển khoản giả (mặc định trống từ 23/12/2026; số thật không nằm trong repo).
// setBank: tài khoản mặc định Sacombank 0123456789 (từ 009: tài khoản ngân hàng thay ba ô bank.* thiết lập).
func setBank(t *testing.T, s *Server) {
	t.Helper()
	addBank(t, s, "STB", "0123456789", "")
}

// clearBank: thôi dùng mọi tài khoản ngân hàng (cửa hàng chưa có tài khoản).
func clearBank(t *testing.T, s *Server) {
	t.Helper()
	list, err := bankacct.Active(context.Background(), s.DB)
	if err != nil {
		t.Fatal(err)
	}
	for i := len(list) - 1; i >= 0; i-- { // mặc định đứng đầu danh sách: thôi dùng sau cùng
		if err := bankacct.Deactivate(context.Background(), s.DB, chuUser(t, s), list[i].ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUS5_AC1(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	setSetting(t, s, settings.KeyStoreName, "Cửa hàng VLXD Thuận Tiến") // mặc định trống từ 0.8.0 (đặc tả 007 7.2)
	setSetting(t, s, settings.KeyStoreAddress, "Châu Phú, An Giang")
	setSetting(t, s, settings.KeyStorePhone, "0299 000 000")
	disc, orderDisc := int64(10000), int64(5000)
	o, err := sales.Create(context.Background(), s.DB, chuUser(t, s), time.Date(2026, 12, 18, 14, 5, 0, 0, vnZone), sales.OrderInput{
		Lines:     []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("2.5"), Disc: &disc, Note: "cắt đôi"}},
		OrderDisc: &orderDisc,
		Charges:   []sales.ChargeInput{{Name: "Phí giao", Amount: 30000}},
		Note:      "giao chiều",
		Cash:      500000,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/sales/%d/print", o.ID)
	code, body := get(staff, path, nil)
	if code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, code, body)
	}
	// 2,5 × (120.000 − 10.000) = 275.000; − 5.000 + 30.000.
	for _, want := range []string{"Cửa hàng VLXD Thuận Tiến", "Châu Phú, An Giang", "0299 000 000",
		"HÓA ĐƠN BÁN HÀNG", o.Code, "18/12/2026 14:05", "chu", "Khách lẻ",
		"STT", "Mã hàng", "Tên hàng", "ĐVT", "SL", "Đơn giá", "Giảm", "Thành tiền",
		"SH-2X4-12", "2,5", "120.000", "10.000", "275.000", "cắt đôi",
		"Tổng tiền hàng", "Giảm giá đơn", "5.000", "Phí giao", "30.000",
		"Khách cần trả", money.Format(o.AmountDue), "Tiền mặt", money.Format(o.PaidCash), "Tiền thối", money.Format(o.ChangeGiven),
		"giao chiều", `src="/static/print.js"`, "size: A4"} {
		if !strings.Contains(body, want) {
			t.Errorf("phiếu in thiếu %q", want)
		}
	}
	if strings.Contains(body, "data-payload") || strings.Contains(body, noBankInfo) || strings.Contains(body, "In lại") {
		t.Error("đơn trả đủ, in lần đầu: không có QR, không có dòng thiếu tài khoản, không có \"In lại\"")
	}
	for _, zero := range []string{"Chuyển khoản", "Còn nợ", "Làm tròn"} {
		if strings.Contains(body, zero) {
			t.Errorf("dòng bằng 0 (%s) không in", zero)
		}
	}
	if strings.Contains(body, `<nav`) {
		t.Error("trang in không có menu")
	}

	setSetting(t, s, settings.KeyPaper, settings.PaperA5)
	if _, body := get(staff, path, nil); !strings.Contains(body, "size: A5") {
		t.Error("đổi khổ A5 mà trang in chưa đổi")
	}

	if code, _ := get(staff, "/sales/987654321/print", nil); code != http.StatusNotFound {
		t.Errorf("đơn không có: %d, muốn 404", code)
	}
	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", path, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("chưa đăng nhập: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestUS5_AC2(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	o := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)
	path := fmt.Sprintf("/sales/%d/print", o.ID)

	// Chưa có tài khoản ngân hàng: không QR, có dòng nhắc.
	_, body := get(staff, path, nil)
	if strings.Contains(body, "data-payload") || !strings.Contains(body, noBankInfo) {
		t.Errorf("chưa có tài khoản: phải không có QR và có %q", noBankInfo)
	}

	// Tài khoản mặc định ở ngân hàng không tạo được QR (009 câu chuyện 1.4): vẫn không QR.
	addBank(t, s, "VTLMONEY", "0123456789", "")
	if _, body = get(staff, path, nil); strings.Contains(body, "data-payload") || !strings.Contains(body, noBankInfo) {
		t.Errorf("ngân hàng không QR: phải không có QR và có %q", noBankInfo)
	}
	clearBank(t, s)
	setBank(t, s)
	_, body = get(staff, path, nil)
	want := vietqr.Payload("970403", "0123456789", 400000, o.Code)
	if !strings.Contains(body, `data-payload="`+want+`"`) {
		t.Errorf("QR phải mang chuỗi %s", want)
	}
	for _, w := range []string{"Sacombank", "0123456789", "CUA HANG THUAN TIEN", "400.000", "Nội dung: " + o.Code} {
		if !strings.Contains(body, w) {
			t.Errorf("cạnh QR thiếu %q", w)
		}
	}
	if strings.Contains(body, noBankInfo) {
		t.Error("đủ thông tin mà vẫn in dòng thiếu tài khoản")
	}

	// Thu đủ: không còn QR.
	if _, err := sales.AddReceipt(context.Background(), s.DB, chuUser(t, s), time.Date(2026, 12, 17, 9, 0, 0, 0, vnZone), o.ID,
		sales.ReceiptInput{Method: sales.MethodCash, Amount: 400000}); err != nil {
		t.Fatal(err)
	}
	if _, body = get(staff, path, nil); strings.Contains(body, "data-payload") || strings.Contains(body, noBankInfo) {
		t.Error("đơn đã trả đủ thì không có QR")
	}
}

func TestUS5_AC4(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	setBank(t, s)
	o := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)
	rec := staff.do("POST", fmt.Sprintf("/sales/%d/receipts", o.ID), url.Values{"method": {"transfer"}, "amount": {"150.000"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("thu thêm: %d %s", rec.Code, rec.Body.String())
	}
	_, body := get(staff, fmt.Sprintf("/sales/%d/print", o.ID), url.Values{"reprint": {"1"}})
	for _, w := range []string{"In lại", "HÓA ĐƠN BÁN HÀNG", "TN000001", "150.000", "250.000",
		`data-payload="` + vietqr.Payload("970403", "0123456789", 250000, o.Code) + `"`} {
		if !strings.Contains(body, w) {
			t.Errorf("in lại thiếu %q", w)
		}
	}
}

// Khung chi tiết đơn mở được trang in lại (tiêu chí 9.14: nút In là "In lại"; in lần đầu ở màn hình bán hàng).
func TestUS5_NutInTrenTrangDon(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	o := debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)
	_, body := get(staff, fmt.Sprintf("/sales/%d", o.ID), nil, hxReq, "true")
	for _, w := range []string{fmt.Sprintf(`href="/sales/%d/print?reprint=1"`, o.ID)} {
		if !strings.Contains(body, w) {
			t.Errorf("trang đơn thiếu %s", w)
		}
	}
}
