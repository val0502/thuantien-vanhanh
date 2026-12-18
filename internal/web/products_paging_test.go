package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

// lines đếm số dòng của bảng: dòng hàng lẻ và dòng nhóm (hàng con dưới dòng nhóm không tính).
func lines(body string) int {
	return strings.Count(body, `<tr data-row="`) - strings.Count(body, `data-member-of="`) + strings.Count(body, `<tr class="group`)
}

// Bảng danh sách hàng, tiêu chí 3 (đợt A, 17/12/2026): chia trang ở máy chủ, `page`, `size`
// (contracts/man-hinh.md GET /products).
func TestBangDanhSach_AC3_ChiaTrangQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	ctx := context.Background()
	var owner, sat int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'chu'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	testkit.LoadSample(t, s.DB, catalog.Op{ActorID: owner})
	if err := s.DB.QueryRow(ctx, `SELECT id FROM categories WHERE name = 'SẮT THÉP' AND parent_id IS NULL`).Scan(&sat); err != nil {
		t.Fatal(err)
	}
	cat := fmt.Sprintf("/products?category=%d", sat)

	// Mở lần đầu: 20 dòng, ghi số dòng và số hàng (anh Dũng 17/12/2026: ghi cả hai).
	code, body := get(staff, "/products", nil)
	if code != http.StatusOK || lines(body) != 20 || !strings.Contains(body, "1–20 / 1.516 dòng · 2.356 hàng") {
		t.Fatalf("mở lần đầu: %d, %d dòng", code, lines(body))
	}
	if strings.Contains(body, "dòng đầu") {
		t.Fatal("bỏ giới hạn 300 dòng: không còn ghi \"Chỉ hiện … dòng đầu\"")
	}

	// SẮT THÉP: 275 hàng là 26 dòng; trang 2 có 6 dòng.
	_, body = get(staff, cat, nil, "HX-Request", "true")
	if lines(body) != 20 || !strings.Contains(body, "1–20 / 26 dòng · 275 hàng") {
		t.Fatalf("SẮT THÉP trang 1: %d dòng\n%s", lines(body), body)
	}
	// Link sang trang 2 giữ bộ lọc.
	if !strings.Contains(body, fmt.Sprintf(`href="/products?category=%d&amp;page=2"`, sat)) {
		t.Fatalf("thiếu link trang 2 giữ bộ lọc:\n%s", body)
	}
	_, body = get(staff, cat+"&page=2", nil, "HX-Request", "true")
	if lines(body) != 6 || !strings.Contains(body, "21–26 / 26 dòng · 275 hàng") || !strings.Contains(body, `name="page" value="2"`) {
		t.Fatalf("SẮT THÉP trang 2: %d dòng\n%s", lines(body), body)
	}
	// Quá trang cuối thì ra trang cuối.
	if _, body = get(staff, cat+"&page=9", nil, "HX-Request", "true"); lines(body) != 6 || !strings.Contains(body, "21–26 / 26 dòng") {
		t.Fatalf("trang 9: %d dòng", lines(body))
	}

	// 50 dòng một trang, Tất cả: không chia trang; ô "Mỗi trang" giữ lựa chọn.
	_, body = get(staff, "/products?size=50", nil)
	if lines(body) != 50 || !strings.Contains(body, "1–50 / 1.516 dòng") || !strings.Contains(body, `<option value="50" selected>`) {
		t.Fatalf("50 dòng: %d", lines(body))
	}
	// Link trang giữ cỡ trang.
	if !strings.Contains(body, `href="/products?page=2&amp;size=50"`) {
		t.Fatal("link trang 2 phải giữ size=50")
	}
	_, body = get(staff, "/products?size=all", nil, "HX-Request", "true")
	if lines(body) != 1516 || !strings.Contains(body, "1–1.516 / 1.516 dòng · 2.356 hàng") {
		t.Fatalf("tất cả: %d dòng", lines(body))
	}

	// Dòng nhóm 18 cây sắt hộp tính 1 dòng, cả khi tìm (nhóm mở, hàng con cùng trang).
	res, err := catalog.List(ctx, s.DB, catalog.SearchQuery{Text: "sat hop 20x40"}, catalog.Page{})
	if err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, "/products?q=sat+hop+20x40", nil, "HX-Request", "true")
	if res.Lines >= 7 || lines(body) != res.Lines || !strings.Contains(body, fmt.Sprintf("1–%d / %d dòng · 7 hàng", res.Lines, res.Lines)) {
		t.Fatalf("tìm sắt hộp 20x40: %d dòng, muốn %d (nhóm tính 1)\n%s", lines(body), res.Lines, body)
	}

	// Link bỏ một lựa chọn lọc không mang trang theo (đổi lọc thì về trang 1).
	_, body = get(staff, cat+"&page=2", nil)
	if !strings.Contains(body, `aria-label="Bỏ`) {
		t.Fatal("thiếu nhãn bỏ lọc SẮT THÉP")
	}
	for _, l := range strings.Split(body, "\n") {
		if strings.Contains(l, `aria-label="Bỏ`) && strings.Contains(l, "page=") {
			t.Fatalf("link bỏ lọc mang trang: %s", l)
		}
	}

	// Giá trị sai bị từ chối.
	for _, q := range []string{"page=0", "page=abc", "size=30", "size=0"} {
		if code, _ := get(staff, "/products?"+q, nil); code != http.StatusBadRequest {
			t.Errorf("%s: %d, muốn 400", q, code)
		}
	}
}
