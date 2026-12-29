package web

import (
	"errors"
	"net/http"
	"net/url"

	"thuantien/internal/auth"
	"thuantien/internal/cashbook"
	"thuantien/internal/reports"
)

// Báo cáo Sổ quỹ, Công nợ (specs/010-bao-cao câu chuyện 5, bản vẽ 17 tab 4, 5) [QT-03].

func (s *Server) reportCash(w http.ResponseWriter, r *http.Request) {
	v, status := s.reportFilter(r, "/reports/cash")
	u, ctx := currentUser(r), r.Context()
	v.Fund = r.URL.Query().Get("quy")
	v.Hidden = nil
	if !auth.Can(u, auth.PermManageCash) {
		// Thiếu quyền thì chỉ báo cần quyền, bỏ lỗi ô lọc (trang không có bảng để lọc).
		v.Notice, v.Error = "Cần quyền \"Quản lý quỹ\" để xem sổ quỹ nhiều ngày.", ""
		s.reportRender(w, r, http.StatusOK, "report_cash", "Sổ quỹ", v)
		return
	}
	var err error
	if v.Opts, err = reports.FilterOptions(ctx, s.DB, v.F); err != nil {
		s.serverError(w, "đọc ô lọc báo cáo", err)
		return
	}
	sum, err := cashbook.Balances(ctx, s.DB, u)
	if err != nil {
		s.serverError(w, "đọc quỹ", err)
		return
	}
	v.Funds = []fundOpt{{"", "Tất cả các quỹ", v.Fund == ""}}
	for _, f := range sum.Funds {
		v.Funds = append(v.Funds, fundOpt{f.Fund.Key(), f.Name, f.Fund.Key() == v.Fund})
	}
	var fund *cashbook.Fund
	if v.Fund != "" {
		fd, err := cashbook.ParseFund(v.Fund)
		if err != nil {
			v.Error, status = err.Error(), http.StatusUnprocessableEntity
			s.reportRender(w, r, status, "report_cash", "Sổ quỹ", v)
			return
		}
		fund = &fd
	}
	if status == http.StatusOK {
		v.Cash, err = reports.CashDaily(ctx, s.DB, u, s.Now(), fund, v.F.From, v.F.To)
		var ie *cashbook.InputError
		switch {
		case errors.As(err, &ie):
			v.Error, status = ie.Msg, http.StatusUnprocessableEntity
		case err != nil:
			s.serverError(w, "đọc sổ quỹ", err)
			return
		}
	}
	if v.Cash != nil {
		key := v.Fund
		if key == "" {
			key = "cash"
		}
		c := &chartData{Kind: "cols", Series: []chartSeries{{Name: "Thu"}, {Name: "Chi", Color: 1}}}
		l := &chartData{Kind: "lines", Series: []chartSeries{{Name: "Tồn cuối ngày", Color: 2}}}
		for _, d := range v.Cash.Days {
			c.Labels = append(c.Labels, d.Label)
			c.Series[0].Values = append(c.Series[0].Values, d.In)
			c.Series[1].Values = append(c.Series[1].Values, d.Out)
			c.Links = append(c.Links, cashDayHref(key, d))
			l.Labels = append(l.Labels, d.Label)
			l.Series[0].Values = append(l.Series[0].Values, d.Closing)
		}
		v.Chart, v.Chart2 = c, l
	}
	s.reportRender(w, r, status, "report_cash", "Sổ quỹ", v)
}

// cashDayHref: sổ quỹ (trang 009) của quỹ key ngày d.
func cashDayHref(key string, d reports.CashDay) string {
	day := d.Day.Format("2006-01-02")
	return "/cash?" + url.Values{"fund": {key}, "from": {day}, "to": {day}}.Encode()
}

// DayHref dùng trong bảng sổ quỹ theo ngày.
func (v *reportView) DayHref(d reports.CashDay) string {
	key := v.Fund
	if key == "" {
		key = "cash"
	}
	return cashDayHref(key, d)
}

var debtByLabel = map[reports.DebtBy]string{reports.DebtByCustomer: "Khách", reports.DebtByContractor: "Thầu dẫn khách", reports.DebtBySupplier: "Nhà cung cấp"}

func (s *Server) reportDebts(w http.ResponseWriter, r *http.Request) {
	v := &reportView{Path: "/reports/debts", XLSX: xlsxHref(r), Now: s.Now().In(vnZone)}
	u := currentUser(r)
	if !auth.Can(u, auth.PermViewDebts) {
		v.Notice = "Cần quyền \"Xem công nợ\" để xem báo cáo này."
		s.reportRender(w, r, http.StatusOK, "report_debts", "Công nợ", v)
		return
	}
	by := reports.DebtBy(r.URL.Query().Get("theo"))
	var err error
	if v.Debts, err = reports.DebtAging(r.Context(), s.DB, s.Now(), by); err != nil {
		s.serverError(w, "tính công nợ theo tuổi", err)
		return
	}
	t := v.Debts.Total
	v.Chart = &chartData{Kind: "cols", Labels: []string{"0–30 ngày", "31–60 ngày", "61–90 ngày", "Trên 90 ngày"},
		Series: []chartSeries{{Name: "Tiền nợ", Values: []int64{t.B30, t.B60, t.B90, t.Over}}}}
	s.reportRender(w, r, http.StatusOK, "report_debts", "Công nợ", v)
}

// DebtLinks: nút xem theo của báo cáo công nợ.
func (v *reportView) DebtLinks() []byLink {
	var out []byLink
	for _, b := range []reports.DebtBy{reports.DebtByCustomer, reports.DebtByContractor, reports.DebtBySupplier} {
		out = append(out, byLink{debtByLabel[b], "/reports/debts?theo=" + string(b), b == v.Debts.By})
	}
	return out
}
