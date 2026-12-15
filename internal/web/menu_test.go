package web

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Menu chỉ có link tới trang đã làm (sửa 14/12/2026, contracts/man-hinh.md): chủ thấy đủ mục, bấm mục
// nào cũng không ra 404.
func TestMenu_KhongCoLinkChet(t *testing.T) {
	_, owner, _ := newTestServer(t)
	code, body := get(owner, "/products", nil)
	if code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	header := body[:strings.Index(body, "</header>")]
	links := regexp.MustCompile(`href="(/[^"]*)"`).FindAllStringSubmatch(header, -1)
	if len(links) < 3 {
		t.Fatalf("menu quá ít link: %s", header)
	}
	for _, l := range links {
		if strings.HasPrefix(l[1], "/static/") {
			continue
		}
		if code, _ := get(owner, l[1], nil); code == http.StatusNotFound {
			t.Errorf("link menu %s ra 404", l[1])
		}
	}
}

// Khung bản A (quyết định giao diện 14/12/2026): layout có sẵn popup và app.js; "Nhập file" là nút trên
// trang danh sách, không ở menu; nút ghi chỉ hiện cho người có quyền sửa danh mục. Nút "+ Thêm hàng"
// mở popup (T064); menu có "Nhóm, thương hiệu, đơn vị".
func TestKhungBanA(t *testing.T) {
	_, owner, staff := newTestServer(t)
	_, body := get(owner, "/products", nil)
	for _, want := range []string{`<dialog id="popup"`, `src="/static/app.js"`} {
		if !strings.Contains(body, want) {
			t.Errorf("layout thiếu %s", want)
		}
	}
	header := body[:strings.Index(body, "</header>")]
	if strings.Contains(header, "/catalog/import") {
		t.Errorf("menu còn Nhập file: %s", header)
	}
	main := body[strings.Index(body, "</header>"):]
	if !strings.Contains(header, `href="/lists/categories"`) {
		t.Errorf("menu thiếu Nhóm, thương hiệu, đơn vị: %s", header)
	}
	for _, want := range []string{`hx-get="/catalog/import"`, `href="/catalog/export"`, `hx-get="/products/new?kind=`} { // nút Thêm hàng nay là menu chọn loại (15/12/2026)
		if !strings.Contains(main, want) {
			t.Errorf("chủ: trang danh sách thiếu nút %s", want)
		}
	}
	_, body = get(staff, "/products", nil)
	main = body[strings.Index(body, "</header>"):]
	if !strings.Contains(main, `href="/catalog/export"`) {
		t.Errorf("nhân viên: thiếu nút Xuất Excel")
	}
	for _, no := range []string{"/catalog/import", "/products/new"} {
		if strings.Contains(main, no) {
			t.Errorf("nhân viên không có quyền mà thấy nút %s", no)
		}
	}
	if code, js := get(staff, "/static/app.js", nil); code != http.StatusOK || !strings.Contains(js, "catalog-changed") {
		t.Errorf("app.js: %d", code)
	}
}
