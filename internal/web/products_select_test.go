package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

// Bảng danh sách hàng đợt C, T093: "Chọn cả M hàng đang lọc" lấy mọi hàng khớp bộ lọc qua
// GET /products?part=ids (contracts/man-hinh.md), không chia trang. Ô chọn ở đầu mỗi dòng hàng.
func TestBangDanhSach_ChonCaHangDangLoc(t *testing.T) {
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
	ids := func(path string) []int64 {
		t.Helper()
		code, body := get(staff, path, nil)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		var out []int64
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatalf("%s: không phải JSON mảng số: %v\n%s", path, err, body)
		}
		return out
	}
	// Trang 2, cỡ 20 vẫn trả đủ 275 hàng sắt thép, không trùng.
	got := ids(fmt.Sprintf("/products?part=ids&category=%d&page=2&size=20", sat))
	seen := map[int64]bool{}
	for _, id := range got {
		seen[id] = true
	}
	if len(got) != 275 || len(seen) != 275 {
		t.Fatalf("SẮT THÉP: %d mã (%d khác nhau), muốn 275", len(got), len(seen))
	}
	// Theo ô tìm.
	var want int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM products WHERE deleted_at IS NULL AND status = 'active' AND code LIKE 'TON-HS-%'`).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if got := ids("/products?part=ids&q=TON-HS-"); len(got) < want || len(got) == 0 {
		t.Fatalf("tìm TON-HS-: %d mã, muốn ít nhất %d", len(got), want)
	}
	if code, _ := get(staff, "/products?part=ids&size=30", nil); code != http.StatusBadRequest {
		t.Errorf("tham số sai: %d, muốn 400", code)
	}

	// Ô chọn đầu mỗi dòng hàng (mang mã số hàng), ô chọn cả trang ở dòng tên cột; thanh "Đã chọn" sẵn trong
	// trang, ẩn tới khi chọn; số hàng đang lọc ghi cho JS.
	_, body := get(staff, "/products", nil)
	if strings.Count(body, `data-sel value="`) != strings.Count(body, `<tr data-row="`) || !strings.Contains(body, `data-sel-page`) {
		t.Fatal("mỗi dòng hàng phải có ô chọn, dòng tên cột có ô chọn cả trang")
	}
	if !strings.Contains(body, `data-selbar`) || !strings.Contains(body, `data-total="2356"`) {
		t.Fatal(`thiếu thanh "Đã chọn" hoặc số hàng đang lọc (data-total)`)
	}
}
