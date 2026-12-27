package web

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"thuantien/internal/auth"
)

// specs/007-tai-khoan-phan-quyen FR-505, SC-502, research R3: mọi đường dẫn khai quyền; gọi thẳng khi thiếu quyền
// thì 403, không đổi dữ liệu. Test tự sinh từ sổ đường dẫn nên đường dẫn thêm về sau tự được kiểm.

// Chỉ đăng ký đường dẫn qua route/routeAny/public: không chỗ nào khác gọi thẳng mux.
func TestQT3_1_KhongDangKyNgoaiSo(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	direct := regexp.MustCompile(`\.mux\.Handle(Func)?\(`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		n := len(direct.FindAllIndex(b, -1))
		want := 0
		if f == "server.go" {
			want = 2 // trong public và routeAny
		}
		if n != want {
			t.Errorf("%s gọi thẳng mux.Handle %d lần; muốn %d (dùng s.route, s.routeAny hay s.public)", f, n, want)
		}
	}
}

// Danh sách đường dẫn không cần quyền là cố định (FR-505: đăng nhập, đăng xuất, tệp tĩnh, đổi mật khẩu của tôi;
// GET /products/{id} trả 404 cố ý).
func TestQT3_1_DuongDanKhongCanQuyen(t *testing.T) {
	s, _, _ := newTestServer(t)
	got := slices.Clone(s.publicPaths)
	sort.Strings(got)
	want := []string{"GET /account/password", "GET /login", "GET /products/{id}", "GET /static/", "POST /account/password", "POST /login", "POST /logout"}
	if !slices.Equal(got, want) {
		t.Errorf("đường dẫn không cần quyền %v; muốn %v", got, want)
	}
}

var pathVar = regexp.MustCompile(`\{[^}]+\}`)

// routeURL đổi mẫu đường dẫn thành địa chỉ gọi được: {id}, {key}… thành 1; {$} bỏ.
func routeURL(pattern string) (method, path string) {
	method, path, _ = strings.Cut(pattern, " ")
	path = strings.ReplaceAll(path, "{$}", "")
	return method, pathVar.ReplaceAllString(path, "1")
}

func dataRows(t *testing.T, s *Server) int64 {
	t.Helper()
	var n int64
	if err := s.DB.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM audit_log) + (SELECT count(*) FROM sale_orders)
		+ (SELECT count(*) FROM stock_moves) + (SELECT count(*) FROM purchases) + (SELECT count(*) FROM users)
		+ (SELECT count(*) FROM employees) + (SELECT count(*) FROM roles) + (SELECT count(*) FROM role_perms)
		+ (SELECT count(*) FROM user_perms) + (SELECT count(*) FROM settings) + (SELECT count(*) FROM products)
		+ (SELECT count(*) FROM customers) + (SELECT count(*) FROM sale_drafts) + (SELECT count(*) FROM stock_counts)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Với mọi đường dẫn: tài khoản có mọi quyền trừ quyền của đường dẫn gọi thẳng → 403, dữ liệu không đổi; tài
// khoản không có quyền nào → 403 ở mọi đường dẫn. Lệnh htmx nhận lời báo chữ (không phải cả trang).
func TestQT3_2_GoiThangThieuQuyen(t *testing.T) {
	s, _, _ := newTestServer(t)
	s.EnableDemoMenu()
	ctx := context.Background()
	if len(s.routes) < 100 {
		t.Fatalf("sổ chỉ có %d đường dẫn", len(s.routes))
	}
	clients := map[string]*client{}
	without := func(perms []auth.Perm) *client {
		key := ""
		for _, p := range perms {
			key += string(p) + ","
		}
		if c, ok := clients[key]; ok {
			return c
		}
		name := "thieu_" + strings.ReplaceAll(strings.TrimSuffix(key, ","), ",", "_")
		var roleID int64
		if err := s.DB.QueryRow(ctx, `INSERT INTO roles (name) VALUES ($1) RETURNING id`, "Thiếu "+key).Scan(&roleID); err != nil {
			t.Fatal(err)
		}
		for _, p := range auth.Perms {
			if !slices.Contains(perms, p.Code) {
				if _, err := s.DB.Exec(ctx, `INSERT INTO role_perms (role_id, perm) VALUES ($1, $2)`, roleID, p.Code); err != nil {
					t.Fatal(err)
				}
			}
		}
		c := loginRole(t, s, name, auth.Role("Thiếu "+key))
		clients[key] = c
		return c
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO roles (name) VALUES ('Không quyền')`); err != nil {
		t.Fatal(err)
	}
	none := loginRole(t, s, "khong_quyen", "Không quyền")

	for _, rt := range s.routes { // tạo đủ tài khoản trước khi đếm dữ liệu
		without(rt.Perms)
	}
	before := dataRows(t, s)
	for _, rt := range s.routes {
		if len(rt.Perms) == 0 {
			t.Errorf("%s không khai quyền", rt.Pattern)
			continue
		}
		for _, p := range rt.Perms {
			if !auth.KnownPerm(p) {
				t.Errorf("%s khai quyền lạ %q", rt.Pattern, p)
			}
		}
		method, path := routeURL(rt.Pattern)
		var form url.Values
		if method == "POST" {
			form = url.Values{"name": {"x"}, "confirm": {"1"}}
		}
		if rec := without(rt.Perms).do(method, path, form); rec.Code != http.StatusForbidden {
			t.Errorf("%s (thiếu %v): %d; muốn 403", rt.Pattern, rt.Perms, rec.Code)
		}
		if rec := none.do(method, path, form); rec.Code != http.StatusForbidden {
			t.Errorf("%s (không quyền nào): %d; muốn 403", rt.Pattern, rec.Code)
		}
	}
	if after := dataRows(t, s); after != before {
		t.Errorf("gọi thẳng khi thiếu quyền làm đổi dữ liệu: %d dòng → %d", before, after)
	}

	rec := none.do("POST", "/drafts/1/lines", url.Values{}, "HX-Request", "true")
	if rec.Code != http.StatusForbidden || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") ||
		!strings.Contains(rec.Body.String(), "không có quyền bán hàng") || strings.Contains(rec.Body.String(), "<html") {
		t.Errorf("htmx thiếu quyền: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}
