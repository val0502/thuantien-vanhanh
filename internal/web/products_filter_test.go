package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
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
	if strings.Contains(body, "Áp dụng") || strings.Contains(body, `type="submit"`) && strings.Contains(side, `type="submit"`) {
		t.Error("không có nút áp dụng")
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
	if code == http.StatusOK && strings.Contains(body, "SH-2X4-12") {
		t.Fatalf("nhân viên thấy hàng đã xóa: %s", body)
	}
	if code, _ := get(staff, "/families/1/rows", url.Values{"status": {"deleted"}}); code == http.StatusOK {
		t.Fatal("nhân viên xổ nhóm hàng đã xóa")
	}
	_, body = get(owner, "/products", url.Values{"status": {"deleted"}}, "HX-Request", "true")
	if !strings.Contains(body, "SH-2X4-12") || strings.Contains(body, "TON-HS") {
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
	if !strings.Contains(body, `href="/products?q=TON-HS-SV-4D"`) {
		t.Fatalf("hàng chế biến dùng nó dẫn về danh sách tìm mã: %s", body)
	}
}
