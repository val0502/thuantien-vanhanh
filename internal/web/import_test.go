package web

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/units"
)

func smallCatalog() *catalogfile.File {
	return &catalogfile.File{
		Products: []catalogfile.ProductRow{
			{Code: "SH-2X4-12", Name: "Sắt hộp chữ nhật mạ kẽm Cường Phát", CategoryPath: "SẮT THÉP>>SẮT HỘP", Brand: "DST Cường Phát Sài Gòn",
				BaseUnit: "cây", WeightKg: units.MustDecimal("5.94"), Active: true,
				Attributes: []catalog.Attr{{Name: "KÍCH THƯỚC", Value: "20x40mm"}, {Name: "ĐỘ DÀY", Value: "1.2mm"}}},
			{Code: "TON-HS-PHANG-4D", Name: "Tôn lạnh phẳng", CategoryPath: "TÔN - MÁI>>TÔN LẠNH", Brand: "Hoa Sen", BaseUnit: "m", Active: true},
			{Code: "TON-HS-SV-4D", Name: "Tôn 9 sóng vuông", CategoryPath: "TÔN - MÁI>>TÔN LẠNH", Brand: "Hoa Sen", BaseUnit: "m",
				MaterialCode: "TON-HS-PHANG-4D", MaterialQty: units.MustDecimal("1"), Active: true},
		},
		Units: []catalogfile.UnitRow{{ProductCode: "SH-2X4-12", Unit: "m", BigUnit: "cây", N: units.MustDecimal("6"), OldCodes: []string{"SH-2X4-12-MET"}}},
	}
}

func xlsxBytes(t *testing.T, f *catalogfile.File) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// upload gửi file như trình duyệt (multipart/form-data).
func (c *client) upload(path, field, name string, content []byte, hdr ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, name)
	if err != nil {
		c.t.Fatal(err)
	}
	fw.Write(content)
	mw.Close()
	req := httptest.NewRequest("POST", path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	return rec
}

var confirmRe = regexp.MustCompile(`/catalog/import/(\d+)/confirm`)

func batchPath(t *testing.T, body string) string {
	t.Helper()
	m := confirmRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("trang xem trước không có nút xác nhận:\n%s", body)
	}
	return "/catalog/import/" + m[1]
}

func productCount(t *testing.T, s *Server) int {
	t.Helper()
	ps, err := catalog.ListProducts(context.Background(), s.DB)
	if err != nil {
		t.Fatal(err)
	}
	return len(ps)
}

// Tải file lên → xem trước (số thêm, "Sẽ tạo mới") → xác nhận (contracts/man-hinh.md, tiêu chí 2.1).
func TestNhapFileQuaWeb(t *testing.T) {
	s, owner, _ := newTestServer(t)
	rec := owner.do("GET", "/catalog/import", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `type="file"`) {
		t.Fatalf("trang nhập: %d", rec.Code)
	}
	rec = owner.upload("/catalog/import", "file", "DanhMuc.xlsx", xlsxBytes(t, smallCatalog()))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("xem trước: %d %s", rec.Code, body)
	}
	for _, want := range []string{"Thêm mới: 3", "Sẽ tạo mới", "SẮT THÉP&gt;&gt;SẮT HỘP", "Hoa Sen", "DanhMuc.xlsx"} {
		if !strings.Contains(body, want) {
			t.Errorf("xem trước thiếu %q", want)
		}
	}
	if productCount(t, s) != 0 {
		t.Fatal("xem trước không được ghi")
	}
	rec = owner.do("POST", batchPath(t, body)+"/confirm", url.Values{})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Đã nhập") {
		t.Fatalf("xác nhận: %d %s", rec.Code, rec.Body.String())
	}
	if productCount(t, s) != 3 {
		t.Fatalf("sau khi nhập có %d hàng", productCount(t, s))
	}
}

// Còn dòng lỗi: xác nhận không chọn bỏ qua thì không ghi gì; chọn bỏ qua thì ghi phần còn lại.
func TestNhapFileCoDongLoiQuaWeb(t *testing.T) {
	s, owner, _ := newTestServer(t)
	f := smallCatalog()
	f.Products = append(f.Products, catalogfile.ProductRow{Code: "LOI", Name: "Lỗi", CategoryPath: "G", BaseUnit: "m",
		MaterialCode: "KHONG-CO", MaterialQty: units.MustDecimal("1"), Active: true})
	rec := owner.upload("/catalog/import", "file", "Loi.xlsx", xlsxBytes(t, f))
	body := rec.Body.String()
	if !strings.Contains(body, "nguyên liệu KHONG-CO không có") || !strings.Contains(body, "skip_errors") {
		t.Fatalf("xem trước phải liệt kê dòng lỗi và ô bỏ qua:\n%s", body)
	}
	path := batchPath(t, body)
	rec = owner.do("POST", path+"/confirm", url.Values{})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "còn dòng lỗi") || productCount(t, s) != 0 {
		t.Fatalf("xác nhận khi còn lỗi: %d, %d hàng", rec.Code, productCount(t, s))
	}
	rec = owner.do("POST", path+"/confirm", url.Values{"skip_errors": {"1"}})
	if rec.Code != http.StatusOK || productCount(t, s) != 3 || !strings.Contains(rec.Body.String(), "bỏ qua 1") {
		t.Fatalf("bỏ qua dòng lỗi: %d, %d hàng, %s", rec.Code, productCount(t, s), rec.Body.String())
	}
}

func TestHuyNhapQuaWeb(t *testing.T) {
	s, owner, _ := newTestServer(t)
	rec := owner.upload("/catalog/import", "file", "DanhMuc.xlsx", xlsxBytes(t, smallCatalog()))
	rec = owner.do("POST", batchPath(t, rec.Body.String())+"/cancel", url.Values{})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/catalog/import" || productCount(t, s) != 0 {
		t.Fatalf("hủy: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

// File không đúng mẫu: báo lỗi rõ ràng, không tạo lần nhập.
func TestNhapFileSaiMau(t *testing.T) {
	_, owner, _ := newTestServer(t)
	rec := owner.upload("/catalog/import", "file", "x.xlsx", []byte("không phải excel"))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "không đọc được file Excel") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

// Xuất: mọi tài khoản xem được; tên file DanhMucHangHoa_<yyyyMMdd-HHmm>.xlsx; đọc lại được.
func TestXuatQuaWeb(t *testing.T) {
	_, owner, staff := newTestServer(t)
	rec := owner.upload("/catalog/import", "file", "DanhMuc.xlsx", xlsxBytes(t, smallCatalog()))
	owner.do("POST", batchPath(t, rec.Body.String())+"/confirm", url.Values{})
	rec = staff.do("GET", "/catalog/export", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("xuất: %d", rec.Code)
	}
	cd := rec.Header().Get("Content-Disposition")
	if !regexp.MustCompile(`filename="hang-hoa-\d{4}-\d{2}-\d{2}\.xlsx"`).MatchString(cd) { // 010 T12, câu chuyện 6
		t.Fatalf("Content-Disposition %q", cd)
	}
	f, err := catalogfile.Read(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || len(f.Products) != 3 || len(f.Units) != 1 {
		t.Fatalf("file xuất: %v %+v", err, f)
	}
}

// Nhân viên không nhập được, kể cả gửi thẳng (tiêu chí 4.8, phần nhập file).
func TestNhanVienKhongNhapDuoc(t *testing.T) {
	s, _, staff := newTestServer(t)
	rec := staff.upload("/catalog/import", "file", "DanhMuc.xlsx", xlsxBytes(t, smallCatalog()))
	if rec.Code != http.StatusForbidden || productCount(t, s) != 0 {
		t.Fatalf("got %d", rec.Code)
	}
	var n int
	if err := s.DB.QueryRow(context.Background(), `SELECT count(*) FROM import_batches`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("không được tạo lần nhập: %d %v", n, err)
	}
}
