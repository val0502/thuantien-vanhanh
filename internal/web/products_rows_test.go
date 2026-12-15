package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Tiêu chí 4.15: form thêm mở ra mỗi bảng 1 dòng, có nút thêm dòng, nút ✕ xám khi còn 1 dòng, không có
// cột Mã cũ; form sửa hiện đúng các dòng đang có; lưu lỗi vẽ lại đúng các dòng đã gửi.
func TestUS4_AC15_DongThuocTinhDonVi(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)

	_, body := get(owner, "/products/new", nil, hx...)
	if n := strings.Count(body, `name="attr_name"`); n != 1 {
		t.Errorf("form thêm: %d dòng thuộc tính, muốn 1", n)
	}
	if n := strings.Count(body, `name="unit_name"`); n != 1 {
		t.Errorf("form thêm: %d dòng đơn vị, muốn 1", n)
	}
	for _, want := range []string{`data-add-row="attr-rows"`, `data-add-row="unit-rows"`, "+ Thêm thuộc tính", "+ Thêm đơn vị"} {
		if !strings.Contains(body, want) {
			t.Errorf("form thêm thiếu %s", want)
		}
	}
	if n := strings.Count(body, `data-del-row disabled`); n != 2 {
		t.Errorf("form thêm: %d nút ✕ xám, muốn 2 (mỗi bảng 1)", n)
	}
	if strings.Contains(body, "Mã cũ</th>") {
		t.Errorf("form thêm không có cột Mã cũ")
	}

	id := productID(t, s, "SH-2X4-12") // 2 thuộc tính, 1 đơn vị "m" (mã cũ SH-2X4-12-MET)
	_, body = get(owner, fmt.Sprintf("/products/%d/edit", id), nil, hx...)
	if n := strings.Count(body, `name="attr_name"`); n != 2 {
		t.Errorf("form sửa: %d dòng thuộc tính, muốn 2", n)
	}
	if n := strings.Count(body, `name="unit_name"`); n != 1 {
		t.Errorf("form sửa: %d dòng đơn vị, muốn 1", n)
	}
	if !strings.Contains(body, "Mã cũ</th>") || !strings.Contains(body, "SH-2X4-12-MET") {
		t.Errorf("form sửa thiếu cột Mã cũ")
	}
	if strings.Count(body, `data-del-row disabled`) != 1 { // bảng đơn vị còn 1 dòng
		t.Errorf("form sửa: nút ✕ bảng đơn vị phải xám")
	}

	// Lưu lỗi: vẽ lại đúng 3 dòng thuộc tính đã gửi (kể cả dòng trống ở giữa), không thêm dòng.
	f := newProductForm("sh-2x4-12") // trùng mã
	f["attr_name"] = []string{"ĐƯỜNG KÍNH", "", "ĐỘ DÀY"}
	f["attr_value"] = []string{"phi 60", "", "1.4mm"}
	rec := owner.do("POST", "/products", f, hx...)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("muốn 422: %d", rec.Code)
	}
	if n := strings.Count(rec.Body.String(), `name="attr_name"`); n != 3 {
		t.Errorf("lưu lỗi: %d dòng thuộc tính, muốn 3", n)
	}
}
