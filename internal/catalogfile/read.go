package catalogfile

import (
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalog"
	"thuantien/internal/units"
)

// Read đọc file mẫu. Lỗi trả về khi không đọc được file, thiếu trang hoặc thiếu cột bắt buộc; ô sai
// dạng thì vào File.Errors.
func Read(r io.Reader) (*File, error) {
	// Giới hạn giải nén: file nén nhỏ có thể bung ra rất lớn.
	x, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 64 << 20})
	if err != nil {
		return nil, fmt.Errorf("không đọc được file Excel: %w", err)
	}
	defer x.Close()
	f := &File{}
	prodRows, err := sheetRows(x, SheetProducts, requiredProductColumns, productColumns, f)
	if err != nil {
		return nil, err
	}
	unitRows, err := sheetRows(x, SheetUnits, requiredUnitColumns, unitColumns, f)
	if err != nil {
		return nil, err
	}
	for _, row := range prodRows {
		f.readProduct(row)
	}
	for _, row := range unitRows {
		f.readUnit(row)
	}
	return f, nil
}

// cells là một dòng đọc theo tên cột.
type cells struct {
	n   int
	get func(col string) string
}

func sheetRows(x *excelize.File, sheet string, required, known []string, f *File) ([]cells, error) {
	if idx, _ := x.GetSheetIndex(sheet); idx < 0 {
		return nil, fmt.Errorf("file thiếu trang %q (mẫu có hai trang %q và %q)", sheet, SheetProducts, SheetUnits)
	}
	rows, err := x.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("đọc trang %s: %w", sheet, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("trang %s trống, thiếu dòng tiêu đề", sheet)
	}
	col := map[string]int{}
	knownSet := map[string]bool{}
	for _, k := range known {
		knownSet[k] = true
	}
	for i, h := range rows[0] {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if !knownSet[h] {
			f.ExtraColumns = append(f.ExtraColumns, sheet+": "+h)
			continue
		}
		col[h] = i
	}
	var missing []string
	for _, r := range required {
		if _, ok := col[r]; !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("trang %s thiếu cột: %s", sheet, strings.Join(missing, ", "))
	}
	var out []cells
	for i, row := range rows[1:] {
		row := row
		empty := true
		for _, v := range row {
			if strings.TrimSpace(v) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		out = append(out, cells{n: i + 2, get: func(c string) string {
			j, ok := col[c]
			if !ok || j >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[j])
		}})
	}
	return out, nil
}

// rowReader gom lỗi của một dòng.
type rowReader struct {
	errs []string
}

func (rr *rowReader) fail(format string, args ...any) {
	rr.errs = append(rr.errs, fmt.Sprintf(format, args...))
}

func (f *File) readProduct(c cells) {
	rr := &rowReader{}
	p := ProductRow{
		Row:          c.n,
		Code:         catalog.NormalizeCode(c.get(ColCode)),
		Name:         catalog.NormalizeName(c.get(ColName)),
		Brand:        catalog.NormalizeName(c.get(ColBrand)),
		BaseUnit:     catalog.NormalizeUnitName(c.get(ColBaseUnit)),
		Barcode:      c.get(ColBarcode),
		FamilyCode:   catalog.NormalizeCode(c.get(ColFamily)),
		MaterialCode: catalog.NormalizeCode(c.get(ColMaterial)),
		Description:  c.get(ColDescription),
		ImageURLs:    splitList(c.get(ColImages)),
		OldCodes:     codeList(c.get(ColOldCodes)),
	}
	if cat := c.get(ColCategory); cat != "" {
		parts, err := catalog.SplitCategoryPath(cat)
		if err != nil {
			rr.fail("%s", err)
		} else {
			p.CategoryPath = catalog.JoinCategoryPath(parts)
		}
	}
	p.WeightKg = rr.number(c.get(ColWeight), ColWeight)
	p.MaterialQty = rr.number(c.get(ColMaterialQty), ColMaterialQty)
	p.MadeToOrder = rr.flag(c.get(ColMadeToOrder), ColMadeToOrder, false)
	p.Active = rr.flag(c.get(ColActive), ColActive, true)
	p.Attributes = rr.attributes(c.get(ColAttributes))
	f.Products = append(f.Products, p)
	for _, e := range rr.errs {
		f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: c.n, Code: p.Code, Reason: e})
	}
}

func (f *File) readUnit(c cells) {
	rr := &rowReader{}
	u := UnitRow{
		Row:         c.n,
		ProductCode: catalog.NormalizeCode(c.get(ColCode)),
		Unit:        catalog.NormalizeUnitName(c.get(ColUnit)),
		BigUnit:     catalog.NormalizeUnitName(c.get(ColBigUnit)),
		Barcode:     c.get(ColBarcode),
		OldCodes:    codeList(c.get(ColOldCodes)),
	}
	u.N = rr.number(c.get(ColN), ColN)
	f.Units = append(f.Units, u)
	for _, e := range rr.errs {
		f.Errors = append(f.Errors, RowError{Sheet: SheetUnits, Row: c.n, Code: u.ProductCode, Reason: e})
	}
}

// excelDigits là số chữ số có nghĩa Excel giữ cho một ô số.
const excelDigits = 15

// ParseNumber đọc một ô số. Ô số Excel lưu dạng nhị phân (vd 6.9000000000000004) nên được làm tròn
// về 15 chữ số có nghĩa như Excel hiển thị; ô chữ phải dùng dấu chấm thập phân. Ô trống: nil, nil.
func ParseNumber(s string) (*big.Rat, error) {
	if s == "" {
		return nil, nil
	}
	if r, err := units.ParseDecimal(s); err == nil && significantDigits(s) <= excelDigits {
		return r, nil
	}
	fl, err := strconv.ParseFloat(s, 64)
	if err != nil || strings.Contains(s, ",") {
		return nil, fmt.Errorf("%q không phải số (dùng dấu chấm thập phân, vd 0.64)", s)
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(fl, 'g', excelDigits, 64))
	if !ok {
		return nil, fmt.Errorf("%q không phải số", s)
	}
	return r, nil
}

func (rr *rowReader) number(s, col string) *big.Rat {
	r, err := ParseNumber(s)
	if err != nil {
		rr.fail("cột %s: %v", col, err)
	}
	return r
}

func significantDigits(s string) int {
	s = strings.TrimLeft(strings.TrimPrefix(s, "-"), "0.")
	s = strings.ReplaceAll(s, ".", "")
	return len(strings.TrimRight(s, "0"))
}

func (rr *rowReader) flag(s, col string, empty bool) bool {
	switch s {
	case "":
		return empty
	case "1":
		return true
	case "0":
		return false
	}
	rr.fail("cột %s: %q phải là 1 hoặc 0", col, s)
	return empty
}

// ParseAttributes đọc "TÊN:giá trị|TÊN:giá trị" (cách viết như KiotViet).
func ParseAttributes(s string) ([]catalog.Attr, error) {
	if s == "" {
		return nil, nil
	}
	var out []catalog.Attr
	seen := map[string]bool{}
	for _, part := range strings.Split(s, "|") {
		name, value, ok := strings.Cut(part, ":")
		name, value = catalog.NormalizeName(name), strings.TrimSpace(value)
		if !ok || name == "" || value == "" {
			return nil, fmt.Errorf("viết sai dạng TÊN:giá trị|TÊN:giá trị (%q)", part)
		}
		k := strings.ToLower(name)
		if seen[k] {
			return nil, fmt.Errorf("thuộc tính %q ghi hai lần", name)
		}
		seen[k] = true
		out = append(out, catalog.Attr{Name: name, Value: value})
	}
	return out, nil
}

func (rr *rowReader) attributes(s string) []catalog.Attr {
	a, err := ParseAttributes(s)
	if err != nil {
		rr.fail("cột %s %v", ColAttributes, err)
	}
	return a
}

// SplitList tách danh sách cách nhau bằng dấu phẩy, bỏ phần tử trống.
func SplitList(s string) []string { return splitList(s) }

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func codeList(s string) []string {
	out := splitList(s)
	for i := range out {
		out[i] = catalog.NormalizeCode(out[i])
	}
	return out
}
