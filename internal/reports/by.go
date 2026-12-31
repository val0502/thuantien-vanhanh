package reports

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"thuantien/internal/db"
	"thuantien/internal/textnorm"
)

// Báo cáo "Bán hàng theo…" (specs/010-bao-cao câu chuyện 3, T6, T8) [QT-03].

// Dim là "Xem theo".
type Dim string

const (
	DimTime       Dim = "time"
	DimCustomer   Dim = "customer"
	DimContractor Dim = "contractor"
	DimProduct    Dim = "product"
	DimCategory   Dim = "category"
	DimSeller     Dim = "seller"
)

// Dims theo thứ tự nút trên trang.
var Dims = []Dim{DimTime, DimCustomer, DimContractor, DimProduct, DimCategory, DimSeller}

// Measure là số đo để sắp và vẽ.
type Measure string

const (
	MRevenue Measure = "revenue"
	MGross   Measure = "gross"
	MOrders  Measure = "orders"
)

// Measures theo thứ tự nút.
var Measures = []Measure{MRevenue, MGross, MOrders}

// MaxSel là số dòng chọn tối đa (T8: 8 màu).
const MaxSel = 8

// Sel là một dòng đang chọn và ô màu của nó (0–7, giữ tới khi bỏ).
type Sel struct {
	ID   int64
	Slot int
}

// ByQuery là phần riêng của "Bán hàng theo…" trên đường dẫn: theo, so, q (tìm), sel (id:màu, lặp lại).
type ByQuery struct {
	Dim     Dim
	Measure Measure
	Q       string
	Sel     []Sel
}

// ParseBy đọc ByQuery. Theo thời gian thì bỏ tìm, bỏ chọn. Chọn quá 8 thì giữ 8 cái đầu và trả lỗi "Chọn tối đa 8";
// chọn trùng hoặc sai dạng thì bỏ qua.
func ParseBy(q url.Values) (ByQuery, error) {
	b := ByQuery{Dim: DimTime, Measure: MRevenue, Q: strings.TrimSpace(q.Get("q"))}
	if v := Dim(q.Get("theo")); v != "" {
		if !validDim(v) {
			return ByQuery{Dim: DimTime, Measure: MRevenue}, &FilterError{fmt.Sprintf("Xem theo %q không có", v)}
		}
		b.Dim = v
	}
	switch m := Measure(q.Get("so")); m {
	case "":
	case MRevenue, MGross, MOrders:
		b.Measure = m
	default:
		return b, &FilterError{fmt.Sprintf("Số đo %q không có", m)}
	}
	if b.Dim == DimTime {
		b.Q = ""
		return b, nil
	}
	seenID, seenSlot := map[int64]bool{}, map[int]bool{}
	var err error
	for _, s := range q["sel"] {
		id, slot, ok := strings.Cut(s, ":")
		n, e1 := strconv.ParseInt(id, 10, 64)
		k, e2 := strconv.Atoi(slot)
		if !ok || e1 != nil || e2 != nil || seenID[n] {
			continue
		}
		if len(b.Sel) == MaxSel { // dòng thứ 9 (trang gửi màu 8 khi đã đủ): báo, không thêm
			err = &FilterError{"Chọn tối đa 8"}
			break
		}
		if k < 0 || k >= MaxSel || seenSlot[k] {
			continue
		}
		seenID[n], seenSlot[k] = true, true
		b.Sel = append(b.Sel, Sel{ID: n, Slot: k})
	}
	return b, err
}

func validDim(d Dim) bool {
	for _, x := range Dims {
		if x == d {
			return true
		}
	}
	return false
}

// NextSlot là ô màu trống đầu tiên; -1 khi đủ 8.
func NextSlot(sel []Sel) int {
	used := map[int]bool{}
	for _, s := range sel {
		used[s.Slot] = true
	}
	for i := 0; i < MaxSel; i++ {
		if !used[i] {
			return i
		}
	}
	return -1
}

// ByRow là một dòng: một khách, thầu, món, nhóm, người bán hoặc một kỳ.
type ByRow struct {
	Key           int64 // mã; -1 = Khách lẻ, (không thầu), (chưa có nhóm); theo thời gian: số thứ tự kỳ
	Label         string
	Unit          string // theo món: đơn vị cơ bản
	Qty           string // theo món: số lượng quy về đơn vị cơ bản
	Orders        int
	Revenue       int64
	Cost          int64
	Gross         int64
	NoCostRevenue int64
	NoCostLines   int
	Slot          int // ô màu khi đang chọn; -1 = không chọn
	search        string
}

// Value là số đo m của dòng.
func (r ByRow) Value(m Measure) int64 {
	switch m {
	case MGross:
		return r.Gross
	case MOrders:
		return int64(r.Orders)
	}
	return r.Revenue
}

// GrossPct như ProfitRow.GrossPct.
func (r ByRow) GrossPct() string { return Pct(r.Gross, r.Revenue-r.NoCostRevenue) }

// BySeries là một đường theo kỳ của một dòng đang chọn.
type BySeries struct {
	Key    int64
	Label  string
	Slot   int
	Values []int64
}

// ByReport là báo cáo "Bán hàng theo…".
type ByReport struct {
	Filter  Filter
	Query   ByQuery
	Rows    []ByRow // các dòng khớp ô tìm, sắp số đo giảm dần (theo thời gian: theo thứ tự kỳ)
	Total   ByRow   // cộng mọi dòng, không theo ô tìm
	Periods []Period
	Series  []BySeries // đường cho dòng đang chọn
	Top     []ByRow    // chưa chọn dòng nào: 10 dòng cao nhất
}

// dimSQL: biểu thức khóa trên report_sales s, phần nối bảng tên và biểu thức tên, chữ để tìm, số điện thoại.
type dimSQL struct{ key, join, label, unit, find, phone string }

var dimSQLs = map[Dim]dimSQL{
	DimCustomer: {"coalesce(s.customer_id, -1)", "LEFT JOIN customers t ON t.id = a.key",
		"coalesce(t.code || ' · ' || t.name, 'Khách lẻ')", "''", "coalesce(t.code || ' ' || t.name, 'Khách lẻ')", "coalesce(t.phone_digits, '')"},
	DimContractor: {"coalesce(s.contractor_id, -1)", "LEFT JOIN customers t ON t.id = a.key",
		"coalesce(t.code || ' · ' || t.name, '(không thầu)')", "''", "coalesce(t.code || ' ' || t.name, 'không thầu')", "coalesce(t.phone_digits, '')"},
	DimProduct: {"s.product_id", "LEFT JOIN products t ON t.id = a.key LEFT JOIN units u ON u.id = t.base_unit_id",
		"t.code || ' · ' || t.name", "coalesce(u.name, '')", "t.code || ' ' || t.name", "''"},
	DimCategory: {"coalesce(s.category_id, -1)", "LEFT JOIN categories t ON t.id = a.key",
		"coalesce(t.name, '(chưa có nhóm)')", "''", "coalesce(t.name, 'chưa có nhóm')", "''"},
	// Hóa đơn cũ KiotViet không có người bán (đặc tả 011): gộp một dòng, khóa -1.
	DimSeller: {"coalesce(s.seller_id, -1)", "LEFT JOIN users t ON t.id = a.key", "coalesce(t.username, 'Hóa đơn cũ KiotViet')", "''",
		"coalesce(t.username, 'hoa don cu kiotviet')", "''"},
}

// By tính báo cáo "Bán hàng theo…" (câu chuyện 3).
func By(ctx context.Context, c db.Conn, f Filter, q ByQuery) (*ByReport, error) {
	rep := &ByReport{Filter: f, Query: q, Periods: f.Periods()}
	rep.Total.Label, rep.Total.Slot = "Cộng", -1
	if q.Dim == DimTime {
		return rep, byTime(ctx, c, f, rep)
	}
	d := dimSQLs[q.Dim]
	where, args := salesWhere(f)
	rows, err := c.Query(ctx, `WITH a AS (
			SELECT `+d.key+` AS key, sum(s.revenue) AS rev, coalesce(sum(s.cost), 0) AS cost,
			       coalesce(sum(s.revenue) FILTER (WHERE s.cost IS NULL), 0) AS nc_rev, count(*) FILTER (WHERE s.cost IS NULL) AS nc_n,
			       count(DISTINCT s.order_id) FILTER (WHERE s.return_line_id IS NULL) AS orders, trim_scale(sum(s.base_qty))::text AS qty
			  FROM report_sales s WHERE `+where+` GROUP BY 1)
		SELECT a.key, `+d.label+`, `+d.unit+`, a.qty, a.orders, a.rev, a.cost, a.nc_rev, a.nc_n, `+d.find+`, `+d.phone+`
		  FROM a `+d.join, args...)
	if err != nil {
		return nil, err
	}
	slots := map[int64]int{}
	for _, s := range q.Sel {
		slots[s.ID] = s.Slot
	}
	var all []ByRow
	phones := map[int64]string{}
	for rows.Next() {
		var x ByRow
		var find, phone string
		if err := rows.Scan(&x.Key, &x.Label, &x.Unit, &x.Qty, &x.Orders, &x.Revenue, &x.Cost, &x.NoCostRevenue, &x.NoCostLines, &find, &phone); err != nil {
			rows.Close()
			return nil, err
		}
		x.Gross = x.Revenue - x.NoCostRevenue - x.Cost
		x.search, x.Slot = textnorm.Fold(find), -1
		if s, ok := slots[x.Key]; ok {
			x.Slot = s
		}
		phones[x.Key] = phone
		all = append(all, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool {
		vi, vj := all[i].Value(q.Measure), all[j].Value(q.Measure)
		if vi != vj {
			return vi > vj
		}
		return all[i].Label < all[j].Label
	})
	fq, digits := textnorm.Fold(q.Q), phoneQuery(q.Q)
	for _, x := range all {
		rep.Total.add(x)
		if fq == "" || strings.Contains(x.search, fq) || (digits != "" && strings.Contains(phones[x.Key], digits)) {
			rep.Rows = append(rep.Rows, x)
		}
	}
	if len(q.Sel) == 0 {
		rep.Top = rep.Rows
		if len(rep.Top) > 10 {
			rep.Top = rep.Top[:10]
		}
		return rep, nil
	}
	return rep, bySeries(ctx, c, f, q, d, rep)
}

// phoneQuery: ô tìm chỉ có số (và khoảng trắng, chấm, gạch), từ 3 số → tìm theo số điện thoại.
func phoneQuery(q string) string {
	var b strings.Builder
	for _, r := range q {
		switch {
		case unicode.IsDigit(r):
			b.WriteRune(r)
		case r == ' ' || r == '.' || r == '-' || r == '+':
		default:
			return ""
		}
	}
	if b.Len() < 3 {
		return ""
	}
	return b.String()
}

func (r *ByRow) add(x ByRow) {
	r.Orders += x.Orders
	r.Revenue += x.Revenue
	r.Cost += x.Cost
	r.Gross += x.Gross
	r.NoCostRevenue += x.NoCostRevenue
	r.NoCostLines += x.NoCostLines
}

// byTime: mỗi kỳ một dòng (câu chuyện 3.8).
func byTime(ctx context.Context, c db.Conn, f Filter, rep *ByReport) error {
	where, args := salesWhere(f)
	rows, err := c.Query(ctx, `SELECT `+periodSQL(f.Grain, "s.day")+`, sum(s.revenue), coalesce(sum(s.cost), 0),
			coalesce(sum(s.revenue) FILTER (WHERE s.cost IS NULL), 0), count(*) FILTER (WHERE s.cost IS NULL),
			count(DISTINCT s.order_id) FILTER (WHERE s.return_line_id IS NULL)
		  FROM report_sales s WHERE `+where+` GROUP BY 1`, args...)
	if err != nil {
		return err
	}
	got := map[time.Time]ByRow{}
	for rows.Next() {
		var p time.Time
		var x ByRow
		if err := rows.Scan(&p, &x.Revenue, &x.Cost, &x.NoCostRevenue, &x.NoCostLines, &x.Orders); err != nil {
			rows.Close()
			return err
		}
		got[dayKey(p)] = x
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i, p := range rep.Periods {
		x := got[p.Start]
		x.Key, x.Label, x.Slot = int64(i), p.Label, -1
		x.Gross = x.Revenue - x.NoCostRevenue - x.Cost
		rep.Total.add(x)
		rep.Rows = append(rep.Rows, x)
	}
	return nil
}

// dayKey đưa ngày (đọc từ cột date) về 0 giờ giờ Việt Nam để so với Period.Start.
func dayKey(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, VN) }

// bySeries: số đo theo kỳ cho các dòng đang chọn, theo thứ tự chọn.
func bySeries(ctx context.Context, c db.Conn, f Filter, q ByQuery, d dimSQL, rep *ByReport) error {
	ids := make([]int64, len(q.Sel))
	for i, s := range q.Sel {
		ids[i] = s.ID
	}
	where, args := salesWhere(f)
	args = append(args, ids)
	rows, err := c.Query(ctx, `SELECT `+d.key+`, `+periodSQL(f.Grain, "s.day")+`, sum(s.revenue),
			sum(s.revenue) - coalesce(sum(s.revenue) FILTER (WHERE s.cost IS NULL), 0) - coalesce(sum(s.cost), 0),
			count(DISTINCT s.order_id) FILTER (WHERE s.return_line_id IS NULL)
		  FROM report_sales s WHERE `+where+fmt.Sprintf(` AND %s = ANY($%d)`, d.key, len(args))+` GROUP BY 1, 2`, args...)
	if err != nil {
		return err
	}
	type cell struct {
		key int64
		day time.Time
	}
	vals := map[cell]ByRow{}
	for rows.Next() {
		var k int64
		var p time.Time
		var x ByRow
		if err := rows.Scan(&k, &p, &x.Revenue, &x.Gross, &x.Orders); err != nil {
			rows.Close()
			return err
		}
		vals[cell{k, dayKey(p)}] = x
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	labels, err := dimLabels(ctx, c, d, ids)
	if err != nil {
		return err
	}
	for _, s := range q.Sel {
		ser := BySeries{Key: s.ID, Label: labels[s.ID], Slot: s.Slot}
		for _, p := range rep.Periods {
			ser.Values = append(ser.Values, vals[cell{s.ID, p.Start}].Value(q.Measure))
		}
		rep.Series = append(rep.Series, ser)
	}
	return nil
}

// dimLabels đọc tên các dòng đang chọn (kể cả dòng không có bán trong kỳ).
func dimLabels(ctx context.Context, c db.Conn, d dimSQL, ids []int64) (map[int64]string, error) {
	rows, err := c.Query(ctx, `SELECT a.key, `+d.label+` FROM (SELECT unnest($1::bigint[]) AS key) a `+d.join, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var k int64
		var l *string
		if err := rows.Scan(&k, &l); err != nil {
			return nil, err
		}
		if l != nil {
			out[k] = *l
		}
	}
	return out, rows.Err()
}
