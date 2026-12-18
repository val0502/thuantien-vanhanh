package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Tiêu chí 4.17 (sửa 15/12/2026): ô nguyên liệu là ô tìm để chọn; gợi ý có hàng chế biến, không có hàng
// đang sửa và các hàng đang làm từ nó (chọn sẽ thành vòng).
func TestUS4_AC17_TimNguyenLieu(t *testing.T) {
	s, owner, staff := newTestServer(t)
	loadSmall(t, s)

	code, body := get(owner, "/products/materials", url.Values{"q": {"ton phang"}}, hx...)
	if code != http.StatusOK || !strings.Contains(body, `data-pick="TON-HS-PHANG-4D"`) || !strings.Contains(body, "Tôn lạnh phẳng") {
		t.Fatalf("gợi ý: %d %s", code, body)
	}
	_, body = get(owner, "/products/materials", url.Values{"q": {"TON-HS-SV-4D"}}, hx...)
	if !strings.Contains(body, `data-pick="TON-HS-SV-4D"`) { // hàng chế biến làm nguyên liệu được
		t.Errorf("gợi ý thiếu hàng chế biến: %s", body)
	}
	phang := productID(t, s, "TON-HS-PHANG-4D")
	_, body = get(owner, "/products/materials", url.Values{"q": {"ton"}, "exclude": {fmt.Sprint(phang)}}, hx...)
	if strings.Contains(body, `data-pick="TON-HS-PHANG-4D"`) || strings.Contains(body, `data-pick="TON-HS-SV-4D"`) {
		t.Errorf("gợi ý có hàng đang sửa hoặc hàng làm từ nó: %s", body)
	}
	if _, body = get(owner, "/products/materials", url.Values{"q": {""}}, hx...); strings.Contains(body, "data-pick") {
		t.Errorf("chưa gõ gì mà có gợi ý")
	}

	// Form chế biến: ô tìm; form sửa hàng chế biến hiện tên nguyên liệu đang chọn.
	_, body = get(owner, "/products/new?kind=processed", nil, hx...)
	if !strings.Contains(body, `hx-get="/products/materials"`) {
		t.Errorf("form chế biến thiếu ô tìm nguyên liệu")
	}
	sv := productID(t, s, "TON-HS-SV-4D")
	_, body = get(owner, fmt.Sprintf("/products/%d/edit", sv), nil, hx...)
	if !strings.Contains(body, "Tôn lạnh phẳng") || !strings.Contains(body, fmt.Sprintf(`name="exclude" value="%d"`, sv)) {
		t.Errorf("form sửa chế biến thiếu tên nguyên liệu hoặc exclude: %s", body)
	}
	// Form hàng đặt không còn ghi "không giữ tồn" (FR-014 sửa 15/12/2026).
	if _, body = get(owner, "/products/new?kind=made_to_order", nil, hx...); strings.Contains(body, "không giữ tồn") {
		t.Errorf("form hàng đặt còn ghi không giữ tồn")
	}

	if code, _ := get(staff, "/products/materials", url.Values{"q": {"ton"}}, hx...); code != http.StatusForbidden {
		t.Errorf("nhân viên: %d, muốn 403", code)
	}
}
