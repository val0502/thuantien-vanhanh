package kiotviet

import (
	"fmt"
	"io"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/legacy"
	"thuantien/internal/money"
	"thuantien/internal/units"
)

// Đổi hóa đơn KiotViet sang mẫu nhập hóa đơn cũ (specs/011-chuyen-du-lieu câu chuyện 5, T1; contracts/file-lam-sach.md,
// contracts/mau-nhap-hoa-don-cu.md). Công cụ chỉ đọc file, không cần cơ sở dữ liệu; báo cáo chỉ ghi mã, không ghi
// tên, số điện thoại, ghi chú.

// Trạng thái hóa đơn KiotViet nhận được.
const (
	StatusInvoiceDone      = legacy.StatusDone      // Hoàn thành
	StatusInvoiceCancelled = legacy.StatusCancelled // Đã hủy
)

// Trang của file làm sạch (contracts/file-lam-sach.md). Trang "Gia von dau ky" (legacy.SheetCosts) không bắt buộc:
// chép sang mẫu nhập.
const (
	SheetCodeMap = "Doi ma hang"
	SheetMerge   = "Gop khach"
	SheetSpecial = "Don dac biet"
	SheetDeleted = "Ma da xoa"
)

// Invoice là một hóa đơn KiotViet (các dòng cùng mã gộp lại; đầu đơn lấy ở dòng đầu).
type Invoice struct {
	Row                               int // dòng đầu trong file
	Code                              string
	At                                time.Time
	Status                            string
	Customer, Seller, PriceList, Note string
	Goods, Discount, Charges, Due     int64
	Paid                              int64 // Khách đã trả
	Transfer                          int64 // Chuyển khoản + Thẻ + Ví
	Lines                             []InvoiceLine
}

// InvoiceLine là một dòng hàng. Discount: giảm trên một đơn vị (Đơn giá − Giá bán).
type InvoiceLine struct {
	Row                     int
	Product, Unit, Note     string
	Qty                     *big.Rat
	Price, Discount, Amount int64
}

// CashRow là một dòng sổ quỹ KiotViet. Value âm là phiếu chi.
type CashRow struct {
	Row       int
	Code      string
	At        time.Time
	Kind, Who string
	Value     int64
}

// ReturnRow là một dòng phiếu trả hàng KiotViet.
type ReturnRow struct {
	Row                     int
	Code                    string
	At                      time.Time
	Customer, Product, Unit string
	Qty                     *big.Rat
	Price, Discount         int64
}

// Special là cách xử một đơn khách lẻ còn nợ / trả dư: Keep (GIỮ khách lẻ), gán Customer (GÁN), hoặc Balance (CÂN:
// giữ khách lẻ, đã trả = cần trả; đặc tả 011 quyết định 10).
type Special struct {
	Keep     bool
	Balance  bool
	Customer string
}

// DeletedCode là một mã hàng đã xóa trên KiotViet, tạo lại ở trạng thái ngừng bán (T4).
type DeletedCode struct {
	Old, New, Name, Unit, Group string
}

// Clean là file làm sạch anh điền.
type Clean struct {
	CodeMap map[string]string  // mã KiotViet (in hoa) → mã mới
	Merge   map[string]string  // mã khách → gộp vào mã
	Special map[string]Special // mã hóa đơn → cách xử
	Deleted []DeletedCode
	Costs   []legacy.Cost
}

// Catalog là các mã của danh mục hệ thống (file xuất danh mục): mã hàng, mã cũ → đơn vị (viết thường); mã cũ của
// đơn vị.
type Catalog struct {
	unitOf map[string]string // mã hàng, mã cũ của hàng → đơn vị cơ bản; mã cũ của đơn vị → tên đơn vị đó
}

// CatalogOf lấy các mã từ file danh mục (catalogfile.Read của file xuất từ hệ thống).
func CatalogOf(f *catalogfile.File) *Catalog {
	c := &Catalog{unitOf: map[string]string{}}
	for _, p := range f.Products {
		for _, k := range append([]string{p.Code}, p.OldCodes...) {
			c.unitOf[catalog.NormalizeCode(k)] = catalog.NormalizeUnitName(p.BaseUnit)
		}
	}
	for _, u := range f.Units {
		for _, k := range u.OldCodes {
			c.unitOf[catalog.NormalizeCode(k)] = catalog.NormalizeUnitName(u.Unit)
		}
	}
	return c
}

// Problem là một chỗ chưa xử (hoặc một lưu ý): trang, mã (hóa đơn, phiếu, hàng), lý do. Không chứa tên, số khách.
type Problem struct {
	Sheet, Code, Msg string
}

// InvoiceReport là báo cáo của một lần đổi (tiêu chí 5.1).
type InvoiceReport struct {
	Done, Cancelled, Edited, Offline int
	Merged                           int // hóa đơn đổi khách do gộp
	CodesChanged                     int // dòng hàng đổi mã (Doi ma hang, Ma da xoa)
	Recreated                        int // mã đã xóa có trên hóa đơn, tạo lại
	Special                          int // đơn khách lẻ còn nợ / trả dư đã có cách xử
	Expenses, Returns, Costs         int
	Problems                         []Problem // còn thì không ra mẫu nhập
	Warnings                         []Problem
}

// InvoiceInput là các file đầu vào. Catalog nil: không kiểm mã hàng, đơn vị (ghi lưu ý).
type InvoiceInput struct {
	Invoices []Invoice
	Cash     []CashRow
	Returns  []ReturnRow
	Clean    *Clean
	Catalog  *Catalog
}

var editRe = regexp.MustCompile(`^(.+)\.([0-9]{2})$`)

// delRe: dấu mã đã xóa của KiotViet ({DEL}, {DEL1}…).
var delRe = regexp.MustCompile(`\{DEL[0-9]*\}`)

// ConvertInvoices đổi sang mẫu nhập. Còn chỗ chưa xử (rep.Problems) thì f = nil (tiêu chí 5.2).
func ConvertInvoices(in InvoiceInput) (*legacy.File, *InvoiceReport) {
	cl := in.Clean
	if cl == nil {
		cl = &Clean{}
	}
	rep := &InvoiceReport{}
	cv := &invConverter{in: in, cl: cl, rep: rep, deleted: map[string]DeletedCode{}, usedDeleted: map[string]bool{},
		unitWarn: map[[3]string]int{}}
	for _, d := range cl.Deleted {
		cv.deleted[strings.ToUpper(d.New)] = d
	}
	if in.Catalog == nil {
		rep.Warnings = append(rep.Warnings, Problem{Msg: "không có file danh mục: chưa kiểm mã hàng, đơn vị"})
	}
	codes := map[string]bool{}
	for _, v := range in.Invoices {
		codes[v.Code] = true
	}
	f := &legacy.File{}
	for _, v := range in.Invoices {
		if o, ok := cv.order(v, codes); ok {
			f.Orders = append(f.Orders, o)
		}
	}
	rep.Recreated = len(cv.usedDeleted)
	for _, k := range sortedKeys(cv.unitWarn) {
		rep.Warnings = append(rep.Warnings, Problem{Sheet: "Hoa don", Code: k[0],
			Msg: fmt.Sprintf("ĐVT %q khác đơn vị %q của mã: lấy đơn vị theo mã (%d dòng)", k[1], k[2], cv.unitWarn[k])})
	}
	f.Expenses = cv.expenses()
	f.Returns = cv.returns()
	for _, c := range cl.Costs {
		c.ProductCode = cv.mapCode(c.ProductCode)
		f.Costs = append(f.Costs, c)
	}
	rep.Expenses, rep.Costs = len(f.Expenses), len(f.Costs)
	if len(rep.Problems) > 0 {
		return nil, rep
	}
	return f, rep
}

type invConverter struct {
	in          InvoiceInput
	cl          *Clean
	rep         *InvoiceReport
	deleted     map[string]DeletedCode // mã tạo lại → mã đã xóa
	usedDeleted map[string]bool
	unitWarn    map[[3]string]int // (mã, ĐVT trong file, đơn vị của mã) → số dòng
}

func sortedKeys(m map[[3]string]int) [][3]string {
	ks := make([][3]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		if ks[i][0] != ks[j][0] {
			return ks[i][0] < ks[j][0]
		}
		return ks[i][1] < ks[j][1]
	})
	return ks
}

func (cv *invConverter) problem(sheet, code, format string, a ...any) {
	cv.rep.Problems = append(cv.rep.Problems, Problem{Sheet: sheet, Code: code, Msg: fmt.Sprintf(format, a...)})
}

// mapCode đổi mã hàng theo Doi ma hang, rồi Ma da xoa (mã như trong file, hoặc bỏ {DEL}).
func (cv *invConverter) mapCode(code string) string {
	up := catalog.NormalizeCode(code)
	bare := delRe.ReplaceAllString(up, "")
	for _, k := range []string{up, bare} {
		if n, ok := cv.cl.CodeMap[k]; ok {
			return n
		}
	}
	if up != bare { // mã đã xóa: so không kể dấu {DEL…}
		for _, d := range cv.cl.Deleted {
			if delRe.ReplaceAllString(d.Old, "") == bare {
				cv.usedDeleted[d.New] = true
				return d.New
			}
		}
	}
	return up
}

// line kiểm mã của một dòng (sau khi đổi mã) và trả ĐVT ghi vào mẫu. Trên KiotViet mỗi đơn vị có mã riêng, nên mã
// quyết định đơn vị: có danh mục thì ĐVT để trống (đơn vị theo mã); ĐVT trong file khác tên (KiotViet đổi tên đơn
// vị sau khi bán, vd "m" → "mét") chỉ ghi lưu ý. Không có danh mục: giữ ĐVT, không kiểm.
func (cv *invConverter) line(sheet, doc, code, unit string) (string, bool) {
	cat := cv.in.Catalog
	if delRe.MatchString(code) {
		cv.problem(sheet, doc, "mã hàng %s đã xóa trên KiotViet (ghi vào trang Ma da xoa hoặc Doi ma hang)", code)
		return "", false
	}
	if cat == nil {
		return unit, true
	}
	want, ok := cat.unitOf[code]
	if d, del := cv.deleted[code]; del && !ok {
		want, ok = catalog.NormalizeUnitName(d.Unit), true
	}
	if !ok {
		cv.problem(sheet, doc, "không có mã hàng %s trong danh mục (ghi vào trang Doi ma hang)", code)
		return "", false
	}
	if got := catalog.NormalizeUnitName(unit); got != "" && got != want {
		cv.unitWarn[[3]string{code, got, want}]++
	}
	return "", true
}

func (cv *invConverter) customer(code string) (string, bool) {
	if n, ok := cv.cl.Merge[code]; ok {
		return n, true
	}
	return code, false
}

func (cv *invConverter) order(v Invoice, codes map[string]bool) (legacy.Order, bool) {
	const sh = "Hoa don"
	rep := cv.rep
	o := legacy.Order{Code: v.Code, At: v.At, Seller: v.Seller, PriceList: v.PriceList, Note: v.Note, GoodsTotal: v.Goods,
		Discount: v.Discount, Charges: v.Charges, Due: v.Due}
	ok := true
	switch v.Status {
	case StatusInvoiceDone:
		rep.Done++
	case StatusInvoiceCancelled:
		rep.Cancelled++
		o.Cancelled = true
	default:
		cv.problem(sh, v.Code, "trạng thái %q (chỉ nhận Hoàn thành, Đã hủy)", v.Status)
		ok = false
	}
	if strings.HasPrefix(v.Code, "HDO") {
		rep.Offline++
	}
	if m := editRe.FindStringSubmatch(v.Code); m != nil {
		rep.Edited++
		o.EditedFrom = m[1]
		if n, _ := strconv.Atoi(m[2]); n > 1 {
			if prev := fmt.Sprintf("%s.%02d", m[1], n-1); codes[prev] {
				o.EditedFrom = prev
			}
		}
	}
	// Khách: đã xóa, gộp, đơn khách lẻ còn nợ / trả dư.
	cust := v.Customer
	switch {
	case delRe.MatchString(cust) && o.Cancelled:
		cust = ""
	case delRe.MatchString(cust):
		cv.problem(sh, v.Code, "khách đã xóa trên KiotViet (%s) ở đơn hoàn thành", cust)
		ok = false
	}
	balance := false
	if cust == "" && !o.Cancelled && v.Due != v.Paid {
		what := "còn nợ " + money.Format(v.Due-v.Paid)
		if v.Paid > v.Due {
			what = "trả dư " + money.Format(v.Paid-v.Due)
		}
		sp, has := cv.cl.Special[v.Code]
		switch {
		case !has:
			cv.problem(sh, v.Code, "đơn khách lẻ %s: ghi cách xử ở trang Don dac biet", what)
			ok = false
		case sp.Balance:
			balance = true
			if o.Note = strings.TrimRight(o.Note, ". "); o.Note != "" {
				o.Note += ". "
			}
			o.Note += "KiotViet ghi " + what + ", cân về 0 khi chuyển dữ liệu"
			rep.Special++
		case !sp.Keep:
			cust = sp.Customer
			rep.Special++
		default:
			rep.Special++
		}
	} else if _, has := cv.cl.Special[v.Code]; has {
		rep.Warnings = append(rep.Warnings, Problem{Sheet: SheetSpecial, Code: v.Code, Msg: "không phải đơn khách lẻ còn nợ / trả dư: bỏ qua cách xử"})
	}
	if c, merged := cv.customer(cust); merged {
		cust = c
		rep.Merged++
	}
	o.CustomerCode = cust
	// Đã trả: chuyển khoản theo cột, còn lại tiền mặt.
	o.Transfer, o.Cash = v.Transfer, v.Paid-v.Transfer
	if o.Cash < 0 {
		rep.Warnings = append(rep.Warnings, Problem{Sheet: sh, Code: v.Code, Msg: fmt.Sprintf("chuyển khoản %s lớn hơn khách đã trả %s: ghi cả là chuyển khoản",
			money.Format(v.Transfer), money.Format(v.Paid))})
		o.Transfer, o.Cash = v.Paid, 0
	}
	if balance {
		// Còn nợ: phần thiếu vào tiền mặt. Trả dư: bớt tiền mặt trước, chuyển khoản sau. Tiền cũ không vào sổ quỹ.
		o.Cash += v.Due - v.Paid
		if o.Cash < 0 {
			o.Transfer += o.Cash
			o.Cash = 0
		}
	}
	var sum int64
	for _, l := range v.Lines {
		code := cv.mapCode(l.Product)
		if code != strings.ToUpper(strings.TrimSpace(l.Product)) {
			rep.CodesChanged++
		}
		unit, lok := cv.line(sh, v.Code, code, l.Unit)
		ok = ok && lok
		o.Lines = append(o.Lines, legacy.Line{ProductCode: code, Unit: unit, Qty: l.Qty, UnitPrice: l.Price, Discount: l.Discount,
			Amount: l.Amount, Note: l.Note})
		sum += l.Amount
	}
	if sum != v.Goods {
		cv.problem(sh, v.Code, "tổng tiền hàng %s khác tổng thành tiền %s", money.Format(v.Goods), money.Format(sum))
		ok = false
	}
	return o, ok
}

// expenses: phiếu chi (giá trị âm, có mã) của các file sổ quỹ; cùng mã ở hai file chỉ lấy một.
func (cv *invConverter) expenses() []legacy.Expense {
	seen := map[string]int64{}
	var out []legacy.Expense
	for _, c := range cv.in.Cash {
		if c.Code == "" || c.Value >= 0 {
			continue
		}
		if v, dup := seen[c.Code]; dup {
			if v != c.Value {
				cv.problem("Phieu chi", c.Code, "hai file sổ quỹ ghi khác số tiền")
			}
			continue
		}
		seen[c.Code] = c.Value
		cat := strings.TrimSpace(strings.TrimPrefix(c.Kind, "Phiếu chi"))
		if cat == "" {
			cat = "Khác"
		}
		out = append(out, legacy.Expense{Code: c.Code, At: c.At, Category: cat, Amount: -c.Value, Note: c.Who})
	}
	return out
}

// returns: mỗi dòng trả hàng; tiền trả khách của dòng = số lượng × (giá bán − giảm giá).
func (cv *invConverter) returns() []legacy.Return {
	docs := map[string]bool{}
	var out []legacy.Return
	for _, r := range cv.in.Returns {
		docs[r.Code] = true
		code := cv.mapCode(r.Product)
		unit, _ := cv.line("Tra hang", r.Code, code, r.Unit)
		cust, _ := cv.customer(r.Customer)
		amount := money.Round(new(big.Rat).Mul(r.Qty, new(big.Rat).SetInt64(r.Price-r.Discount)))
		out = append(out, legacy.Return{Code: r.Code, At: r.At, CustomerCode: cust, ProductCode: code, Unit: unit, Qty: r.Qty, Amount: amount})
	}
	cv.rep.Returns = len(docs)
	return out
}

// --- đọc file ---

// sheetRows đọc trang đầu (hoặc trang name) ra bảng tên cột → chữ; thiếu cột bắt buộc là lỗi.
type table struct {
	col  map[string]int
	rows [][]string
}

func (t *table) get(r []string, c string) string {
	if j, ok := t.col[c]; ok && j < len(r) {
		return strings.TrimSpace(r[j])
	}
	return ""
}

func readTable(x *excelize.File, name, what string, need []string) (*table, error) {
	rows, err := x.GetRows(name, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("đọc trang %s: %w", name, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("trang %s trống, không phải %s", name, what)
	}
	t := &table{col: map[string]int{}, rows: rows[1:]}
	for i, h := range rows[0] {
		t.col[strings.TrimSpace(h)] = i
	}
	var missing []string
	for _, c := range need {
		if _, ok := t.col[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("không phải %s: thiếu cột %s", what, strings.Join(missing, ", "))
	}
	return t, nil
}

func openFirst(r io.Reader, what string, need []string) (*table, error) {
	x, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 400 << 20, UnzipXMLSizeLimit: 128 << 20})
	if err != nil {
		return nil, fmt.Errorf("không đọc được file Excel: %w", err)
	}
	defer x.Close()
	sheets := x.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("file không có trang nào")
	}
	return readTable(x, sheets[0], what, need)
}

func blank(r []string) bool {
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// parseTime nhận chữ dd/mm/yyyy hh:mm[:ss] hoặc số ngày Excel; giờ Việt Nam, làm tròn tới giây.
func parseTime(s string) (time.Time, error) {
	for _, layout := range []string{"02/01/2006 15:04:05", "02/01/2006 15:04", "2006-01-02 15:04:05", "02/01/2006"} {
		if t, err := time.ParseInLocation(layout, s, legacy.VN); err == nil {
			return t, nil
		}
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 1 {
		t, err := excelize.ExcelDateToTime(f, false)
		if err == nil {
			t = t.Add(500 * time.Millisecond).Truncate(time.Second)
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, legacy.VN), nil
		}
	}
	return time.Time{}, fmt.Errorf("thời gian %q không đọc được", s)
}

// parseMoney: số đồng nguyên (ô trống = 0).
func parseMoney(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	if v, ok := parseDebt(s); ok {
		return v, nil
	}
	return 0, fmt.Errorf("số tiền %q không phải số đồng nguyên", s)
}

// parseQty: số lượng > 0, làm tròn 3 chữ số lẻ.
func parseQty(s string) (*big.Rat, error) {
	r, ok := new(big.Rat).SetString(strings.ReplaceAll(s, ",", "."))
	if !ok || r.Sign() <= 0 {
		return nil, fmt.Errorf("số lượng %q phải là số lớn hơn 0", s)
	}
	return units.RoundQty(r), nil
}

type rowReader struct {
	t   *table
	row []string
	err error
}

func (rr *rowReader) money(c string) int64 {
	v, err := parseMoney(rr.t.get(rr.row, c))
	if err != nil && rr.err == nil {
		rr.err = fmt.Errorf("cột %s: %w", c, err)
	}
	return v
}

// moneyRounded: đơn giá, giảm trên một đơn vị có thể lẻ (giảm theo %): làm tròn tới đồng; chỉ để xem, thành tiền
// lấy đúng theo file.
func (rr *rowReader) moneyRounded(c string) int64 {
	s := rr.t.get(rr.row, c)
	if s == "" {
		return 0
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() < 0 {
		if rr.err == nil {
			rr.err = fmt.Errorf("cột %s: số tiền %q không đọc được", c, s)
		}
		return 0
	}
	return money.Round(r)
}

func (rr *rowReader) qty(c string) *big.Rat {
	v, err := parseQty(rr.t.get(rr.row, c))
	if err != nil && rr.err == nil {
		rr.err = fmt.Errorf("cột %s: %w", c, err)
	}
	return v
}

func (rr *rowReader) time(c string) time.Time {
	v, err := parseTime(rr.t.get(rr.row, c))
	if err != nil && rr.err == nil {
		rr.err = fmt.Errorf("cột %s: %w", c, err)
	}
	return v
}

var invoiceColumns = []string{"Mã hóa đơn", "Thời gian", "Mã khách hàng", "Tổng tiền hàng", "Giảm giá hóa đơn", "Thu khác",
	"Khách cần trả", "Khách đã trả", "Chuyển khoản", "Trạng thái", "Mã hàng", "ĐVT", "Số lượng", "Đơn giá", "Giảm giá", "Thành tiền"}

// ReadInvoices đọc file "Danh sách chi tiết hóa đơn" KiotViet (mỗi dòng một dòng hàng), gộp theo mã hóa đơn.
func ReadInvoices(r io.Reader) ([]Invoice, error) {
	t, err := openFirst(r, "file chi tiết hóa đơn KiotViet", invoiceColumns)
	if err != nil {
		return nil, err
	}
	var out []Invoice
	at := map[string]int{}
	for i, row := range t.rows {
		if blank(row) {
			continue
		}
		rr := &rowReader{t: t, row: row}
		code := t.get(row, "Mã hóa đơn")
		if code == "" {
			return nil, fmt.Errorf("dòng %d: thiếu mã hóa đơn", i+2)
		}
		l := InvoiceLine{Row: i + 2, Product: t.get(row, "Mã hàng"), Unit: t.get(row, "ĐVT"), Note: t.get(row, "Ghi chú hàng hóa"),
			Qty: rr.qty("Số lượng"), Price: rr.moneyRounded("Đơn giá"), Discount: rr.moneyRounded("Giảm giá"), Amount: rr.money("Thành tiền")}
		j, seen := at[code]
		if !seen {
			v := Invoice{Row: i + 2, Code: code, At: rr.time("Thời gian"), Status: t.get(row, "Trạng thái"),
				Customer: t.get(row, "Mã khách hàng"), Seller: t.get(row, "Người bán"), PriceList: t.get(row, "Bảng giá"),
				Note: t.get(row, "Ghi chú"), Goods: rr.money("Tổng tiền hàng"), Discount: rr.money("Giảm giá hóa đơn"),
				Charges: rr.money("Thu khác"), Due: rr.money("Khách cần trả"), Paid: rr.money("Khách đã trả"),
				Transfer: rr.money("Chuyển khoản") + rr.money("Thẻ") + rr.money("Ví")}
			j = len(out)
			at[code] = j
			out = append(out, v)
		}
		if rr.err != nil {
			return nil, fmt.Errorf("dòng %d: %w", i+2, rr.err)
		}
		out[j].Lines = append(out[j].Lines, l)
	}
	return out, nil
}

var cashColumns = []string{"Mã phiếu", "Thời gian", "Loại thu chi", "Giá trị"}

// ReadCashBook đọc file sổ quỹ KiotViet. Dòng không mã (dòng tổng) đọc mà không cần thời gian.
func ReadCashBook(r io.Reader) ([]CashRow, error) {
	t, err := openFirst(r, "file sổ quỹ KiotViet", cashColumns)
	if err != nil {
		return nil, err
	}
	var out []CashRow
	for i, row := range t.rows {
		if blank(row) {
			continue
		}
		rr := &rowReader{t: t, row: row}
		c := CashRow{Row: i + 2, Code: t.get(row, "Mã phiếu"), Kind: t.get(row, "Loại thu chi"), Who: t.get(row, "Người nộp/nhận"),
			Value: rr.money("Giá trị")}
		if c.Code != "" {
			c.At = rr.time("Thời gian")
		}
		if rr.err != nil {
			return nil, fmt.Errorf("dòng %d: %w", i+2, rr.err)
		}
		out = append(out, c)
	}
	return out, nil
}

var returnColumns = []string{"Mã trả hàng", "Thời gian", "Mã khách hàng", "Mã hàng", "ĐVT", "Số lượng", "Giá bán", "Giảm giá"}

// ReadReturns đọc file "Danh sách chi tiết trả hàng" KiotViet.
func ReadReturns(r io.Reader) ([]ReturnRow, error) {
	t, err := openFirst(r, "file chi tiết trả hàng KiotViet", returnColumns)
	if err != nil {
		return nil, err
	}
	var out []ReturnRow
	for i, row := range t.rows {
		if blank(row) {
			continue
		}
		rr := &rowReader{t: t, row: row}
		x := ReturnRow{Row: i + 2, Code: t.get(row, "Mã trả hàng"), At: rr.time("Thời gian"), Customer: t.get(row, "Mã khách hàng"),
			Product: t.get(row, "Mã hàng"), Unit: t.get(row, "ĐVT"), Qty: rr.qty("Số lượng"), Price: rr.moneyRounded("Giá bán"),
			Discount: rr.moneyRounded("Giảm giá")}
		if rr.err != nil {
			return nil, fmt.Errorf("dòng %d: %w", i+2, rr.err)
		}
		out = append(out, x)
	}
	return out, nil
}

// ReadClean đọc file làm sạch. Trang nào không có thì coi như trống; có trang thì phải đủ cột.
func ReadClean(r io.Reader) (*Clean, error) {
	x, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("không đọc được file làm sạch: %w", err)
	}
	defer x.Close()
	cl := &Clean{CodeMap: map[string]string{}, Merge: map[string]string{}, Special: map[string]Special{}}
	has := map[string]bool{}
	for _, s := range x.GetSheetList() {
		has[s] = true
	}
	read := func(name string, need []string, each func(t *table, row []string, line int) error) error {
		if !has[name] {
			return nil
		}
		t, err := readTable(x, name, "trang "+name+" của file làm sạch", need)
		if err != nil {
			return err
		}
		for i, row := range t.rows {
			if blank(row) {
				continue
			}
			if err := each(t, row, i+2); err != nil {
				return fmt.Errorf("%s dòng %d: %w", name, i+2, err)
			}
		}
		return nil
	}
	if err := read(SheetCodeMap, []string{"Mã KiotViet", "Mã mới"}, func(t *table, row []string, _ int) error {
		old, nw := strings.ToUpper(t.get(row, "Mã KiotViet")), strings.ToUpper(t.get(row, "Mã mới"))
		if old == "" || nw == "" {
			return fmt.Errorf("thiếu mã")
		}
		cl.CodeMap[old] = nw
		return nil
	}); err != nil {
		return nil, err
	}
	if err := read(SheetMerge, []string{"Mã khách", "Gộp vào"}, func(t *table, row []string, _ int) error {
		from, to := strings.ToUpper(t.get(row, "Mã khách")), strings.ToUpper(t.get(row, "Gộp vào"))
		if from != "" && to != "" && to != "GIỮ" && to != from {
			cl.Merge[from] = to
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := read(SheetSpecial, []string{"Mã hóa đơn", "Cách xử", "Mã khách"}, func(t *table, row []string, _ int) error {
		code, how, cust := t.get(row, "Mã hóa đơn"), strings.ToUpper(t.get(row, "Cách xử")), strings.ToUpper(t.get(row, "Mã khách"))
		switch {
		case how == "GIỮ":
			cl.Special[code] = Special{Keep: true}
		case how == "CÂN":
			cl.Special[code] = Special{Balance: true}
		case how == "GÁN" && cust != "":
			cl.Special[code] = Special{Customer: cust}
		case how == "GÁN":
			return fmt.Errorf("GÁN mà chưa có mã khách")
		default:
			return fmt.Errorf("cách xử %q (chỉ nhận GÁN, GIỮ, CÂN)", how)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := read(SheetDeleted, []string{"Mã KiotViet", "Mã tạo lại", "Tên", "ĐVT", "Nhóm"}, func(t *table, row []string, _ int) error {
		d := DeletedCode{Old: strings.ToUpper(t.get(row, "Mã KiotViet")), New: strings.ToUpper(t.get(row, "Mã tạo lại")),
			Name: t.get(row, "Tên"), Unit: t.get(row, "ĐVT"), Group: t.get(row, "Nhóm")}
		if d.Old == "" || d.New == "" || d.Name == "" || d.Unit == "" {
			return fmt.Errorf("thiếu mã, tên hoặc ĐVT")
		}
		cl.Deleted = append(cl.Deleted, d)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := read(legacy.SheetCosts, []string{"Mã hàng", "Giá vốn"}, func(t *table, row []string, line int) error {
		v, err := parseMoney(t.get(row, "Giá vốn"))
		if err != nil || v <= 0 {
			return fmt.Errorf("giá vốn phải là số đồng lớn hơn 0")
		}
		cl.Costs = append(cl.Costs, legacy.Cost{Row: line, ProductCode: strings.ToUpper(t.get(row, "Mã hàng")), Cost: v})
		return nil
	}); err != nil {
		return nil, err
	}
	return cl, nil
}

// --- báo cáo ---

// WriteInvoiceReport ghi báo cáo: Tom tat (số liệu), Can xu (chỗ chưa xử), Luu y. Chỉ có mã, không tên, số, ghi chú.
func WriteInvoiceReport(w io.Writer, rep *InvoiceReport) error {
	x := excelize.NewFile()
	defer x.Close()
	set := func(sheet string, rows [][]any) error {
		for i, r := range rows {
			cell, _ := excelize.CoordinatesToCellName(1, i+1)
			if err := x.SetSheetRow(sheet, cell, &r); err != nil {
				return err
			}
		}
		return nil
	}
	if err := x.SetSheetName("Sheet1", "Tom tat"); err != nil {
		return err
	}
	summary := [][]any{{"Phần", "Số lượng"},
		{"Hóa đơn Hoàn thành", rep.Done}, {"Hóa đơn Đã hủy", rep.Cancelled}, {"Hóa đơn sửa (.NN)", rep.Edited},
		{"Hóa đơn HDO (bán khi mất mạng)", rep.Offline}, {"Khách gộp (hóa đơn đổi khách)", rep.Merged},
		{"Dòng hàng đổi mã", rep.CodesChanged}, {"Mã đã xóa tạo lại", rep.Recreated},
		{"Đơn khách lẻ còn nợ / trả dư đã có cách xử", rep.Special}, {"Phiếu chi", rep.Expenses}, {"Phiếu trả hàng", rep.Returns},
		{"Giá vốn đầu kỳ", rep.Costs}, {"Chỗ chưa xử (còn thì không ra mẫu nhập)", len(rep.Problems)}, {"Lưu ý", len(rep.Warnings)}}
	if err := set("Tom tat", summary); err != nil {
		return err
	}
	for _, s := range []struct {
		name string
		ps   []Problem
	}{{"Can xu", rep.Problems}, {"Luu y", rep.Warnings}} {
		if _, err := x.NewSheet(s.name); err != nil {
			return err
		}
		ps := append([]Problem(nil), s.ps...)
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].Code < ps[j].Code })
		rows := [][]any{{"Trang", "Mã", "Lý do"}}
		for _, p := range ps {
			rows = append(rows, []any{p.Sheet, p.Code, p.Msg})
		}
		if err := set(s.name, rows); err != nil {
			return err
		}
	}
	return x.Write(w)
}

// DeletedCatalog là mẫu nhập danh mục cho các mã đã xóa tạo lại (T4): ngừng bán, tên, đơn vị cơ bản, nhóm.
func DeletedCatalog(cl *Clean) *catalogfile.File {
	f := &catalogfile.File{}
	for _, d := range cl.Deleted {
		f.Products = append(f.Products, catalogfile.ProductRow{Code: d.New, Name: d.Name, CategoryPath: d.Group,
			BaseUnit: strings.ToLower(d.Unit), Active: false})
	}
	return f
}
