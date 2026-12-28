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
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
	"thuantien/internal/images"
	"thuantien/internal/money"
	"thuantien/internal/units"
	"thuantien/internal/vietqr"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

const (
	sessionCookie = "tt_session"
	deviceCookie  = "tt_device" // mã máy quen (tiêu chí 6.10)
)

// Server là ứng dụng web.
type Server struct {
	DB db.Conn
	// SecureCookie đặt cờ Secure cho cookie phiên (bật khi chạy qua HTTPS).
	SecureCookie bool
	// TrustProxy: chạy sau proxy (Cloud Run) thì lấy địa chỉ máy khách từ giá trị cuối của
	// X-Forwarded-For (giá trị đầu do máy khách tự gửi, giả được).
	TrustProxy bool
	// Now là đồng hồ (test thay được).
	Now func() time.Time
	// Log là log vận hành (FR-037), mặc định slog.Default().
	Log *slog.Logger
	// Images là kho ảnh hàng, Fetcher tải link ảnh ngoài khi nhập file (FR-038). nil: không chép ảnh
	// (link ngoài thành cảnh báo), không có ảnh để trả.
	Images  *images.Store
	Fetcher images.Fetcher

	mux *http.ServeMux
	// routes: sổ mọi đường dẫn cần quyền (route, routeAny); publicPaths: đường dẫn không cần quyền (public).
	// Test routes_test.go đi hết sổ (research R3).
	routes      []routeInfo
	publicPaths []string
	// demoMenu: chế độ thử menu (EnableDemoMenu, menu.go).
	demoMenu bool
	handler  http.Handler
	pages    map[string]*template.Template
}

// New dựng máy chủ với mọi địa chỉ.
func New(conn db.Conn) (*Server, error) {
	s := &Server{DB: conn, mux: http.NewServeMux(), Now: time.Now, Log: slog.Default()}
	if err := s.loadTemplates(); err != nil {
		return nil, err
	}
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}
	s.public("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	s.public("GET /login", http.HandlerFunc(s.loginForm))
	s.public("POST /login", http.HandlerFunc(s.loginSubmit))
	s.public("POST /logout", http.HandlerFunc(s.logout))
	s.route("GET /{$}", auth.PermView, s.home)
	s.catalogRoutes()
	s.editRoutes()
	s.statusRoutes()
	s.bulkRoutes()
	s.settingsRoutes()
	s.priceRoutes()
	s.salesRoutes()
	s.customerRoutes()
	s.customerPageRoutes()
	s.deliverySetupRoutes()
	s.shippingRoutes()
	s.addressRoutes()
	s.bankRoutes()
	s.cashRoutes()
	s.cashSlipRoutes()
	s.cashTransferRoutes()
	s.cashCloseRoutes()
	s.debtRoutes()
	s.reportRoutes()
	s.productBookedRoutes()
	s.deliveryRoutes()
	s.deliveryEditRoutes()
	s.purchaseRoutes()
	s.supplierRoutes()
	s.accountRoutes()
	s.roleRoutes()
	s.staffRoutes()
	s.auditRoutes()
	s.route("GET /products", auth.PermView, s.productList)
	s.route("GET /products/{id}/row", auth.PermView, s.productRow)
	s.route("GET /families/{id}/rows", auth.PermView, s.familyRows)
	s.route("POST /prefs/products", auth.PermView, s.savePrefs)
	s.route("GET /images/{key}/{file}", auth.PermView, s.imageFile)
	s.route("GET /admin/login-log", auth.PermAdmin, s.loginLog)
	s.handler = s.logRequests(securityHeaders(http.NewCrossOriginProtection().Handler(s.withUser(s.mux))))
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// securityHeaders đặt tiêu đề bảo mật cho mọi trả lời (FR-036): chặn nhúng khung, chặn đoán kiểu nội
// dung, không gửi đường dẫn sang trang khác.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// importer là đường nhập, xuất file mẫu kèm ảnh.
func (s *Server) importer() *catalogfile.Importer {
	return &catalogfile.Importer{Store: s.Images, Fetcher: s.Fetcher}
}

// baseURL là địa chỉ trang như máy khách thấy (để ghi link ảnh vào file xuất).
func (s *Server) baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || s.TrustProxy && r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// clientIP là địa chỉ mạng của máy gửi yêu cầu (FR-031).
func (s *Server) clientIP(r *http.Request) string {
	if s.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

type ctxKey struct{}

// withUser đọc phiên từ cookie và gắn tài khoản vào context (nil nếu chưa đăng nhập).
func (s *Server) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ck, err := r.Cookie(sessionCookie); err == nil {
			if u, err := auth.UserBySession(r.Context(), s.DB, ck.Value, s.Now()); err == nil {
				r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
				if info, ok := r.Context().Value(logKey{}).(*requestInfo); ok {
					info.user = u.Username
				}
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
	s.routeAny(pattern, []auth.Perm{perm}, h)
}

// routeInfo là một dòng của sổ đường dẫn: mẫu và các quyền (có một là đủ).
type routeInfo struct {
	Pattern string
	Perms   []auth.Perm
}

// public đăng ký đường dẫn không cần quyền. Chỉ dùng cho danh sách cố định của FR-505 (test
// TestQT3_1_DuongDanKhongCanQuyen giữ danh sách).
func (s *Server) public(pattern string, h http.Handler) {
	s.publicPaths = append(s.publicPaths, pattern)
	s.mux.Handle(pattern, h)
}

// routeAny như route nhưng có một trong các quyền perms là đủ (vd xem phiếu kiểm: người lập hoặc người duyệt).
func (s *Server) routeAny(pattern string, perms []auth.Perm, h http.HandlerFunc) {
	s.routes = append(s.routes, routeInfo{Pattern: pattern, Perms: perms})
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
		if u.MustChange { // mật khẩu tạm: chỉ vào được trang đổi mật khẩu (câu chuyện 1.4)
			if r.Header.Get("HX-Request") != "" {
				w.Header().Set("HX-Redirect", "/account/password")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/account/password", http.StatusSeeOther)
			return
		}
		for _, p := range perms {
			if auth.Can(u, p) {
				h(w, r)
				return
			}
		}
		s.forbidden(w, r, perms[0])
	})
}

func (s *Server) forbidden(w http.ResponseWriter, r *http.Request, perm auth.Perm) {
	if r.Header.Get("HX-Request") != "" {
		// htmx không thay phần trang bằng trang lỗi; app.js hiện lời báo này (câu chuyện 3.2).
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprintf(w, "Anh/chị không có quyền %s.", lowerFirst(auth.PermName(perm)))
		return
	}
	s.render(w, r, http.StatusForbidden, "forbidden", "Không có quyền", map[string]string{"Perm": lowerFirst(auth.PermName(perm))})
}

// lowerFirst viết thường chữ đầu (tên quyền đứng giữa câu).
func lowerFirst(s string) string {
	for i, r := range s {
		return strings.ToLower(string(r)) + s[i+utf8.RuneLen(r):]
	}
	return s
}

// page là dữ liệu chung cho mọi trang.
type page struct {
	Title string
	User  *auth.User
	Nav   nav // thanh menu đã lọc theo quyền (menu.go)
	Data  any
}

func (p page) Can(perm string) bool { return auth.Can(p.User, auth.Perm(perm)) }

var funcs = template.FuncMap{
	"join": strings.Join,
	// bankFormFor: biểu mẫu sửa tài khoản a (nil: biểu mẫu thêm trống), settings_banks.html.
	"bankFormFor": bankFormForAccount,
	// addmenu: dữ liệu menu "+ Thêm hàng ▾" chọn loại hàng (template "addmenu" ở layout.html).
	"addmenu": addMenu,
	// lower: chữ thường, cho "Chọn độ dày" từ tên thuộc tính "ĐỘ DÀY".
	"lower": strings.ToLower,
	// attrRow: dữ liệu một thuộc tính ở thanh lọc (template "attr" ở product_list.html).
	"attrRow": func(d productListData, a catalog.AttributeOption) attrRowData { return attrRowData{D: d, A: a} },
	// vntime viết thời điểm theo giờ Việt Nam: 03/02/2026 09:15.
	"vntime": func(t time.Time) string { return t.In(vnZone).Format("02/01/2006 15:04") },
	// vnclock: giờ trước ngày, "15:04 02/01/2006" (hạn giá trên phiếu tạm tính).
	"vnclock": func(t time.Time) string { return t.In(vnZone).Format("15:04 02/01/2006") },
	// num viết số nguyên có dấu chấm ngăn hàng nghìn: 2.356.
	"num": formatInt,
	// vndate: ngày theo giờ Việt Nam: 03/02/2026.
	"vndate": func(t time.Time) string { return t.In(vnZone).Format("02/01/2006") },
	// bankPick, banks: ô chọn ngân hàng dùng chung (specs/009-so-quy câu chuyện 7, define "bank_pick", "bank_list").
	"bankPick": bankPick,
	"banks":    vietqr.Banks,
	// vnday: ngày tháng theo giờ Việt Nam: 03/02.
	"vnday": func(t time.Time) string { return t.In(vnZone).Format("02/01") },
	"rowv":  func(r catalog.ListRow, t tableView) rowView { return rowView{Row: r, T: t} },
	"cellv": func(h *catalog.Hit, t tableView, c column) cellView {
		return cellView{H: h, E: t.Extras[h.ID], C: c}
	},
	"add": func(a, b int) int { return a + b },
	// priceTab: dữ liệu tab Giá trong dòng mở chi tiết (prices.go).
	"priceTab": priceTab,
	// money: số tiền đồng kiểu Việt Nam (209.000); nil = trống.
	"money": catalog.MoneyText,
	// vnd: số tiền đồng (int64) có dấu chấm ngăn nghìn: 1.284.500.
	"vnd": money.Format,
	// vndrat: tiền dạng phân số (giá vốn bình quân) làm tròn đồng.
	"vndrat": func(r *big.Rat) string { return money.Format(money.Round(r)) },
	// methodLabel: chữ cách giao (Xe nhà, Xe ngoài, Khách lấy).
	"methodLabel": delivery.MethodLabel,
	// fieldName: tên trường của khách trong nhật ký (customers_page.go).
	"fieldName": custFieldName,
	"sub":       func(a, b int) int { return a - b },
	// orderItems, orderWhen: dòng của trang Đơn hàng (sales_orders.go).
	"orderItems": orderItems,
	"orderWhen":  orderWhen,
	// subi, deref: số tiền int64 (phiếu in: giảm = giá lẻ − giá bán).
	"subi":   func(a, b int64) int64 { return a - b },
	"addi":   func(a, b int64) int64 { return a + b },
	"inc":    func(i int) int { return i + 1 },
	"deref":  func(p *int64) int64 { return *p },
	"derefT": func(p *time.Time) time.Time { return *p },
	// expiryTag: nhãn hết hạn hợp đồng, bằng lái (staff.go).
	"expiryTag": expiryTag,
	// isodate: giá trị ô type=date (yyyy-mm-dd), trống khi nil.
	"isodate": func(p *time.Time) string {
		if p == nil {
			return ""
		}
		return p.Format("2006-01-02")
	},
	// qty: số lượng kiểu Việt Nam, dấu phẩy thập phân (10,3).
	"qty": func(r *big.Rat) string {
		if r == nil {
			return ""
		}
		s, _ := units.FormatDecimal(r)
		return strings.Replace(s, ".", ",", 1)
	},
	// pageSizeOpts: các lựa chọn "Mỗi trang" theo thứ tự.
	"pageSizeOpts": func() []string { return []string{"20", "50", "100", "all"} },
	// dec viết số thập phân (big.Rat) để hiển thị.
	// pnshow: số lượng để đọc, dấu chấm ngăn nghìn (phiếu nhập).
	"pnshow": pnShow,
	"dec": func(r *big.Rat) string {
		if r == nil {
			return ""
		}
		s, _ := units.FormatDecimal(r)
		return s
	},
}

// loadTemplates đọc layout.html và mỗi trang thành một bộ template riêng (mỗi trang định nghĩa
// "content"; trang có thể định nghĩa thêm mảnh để htmx lấy riêng).
func (s *Server) loadTemplates() error {
	s.pages = map[string]*template.Template{}
	fm := template.FuncMap{"acctPick": s.acctPick} // hàm cần cơ sở dữ liệu của máy chủ này (acct_pick.go)
	for k, v := range funcs {
		fm[k] = v
	}
	entries, err := fs.ReadDir(templateFS, "templates")
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".html")
		if name == "layout" || name == "print_parts" || name == "report_parts" {
			continue
		}
		files := []string{"templates/layout.html", "templates/" + e.Name()}
		if strings.HasPrefix(name, "print_") { // trang in: phần dùng chung (print_parts.html)
			files = append(files, "templates/print_parts.html")
		}
		if strings.HasPrefix(name, "report_") { // trang báo cáo: khung, ô lọc chung (report_parts.html)
			files = append(files, "templates/report_parts.html")
		}
		t, err := template.New("layout.html").Funcs(fm).ParseFS(templateFS, files...)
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
	if err := t.ExecuteTemplate(&buf, block, page{Title: title, User: currentUser(r), Nav: buildNav(siteMenu(s.demoMenu), currentUser(r), r.URL.Path), Data: data}); err != nil {
		s.Log.Error("vẽ trang", "page", name, "block", block, "err", err)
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
