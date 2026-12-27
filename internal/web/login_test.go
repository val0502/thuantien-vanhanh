package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// client gửi yêu cầu tới máy chủ test, giữ cookie phiên.
type client struct {
	t      *testing.T
	srv    http.Handler
	cookie *http.Cookie // phiên
	device *http.Cookie // mã máy (máy quen)
}

func (c *client) do(method, path string, form url.Values, hdr ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	if c.device != nil {
		req.AddCookie(c.device)
	}
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == deviceCookie {
			c.device = ck
		}
		if ck.Name == sessionCookie {
			if ck.MaxAge < 0 || ck.Value == "" {
				c.cookie = nil
			} else {
				c.cookie = ck
			}
		}
	}
	return rec
}

// newTestServer dựng máy chủ trên giao dịch test, có hai tài khoản: chu (chủ), thungan (nhân viên).
func newTestServer(t *testing.T) (*Server, *client, *client) {
	t.Helper()
	tx := testkit.Tx(t)
	ctx := context.Background()
	if _, err := auth.CreateUser(ctx, tx, "chu", "mat-khau-chu-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateUser(ctx, tx, "thungan", "mat-khau-tn-1", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	s, err := New(tx)
	if err != nil {
		t.Fatal(err)
	}
	owner := &client{t: t, srv: s}
	staff := &client{t: t, srv: s}
	owner.login("chu", "mat-khau-chu-1")
	staff.login("thungan", "mat-khau-tn-1")
	return s, owner, staff
}

func (c *client) login(user, pass string) {
	c.t.Helper()
	rec := c.do("POST", "/login", url.Values{"username": {user}, "password": {pass}})
	if rec.Code != http.StatusSeeOther || c.cookie == nil {
		c.t.Fatalf("đăng nhập %s: %d %s", user, rec.Code, rec.Body.String())
	}
}

func TestChuaDangNhapVeTrangLogin(t *testing.T) {
	s, _, _ := newTestServer(t)
	anon := &client{t: t, srv: s}
	rec := anon.do("GET", "/", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = anon.do("GET", "/", nil, "HX-Request", "true")
	if rec.Header().Get("HX-Redirect") != "/login" {
		t.Fatalf("htmx: muốn HX-Redirect /login, got %q", rec.Header().Get("HX-Redirect"))
	}
	rec = anon.do("GET", "/static/style.css", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("file tĩnh không cần đăng nhập, got %d", rec.Code)
	}
}

func TestDangNhapSai(t *testing.T) {
	s, _, _ := newTestServer(t)
	anon := &client{t: t, srv: s}
	rec := anon.do("POST", "/login", url.Values{"username": {"chu"}, "password": {"sai-mat-khau"}})
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Sai tên đăng nhập hoặc mật khẩu") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if anon.cookie != nil {
		t.Fatal("đăng nhập sai mà có phiên")
	}
}

func TestDangNhapDungVaDangXuat(t *testing.T) {
	_, owner, _ := newTestServer(t)
	rec := owner.do("GET", "/", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "chu") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	ck := owner.cookie
	if !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie phiên phải HttpOnly, SameSite=Lax: %+v", ck)
	}
	rec = owner.do("POST", "/logout", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("đăng xuất: %d", rec.Code)
	}
	// Dùng lại cookie cũ sau khi đăng xuất cũng không vào được.
	owner.cookie = ck
	rec = owner.do("GET", "/", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("phiên đã xóa mà vẫn vào được: %d", rec.Code)
	}
}

// Thiếu quyền: 403 và trang "Anh/chị không có quyền …" (contracts/man-hinh.md).
func TestThieuQuyen403(t *testing.T) {
	s, owner, staff := newTestServer(t)
	s.route("POST /test-admin", auth.PermAdmin, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("đã làm"))
	})
	rec := staff.do("POST", "/test-admin", url.Values{})
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "Anh/chị không có quyền") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	rec = owner.do("POST", "/test-admin", url.Values{})
	if rec.Code != http.StatusOK || rec.Body.String() != "đã làm" {
		t.Fatalf("chủ: got %d %s", rec.Code, rec.Body.String())
	}
}

// Yêu cầu ghi gửi từ trang web khác bị chặn (http.CrossOriginProtection).
func TestChanYeuCauTuTrangKhac(t *testing.T) {
	s, owner, _ := newTestServer(t)
	s.route("POST /test-edit", auth.PermEditCatalog, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("đã làm"))
	})
	rec := owner.do("POST", "/test-edit", url.Values{}, "Sec-Fetch-Site", "cross-site")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d", rec.Code)
	}
}
