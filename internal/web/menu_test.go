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

// header trả phần thanh menu và danh sách cho điện thoại (trước <main>).
func header(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "<main")
	if i < 0 {
		t.Fatalf("trang không có <main>: %s", body)
	}
	return body[:i]
}

// Giao diện chung tiêu chí 1: chủ thấy thanh menu: ô logo về trang chính; "Hàng hóa ▾" có 3 trang, trang
// đang mở được đánh dấu; ⚙ có Nhật ký đăng nhập; tài khoản có ảnh giữ chỗ, tên, chức vụ, Đăng xuất.
func TestThanhMenu_Chu(t *testing.T) {
	_, owner, _ := newTestServer(t)
	_, body := get(owner, "/products", nil)
	h := header(t, body)
	for _, want := range []string{
		`class="nav"`, `class="nav-logo" href="/"`, `Thuận Tiến`,
		`aria-haspopup="true"`, `>Hàng hóa <span class="caret">▾</span>`,
		`<a href="/products" class="on" aria-current="page">Danh mục hàng hóa</a>`,
		`<a href="/lists/categories">Nhóm, thương hiệu, đơn vị</a>`,
		`<a href="/products/deleted">Hàng đã xóa</a>`,
		`data-nav-settings`, `<a href="/admin/login-log">Nhật ký đăng nhập</a>`, `<a href="/settings/store">Thiết lập cửa hàng</a>`,
		`<a href="/sales">Đơn hàng</a>`,
		`data-nav-account`, `class="avatar"`, `<b>chu</b>`, `Giám đốc`,
		`action="/logout"`, `Đăng xuất`,
		`data-nav-drawer-toggle`, `id="nav-drawer"`,
	} {
		if !strings.Contains(h, want) {
			t.Errorf("thanh menu thiếu %s", want)
		}
	}
	if !regexp.MustCompile(`class="nav-item has-menu on"[^>]*>\s*<button[^>]*>Hàng hóa`).MatchString(h) {
		t.Errorf("nhóm Hàng hóa phải được đánh dấu đang mở:\n%s", h)
	}
}

// Tiêu chí 2: nhân viên không thấy Hàng đã xóa, không có nút ⚙; chức vụ Nhân viên.
func TestThanhMenu_NhanVien(t *testing.T) {
	_, _, staff := newTestServer(t)
	_, body := get(staff, "/products", nil)
	h := header(t, body)
	for _, no := range []string{"/products/deleted", "/admin/login-log", "/settings/sales", `href="/accounts"`} {
		if strings.Contains(h, no) {
			t.Errorf("nhân viên thấy %s", no)
		}
	}
	// Đặc tả 007 câu chuyện 1.7: ⚙ có cho mọi tài khoản; Thu ngân chỉ có Đổi mật khẩu của tôi.
	if !strings.Contains(h, "data-nav-settings") || !strings.Contains(h, `href="/account/password"`) {
		t.Error("nhân viên phải có ⚙ với Đổi mật khẩu của tôi")
	}
	for _, want := range []string{`<a href="/lists/categories">`, `<a href="/sales">Đơn hàng</a>`, `Thu ngân`, `action="/logout"`} {
		if !strings.Contains(h, want) {
			t.Errorf("thiếu %s", want)
		}
	}
}

// Tiêu chí 4: danh sách cho điện thoại (nút ☰) có đủ trang như trên máy tính.
func TestThanhMenu_DienThoai(t *testing.T) {
	_, owner, _ := newTestServer(t)
	_, body := get(owner, "/lists/brands", nil)
	h := header(t, body)
	d := h[strings.Index(h, `id="nav-drawer"`):]
	for _, want := range []string{"/products", "/lists/categories", "/products/deleted", "/admin/login-log", `action="/logout"`} {
		if !strings.Contains(d, want) {
			t.Errorf("danh sách điện thoại thiếu %s", want)
		}
	}
	if !strings.Contains(d, `<a href="/lists/categories" class="on" aria-current="page">`) {
		t.Errorf("trang đang mở (/lists/brands) phải đánh dấu ở Nhóm, thương hiệu, đơn vị")
	}
}

// Giao diện chung tiêu chí 6: chế độ thử menu (UI_DEMO_MENU=1) thêm nhóm, trang ảo; mở được trang ảo.
// Không bật thì không có mục ảo nào và địa chỉ trang ảo trả 404.
func TestMenu_CheDoThu(t *testing.T) {
	s, owner, _ := newTestServer(t)
	_, body := get(owner, "/products", nil)
	if strings.Contains(header(t, body), "/demo/") {
		t.Fatal("chưa bật mà menu có trang ảo")
	}
	if code, _ := get(owner, "/demo/don-dat", nil); code != http.StatusNotFound {
		t.Fatalf("chưa bật: trang ảo trả %d, muốn 404", code)
	}

	s.EnableDemoMenu()
	_, body = get(owner, "/products", nil)
	h := header(t, body)
	for _, want := range []string{`href="/demo/don-dat"`, `href="/demo/bang-gia"`, `href="/account/password"`} {
		if !strings.Contains(h, want) {
			t.Errorf("bật thử menu: thiếu %s", want)
		}
	}
	// Sổ quỹ, Công nợ (009), Báo cáo (010) đã có trang thật: thử bằng trang ảo Bảng giá.
	if strings.Contains(h, "/demo/cong-no") || strings.Contains(h, "/demo/so-quy") || strings.Contains(h, "/demo/bao-cao") {
		t.Error("còn trang ảo Sổ quỹ, Công nợ, Báo cáo")
	}
	code, page := get(owner, "/demo/bang-gia", nil)
	if code != http.StatusOK || !strings.Contains(page, "Trang ảo để thử menu") || !strings.Contains(page, "Bảng giá") {
		t.Fatalf("trang ảo: %d", code)
	}
	if !strings.Contains(header(t, page), `<a href="/demo/bang-gia" class="on" aria-current="page">`) {
		t.Error("trang ảo đang mở phải được đánh dấu trong menu")
	}
	for _, l := range regexp.MustCompile(`href="(/demo/[^"]*)"`).FindAllStringSubmatch(h, -1) {
		if code, _ := get(owner, l[1], nil); code != http.StatusOK {
			t.Errorf("link menu ảo %s trả %d", l[1], code)
		}
	}
	if code, _ := get(owner, "/demo/khong-co", nil); code != http.StatusNotFound {
		t.Errorf("trang ảo không khai báo: %d, muốn 404", code)
	}
}

// giao-dien.md "Chế độ thử menu" (anh Dũng 27/12/2026): trang thật làm xong thì bỏ trang ảo của nó.
func TestMenu_CheDoThu_BoTrangAoDaCoThat(t *testing.T) {
	s, owner, _ := newTestServer(t)
	s.EnableDemoMenu()
	_, body := get(owner, "/products", nil)
	h := header(t, body)
	for _, gone := range []string{"/demo/ban-hang", "/demo/don-ban", "/demo/bao-cao", "Bán hàng (trang ảo)", "Đơn bán<", "làm tròn giá"} {
		if strings.Contains(h, gone) {
			t.Errorf("còn trang ảo đã có trang thật: %s", gone)
		}
		if strings.HasPrefix(gone, "/demo/") {
			if code, _ := get(owner, gone, nil); code != http.StatusNotFound {
				t.Errorf("%s trả %d, muốn 404", gone, code)
			}
		}
	}
	for _, keep := range []string{`href="/demo/don-dat"`, `href="/demo/bang-gia"`, `href="/demo/cham-cong"`, `href="/demo/mau-in">Mẫu in<`} {
		if !strings.Contains(h, keep) {
			t.Errorf("thiếu trang ảo chưa có trang thật: %s", keep)
		}
	}
}
