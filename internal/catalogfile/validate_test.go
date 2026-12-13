package catalogfile

import (
	"strings"
	"testing"

	"thuantien/internal/catalog"
)

func ok(code string) ProductRow {
	return ProductRow{Code: code, Name: "Hàng " + code, CategoryPath: "G", BaseUnit: "cây", Active: true}
}

func reasonsFor(errs []RowError, code string) string {
	var out []string
	for _, e := range errs {
		if e.Code == code {
			out = append(out, e.Reason)
		}
	}
	return strings.Join(out, "; ")
}

func expectErr(t *testing.T, errs []RowError, code, contains string) {
	t.Helper()
	r := reasonsFor(errs, code)
	if !strings.Contains(r, contains) {
		t.Errorf("%s: muốn lỗi chứa %q, got %q", code, contains, r)
	}
}

// Quy tắc 5 của contracts/mau-nhap-danh-muc.md, phần kiểm được chỉ từ file.
func TestValidate_DongLoiTuFile(t *testing.T) {
	noName := ok("THIEU-TEN")
	noName.Name = ""
	noCat := ok("THIEU-NHOM")
	noCat.CategoryPath = ""
	noUnit := ok("THIEU-DV")
	noUnit.BaseUnit = ""
	self := ok("TU-LAM")
	self.MaterialCode, self.MaterialQty = "TU-LAM", dec("1")
	qtyNoMat := ok("SL-KHONG-NL")
	qtyNoMat.MaterialQty = dec("1")
	matNoQty := ok("NL-KHONG-SL")
	matNoQty.MaterialCode = "PHANG"
	matZero := ok("NL-SL-0")
	matZero.MaterialCode, matZero.MaterialQty = "PHANG", dec("0")
	song := ok("SONG")
	song.MaterialCode, song.MaterialQty = "PHANG", dec("1")
	ngoi := ok("NGOI")
	ngoi.MaterialCode, ngoi.MaterialQty = "SONG", dec("1") // nguyên liệu là hàng chế biến trong file
	trung1 := ok("TRUNG")
	trung2 := ok("TRUNG")
	oldDup := ok("CO-MA-CU")
	oldDup.OldCodes = []string{"PHANG"} // mã cũ trùng mã hàng khác trong file

	f := &File{
		Products: []ProductRow{{Name: "Không mã", CategoryPath: "G", BaseUnit: "cây", Row: 2}, noName, noCat, noUnit, self, qtyNoMat, matNoQty, matZero,
			ok("PHANG"), song, ngoi, trung1, trung2, oldDup, ok("DV-1"), ok("DV-2"), ok("DV-3"), ok("DV-4")},
		Units: []UnitRow{
			{ProductCode: "DV-1", Unit: "cây", BigUnit: "cây", N: dec("2")},        // trùng đơn vị cơ bản
			{ProductCode: "DV-2", Unit: "m", BigUnit: "hộp", N: dec("6")},          // đơn vị lớn lạ
			{ProductCode: "DV-3", Unit: "m", BigUnit: "cây", N: dec("0")},          // N không dương
			{ProductCode: "DV-4", Unit: "m", BigUnit: "cây", N: dec("6")},          // đúng
			{ProductCode: "DV-4", Unit: "m", BigUnit: "m", N: dec("0.5")},          // đơn vị trùng trong hàng
			{ProductCode: "KHONG-CO-HANG", Unit: "m", BigUnit: "cây", N: dec("6")}, // hàng không có trong trang HangHoa
			{ProductCode: "", Unit: "m", BigUnit: "cây", N: dec("6"), Row: 9},
		},
	}
	res := Validate(f)
	expectErr(t, res.Errors, "", "thiếu mã")
	expectErr(t, res.Errors, "THIEU-TEN", "thiếu tên")
	expectErr(t, res.Errors, "THIEU-NHOM", "thiếu nhóm")
	expectErr(t, res.Errors, "THIEU-DV", "thiếu đơn vị cơ bản")
	expectErr(t, res.Errors, "TU-LAM", "chính nó")
	expectErr(t, res.Errors, "SL-KHONG-NL", "không có nguyên liệu")
	expectErr(t, res.Errors, "NL-KHONG-SL", "số lượng nguyên liệu")
	expectErr(t, res.Errors, "NL-SL-0", "số lượng nguyên liệu")
	expectErr(t, res.Errors, "NGOI", "là hàng chế biến")
	expectErr(t, res.Errors, "TRUNG", "trùng trong file")
	expectErr(t, res.Errors, "CO-MA-CU", "trùng")
	expectErr(t, res.Errors, "DV-1", "trùng đơn vị cơ bản")
	expectErr(t, res.Errors, "DV-2", "Đơn vị lớn")
	expectErr(t, res.Errors, "DV-3", "N phải là số dương")
	expectErr(t, res.Errors, "DV-4", "ghi hai lần")
	expectErr(t, res.Errors, "KHONG-CO-HANG", "không có trong trang HangHoa")

	for _, good := range []string{"PHANG", "SONG"} {
		if r := reasonsFor(res.Errors, good); r != "" {
			t.Errorf("%s không lỗi mà bị báo: %s", good, r)
		}
	}
	// Một hàng lỗi thì cả hàng (và các dòng đơn vị của nó) bị bỏ qua.
	for _, code := range []string{"DV-1", "DV-4", "TRUNG", "NGOI"} {
		if !res.Bad[code] {
			t.Errorf("%s phải nằm trong danh sách hàng lỗi", code)
		}
	}
	if res.Bad["PHANG"] || res.Bad["SONG"] {
		t.Error("hàng đúng bị đánh dấu lỗi")
	}
}

// Hàng cùng mã nhóm cùng loại phải cùng tên, nhóm, thương hiệu; trong nhóm không trùng toàn bộ
// thuộc tính (FR-009, FR-011).
func TestValidate_NhomCungLoai(t *testing.T) {
	a := ok("SH-1")
	a.FamilyCode, a.Name = "SH-FAM", "Sắt hộp"
	a.Attributes = []catalog.Attr{{Name: "ĐỘ DÀY", Value: "1.2mm"}}
	b := ok("SH-2")
	b.FamilyCode, b.Name = "SH-FAM", "Sắt hộp"
	b.Attributes = []catalog.Attr{{Name: "ĐỘ DÀY", Value: "1.4mm"}}
	c := ok("SH-3")
	c.FamilyCode, c.Name = "SH-FAM", "Sắt hộp"
	c.Attributes = []catalog.Attr{{Name: "độ dày", Value: "1.2MM"}} // trùng SH-1
	res := Validate(&File{Products: []ProductRow{a, b, c}})
	expectErr(t, res.Errors, "SH-3", "trùng toàn bộ thuộc tính")
	if res.Bad["SH-1"] || res.Bad["SH-2"] {
		t.Fatalf("SH-1, SH-2 đúng: %+v", res.Errors)
	}

	d := ok("SH-4")
	d.FamilyCode, d.Name, d.Brand = "SH-FAM", "Sắt hộp", "Hoa Sen"
	d.Attributes = []catalog.Attr{{Name: "ĐỘ DÀY", Value: "2mm"}}
	res = Validate(&File{Products: []ProductRow{a, b, d}})
	for _, code := range []string{"SH-1", "SH-2", "SH-4"} {
		expectErr(t, res.Errors, code, "cùng mã nhóm")
	}
}

func TestValidate_MaVachTrungTrongFile(t *testing.T) {
	a, b := ok("A"), ok("B")
	a.Barcode, b.Barcode = "0893000000012", "0893000000012"
	res := Validate(&File{Products: []ProductRow{a, b}})
	expectErr(t, res.Errors, "B", "mã vạch 0893000000012 trùng")
}

func TestValidate_FileDung(t *testing.T) {
	res := Validate(sample())
	if len(res.Errors) != 0 {
		t.Fatalf("file mẫu đúng mà có lỗi: %+v", res.Errors)
	}
}

// Lỗi đọc ô (File.Errors) cũng làm hàng thành hàng lỗi.
func TestValidate_LoiDocOLamHangLoi(t *testing.T) {
	f := &File{Products: []ProductRow{ok("A")}, Errors: []RowError{{Sheet: SheetProducts, Row: 2, Code: "A", Reason: "cột Trọng lượng (kg): \"x\" không phải số"}}}
	res := Validate(f)
	if !res.Bad["A"] || len(res.Errors) != 1 {
		t.Fatalf("got %+v", res)
	}
}
