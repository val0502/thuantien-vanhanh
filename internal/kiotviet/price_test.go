package kiotviet

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func i64(p *int64) string {
	if p == nil {
		return "trống"
	}
	return strconv.FormatInt(*p, 10)
}

// Tiêu chí 1.1 (specs/002-ban-hang-tai-quay, contracts/mau-nhap-gia.md "Công cụ kvconvert"): cột "Giá
// bán" thành Giá lẻ của đúng đơn vị; Giá bán 0 là chưa có giá (research R2); báo cáo đếm đơn vị chưa
// có giá lẻ.
func TestUS1_AC1_Gia(t *testing.T) {
	f, rep := convertSample(t)
	sh := product(t, f, "SH-3X6-12")
	if i64(sh.Price) != "209000" {
		t.Errorf("SH-3X6-12 giá lẻ cây = %s, muốn 209000", i64(sh.Price))
	}
	found := false
	for _, u := range f.Units {
		if u.ProductCode == "SH-3X6-12" && u.Unit == "mét" {
			found = true
			if i64(u.Price) != "41000" {
				t.Errorf("SH-3X6-12 giá lẻ mét = %s, muốn 41000", i64(u.Price))
			}
		}
	}
	if !found {
		t.Error("không thấy đơn vị mét của SH-3X6-12")
	}
	if p := product(t, f, "TON-DASV-SLP-3D"); p.Price != nil {
		t.Errorf("TON-DASV-SLP-3D Giá bán 0 phải thành trống, được %s", i64(p.Price))
	}
	for _, p := range f.Products {
		if p.Floor != nil || p.AllowBelowFloor {
			t.Fatalf("%s: KiotViet không có giá sàn, dấu bán dưới giá sàn", p.Code)
		}
	}
	if rep.Summary.Unpriced != 1035 || len(rep.Unpriced) != 1035 {
		t.Errorf("đơn vị chưa có giá lẻ: %d (danh sách %d), muốn 1035", rep.Summary.Unpriced, len(rep.Unpriced))
	}
	var b bytes.Buffer
	if err := WriteReport(&b, rep); err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	rows, _ := x.GetRows(SheetSummary)
	var text []string
	for _, r := range rows {
		text = append(text, strings.Join(r, "|"))
	}
	all := strings.Join(text, "\n")
	if !strings.Contains(all, "Đơn vị chưa có giá lẻ|1035") || !strings.Contains(all, "TON-DASV-SLP-3D|") {
		t.Errorf("trang %s thiếu số và danh sách đơn vị chưa có giá lẻ", SheetSummary)
	}
	if got := strings.Join(x.GetSheetList(), ","); got != "TongHop,QuyDoi,DonVi,DoiMa,NghiHangDat,SuaTay,Loi" {
		t.Errorf("trang báo cáo: %s", got)
	}
}

// Ô Giá bán: số nguyên đồng; 0 hoặc trống là chưa có giá; số lẻ đồng, số âm, chữ là dòng lỗi (giá để
// trống, hàng vẫn chuyển).
func TestGiaBan_GiaTri(t *testing.T) {
	for _, c := range []struct {
		in, want string
		fail     bool
	}{
		{"209000", "209000", false},
		{"209000.0", "209000", false},
		{"0", "trống", false},
		{"", "trống", false},
		{"1500.5", "trống", true},
		{"-5", "trống", true},
		{"abc", "trống", true},
	} {
		rows := []Row{{Line: 2, Type: "Hàng hóa", Category: "G", Code: "A", Name: "Hàng A", Unit: "cây", Conversion: "1",
			Active: "1", Price: c.in}}
		f, rep := Convert(rows, nil)
		if len(f.Products) != 1 {
			t.Fatalf("%q: hàng phải vẫn chuyển, lỗi %+v", c.in, rep.Errors)
		}
		if got := i64(f.Products[0].Price); got != c.want {
			t.Errorf("Giá bán %q → %s, muốn %s", c.in, got, c.want)
		}
		if (len(rep.Errors) > 0) != c.fail {
			t.Errorf("Giá bán %q: lỗi %+v, muốn lỗi = %v", c.in, rep.Errors, c.fail)
		}
	}
}

// File KiotViet không có cột Giá bán vẫn đọc được (giá trống).
func TestRead_GiaBanKhongBatBuoc(t *testing.T) {
	build := func(withPrice bool) []byte {
		x := excelize.NewFile()
		hdr := append([]string{}, requiredColumns...)
		if withPrice {
			hdr = append(hdr, ColPrice)
		}
		vals := map[string]string{ColType: "Hàng hóa", ColCategory: "G", ColCode: "A", ColName: "Hàng A", ColUnit: "cây",
			ColConversion: "1", ColActive: "1", ColPrice: "12000"}
		for i, h := range hdr {
			c1, _ := excelize.CoordinatesToCellName(i+1, 1)
			c2, _ := excelize.CoordinatesToCellName(i+1, 2)
			x.SetCellStr("Sheet1", c1, h)
			x.SetCellStr("Sheet1", c2, vals[h])
		}
		var b bytes.Buffer
		if err := x.Write(&b); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	for _, withPrice := range []bool{false, true} {
		rows, err := Read(bytes.NewReader(build(withPrice)))
		if err != nil || len(rows) != 1 {
			t.Fatalf("có cột giá = %v: %v", withPrice, err)
		}
		want := map[bool]string{false: "", true: "12000"}[withPrice]
		if rows[0].Price != want {
			t.Errorf("có cột giá = %v: Price = %q", withPrice, rows[0].Price)
		}
	}
}
