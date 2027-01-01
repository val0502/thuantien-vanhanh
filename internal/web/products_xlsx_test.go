package web

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
)

// specs/010-bao-cao câu chuyện 6 (anh Dũng chốt 28/12/2026), FR-1011 [QT-05]: trang Hàng hóa một nút "Xuất Excel" ra
// bảng đang xem: 4 cột bắt buộc của mẫu ở đầu, cột đang hiện mang tên cột mẫu, cột chỉ xem sau cùng (giá vốn chỉ khi
// có quyền), cột Đơn vị hiện thì có dòng đơn vị; file nhập lại được: 0 thêm, 0 sửa, cột chỉ xem báo bỏ qua.
func TestQT10_Web_XuatExcel_DanhSachHang(t *testing.T) {
	f := newReportFx(t)
	setCols := func(c *client, cols ...string) {
		t.Helper()
		if rec := c.do("POST", "/prefs/products", url.Values{"cols": {"1"}, "col": cols, "size": {"20"}}); rec.Code != http.StatusNoContent {
			t.Fatalf("lưu cột: %d %s", rec.Code, rec.Body.String())
		}
	}
	var total int
	if err := f.s.DB.QueryRow(t.Context(), `SELECT count(*) FROM products WHERE deleted_at IS NULL`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	setCols(f.owner, "name", "unit", "stock", "cost")
	setCols(f.cashier, "name", "unit", "stock", "cost")
	name, rows, raw := exportFile(t, f.owner)
	want := "Mã hàng*|Tên hàng*|Nhóm hàng*|Đơn vị cơ bản*|Đơn vị|Đơn vị lớn|N|Mã vạch đơn vị|Mã cũ đơn vị|Tồn|Giá vốn"
	if len(rows) == 0 || strings.Join(rows[0], "|") != want {
		t.Fatalf("tiêu đề của chủ: %q", rows[:1])
	}
	file, err := catalogfile.Read(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "hang-hoa-") || len(file.Products) != total || len(file.Units) == 0 {
		t.Errorf("tên %q, %d hàng (muốn %d), %d dòng đơn vị", name, len(file.Products), total, len(file.Units))
	}
	var ownerID int64
	if err := f.s.DB.QueryRow(t.Context(), `SELECT id FROM users WHERE username = 'chu'`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: ownerID}
	reimport := func(what string, b []byte, extra string) {
		t.Helper()
		_, pv, err := catalogfile.Upload(t.Context(), f.s.DB, op, "HangHoa.xlsx", b)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if len(pv.Added) != 0 || len(pv.Updated) != 0 || len(pv.Errors) != 0 || strings.Join(pv.ExtraColumns, "|") != extra {
			for _, u := range pv.Updated {
				t.Logf("%s %s: %+v", what, u.Code, u.Changes)
			}
			t.Errorf("%s nhập lại: thêm %d, sửa %d, lỗi %+v, cột chỉ xem %v", what, len(pv.Added), len(pv.Updated), pv.Errors, pv.ExtraColumns)
		}
	}
	reimport("cột đơn vị, tồn, giá vốn", raw, "Tồn|Giá vốn")

	_, rows, _ = exportFile(t, f.cashier)
	if strings.Contains(strings.Join(rows[0], "|"), "Giá vốn") {
		t.Errorf("thu ngân: file có giá vốn: %q", rows[0])
	}
	// Bộ cột khác (không có Đơn vị): mỗi hàng một dòng; tên cột mẫu; nhập lại 0 sửa, đơn vị quy đổi không mất.
	setCols(f.owner, "brand", "barcode", "old_code", "attrs", "weight", "status", "tags", "created", "counted")
	_, rows, raw = exportFile(t, f.owner)
	want = "Mã hàng*|Tên hàng*|Nhóm hàng*|Thương hiệu|Đơn vị cơ bản*|Mã vạch|Trọng lượng (kg)|Thuộc tính|Đang kinh doanh|Mã cũ|Nhãn|Ngày thêm|Kiểm lần cuối"
	if strings.Join(rows[0], "|") != want {
		t.Fatalf("tiêu đề bộ cột 2: %q", rows[0])
	}
	if file, _ := catalogfile.Read(bytes.NewReader(raw)); len(file.Units) != 0 || len(file.Products) != total {
		t.Errorf("không có cột Đơn vị: %d dòng đơn vị, %d hàng", len(file.Units), len(file.Products))
	}
	reimport("bộ cột 2", raw, "Nhãn|Ngày thêm|Kiểm lần cuối")

	// Một nút "Xuất Excel"; không còn "Xuất bảng đang xem".
	_, body := get(f.cashier, "/products", nil)
	mustHave(t, "nút xuất", body, `href="/catalog/export" data-export>Xuất Excel`)
	if strings.Contains(body, "Xuất bảng đang xem") || strings.Contains(body, "data-export-view") {
		t.Error("còn nút Xuất bảng đang xem")
	}
}

// exportFile tải /catalog/export: tên file, các dòng (giá trị thô), nội dung file.
func exportFile(t *testing.T, c *client) (string, [][]string, []byte) {
	t.Helper()
	name, rows, _ := readXLSX(t, c, "/catalog/export")
	rec := c.do("GET", "/catalog/export", nil)
	return name, rows, rec.Body.Bytes()
}

// Câu chuyện 6.4: lọc ra quá 50.000 dòng thì báo "Quá 50.000 dòng, lọc hẹp lại rồi xuất", không tải.
func TestQT10_Web_XuatExcel_QuaNhieu(t *testing.T) {
	f := newReportFx(t)
	old := exportMax
	exportMax = 2 // giả lập giới hạn: danh sách hàng mẫu có hơn 2 dòng
	t.Cleanup(func() { exportMax = old })
	rec := f.owner.do("GET", "/catalog/export", nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Quá 50.000 dòng, lọc hẹp lại rồi xuất") ||
		strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("quá giới hạn: %d %q %q", rec.Code, rec.Header().Get("Content-Disposition"), rec.Body.String())
	}
}
