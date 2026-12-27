package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/delivery"
)

// specs/008-so-dia-chi-giao câu chuyện 1 tiêu chí 3–8: danh sách sổ (lọc), thêm địa chỉ từ khung chọn [GH-08].
func TestGH8_Web_DanhSachVaThem(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp Hòa Bình"})
	base := fmt.Sprintf("/customers/%d/addresses", a.ID)

	add := func(addr, phone string) (int, string, string) {
		rec := staff.do("POST", base, url.Values{"address": {addr}, "phone": {phone}}, hxSell...)
		return rec.Code, rec.Header().Get("Content-Type"), rec.Body.String()
	}
	code, ct, body := add("  Công trình nhà kho,   ấp Bình Phú ", "0900 000 456")
	var got struct {
		Address, Phone, Message string
		Dup                     bool
	}
	if code != http.StatusOK || !strings.HasPrefix(ct, "application/json") || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("thêm: %d %s %s", code, ct, body)
	}
	if got.Address != "Công trình nhà kho, ấp Bình Phú" || got.Phone != "0900 000 456" || got.Dup || got.Message != "Đã thêm vào sổ địa chỉ của "+a.Code {
		t.Errorf("kết quả thêm: %+v", got)
	}
	code, _, body = add("CÔNG TRÌNH nhà kho, ấp bình phú", "0999")
	if code != http.StatusOK || json.Unmarshal([]byte(body), &got) != nil || !got.Dup || got.Phone != "0900 000 456" || got.Message != "Địa chỉ này đã có trong sổ, đã chọn" {
		t.Errorf("thêm trùng: %d %+v", code, got)
	}
	code, ct, body = add("Ấp 2", " ")
	if code != http.StatusUnprocessableEntity || !strings.HasPrefix(ct, "text/plain") || body != "Ghi địa chỉ và số điện thoại người nhận" {
		t.Errorf("thiếu ô: %d %s %q", code, ct, body)
	}
	if list, _ := delivery.Book(context.Background(), s.DB, a.ID, ""); len(list) != 2 {
		t.Errorf("sổ: %+v", list)
	}

	// Danh sách: mới trước, đủ chữ, số; dòng địa chỉ của khách; lọc theo chữ gõ.
	code, body = get(staff, base, nil, hxSell...)
	i, j := strings.Index(body, "Công trình nhà kho, ấp Bình Phú"), strings.Index(body, "Ấp Hòa Bình")
	if code != http.StatusOK || i < 0 || j < i || !strings.Contains(body, `data-p="0900 000 456"`) || !strings.Contains(body, "địa chỉ của khách") || !strings.Contains(body, "chưa dùng") {
		t.Errorf("danh sách:\n%s", body)
	}
	_, body = get(staff, base, url.Values{"q": {"  BÌNH   phú"}}, hxSell...)
	if !strings.Contains(body, "Công trình nhà kho") || strings.Contains(body, "Ấp Hòa Bình") {
		t.Errorf("lọc bình phú:\n%s", body)
	}
	_, body = get(staff, base, url.Values{"q": {"không có đâu"}}, hxSell...)
	if !strings.Contains(body, "Không có địa chỉ khớp") || strings.Contains(body, "data-a=") {
		t.Errorf("lọc không khớp:\n%s", body)
	}

	// Không có quyền Bán hàng: 403; khách không có: 404.
	kho := loginRole(t, s, "khogh8", auth.RoleStorekeeper)
	if rec := kho.do("POST", base, url.Values{"address": {"Ấp 9"}, "phone": {"1"}}, hxSell...); rec.Code != http.StatusForbidden {
		t.Errorf("thủ kho thêm: %d", rec.Code)
	}
	if code, _ := get(kho, base, nil, hxSell...); code != http.StatusForbidden {
		t.Errorf("thủ kho xem: %d", code)
	}
	if rec := staff.do("POST", "/customers/99999999/addresses", url.Values{"address": {"Ấp 9"}, "phone": {"1"}}, hxSell...); rec.Code != http.StatusNotFound {
		t.Errorf("thêm cho khách không có: %d", rec.Code)
	}
	if code, _ := get(staff, "/customers/99999999/addresses", nil, hxSell...); code != http.StatusNotFound {
		t.Errorf("xem khách không có: %d", code)
	}
}
