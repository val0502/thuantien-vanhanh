package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/catalog"
)

// Câu chuyện 5 trên màn hình (HH-08; contracts/man-hinh.md): ngừng, cho bán lại, đổi mã, xóa ở popup
// Sửa; hàng đã xóa và khôi phục chỉ cho quản trị; lịch sử thay đổi.
func TestUS5_ManHinh(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()
	product := func(t *testing.T, id int64) *catalog.Product {
		t.Helper()
		p, err := catalog.GetProduct(ctx, s.DB, id)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	post := func(path string, form url.Values) (int, string, http.Header) {
		if form == nil {
			form = url.Values{}
		}
		rec := owner.do("POST", path, form, hx...)
		return rec.Code, rec.Body.String(), rec.Header()
	}
	changed := func(t *testing.T, h http.Header) {
		t.Helper()
		if !strings.Contains(h.Get("HX-Trigger"), "catalog-changed") {
			t.Fatalf("muốn đóng popup, tải lại bảng (HX-Trigger catalog-changed), được %q", h.Get("HX-Trigger"))
		}
	}
	sh := productID(t, s, "SH-2X4-12")
	mat := productID(t, s, "TON-HS-PHANG-4D")

	// Menu "Hàng đã xóa" (T091, T070): chỉ quản trị thấy.
	t.Run("MenuHangDaXoa", func(t *testing.T) {
		header := func(c *client) string {
			_, body := get(c, "/products", nil)
			return body[:strings.Index(body, "</header>")]
		}
		if !strings.Contains(header(owner), `href="/products/deleted"`) {
			t.Error("chủ: menu thiếu Hàng đã xóa")
		}
		if strings.Contains(header(staff), "/products/deleted") {
			t.Error("nhân viên thấy Hàng đã xóa")
		}
	})

	t.Run("NutOPopupSua", func(t *testing.T) {
		_, body := get(owner, fmt.Sprintf("/products/%d/edit", sh), nil, hx...)
		for _, want := range []string{
			fmt.Sprintf(`hx-post="/products/%d/discontinue"`, sh), fmt.Sprintf(`hx-post="/products/%d/code"`, sh),
			fmt.Sprintf(`hx-post="/products/%d/delete"`, sh), `name="new_code"`, "Ngừng kinh doanh", "Đổi mã", "Xóa",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("popup sửa thiếu %s", want)
			}
		}
	})

	t.Run("NgungVaChoBanLai", func(t *testing.T) {
		code, body, h := post(fmt.Sprintf("/products/%d/discontinue", sh), nil)
		if code != http.StatusOK {
			t.Fatalf("ngừng: %d %s", code, body)
		}
		changed(t, h)
		if product(t, sh).Status != catalog.StatusDiscontinued {
			t.Fatal("chưa ngừng")
		}
		_, body = get(owner, fmt.Sprintf("/products/%d/edit", sh), nil, hx...)
		if !strings.Contains(body, fmt.Sprintf(`hx-post="/products/%d/reactivate"`, sh)) || !strings.Contains(body, "Cho bán lại") {
			t.Fatal("hàng đã ngừng phải có nút Cho bán lại")
		}
		code, _, h = post(fmt.Sprintf("/products/%d/reactivate", sh), nil)
		if code != http.StatusOK || product(t, sh).Status != catalog.StatusActive {
			t.Fatalf("cho bán lại: %d", code)
		}
		changed(t, h)
	})

	// Tiêu chí 5.6: ngừng nguyên liệu thì trang cảnh báo liệt kê hàng chế biến, gửi lại kèm confirm=1.
	t.Run("NgungNguyenLieuCanhBao", func(t *testing.T) {
		code, body, _ := post(fmt.Sprintf("/products/%d/discontinue", mat), nil)
		if code != http.StatusOK || !strings.Contains(body, "TON-HS-SV-4D") || !strings.Contains(body, `name="confirm"`) {
			t.Fatalf("cảnh báo: %d %s", code, body)
		}
		if product(t, mat).Status != catalog.StatusActive {
			t.Fatal("chưa xác nhận mà đã ngừng")
		}
		code, _, h := post(fmt.Sprintf("/products/%d/discontinue", mat), url.Values{"confirm": {"1"}})
		if code != http.StatusOK || product(t, mat).Status != catalog.StatusDiscontinued {
			t.Fatalf("xác nhận ngừng: %d", code)
		}
		changed(t, h)
	})

	// Tiêu chí 5.2.
	t.Run("DoiMa", func(t *testing.T) {
		code, body, _ := post(fmt.Sprintf("/products/%d/code", sh), url.Values{"new_code": {"ton-hs-sv-4d"}})
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, "đã thuộc hàng TON-HS-SV-4D") || !strings.Contains(body, `value="TON-HS-SV-4D"`) {
			t.Fatalf("mã trùng: %d %s", code, body)
		}
		code, _, h := post(fmt.Sprintf("/products/%d/code", sh), url.Values{"new_code": {"sh-2x4-12-moi"}})
		if code != http.StatusOK || product(t, sh).Code != "SH-2X4-12-MOI" {
			t.Fatalf("đổi mã: %d", code)
		}
		changed(t, h)
	})

	// Tiêu chí 5.4–5.7: xóa (từ chối kèm lý do), đã xóa và khôi phục chỉ cho quản trị.
	t.Run("XoaVaKhoiPhuc", func(t *testing.T) {
		code, body, _ := post(fmt.Sprintf("/products/%d/delete", mat), nil)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, "TON-HS-SV-4D") || !strings.Contains(body, "ngừng kinh doanh") {
			t.Fatalf("xóa nguyên liệu: %d %s", code, body)
		}
		if product(t, mat).DeletedAt != nil {
			t.Fatal("nguyên liệu bị xóa")
		}
		id, err := catalog.CreateProduct(ctx, s.DB, ownerOp(t, s), catalog.ProductInput{Code: "WEB-XOA", Name: "Hàng thêm nhầm",
			CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true})
		if err != nil {
			t.Fatal(err)
		}
		code, _, h := post(fmt.Sprintf("/products/%d/delete", id), nil)
		if code != http.StatusOK || product(t, id).DeletedAt == nil {
			t.Fatalf("xóa: %d", code)
		}
		changed(t, h)
		// Hàng đã xóa: không mở form sửa được, không thấy ở danh sách thường.
		if code, _ := get(owner, fmt.Sprintf("/products/%d/edit", id), nil, hx...); code != http.StatusNotFound {
			t.Fatalf("sửa hàng đã xóa: %d", code)
		}
		// Mục "đã xóa": nhân viên 403, quản trị thấy hàng, ai xóa, nút khôi phục.
		if rec := staff.do("GET", "/products/deleted", nil); rec.Code != http.StatusForbidden {
			t.Fatalf("nhân viên xem đã xóa: %d", rec.Code)
		}
		rec := owner.do("GET", "/products/deleted", nil)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/products?status=deleted" {
			t.Fatalf("quản trị xem đã xóa: %d %s", rec.Code, rec.Header().Get("Location"))
		}
		_, body = get(owner, fmt.Sprintf("/products/%d/row", id), nil, hx...)
		if !strings.Contains(body, fmt.Sprintf(`hx-post="/products/%d/restore"`, id)) || !strings.Contains(body, "chu") {
			t.Fatalf("dòng hàng đã xóa thiếu nút khôi phục, người xóa: %s", body)
		}
		if _, body := get(staff, fmt.Sprintf("/products/%d/row", id), nil, hx...); strings.Contains(body, "/restore") {
			t.Fatal("nhân viên thấy nút khôi phục")
		}
		for _, h := range [][]string{nil, hx} {
			if rec := staff.do("POST", fmt.Sprintf("/products/%d/restore", id), url.Values{}, h...); rec.Code != http.StatusForbidden {
				t.Fatalf("nhân viên khôi phục: %d", rec.Code)
			}
		}
		// Mã đã có hàng khác dùng: đòi mã mới.
		if _, err := catalog.CreateProduct(ctx, s.DB, ownerOp(t, s), catalog.ProductInput{Code: "WEB-XOA", Name: "Hàng mới dùng mã",
			CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true}); err != nil {
			t.Fatal(err)
		}
		code, body, _ = post(fmt.Sprintf("/products/%d/restore", id), nil)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, `name="new_code"`) || !strings.Contains(body, "WEB-XOA") {
			t.Fatalf("khôi phục mã đã bị dùng: %d %s", code, body)
		}
		code, _, h = post(fmt.Sprintf("/products/%d/restore", id), url.Values{"new_code": {"web-xoa-2"}})
		p := product(t, id)
		if code != http.StatusOK || p.DeletedAt != nil || p.Code != "WEB-XOA-2" {
			t.Fatalf("khôi phục: %d %+v", code, p)
		}
		changed(t, h)
	})

	// Tiêu chí 4.7, 5.3: lịch sử thay đổi (tab ở dòng chi tiết).
	t.Run("LichSu", func(t *testing.T) {
		_, body := get(owner, fmt.Sprintf("/products/%d/row", sh), nil, hx...)
		if !strings.Contains(body, fmt.Sprintf(`hx-get="/products/%d/history"`, sh)) || !strings.Contains(body, "Lịch sử thay đổi") {
			t.Fatal("dòng chi tiết thiếu tab lịch sử")
		}
		code, body := get(staff, fmt.Sprintf("/products/%d/history", sh), nil, hx...)
		if code != http.StatusOK || strings.Contains(body, "<html") {
			t.Fatalf("lịch sử (mảnh): %d", code)
		}
		for _, want := range []string{"Đổi mã", "SH-2X4-12", "SH-2X4-12-MOI", "Ngừng kinh doanh", "Cho bán lại", "chu"} {
			if !strings.Contains(body, want) {
				t.Errorf("lịch sử thiếu %q", want)
			}
		}
		if code, body := get(staff, fmt.Sprintf("/products/%d/history", sh), nil); code != http.StatusOK || !strings.Contains(body, "<html") {
			t.Fatalf("lịch sử (trang đủ): %d", code)
		}
		// Hàng đã xóa: chỉ quản trị xem lịch sử.
		id, err := catalog.CreateProduct(ctx, s.DB, ownerOp(t, s), catalog.ProductInput{Code: "WEB-XOA-LS", Name: "Hàng xóa xem lịch sử",
			CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true})
		if err != nil {
			t.Fatal(err)
		}
		if code, _, _ := post(fmt.Sprintf("/products/%d/delete", id), nil); code != http.StatusOK {
			t.Fatalf("xóa: %d", code)
		}
		if code, _ := get(staff, fmt.Sprintf("/products/%d/history", id), nil, hx...); code != http.StatusNotFound {
			t.Fatalf("nhân viên xem lịch sử hàng đã xóa: %d", code)
		}
		if code, body := get(owner, fmt.Sprintf("/products/%d/history", id), nil, hx...); code != http.StatusOK || !strings.Contains(body, "Xóa") {
			t.Fatalf("quản trị xem lịch sử hàng đã xóa: %d", code)
		}
	})
}
