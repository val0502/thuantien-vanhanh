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

// Write ghi file mẫu một trang, sắp theo mã hàng; đơn vị quy đổi của hàng ở các dòng ngay dưới, chỉ ghi
// Mã hàng và cột đơn vị; nguyên liệu thêm ở các dòng sau đó, chỉ ghi Mã hàng và hai cột nguyên liệu. Tiêu đề cột bắt buộc có dấu *. Số ghi dạng ô số với đúng chữ số đã lưu,
// không làm tròn.
func Write(w io.Writer, f *File) error {
	x := excelize.NewFile()
	defer x.Close()
	if err := x.SetSheetName("Sheet1", SheetProducts); err != nil {
		return err
	}
	prods := append([]ProductRow(nil), f.Products...)
	sort.SliceStable(prods, func(i, j int) bool { return prods[i].Code < prods[j].Code })
	unitsOf := map[string][]UnitRow{}
	for _, p := range prods {
		unitsOf[p.Code] = nil
	}
	for _, u := range f.Units {
		if _, ok := unitsOf[u.ProductCode]; !ok {
			return fmt.Errorf("có đơn vị quy đổi của hàng %s nhưng không có dòng hàng %s", u.ProductCode, u.ProductCode)
		}
		unitsOf[u.ProductCode] = append(unitsOf[u.ProductCode], u)
	}
	matsOf := map[string][]MaterialRow{}
	for _, m := range f.Materials {
		if _, ok := unitsOf[m.ProductCode]; !ok {
			return fmt.Errorf("có nguyên liệu của hàng %s nhưng không có dòng hàng %s", m.ProductCode, m.ProductCode)
		}
		matsOf[m.ProductCode] = append(matsOf[m.ProductCode], m)
	}
	materialCol := 0
	for i, c := range productColumns {
		if c == ColMaterial {
			materialCol = i
		}
	}

	sw := &sheetWriter{x: x, sheet: SheetProducts}
	required := map[string]bool{}
	for _, c := range requiredColumns {
		required[c] = true
	}
	cols := append(append(append([]string(nil), productColumns...), unitColumns...), f.PriceColumns.columns()...)
	head := make([]string, len(cols))
	for i, c := range cols {
		head[i] = c
		if required[c] {
			head[i] += "*"
		}
	}
	sw.header(head)
	priceCol := len(productColumns) + len(unitColumns)
	prices := func(price, floor *int64, allow *bool) {
		sw.col = priceCol
		pc := f.PriceColumns
		if pc.Price {
			sw.money(price)
		}
		if pc.Floor {
			sw.money(floor)
		}
		if pc.Allow && allow != nil && *allow {
			sw.text("Có")
		}
	}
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
		allow := p.AllowBelowFloor
		prices(p.Price, p.Floor, &allow)
		for _, u := range unitsOf[p.Code] {
			sw.next()
			sw.text(u.ProductCode)
			sw.col = len(productColumns)
			sw.text(u.Unit)
			sw.text(u.BigUnit)
			sw.number(u.N)
			sw.text(u.Barcode)
			sw.text(strings.Join(u.OldCodes, ","))
			prices(u.Price, u.Floor, nil)
		}
		for _, m := range matsOf[p.Code] {
			sw.next()
			sw.text(m.ProductCode)
			sw.col = materialCol
			sw.text(m.Code)
			sw.number(m.Qty)
		}
	}
	_ = x.SetPanes(SheetProducts, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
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

// money ghi ô số tiền (số nguyên đồng).
func (sw *sheetWriter) money(v *int64) {
	c := sw.cell()
	if v == nil || sw.err != nil {
		return
	}
	sw.err = sw.x.SetCellInt(sw.sheet, c, *v)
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
