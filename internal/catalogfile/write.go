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
// Mã hàng và cột đơn vị; nguyên liệu thêm ở các dòng sau đó, chỉ ghi Mã hàng và hai cột nguyên liệu. Tiêu đề cột bắt
// buộc có dấu *. Số ghi dạng ô số với đúng chữ số đã lưu, không làm tròn.
// f.Columns khác nil: chỉ ghi các cột đó của mẫu (luôn kèm 4 cột bắt buộc; dòng đơn vị khi có cột Đơn vị, dòng nguyên
// liệu khi có cột Nguyên liệu); cột giá theo f.PriceColumns. f.View: cột chỉ xem ghi sau cùng, ở dòng hàng
// (specs/010-bao-cao câu chuyện 6, FR-1011).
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

	required := map[string]bool{}
	for _, c := range requiredColumns {
		required[c] = true
	}
	var cols []string
	for _, c := range append(append([]string(nil), productColumns...), unitColumns...) {
		if f.Columns == nil || required[c] || f.Columns[c] {
			cols = append(cols, c)
		}
	}
	cols = append(cols, f.PriceColumns.columns()...)
	has := map[string]bool{}
	for _, c := range cols {
		has[c] = true
	}
	head := make([]string, 0, len(cols)+len(f.View))
	for _, c := range cols {
		if required[c] {
			c += "*"
		}
		head = append(head, c)
	}
	for _, v := range f.View {
		head = append(head, v.Label)
	}
	sw := &sheetWriter{x: x, sheet: SheetProducts}
	sw.header(head)
	// row ghi một dòng: mỗi cột gọi cell(tên cột) để ghi ô (không ghi gì = ô trống).
	row := func(cell func(col string)) {
		sw.next()
		for i, c := range cols {
			sw.col = i
			cell(c)
		}
	}
	for _, p := range prods {
		allow := p.AllowBelowFloor
		row(func(c string) {
			switch c {
			case ColCode:
				sw.text(p.Code)
			case ColName:
				sw.text(p.Name)
			case ColCategory:
				sw.text(p.CategoryPath)
			case ColBrand:
				sw.text(p.Brand)
			case ColBaseUnit:
				sw.text(p.BaseUnit)
			case ColBarcode:
				sw.text(p.Barcode)
			case ColWeight:
				sw.number(p.WeightKg)
			case ColAttributes:
				sw.text(attrString(p))
			case ColFamily:
				sw.text(p.FamilyCode)
			case ColMaterial:
				sw.text(p.MaterialCode)
			case ColMaterialQty:
				sw.number(p.MaterialQty)
			case ColMadeToOrder:
				sw.text(flag(p.MadeToOrder))
			case ColActive:
				sw.text(flag(p.Active))
			case ColImages:
				sw.text(strings.Join(p.ImageURLs, ","))
			case ColDescription:
				sw.text(p.Description)
			case ColOldCodes:
				sw.text(strings.Join(p.OldCodes, ","))
			case ColPrice:
				sw.money(p.Price)
			case ColFloor:
				sw.money(p.Floor)
			case ColAllowBelow:
				if allow {
					sw.text("Có")
				}
			}
		})
		for i, v := range f.ViewCells[p.Code] {
			if i < len(f.View) {
				sw.col = len(cols) + i
				sw.view(f.View[i].Kind, v)
			}
		}
		if has[ColUnit] {
			for _, u := range unitsOf[p.Code] {
				row(func(c string) {
					switch c {
					case ColCode:
						sw.text(u.ProductCode)
					case ColUnit:
						sw.text(u.Unit)
					case ColBigUnit:
						sw.text(u.BigUnit)
					case ColN:
						sw.number(u.N)
					case ColUnitBarcode:
						sw.text(u.Barcode)
					case ColUnitOldCodes:
						sw.text(strings.Join(u.OldCodes, ","))
					case ColPrice:
						sw.money(u.Price)
					case ColFloor:
						sw.money(u.Floor)
					}
				})
			}
		}
		if has[ColMaterial] {
			for _, m := range matsOf[p.Code] {
				row(func(c string) {
					switch c {
					case ColCode:
						sw.text(m.ProductCode)
					case ColMaterial:
						sw.text(m.Code)
					case ColMaterialQty:
						sw.number(m.Qty)
					}
				})
			}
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
	x      *excelize.File
	sheet  string
	row    int
	col    int
	err    error
	styles map[ViewKind]int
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

// view ghi ô cột chỉ xem: số là số, ngày là ngày (dd/mm/yyyy), tiền có dấu chấm nghìn.
func (sw *sheetWriter) view(kind ViewKind, v any) {
	c := sw.cell()
	if v == nil || sw.err != nil {
		return
	}
	if sw.styles == nil {
		sw.styles = map[ViewKind]int{}
		for k, f := range map[ViewKind]string{ViewDate: "dd/mm/yyyy", ViewMoney: "#,##0", ViewQty: "#,##0.###"} {
			id, err := sw.x.NewStyle(&excelize.Style{CustomNumFmt: &f})
			if err != nil {
				sw.err = err
				return
			}
			sw.styles[k] = id
		}
	}
	if sw.err = sw.x.SetCellValue(sw.sheet, c, v); sw.err != nil {
		return
	}
	if id, ok := sw.styles[kind]; ok {
		sw.err = sw.x.SetCellStyle(sw.sheet, c, c, id)
	}
}
