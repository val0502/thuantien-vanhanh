package catalogfile

import (
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalog"
	"thuantien/internal/units"
)

// Read đọc file mẫu một trang (contracts/mau-nhap-danh-muc.md). Lỗi trả về khi không đọc được file,
// file có nhiều trang, trang trống hoặc thiếu cột bắt buộc; ô sai dạng thì vào File.Errors.
//
// Dòng đầu của mỗi Mã hàng là dòng hàng; dòng sau cùng mã là dòng đơn vị quy đổi (ô thông tin hàng để
// trống hoặc y hệt dòng đầu). Dòng hàng cũng ghi được một đơn vị.
func Read(r io.Reader) (*File, error) {
	// Giới hạn giải nén: file nén nhỏ có thể bung ra rất lớn.
	x, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 64 << 20})
	if err != nil {
		return nil, fmt.Errorf("không đọc được file Excel: %w", err)
	}
	defer x.Close()
	sheets := x.GetSheetList()
	if len(sheets) != 1 {
		return nil, fmt.Errorf("File mẫu chỉ có 1 trang; file này có %d trang (%s). Xóa các trang khác rồi nhập lại",
			len(sheets), strings.Join(sheets, ", "))
	}
	f := &File{}
	rows, err := sheetRows(x, sheets[0], f)
	if err != nil {
		return nil, err
	}
	first := map[string]cells{} // mã hàng → dòng hàng
	prev := ""                  // mã hàng của dòng có mã gần nhất phía trên
	for _, row := range rows {
		code := catalog.NormalizeCode(row.get(ColCode))
		head, seen := first[code]
		switch {
		case code == "" && hasUnit(row) && !hasProductInfo(row):
			// Dòng đơn vị quên mã: gắn lỗi vào hàng phía trên để "bỏ qua dòng lỗi" bỏ cả hàng đó.
			f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: row.n, Code: prev,
				Reason: fmt.Sprintf("dòng đơn vị thiếu Mã hàng (ghi mã của hàng phía trên, %s)", prev)})
		case !seen && code != "" && hasUnit(row) && !hasProductInfo(row):
			f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: row.n, Code: code,
				Reason: fmt.Sprintf("dòng đơn vị của %s nằm trên dòng hàng; dòng đơn vị phải nằm dưới dòng hàng", code)})
		case !seen || code == "":
			first[code] = row
			f.readProduct(row)
			if hasUnit(row) {
				f.readUnit(row, false) // giá ở dòng hàng là giá đơn vị cơ bản
			}
		case hasUnit(row) || extraMaterial(row, head):
			f.checkSameAsHead(row, head, code)
			if hasUnit(row) {
				f.readUnit(row, true)
			}
			if extraMaterial(row, head) {
				f.readMaterial(row)
			}
		default:
			// Dòng sau cùng mã mà không có đơn vị, nguyên liệu: đọc như dòng hàng để Validate báo trùng mã.
			f.readProduct(row)
		}
		if code != "" {
			prev = code
		}
	}
	return f, nil
}

// hasProductInfo: dòng có ghi ô thông tin hàng bắt buộc nào ngoài Mã hàng.
func hasProductInfo(c cells) bool {
	for _, col := range requiredColumns[1:] {
		if c.get(col) != "" {
			return true
		}
	}
	return false
}

func hasUnit(c cells) bool {
	for _, col := range unitColumns {
		if c.get(col) != "" {
			return true
		}
	}
	return false
}

// extraMaterial: dòng sau cùng mã ghi nguyên liệu (hoặc số lượng) khác dòng hàng, tức một nguyên liệu
// nữa. Chép y hệt nguyên liệu của dòng hàng thì không tính.
func extraMaterial(row, head cells) bool {
	if row.get(ColMaterial) == "" && (row.get(ColMaterialQty) == "" ||
		cellKey(ColMaterialQty, row.get(ColMaterialQty)) == cellKey(ColMaterialQty, head.get(ColMaterialQty))) {
		return false // không ghi, hoặc chỉ chép số lượng của dòng hàng
	}
	return cellKey(ColMaterial, row.get(ColMaterial)) != cellKey(ColMaterial, head.get(ColMaterial)) ||
		row.get(ColMaterialQty) != "" && cellKey(ColMaterialQty, row.get(ColMaterialQty)) != cellKey(ColMaterialQty, head.get(ColMaterialQty))
}

// checkSameAsHead báo lỗi ô thông tin hàng ở dòng đơn vị, dòng nguyên liệu khác dòng hàng (ô trống
// thì bỏ qua; cột nguyên liệu không so vì dòng sau được ghi nguyên liệu khác).
func (f *File) checkSameAsHead(row, head cells, code string) {
	for _, col := range productColumns[1:] {
		if col == ColMaterial || col == ColMaterialQty {
			continue
		}
		if v := row.get(col); v != "" && cellKey(col, v) != cellKey(col, head.get(col)) {
			f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: row.n, Code: code,
				Reason: fmt.Sprintf("%s khác dòng %d cùng mã %s (dòng đơn vị để trống hoặc ghi y hệt dòng hàng)", col, head.n, code)})
		}
	}
	if v := row.get(ColAllowBelow); v != "" && allowKey(v) != allowKey(head.get(ColAllowBelow)) {
		f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: row.n, Code: code,
			Reason: fmt.Sprintf("%s khác dòng %d cùng mã %s (dấu của cả hàng, ghi ở dòng hàng)", ColAllowBelow, head.n, code)})
	}
}

// allowKey chuẩn hóa ô Cho bán dưới giá sàn để so: "1" có, "0" không, chữ khác giữ nguyên (sẽ báo lỗi).
func allowKey(v string) string {
	b, err := ParseAllow(v)
	if err != nil {
		return v
	}
	if b {
		return "1"
	}
	return "0"
}

// cellKey là giá trị đã chuẩn hóa của một ô thông tin hàng để so dòng đơn vị với dòng hàng: cùng giá
// trị khác cách viết (mã hoa thường, số 0.640 và 0.64) không tính là khác.
func cellKey(col, v string) string {
	switch col {
	case ColFamily, ColMaterial, ColOldCodes:
		return strings.Join(codeList(v), ",")
	case ColBaseUnit:
		return catalog.NormalizeUnitName(v)
	case ColName, ColBrand:
		return catalog.NormalizeName(v)
	case ColCategory:
		if parts, err := catalog.SplitCategoryPath(v); err == nil {
			return catalog.JoinCategoryPath(parts)
		}
	case ColWeight, ColMaterialQty:
		if r, err := ParseNumber(v); err == nil && r != nil {
			return r.RatString()
		}
	case ColImages:
		return strings.Join(splitList(v), ",")
	}
	return v
}

// cells là một dòng đọc theo tên cột.
type cells struct {
	n   int
	get func(col string) string
}

// headerName bỏ khoảng trắng và dấu * (đánh dấu cột bắt buộc) ở tên cột.
func headerName(h string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(h), "*"))
}

func sheetRows(x *excelize.File, sheet string, f *File) ([]cells, error) {
	rows, err := x.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("đọc trang %s: %w", sheet, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("trang %s trống, thiếu dòng tiêu đề", sheet)
	}
	col := map[string]int{}
	knownSet := map[string]bool{}
	for _, k := range allColumns {
		knownSet[k] = true
	}
	for i, h := range rows[0] {
		h = headerName(h)
		if h == "" {
			continue
		}
		if !knownSet[h] {
			f.ExtraColumns = append(f.ExtraColumns, h)
			continue
		}
		col[h] = i
		if f.Columns == nil {
			f.Columns = map[string]bool{}
		}
		f.Columns[h] = true
		switch h {
		case ColPrice:
			f.PriceColumns.Price = true
		case ColFloor:
			f.PriceColumns.Floor = true
		case ColAllowBelow:
			f.PriceColumns.Allow = true
		}
	}
	var missing []string
	for _, r := range requiredColumns {
		if _, ok := col[r]; !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("file thiếu cột: %s", strings.Join(missing, ", "))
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
	p.Price = rr.price(c.get(ColPrice), ColPrice)
	p.Floor = rr.price(c.get(ColFloor), ColFloor)
	if b, err := ParseAllow(c.get(ColAllowBelow)); err != nil {
		rr.fail("cột %s: %v", ColAllowBelow, err)
	} else {
		p.AllowBelowFloor = b
	}
	f.Products = append(f.Products, p)
	for _, e := range rr.errs {
		f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: c.n, Code: p.Code, Reason: e})
	}
}

// readUnit đọc đơn vị quy đổi của dòng c; withPrice: dòng chỉ có đơn vị nên cột giá là giá đơn vị này.
func (f *File) readUnit(c cells, withPrice bool) {
	rr := &rowReader{}
	u := UnitRow{
		Row:         c.n,
		ProductCode: catalog.NormalizeCode(c.get(ColCode)),
		Unit:        catalog.NormalizeUnitName(c.get(ColUnit)),
		BigUnit:     catalog.NormalizeUnitName(c.get(ColBigUnit)),
		Barcode:     c.get(ColUnitBarcode),
		OldCodes:    codeList(c.get(ColUnitOldCodes)),
	}
	u.N = rr.number(c.get(ColN), ColN)
	if withPrice {
		u.Price = rr.price(c.get(ColPrice), ColPrice)
		u.Floor = rr.price(c.get(ColFloor), ColFloor)
	}
	f.Units = append(f.Units, u)
	for _, e := range rr.errs {
		f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: c.n, Code: u.ProductCode, Reason: e})
	}
}

func (f *File) readMaterial(c cells) {
	rr := &rowReader{}
	m := MaterialRow{
		Row:         c.n,
		ProductCode: catalog.NormalizeCode(c.get(ColCode)),
		Code:        catalog.NormalizeCode(c.get(ColMaterial)),
	}
	m.Qty = rr.number(c.get(ColMaterialQty), ColMaterialQty)
	f.Materials = append(f.Materials, m)
	for _, e := range rr.errs {
		f.Errors = append(f.Errors, RowError{Sheet: SheetProducts, Row: c.n, Code: m.ProductCode, Reason: e})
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

// groupedRe: số viết có dấu ngăn nghìn (chấm hoặc phẩy), vd 209.000, 1,250,000.
var groupedRe = regexp.MustCompile(`^[0-9]{1,3}([.,][0-9]{3})+$`)

// ParsePrice đọc một ô giá (đồng): 209000, 209.000, 209,000 như nhau; ô số Excel 209000.0 cũng được.
// Số có phần lẻ đồng, số âm, chữ: lỗi. Ô trống: nil, nil. Giá 0 là giá 0 (không phải chưa có giá).
func ParsePrice(s string) (*int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if groupedRe.MatchString(s) {
		s = strings.NewReplacer(".", "", ",", "").Replace(s)
	}
	r, err := ParseNumber(s)
	if err != nil || r == nil {
		return nil, fmt.Errorf("%q không phải số tiền (vd 209000 hoặc 209.000)", s)
	}
	if r.Sign() < 0 {
		return nil, fmt.Errorf("%s không được âm", s)
	}
	if !r.IsInt() || !r.Num().IsInt64() {
		return nil, fmt.Errorf("%s có phần lẻ đồng; giá là số nguyên đồng", s)
	}
	v := r.Num().Int64()
	return &v, nil
}

// ParseAllow đọc ô Cho bán dưới giá sàn: "Có" (hoặc 1) là có; trống, "Không", 0 là không.
func ParseAllow(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "có", "1":
		return true, nil
	case "", "không", "0":
		return false, nil
	}
	return false, fmt.Errorf("%q phải là Có hoặc để trống", s)
}

func (rr *rowReader) price(s, col string) *int64 {
	v, err := ParsePrice(s)
	if err != nil {
		rr.fail("cột %s: %v", col, err)
	}
	return v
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
