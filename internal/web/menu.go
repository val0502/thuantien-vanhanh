package web

import (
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
	Perm   auth.Perm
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
			{Label: "Hàng hóa", Pages: []menuPage{
				{Label: "Danh mục hàng hóa", Path: "/products", Perm: auth.PermView},
				{Label: "Nhóm, thương hiệu, đơn vị", Path: "/lists/categories", Prefix: "/lists/", Perm: auth.PermView},
				{Label: "Hàng đã xóa", Path: "/products/deleted", Perm: auth.PermAdmin},
			}},
		},
		Settings: []menuPage{
			{Label: "Nhật ký đăng nhập", Path: "/admin/login-log", Perm: auth.PermAdmin},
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
	Role       string // chức vụ ghi ở đầu danh sách tài khoản
}

var roleNames = map[auth.Role]string{
	auth.RoleOwner: "Chủ cửa hàng",
	auth.RoleStaff: "Nhân viên",
}

// buildNav lọc menu m theo quyền của u và đánh dấu trang đang mở (current là địa chỉ đang xem). Bỏ trang
// không có quyền, bỏ nhóm không còn trang; nhóm còn một trang thành link thẳng.
func buildNav(m menuDef, u *auth.User, current string) nav {
	n := nav{}
	if u != nil {
		n.Role = roleNames[u.Role]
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
		if !auth.Can(u, p.Perm) {
			continue
		}
		on := current == p.Path || (p.Prefix != "" && strings.HasPrefix(current, p.Prefix))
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

// withDemo: chế độ thử menu, viết ở T081.
func withDemo(m menuDef) menuDef { return m }
