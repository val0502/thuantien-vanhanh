package catalogfile

import (
	"bytes"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalog"
	"thuantien/internal/units"
)

func dec(s string) *big.Rat { return units.MustDecimal(s) }

// sample là vài hàng như file mẫu (contracts/mau-nhap-danh-muc.md).
func sample() *File {
	return &File{
		Products: []ProductRow{
			{Code: "SH-2X4-12", Name: "Sắt hộp chữ nhật mạ kẽm Cường Phát", CategoryPath: "SẮT THÉP>>SẮT HỘP",
				Brand: "DST Cường Phát Sài Gòn", BaseUnit: "cây", WeightKg: dec("5.94"),
				Attributes: []catalog.Attr{{Name: "KÍCH THƯỚC", Value: "20x40mm"}, {Name: "ĐỘ DÀY", Value: "1.2mm"}, {Name: "CHIỀU DÀI", Value: "6000mm"}},
				FamilyCode: "SH-13X26-9", Active: true},
			{Code: "GACH-8080-XO", Name: "Gạch men 80x80 bán xô", CategoryPath: "GẠCH", BaseUnit: "m2", Active: true,
				ImageURLs: []string{"https://a/1.jpg", "https://a/2.jpg"}, Barcode: "0893000000012", OldCodes: []string{"GACH-CU"}},
			{Code: "TON-HS-SV-4D", Name: "Tôn lạnh Hoa Sen 9 sóng vuông", CategoryPath: "TÔN - MÁI>>TÔN LẠNH", Brand: "Hoa Sen",
				BaseUnit: "m", MaterialCode: "TON-HS-PHANG-4D", MaterialQty: dec("1"), MadeToOrder: true, Active: false},
		},
		Units: []UnitRow{
			{ProductCode: "SH-2X4-12", Unit: "m", BigUnit: "cây", N: dec("6"), OldCodes: []string{"SH-2X4-12-MET"}},
			{ProductCode: "GACH-8080-XO", Unit: "viên", BigUnit: "viên", N: dec("0.64"), Barcode: "0893000000099", OldCodes: []string{"GACH-8080-XO-VIEN"}},
		},
	}
}

func roundTrip(t *testing.T, f *File) *File {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	got, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func clearRows(f *File) {
	for i := range f.Products {
		f.Products[i].Row = 0
	}
	for i := range f.Units {
		f.Units[i].Row = 0
	}
}

func TestGhiRoiDocLaiYHet(t *testing.T) {
	want := sample()
	got := roundTrip(t, want)
	if len(got.Errors) != 0 {
		t.Fatalf("lỗi khi đọc: %+v", got.Errors)
	}
	// Một trang: GACH-8080-XO dòng 2, đơn vị viên của nó dòng 3 ngay dưới, SH-2X4-12 dòng 4.
	if got.Products[0].Row != 2 || got.Units[0].Row != 3 || got.Products[1].Row != 4 {
		t.Fatalf("số dòng Excel: %d %d %d", got.Products[0].Row, got.Units[0].Row, got.Products[1].Row)
	}
	clearRows(got)
	// Ghi sắp theo mã.
	if got.Products[0].Code != "GACH-8080-XO" || got.Products[2].Code != "TON-HS-SV-4D" {
		t.Fatalf("thứ tự: %v %v", got.Products[0].Code, got.Products[2].Code)
	}
	byCode := map[string]ProductRow{}
	for _, p := range got.Products {
		byCode[p.Code] = p
	}
	for _, w := range want.Products {
		g := byCode[w.Code]
		if !productEqual(g, w) {
			t.Errorf("%s:\n got %+v\nwant %+v", w.Code, g, w)
		}
	}
	if len(got.Units) != 2 {
		t.Fatalf("đơn vị: %+v", got.Units)
	}
}

func productEqual(a, b ProductRow) bool {
	ratEq := func(x, y *big.Rat) bool {
		if x == nil || y == nil {
			return x == nil && y == nil
		}
		return x.Cmp(y) == 0
	}
	if !ratEq(a.WeightKg, b.WeightKg) || !ratEq(a.MaterialQty, b.MaterialQty) {
		return false
	}
	a.WeightKg, b.WeightKg, a.MaterialQty, b.MaterialQty = nil, nil, nil, nil
	norm := func(p *ProductRow) {
		if len(p.ImageURLs) == 0 {
			p.ImageURLs = nil
		}
		if len(p.OldCodes) == 0 {
			p.OldCodes = nil
		}
		if len(p.Attributes) == 0 {
			p.Attributes = nil
		}
	}
	norm(&a)
	norm(&b)
	return reflect.DeepEqual(a, b)
}

// rawFile dựng file xlsx một trang từ bảng chữ, để thử cách đọc (thứ tự cột, cột thừa, ô số, ô chữ).
func rawFile(t *testing.T, rows [][]any) *bytes.Reader {
	t.Helper()
	return rawSheets(t, map[string][][]any{"Trang tính 1": rows})
}

// rawSheets dựng file xlsx nhiều trang.
func rawSheets(t *testing.T, sheets map[string][][]any) *bytes.Reader {
	t.Helper()
	x := excelize.NewFile()
	first := true
	for name := range sheets {
		if first {
			x.SetSheetName("Sheet1", name)
			first = false
		} else if _, err := x.NewSheet(name); err != nil {
			t.Fatal(err)
		}
	}
	put := func(sheet string, rows [][]any) {
		for r, row := range rows {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
				if err := x.SetCellValue(sheet, cell, v); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for name, rows := range sheets {
		put(name, rows)
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

// Đọc theo tên cột, thứ tự cột không quan trọng; cột thừa được báo; quy tắc 0: mã in hoa, đơn vị
// viết thường; số đọc theo giá trị ô (ô số hay chữ dấu chấm).
func TestDocTheoTenCot(t *testing.T) {
	r := rawFile(t,
		[][]any{
			{"Tên hàng*", "Ghi chú riêng", "Mã hàng *", "Đơn vị cơ bản", "Nhóm hàng*", "Trọng lượng (kg)", "Thuộc tính", "Mã cũ", "Hàng đặt", "Đang kinh doanh", "N", "Đơn vị", "Đơn vị lớn"},
			{"Sắt vằn D10", "abc", " satD10-vas ", "Cây", "SẮT THÉP >> SẮT VẰN", 7.22, "ĐƯỜNG KÍNH:10mm", "sat-cu, SAT-CU-2", "", ""},
			{"Gạch", "", "GACH-1", "M2", "GẠCH", "6.000", "", "", "1", "0"},
			{"", "", "gach-1", "", "", "", "", "", "", "", "0.64", "Viên", "VIÊN"},
		},
	)
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Errors) != 0 {
		t.Fatalf("lỗi: %+v", f.Errors)
	}
	if len(f.ExtraColumns) != 1 || f.ExtraColumns[0] != "Ghi chú riêng" {
		t.Fatalf("cột thừa: %v", f.ExtraColumns)
	}
	p := f.Products[0]
	if p.Code != "SATD10-VAS" || p.BaseUnit != "cây" || p.CategoryPath != "SẮT THÉP>>SẮT VẰN" || p.WeightKg.Cmp(dec("7.22")) != 0 {
		t.Fatalf("p = %+v", p)
	}
	if !reflect.DeepEqual(p.OldCodes, []string{"SAT-CU", "SAT-CU-2"}) || !p.Active || p.MadeToOrder {
		t.Fatalf("mã cũ %v, kinh doanh %v, hàng đặt %v", p.OldCodes, p.Active, p.MadeToOrder)
	}
	if len(p.Attributes) != 1 || p.Attributes[0].Name != "ĐƯỜNG KÍNH" || p.Attributes[0].Value != "10mm" {
		t.Fatalf("thuộc tính %+v", p.Attributes)
	}
	g := f.Products[1]
	if g.WeightKg.Cmp(dec("6")) != 0 || !g.MadeToOrder || g.Active {
		t.Fatalf("g = %+v", g)
	}
	u := f.Units[0]
	if u.ProductCode != "GACH-1" || u.Unit != "viên" || u.BigUnit != "viên" || u.N.Cmp(dec("0.64")) != 0 {
		t.Fatalf("u = %+v", u)
	}
}

// Ô số Excel lưu dạng nhị phân (vd 6.9000000000000004) được đọc như Excel hiển thị (15 chữ số).
func TestDocSoExcel15ChuSo(t *testing.T) {
	r := rawFile(t,
		[][]any{{"Mã hàng", "Tên hàng", "Nhóm hàng", "Đơn vị cơ bản", "Trọng lượng (kg)"}, {"A", "A", "G", "cây", 6.9}, {"B", "B", "G", "cây", 0.1 + 0.2}},
	)
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	if f.Products[0].WeightKg.Cmp(dec("6.9")) != 0 || f.Products[1].WeightKg.Cmp(dec("0.3")) != 0 {
		t.Fatalf("got %s %s", f.Products[0].WeightKg.RatString(), f.Products[1].WeightKg.RatString())
	}
}

// Giá trị sai dạng thành dòng lỗi (không dừng cả file).
func TestDocGiaTriSaiThanhDongLoi(t *testing.T) {
	r := rawFile(t,
		[][]any{
			{"Mã hàng", "Tên hàng", "Nhóm hàng", "Đơn vị cơ bản", "Trọng lượng (kg)", "Thuộc tính", "Hàng đặt", "Số lượng nguyên liệu", "Đơn vị", "Đơn vị lớn", "N"},
			{"A", "A", "G", "cây", "5,94", "", "", ""},
			{"B", "B", "G", "cây", "", "ĐỘ DÀY 1.2mm", "", ""},
			{"C", "C", "G", "cây", "", "", "có", ""},
			{"D", "D", "G", "cây", "", "ĐỘ DÀY:1mm|độ dày:2mm", "", ""},
			{"E", "E", "G", "cây", "", "", "", "abc"},
			{"F", "F", "G", "cây", "", "", "", ""},
			{"F", "", "", "", "", "", "", "", "m", "cây", "x"},
		},
	)
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{}
	for _, e := range f.Errors {
		bad[e.Code] = e.Reason
	}
	for _, code := range []string{"A", "B", "C", "D", "E", "F"} {
		if bad[code] == "" {
			t.Errorf("%s: muốn dòng lỗi, errors = %+v", code, f.Errors)
		}
	}
	if !strings.Contains(bad["B"], "TÊN:giá trị") {
		t.Errorf("lý do thuộc tính sai dạng: %q", bad["B"])
	}
}

// File trống hoặc thiếu cột bắt buộc: dừng, nói rõ thiếu gì (tiêu chí 2.12).
func TestThieuTrangThieuCot(t *testing.T) {
	r := rawFile(t, [][]any{{"Mã hàng*", "Tên hàng*"}})
	_, err := Read(r)
	if err == nil || !strings.Contains(err.Error(), "Nhóm hàng") || !strings.Contains(err.Error(), "Đơn vị cơ bản") {
		t.Fatalf("got %v", err)
	}
	r = rawFile(t, [][]any{{"Mã hàng*", "Nhóm hàng*", "Đơn vị cơ bản*"}, {"A", "G", "cây"}})
	if _, err := Read(r); err == nil || !strings.Contains(err.Error(), "Tên hàng") {
		t.Fatalf("thiếu cột Tên hàng: got %v", err)
	}
	x := excelize.NewFile()
	var buf bytes.Buffer
	_ = x.Write(&buf)
	if _, err := Read(bytes.NewReader(buf.Bytes())); err == nil || !strings.Contains(err.Error(), "tiêu đề") {
		t.Fatalf("trang trống: got %v", err)
	}
	if _, err := Read(strings.NewReader("không phải xlsx")); err == nil {
		t.Fatal("file hỏng phải báo lỗi")
	}
}

// Số ghi ra là ô số, không làm tròn (contracts/mau-nhap-danh-muc.md).
func TestGhiSoLaOSo(t *testing.T) {
	f := sample()
	f.Products[0].WeightKg = dec("123456.123456789")
	var buf bytes.Buffer
	if err := Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := x.GetRows(SheetProducts, excelize.Options{RawCellValue: true})
	col := -1
	for i, h := range rows[0] {
		if h == "Trọng lượng (kg)" {
			col = i
		}
	}
	cell, _ := excelize.CoordinatesToCellName(col+1, 4) // SH-2X4-12 là dòng 4, sau GACH và đơn vị của GACH
	typ, _ := x.GetCellType(SheetProducts, cell)
	v, _ := x.GetCellValue(SheetProducts, cell, excelize.Options{RawCellValue: true})
	if v != "123456.123456789" || (typ != excelize.CellTypeNumber && typ != excelize.CellTypeUnset) {
		t.Fatalf("ô %s: %q kiểu %v", cell, v, typ)
	}
}

// Tiêu chí 2.12: file có 2 trang thì báo lỗi, không đọc tiếp.
func TestHaiTrangBaoLoi(t *testing.T) {
	r := rawSheets(t, map[string][][]any{
		"HangHoa":     {{"Mã hàng", "Tên hàng", "Nhóm hàng", "Đơn vị cơ bản"}, {"A", "A", "G", "cây"}},
		"DonViQuyDoi": {{"Mã hàng", "Đơn vị", "Đơn vị lớn", "N"}},
	})
	if _, err := Read(r); err == nil || !strings.Contains(err.Error(), "File mẫu chỉ có 1 trang") {
		t.Fatalf("got %v", err)
	}
}

var oneSheetHeader = []any{"Mã hàng*", "Tên hàng*", "Nhóm hàng*", "Đơn vị cơ bản*", "Mã vạch", "Mã cũ",
	"Đơn vị", "Đơn vị lớn", "N", "Mã vạch đơn vị", "Mã cũ đơn vị"}

// Tiêu chí 2.11: dòng đơn vị để trống cột thông tin hàng, hoặc chép y hệt dòng hàng, đọc như nhau;
// dòng hàng cũng ghi được một đơn vị.
func TestDongDonVi_TrongHoacChepYHet(t *testing.T) {
	r := rawFile(t, [][]any{
		oneSheetHeader,
		{"SH-2X4-12", "Sắt hộp", "SẮT THÉP>>SẮT HỘP", "cây", "0893000000012", "SH-CU"},
		{"SH-2X4-12", "", "", "", "", "", "mét", "cây", 6, "0893000000099", "SH-2X4-12-MET"},
		{"SH-2X4-14", "Sắt hộp", "SẮT THÉP>>SẮT HỘP", "cây", "0893000000014", ""},
		{"SH-2X4-14", "Sắt hộp", "SẮT THÉP>>SẮT HỘP", "cây", "0893000000014", "", "mét", "cây", 6, "", "SH-2X4-14-MET"},
		{"QUE-HAN", "Que hàn", "VẬT TƯ PHỤ", "hộp", "", "", "cây", "hộp", 140},
	})
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	if res := Validate(f); len(f.Errors) != 0 || len(res.Errors) != 0 {
		t.Fatalf("lỗi: %+v %+v", f.Errors, res.Errors)
	}
	if len(f.Products) != 3 || len(f.Units) != 3 {
		t.Fatalf("hàng %d, đơn vị %d", len(f.Products), len(f.Units))
	}
	u := f.Units[0]
	if u.ProductCode != "SH-2X4-12" || u.Row != 3 || u.Unit != "mét" || u.Barcode != "0893000000099" ||
		!reflect.DeepEqual(u.OldCodes, []string{"SH-2X4-12-MET"}) {
		t.Fatalf("đơn vị = %+v", u)
	}
	if p := f.Products[0]; p.Barcode != "0893000000012" || !reflect.DeepEqual(p.OldCodes, []string{"SH-CU"}) {
		t.Fatalf("mã vạch, mã cũ của hàng không lẫn với đơn vị: %+v", p)
	}
	if u := f.Units[2]; u.ProductCode != "QUE-HAN" || u.Row != 6 || u.BigUnit != "hộp" {
		t.Fatalf("đơn vị ghi trên dòng hàng: %+v", u)
	}
}

// Tiêu chí 2.11: dòng đơn vị ghi ô thông tin hàng khác dòng hàng thì lỗi đúng dòng, chỉ rõ cột; dòng
// sau cùng mã mà không có đơn vị thì báo trùng mã.
func TestDongDonVi_KhacDongDau(t *testing.T) {
	r := rawFile(t, [][]any{
		oneSheetHeader,
		{"SH-2X4-12", "Sắt hộp", "SẮT THÉP>>SẮT HỘP", "cây"},
		{"SH-2X4-12", "Sắt hộp KHÁC", "", "", "", "", "mét", "cây", 6},
		{"A", "A", "G", "cây"},
		{"A", "A", "G", "cây"},
	})
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	var reasons []string
	for _, e := range append(f.Errors, Validate(f).Errors...) {
		reasons = append(reasons, fmt.Sprintf("%d %s %s", e.Row, e.Code, e.Reason))
	}
	all := strings.Join(reasons, "\n")
	if !strings.Contains(all, "3 SH-2X4-12 Tên hàng khác dòng 2") {
		t.Errorf("thiếu lỗi lệch tên ở dòng 3:\n%s", all)
	}
	if !strings.Contains(all, "A") || !strings.Contains(all, "trùng") {
		t.Errorf("thiếu lỗi trùng mã A:\n%s", all)
	}
}

// Ghi: tiêu đề cột bắt buộc có dấu *, một trang, dòng đơn vị ngay dưới dòng hàng chỉ ghi mã và cột
// đơn vị.
func TestGhiMotTrangCoDauSao(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sample()); err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if got := x.GetSheetList(); len(got) != 1 {
		t.Fatalf("trang: %v", got)
	}
	rows, _ := x.GetRows(x.GetSheetList()[0])
	head := strings.Join(rows[0], "|")
	for _, h := range []string{"Mã hàng*", "Tên hàng*", "Nhóm hàng*", "Đơn vị cơ bản*", "|Thương hiệu|", "|Đơn vị|", "|Mã vạch đơn vị|", "|Mã cũ đơn vị"} {
		if !strings.Contains(head, h) {
			t.Errorf("tiêu đề thiếu %q: %s", h, head)
		}
	}
	if rows[2][0] != "GACH-8080-XO" || rows[2][1] != "" {
		t.Fatalf("dòng đơn vị: %q", rows[2])
	}
}

// Sửa theo review: dòng đơn vị quên Mã hàng thì lỗi gắn vào hàng ngay trên (bỏ qua dòng lỗi thì bỏ cả
// hàng đó, không nhập thiếu đơn vị).
func TestDongDonVi_QuenMa(t *testing.T) {
	r := rawFile(t, [][]any{
		oneSheetHeader,
		{"SH-2X4-12", "Sắt hộp", "G", "cây"},
		{"", "", "", "", "", "", "mét", "cây", 6},
	})
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	res := Validate(f)
	if !res.Bad["SH-2X4-12"] || len(res.Errors) != 1 || res.Errors[0].Row != 3 || !strings.Contains(res.Errors[0].Reason, "thiếu Mã hàng") {
		t.Fatalf("%+v", res.Errors)
	}
}

// Sửa theo review: dòng đơn vị nằm trên dòng hàng thì báo rõ, hàng bị đánh lỗi.
func TestDongDonVi_NamTrenDongHang(t *testing.T) {
	r := rawFile(t, [][]any{
		oneSheetHeader,
		{"SH-2X4-12", "", "", "", "", "", "mét", "cây", 6},
		{"SH-2X4-12", "Sắt hộp", "G", "cây"},
	})
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	res := Validate(f)
	if !res.Bad["SH-2X4-12"] || len(res.Errors) != 1 || res.Errors[0].Row != 2 || !strings.Contains(res.Errors[0].Reason, "phải nằm dưới dòng hàng") {
		t.Fatalf("%+v", res.Errors)
	}
}

// Sửa theo review: ô chép xuống khác cách viết nhưng cùng giá trị (mã hoa thường, số 0.640 và 0.64,
// đơn vị hoa thường) không tính là khác.
func TestDongDonVi_CungGiaTriKhacCachViet(t *testing.T) {
	r := rawFile(t, [][]any{
		{"Mã hàng*", "Tên hàng*", "Nhóm hàng*", "Đơn vị cơ bản*", "Trọng lượng (kg)", "Mã nhóm cùng loại", "Đơn vị", "Đơn vị lớn", "N"},
		{"SH-2X4-12", "Sắt hộp", "SẮT THÉP>>SẮT HỘP", "cây", "0.64", "SH-13X26-9"},
		{"SH-2X4-12", " Sắt  hộp ", "SẮT THÉP >> SẮT HỘP", "Cây", "0.640", "sh-13x26-9", "mét", "cây", 6},
	})
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	if res := Validate(f); len(res.Errors) != 0 {
		t.Fatalf("%+v", res.Errors)
	}
}

// Sửa theo review: ghi file mà đơn vị không có hàng thì báo lỗi, không bỏ im lặng.
func TestGhiDonViKhongCoHang(t *testing.T) {
	f := sample()
	f.Units = append(f.Units, UnitRow{ProductCode: "KHONG-CO", Unit: "m", BigUnit: "cây", N: dec("1")})
	if err := Write(&bytes.Buffer{}, f); err == nil || !strings.Contains(err.Error(), "KHONG-CO") {
		t.Fatalf("got %v", err)
	}
}
