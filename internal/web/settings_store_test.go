package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/settings"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 7 [PN-07]: ⚙ Thiết lập cửa hàng, tab Cửa hàng và tab Bán hàng; sửa số
// điện thoại: hóa đơn in số mới, nhật ký cũ → mới.
func TestQT7_Web_ThietLapCuaHang(t *testing.T) {
	s, owner, cashier := newTestServer(t)
	loadSmall(t, s)
	// Thu ngân xem được (như tab Bán hàng, đặc tả 002 câu chuyện 8.1), không có ô sửa, nút lưu.
	if code, b := get(cashier, "/settings/store", nil); code != http.StatusOK || strings.Contains(b, `name="`+settings.KeyStorePhone+`"`) || strings.Contains(b, "Lưu thiết lập") {
		t.Errorf("Thu ngân xem thiết lập cửa hàng: %d", code)
	}
	code, body := get(owner, "/settings/store", nil)
	if code != http.StatusOK {
		t.Fatalf("GET /settings/store: %d", code)
	}
	// Ô ngân hàng chuyển sang tab Tài khoản ngân hàng (009 plan mục 9).
	for _, want := range []string{`href="/settings/sales"`, `name="` + settings.KeyStorePhone + `"`, `href="/settings/banks"`,
		`name="` + settings.KeyStoreAddress + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("tab Cửa hàng thiếu %s", want)
		}
	}
	if strings.Contains(body, `name="`+settings.KeyReturnDays+`"`) {
		t.Error("tab Cửa hàng lẫn thiết lập bán hàng")
	}
	_, sales := get(owner, "/settings/sales", nil)
	if strings.Contains(sales, `name="`+settings.KeyStorePhone+`"`) || !strings.Contains(sales, `name="`+settings.KeyReturnDays+`"`) || !strings.Contains(sales, `href="/settings/store"`) {
		t.Error("tab Bán hàng: có thiết lập bán hàng, không có ô cửa hàng, có link sang tab Cửa hàng")
	}
	// Menu ⚙: một mục Thiết lập cửa hàng, đánh dấu ở cả hai tab.
	for _, cur := range []string{"/settings/store", "/settings/sales"} {
		var on []string
		n := 0
		for _, p := range buildNav(siteMenu(false), ownerUser, cur).Settings {
			if p.Label == "Thiết lập cửa hàng" {
				n++
			}
			if p.On {
				on = append(on, p.Label)
			}
		}
		if n != 1 || len(on) != 1 || on[0] != "Thiết lập cửa hàng" {
			t.Errorf("%s: ⚙ phải có đúng một mục Thiết lập cửa hàng, đang đánh dấu: %v", cur, on)
		}
	}

	// Ô sai (tên quá 200 ký tự): không đổi ô nào, giữ chữ đã gõ. Ô bán hàng gửi lên tab này bị bỏ qua.
	rec := owner.do("POST", "/settings/store", url.Values{settings.KeyStorePhone: {"0291 000 0001"}, settings.KeyStoreName: {strings.Repeat("a", 201)}, settings.KeyReturnDays: {"99"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `value="0291 000 0001"`) {
		t.Errorf("tên trống: %d", rec.Code)
	}
	rec = owner.do("POST", "/settings/store", url.Values{settings.KeyStorePhone: {"0291 000 0001"}, settings.KeyReturnDays: {"99"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	cfg, err := settings.Sales(context.Background(), s.DB)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.StorePhone != "0291 000 0001" || cfg.ReturnDays == 99 {
		t.Errorf("sau lưu: điện thoại %q, số ngày trả %d", cfg.StorePhone, cfg.ReturnDays)
	}
	var n int
	if err := s.DB.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = 'setting' AND field = $1
		AND COALESCE(old_value->>'text', '') = '' AND new_value->>'text' = '0291 000 0001'`, settings.KeyStorePhone).Scan(&n); err != nil || n != 1 {
		t.Errorf("nhật ký số điện thoại: %d %v", n, err)
	}
	o := order10(t, s, 1000000)
	if _, prn := get(owner, fmt.Sprintf("/sales/%d/print", o.ID), nil); !strings.Contains(prn, "0291 000 0001") {
		t.Error("hóa đơn in phải có số điện thoại mới")
	}
	if code, _ := get(owner, "/settings/store", nil); code != http.StatusOK {
		t.Fatal(code)
	}
	if rec := cashier.do("POST", "/settings/store", url.Values{settings.KeyStorePhone: {"1"}}); rec.Code != http.StatusForbidden {
		t.Errorf("Thu ngân lưu: %d", rec.Code)
	}
}

// T019: menu thử (demo) không có mục trùng tên trong cùng nhóm, không còn trang ảo Thông tin cửa hàng.
func TestQT7_MenuThuKhongTrung(t *testing.T) {
	n := buildNav(siteMenu(true), ownerUser, "/products")
	seen := map[string]bool{}
	for _, p := range n.Settings {
		if seen[p.Label] {
			t.Errorf("⚙ trùng mục %q", p.Label)
		}
		seen[p.Label] = true
		if p.Label == "Thông tin cửa hàng" {
			t.Error("còn trang ảo Thông tin cửa hàng")
		}
	}
	groups := map[string]int{}
	for _, it := range n.Items {
		groups[it.Label]++
		pages := map[string]bool{}
		for _, p := range it.Pages {
			if pages[p.Label] {
				t.Errorf("nhóm %s trùng trang %q", it.Label, p.Label)
			}
			pages[p.Label] = true
		}
	}
	for g, c := range groups {
		if c > 1 {
			t.Errorf("menu thử có %d nhóm %q", c, g)
		}
	}
}
