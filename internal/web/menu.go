package web

import (
	"net/http"
	"strings"

	"thuantien/internal/auth"
)

// Thanh menu trên cùng (docs/tai-lieu-chot/giao-dien.md, chốt 16/12/2026). Mọi trang của hệ thống khai
// báo ở siteMenu, một chỗ duy nhất; layout.html vẽ từ nav đã lọc theo quyền.

// menuPage là một trang trong menu. Prefix (nếu có) là đầu địa chỉ các trang con cũng tính là trang này
// đang mở (vd /lists/ cho cả nhóm hàng, thương hiệu, đơn vị, thuộc tính).
type menuPage struct {
	Label  string
	Path   string
	Prefix string
	Perm   auth.Perm // "" = mọi tài khoản đã đăng nhập
	Or     auth.Perm // quyền thứ hai cũng mở được trang (vd Duyệt phiếu kiểm mở Kiểm kho)
	Also   []string  // các đầu địa chỉ khác cũng tính là trang này (vd các tab của Thiết lập cửa hàng)
}

// menuGroup là một mục trên thanh menu: một nhóm trang.
type menuGroup struct {
	Label string
	Pages []menuPage
}

// menuDef là toàn bộ menu: các nhóm trên thanh, các trang của nút ⚙ Thiết lập, các trang của tài khoản
// (Đăng xuất luôn có, vẽ riêng ở layout).
type menuDef struct {
	Groups   []menuGroup
	Settings []menuPage
	Account  []menuPage
}

// siteMenu là menu của hệ thống. Chỉ khai báo trang đã làm (constitution: không làm trước giao diện của
// tính năng chưa tới); demo thêm nhóm, trang ảo để thử menu trên máy phát triển (UI_DEMO_MENU=1).
func siteMenu(demo bool) menuDef {
	m := menuDef{
		Groups: []menuGroup{
			{Label: "Bán hàng", Pages: []menuPage{
				{Label: "Bán hàng", Path: "/sell", Prefix: "/sell", Perm: auth.PermSell},
			}},
			// Đơn hàng: một trang, link thẳng; đơn còn nợ là lọc "Còn nợ" của trang này, không có mục riêng
			// (FR-088, anh Dũng 22/12/2026). Prefix "/sales/" để trang xem đơn, thu nợ, đổi trả đánh dấu nhóm.
			{Label: "Đơn hàng", Pages: []menuPage{
				{Label: "Đơn hàng", Path: "/sales", Prefix: "/sales/", Perm: auth.PermSell},
			}},
			// Chờ giao: thay bảng dán phiếu (đặc tả 004 tiêu chí 2.1), sau Đơn hàng.
			{Label: "Chờ giao", Pages: []menuPage{
				{Label: "Chờ giao", Path: "/deliveries", Prefix: "/deliveries/", Perm: auth.PermSell, Or: auth.PermView}, // Xem danh mục: chỉ xem (010 FR-1012)
			}},
			// Khách hàng, Thầu: một trang mỗi nhóm (đặc tả 003, giao-dien.md 24/12/2026). Prefix "/customers/" để
			// khung chi tiết mở bằng địa chỉ riêng vẫn đánh dấu nhóm.
			{Label: "Khách hàng", Pages: []menuPage{
				{Label: "Khách hàng", Path: "/customers", Prefix: "/customers/", Perm: auth.PermSell},
			}},
			{Label: "Thầu", Pages: []menuPage{
				{Label: "Thầu", Path: "/contractors", Perm: auth.PermSell},
			}},
			{Label: "Hàng hóa", Pages: []menuPage{
				{Label: "Danh mục hàng hóa", Path: "/products", Perm: auth.PermView},
				{Label: "Nhóm, thương hiệu, đơn vị", Path: "/lists/categories", Prefix: "/lists/", Perm: auth.PermView},
				{Label: "Hàng đã xóa", Path: "/products/deleted", Perm: auth.PermAdmin},
			}},
			{Label: "Nhập hàng", Pages: []menuPage{
				{Label: "Nhập hàng", Path: "/purchases", Prefix: "/purchases", Perm: auth.PermPurchase, Or: auth.PermCancelPurchase},
			}},
			{Label: "Nhà cung cấp", Pages: []menuPage{
				{Label: "Nhà cung cấp", Path: "/suppliers", Prefix: "/suppliers/", Perm: auth.PermPurchase},
			}},
			// Sổ quỹ (specs/009-so-quy câu chuyện 2): thu ngân xem két hôm nay, quản lý xem đủ.
			{Label: "Sổ quỹ", Pages: []menuPage{
				{Label: "Sổ quỹ", Path: "/cash", Prefix: "/cash/", Perm: auth.PermCashSlip, Or: auth.PermManageCash},
			}},
			// Công nợ (009 câu chuyện 6): khách nợ mình, mình nợ nhà cung cấp.
			{Label: "Công nợ", Pages: []menuPage{
				{Label: "Công nợ", Path: "/debts", Prefix: "/debts/", Perm: auth.PermViewDebts},
			}},
			{Label: "Kiểm kho", Pages: []menuPage{
				{Label: "Kiểm kho", Path: "/counts", Prefix: "/counts/", Perm: auth.PermCount, Or: auth.PermApproveCount},
			}},
			// Nhân sự (đặc tả 007 câu chuyện 4); Chấm công, Bảng lương ở GĐ2.
			{Label: "Nhân sự", Pages: []menuPage{
				{Label: "Nhân viên", Path: "/staff", Prefix: "/staff/", Perm: auth.PermManageStaff},
			}},
			// Báo cáo (specs/010-bao-cao): chủ, quản lý.
			{Label: "Báo cáo", Pages: []menuPage{
				{Label: "Báo cáo", Path: "/reports/profit", Prefix: "/reports/", Perm: auth.PermViewReports},
			}},
		},
		Settings: []menuPage{
			{Label: "Nhật ký đăng nhập", Path: "/admin/login-log", Perm: auth.PermAdmin},
			// Các tab Cửa hàng, Bán hàng (đặc tả 007 câu chuyện 7), Tài khoản ngân hàng, Sổ quỹ (009), Dữ liệu KiotViet
			// (011) đánh dấu cùng mục.
			{Label: "Thiết lập cửa hàng", Path: "/settings/store", Prefix: "/settings/sales", Perm: auth.PermAdmin,
				Also: []string{"/settings/banks", "/settings/cash", "/legacy"}}, // /legacy: Dữ liệu KiotViet (đặc tả 011)
			{Label: "Xe giao hàng", Path: "/settings/delivery", Perm: auth.PermManageStaff},
			{Label: "Tài khoản", Path: "/accounts", Prefix: "/accounts/", Perm: auth.PermManageAccess},
			{Label: "Vai trò và quyền", Path: "/roles", Prefix: "/roles/", Perm: auth.PermManageAccess},
			{Label: "Nhật ký", Path: "/audit", Perm: auth.PermViewAudit},
			{Label: "Đổi mật khẩu của tôi", Path: "/account/password"}, // mọi tài khoản
		},
	}
	if demo {
		m = withDemo(m)
	}
	return m
}

// navPage, navItem, nav là menu đã lọc theo quyền của một tài khoản, sẵn để vẽ.
type navPage struct {
	Label string
	Path  string
	On    bool // trang đang mở
}

type navItem struct {
	Label string
	Path  string    // nhóm chỉ một trang: link thẳng; nhóm nhiều trang: rỗng
	Pages []navPage // nhóm nhiều trang: danh sách thả xuống
	On    bool      // nhóm chứa trang đang mở
}

type nav struct {
	Items      []navItem
	Settings   []navPage
	SettingsOn bool
	Account    []navPage
	Role       string // vai trò ghi ở đầu danh sách tài khoản
}

// buildNav lọc menu m theo quyền của u và đánh dấu trang đang mở (current là địa chỉ đang xem). Bỏ trang
// không có quyền, bỏ nhóm không còn trang; nhóm còn một trang thành link thẳng.
func buildNav(m menuDef, u *auth.User, current string) nav {
	n := nav{}
	if u != nil {
		n.Role = string(u.Role)
	}
	for _, g := range m.Groups {
		pages := visiblePages(g.Pages, u, current)
		if len(pages) == 0 {
			continue
		}
		it := navItem{Label: g.Label, On: anyOn(pages)}
		if len(pages) == 1 {
			it.Path = pages[0].Path
		} else {
			it.Pages = pages
		}
		n.Items = append(n.Items, it)
	}
	n.Settings = visiblePages(m.Settings, u, current)
	n.SettingsOn = anyOn(n.Settings)
	n.Account = visiblePages(m.Account, u, current)
	return n
}

func visiblePages(ps []menuPage, u *auth.User, current string) []navPage {
	var out []navPage
	for _, p := range ps {
		if u == nil || p.Perm != "" && !auth.Can(u, p.Perm) && (p.Or == "" || !auth.Can(u, p.Or)) {
			continue
		}
		on := current == p.Path || (p.Prefix != "" && strings.HasPrefix(current, p.Prefix))
		for _, a := range p.Also {
			on = on || strings.HasPrefix(current, a)
		}
		out = append(out, navPage{Label: p.Label, Path: p.Path, On: on})
	}
	return out
}

func anyOn(ps []navPage) bool {
	for _, p := range ps {
		if p.On {
			return true
		}
	}
	return false
}

// Chế độ thử menu (giao-dien.md mục 8, chỉ máy phát triển): nhóm, trang ảo của các phần sau để thử dồn
// mục, danh sách thả xuống khi trang thật chưa có. Mọi trang ảo ở /demo/{slug}, ai đăng nhập cũng xem.

func demoPage(label, slug string) menuPage {
	return menuPage{Label: label, Path: "/demo/" + slug, Perm: auth.PermView}
}

// withDemo chèn nhóm, trang ảo vào menu thật m (giữ thứ tự gần với lộ trình giai đoạn 1).
func withDemo(m menuDef) menuDef {
	var groups []menuGroup
	// Trang thật xong thì bỏ trang ảo của nó (anh Dũng 27/12/2026): đã bỏ Bán hàng, Đơn bán.
	orders := menuGroup{Label: "Đơn hàng", Pages: []menuPage{demoPage("Đơn đặt, giao nhiều đợt", "don-dat"), demoPage("Đơn sơn pha", "don-son-pha")}}
	for _, g := range m.Groups {
		if g.Label == "Hàng hóa" {
			g.Pages = append(append([]menuPage(nil), g.Pages...), demoPage("Bảng giá", "bang-gia"))
		}
		if g.Label == "Nhân sự" {
			g.Pages = append(append([]menuPage(nil), g.Pages...), demoPage("Chấm công", "cham-cong"), demoPage("Bảng lương", "bang-luong"))
		}
		if g.Label == "Đơn hàng" { // nhóm thật: gộp trang ảo vào sau trang thật, không thêm nhóm trùng tên
			g.Pages = append(append([]menuPage(nil), g.Pages...), orders.Pages...)
		}
		groups = append(groups, g)
	}
	// Không có nhóm ảo "Khách hàng", "Kho", "Báo cáo": các trang đó đã có thật (003, 006, 010).
	m.Groups = groups
	m.Settings = append([]menuPage{demoPage("Mẫu in", "mau-in")}, m.Settings...)
	m.Account = append(m.Account, demoPage("Thông tin của tôi, ảnh đại diện", "thong-tin-cua-toi"))
	return m
}

// demoLabel trả tên trang ảo theo địa chỉ, false nếu không có trang ảo đó.
func demoLabel(path string) (string, bool) {
	m := siteMenu(true)
	all := append(append([]menuPage(nil), m.Settings...), m.Account...)
	for _, g := range m.Groups {
		all = append(all, g.Pages...)
	}
	for _, p := range all {
		if p.Path == path {
			return p.Label, true
		}
	}
	return "", false
}

// EnableDemoMenu bật chế độ thử menu (UI_DEMO_MENU=1): menu có trang ảo, đăng ký GET /demo/{slug}. Gọi
// trước khi chạy máy chủ, một lần.
func (s *Server) EnableDemoMenu() {
	if s.demoMenu {
		return
	}
	s.demoMenu = true
	s.route("GET /demo/{slug}", auth.PermView, func(w http.ResponseWriter, r *http.Request) {
		label, ok := demoLabel(r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.render(w, r, http.StatusOK, "demo", label, label)
	})
}
