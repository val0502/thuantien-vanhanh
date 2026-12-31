package sales

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/textnorm"
)

// Trang Đơn hàng (tiêu chí 9.3–9.12, bản vẽ 7): tìm, lọc hóa đơn, nháp, phiếu đổi trả; dòng tổng. Các điều kiện
// là AND; ô trống, mục không chọn thì bỏ qua. Ngày giờ theo giờ Việt Nam.

// Loại chứng từ (DocQuery.Kind, DocRow.Kind).
const (
	KindSale   = "sale"
	KindDraft  = "draft"
	KindReturn = "return"
	KindAll    = "all"
)

// Mốc thời gian (DocQuery.Time). Tuần bắt đầu thứ Hai.
const (
	TimeToday     = "today"
	TimeYesterday = "yday"
	TimeWeek      = "week"
	TimeLastWeek  = "lweek"
	Time7Days     = "7d"
	TimeMonth     = "month"
	TimeLastMonth = "lmonth"
	Time30Days    = "30d"
	TimeYear      = "year"
	TimeAny       = "any"
	TimeRange     = "range" // From, To (cả hai ngày)
)

// Thanh toán, cách trả, trạng thái (chọn nhiều; trong một mục là OR).
const (
	PayDebt        = "debt"     // còn nợ > 0
	PayPaid        = "paid"     // không còn nợ
	MethodMixed    = "mixed"    // cash, transfer: MethodCash, MethodTransfer (payment.go)
	StatusReturned = "returned" // có phiếu đổi trả
)

// DocQuery là bộ lọc trang Đơn hàng. Status trống = không lọc trạng thái; trạng thái chỉ áp cho hóa đơn
// (phiếu đổi trả tính như hoàn thành, nháp bỏ qua). Thanh toán, cách trả có chọn thì chỉ còn hóa đơn. Mã
// đơn có chữ thì bỏ qua Time và không còn nháp.
type DocQuery struct {
	Kind     string
	Time     string
	From, To time.Time
	Code     string // 12, bh12, 000012 (hóa đơn); tr12 (phiếu đổi trả)
	Item     string // mã, tên hàng: mọi chữ khớp trên cùng một hàng
	Note     string // ghi chú đơn (phiếu đổi trả: lý do; nháp: ghi chú)
	// Cust: khách trên bản chép của hóa đơn (mã, tên không dấu, số điện thoại); có thì chỉ còn hóa đơn (003 tiêu chí 4.6).
	Cust   string
	Seller string // tên đăng nhập người bán (nháp: người lập; phiếu: người lập phiếu)
	Pay    []string
	Method []string
	Status []string
	// Backdated: chỉ hóa đơn lùi ngày (ngày bán khác ngày nhập, 003 tiêu chí 9.6).
	Backdated bool
	// Lọc giao (specs/004-giao-hang câu chuyện 5, 9), chỉ hóa đơn. Ship: "yes" (Có giao: Xe nhà, Xe ngoài),
	// "later" (Khách hẹn lấy), "no" (Không giao: khách lấy ngay). Steps: bước của chuyến (waiting, prepared,
	// on_road, delivered: Đã giao của chuyến giao), "picked" (Khách đã lấy) hoặc "unsigned" (Đã giao, chưa nhận
	// liên ký). Vehicle, Courier: id xe, người đi giao (lái hay phụ); 0 = không lọc.
	Ship     []string
	Steps    []string
	Vehicle  int64
	Courier  int64
	Page     int // từ 1
	PageSize int
}

// DefaultDocQuery là bộ lọc khi mở trang (tiêu chí 9.3, 9.5): hóa đơn chưa hủy trong tháng này.
func DefaultDocQuery() DocQuery {
	return DocQuery{Kind: KindSale, Time: TimeMonth, Status: []string{StatusCompleted}}
}

// DocRow là một dòng của trang Đơn hàng.
type DocRow struct {
	Kind      string
	ID        int64
	Code      string // nháp: trống
	At        time.Time
	Seller    string
	Items     []string // tên các hàng, theo thứ tự dòng
	AmountDue int64    // phiếu đổi trả: khách trả thêm; nháp: tạm tính
	Paid      int64
	Debt      int64
	Cancelled bool
	HasReturn bool
	OrderCode string // phiếu đổi trả: mã hóa đơn gốc
	OrderID   int64  // phiếu đổi trả: hóa đơn gốc
	// CustomerCode, CustomerName: khách trên bản chép của hóa đơn; trống = khách lẻ (nháp, phiếu: trống).
	CustomerCode, CustomerName string
	CarrierFee                 *int64 // Xe thu của chuyến Xe ngoài (004 tiêu chí 3.5, nội bộ); nil = không có
}

// DocList là một trang kết quả và dòng tổng của mọi dòng khớp (tiền chỉ cộng hóa đơn chưa hủy).
type DocList struct {
	Rows                  []DocRow
	Count                 int
	AmountDue, Paid, Debt int64
}

// legacyCodeRe: mã hóa đơn cũ KiotViet gõ ở ô Mã (HD + số, đuôi .NN; HDO + số, có thể "_" + số).
var legacyCodeRe = regexp.MustCompile(`^(HDO|HD)(\d{1,}(?:_\d+)?)(\.\d{2})?$`)

// SearchDocs tìm theo q lúc now (tiêu chí 9.3–9.11), mới nhất trước, chia trang.
func SearchDocs(ctx context.Context, c db.Conn, q DocQuery, now time.Time) (*DocList, error) {
	if err := checkDocQuery(&q); err != nil {
		return nil, err
	}
	codePrefix, codeFull := "", ""
	if s := strings.TrimSpace(q.Code); s != "" && legacyCodeRe.MatchString(strings.ToUpper(strings.ReplaceAll(s, " ", ""))) {
		// Mã hóa đơn cũ KiotViet (011): hd12, HD000012.01, HDO…
		m := legacyCodeRe.FindStringSubmatch(strings.ToUpper(strings.ReplaceAll(s, " ", "")))
		codePrefix = "HD"
		if m[1] == "HDO" {
			codeFull = m[1] + m[2] + m[3]
		} else if !strings.Contains(m[2], "_") {
			n, _ := strconv.Atoi(m[2])
			codeFull = fmt.Sprintf("HD%06d%s", n, m[3])
		} else {
			codeFull = "HD" + m[2] + m[3] // HD…_… không phải mã KiotViet: tìm đúng chữ, không ra gì
		}
		q.Status = nil
	} else if s != "" {
		m := docCodeRe.FindStringSubmatch(strings.ToUpper(strings.ReplaceAll(s, " ", "")))
		if m == nil {
			return nil, inputErr("Mã đơn chỉ nhận số, có thể kèm bh/tr ở đầu")
		}
		n, _ := strconv.Atoi(m[2])
		codePrefix = m[1]
		if codePrefix == "" {
			codePrefix = "BH"
		}
		codeFull = fmt.Sprintf("%s%06d", codePrefix, n)
		q.Status = nil // mã là duy nhất: bỏ qua Trạng thái, Loại (tiêu chí 9.4); tiền tố chọn loại
	}
	var from, to time.Time
	if codeFull == "" {
		var err error
		if from, to, err = timeBounds(q, now); err != nil {
			return nil, err
		}
	}
	size := q.PageSize
	if size <= 0 {
		size = DefaultPageSize
	}
	page := max(q.Page, 1)
	limit := page * size // mỗi nguồn lấy đủ tới hết trang này rồi trộn

	onlySales := len(q.Pay) > 0 || len(q.Method) > 0 || q.Backdated || strings.TrimSpace(q.Cust) != "" ||
		len(q.Ship) > 0 || len(q.Steps) > 0 || q.Vehicle != 0 || q.Courier != 0
	wantSales := q.Kind == KindSale || q.Kind == KindAll
	wantReturns := (q.Kind == KindReturn || q.Kind == KindAll) && !onlySales &&
		(len(q.Status) == 0 || has(q.Status, StatusCompleted) || has(q.Status, StatusReturned))
	// Nháp không có trạng thái: chỉ hiện khi không lọc trạng thái hoặc có Hoàn thành (tiêu chí 9.5).
	wantDrafts := (q.Kind == KindDraft || q.Kind == KindAll) && !onlySales &&
		(len(q.Status) == 0 || has(q.Status, StatusCompleted))
	if codeFull != "" {
		wantSales, wantDrafts = codePrefix == "BH" || codePrefix == "HD", false
		wantReturns = codePrefix == "TR" && !onlySales
	}

	l := &DocList{}
	var rows []DocRow
	if wantSales {
		sr, err := searchSales(ctx, c, q, codeFull, from, to, l, size, page, !wantReturns && !wantDrafts)
		if err != nil {
			return nil, err
		}
		rows = append(rows, sr...)
	}
	if wantReturns {
		rr, n, err := searchReturns(ctx, c, q, codeFull, from, to, limit)
		if err != nil {
			return nil, err
		}
		l.Count += n
		rows = append(rows, rr...)
	}
	if wantDrafts {
		dr, err := searchDrafts(ctx, c, q, from, to, now)
		if err != nil {
			return nil, err
		}
		l.Count += len(dr)
		rows = append(rows, dr...)
	}
	if wantSales && !wantReturns && !wantDrafts {
		l.Rows = rows // đã chia trang trong câu truy vấn
		return l, nil
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].At.After(rows[j].At) })
	start := (page - 1) * size
	if start > len(rows) {
		start = len(rows)
	}
	l.Rows = rows[start:min(start+size, len(rows))]
	return l, nil
}

func has(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func checkDocQuery(q *DocQuery) error {
	if q.Kind == "" {
		q.Kind = KindSale
	}
	if q.Time == "" {
		q.Time = TimeAny
	}
	switch q.Kind {
	case KindSale, KindDraft, KindReturn, KindAll:
	default:
		return inputErr("Loại %q không có", q.Kind)
	}
	check := func(what string, vals []string, ok ...string) error {
		for _, v := range vals {
			if !has(ok, v) {
				return inputErr("%s %q không có", what, v)
			}
		}
		return nil
	}
	if err := check("Thanh toán", q.Pay, PayDebt, PayPaid); err != nil {
		return err
	}
	if err := check("Cách trả", q.Method, MethodCash, MethodTransfer, MethodMixed); err != nil {
		return err
	}
	if err := check("Giao hàng", q.Ship, "yes", "later", "no"); err != nil {
		return err
	}
	if err := check("Bước giao", q.Steps, "waiting", "prepared", "on_road", "delivered", "picked", "unsigned"); err != nil {
		return err
	}
	return check("Trạng thái", q.Status, StatusCompleted, StatusCancelled, StatusReturned)
}

// timeBounds trả [from, to) theo mốc q.Time lúc now, giờ Việt Nam; TimeAny: hai mốc rỗng.
func timeBounds(q DocQuery, now time.Time) (time.Time, time.Time, error) {
	day := func(t time.Time) time.Time {
		t = t.In(vnZone)
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, vnZone)
	}
	today := day(now)
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, vnZone)
	switch q.Time {
	case TimeToday:
		return today, today.AddDate(0, 0, 1), nil
	case TimeYesterday:
		return today.AddDate(0, 0, -1), today, nil
	case TimeWeek:
		return monday, monday.AddDate(0, 0, 7), nil
	case TimeLastWeek:
		return monday.AddDate(0, 0, -7), monday, nil
	case Time7Days:
		return today.AddDate(0, 0, -6), today.AddDate(0, 0, 1), nil
	case TimeMonth:
		return month, month.AddDate(0, 1, 0), nil
	case TimeLastMonth:
		return month.AddDate(0, -1, 0), month, nil
	case Time30Days:
		return today.AddDate(0, 0, -29), today.AddDate(0, 0, 1), nil
	case TimeYear:
		y := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, vnZone)
		return y, y.AddDate(1, 0, 0), nil
	case TimeAny:
		return time.Time{}, time.Time{}, nil
	case TimeRange:
		if q.From.IsZero() || q.To.IsZero() {
			return time.Time{}, time.Time{}, inputErr("Chọn đủ từ ngày, đến ngày")
		}
		f, t := day(q.From), day(q.To)
		if f.After(t) {
			return time.Time{}, time.Time{}, inputErr("Từ ngày phải trước đến ngày")
		}
		return f, t.AddDate(0, 0, 1), nil
	}
	return time.Time{}, time.Time{}, inputErr("Mốc thời gian %q không có", q.Time)
}

// sqlb gom điều kiện WHERE và tham số.
type sqlb struct {
	where []string
	args  []any
}

func (b *sqlb) arg(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}

func (b *sqlb) add(cond string) { b.where = append(b.where, cond) }

func (b *sqlb) sql() string {
	if len(b.where) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(b.where, " AND ")
}

// likeWords là điều kiện "expr chứa mọi chữ của s" (không dấu; % _ \ là chữ thường).
func (b *sqlb) likeWords(expr, s string) string {
	var parts []string
	for _, w := range textnorm.Words(s) {
		w = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(w)
		parts = append(parts, "vn_fold("+expr+") LIKE '%' || "+b.arg(w)+" || '%' ESCAPE '\\'")
	}
	if len(parts) == 0 {
		return "true"
	}
	return strings.Join(parts, " AND ")
}

// custMatch: khách trên bản chép của đơn o khớp c: mọi chữ có trong mã, tên, số điện thoại (không dấu); hoặc c
// là số (bỏ khoảng trắng, chấm, gạch) có trong số điện thoại chỉ còn chữ số.
func (b *sqlb) custMatch(c string) string {
	cond := "(o.customer_code IS NOT NULL AND " + b.likeWords(`o.customer_code || ' ' || o.customer_name || ' ' || o.customer_phone`, c) + ")"
	digits := strings.NewReplacer(" ", "", ".", "", "-", "").Replace(c)
	if len(digits) >= 3 && strings.Trim(digits, "0123456789") == "" {
		cond = "(" + cond + " OR regexp_replace(o.customer_phone, '\\D', '', 'g') LIKE '%' || " + b.arg(digits) + " || '%')"
	}
	return cond
}

// shipConds thêm điều kiện lọc giao của q (004 câu chuyện 5) cho hóa đơn o. Lọc theo người: chỉ chuyến Đã giao,
// lúc giao xong trong [from, to) (anh Dũng 25/12/2026; from zero = mọi lúc).
func (b *sqlb) shipConds(q DocQuery, from, to time.Time) {
	var or []string
	for _, v := range q.Ship {
		or = append(or, map[string]string{"yes": "EXISTS (SELECT 1 FROM deliveries g WHERE g.order_id = o.id AND g.method <> 'pickup')",
			"later": "EXISTS (SELECT 1 FROM deliveries g WHERE g.order_id = o.id AND g.method = 'pickup')",
			"no":    "NOT EXISTS (SELECT 1 FROM deliveries g WHERE g.order_id = o.id)"}[v])
	}
	if len(or) > 0 {
		b.add("(" + strings.Join(or, " OR ") + ")")
	}
	or = nil
	for _, v := range q.Steps {
		pickup := "EXISTS (SELECT 1 FROM deliveries g WHERE g.order_id = t.order_id AND g.method = 'pickup')"
		switch v {
		case "unsigned":
			or = append(or, "(t.step = 'delivered' AND t.signed_at IS NULL AND NOT "+pickup+")")
		case "picked":
			or = append(or, "(t.step = 'delivered' AND "+pickup+")")
		case "delivered":
			or = append(or, "(t.step = 'delivered' AND NOT "+pickup+")")
		default:
			or = append(or, "t.step = "+b.arg(v))
		}
	}
	trip := func(cond string) {
		b.add("EXISTS (SELECT 1 FROM delivery_trips t WHERE t.order_id = o.id AND " + cond + ")")
	}
	if len(or) > 0 {
		trip("(" + strings.Join(or, " OR ") + ")")
	}
	if q.Vehicle != 0 {
		trip("t.vehicle_id = " + b.arg(q.Vehicle))
	}
	if q.Courier != 0 {
		a := b.arg(q.Courier)
		cond := "t.step = 'delivered' AND (t.driver_id = " + a + " OR EXISTS (SELECT 1 FROM trip_helpers h WHERE h.trip_id = t.id AND h.courier_id = " + a + "))"
		if !from.IsZero() {
			cond += " AND t.delivered_at >= " + b.arg(from) + " AND t.delivered_at < " + b.arg(to)
		}
		trip("(" + cond + ")")
	}
}

func (b *sqlb) timeIn(col string, from, to time.Time) {
	if !from.IsZero() {
		b.add(col + " >= " + b.arg(from))
		b.add(col + " < " + b.arg(to))
	}
}

const lineText = `l.product_code || ' ' || l.product_name`

func searchSales(ctx context.Context, c db.Conn, q DocQuery, code string, from, to time.Time, l *DocList, size, page int, paged bool) ([]DocRow, error) {
	b := &sqlb{}
	if q.Courier == 0 { // lọc theo người: khoảng ngày là lúc giao xong (shipConds, 5.3)
		b.timeIn("o.created_at", from, to)
	}
	if code != "" {
		b.add("o.code = " + b.arg(code))
	}
	if s := strings.TrimSpace(q.Seller); s != "" {
		b.add("u.username = " + b.arg(s))
	}
	if q.Backdated {
		b.add("o.entered_at IS NOT NULL")
	}
	if c := strings.TrimSpace(q.Cust); c != "" {
		b.add(b.custMatch(c))
	}
	b.shipConds(q, from, to)
	var or []string
	for _, p := range q.Pay {
		or = append(or, map[string]string{PayDebt: "b.debt > 0", PayPaid: "b.debt <= 0"}[p])
	}
	if len(or) > 0 {
		b.add("(" + strings.Join(or, " OR ") + ")")
	}
	or = nil
	for _, m := range q.Method {
		or = append(or, map[string]string{
			MethodCash:     "(o.paid_cash > 0 AND o.paid_transfer = 0)",
			MethodTransfer: "(o.paid_transfer > 0 AND o.paid_cash = 0)",
			MethodMixed:    "(o.paid_cash > 0 AND o.paid_transfer > 0)",
		}[m])
	}
	if len(or) > 0 {
		b.add("(" + strings.Join(or, " OR ") + ")")
	}
	or = nil
	for _, s := range q.Status {
		or = append(or, map[string]string{
			StatusCompleted: "o.status = 'completed'",
			StatusCancelled: "o.status = 'cancelled'",
			StatusReturned:  "EXISTS (SELECT 1 FROM sale_returns r WHERE r.order_id = o.id)",
		}[s])
	}
	if len(or) > 0 {
		b.add("(" + strings.Join(or, " OR ") + ")")
	}
	if strings.TrimSpace(q.Item) != "" {
		b.add("EXISTS (SELECT 1 FROM sale_lines l WHERE l.order_id = o.id AND l.return_id IS NULL AND " + b.likeWords(lineText, q.Item) + ")")
	}
	if strings.TrimSpace(q.Note) != "" {
		b.add(b.likeWords("o.note", q.Note))
	}
	from_ := `FROM sale_orders o LEFT JOIN users u ON u.id = o.seller_id JOIN sale_order_balances b ON b.order_id = o.id` + b.sql()
	var n int
	if err := c.QueryRow(ctx, `SELECT count(*), COALESCE(sum(o.amount_due) FILTER (WHERE o.status <> 'cancelled'), 0),
			COALESCE(sum(b.debt) FILTER (WHERE o.status <> 'cancelled'), 0) `+from_, b.args...).Scan(&n, &l.AmountDue, &l.Debt); err != nil {
		return nil, err
	}
	l.Count += n
	l.Paid = l.AmountDue - l.Debt
	lim, off := page*size, 0
	if paged {
		lim, off = size, (page-1)*size
	}
	rows, err := c.Query(ctx, `SELECT o.id, o.code, o.created_at, coalesce(u.username, o.seller_name, ''), o.amount_due,
			CASE WHEN o.status = 'cancelled' THEN b.paid_at_sale + b.receipts_total ELSE o.amount_due - b.debt END, b.debt,
			o.status = 'cancelled', EXISTS (SELECT 1 FROM sale_returns r WHERE r.order_id = o.id),
			ARRAY(SELECT l.product_name FROM sale_lines l WHERE l.order_id = o.id AND l.return_id IS NULL ORDER BY l.position),
			COALESCE(o.customer_code, ''), COALESCE(o.customer_name, ''),
			(SELECT t.carrier_fee FROM delivery_trips t WHERE t.order_id = o.id ORDER BY t.id LIMIT 1) `+
		from_+fmt.Sprintf(" ORDER BY o.created_at DESC, o.id DESC LIMIT %d OFFSET %d", lim, off), b.args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DocRow, error) {
		d := DocRow{Kind: KindSale}
		return d, r.Scan(&d.ID, &d.Code, &d.At, &d.Seller, &d.AmountDue, &d.Paid, &d.Debt, &d.Cancelled, &d.HasReturn, &d.Items,
			&d.CustomerCode, &d.CustomerName, &d.CarrierFee)
	})
}

// returnItems là các dòng của phiếu đổi trả r: hàng trả (dòng của đơn gốc) và hàng mới.
const returnItems = `SELECT l.product_code, l.product_name, l.position FROM sale_lines l
	WHERE l.id IN (SELECT rl.sale_line_id FROM return_lines rl WHERE rl.return_id = r.id) OR l.return_id = r.id`

func searchReturns(ctx context.Context, c db.Conn, q DocQuery, code string, from, to time.Time, limit int) ([]DocRow, int, error) {
	b := &sqlb{}
	b.timeIn("r.created_at", from, to)
	if code != "" {
		b.add("r.code = " + b.arg(code))
	}
	if s := strings.TrimSpace(q.Seller); s != "" {
		b.add("u.username = " + b.arg(s))
	}
	if strings.TrimSpace(q.Item) != "" {
		b.add("EXISTS (SELECT 1 FROM (" + returnItems + ") l WHERE " + b.likeWords(lineText, q.Item) + ")")
	}
	if strings.TrimSpace(q.Note) != "" {
		b.add(b.likeWords("r.reason", q.Note))
	}
	from_ := `FROM sale_returns r JOIN users u ON u.id = r.created_by JOIN sale_orders o ON o.id = r.order_id` + b.sql()
	var n int
	if err := c.QueryRow(ctx, "SELECT count(*) "+from_, b.args...).Scan(&n); err != nil {
		return nil, 0, err
	}
	rows, err := c.Query(ctx, `SELECT r.id, r.code, r.created_at, u.username, r.extra_due, r.paid_cash + r.paid_transfer, o.code, o.id,
			ARRAY(SELECT x.product_name FROM (`+returnItems+`) x ORDER BY x.position) `+
		from_+fmt.Sprintf(" ORDER BY r.created_at DESC, r.id DESC LIMIT %d", limit), b.args...)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DocRow, error) {
		d := DocRow{Kind: KindReturn}
		err := r.Scan(&d.ID, &d.Code, &d.At, &d.Seller, &d.AmountDue, &d.Paid, &d.OrderCode, &d.OrderID, &d.Items)
		d.Debt = d.AmountDue - d.Paid
		return d, err
	})
	return out, n, err
}

func searchDrafts(ctx context.Context, c db.Conn, q DocQuery, from, to time.Time, now time.Time) ([]DocRow, error) {
	ds, err := ListDrafts(ctx, c, now)
	if err != nil {
		return nil, err
	}
	containsAll := func(text, s string) bool {
		t := textnorm.Fold(text)
		for _, w := range textnorm.Words(s) {
			if !strings.Contains(t, w) {
				return false
			}
		}
		return true
	}
	var out []DocRow
	for _, d := range ds {
		if !from.IsZero() && (d.UpdatedAt.Before(from) || !d.UpdatedAt.Before(to)) {
			continue
		}
		if s := strings.TrimSpace(q.Seller); s != "" && d.CreatedByName != s {
			continue
		}
		if strings.TrimSpace(q.Note) != "" && !containsAll(d.Note, q.Note) {
			continue
		}
		row := DocRow{Kind: KindDraft, ID: d.ID, At: d.UpdatedAt, Seller: d.CreatedByName, AmountDue: d.Totals.AmountDue}
		match := strings.TrimSpace(q.Item) == ""
		for _, ln := range d.Lines {
			row.Items = append(row.Items, ln.ProductName)
			if !match && containsAll(ln.ProductCode+" "+ln.ProductName, q.Item) {
				match = true
			}
		}
		if match {
			out = append(out, row)
		}
	}
	return out, nil
}
