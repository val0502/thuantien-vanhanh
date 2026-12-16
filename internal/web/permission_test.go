package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/images"
)

func auditRows(t *testing.T, s *Server) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(context.Background(), `SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Tiêu chí 4.8: nhân viên (không có quyền sửa danh mục) gửi thẳng mọi địa chỉ ghi của câu chuyện 4 và
// nhập file, câu chuyện 5 (ngừng, kinh doanh lại, đổi mã, xóa, khôi phục, mục đã xóa): 403, dữ liệu
// không đổi, nhật ký không có dòng mới.
func TestUS4_AC8_KhongQuyenBiTuChoi(t *testing.T) {
	s, owner, staff := newTestServer(t)
	s.Images = &images.Store{Dir: t.TempDir()}
	loadSmall(t, s)
	fam := makeFamily(t, s)
	id := productID(t, s, "SH-2X4-12")
	key := withImage(t, s, "SH-2X4-12")
	var brand int64
	s.DB.QueryRow(context.Background(), `SELECT id FROM brands WHERE name = 'Hoa Sen'`).Scan(&brand)
	// Lần nhập đang chờ xác nhận (do chủ tải lên).
	batch := batchPath(t, owner.upload("/catalog/import", "file", "DanhMuc.xlsx", xlsxBytes(t, smallCatalog())).Body.String())

	products, logs := productCount(t, s), auditRows(t, s)
	edit := newProductForm("SH-2X4-12")
	edit.Set("name", "Nhân viên sửa")
	for _, c := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/products/new", nil},
		{"POST", "/products", newProductForm("NV-THEM")},
		{"POST", "/products/new/form", url.Values{"kind": {"processed"}}},
		{"POST", "/products/new/images/remove?key=abc", url.Values{}},
		{"POST", fmt.Sprintf("/products/%d/form", id), url.Values{"kind": {"processed"}}},
		{"GET", fmt.Sprintf("/products/%d/edit", id), nil},
		{"POST", fmt.Sprintf("/products/%d", id), edit},
		{"POST", fmt.Sprintf("/products/%d/images/%s/delete", id, key), url.Values{}},
		{"POST", fmt.Sprintf("/families/%d", fam), url.Values{"name": {"NV"}, "category": {"SẮT THÉP"}}},
		{"POST", "/lists/brands", url.Values{"name": {"NV"}}},
		{"POST", fmt.Sprintf("/lists/brands/%d", brand), url.Values{"name": {"NV"}}},
		{"GET", "/catalog/import", nil},
		{"POST", batch + "/confirm", url.Values{}},
		{"POST", batch + "/cancel", url.Values{}},
		{"POST", fmt.Sprintf("/products/%d/discontinue", id), url.Values{"confirm": {"1"}}},
		{"POST", fmt.Sprintf("/products/%d/reactivate", id), url.Values{}},
		{"POST", fmt.Sprintf("/products/%d/code", id), url.Values{"new_code": {"NV-DOI-MA"}}},
		{"POST", fmt.Sprintf("/products/%d/delete", id), url.Values{}},
		{"POST", fmt.Sprintf("/products/%d/restore", id), url.Values{"new_code": {"NV-KHOI-PHUC"}}},
		{"GET", "/products/deleted", nil},
	} {
		for _, h := range [][]string{nil, hx} {
			if rec := staff.do(c.method, c.path, c.form, h...); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s (htmx %v): %d, muốn 403", c.method, c.path, h != nil, rec.Code)
			}
		}
	}
	for _, h := range [][]string{nil, hx} {
		if rec := staff.upload(fmt.Sprintf("/products/%d/images", id), "image", "a.png", pngBytes(t, 20, 20), h...); rec.Code != http.StatusForbidden {
			t.Errorf("tải ảnh: %d", rec.Code)
		}
		if rec := staff.upload("/products/new/images", "image", "a.png", pngBytes(t, 20, 20), h...); rec.Code != http.StatusForbidden {
			t.Errorf("tải ảnh form thêm: %d", rec.Code)
		}
		if rec := staff.upload("/catalog/import", "file", "DanhMuc.xlsx", xlsxBytes(t, smallCatalog()), h...); rec.Code != http.StatusForbidden {
			t.Errorf("nhập file: %d", rec.Code)
		}
	}
	if productCount(t, s) != products || auditRows(t, s) != logs {
		t.Fatalf("dữ liệu đổi: %d→%d hàng, %d→%d dòng nhật ký", products, productCount(t, s), logs, auditRows(t, s))
	}
	if _, body := get(owner, fmt.Sprintf("/products/%d/edit", id), nil); !strings.Contains(body, "Sắt hộp chữ nhật") {
		t.Fatal("tên hàng bị đổi")
	}
}
