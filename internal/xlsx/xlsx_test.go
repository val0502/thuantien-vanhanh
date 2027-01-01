package xlsx_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/xlsx"
)

// specs/010-bao-cao T12, FR-1008 [QT-05]: file Excel có dòng ghi lọc ở đầu, dòng tiêu đề, rồi các dòng; tiền là số
// (cộng được), ngày là ngày, tiếng Việt giữ nguyên; tối đa 50.000 dòng.
func TestQT10_4_FileExcel(t *testing.T) {
	when := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	s := xlsx.Sheet{
		Name:  "Đơn bán",
		Notes: []string{"Từ 01/12/2026 đến 28/12/2026", "Người bán: thungan_a"},
		Cols: []xlsx.Col{{Label: "Mã đơn"}, {Label: "Ngày", Kind: xlsx.Date}, {Label: "Khách", Kind: xlsx.Text},
			{Label: "Số lượng", Kind: xlsx.Qty}, {Label: "Tiền", Kind: xlsx.Money}, {Label: "% lãi", Kind: xlsx.Pct}},
		Rows: [][]any{
			{"BH000123", when, "Tôn lạnh 4 dem 5", 2.5, int64(1250000), 0.163},
			{"BH000124", when, "", nil, int64(-30000), nil},
		},
	}
	var buf bytes.Buffer
	if err := xlsx.Write(&buf, s); err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	sh := x.GetSheetName(0)
	if sh != "Đơn bán" {
		t.Errorf("tên trang tính %q", sh)
	}
	cell := func(ref string) string { v, _ := x.GetCellValue(sh, ref, excelize.Options{RawCellValue: true}); return v }
	typ := func(ref string) excelize.CellType { c, _ := x.GetCellType(sh, ref); return c }
	if cell("A1") != "Từ 01/12/2026 đến 28/12/2026" || cell("A2") != "Người bán: thungan_a" {
		t.Errorf("dòng ghi lọc: %q %q", cell("A1"), cell("A2"))
	}
	if cell("A4") != "Mã đơn" || cell("E4") != "Tiền" {
		t.Errorf("tiêu đề ở dòng 4 (sau 2 dòng ghi, 1 dòng trống): %q %q", cell("A4"), cell("E4"))
	}
	if cell("E5") != "1250000" || cell("E6") != "-30000" || typ("E5") == excelize.CellTypeSharedString || typ("E5") == excelize.CellTypeInlineString {
		t.Errorf("tiền phải là số: %q %q (kiểu %v)", cell("E5"), cell("E6"), typ("E5"))
	}
	if cell("D5") != "2.5" || cell("F5") != "0.163" {
		t.Errorf("số lượng, phần trăm: %q %q", cell("D5"), cell("F5"))
	}
	if v, _ := x.GetCellValue(sh, "B5"); v != "03/12/2026" {
		t.Errorf("ngày hiện %q, muốn 03/12/2026", v)
	}
	if cell("B5") != "46359" {
		t.Errorf("ngày phải là số ngày của Excel: %q", cell("B5"))
	}
	if cell("C5") != "Tôn lạnh 4 dem 5" || cell("D6") != "" {
		t.Errorf("chữ, ô trống: %q %q", cell("C5"), cell("D6"))
	}
	if v, _ := x.GetCellValue(sh, "E5"); v != "1,250,000" && v != "1.250.000" {
		t.Errorf("tiền hiện có dấu phân cách: %q", v)
	}

	big := xlsx.Sheet{Name: "Hàng", Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Tiền", Kind: xlsx.Money}}}
	for i := 0; i < xlsx.MaxRows; i++ {
		big.Rows = append(big.Rows, []any{"SH-2X4-12", int64(i)})
	}
	buf.Reset()
	if err := xlsx.Write(&buf, big); err != nil {
		t.Fatalf("50.000 dòng: %v", err)
	}
	big.Rows = append(big.Rows, []any{"thêm", int64(1)})
	if err := xlsx.Write(&buf, big); !errors.Is(err, xlsx.ErrTooMany) {
		t.Errorf("50.001 dòng: %v, muốn ErrTooMany", err)
	}
}
