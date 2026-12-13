// Package web là giao diện: HTML dựng ở máy chủ + htmx (research R2). Địa chỉ và quyền từng màn
// hình: specs/001-danh-muc-hang-hoa/contracts/man-hinh.md. Mọi handler ghi kiểm quyền bằng
// auth.Can ở máy chủ (constitution X).
package web

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/db"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

const sessionCookie = "tt_session"

// Server là ứng dụng web.
type Server struct {
	DB db.Conn
	// SecureCookie đặt cờ Secure cho cookie phiên (bật khi chạy qua HTTPS).
	SecureCookie bool

	mux     *http.ServeMux
	handler http.Handler
	pages   map[string]*template.Template
}

// New dựng máy chủ với mọi địa chỉ.
func New(conn db.Conn) (*Server, error) {
	s := &Server{DB: conn, mux: http.NewServeMux()}
	if err := s.loadTemplates(); err != nil {
		return nil, err
	}
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	s.mux.HandleFunc("GET /login", s.loginForm)
	s.mux.HandleFunc("POST /login", s.loginSubmit)
	s.mux.HandleFunc("POST /logout", s.logout)
	s.route("GET /{$}", auth.PermView, s.home)
	s.catalogRoutes()
	s.handler = http.NewCrossOriginProtection().Handler(s.withUser(s.mux))
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

type ctxKey struct{}

// withUser đọc phiên từ cookie và gắn tài khoản vào context (nil nếu chưa đăng nhập).
func (s *Server) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ck, err := r.Cookie(sessionCookie); err == nil {
			if u, err := auth.UserBySession(r.Context(), s.DB, ck.Value); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// currentUser trả tài khoản đang đăng nhập hoặc nil.
func currentUser(r *http.Request) *auth.User {
	u, _ := r.Context().Value(ctxKey{}).(*auth.User)
	return u
}

// route đăng ký một địa chỉ cần đăng nhập và quyền perm. Kiểm quyền xong mới gọi h, nên h không
// bao giờ chạy (không đọc form, không ghi gì) khi thiếu quyền.
func (s *Server) route(pattern string, perm auth.Perm, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			if r.Header.Get("HX-Request") != "" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if !auth.Can(u, perm) {
			s.forbidden(w, r, perm)
			return
		}
		h(w, r)
	})
}

var permNames = map[auth.Perm]string{
	auth.PermView:        "xem danh mục",
	auth.PermEditCatalog: "sửa danh mục hàng hóa",
	auth.PermAdmin:       "sửa thiết lập",
}

func (s *Server) forbidden(w http.ResponseWriter, r *http.Request, perm auth.Perm) {
	s.render(w, r, http.StatusForbidden, "forbidden", "Không có quyền", map[string]string{"Perm": permNames[perm]})
}

// page là dữ liệu chung cho mọi trang.
type page struct {
	Title string
	User  *auth.User
	Data  any
}

func (p page) Can(perm string) bool { return auth.Can(p.User, auth.Perm(perm)) }

var funcs = template.FuncMap{
	"join": strings.Join,
}

// loadTemplates đọc layout.html và mỗi trang thành một bộ template riêng (mỗi trang định nghĩa
// "content"; trang có thể định nghĩa thêm mảnh để htmx lấy riêng).
func (s *Server) loadTemplates() error {
	s.pages = map[string]*template.Template{}
	entries, err := fs.ReadDir(templateFS, "templates")
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".html")
		if name == "layout" {
			continue
		}
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(templateFS, "templates/layout.html", "templates/"+e.Name())
		if err != nil {
			return fmt.Errorf("template %s: %w", e.Name(), err)
		}
		s.pages[name] = t
	}
	return nil
}

// render vẽ trang name trong layout.
func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name, title string, data any) {
	s.renderBlock(w, r, status, name, "layout.html", title, data)
}

// renderBlock vẽ một mảnh (block) của trang name, vd cho htmx.
func (s *Server) renderBlock(w http.ResponseWriter, r *http.Request, status int, name, block, title string, data any) {
	t, ok := s.pages[name]
	if !ok {
		http.Error(w, "không có trang "+name, http.StatusInternalServerError)
		return
	}
	var buf strings.Builder
	if err := t.ExecuteTemplate(&buf, block, page{Title: title, User: currentUser(r), Data: data}); err != nil {
		log.Printf("vẽ %s/%s: %v", name, block, err)
		http.Error(w, "lỗi vẽ trang", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(buf.String()))
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "home", "Trang chính", nil)
}
