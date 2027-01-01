package reports

import (
	"context"

	"thuantien/internal/db"
)

// Báo cáo Chi phí (specs/010-bao-cao câu chuyện 4, T7) [QT-03]: phiếu chi chưa hủy theo loại trong khoảng ngày; không
// gồm trả nhà cung cấp, tiền xe nhập (đã vào giá vốn). Cộng phiếu chi cũ KiotViet (đặc tả 011 T6).

// ExpenseRow là một loại chi.
type ExpenseRow struct {
	CategoryID int64 // 0: phiếu chi cũ KiotViet (không mở được danh sách phiếu chi)
	Name       string
	Count      int
	Amount     int64
	total      int64
}

// Pct là tỷ lệ của loại trong tổng chi phí.
func (r ExpenseRow) Pct() string { return Pct(r.Amount, r.total) }

// ExpenseReport là báo cáo Chi phí.
type ExpenseReport struct {
	Filter        Filter
	Rows          []ExpenseRow // nhiều tiền nhất trên cùng
	Total         int64
	Revenue       int64 // doanh thu cả cửa hàng cùng khoảng ngày
	IgnoredFilter bool  // có ô lọc khách, thầu, nhóm, món, người bán: không áp cho chi phí
}

// RevenuePct là chi phí so doanh thu.
func (r ExpenseReport) RevenuePct() string { return Pct(r.Total, r.Revenue) }

// Expenses tính báo cáo Chi phí theo khoảng ngày của f (ô lọc khác không áp).
func Expenses(ctx context.Context, c db.Conn, f Filter) (*ExpenseReport, error) {
	rep := &ExpenseReport{Filter: f, IgnoredFilter: f.Narrowed()}
	// Phiếu chi cũ KiotViet (specs/011-chuyen-du-lieu T6): theo loại KiotViet, nhãn "(KiotViet)", không có mã loại.
	rows, err := c.Query(ctx, `SELECT * FROM (
		SELECT g.id, g.name, count(*), sum(p.amount) FROM payouts p JOIN cash_categories g ON g.id = p.category_id
		 WHERE p.kind = 'expense' AND report_day(p.created_at) BETWEEN $1 AND $2
		   AND NOT EXISTS (SELECT 1 FROM cash_voids v WHERE v.doc_type = 'payout' AND v.doc_id = p.id)
		 GROUP BY g.id, g.name
		UNION ALL
		SELECT 0, x.category || ' (KiotViet)', count(*), sum(x.amount) FROM legacy_expenses x
		 WHERE report_day(x.at) BETWEEN $1 AND $2 GROUP BY x.category) t ORDER BY 4 DESC, 2`, f.From, f.To)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x ExpenseRow
		if err := rows.Scan(&x.CategoryID, &x.Name, &x.Count, &x.Amount); err != nil {
			rows.Close()
			return nil, err
		}
		rep.Total += x.Amount
		rep.Rows = append(rep.Rows, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range rep.Rows {
		rep.Rows[i].total = rep.Total
	}
	if err := c.QueryRow(ctx, `SELECT coalesce(sum(revenue), 0) FROM report_sales WHERE day BETWEEN $1 AND $2`, f.From, f.To).Scan(&rep.Revenue); err != nil {
		return nil, err
	}
	return rep, nil
}
