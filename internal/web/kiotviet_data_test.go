package web

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/catalog"
	"thuantien/internal/legacy"
	"thuantien/internal/purchasing"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// specs/011-chuyen-du-lieu trên web: trang "Dữ liệu KiotViet" (/legacy) chỉ cho chủ (2.10): ngày chốt chuyển (4.1),
// nhập file mẫu (2.1, 2.6), so nợ với file khách (2.2), các lần nhập, danh sách lệch (T9); xem, in hóa đơn cũ (2.8).
func TestQT11_Web_DuLieuKiotViet(t *testing.T) {
	s, owner, staff := newTestServer(t)
	ctx := context.Background()
	var chu int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'chu'`).Scan(&chu); err != nil {
		t.Fatal(err)
	}
	testkit.LoadSample(t, s.DB, catalog.Op{ActorID: chu})
	if _, err := s.DB.Exec(ctx, `INSERT INTO customers (code, name, phone, created_at, created_by) VALUES ('KH000010', 'Khách', '0900 000 010', now(), $1)`, chu); err != nil {
		t.Fatal(err)
	}
	vn := legacy.VN
	file := func(orders ...legacy.Order) []byte {
		var buf bytes.Buffer
		if err := legacy.Write(&buf, &legacy.File{Orders: orders}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	good := legacy.Order{Code: "HD000101", At: time.Date(2026, 12, 20, 8, 30, 0, 0, vn), CustomerCode: "KH000010", Seller: "NV A",
		PriceList: "Bảng giá chung", GoodsTotal: 240000, Due: 240000, Cash: 100000,
		Lines: []legacy.Line{{ProductCode: "SH-2X4-12", Unit: "cây", Qty: units.MustDecimal("2"), UnitPrice: 120000, Amount: 240000}}}

	// 2.10: người không có quyền Sửa thiết lập không mở, không gửi được.
	if rec := staff.do("GET", "/legacy", nil); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên mở trang: %d", rec.Code)
	}
	if rec := staff.upload("/legacy/import", "file", "hd.xlsx", file(good)); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên gửi file: %d", rec.Code)
	}
	if rec := staff.do("POST", "/legacy/cutover", url.Values{"date": {"2027-01-05"}}); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên đặt ngày chốt: %d", rec.Code)
	}
	body := owner.do("GET", "/legacy", nil).Body.String()
	for _, want := range []string{"Dữ liệu KiotViet", "Ngày chốt chuyển", "Chưa đặt", `enctype="multipart/form-data"`, `action="/legacy/import"`, `action="/legacy/debts"`} {
		if !strings.Contains(body, want) {
			t.Errorf("trang thiếu %q", want)
		}
	}
	if !strings.Contains(owner.do("GET", "/settings/store", nil).Body.String(), `href="/legacy"`) {
		t.Error("tab Thiết lập cửa hàng thiếu Dữ liệu KiotViet")
	}

	// 4.1: đặt ngày chốt.
	rec := owner.do("POST", "/legacy/cutover", url.Values{"date": {"2027-01-05"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "05/01/2027") {
		t.Errorf("đặt ngày chốt: %d", rec.Code)
	}
	if rec := owner.do("POST", "/legacy/cutover", url.Values{"date": {"abc"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "phải là ngày") {
		t.Errorf("ngày sai: %d", rec.Code)
	}

	// 2.6: file có lỗi: báo dòng, không nhập gì.
	bad := good
	bad.Code, bad.CustomerCode = "HD000102", "KH999999"
	rec = owner.upload("/legacy/import", "file", "hd.xlsx", file(bad))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Hoa don dòng 2: không có mã khách KH999999") ||
		!strings.Contains(rec.Body.String(), "chưa nhập gì") {
		t.Errorf("file lỗi: %d", rec.Code)
	}
	if rec := owner.upload("/legacy/import", "file", "x.xlsx", []byte("khong phai excel")); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("file hỏng: %d", rec.Code)
	}

	// 2.1: nhập được, kết quả, lần nhập.
	rec = owner.upload("/legacy/import", "file", "hd.xlsx", file(good))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Thêm 1 hóa đơn") {
		t.Fatalf("nhập: %d", rec.Code)
	}
	body = owner.do("GET", "/legacy", nil).Body.String()
	if !strings.Contains(body, "hd.xlsx") {
		t.Error("các lần nhập thiếu file vừa nhập")
	}
	// T9: nhập lại có đơn đổi đã trả: danh sách lệch.
	changed := good
	changed.Cash = 240000
	owner.upload("/legacy/import", "file", "hd2.xlsx", file(changed))
	body = owner.do("GET", "/legacy", nil).Body.String()
	if !strings.Contains(body, "HD000101") || !strings.Contains(body, "đã trả 100.000") || !strings.Contains(body, "đã trả 240.000") {
		t.Error("danh sách lệch thiếu HD000101")
	}

	// 2.2: so nợ với file khách KiotViet.
	rec = owner.upload("/legacy/debts", "file", "kh.xlsx", custSheet(t, [][]string{{"Mã khách hàng", "Nợ cần thu hiện tại"}, {"KH000010", "100000"}}))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Lệch 1 khách") || !strings.Contains(rec.Body.String(), "KH000010") {
		t.Errorf("so nợ: %d", rec.Code)
	}

	// 2.8: xem hóa đơn cũ: nhãn, người bán chữ, bảng giá; in bản "Hóa đơn cũ KiotViet", không QR.
	var id int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM sale_orders WHERE code = 'HD000101'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	body = owner.do("GET", fmt.Sprintf("/sales/%d", id), nil, hxReq, "true").Body.String()
	for _, want := range []string{"Nhập từ KiotViet", "NV A", "Bảng giá chung"} {
		if !strings.Contains(body, want) {
			t.Errorf("xem đơn cũ thiếu %q", want)
		}
	}
	body = owner.do("GET", fmt.Sprintf("/sales/%d/print", id), nil).Body.String()
	if !strings.Contains(body, "HÓA ĐƠN CŨ KIOTVIET") || strings.Contains(body, `<div class="pay-qr">`) || strings.Contains(body, "Chưa có thông tin tài khoản") {
		t.Errorf("bản in hóa đơn cũ sai")
	}
}

// T7: nợ đầu kỳ nhà cung cấp ở trang NCC: chủ nhập (ngày, số nợ), một khoản; người không có quyền Sửa thiết lập không có nút, gửi bị chặn.
func TestQT11_Web_NoDauKyNCC(t *testing.T) {
	s, owner, staff := newTestServer(t)
	sup, err := purchasing.CreateSupplier(context.Background(), s.DB, chuUser(t, s), s.Now(), purchasing.SupplierInput{Name: "NCC cũ"})
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/suppliers/%d", sup.ID)
	if body := owner.do("GET", path, nil).Body.String(); !strings.Contains(body, `action="`+path+`/opening"`) {
		t.Error("trang NCC thiếu khung Nợ đầu kỳ cho chủ")
	}
	if rec := staff.do("POST", path+"/opening", url.Values{"day": {"2026-12-31"}, "amount": {"1.000.000"}}); rec.Code != http.StatusForbidden {
		t.Errorf("nhân viên nhập nợ đầu kỳ: %d", rec.Code)
	}
	if rec := owner.do("POST", path+"/opening", url.Values{"day": {"2026-12-31"}, "amount": {"abc"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("số nợ sai: %d", rec.Code)
	}
	rec := owner.do("POST", path+"/opening", url.Values{"day": {"2026-12-31"}, "amount": {"5.000.000"}, "note": {"theo sổ"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("nhập nợ đầu kỳ: %d %s", rec.Code, rec.Body.String())
	}
	body := owner.do("GET", path, nil).Body.String()
	if !strings.Contains(body, "Nợ đầu kỳ") || !strings.Contains(body, "5.000.000") || strings.Contains(body, `action="`+path+`/opening"`) {
		t.Error("trang NCC sau khi nhập: phải có dòng Nợ đầu kỳ 5.000.000, hết khung nhập")
	}
}
