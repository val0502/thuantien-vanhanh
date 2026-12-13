package catalogfile

import (
	"fmt"
	"io"
	"math/big"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/units"
)

// Write ghi file mẫu 2 trang, sắp theo mã hàng. Số ghi dạng ô số với đúng chữ số đã lưu, không làm
// tròn.
func Write(w io.Writer, f *File) error {
	x := excelize.NewFile()
	defer x.Close()
	if err := x.SetSheetName("Sheet1", SheetProducts); err != nil {
		return err
	}
	if _, err := x.NewSheet(SheetUnits); err != nil {
		return err
	}
	prods := append([]ProductRow(nil), f.Products...)
	sort.SliceStable(prods, func(i, j int) bool { return prods[i].Code < prods[j].Code })
	us := append([]UnitRow(nil), f.Units...)
	sort.SliceStable(us, func(i, j int) bool { return us[i].ProductCode < us[j].ProductCode })

	sw := &sheetWriter{x: x, sheet: SheetProducts}
	sw.header(productColumns)
	for _, p := range prods {
		sw.next()
		sw.text(p.Code)
		sw.text(p.Name)
		sw.text(p.CategoryPath)
		sw.text(p.Brand)
		sw.text(p.BaseUnit)
		sw.text(p.Barcode)
		sw.number(p.WeightKg)
		sw.text(attrString(p))
		sw.text(p.FamilyCode)
		sw.text(p.MaterialCode)
		sw.number(p.MaterialQty)
		sw.text(flag(p.MadeToOrder))
		sw.text(flag(p.Active))
		sw.text(strings.Join(p.ImageURLs, ","))
		sw.text(p.Description)
		sw.text(strings.Join(p.OldCodes, ","))
	}
	sw = &sheetWriter{x: x, sheet: SheetUnits}
	sw.header(unitColumns)
	for _, u := range us {
		sw.next()
		sw.text(u.ProductCode)
		sw.text(u.Unit)
		sw.text(u.BigUnit)
		sw.number(u.N)
		sw.text(u.Barcode)
		sw.text(strings.Join(u.OldCodes, ","))
	}
	for _, s := range []string{SheetProducts, SheetUnits} {
		_ = x.SetPanes(s, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	}
	if sw.err != nil {
		return sw.err
	}
	return x.Write(w)
}

func attrString(p ProductRow) string {
	parts := make([]string, 0, len(p.Attributes))
	for _, a := range p.Attributes {
		parts = append(parts, a.Name+":"+a.Value)
	}
	return strings.Join(parts, "|")
}

func flag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

type sheetWriter struct {
	x     *excelize.File
	sheet string
	row   int
	col   int
	err   error
}

func (sw *sheetWriter) header(cols []string) {
	sw.row = 1
	sw.col = 0
	for _, c := range cols {
		sw.text(c)
	}
}

func (sw *sheetWriter) next() {
	sw.row++
	sw.col = 0
}

func (sw *sheetWriter) cell() string {
	sw.col++
	name, _ := excelize.CoordinatesToCellName(sw.col, sw.row)
	return name
}

// text ghi ô chữ (mã như "0893…" giữ số 0 đầu).
func (sw *sheetWriter) text(s string) {
	c := sw.cell()
	if s == "" || sw.err != nil {
		return
	}
	sw.err = sw.x.SetCellStr(sw.sheet, c, s)
}

// number ghi ô số đúng chữ số thập phân đã lưu.
func (sw *sheetWriter) number(r *big.Rat) {
	c := sw.cell()
	if r == nil || sw.err != nil {
		return
	}
	s, exact := units.FormatDecimal(r)
	if !exact {
		sw.err = fmt.Errorf("số %s không ghi chính xác được", r.RatString())
		return
	}
	sw.err = sw.x.SetCellDefault(sw.sheet, c, s)
}
