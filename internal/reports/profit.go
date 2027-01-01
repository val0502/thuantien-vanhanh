package reports

import (
	"context"
	"fmt"
	"strings"
	"time"

	"thuantien/internal/db"
)

// ProfitRow là một kỳ (hoặc dòng Cộng) của báo cáo Lợi nhuận (câu chuyện 2, T3–T7). Tiền là đồng.
type ProfitRow struct {
	Label         string
	Start         time.Time
	Revenue       int64 // doanh thu hàng (đã trừ giảm giá, trừ hàng trả)
	Cost          int64 // giá vốn các dòng có giá vốn
	Gross         int64 // lãi gộp = doanh thu có giá vốn − giá vốn
	NoCostRevenue int64 // doanh thu các dòng chưa có giá vốn (T5)
	NoCostLines   int
	Expense       int64 // phiếu chi chưa hủy (không gồm trả NCC, tiền xe nhập); 0 khi đang lọc
	OtherIn       int64 // phiếu thu khác chưa hủy; 0 khi đang lọc
	Charges       int64 // thu khác trên đơn; 0 khi đang lọc
	Profit        int64 // lãi gộp − chi phí + thu khác + thu khác trên đơn; 0 khi đang lọc
}

// AllOtherIn là thu khác cộng thu khác trên đơn (cột "Thu khác" của bảng).
func (r ProfitRow) AllOtherIn() int64 { return r.OtherIn + r.Charges }

// GrossPct là % lãi trên doanh thu có giá vốn, dạng "16,3%"; "—" khi doanh thu đó bằng 0.
func (r ProfitRow) GrossPct() string { return Pct(r.Gross, r.Revenue-r.NoCostRevenue) }

// Pct là a/b dạng "16,3%"; "—" khi b = 0.
func Pct(a, b int64) string {
	if b == 0 {
		return "—"
	}
	return strings.Replace(fmt.Sprintf("%.1f%%", float64(a)*100/float64(b)), ".", ",", 1)
}

func (r *ProfitRow) add(x ProfitRow) {
	r.Revenue += x.Revenue
	r.Cost += x.Cost
	r.Gross += x.Gross
	r.NoCostRevenue += x.NoCostRevenue
	r.NoCostLines += x.NoCostLines
	r.Expense += x.Expense
	r.OtherIn += x.OtherIn
	r.Charges += x.Charges
	r.Profit += x.Profit
}

// ProfitReport là báo cáo Lợi nhuận: mỗi kỳ một dòng và dòng Cộng.
type ProfitReport struct {
	Filter   Filter
	Narrowed bool // đang lọc hẹp: chỉ tới lãi gộp (T7)
	Rows     []ProfitRow
	Total    ProfitRow
}

// periodSQL là biểu thức ngày đầu kỳ của cột ngày col.
func periodSQL(g Grain, col string) string {
	switch g {
	case Month:
		return "date_trunc('month', " + col + ")::date"
	case Week:
		return "date_trunc('week', " + col + ")::date"
	}
	return col
}

// salesWhere là điều kiện lọc bảng report_sales (bí danh s) theo f; tham số bắt đầu từ $1 (từ), $2 (đến).
func salesWhere(f Filter) (string, []any) {
	w := []string{"s.day BETWEEN $1 AND $2"}
	args := []any{f.From, f.To}
	add := func(cond string, v any) {
		args = append(args, v)
		w = append(w, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	switch {
	case f.Customer == Walkin:
		w = append(w, "s.customer_id IS NULL")
	case f.Customer > 0:
		add("s.customer_id = ?", f.Customer)
	}
	switch {
	case f.Contractor == NoContractor:
		w = append(w, "s.contractor_id IS NULL")
	case f.Contractor > 0:
		add("s.contractor_id = ?", f.Contractor)
	}
	if f.Category > 0 {
		add("s.category_id = ?", f.Category)
	}
	if f.Product > 0 {
		add("s.product_id = ?", f.Product)
	}
	if f.Seller > 0 {
		add("s.seller_id = ?", f.Seller)
	}
	return strings.Join(w, " AND "), args
}

// Profit tính báo cáo Lợi nhuận theo f (câu chuyện 2).
func Profit(ctx context.Context, c db.Conn, f Filter) (*ProfitReport, error) {
	rep := &ProfitReport{Filter: f, Narrowed: f.Narrowed()}
	byStart := map[time.Time]*ProfitRow{}
	for _, p := range f.Periods() {
		rep.Rows = append(rep.Rows, ProfitRow{Label: p.Label, Start: p.Start})
	}
	for i := range rep.Rows {
		byStart[rep.Rows[i].Start] = &rep.Rows[i]
	}
	at := func(d time.Time) *ProfitRow {
		k := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, VN)
		return byStart[k]
	}
	where, args := salesWhere(f)
	rows, err := c.Query(ctx, `SELECT `+periodSQL(f.Grain, "s.day")+` AS p, sum(s.revenue),
			coalesce(sum(s.cost), 0), coalesce(sum(s.revenue) FILTER (WHERE s.cost IS NULL), 0), count(*) FILTER (WHERE s.cost IS NULL)
		FROM report_sales s WHERE `+where+` GROUP BY 1`, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p time.Time
		var x ProfitRow
		if err := rows.Scan(&p, &x.Revenue, &x.Cost, &x.NoCostRevenue, &x.NoCostLines); err != nil {
			rows.Close()
			return nil, err
		}
		if r := at(p); r != nil {
			r.Revenue, r.Cost, r.NoCostRevenue, r.NoCostLines = x.Revenue, x.Cost, x.NoCostRevenue, x.NoCostLines
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !rep.Narrowed {
		// Chi phí, thu khác (sổ quỹ 009) và thu khác trên đơn: ngày giờ Việt Nam của lúc lập.
		rows, err := c.Query(ctx, `
			SELECT `+periodSQL(f.Grain, "report_day(p.created_at)")+`, 'x', sum(p.amount) FROM payouts p
			 WHERE p.kind = 'expense' AND report_day(p.created_at) BETWEEN $1 AND $2
			   AND NOT EXISTS (SELECT 1 FROM cash_voids v WHERE v.doc_type = 'payout' AND v.doc_id = p.id) GROUP BY 1
			UNION ALL
			SELECT `+periodSQL(f.Grain, "report_day(o.created_at)")+`, 'i', sum(o.amount) FROM other_receipts o
			 WHERE report_day(o.created_at) BETWEEN $1 AND $2
			   AND NOT EXISTS (SELECT 1 FROM cash_voids v WHERE v.doc_type = 'other_receipt' AND v.doc_id = o.id) GROUP BY 1
			UNION ALL
			SELECT `+periodSQL(f.Grain, "c.day")+`, 'c', sum(c.amount) FROM report_charges c WHERE c.day BETWEEN $1 AND $2 GROUP BY 1`,
			f.From, f.To)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var p time.Time
			var kind string
			var v int64
			if err := rows.Scan(&p, &kind, &v); err != nil {
				rows.Close()
				return nil, err
			}
			r := at(p)
			if r == nil {
				continue
			}
			switch kind {
			case "x":
				r.Expense += v
			case "i":
				r.OtherIn += v
			default:
				r.Charges += v
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	rep.Total.Label = "Cộng"
	for i := range rep.Rows {
		r := &rep.Rows[i]
		r.Gross = r.Revenue - r.NoCostRevenue - r.Cost
		if !rep.Narrowed {
			r.Profit = r.Gross - r.Expense + r.OtherIn + r.Charges
		}
		rep.Total.add(*r)
	}
	return rep, nil
}
