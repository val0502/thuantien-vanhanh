package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func postLogin(c *client, user, pass string, hdr ...string) int {
	c.t.Helper()
	return c.do("POST", "/login", url.Values{"username": {user}, "password": {pass}}, hdr...).Code
}

// Tiêu chí 6.1 qua HTTP: lần 6 bị khóa, lời báo giống nhau dù tên có hay không.
func TestUS6_KhoaTamQuaWeb(t *testing.T) {
	s, _, _ := newTestServer(t)
	c := &client{t: t, srv: s}
	for i := 0; i < 5; i++ {
		if code := postLogin(c, "thungan", "sai-mat-khau"); code != http.StatusUnauthorized {
			t.Fatalf("lần sai %d: %d", i+1, code)
		}
	}
	rec := c.do("POST", "/login", url.Values{"username": {"thungan"}, "password": {"mat-khau-tn-1"}})
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "Đăng nhập tạm khóa, thử lại sau.") || strings.Contains(rec.Body.String(), "15 phút") || c.cookie != nil {
		t.Fatalf("lần 6: %d %s", rec.Code, rec.Body.String())
	}
	for i := 0; i < 5; i++ {
		postLogin(c, "khong-co-ai", "sai-mat-khau")
	}
	rec2 := c.do("POST", "/login", url.Values{"username": {"khong-co-ai"}, "password": {"x"}})
	if rec2.Code != rec.Code || !strings.Contains(rec2.Body.String(), "Đăng nhập tạm khóa, thử lại sau.") || strings.Contains(rec.Body.String(), "15 phút") {
		t.Fatalf("tên không có: %d", rec2.Code)
	}
}

// Tiêu chí 6.3: đăng nhập lại cấp phiên mới; cookie cũ hết dùng.
func TestUS6_AC3_DangNhapLaiCookieCuHetDung(t *testing.T) {
	s, owner, _ := newTestServer(t)
	old := owner.cookie
	owner.login("chu", "mat-khau-chu-1")
	if owner.cookie.Value == old.Value {
		t.Fatal("phải cấp phiên mới")
	}
	stale := &client{t: t, srv: s, cookie: old}
	if rec := stale.do("GET", "/", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("cookie cũ vẫn dùng được: %d", rec.Code)
	}
}

// Tiêu chí 6.6, FR-035: chỉ chủ xem nhật ký đăng nhập.
func TestUS6_NhatKyDangNhapChiChuXem(t *testing.T) {
	s, owner, staff := newTestServer(t)
	c := &client{t: t, srv: s}
	postLogin(c, "thungan", "sai-mat-khau")
	rec := owner.do("GET", "/admin/login-log", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "thungan") || !strings.Contains(body, "Sai mật khẩu") || strings.Contains(body, "sai-mat-khau") {
		t.Fatalf("chủ xem: %d %s", rec.Code, body)
	}
	if rec := staff.do("GET", "/admin/login-log", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("nhân viên: %d", rec.Code)
	}
}

// Tiêu chí 6.8, FR-036.
func TestUS6_AC8_TieuDeVaBieuMauGia(t *testing.T) {
	s, owner, _ := newTestServer(t)
	for _, path := range []string{"/login", "/", "/static/style.css", "/khong-co"} {
		rec := owner.do("GET", path, nil)
		h := rec.Header()
		if h.Get("X-Frame-Options") != "DENY" || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("%s thiếu tiêu đề bảo mật: %v", path, h)
		}
	}
	c := &client{t: t, srv: s}
	rec := c.do("POST", "/login", url.Values{"username": {"chu"}, "password": {"mat-khau-chu-1"}},
		"Origin", "https://trang-gia.example", "Sec-Fetch-Site", "cross-site")
	if rec.Code != http.StatusForbidden || c.cookie != nil {
		t.Fatalf("biểu mẫu từ trang khác: %d", rec.Code)
	}
}

// Địa chỉ mạng: chỉ tin X-Forwarded-For khi TRUST_PROXY (chạy sau Cloud Run); lấy giá trị cuối.
func TestUS6_DiaChiMang(t *testing.T) {
	s, _, _ := newTestServer(t)
	c := &client{t: t, srv: s}
	// Không tin proxy: kẻ gian đổi X-Forwarded-For mỗi lần cũng không né được khóa tên + địa chỉ.
	for i := 0; i < 5; i++ {
		postLogin(c, "thungan", "sai-mat-khau", "X-Forwarded-For", "1.2.3."+string(rune('0'+i)))
	}
	if code := postLogin(c, "thungan", "mat-khau-tn-1"); code != http.StatusTooManyRequests {
		t.Fatalf("không tin proxy: địa chỉ thật phải bị chặn, got %d", code)
	}
}

// Tiêu chí 6.2 qua HTTP sau proxy: cùng tên, địa chỉ khác vẫn vào; tên khác cùng địa chỉ vẫn vào.
func TestUS6_DiaChiMangSauProxy(t *testing.T) {
	s2, _, _ := newTestServer(t)
	s2.TrustProxy = true
	c2 := &client{t: t, srv: s2}
	for i := 0; i < 5; i++ {
		postLogin(c2, "thungan", "sai-mat-khau", "X-Forwarded-For", "9.9.9.9, 203.0.113.7")
	}
	if code := postLogin(c2, "thungan", "mat-khau-tn-1", "X-Forwarded-For", "8.8.8.8, 203.0.113.7"); code != http.StatusTooManyRequests {
		t.Fatalf("cùng tên, cùng giá trị cuối: %d", code)
	}
	if code := postLogin(c2, "chu", "mat-khau-chu-1", "X-Forwarded-For", "8.8.8.8, 203.0.113.7"); code != http.StatusSeeOther {
		t.Fatalf("tên khác, cùng địa chỉ: %d", code)
	}
	if code := postLogin(&client{t: t, srv: s2}, "thungan", "mat-khau-tn-1", "X-Forwarded-For", "9.9.9.9, 198.51.100.1"); code != http.StatusSeeOther {
		t.Fatalf("cùng tên, địa chỉ khác: %d", code)
	}
}

// Tiêu chí 6.9, 6.10, 6.11 qua HTTP: đăng nhập đúng cấp cookie máy; khi tài khoản bị dò từ nhiều địa
// chỉ, máy có cookie đó vẫn vào, máy lạ bị chặn và nhật ký ghi rõ.
func TestUS6_AC9_MayQuenQuaWeb(t *testing.T) {
	s, owner, _ := newTestServer(t)
	s.TrustProxy = true
	quay := &client{t: t, srv: s}
	if code := postLogin(quay, "thungan", "mat-khau-tn-1", "X-Forwarded-For", "10.0.0.1"); code != http.StatusSeeOther {
		t.Fatalf("đăng nhập ở quầy: %d", code)
	}
	d := quay.device
	if d == nil || !d.HttpOnly || d.MaxAge < 364*24*3600 || len(d.Value) < 40 {
		t.Fatalf("cookie máy: %+v", d)
	}
	for i := 0; i < 10; i++ {
		postLogin(&client{t: t, srv: s}, "thungan", "sai-mat-khau", "X-Forwarded-For", "198.51.100."+string(rune('0'+i)))
	}
	la := &client{t: t, srv: s}
	if code := postLogin(la, "thungan", "mat-khau-tn-1", "X-Forwarded-For", "192.0.2.50"); code != http.StatusTooManyRequests {
		t.Fatalf("máy lạ: %d", code)
	}
	if la.device == nil || la.device.Value == d.Value {
		t.Fatal("máy lạ cũng được cấp mã máy riêng")
	}
	quay.cookie = nil
	if code := postLogin(quay, "thungan", "mat-khau-tn-1", "X-Forwarded-For", "10.0.0.1"); code != http.StatusSeeOther {
		t.Fatalf("máy quen: %d", code)
	}
	if quay.device.Value != d.Value {
		t.Fatal("máy quen giữ nguyên mã máy")
	}
	body := owner.do("GET", "/admin/login-log", nil).Body.String()
	if !strings.Contains(body, "Bị chặn: tài khoản đang bị dò, chỉ máy quen vào được") {
		t.Fatalf("nhật ký thiếu dòng chặn máy lạ: %s", body)
	}
}
