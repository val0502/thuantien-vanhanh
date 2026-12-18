package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
)

// loadSmall nhập danh mục nhỏ (smallCatalog) qua đường nhập file.
func loadSmall(t *testing.T, s *Server) {
	t.Helper()
	ctx := context.Background()
	var owner int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'chu'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: owner}
	id, pv, err := catalogfile.Upload(ctx, s.DB, op, "Nho.xlsx", xlsxBytes(t, smallCatalog()))
	if err != nil || len(pv.Errors) != 0 {
		t.Fatalf("%v %+v", err, pv)
	}
	if _, err := catalogfile.Confirm(ctx, s.DB, op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
}

func productID(t *testing.T, s *Server, code string) int64 {
	t.Helper()
	p, err := catalog.GetProductByCode(context.Background(), s.DB, code)
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func get(c *client, path string, q url.Values, hdr ...string) (int, string) {
	c.t.Helper()
	if q != nil {
		path += "?" + q.Encode()
	}
	rec := c.do("GET", path, nil, hdr...)
	return rec.Code, rec.Body.String()
}

// Tiêu chí 3.1–3.3 qua web: nhân viên xem được; trang đủ, hoặc mảnh bảng khi htmx gọi.
func TestUS3_DanhSachQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)

	code, body := get(staff, "/products", nil)
	if code != http.StatusOK || !strings.Contains(body, "<html") || !strings.Contains(body, `name="q"`) {
		t.Fatalf("trang đủ: %d %s", code, body)
	}
	for _, want := range []string{"SH-2X4-12", "TON-HS-PHANG-4D", "TON-HS-SV-4D", "cây", "SẮT THÉP&gt;&gt;SẮT HỘP"} {
		if !strings.Contains(body, want) {
			t.Errorf("thiếu %q", want)
		}
	}

	code, body = get(staff, "/products", url.Values{"q": {"sat hop 20x40"}}, "HX-Request", "true")
	if code != http.StatusOK || strings.Contains(body, "<html") || !strings.Contains(body, "SH-2X4-12") || strings.Contains(body, "TON-HS") {
		t.Fatalf("mảnh bảng: %d %s", code, body)
	}

	_, body = get(staff, "/products", url.Values{"q": {"sh-2x4-12-met"}})
	if !strings.Contains(body, "SH-2X4-12") || !strings.Contains(body, "mã cũ của đơn vị m") {
		t.Fatalf("mã cũ: %s", body)
	}

	_, body = get(staff, "/products", url.Values{"status": {"processed"}}, "HX-Request", "true")
	if !strings.Contains(body, "TON-HS-SV-4D") || strings.Contains(body, "TON-HS-PHANG-4D") || !strings.Contains(body, "chế biến") {
		t.Fatalf("lọc hàng chế biến: %s", body)
	}

	var cat int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM categories WHERE name = 'TÔN - MÁI' AND parent_id IS NULL`).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, "/products", url.Values{"category": {fmt.Sprint(cat)}}, "HX-Request", "true")
	if strings.Contains(body, "SH-2X4-12") || !strings.Contains(body, "TON-HS-PHANG-4D") {
		t.Fatalf("lọc nhóm: %s", body)
	}

	if code, _ := get(staff, "/products", url.Values{"status": {"khong-co"}}); code != http.StatusBadRequest {
		t.Fatalf("bộ lọc sai: %d", code)
	}
	if code, _ := get(&client{t: t, srv: s}, "/products", nil); code != http.StatusSeeOther {
		t.Fatalf("chưa đăng nhập: %d", code)
	}
}

// Tiêu chí 3.4, 3.5 qua web. Sửa 14/12/2026 (tiêu chí 3.11): bỏ trang riêng, xem ở phần chi tiết mở
// dưới dòng (/products/{id}/row); nút Sửa (chỉ người có quyền sửa danh mục) kiểm ở Phase 6 (T059).
func TestUS3_ChiTietQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")

	code, body := get(staff, fmt.Sprintf("/products/%d/row", id), nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	for _, want := range []string{"SH-2X4-12", "Sắt hộp chữ nhật mạ kẽm Cường Phát", "1 cây = 6 m", "20x40mm", "1.2mm", "SH-2X4-12-MET", "5.94"} {
		if !strings.Contains(body, want) {
			t.Errorf("chi tiết thiếu %q", want)
		}
	}
	if strings.Contains(body, fmt.Sprintf("/products/%d/edit", id)) {
		t.Error("nhân viên không thấy nút sửa")
	}

	_, body = get(staff, fmt.Sprintf("/products/%d/row", productID(t, s, "TON-HS-PHANG-4D")), nil)
	if !strings.Contains(body, "/products?q=TON-HS-SV-4D") || !strings.Contains(body, "Tôn 9 sóng vuông") {
		t.Fatalf("hàng chế biến dùng nó: %s", body)
	}
	_, body = get(staff, fmt.Sprintf("/products/%d/row", productID(t, s, "TON-HS-SV-4D")), nil)
	if !strings.Contains(body, "TON-HS-PHANG-4D") {
		t.Fatalf("nguyên liệu: %s", body)
	}

	for _, p := range []string{"/products/999999999/row", "/products/abc/row"} {
		if code, _ := get(staff, p, nil); code != http.StatusNotFound {
			t.Errorf("%s: %d", p, code)
		}
	}
}

// Review phase 5: htmx khôi phục lịch sử (nút Back) phải nhận trang đủ; trang và mảnh khác nhau theo
// HX-Request nên phải báo Vary để trình duyệt không lấy nhầm từ bộ nhớ đệm.
func TestUS3_LichSuVaBoNhoDem(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	rec := staff.do("GET", "/products?q=sat", nil, "HX-Request", "true", "HX-History-Restore-Request", "true")
	if !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("khôi phục lịch sử phải là trang đủ: %s", rec.Body.String())
	}
	for _, hdr := range [][]string{nil, {"HX-Request", "true"}} {
		if v := staff.do("GET", "/products", nil, hdr...).Header().Values("Vary"); !strings.Contains(strings.Join(v, ","), "HX-Request") {
			t.Errorf("thiếu Vary: HX-Request (%v): %v", hdr, v)
		}
	}
	_, body := get(staff, "/products", nil)
	if !strings.Contains(body, `hx-replace-url="true"`) || strings.Contains(body, "hx-push-url") || !strings.Contains(body, `hx-sync="this:replace"`) {
		t.Errorf("ô tìm: thay địa chỉ (không chồng lịch sử), yêu cầu mới bỏ yêu cầu cũ")
	}
}

// Hàng đã xóa: nhân viên không thấy; quản trị viên thấy, kèm nhãn đã xóa, không có nút sửa. Sửa
// 14/12/2026: xem ở phần chi tiết dòng (tiêu chí 3.14), không còn trang riêng.
func TestUS3_ChiTietHangDaXoa(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	if _, err := s.DB.Exec(context.Background(), `UPDATE products SET deleted_at = now(),
		deleted_by = (SELECT id FROM users WHERE username = 'chu') WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/products/%d/row", id)
	if code, _ := get(staff, path, nil); code != http.StatusNotFound {
		t.Fatalf("nhân viên: %d", code)
	}
	code, body := get(owner, path, nil)
	if code != http.StatusOK || !strings.Contains(body, "đã xóa") || strings.Contains(body, fmt.Sprintf("/products/%d/edit", id)) {
		t.Fatalf("quản trị viên: %d %s", code, body)
	}
}
