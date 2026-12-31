// Package legacy: chuyển hóa đơn cũ KiotViet sang (specs/011-chuyen-du-lieu; QT-04). File này đọc, ghi mẫu nhập
// (contracts/mau-nhap-hoa-don-cu.md).
package legacy

import (
	"fmt"
	"io"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/money"
	"thuantien/internal/units"
)

// Tên trang của mẫu.
const (
	SheetOrders   = "Hoa don"
	SheetLines    = "Dong hang"
	SheetExpenses = "Phieu chi"
	SheetReturns  = "Tra hang"
	SheetCosts    = "Gia von dau ky"
)

// Chữ trạng thái trong mẫu.
const (
	StatusDone      = "Hoàn thành"
	StatusCancelled = "Đã hủy"
)

// TimeLayout: dạng thời gian trong mẫu (giờ Việt Nam).
const TimeLayout = "02/01/2006 15:04:05"

// VN: múi giờ của cửa hàng.
var VN = time.FixedZone("ICT", 7*3600)

// File là nội dung một mẫu nhập.
type File struct {
	Orders   []Order
	Expenses []Expense
	Returns  []Return
	Costs    []Cost
}

// Order là một hóa đơn cũ. Row: dòng ở trang Hoa don (0 khi dựng trong code).
type Order struct {
	Row                                                int
	Code                                               string
	At                                                 time.Time
	Cancelled                                          bool
	CustomerCode, Seller, PriceList, Note              string
	GoodsTotal, Discount, Charges, Due, Cash, Transfer int64
	EditedFrom                                         string
	Lines                                              []Line
}

// Line là một dòng hàng. Discount: giảm trên một đơn vị.
type Line struct {
	Row                         int
	ProductCode, Unit           string
	Qty                         *big.Rat
	UnitPrice, Discount, Amount int64
	Note                        string
}

// Expense là một phiếu chi cũ.
type Expense struct {
	Row            int
	Code           string
	At             time.Time
	Category, Note string
	Amount         int64
}

// Return là một dòng trả hàng cũ.
type Return struct {
	Row                             int
	Code                            string
	At                              time.Time
	CustomerCode, ProductCode, Unit string
	Qty                             *big.Rat
	Amount                          int64
}

// Cost là giá vốn đầu kỳ (đồng trên một đơn vị cơ bản).
type Cost struct {
	Row         int
	ProductCode string
	Cost        int64
}

// RowError là lỗi ở một dòng của một trang.
type RowError struct {
	Sheet string
	Row   int
	Msg   string
}

func (e *RowError) Error() string { return fmt.Sprintf("%s dòng %d: %s", e.Sheet, e.Row, e.Msg) }

var (
	colsOrders   = []string{"Mã hóa đơn", "Thời gian", "Trạng thái", "Mã khách", "Người bán", "Bảng giá", "Ghi chú", "Tổng tiền hàng", "Giảm giá", "Thu khác", "Cần trả", "Tiền mặt", "Chuyển khoản", "Sửa từ"}
	colsLines    = []string{"Mã hóa đơn", "Mã hàng", "ĐVT", "Số lượng", "Đơn giá", "Giảm giá", "Thành tiền", "Ghi chú"}
	colsExpenses = []string{"Mã phiếu", "Thời gian", "Loại", "Số tiền", "Ghi chú"}
	colsReturns  = []string{"Mã phiếu", "Thời gian", "Mã khách", "Mã hàng", "ĐVT", "Số lượng", "Tiền trả khách"}
	colsCosts    = []string{"Mã hàng", "Giá vốn"}
	sheetOrder   = map[string]int{SheetOrders: 0, SheetLines: 1, SheetExpenses: 2, SheetReturns: 3, SheetCosts: 4}
)

// Parse đọc mẫu nhập. err: file hỏng, thiếu trang bắt buộc, thiếu cột (không đọc tiếp). errs: lỗi từng dòng,
// xếp theo trang, dòng. Mã hàng, mã khách, ngày chốt, Sửa từ trỏ mã không có: kiểm lúc nhập (cần cơ sở dữ liệu).
func Parse(r io.Reader) (*File, []error, error) {
	x, err := excelize.OpenReader(r)
	if err != nil {
		return nil, nil, fmt.Errorf("không đọc được file: %v", err)
	}
	defer x.Close()
	p := &parser{x: x}
	orders, err := p.sheet(SheetOrders, colsOrders, true)
	if err != nil {
		return nil, nil, err
	}
	lines, err := p.sheet(SheetLines, colsLines, true)
	if err != nil {
		return nil, nil, err
	}
	expenses, err := p.sheet(SheetExpenses, colsExpenses, false)
	if err != nil {
		return nil, nil, err
	}
	returns, err := p.sheet(SheetReturns, colsReturns, false)
	if err != nil {
		return nil, nil, err
	}
	costs, err := p.sheet(SheetCosts, colsCosts, false)
	if err != nil {
		return nil, nil, err
	}

	f := &File{}
	byCode := map[string]int{}
	for _, c := range orders {
		o := Order{Row: c.row, Code: c.get("Mã hóa đơn"), CustomerCode: c.get("Mã khách"), Seller: c.get("Người bán"),
			PriceList: c.get("Bảng giá"), Note: c.get("Ghi chú"), EditedFrom: c.get("Sửa từ")}
		e := p.at(SheetOrders, c.row)
		if o.Code == "" {
			e("thiếu mã hóa đơn")
		} else if first, ok := byCode[o.Code]; ok {
			e(fmt.Sprintf("mã hóa đơn %s trùng dòng %d", o.Code, f.Orders[first].Row))
		}
		o.At = p.time(e, c.get("Thời gian"))
		switch st := c.get("Trạng thái"); st {
		case StatusDone:
		case StatusCancelled:
			o.Cancelled = true
		default:
			e(fmt.Sprintf("trạng thái %q (chỉ %s, %s)", st, StatusDone, StatusCancelled))
		}
		o.GoodsTotal = p.money(e, c, "Tổng tiền hàng", true)
		o.Discount = p.money(e, c, "Giảm giá", false)
		o.Charges = p.money(e, c, "Thu khác", false)
		o.Due = p.money(e, c, "Cần trả", true)
		o.Cash = p.money(e, c, "Tiền mặt", false)
		o.Transfer = p.money(e, c, "Chuyển khoản", false)
		if _, dup := byCode[o.Code]; !dup && o.Code != "" {
			byCode[o.Code] = len(f.Orders)
		}
		f.Orders = append(f.Orders, o)
	}
	sums := make([]int64, len(f.Orders))
	for _, c := range lines {
		e := p.at(SheetLines, c.row)
		code := c.get("Mã hóa đơn")
		l := Line{Row: c.row, ProductCode: c.get("Mã hàng"), Unit: c.get("ĐVT"), Note: c.get("Ghi chú")}
		if l.ProductCode == "" {
			e("thiếu mã hàng")
		}
		l.Qty = p.qty(e, c.get("Số lượng"))
		l.UnitPrice = p.money(e, c, "Đơn giá", true)
		l.Discount = p.money(e, c, "Giảm giá", false)
		l.Amount = p.money(e, c, "Thành tiền", true)
		i, ok := byCode[code]
		if !ok {
			e(fmt.Sprintf("không có hóa đơn %s ở trang %s", code, SheetOrders))
			continue
		}
		sums[i] += l.Amount
		f.Orders[i].Lines = append(f.Orders[i].Lines, l)
	}
	for i, o := range f.Orders {
		if byCode[o.Code] == i && sums[i] != o.GoodsTotal {
			p.at(SheetOrders, o.Row)(fmt.Sprintf("Tổng tiền hàng %s khác tổng Thành tiền %s", money.Format(o.GoodsTotal), money.Format(sums[i])))
		}
	}
	seen := map[string]int{}
	for _, c := range expenses {
		e := p.at(SheetExpenses, c.row)
		x := Expense{Row: c.row, Code: c.get("Mã phiếu"), Category: c.get("Loại"), Note: c.get("Ghi chú")}
		p.code(e, seen, "mã phiếu", x.Code, c.row)
		x.At = p.time(e, c.get("Thời gian"))
		if x.Category == "" {
			e("thiếu loại chi")
		}
		if x.Amount = p.money(e, c, "Số tiền", true); x.Amount == 0 {
			e("số tiền phải lớn hơn 0")
		}
		f.Expenses = append(f.Expenses, x)
	}
	for _, c := range returns {
		e := p.at(SheetReturns, c.row)
		x := Return{Row: c.row, Code: c.get("Mã phiếu"), CustomerCode: c.get("Mã khách"), ProductCode: c.get("Mã hàng"), Unit: c.get("ĐVT")}
		if x.Code == "" {
			e("thiếu mã phiếu")
		}
		x.At = p.time(e, c.get("Thời gian"))
		if x.ProductCode == "" {
			e("thiếu mã hàng")
		}
		x.Qty = p.qty(e, c.get("Số lượng"))
		x.Amount = p.money(e, c, "Tiền trả khách", true)
		f.Returns = append(f.Returns, x)
	}
	seen = map[string]int{}
	for _, c := range costs {
		e := p.at(SheetCosts, c.row)
		x := Cost{Row: c.row, ProductCode: c.get("Mã hàng")}
		p.code(e, seen, "mã hàng", x.ProductCode, c.row)
		x.Cost = p.money(e, c, "Giá vốn", true)
		f.Costs = append(f.Costs, x)
	}
	sort.SliceStable(p.errs, func(i, j int) bool {
		a, b := p.errs[i].(*RowError), p.errs[j].(*RowError)
		if a.Sheet != b.Sheet {
			return sheetOrder[a.Sheet] < sheetOrder[b.Sheet]
		}
		return a.Row < b.Row
	})
	return f, p.errs, nil
}

type parser struct {
	x    *excelize.File
	errs []error
}

type row struct {
	row  int
	cols map[string]string
}

func (c row) get(col string) string { return strings.TrimSpace(c.cols[col]) }

// sheet đọc một trang: dòng 1 tiêu đề phải có đủ cols; bỏ dòng trống.
func (p *parser) sheet(name string, cols []string, required bool) ([]row, error) {
	if idx, _ := p.x.GetSheetIndex(name); idx < 0 {
		if required {
			return nil, fmt.Errorf("thiếu trang %q", name)
		}
		return nil, nil
	}
	rows, err := p.x.GetRows(name, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("trang %q: %v", name, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("trang %q thiếu dòng tiêu đề", name)
	}
	pos := map[string]int{}
	for i, h := range rows[0] {
		pos[strings.TrimSpace(h)] = i
	}
	for _, c := range cols {
		if _, ok := pos[c]; !ok {
			return nil, fmt.Errorf("trang %q thiếu cột %q", name, c)
		}
	}
	var out []row
	for i, r := range rows[1:] {
		blank := true
		m := map[string]string{}
		for _, c := range cols {
			if j := pos[c]; j < len(r) {
				m[c] = r[j]
				if strings.TrimSpace(r[j]) != "" {
					blank = false
				}
			}
		}
		if !blank {
			out = append(out, row{row: i + 2, cols: m})
		}
	}
	return out, nil
}

func (p *parser) at(sheet string, r int) func(string) {
	return func(msg string) { p.errs = append(p.errs, &RowError{Sheet: sheet, Row: r, Msg: msg}) }
}

func (p *parser) code(e func(string), seen map[string]int, what, code string, r int) {
	if code == "" {
		e("thiếu " + what)
		return
	}
	if first, ok := seen[code]; ok {
		e(fmt.Sprintf("%s %s trùng dòng %d", what, code, first))
		return
	}
	seen[code] = r
}

func (p *parser) time(e func(string), s string) time.Time {
	t, err := time.ParseInLocation(TimeLayout, s, VN)
	if err != nil {
		e(fmt.Sprintf("thời gian %q (dd/mm/yyyy hh:mm:ss)", s))
	}
	return t
}

var moneyRe = regexp.MustCompile(`^[0-9]+(\.0+)?$`)

// money đọc số tiền nguyên đồng, không âm; trống = 0 (bắt buộc thì báo).
func (p *parser) money(e func(string), c row, col string, required bool) int64 {
	s := c.get(col)
	if s == "" {
		if required {
			e("thiếu " + col)
		}
		return 0
	}
	if !moneyRe.MatchString(s) {
		e(fmt.Sprintf("%s %q không phải số tiền", col, s))
		return 0
	}
	s, _, _ = strings.Cut(s, ".")
	var v int64
	if _, err := fmt.Sscan(s, &v); err != nil {
		e(fmt.Sprintf("%s %q không phải số tiền", col, s))
	}
	return v
}

var thousand = big.NewRat(1000, 1)

func (p *parser) qty(e func(string), s string) *big.Rat {
	q, err := units.ParseDecimal(s)
	if err != nil {
		e(fmt.Sprintf("số lượng %q không phải số", s))
		return nil
	}
	if q.Sign() <= 0 {
		e("số lượng phải lớn hơn 0")
		return nil
	}
	if !new(big.Rat).Mul(q, thousand).IsInt() {
		e(fmt.Sprintf("số lượng %s quá 3 chữ số lẻ", s))
		return nil
	}
	return q
}

// Write ghi f ra mẫu nhập (công cụ kvhoadon). Trang không bắt buộc chỉ ghi khi có dòng.
func Write(w io.Writer, f *File) error {
	x := excelize.NewFile()
	defer x.Close()
	var orders, lines [][]any
	for _, o := range f.Orders {
		st := StatusDone
		if o.Cancelled {
			st = StatusCancelled
		}
		orders = append(orders, []any{o.Code, o.At.In(VN).Format(TimeLayout), st, o.CustomerCode, o.Seller, o.PriceList, o.Note,
			o.GoodsTotal, o.Discount, o.Charges, o.Due, o.Cash, o.Transfer, o.EditedFrom})
		for _, l := range o.Lines {
			lines = append(lines, []any{o.Code, l.ProductCode, l.Unit, qtyText(l.Qty), l.UnitPrice, l.Discount, l.Amount, l.Note})
		}
	}
	sheets := []struct {
		name string
		cols []string
		rows [][]any
	}{{SheetOrders, colsOrders, orders}, {SheetLines, colsLines, lines}}
	var ex, rt, cs [][]any
	for _, e := range f.Expenses {
		ex = append(ex, []any{e.Code, e.At.In(VN).Format(TimeLayout), e.Category, e.Amount, e.Note})
	}
	for _, r := range f.Returns {
		rt = append(rt, []any{r.Code, r.At.In(VN).Format(TimeLayout), r.CustomerCode, r.ProductCode, r.Unit, qtyText(r.Qty), r.Amount})
	}
	for _, c := range f.Costs {
		cs = append(cs, []any{c.ProductCode, c.Cost})
	}
	for _, s := range []struct {
		name string
		cols []string
		rows [][]any
	}{{SheetExpenses, colsExpenses, ex}, {SheetReturns, colsReturns, rt}, {SheetCosts, colsCosts, cs}} {
		if len(s.rows) > 0 {
			sheets = append(sheets, s)
		}
	}
	for i, s := range sheets {
		if i == 0 {
			if err := x.SetSheetName("Sheet1", s.name); err != nil {
				return err
			}
		} else if _, err := x.NewSheet(s.name); err != nil {
			return err
		}
		head := make([]any, len(s.cols))
		for j, c := range s.cols {
			head[j] = c
		}
		if err := x.SetSheetRow(s.name, "A1", &head); err != nil {
			return err
		}
		for j, r := range s.rows {
			cell, _ := excelize.CoordinatesToCellName(1, j+2)
			if err := x.SetSheetRow(s.name, cell, &r); err != nil {
				return err
			}
		}
	}
	return x.Write(w)
}

// qtyText viết số lượng dấu chấm, bỏ số 0 thừa ("1.5", "2").
func qtyText(q *big.Rat) string {
	if q == nil {
		return ""
	}
	s := q.FloatString(3)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
