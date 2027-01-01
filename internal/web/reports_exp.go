package web

import (
	"net/http"
	"net/url"
	"strconv"

	"thuantien/internal/reports"
)

// Báo cáo Chi phí (specs/010-bao-cao câu chuyện 4, bản vẽ 17 tab 3) [QT-03].
func (s *Server) reportExpenses(w http.ResponseWriter, r *http.Request) {
	v, status := s.reportFilter(r, "/reports/expenses")
	ctx := r.Context()
	var err error
	if v.Opts, err = reports.FilterOptions(ctx, s.DB, v.F); err != nil {
		s.serverError(w, "đọc ô lọc báo cáo", err)
		return
	}
	if v.Expenses, err = reports.Expenses(ctx, s.DB, v.F); err != nil {
		s.serverError(w, "tính báo cáo chi phí", err)
		return
	}
	c := &chartData{Kind: "hbars", Series: []chartSeries{{Name: "Chi phí"}}}
	for _, x := range v.Expenses.Rows {
		c.Labels = append(c.Labels, x.Name)
		c.Series[0].Values = append(c.Series[0].Values, x.Amount)
	}
	v.Chart = c
	s.reportRender(w, r, status, "report_expenses", "Chi phí", v)
}

// CashHref: sổ quỹ lọc phiếu chi loại id trong khoảng ngày đang xem (câu chuyện 4.2).
func (v *reportView) CashHref(id int64) string {
	q := url.Values{"from": {v.From}, "to": {v.To}, "kind": {"cat:" + strconv.FormatInt(id, 10)}}
	return "/cash?" + q.Encode()
}
