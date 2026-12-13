package kiotviet

import (
	"bytes"
	"crypto/sha256"
	"os"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalogfile"
	"thuantien/internal/units"
)

// convertSample chạy công cụ trên file mẫu thật với bảng sửa tay trong repo.
func convertSample(t *testing.T) (*catalogfile.File, *Report) {
	t.Helper()
	rows := readSample(t)
	f, err := os.Open(fixesPath(t))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fixes, err := ReadFixes(f)
	if err != nil {
		t.Fatal(err)
	}
	return Convert(rows, fixes)
}

func product(t *testing.T, f *catalogfile.File, code string) catalogfile.ProductRow {
	t.Helper()
	for _, p := range f.Products {
		if p.Code == code {
			return p
		}
	}
	t.Fatalf("không có hàng %s", code)
	return catalogfile.ProductRow{}
}

func unitsOf(f *catalogfile.File, code string) []catalogfile.UnitRow {
	var out []catalogfile.UnitRow
	for _, u := range f.Units {
		if u.ProductCode == code {
			out = append(out, u)
		}
	}
	return out
}

func eq(r interface{ RatString() string }, s string) bool {
	return r != nil && r.RatString() == units.MustDecimal(s).RatString()
}

func TestUS1_AC1_SoLieuTongHop(t *testing.T) {
	f, rep := convertSample(t)
	processed, barcodes := 0, 0
	withUnits := map[string]bool{}
	for _, p := range f.Products {
		if p.MaterialCode != "" {
			processed++
		}
		if p.Barcode != "" {
			barcodes++
		}
	}
	for _, u := range f.Units {
		withUnits[u.ProductCode] = true
		if u.Barcode != "" {
			barcodes++
		}
	}
	got := []int{len(f.Products), processed, len(withUnits), len(f.Units), barcodes}
	want := []int{2356, 213, 157, 174, 122}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("hàng / chế biến / có đơn vị / đơn vị / mã vạch = %v, muốn %v", got, want)
			break
		}
	}
	s := rep.Summary
	if s.Lines != 2530 || s.Products != 2356 || s.Processed != 213 || s.ProductsWithUnits != 157 || s.UnitRows != 174 ||
		s.Categories != 100 || s.TopCategories != 15 || s.Brands != 29 || s.Barcodes != 122 || s.Families != 65 {
		t.Errorf("TongHop = %+v", s)
	}
	if len(rep.Errors) != 0 {
		t.Errorf("file mẫu không có dòng lỗi: %+v", rep.Errors)
	}
	// Kết quả không lỗi theo kiểm của mẫu nhập (nhập được ngay).
	if res := catalogfile.Validate(f); len(res.Errors) != 0 {
		t.Errorf("file kết quả có lỗi mẫu nhập: %+v", res.Errors[:min(5, len(res.Errors))])
	}
}

func TestUS1_AC2_SatHop6m(t *testing.T) {
	f, rep := convertSample(t)
	p := product(t, f, "SH-2X4-12")
	if p.BaseUnit != "cây" || !eq(p.WeightKg, "5.94") || p.FamilyCode != "SH-13X26-9" || p.CategoryPath != "SẮT THÉP>>SẮT HỘP" ||
		len(p.Attributes) != 3 || p.Attributes[0].Name != "KÍCH THƯỚC" || p.Attributes[0].Value != "20x40mm" || len(p.ImageURLs) != 1 {
		t.Fatalf("SH-2X4-12 = %+v", p)
	}
	us := unitsOf(f, "SH-2X4-12")
	// Luật tự động ra "m"; bảng sửa tay gộp "m" vào "mét" (quyết định 13/12/2026).
	if len(us) != 1 || us[0].Unit != "mét" || us[0].BigUnit != "cây" || !eq(us[0].N, "6") ||
		len(us[0].OldCodes) != 1 || us[0].OldCodes[0] != "SH-2X4-12-MET" {
		t.Fatalf("đơn vị của SH-2X4-12 = %+v", us)
	}
	n := 0
	for _, c := range rep.Conversions {
		if c.How == HowRule6000 {
			n++
			if c.Unit != "mét" || c.KiotViet != "0.167" || c.Sentence != "1 "+product(t, f, c.Code).BaseUnit+" = 6 mét" {
				t.Errorf("quy đổi luật 6000mm: %+v", c)
			}
		}
	}
	if n != 67 {
		t.Errorf("muốn 67 đơn vị đổi theo luật 6000mm, got %d", n)
	}
	if len(rep.Conversions) != 174 {
		t.Errorf("trang QuyDoi phải có đủ 174 quy đổi, got %d", len(rep.Conversions))
	}
}

func TestUS1_AC3_GachVien(t *testing.T) {
	f, _ := convertSample(t)
	if p := product(t, f, "GACH-8080-XO"); p.BaseUnit != "m2" || p.Name != "Gạch men 80x80 bán xô" {
		t.Fatalf("GACH-8080-XO = %+v", p)
	}
	us := unitsOf(f, "GACH-8080-XO")
	if len(us) != 1 || us[0].Unit != "viên" || us[0].BigUnit != "viên" || !eq(us[0].N, "0.64") || us[0].OldCodes[0] != "GACH-8080-XO-VIEN" {
		t.Fatalf("đơn vị của GACH-8080-XO = %+v", us)
	}
}

func TestUS1_AC4_ComboThanhCheBien(t *testing.T) {
	f, _ := convertSample(t)
	p := product(t, f, "TON-HS-SV-4D")
	if p.MaterialCode != "TON-HS-PHANG-4D" || !eq(p.MaterialQty, "1") || p.BaseUnit != "mét" || p.WeightKg != nil {
		t.Fatalf("TON-HS-SV-4D = %+v", p)
	}
}

// Tiêu chí 1.5: luật tự động cho 31 cách viết còn 23 đơn vị; bảng sửa tay trong repo gộp "m" vào
// "mét" nên còn 22.
func TestUS1_AC5_Gop23DonVi(t *testing.T) {
	_, rep := Convert(readSample(t), nil)
	if len(rep.Units) != 23 {
		t.Fatalf("muốn 23 đơn vị, got %d: %+v", len(rep.Units), rep.Units)
	}
	spellings := 0
	for _, u := range rep.Units {
		if u.Name != strings.ToLower(u.Name) || u.Products == 0 {
			t.Errorf("đơn vị %+v", u)
		}
		spellings += len(u.Spellings)
	}
	if spellings != 31 {
		t.Errorf("muốn liệt kê 31 cách viết, got %d", spellings)
	}
	f, rep := convertSample(t)
	names := map[string]bool{}
	for _, u := range rep.Units {
		names[u.Name] = true
	}
	if len(rep.Units) != 22 || !names["mét"] || names["m"] || names["que"] {
		t.Errorf("kèm bảng sửa tay: %d đơn vị %v", len(rep.Units), names)
	}
	for _, p := range f.Products {
		if p.BaseUnit != strings.ToLower(p.BaseUnit) {
			t.Fatalf("đơn vị chưa viết thường: %+v", p)
		}
	}
}

func TestUS1_AC6_QueHan140(t *testing.T) {
	f, rep := convertSample(t)
	if p := product(t, f, "QUE-HAN"); p.BaseUnit != "hộp" {
		t.Fatalf("QUE-HAN = %+v", p)
	}
	us := unitsOf(f, "QUE-HAN")
	if len(us) != 1 || us[0].Unit != "cây" || us[0].BigUnit != "hộp" || !eq(us[0].N, "140") || us[0].OldCodes[0] != "QUE-HAN-CAY" {
		t.Fatalf("đơn vị của QUE-HAN = %+v", us)
	}
	for _, fx := range rep.Fixes {
		if !fx.Applied {
			t.Errorf("dòng sửa tay %d không áp được: %s", fx.Line, fx.Note)
		}
	}
	var c *ConversionLine
	for i := range rep.Conversions {
		if rep.Conversions[i].Code == "QUE-HAN" {
			c = &rep.Conversions[i]
		}
	}
	if c == nil || c.How != HowFix || c.KiotViet != "0.007" || c.Sentence != "1 hộp = 140 cây" {
		t.Fatalf("QuyDoi của QUE-HAN = %+v", c)
	}
}

// Chạy hai lần cho cùng file kết quả và báo cáo; file gốc không đổi (FR-023).
func TestUS1_AC7_ChayLaiApLaiSuaTay(t *testing.T) {
	before := hashFile(t, samplePath(t))
	out := func() (string, string) {
		f, rep := convertSample(t)
		var a, b bytes.Buffer
		if err := catalogfile.Write(&a, f); err != nil {
			t.Fatal(err)
		}
		if err := WriteReport(&b, rep); err != nil {
			t.Fatal(err)
		}
		return cellsOf(t, a.Bytes()), cellsOf(t, b.Bytes())
	}
	a1, b1 := out()
	a2, b2 := out()
	if a1 != a2 {
		t.Error("hai lần chạy cho file kết quả khác nhau")
	}
	if b1 != b2 {
		t.Error("hai lần chạy cho báo cáo khác nhau")
	}
	if hashFile(t, samplePath(t)) != before {
		t.Error("file gốc bị sửa")
	}
}

// Luật tự động 2: mã in hoa; báo cáo DoiMa (20 mã hàng, 4 mã nhóm cùng loại). Không có Mô tả.
func TestUS1_MaInHoaVaKhongMoTa(t *testing.T) {
	f, rep := convertSample(t)
	byKind := map[string]int{}
	for _, c := range rep.CodeChanges {
		byKind[c.Kind]++
		if c.New != strings.ToUpper(c.Old) || c.New == c.Old {
			t.Errorf("DoiMa %+v", c)
		}
	}
	if byKind[CodeKindProduct] != 20 || byKind[CodeKindFamily] != 4 {
		t.Errorf("DoiMa = %v, muốn 20 mã hàng, 4 mã nhóm cùng loại", byKind)
	}
	p := product(t, f, "SATD10-VAS")
	for _, q := range f.Products {
		if q.Description != "" {
			t.Fatalf("không được chuyển Mô tả: %s", q.Code)
		}
	}
	if p.Name != "Sắt vằn VAS" {
		t.Fatalf("SATD10-VAS = %+v", p)
	}
}

// FR-014: báo cáo liệt kê hàng có "theo đơn" trong tên, không tự đánh dấu.
func TestUS1_GoiYHangDat(t *testing.T) {
	f, rep := convertSample(t)
	for _, p := range f.Products {
		if p.MadeToOrder {
			t.Fatalf("công cụ không tự đánh dấu hàng đặt: %s", p.Code)
		}
	}
	for _, c := range rep.MadeToOrder {
		if !strings.Contains(strings.ToLower(product(t, f, c).Name), "theo đơn") {
			t.Errorf("%s không có chữ theo đơn", c)
		}
	}
}

// cellsOf là nội dung mọi ô của mọi trang (không tính giờ tạo file).
func cellsOf(t *testing.T, b []byte) string {
	t.Helper()
	x, err := excelize.OpenReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	var sb strings.Builder
	for _, sh := range x.GetSheetList() {
		rows, err := x.GetRows(sh)
		if err != nil {
			t.Fatal(err)
		}
		sb.WriteString(sh + "\n")
		for _, r := range rows {
			sb.WriteString(strings.Join(r, "\t") + "\n")
		}
	}
	return sb.String()
}

func sha(b []byte) string {
	h := sha256.Sum256(b)
	return string(h[:])
}

func hashFile(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha(b)
}

// Hàng gốc mà "Mã HH Liên quan" trỏ tới cũng thuộc nhóm cùng loại (tiêu chí 3.4: 18 hàng gồm
// SH-13X26-9 và 17 hàng trỏ về nó). File mẫu: 65 nhóm, 905 hàng.
func TestUS1_HangGocThuocNhomCungLoai(t *testing.T) {
	f, _ := convertSample(t)
	if p := product(t, f, "SH-13X26-9"); p.FamilyCode != "SH-13X26-9" {
		t.Fatalf("SH-13X26-9 phải thuộc nhóm của chính nó: %+v", p)
	}
	members := map[string]int{}
	for _, p := range f.Products {
		if p.FamilyCode != "" {
			members[p.FamilyCode]++
		}
	}
	total := 0
	for _, n := range members {
		total += n
	}
	if members["SH-13X26-9"] != 18 || len(members) != 65 || total != 905 {
		t.Fatalf("SH-13X26-9 có %d hàng; %d nhóm, %d hàng", members["SH-13X26-9"], len(members), total)
	}
}
