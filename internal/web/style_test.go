package web

import (
	"regexp"
	"strings"
	"testing"
)

// Giao diện chung tiêu chí 7 (docs/tai-lieu-chot/giao-dien.md): cỡ chữ, màu chỉ khai báo ở khối :root
// đầu style.css; mọi chỗ khác dùng biến.
func TestStyle_ChiDungBien(t *testing.T) {
	b, err := staticFS.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	root := regexp.MustCompile(`(?s):root\s*\{.*?\}`)
	if !root.MatchString(css) {
		t.Fatal("style.css chưa có khối :root khai báo biến")
	}
	for _, v := range []string{"--font:", "--fs-xs:", "--fs-sm:", "--fs-md:", "--fs-base:", "--fs-lg:", "--fs-xl:", "--c-nav:", "--c-primary:", "--c-link:"} {
		if !strings.Contains(root.FindString(css), v) {
			t.Errorf("khối :root thiếu %s", v)
		}
	}
	rest := root.ReplaceAllString(css, "")
	checks := map[string]*regexp.Regexp{
		"mã màu":    regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`),
		"màu rgb()": regexp.MustCompile(`rgba?\(`),
		"cỡ chữ số": regexp.MustCompile(`font-size:\s*[0-9.]`),
		"font":      regexp.MustCompile(`font-family:\s*[^\sv;]`),
	}
	for what, re := range checks {
		for _, line := range strings.Split(rest, "\n") {
			if re.MatchString(line) {
				t.Errorf("%s gõ thẳng ngoài :root: %s", what, strings.TrimSpace(line))
			}
		}
	}
}

// Review T082: danh sách ☰ mở trên điện thoại rồi xoay ngang, kéo rộng quá 600px thì phải ẩn (nút ☰ đã
// ẩn, không còn cách đóng).
func TestStyle_DanhSachDienThoaiAnTrenMayTinh(t *testing.T) {
	b, err := staticFS.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)@media \(min-width: 601px\)\s*\{[^@]*\.nav-drawer\s*\{[^}]*display:\s*none`)
	if !re.Match(b) {
		t.Fatal("style.css thiếu luật ẩn .nav-drawer khi rộng hơn 600px")
	}
}

// T096: màn hình Bán hàng (sell.html, sell.js) không gõ thẳng màu, cỡ chữ, font trong style=… hoặc el.style
// (chỉ được đặt vị trí, kích thước); màu, chữ lấy từ lớp trong style.css.
func TestStyle_BanHangKhongGoThang(t *testing.T) {
	bad := regexp.MustCompile(`(?i)(style\s*=\s*"[^"]*(color|font|background)|\.style\.(color|font|background)|\.style\.cssText|#[0-9a-f]{3,8}\b\s*[;'"]|rgba?\()`)
	for _, f := range []string{"templates/sell.html", "static/sell.js"} {
		var b []byte
		var err error
		if strings.HasPrefix(f, "static/") {
			b, err = staticFS.ReadFile(f)
		} else {
			b, err = templateFS.ReadFile(f)
		}
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if bad.MatchString(line) {
				t.Errorf("%s:%d gõ thẳng màu/chữ: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
}
