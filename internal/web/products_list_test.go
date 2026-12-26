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
	"thuantien/internal/units"
)

// familyCatalog là smallCatalog thêm nhóm cùng loại SH-13X26-9 có 3 hàng (2 hàng 20x40, 1 hàng 13x26).
func familyCatalog() *catalogfile.File {
	f := smallCatalog()
	f.Products[0].FamilyCode = "SH-13X26-9"
	for _, p := range []struct{ code, size, thick string }{{"SH-2X4-14", "20x40mm", "1.4mm"}, {"SH-13X26-9", "13x26mm", "0.9mm"}} {
		f.Products = append(f.Products, catalogfile.ProductRow{Code: p.code, Name: f.Products[0].Name,
			CategoryPath: f.Products[0].CategoryPath, Brand: f.Products[0].Brand, BaseUnit: "cây",
			WeightKg: units.MustDecimal("5"), Active: true, FamilyCode: "SH-13X26-9",
			Attributes: []catalog.Attr{{Name: "KÍCH THƯỚC", Value: p.size}, {Name: "ĐỘ DÀY", Value: p.thick}}})
	}
	return f
}

func loadFamily(t *testing.T, s *Server) int64 {
	t.Helper()
	ctx := context.Background()
	var owner int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM users WHERE username = 'chu'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: owner}
	id, pv, err := catalogfile.Upload(ctx, s.DB, op, "Nhom.xlsx", xlsxBytes(t, familyCatalog()))
	if err != nil || len(pv.Errors) != 0 {
		t.Fatalf("%v %+v", err, pv)
	}
	if _, err := catalogfile.Confirm(ctx, s.DB, op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	var fam int64
	if err := s.DB.QueryRow(ctx, `SELECT id FROM product_families WHERE code = 'SH-13X26-9'`).Scan(&fam); err != nil {
		t.Fatal(err)
	}
	return fam
}

// Tiêu chí 3.8, 3.9 qua web: không tìm thì dòng nhóm gập; có tìm thì dòng nhóm mở "khớp k/n".
func TestUS3_DongNhomQuaWeb(t *testing.T) {
	s, _, staff := newTestServer(t)
	fam := loadFamily(t, s)
	famAttr := fmt.Sprintf(`data-family="%d"`, fam)

	_, body := get(staff, "/products", nil, "HX-Request", "true")
	if !strings.Contains(body, famAttr) || !strings.Contains(body, "3 hàng") || strings.Contains(body, "data-member-of") {
		t.Fatalf("không tìm: nhóm phải gập: %s", body)
	}
	if !strings.Contains(body, fmt.Sprintf(`data-rows="/families/%d/rows?status="`, fam)) {
		t.Fatalf("dòng nhóm thiếu địa chỉ xổ: %s", body)
	}
	if !strings.Contains(body, fmt.Sprintf(`data-row="/products/%d/row"`, productID(t, s, "TON-HS-PHANG-4D"))) {
		t.Fatalf("dòng hàng lẻ thiếu địa chỉ mở chi tiết: %s", body)
	}

	_, body = get(staff, "/products", url.Values{"q": {"sat hop 20x40"}}, "HX-Request", "true")
	for _, want := range []string{famAttr, "khớp 2/3", "Xem cả 3", fmt.Sprintf(`data-member-of="%d"`, fam), "SH-2X4-12", "SH-2X4-14", "Tìm thấy 2 hàng"} {
		if !strings.Contains(body, want) {
			t.Errorf("có tìm: thiếu %q", want)
		}
	}
	if strings.Contains(body, ">SH-13X26-9<") {
		t.Errorf("có tìm: hàng không khớp không được hiện")
	}
	// Thuộc tính hiện dưới tên.
	if !strings.Contains(body, "20x40mm · 1.2mm") {
		t.Errorf("thiếu thuộc tính dưới tên: %s", body)
	}

	// Xổ nhóm, "Xem cả 3": mảnh <tr> đủ 3 hàng.
	code, body := get(staff, fmt.Sprintf("/families/%d/rows", fam), url.Values{"status": {""}}, "HX-Request", "true")
	if code != http.StatusOK || strings.Contains(body, "<html") || strings.Count(body, fmt.Sprintf(`data-member-of="%d"`, fam)) != 3 {
		t.Fatalf("xổ nhóm: %d %s", code, body)
	}
	for _, p := range []string{"/families/999999/rows", "/families/abc/rows"} {
		if code, _ := get(staff, p, nil); code != http.StatusNotFound {
			t.Errorf("%s: %d", p, code)
		}
	}
	if code, _ := get(staff, fmt.Sprintf("/families/%d/rows", fam), url.Values{"status": {"sai"}}); code != http.StatusBadRequest {
		t.Errorf("bộ lọc sai: %d", code)
	}
}

// Tiêu chí 3.11 qua web: dòng mở chi tiết có tab, không phải trang đủ.
func TestUS3_DongMoChiTiet(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadFamily(t, s)
	id := productID(t, s, "SH-2X4-12")
	code, body := get(staff, fmt.Sprintf("/products/%d/row", id), nil, "HX-Request", "true")
	if code != http.StatusOK || strings.Contains(body, "<html") || !strings.HasPrefix(strings.TrimSpace(body), `<tr class="detail"`) {
		t.Fatalf("%d %s", code, body)
	}
	// Sửa 14/12/2026 (tiêu chí 3.11): bỏ "Mở trang riêng"; nút Sửa có ở Phase 6.
	for _, want := range []string{"Thông tin", "Đơn vị quy đổi", "Hàng cùng loại", "Chế biến", "Lịch sử thay đổi", "1 cây = 6 m", "SH-2X4-12-MET", "5.94", "SH-13X26-9", "DST Cường Phát Sài Gòn"} {
		if !strings.Contains(body, want) {
			t.Errorf("thiếu %q", want)
		}
	}
	// 5 tab theo tiêu chí 3.11; tab "Lịch sử thay đổi" có từ T070 (trước đó test đếm 4). Tab "Giá" thêm
	// theo đặc tả 002 (contracts/man-hinh.md); anh Dũng duyệt sửa test thành 6 tab ngày 18/12/2026. Tab "Tồn kho"
	// thêm theo đặc tả 006 câu chuyện 6 tiêu chí 3 (lịch sử tồn): 7 tab.
	if strings.Count(body, "data-tab=") != 7 || strings.Count(body, "data-panel=") != 7 || !strings.Contains(body, `data-tab="prices"`) ||
		!strings.Contains(body, `data-tab="stock"`) {
		t.Errorf("phải có 7 tab (có tab Giá, Tồn kho): %s", body)
	}
	for _, p := range []string{"/products/999999999/row", "/products/abc/row"} {
		if code, _ := get(staff, p, nil); code != http.StatusNotFound {
			t.Errorf("%s: %d", p, code)
		}
	}
}
