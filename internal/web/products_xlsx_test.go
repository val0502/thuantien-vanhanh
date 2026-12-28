package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Câu chuyện 6.2: thu ngân xuất danh sách hàng: không có cột giá vốn; chủ bật cột giá vốn thì có. Cột như đang hiện,
// mọi dòng khớp lọc (không chỉ trang đang xem).
func TestQT10_Web_XuatExcel_DanhSachHang(t *testing.T) {
	f := newReportFx(t)
	for _, c := range []*client{f.owner, f.cashier} {
		rec := c.do("POST", "/prefs/products", url.Values{"cols": {"1"}, "col": {"name", "unit", "stock", "cost"}, "size": {"20"}})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("lưu cột: %d %s", rec.Code, rec.Body.String())
		}
	}
	var total int
	if err := f.s.DB.QueryRow(t.Context(), `SELECT count(*) FROM products WHERE status = 'active'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	name, rows, _ := readXLSX(t, f.owner, "/products?format=xlsx")
	h := headerAt(rows, "Mã hàng")
	if h < 0 || strings.Join(rows[h], "|") != "Mã hàng|Tên hàng|Đơn vị|Tồn|Giá vốn" {
		t.Fatalf("tiêu đề của chủ: %q", rows)
	}
	if !strings.HasPrefix(name, "hang-hoa-") || len(rows)-h-1 != total {
		t.Errorf("tên %q, %d dòng, muốn %d (mọi hàng đang bán)", name, len(rows)-h-1, total)
	}
	if !strings.Contains(strings.Join(flat(rows), "|"), "SH-2X4-12|") {
		t.Errorf("thiếu SH-2X4-12")
	}
	_, rows, _ = readXLSX(t, f.cashier, "/products?format=xlsx")
	if h := headerAt(rows, "Mã hàng"); h < 0 || strings.Contains(strings.Join(rows[h], "|"), "Giá vốn") {
		t.Errorf("thu ngân: file có giá vốn: %q", rows)
	}
	_, body := get(f.cashier, "/products", nil)
	// Nút cũ "Xuất Excel" (file để nhập lại, 0.1.0) giữ nguyên; thêm "Xuất bảng đang xem" (ghi chú câu chuyện 6).
	mustHave(t, "nút xuất danh sách hàng", body, `href="/catalog/export" data-export>Xuất Excel`, "Xuất bảng đang xem", `href="/products?format=xlsx"`)
}

// Câu chuyện 6.4: lọc ra quá 50.000 dòng thì báo "Quá 50.000 dòng, lọc hẹp lại rồi xuất", không tải.
func TestQT10_Web_XuatExcel_QuaNhieu(t *testing.T) {
	f := newReportFx(t)
	old := exportMax
	exportMax = 2 // giả lập giới hạn: danh sách hàng mẫu có hơn 2 dòng
	t.Cleanup(func() { exportMax = old })
	rec := f.owner.do("GET", "/products?format=xlsx", nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Quá 50.000 dòng, lọc hẹp lại rồi xuất") ||
		strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("quá giới hạn: %d %q %q", rec.Code, rec.Header().Get("Content-Disposition"), rec.Body.String())
	}
}
