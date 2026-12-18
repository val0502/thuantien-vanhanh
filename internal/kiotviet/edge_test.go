package kiotviet

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalogfile"
)

func base(line int, code, unit string) Row {
	return Row{Line: line, Type: "Hàng hóa", Category: "G", Code: code, Name: "Hàng " + code, Unit: unit, Conversion: "1", Active: "1"}
}

func unitRowKV(line int, code, baseCode, unit, q string) Row {
	r := base(line, code, unit)
	r.BaseCode, r.Conversion = baseCode, q
	return r
}

func errFor(rep *Report, line int, part string) bool {
	for _, e := range rep.Errors {
		if e.Line == line && strings.Contains(e.Reason, part) {
			return true
		}
	}
	return false
}

// Mã trùng sau khi in hoa: không biết dòng nào đúng nên bỏ cả hai, và bỏ đơn vị trỏ tới mã đó (không
// gắn nhầm hàng).
func TestTrungMaSauInHoa(t *testing.T) {
	rows := []Row{base(2, "abc", "hộp"), base(3, "ABC", "thùng"), unitRowKV(4, "abc-que", "ABC", "que", "0.01")}
	f, rep := Convert(rows, nil)
	if len(f.Products) != 0 || !errFor(rep, 2, "trùng") || !errFor(rep, 3, "trùng") {
		t.Fatalf("hàng: %+v, lỗi %+v", f.Products, rep.Errors)
	}
	if len(f.Units) != 0 || !errFor(rep, 4, "ABC") {
		t.Fatalf("đơn vị trỏ mã trùng phải vào Loi, không gắn vào hàng đầu: %+v %+v", f.Units, rep.Errors)
	}
}

func TestDonViTroMaKhongCo(t *testing.T) {
	f, rep := Convert([]Row{unitRowKV(2, "X-M", "KHONG-CO", "m", "1")}, nil)
	if len(f.Units) != 0 || !errFor(rep, 2, "KHONG-CO") {
		t.Fatalf("%+v %+v", f.Units, rep.Errors)
	}
}

// Combo lỗi không thành hàng thường thiếu nguyên liệu: bỏ hẳn dòng, ghi Loi. Sửa 15/12/2026 (FR-012):
// combo nhiều thành phần thành nhiều nguyên liệu, không còn là lỗi; thành phần viết sai ở bất kỳ vị
// trí nào vẫn là lỗi.
func TestComboLoiBiBo(t *testing.T) {
	a := base(2, "A", "m")
	a.Type, a.Components = TypeCombo, "X:1,Y"
	b := base(3, "B", "m")
	b.Type, b.Components = TypeCombo, "X"
	c := base(4, "C", "m")
	c.Attributes = "KHONG-DUNG-DANG"
	f, rep := Convert([]Row{a, b, c}, nil)
	if len(f.Products) != 0 || !errFor(rep, 2, "MÃ:số lượng") || !errFor(rep, 3, "MÃ:số lượng") || !errFor(rep, 4, "thuộc tính") {
		t.Fatalf("hàng %+v lỗi %+v", f.Products, rep.Errors)
	}
}

// Combo nhiều thành phần (FR-012 sửa 15/12/2026): thành phần đầu ở dòng hàng, mỗi thành phần nữa một
// dòng nguyên liệu.
func TestComboNhieuThanhPhan(t *testing.T) {
	a := base(2, "A", "m")
	a.Type, a.Components = TypeCombo, "x:1, Y:2"
	f, rep := Convert([]Row{a}, nil)
	if len(f.Products) != 1 || f.Products[0].MaterialCode != "X" || f.Products[0].MaterialQty.RatString() != "1" {
		t.Fatalf("hàng %+v lỗi %+v", f.Products, rep.Errors)
	}
	if len(f.Materials) != 1 || f.Materials[0].ProductCode != "A" || f.Materials[0].Code != "Y" || f.Materials[0].Qty.RatString() != "2" {
		t.Fatalf("nguyên liệu thêm: %+v", f.Materials)
	}
}

// Trọng lượng sai: vẫn chuyển hàng, để trống trọng lượng, Loi nói rõ.
func TestTrongLuongSaiDeTrong(t *testing.T) {
	a := base(2, "A", "m")
	a.Weight = "abc"
	f, rep := Convert([]Row{a}, nil)
	if len(f.Products) != 1 || f.Products[0].WeightKg != nil || !errFor(rep, 2, "để trống") {
		t.Fatalf("%+v %+v", f.Products, rep.Errors)
	}
}

// Gộp đơn vị đổi cả bên lớn của câu quy đổi.
func TestGopDonViDoiCaBenLon(t *testing.T) {
	rows := []Row{base(2, "A", "Mét"), unitRowKV(3, "A-CAY", "A", "cây", "6")}
	f, rep := Convert(rows, []Fix{{Line: 2, Kind: FixMergeUnit, Old: "mét", New: "m"}})
	if f.Products[0].BaseUnit != "m" || f.Units[0].BigUnit != "cây" || !rep.Fixes[0].Applied {
		t.Fatalf("%+v %+v %+v", f.Products, f.Units, rep.Fixes)
	}
	rows = []Row{base(2, "A", "cây"), unitRowKV(3, "A-M", "A", "Mét", "0.5")}
	f, _ = Convert(rows, []Fix{{Line: 2, Kind: FixMergeUnit, Old: "mét", New: "m"}})
	if f.Units[0].Unit != "m" || f.Units[0].BigUnit != "m" {
		t.Fatalf("%+v", f.Units)
	}
}

// Sửa tay làm đơn vị trùng đơn vị cơ bản hoặc trùng đơn vị khác của cùng hàng: không áp, giữ nguyên.
func TestSuaTayLamTrungDonViKhongAp(t *testing.T) {
	rows := []Row{base(2, "A", "hộp"), unitRowKV(3, "A-CAY", "A", "cây", "0.01"), unitRowKV(4, "A-VI", "A", "vỉ", "0.1")}
	fixes := []Fix{
		{Line: 2, Kind: FixRenameUnit, Code: "A-CAY", Old: "cây", New: "hộp"},
		{Line: 3, Kind: FixMergeUnit, Old: "vỉ", New: "cây"},
		{Line: 4, Kind: FixRenameUnit, Code: "A-CAY", Old: "", New: "que"},
	}
	f, rep := Convert(rows, fixes)
	for i, want := range []string{"trùng", "trùng", "thiếu đơn vị cũ hoặc mới"} {
		if rep.Fixes[i].Applied || !strings.Contains(rep.Fixes[i].Note, want) {
			t.Errorf("dòng sửa %d: %+v", fixes[i].Line, rep.Fixes[i])
		}
	}
	got := map[string]bool{}
	for _, u := range f.Units {
		got[u.Unit] = true
	}
	if !got["cây"] || !got["vỉ"] || f.Products[0].BaseUnit != "hộp" {
		t.Fatalf("phải giữ nguyên: %+v %+v", f.Products, f.Units)
	}
}

// Mô tả (có giá vốn) không ra file kết quả hay báo cáo, kể cả khi có trong file KiotViet.
func TestMoTaKhongBaoGioDuocChuyen(t *testing.T) {
	x := excelize.NewFile()
	hdr := append(append([]string{}, requiredColumns...), "Mô tả")
	vals := map[string]string{ColType: "Hàng hóa", ColCategory: "G", ColCode: "A", ColName: "Hàng A", ColUnit: "cây",
		ColConversion: "1", ColActive: "1", "Mô tả": "Giá vốn = 5.787kg × 20.370đ/kg BI-MAT-GIA-VON"}
	for i, h := range hdr {
		c1, _ := excelize.CoordinatesToCellName(i+1, 1)
		c2, _ := excelize.CoordinatesToCellName(i+1, 2)
		x.SetCellStr("Sheet1", c1, h)
		x.SetCellStr("Sheet1", c2, vals[h])
	}
	var in bytes.Buffer
	if err := x.Write(&in); err != nil {
		t.Fatal(err)
	}
	rows, err := Read(bytes.NewReader(in.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	f, rep := Convert(rows, nil)
	var out, r bytes.Buffer
	if err := catalogfile.Write(&out, f); err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(&r, rep); err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{out.Bytes(), r.Bytes()} {
		if strings.Contains(cellsOf(t, b), "BI-MAT-GIA-VON") {
			t.Fatal("mô tả có giá vốn lọt ra ngoài")
		}
	}
	if len(f.Products) != 1 {
		t.Fatalf("%+v", f.Products)
	}
}
