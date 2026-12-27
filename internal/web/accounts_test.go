package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/auth"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 1 [QT-01]: trang Tài khoản, + Tài khoản, đặt lại mật khẩu, khóa, đổi mật
// khẩu của tôi, mật khẩu tạm.

func accountID(t *testing.T, s *Server, username string) string {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM users WHERE lower(username) = lower($1)`, username).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id64(id)
}

func roleIDWeb(t *testing.T, s *Server, name string) string {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM roles WHERE name = $1`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id64(id)
}

// 1.1, 1.2: không có đăng ký; danh sách tài khoản (không có he_thong).
func TestQT1_Web_DanhSach(t *testing.T) {
	s, owner, _ := newTestServer(t)
	if b := strings.ToLower((&client{t: t, srv: s}).do("GET", "/login", nil).Body.String()); strings.Contains(b, "đăng ký") || strings.Contains(b, "register") {
		t.Error("trang đăng nhập không được có đăng ký")
	}
	code, body := get(owner, "/accounts", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /accounts: %d", code)
	}
	for _, want := range []string{"thungan", "Thu ngân", "chu", "Giám đốc", "đang dùng", "+ Tài khoản", `href="/accounts/` + accountID(t, s, "thungan") + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("trang Tài khoản thiếu %q", want)
		}
	}
	if strings.Contains(body, "he_thong") {
		t.Error("trang Tài khoản có he_thong")
	}
}

// 1.3: tạo tài khoản: lỗi báo từng ô, giữ chữ đã gõ, khung tạo mở lại; đúng thì sang trang tài khoản mới.
func TestQT1_Web_Tao(t *testing.T) {
	s, owner, _ := newTestServer(t)
	tn := roleIDWeb(t, s, "Thu ngân")
	rec := owner.do("POST", "/accounts", url.Values{"username": {"THUNGAN"}, "password": {"ngan"}, "role": {tn}, "note": {"ca tối"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("tạo sai: %d", rec.Code)
	}
	b := rec.Body.String()
	for _, want := range []string{"Tên đăng nhập đã có", "10 ký tự", `value="THUNGAN"`, `value="ca tối"`, "data-acc-open"} {
		if !strings.Contains(b, want) {
			t.Errorf("lỗi tạo tài khoản thiếu %q", want)
		}
	}
	rec = owner.do("POST", "/accounts", url.Values{"username": {"lan"}, "password": {"tam-thoi-123"}, "role": {tn}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/accounts/"+accountID(t, s, "lan") {
		t.Fatalf("tạo đúng: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	code, body := get(owner, "/accounts/"+accountID(t, s, "lan"), nil)
	if code != http.StatusOK || !strings.Contains(body, "lan") || !strings.Contains(body, "Đặt lại mật khẩu") {
		t.Errorf("trang tài khoản mới: %d", code)
	}
	// Khung tạo gợi ý mật khẩu tạm đủ dài.
	_, list := get(owner, "/accounts", nil)
	m := regexp.MustCompile(`name="password"[^>]*value="([^"]+)"`).FindStringSubmatch(list)
	if m == nil || len(m[1]) < 10 {
		t.Errorf("khung tạo phải gợi ý mật khẩu tạm ≥ 10 ký tự: %v", m)
	}
}

// 1.4: đăng nhập mật khẩu tạm chỉ vào được trang đổi mật khẩu tới khi đổi xong.
func TestQT1_Web_MatKhauTam(t *testing.T) {
	s, owner, _ := newTestServer(t)
	owner.do("POST", "/accounts", url.Values{"username": {"lan"}, "password": {"tam-thoi-123"}, "role": {roleIDWeb(t, s, "Thu ngân")}})
	lan := &client{t: t, srv: s}
	lan.login("lan", "tam-thoi-123")
	rec := lan.do("GET", "/sell", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/account/password" {
		t.Fatalf("mật khẩu tạm vào /sell: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := lan.do("POST", "/drafts/1/lines", url.Values{}, "HX-Request", "true"); rec.Header().Get("HX-Redirect") != "/account/password" {
		t.Errorf("htmx khi phải đổi mật khẩu: %d %q", rec.Code, rec.Header().Get("HX-Redirect"))
	}
	if code, body := get(lan, "/account/password", nil); code != http.StatusOK || !strings.Contains(body, "Đổi mật khẩu") || !strings.Contains(body, "mật khẩu tạm") {
		t.Errorf("trang đổi mật khẩu: %d", code)
	}
	for _, c := range []struct {
		form url.Values
		want string
	}{
		{url.Values{"current": {"sai-mat-khau-1"}, "new": {"moi-mat-khau-9"}, "again": {"moi-mat-khau-9"}}, "Mật khẩu đang dùng không đúng"},
		{url.Values{"current": {"tam-thoi-123"}, "new": {"moi-mat-khau-9"}, "again": {"moi-mat-khau-8"}}, "Gõ lại không khớp"},
		{url.Values{"current": {"tam-thoi-123"}, "new": {"ngan"}, "again": {"ngan"}}, "10 ký tự"},
		{url.Values{"current": {"tam-thoi-123"}, "new": {"tam-thoi-123"}, "again": {"tam-thoi-123"}}, "khác mật khẩu tạm"},
	} {
		rec := lan.do("POST", "/account/password", c.form)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("đổi mật khẩu %v: %d, muốn lời báo %q", c.form, rec.Code, c.want)
		}
		if strings.Contains(rec.Body.String(), "moi-mat-khau") || strings.Contains(rec.Body.String(), "tam-thoi-123") {
			t.Error("trang lỗi không được ghi lại mật khẩu đã gõ")
		}
	}
	rec = lan.do("POST", "/account/password", url.Values{"current": {"tam-thoi-123"}, "new": {"moi-mat-khau-9"}, "again": {"moi-mat-khau-9"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("đổi mật khẩu: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if code, _ := get(lan, "/sell", nil); code != http.StatusOK {
		t.Errorf("đổi xong vào bán hàng: %d", code)
	}
	if code, _ := get(lan, "/purchases", nil); code != http.StatusForbidden {
		t.Errorf("Thu ngân vào Nhập hàng: %d", code)
	}
}

// 1.7, đề xuất 19: tự đổi mật khẩu thì các máy khác bị đăng xuất, máy này giữ.
func TestQT1_Web_DoiMatKhauCuaToi(t *testing.T) {
	s, _, staff := newTestServer(t)
	other := &client{t: t, srv: s}
	other.login("thungan", "mat-khau-tn-1")
	rec := staff.do("POST", "/account/password", url.Values{"current": {"mat-khau-tn-1"}, "new": {"mat-khau-tn-2"}, "again": {"mat-khau-tn-2"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("đổi mật khẩu: %d %s", rec.Code, rec.Body.String())
	}
	if code, _ := get(staff, "/sell", nil); code != http.StatusOK {
		t.Errorf("máy đang dùng phải giữ đăng nhập: %d", code)
	}
	if rec := other.do("GET", "/sell", nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Errorf("máy khác phải bị đăng xuất: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	// Mục ⚙ Đổi mật khẩu của tôi có cho mọi tài khoản.
	if _, b := get(staff, "/sell", nil); !strings.Contains(b, `href="/account/password"`) {
		t.Error("menu thiếu Đổi mật khẩu của tôi")
	}
}

// 1.5, 1.6: đặt lại mật khẩu, khóa từ trang tài khoản; không tự khóa (nút mờ).
func TestQT1_Web_DatLaiVaKhoa(t *testing.T) {
	s, owner, staff := newTestServer(t)
	id := accountID(t, s, "thungan")
	if rec := owner.do("POST", "/accounts/"+id+"/password", url.Values{"password": {"ngan"}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "10 ký tự") {
		t.Errorf("đặt lại mật khẩu ngắn: %d", rec.Code)
	}
	if rec := owner.do("POST", "/accounts/"+id+"/password", url.Values{"password": {"tam-moi-12345"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("đặt lại mật khẩu: %d", rec.Code)
	}
	if rec := staff.do("GET", "/sell", nil); rec.Header().Get("Location") != "/login" {
		t.Errorf("đặt lại mật khẩu phải đăng xuất: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	staff.login("thungan", "tam-moi-12345")
	if rec := owner.do("POST", "/accounts/"+id+"/lock", url.Values{}); rec.Code != http.StatusSeeOther {
		t.Fatalf("khóa: %d", rec.Code)
	}
	if rec := staff.do("GET", "/account/password", nil); rec.Header().Get("Location") != "/login" {
		t.Errorf("khóa phải đăng xuất ngay: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if _, b := get(owner, "/accounts/"+id, nil); !strings.Contains(b, "đã khóa") || !strings.Contains(b, "Mở khóa") {
		t.Error("trang tài khoản đã khóa phải có Mở khóa")
	}
	if rec := owner.do("POST", "/accounts/"+id+"/unlock", url.Values{}); rec.Code != http.StatusSeeOther {
		t.Errorf("mở khóa: %d", rec.Code)
	}
	me := accountID(t, s, "chu")
	_, b := get(owner, "/accounts/"+me, nil)
	if !regexp.MustCompile(`<button[^>]*disabled[^>]*>Khóa</button>`).MatchString(b) {
		t.Error("trang tài khoản của mình: nút Khóa phải mờ")
	}
	if rec := owner.do("POST", "/accounts/"+me+"/lock", url.Values{}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "Không tự khóa") {
		t.Errorf("tự khóa: %d", rec.Code)
	}
	if code, _ := get(owner, "/accounts/999999", nil); code != http.StatusNotFound {
		t.Errorf("tài khoản không có: %d", code)
	}
}

// 1.5 (anh Dũng chốt 27/12/2026): người xem thiếu quyền của tài khoản thì nút Đặt lại mật khẩu, Mở khóa mờ, ghi lý do;
// gửi thẳng thì bị chặn.
func TestQT1_Web_KhongLayTaiKhoanQuyenCaoHon(t *testing.T) {
	s, _, _ := newTestServer(t)
	admin := loginRole(t, s, "quantri", auth.RoleSysAdmin)
	id := accountID(t, s, "thungan")
	_, body := get(admin, "/accounts/"+id, nil)
	// Thu ngân có Bán hàng, Lập phiếu thu chi (009 T6); quản trị không có cả hai.
	if !strings.Contains(body, `disabled title="Tài khoản này có quyền anh/chị không có: Bán hàng, Lập phiếu thu chi">Đặt lại mật khẩu`) {
		t.Error("nút Đặt lại mật khẩu phải mờ, ghi lý do")
	}
	if rec := admin.do("POST", "/accounts/"+id+"/password", url.Values{"password": {"tam-moi-12345"}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), "Bán hàng") {
		t.Errorf("gửi thẳng đặt lại mật khẩu: %d", rec.Code)
	}
	if rec := admin.do("POST", "/accounts/"+id+"/lock", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("khóa vẫn được: %d", rec.Code)
	}
	if _, b := get(admin, "/accounts/"+id, nil); !strings.Contains(b, `disabled title="Tài khoản này có quyền anh/chị không có: Bán hàng, Lập phiếu thu chi">Mở khóa`) {
		t.Error("nút Mở khóa phải mờ, ghi lý do")
	}
}

// Review 007: bị chặn khi bấm trong bảng quyền (htmx) thì trả lời báo chữ (app.js hiện ra), không trả cả trang.
func TestQT2_Web_ChanQuaHtmxCoLoiBao(t *testing.T) {
	s, _, _ := newTestServer(t)
	admin := loginRole(t, s, "quantri", auth.RoleSysAdmin)
	rec := admin.do("POST", "/accounts/"+accountID(t, s, "chu")+"/perms", url.Values{"perm": {string(auth.PermView)}, "state": {"off"}}, "HX-Request", "true")
	if rec.Code != http.StatusForbidden || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") || !strings.Contains(rec.Body.String(), "Giám đốc") {
		t.Errorf("htmx bị chặn: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}
