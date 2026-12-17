package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func attrID(t *testing.T, s *Server, name string) int64 {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM attributes WHERE name = $1`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Tiêu chí 3.12: thanh lọc bên trái đủ mục, cuộn riêng, không có nút áp dụng; đổi là lọc.
func TestUS3_AC12_ThanhLoc(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	_, body := get(staff, "/products", nil)
	i := strings.Index(body, `<aside class="filters"`)
	if i < 0 {
		t.Fatalf("thiếu thanh lọc bên trái: %s", body)
	}
	side := body[i : i+strings.Index(body[i:], "</aside>")]
	for _, want := range []string{"Nhóm hàng", "Thương hiệu", "Trạng thái", "Loại hàng", "Thuộc tính", "Ngày thêm hàng",
		`name="category"`, `name="brand" type="checkbox"`, `name="status"`, `name="kind" type="checkbox" value="processed"`,
		`name="kind" type="checkbox" value="made_to_order"`, "ĐỘ DÀY", fmt.Sprintf(`value="%d:1.2mm"`, attrID(t, s, "ĐỘ DÀY")),
		`name="added"`, `value="today"`, `value="7d"`, `value="30d"`, `name="from" type="date"`, `name="to" type="date"`,
		`href="/products"`, "Bỏ lọc"} {
		if !strings.Contains(side, want) {
			t.Errorf("thanh lọc thiếu %q", want)
		}
	}
	if strings.Contains(side, `value="deleted"`) {
		t.Error("nhân viên không thấy lựa chọn Đã xóa")
	}
	if strings.Contains(body, "Áp dụng") || strings.Contains(side, `type="submit"`) || strings.Contains(side, "<button") {
		t.Error("thanh lọc không có nút áp dụng")
	}
	if !strings.Contains(body, `hx-trigger="change,`) || !strings.Contains(body, `hx-replace-url="true"`) {
		t.Error("đổi lựa chọn là lọc ngay, ghi vào địa chỉ trang")
	}
	if _, body := get(owner, "/products", nil); !strings.Contains(body, `value="deleted"`) {
		t.Error("quản trị viên thấy lựa chọn Đã xóa")
	}
	// Trang đủ mở bằng địa chỉ có lựa chọn thì giữ đúng ô đã tick (gửi link cho người khác).
	_, body = get(staff, "/products", url.Values{"kind": {"processed"}})
	if !strings.Contains(body, `value="processed" checked`) || strings.Contains(body, "TON-HS-PHANG-4D") || !strings.Contains(body, "TON-HS-SV-4D") {
		t.Fatalf("mở lại địa chỉ có lọc: %s", body)
	}
}

// Tiêu chí 3.13: lọc qua web, nhiều lựa chọn, dùng chung với ô tìm.
func TestUS3_AC13_LocQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	dd := attrID(t, s, "ĐỘ DÀY")
	_, body := get(staff, "/products", url.Values{"attr": {fmt.Sprintf("%d:1.2mm", dd)}}, "HX-Request", "true")
	if !strings.Contains(body, "SH-2X4-12") || strings.Contains(body, "TON-HS") {
		t.Fatalf("lọc 1.2mm: %s", body)
	}
	_, body = get(staff, "/products", url.Values{"attr": {fmt.Sprintf("%d:9.9mm", dd)}, "q": {"sat"}}, "HX-Request", "true")
	if strings.Contains(body, "SH-2X4-12") {
		t.Fatalf("lọc 9.9mm: %s", body)
	}
	_, body = get(staff, "/products", url.Values{"kind": {"processed", "made_to_order"}}, "HX-Request", "true")
	if !strings.Contains(body, "TON-HS-SV-4D") || strings.Contains(body, "SH-2X4-12") {
		t.Fatalf("loại hàng: %s", body)
	}
	if _, err := s.DB.Exec(context.Background(), `UPDATE products SET created_at = '2026-01-15 23:30+07' WHERE code = 'SH-2X4-12'`); err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, "/products", url.Values{"added": {"range"}, "from": {"2026-01-15"}, "to": {"2026-01-15"}}, "HX-Request", "true")
	if !strings.Contains(body, "SH-2X4-12") || strings.Contains(body, "TON-HS") {
		t.Fatalf("thêm ngày 15/1 (giờ Việt Nam, gồm cả ngày cuối): %s", body)
	}
	_, body = get(staff, "/products", url.Values{"added": {"7d"}}, "HX-Request", "true")
	if strings.Contains(body, "SH-2X4-12") || !strings.Contains(body, "TON-HS-PHANG-4D") {
		t.Fatalf("7 ngày: %s", body)
	}
	for _, q := range []url.Values{{"attr": {"abc"}}, {"kind": {"x"}}, {"added": {"1nam"}}, {"added": {"range"}, "from": {"15/1/2026"}}, {"brand": {"x"}}} {
		if code, _ := get(staff, "/products", q, "HX-Request", "true"); code != http.StatusBadRequest {
			t.Errorf("%v: %d", q, code)
		}
	}
}

// Tiêu chí 3.14: "Đã xóa" chỉ quản trị viên; gửi thẳng tham số cũng không lộ hàng đã xóa.
func TestUS3_AC14_LocDaXoaQuaWeb(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "SH-2X4-12")
	if _, err := s.DB.Exec(context.Background(), `UPDATE products SET deleted_at = '2026-02-03 09:15+07',
		deleted_by = (SELECT id FROM users WHERE username = 'chu') WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	code, body := get(staff, "/products", url.Values{"status": {"deleted"}}, "HX-Request", "true")
	if code != http.StatusBadRequest || strings.Contains(body, "SH-2X4-12") {
		t.Fatalf("nhân viên lọc đã xóa: %d %s", code, body)
	}
	_, body = get(owner, "/products", url.Values{"status": {"deleted"}}, "HX-Request", "true")
	if !strings.Contains(body, "SH-2X4-12") || strings.Contains(body, "TON-HS") || !strings.Contains(body, "1 hàng đã xóa") {
		t.Fatalf("quản trị viên lọc đã xóa: %s", body)
	}
	if code, _ := get(staff, fmt.Sprintf("/products/%d/row", id), nil); code != http.StatusNotFound {
		t.Fatalf("nhân viên mở chi tiết hàng đã xóa: %d", code)
	}
	code, body = get(owner, fmt.Sprintf("/products/%d/row", id), nil)
	if code != http.StatusOK || !strings.Contains(body, "đã xóa") || !strings.Contains(body, "03/02/2026 09:15") {
		t.Fatalf("chi tiết hàng đã xóa ghi lúc xóa: %d %s", code, body)
	}
}

// Tiêu chí 3.11 (sửa 14/12/2026): không còn trang riêng; liên kết trong chi tiết dẫn về danh sách tìm mã.
func TestUS3_AC11_KhongTrangRieng(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	id := productID(t, s, "TON-HS-PHANG-4D")
	if code, _ := get(staff, fmt.Sprintf("/products/%d", id), nil); code != http.StatusNotFound {
		t.Fatalf("trang riêng còn: %d", code)
	}
	_, body := get(staff, fmt.Sprintf("/products/%d/row", id), nil)
	if strings.Contains(body, "Mở trang riêng") || strings.Contains(body, fmt.Sprintf(`href="/products/%d"`, productID(t, s, "TON-HS-SV-4D"))) {
		t.Fatalf("còn link trang riêng: %s", body)
	}
	if !strings.Contains(body, `href="/products?q=TON-HS-SV-4D&status=all"`) {
		t.Fatalf("hàng chế biến dùng nó dẫn về danh sách tìm mã: %s", body)
	}
}

// Review: xổ nhóm cùng loại với trạng thái "Đã xóa" cũng chỉ quản trị viên.
func TestUS3_AC14_NhomDaXoaChiQuanTri(t *testing.T) {
	s, owner, staff := newTestServer(t)
	fam := loadFamily(t, s)
	path := fmt.Sprintf("/families/%d/rows", fam)
	if code, _ := get(staff, path, url.Values{"status": {"deleted"}}); code != http.StatusBadRequest {
		t.Fatalf("nhân viên: %d", code)
	}
	if code, _ := get(owner, path, url.Values{"status": {"all"}}); code != http.StatusOK {
		t.Fatalf("quản trị viên, tất cả: %d", code)
	}
}

// Review: sau khi nhập file (catalog-changed), thanh lọc nạp lại để có thương hiệu, giá trị thuộc tính
// mới; giữ các ô đang tick.
func TestUS3_AC12_ThanhLocNapLai(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	_, body := get(staff, "/products", nil)
	if !strings.Contains(body, `hx-get="/products?part=filters"`) || !strings.Contains(body, `hx-trigger="catalog-changed from:body"`) {
		t.Fatal("thanh lọc phải nạp lại khi danh mục đổi")
	}
	var b int64
	if err := s.DB.QueryRow(context.Background(), `INSERT INTO brands (name) VALUES ('Hoa Sen Mới') RETURNING id`).Scan(&b); err != nil {
		t.Fatal(err)
	}
	code, body := get(staff, "/products", url.Values{"part": {"filters"}, "kind": {"processed"}}, "HX-Request", "true")
	if code != http.StatusOK || strings.Contains(body, "<html") || !strings.HasPrefix(strings.TrimSpace(body), `<aside class="filters"`) ||
		!strings.Contains(body, "Hoa Sen Mới") || !strings.Contains(body, `value="processed" checked`) {
		t.Fatalf("%d %s", code, body)
	}
}

// Review: link cũ status=processed, made_to_order (nay là Loại hàng) vẫn chạy, tick đúng ô.
func TestUS3_LinkCuTrangThai(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	_, body := get(staff, "/products", url.Values{"status": {"processed"}})
	if !strings.Contains(body, `value="processed" checked`) || !strings.Contains(body, `name="status" type="radio" value="active" checked`) {
		t.Fatalf("link cũ: %s", body)
	}
}

// Review: "Hôm nay", "7 ngày" tính theo giờ Việt Nam, kể cả lúc nửa đêm.
func TestParseFilters_NgayTheoGioVietNam(t *testing.T) {
	now := time.Date(2026, 3, 9, 17, 1, 0, 0, time.UTC) // 00:01 ngày 10/3 giờ Việt Nam
	r := httptest.NewRequest("GET", "/products?added=today", nil)
	d, err := parseFilters(r, now)
	if err != nil || !d.query.AddedFrom.Equal(time.Date(2026, 3, 10, 0, 0, 0, 0, vnZone)) {
		t.Fatalf("hôm nay: %v %v", d.query.AddedFrom, err)
	}
	r = httptest.NewRequest("GET", "/products?added=30d", nil)
	if d, _ = parseFilters(r, now); !d.query.AddedFrom.Equal(time.Date(2026, 2, 9, 0, 0, 0, 0, vnZone)) {
		t.Fatalf("30 ngày: %v", d.query.AddedFrom)
	}
}

// Thanh lọc tiêu chí 2 (17/12/2026): `category` lặp được, bỏ ô trống, không lặp; mã sai thì lỗi.
func TestParseFilters_NhieuNhom(t *testing.T) {
	now := time.Now()
	r := httptest.NewRequest("GET", "/products?category=5&category=&category=9&category=5", nil)
	d, err := parseFilters(r, now)
	if err != nil || len(d.query.CategoryIDs) != 2 || d.query.CategoryIDs[0] != 5 || d.query.CategoryIDs[1] != 9 ||
		!d.CatSel[5] || !d.CatSel[9] || len(d.CatSel) != 2 {
		t.Fatalf("nhiều nhóm: %v %v", d.query.CategoryIDs, err)
	}
	r = httptest.NewRequest("GET", "/products?category=x", nil)
	if _, err := parseFilters(r, now); err == nil {
		t.Fatal("mã nhóm sai mà không lỗi")
	}
}
