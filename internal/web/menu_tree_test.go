package web

import (
	"testing"

	"thuantien/internal/auth"
)

var (
	ownerUser = &auth.User{ID: 1, Username: "chu", Role: auth.RoleDirector, Director: true, Active: true}
	staffUser = &auth.User{ID: 2, Username: "thungan", Role: auth.RoleCashier, Perms: map[auth.Perm]bool{auth.PermView: true, auth.PermSell: true, auth.PermCashSlip: true}, Active: true}
)

func groupByLabel(t *testing.T, n nav, label string) navItem {
	t.Helper()
	for _, it := range n.Items {
		if it.Label == label {
			return it
		}
	}
	t.Fatalf("menu không có nhóm %q: %+v", label, n.Items)
	return navItem{}
}

func paths(ps []navPage) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Path)
	}
	return out
}

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Giao diện chung tiêu chí 1: chủ thấy "Hàng hóa" xổ 3 trang, ⚙ có Nhật ký đăng nhập.
func TestMenu_Chu(t *testing.T) {
	n := buildNav(siteMenu(false), ownerUser, "/products")
	g := groupByLabel(t, n, "Hàng hóa")
	if want := []string{"/products", "/lists/categories", "/products/deleted"}; !sameList(paths(g.Pages), want) {
		t.Fatalf("Hàng hóa: %v, muốn %v", paths(g.Pages), want)
	}
	if g.Path != "" {
		t.Fatalf("nhóm nhiều trang không phải link thẳng: %q", g.Path)
	}
	if want := []string{"/admin/login-log", "/settings/store", "/settings/delivery", "/accounts", "/roles", "/audit", "/account/password"}; !sameList(paths(n.Settings), want) {
		t.Fatalf("Thiết lập: %v", paths(n.Settings))
	}
	if n.Role != "Giám đốc" {
		t.Fatalf("chức vụ: %q", n.Role)
	}
}

// Tiêu chí 2: nhân viên không thấy Hàng đã xóa, không có ⚙.
func TestMenu_NhanVien(t *testing.T) {
	n := buildNav(siteMenu(false), staffUser, "/products")
	g := groupByLabel(t, n, "Hàng hóa")
	if want := []string{"/products", "/lists/categories"}; !sameList(paths(g.Pages), want) {
		t.Fatalf("Hàng hóa: %v, muốn %v", paths(g.Pages), want)
	}
	// Đặc tả 007 câu chuyện 1.7: mọi tài khoản có Đổi mật khẩu của tôi trong ⚙.
	if want := []string{"/account/password"}; !sameList(paths(n.Settings), want) {
		t.Fatalf("nhân viên chỉ có Đổi mật khẩu trong ⚙: %v", paths(n.Settings))
	}
	if n.Role != "Thu ngân" {
		t.Fatalf("chức vụ: %q", n.Role)
	}
}

// Tiêu chí 2: nhóm chỉ còn một trang tài khoản vào được thì là link thẳng; nhóm không còn trang nào
// thì không hiện.
func TestMenu_NhomMotTrang(t *testing.T) {
	m := menuDef{Groups: []menuGroup{
		{Label: "Kho", Pages: []menuPage{{Label: "Nhập hàng", Path: "/kho/nhap", Perm: auth.PermView}, {Label: "Kiểm kho", Path: "/kho/kiem", Perm: auth.PermAdmin}}},
		{Label: "Quản trị", Pages: []menuPage{{Label: "Sao lưu", Path: "/qt/sao-luu", Perm: auth.PermAdmin}}},
	}}
	n := buildNav(m, staffUser, "/")
	if len(n.Items) != 1 {
		t.Fatalf("muốn 1 nhóm (Quản trị rỗng phải ẩn): %+v", n.Items)
	}
	if it := n.Items[0]; it.Label != "Kho" || it.Path != "/kho/nhap" || len(it.Pages) != 0 {
		t.Fatalf("nhóm một trang phải là link thẳng: %+v", it)
	}
	n = buildNav(m, ownerUser, "/")
	if it := n.Items[0]; it.Path != "" || len(it.Pages) != 2 {
		t.Fatalf("chủ: Kho có 2 trang: %+v", it)
	}
}

// Tiêu chí 1: trang đang mở được đánh dấu ở nhóm và trong danh sách (cả trang con như /lists/brands).
func TestMenu_TrangDangMo(t *testing.T) {
	for _, tc := range []struct{ current, want string }{
		{"/products", "/products"},
		{"/products/deleted", "/products/deleted"},
		{"/lists/brands", "/lists/categories"},
	} {
		n := buildNav(siteMenu(false), ownerUser, tc.current)
		g := groupByLabel(t, n, "Hàng hóa")
		if !g.On {
			t.Errorf("%s: nhóm Hàng hóa phải được đánh dấu", tc.current)
		}
		var on []string
		for _, p := range g.Pages {
			if p.On {
				on = append(on, p.Path)
			}
		}
		if !sameList(on, []string{tc.want}) {
			t.Errorf("%s: trang đánh dấu %v, muốn %s", tc.current, on, tc.want)
		}
	}
	n := buildNav(siteMenu(false), ownerUser, "/admin/login-log")
	if groupByLabel(t, n, "Hàng hóa").On || !n.SettingsOn || !n.Settings[0].On {
		t.Fatalf("Nhật ký đăng nhập phải đánh dấu ở ⚙: %+v", n)
	}
}

// FR-088 (22/12/2026), KH-01 (24/12/2026), GH-02 (004 tiêu chí 2.1): thứ tự Bán hàng, Đơn hàng (link thẳng /sales),
// Chờ giao, Khách hàng, Thầu, Hàng hóa ▾, Nhập hàng, Nhà cung cấp, Kiểm kho (006 giao-dien.md mục nhập hàng 1); không có mục "Đơn còn nợ";
// ⚙ có Thiết lập bán hàng chỉ cho chủ; trang con của /sales (xem đơn, thu nợ, đổi trả) đánh dấu Đơn hàng,
// không đánh dấu Bán hàng (/sell, /sales cùng chữ đầu "/s").
func TestMenu_BanHangDonHang(t *testing.T) {
	for _, u := range []*auth.User{ownerUser, staffUser} {
		n := buildNav(siteMenu(false), u, "/sales")
		var labels []string
		for _, it := range n.Items {
			labels = append(labels, it.Label)
		}
		// Sổ quỹ, Công nợ sau Nhà cung cấp (009 câu chuyện 2, 6; Thu ngân có Lập phiếu thu chi, không có Xem công nợ).
		// Báo cáo cuối cùng (010, bản vẽ 17; Thu ngân không có Xem báo cáo).
		want := []string{"Bán hàng", "Đơn hàng", "Chờ giao", "Khách hàng", "Thầu", "Hàng hóa", "Nhập hàng", "Nhà cung cấp", "Sổ quỹ", "Công nợ", "Kiểm kho", "Nhân sự", "Báo cáo"}
		if u == staffUser { // Thu ngân không có Lập phiếu nhập, Lập phiếu kiểm, Quản lý nhân viên (007 FR-504)
			want = append(want[:6:6], "Sổ quỹ")
		}
		if !sameList(labels, want) {
			t.Fatalf("%s: thứ tự nhóm %v, muốn %v", u.Username, labels, want)
		}
		g := groupByLabel(t, n, "Đơn hàng")
		if g.Path != "/sales" || len(g.Pages) != 0 || !g.On {
			t.Errorf("%s: Đơn hàng phải là link thẳng /sales, đang mở: %+v", u.Username, g)
		}
		for _, it := range n.Items {
			for _, p := range append([]navPage{{Path: it.Path, Label: it.Label}}, it.Pages...) {
				if p.Path == "/sales/debts" || p.Label == "Đơn còn nợ" {
					t.Errorf("%s: không được có mục Đơn còn nợ riêng", u.Username)
				}
			}
		}
	}
	for _, cur := range []string{"/sales/12", "/sales/12/return", "/sales/debts"} {
		n := buildNav(siteMenu(false), ownerUser, cur)
		if !groupByLabel(t, n, "Đơn hàng").On || groupByLabel(t, n, "Bán hàng").On {
			t.Errorf("%s: phải đánh dấu Đơn hàng, không đánh dấu Bán hàng", cur)
		}
	}
	if n := buildNav(siteMenu(false), ownerUser, "/sell"); groupByLabel(t, n, "Đơn hàng").On {
		t.Error("/sell không được đánh dấu Đơn hàng")
	}
	n := buildNav(siteMenu(false), ownerUser, "/settings/sales")
	if len(n.Settings) != 7 || n.Settings[1].Label != "Thiết lập cửa hàng" || !n.Settings[1].On || n.Settings[0].On || !n.SettingsOn {
		t.Errorf("⚙ phải có Thiết lập bán hàng, đánh dấu khi đang mở: %+v", n.Settings)
	}
	if n := buildNav(siteMenu(false), staffUser, "/settings/sales"); !sameList(paths(n.Settings), []string{"/account/password"}) || n.SettingsOn {
		t.Errorf("nhân viên không thấy Thiết lập bán hàng trên menu: %v", paths(n.Settings))
	}
	// Chế độ thử menu: trang ảo đơn hàng gộp vào nhóm Đơn hàng thật, không thành hai nhóm trùng tên.
	d := buildNav(siteMenu(true), ownerUser, "/sales")
	count := 0
	for _, it := range d.Items {
		if it.Label == "Đơn hàng" {
			count++
			if len(it.Pages) == 0 || it.Pages[0].Path != "/sales" {
				t.Errorf("thử menu: nhóm Đơn hàng phải mở đầu bằng trang thật /sales: %+v", it.Pages)
			}
		}
	}
	if count != 1 {
		t.Errorf("thử menu: %d nhóm Đơn hàng, muốn 1", count)
	}
}
