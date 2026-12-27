package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

// specs/008-so-dia-chi-giao câu chuyện 2: mục Địa chỉ giao trong khung chi tiết khách; thêm, sửa, xóa; nhật ký [GH-08].
func TestGH8_Web_KhungKhach(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	ctx := context.Background()
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019", Address: "Ấp Hòa Bình"})
	b := newCustomer(t, s, customers.Input{Name: "Chủ nhà B", Phone: "0900 000 029"})
	detail := fmt.Sprintf("/customers/%d", a.ID)
	base := detail + "/addresses"

	// 2.1: sổ trống.
	_, body := get(staff, detail, nil, hxSell...)
	if !strings.Contains(body, "Địa chỉ giao (0)") || !strings.Contains(body, "Chưa có địa chỉ giao nào.") || !strings.Contains(body, "+ Thêm địa chỉ giao") {
		t.Errorf("sổ trống:\n%s", body)
	}
	if strings.Index(body, "Địa chỉ giao (0)") < strings.Index(body, "Đơn còn nợ") {
		t.Error("mục Địa chỉ giao phải sau Đơn còn nợ")
	}

	// 2.4: thêm từ khung khách → trả khung chi tiết có dòng mới; thiếu ô thì báo, giữ chữ đã gõ.
	rec := staff.do("POST", base, url.Values{"address": {"Tổ 5, ấp Vĩnh Lợi"}, "phone": {"0900 000 789"}, "sec": {"1"}}, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Địa chỉ giao (1)") || !strings.Contains(rec.Body.String(), "Đã thêm vào sổ địa chỉ của "+a.Code) {
		t.Errorf("thêm ở khung khách: %d\n%s", rec.Code, rec.Body.String())
	}
	rec = staff.do("POST", base, url.Values{"address": {"Nhà con gái"}, "phone": {""}, "sec": {"1"}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Ghi địa chỉ và số điện thoại người nhận") || !strings.Contains(rec.Body.String(), `>Nhà con gái</textarea>`) {
		t.Errorf("thêm thiếu SĐT: %d\n%s", rec.Code, rec.Body.String())
	}
	if _, _, err := delivery.AddAddress(ctx, s.DB, chuUser(t, s), a.ID, "Công trình chợ mới", "0900 000 456"); err != nil {
		t.Fatal(err)
	}
	list, _ := delivery.Book(ctx, s.DB, a.ID, "")
	var v5, cho delivery.Address
	for _, x := range list {
		switch x.Address {
		case "Tổ 5, ấp Vĩnh Lợi":
			v5 = x
		case "Công trình chợ mới":
			cho = x
		}
	}
	if v5.ID == 0 || cho.ID == 0 {
		t.Fatalf("sổ: %+v", list)
	}

	// 2.1, 2.7: bảng có hai dòng, nút Sửa, Xóa; địa chỉ của khách không nằm trong bảng.
	_, body = get(staff, detail, nil, hxSell...)
	sec := body[strings.Index(body, "Địa chỉ giao (2)"):]
	if !strings.Contains(sec, "Tổ 5, ấp Vĩnh Lợi") || !strings.Contains(sec, "0900 000 456") || !strings.Contains(sec, "chưa dùng") ||
		strings.Count(sec, `data-addr-edit="`) != 2 || strings.Count(sec, "data-addr-del") != 2 || strings.Contains(sec, "địa chỉ của khách") {
		t.Errorf("mục Địa chỉ giao:\n%s", sec)
	}

	// 2.2: sửa trùng dòng khác → báo, không đổi.
	edit := func(id int64, addr, phone string) *httptest.ResponseRecorder {
		return staff.do("POST", fmt.Sprintf("%s/%d", base, id), url.Values{"address": {addr}, "phone": {phone}}, hxSell...)
	}
	rec = edit(cho.ID, "tổ 5,  ẤP VĨNH LỢI", "0900 000 456")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Địa chỉ này đã có trong sổ") {
		t.Errorf("sửa trùng: %d\n%s", rec.Code, rec.Body.String())
	}
	if l, _ := delivery.Book(ctx, s.DB, a.ID, "chợ mới"); len(l) != 1 {
		t.Error("sửa trùng mà dòng đã đổi")
	}
	rec = edit(cho.ID, "Công trình chợ mới, đầu hẻm 3", "0900 000 457")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Công trình chợ mới, đầu hẻm 3") || !strings.Contains(rec.Body.String(), "Đã sửa địa chỉ giao") {
		t.Errorf("sửa: %d\n%s", rec.Code, rec.Body.String())
	}

	// Dòng của khách khác: 404 (sửa, xóa).
	if rec := staff.do("POST", fmt.Sprintf("/customers/%d/addresses/%d", b.ID, v5.ID), url.Values{"address": {"x"}, "phone": {"1"}}, hxSell...); rec.Code != http.StatusNotFound {
		t.Errorf("sửa dòng khách khác: %d", rec.Code)
	}
	if rec := staff.do("POST", fmt.Sprintf("/customers/%d/addresses/%d/delete", b.ID, v5.ID), nil, hxSell...); rec.Code != http.StatusNotFound {
		t.Errorf("xóa dòng khách khác: %d", rec.Code)
	}

	// 2.3: xóa → mất khỏi sổ.
	rec = staff.do("POST", fmt.Sprintf("%s/%d/delete", base, v5.ID), nil, hxSell...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Địa chỉ giao (1)") || strings.Contains(rec.Body.String(), "data-a=\"Tổ 5, ấp Vĩnh Lợi\"") {
		t.Errorf("xóa: %d\n%s", rec.Code, rec.Body.String())
	}

	// 2.6: nhật ký khách có "Địa chỉ giao" (thêm, sửa từ → sang, xóa).
	_, body = get(staff, detail, nil, hxSell...)
	log := body[strings.Index(body, "Nhật ký"):]
	for _, want := range []string{"Địa chỉ giao: Công trình chợ mới · 0900 000 456 → Công trình chợ mới, đầu hẻm 3 · 0900 000 457", "Tổ 5, ấp Vĩnh Lợi · 0900 000 789"} {
		if !strings.Contains(log, want) {
			t.Errorf("nhật ký thiếu %q:\n%s", want, log)
		}
	}
	if auditFieldLabel(delivery.AuditField) != "Địa chỉ giao" {
		t.Errorf("trang Nhật ký: nhãn %q", auditFieldLabel(delivery.AuditField))
	}

	// Thủ kho: không sửa, xóa được.
	kho := loginRole(t, s, "kho8", auth.RoleStorekeeper)
	if rec := kho.do("POST", fmt.Sprintf("%s/%d/delete", base, cho.ID), nil, hxSell...); rec.Code != http.StatusForbidden {
		t.Errorf("thủ kho xóa: %d", rec.Code)
	}
}

// specs/008-so-dia-chi-giao câu chuyện 3: khung Sửa trên thẻ Chờ giao dùng ô bấm, khung chọn; lưu thì địa chỉ vào sổ [GH-08].
func TestGH8_Web_ChoGiaoSua(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019"})
	_, trip := shipSale(t, s, staff, pid, a.ID, "own", "120.000")
	_, dlg := get(staff, fmt.Sprintf("/deliveries/trip/%d/edit", trip), nil, hxSell...)
	if !strings.Contains(dlg, `type="hidden" name="address" value="Ấp 3, gần cầu sắt"`) || !strings.Contains(dlg, fmt.Sprintf(`data-addr-box data-cust="%d" data-code="%s"`, a.ID, a.Code)) || strings.Contains(dlg, "data-addr-picks") {
		t.Errorf("khung Sửa của khách có mã:\n%s", dlg)
	}
	// 3.2: lưu địa chỉ mới (gõ khác hoa thường địa chỉ có sẵn thì không thêm dòng).
	rec := staff.do("POST", fmt.Sprintf("/deliveries/%d/edit", trip), url.Values{"method": {"own"}, "address": {"Nhà con gái, ấp Bình Hòa"}, "phone": {"0900 000 321"}, "date": {s.Now().Format("2006-01-02")}}, hxSell...)
	if rec.Code != http.StatusOK {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	if l, _ := delivery.Book(context.Background(), s.DB, a.ID, "bình hòa"); len(l) != 1 || l[0].Phone != "0900 000 321" {
		t.Errorf("sổ sau khi sửa ở Chờ giao: %+v", l)
	}
	// Khách lẻ: ô gõ nhiều dòng, không có ô bấm.
	_, trip2 := shipSale(t, s, staff, pid, 0, "own", "120.000")
	_, dlg = get(staff, fmt.Sprintf("/deliveries/trip/%d/edit", trip2), nil, hxSell...)
	if !strings.Contains(dlg, `<textarea name="address"`) || strings.Contains(dlg, "data-addr-box") {
		t.Errorf("khung Sửa khách lẻ:\n%s", dlg)
	}
}
