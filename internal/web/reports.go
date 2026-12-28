package web

import (
	"errors"
	"net/http"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/reports"
)

// Trang Báo cáo (specs/010-bao-cao, bản vẽ 17) [QT-03]: Lợi nhuận, Bán hàng theo…, Chi phí, Sổ quỹ, Công nợ.
// Quyền "Xem báo cáo" (T1). Ô lọc nằm trên đường dẫn; htmx đổi lọc thì chỉ thay phần thân (#rp-body).

func (s *Server) reportRoutes() {
	s.route("GET /reports/{$}", auth.PermViewReports, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/reports/profit", http.StatusSeeOther)
	})
	s.route("GET /reports/profit", auth.PermViewReports, s.reportProfit)
	s.route("GET /reports/by", auth.PermViewReports, s.reportBy)
	s.route("GET /reports/expenses", auth.PermViewReports, s.reportExpenses)
	s.route("GET /reports/cash", auth.PermViewReports, s.reportCash)
	s.route("GET /reports/debts", auth.PermViewReports, s.reportDebts)
}

// chartData là dữ liệu biểu đồ cho static/charts.js (JSON trong trang).
type chartData struct {
	Kind   string        `json:"kind"` // "cols": cột theo kỳ; "hbars": thanh ngang; "lines": đường theo kỳ
	Labels []string      `json:"labels"`
	Series []chartSeries `json:"series"`
	Links  []string      `json:"links,omitempty"` // bấm kỳ i thì mở Links[i]
}

type chartSeries struct {
	Name   string  `json:"name"`
	Color  int     `json:"color"` // ô màu 0–7 (--s1…--s8)
	Values []int64 `json:"values"`
}

// reportView là phần chung của các trang báo cáo.
type reportView struct {
	Path     string // đường dẫn trang, cũng là đích của ô lọc
	F        reports.Filter
	From, To string
	Query    string // ô lọc đang dùng, để đi qua báo cáo khác vẫn giữ lọc
	Opts     *reports.Options
	Error    string
	Unit     string // "Tháng", "Tuần", "Ngày"
	Chart    *chartData
	Profit   *reports.ProfitReport
	By       *reports.ByReport
	Expenses *reports.ExpenseReport
	Cash     *reports.CashReport
	Chart2   *chartData // biểu đồ thứ hai (sổ quỹ: tồn cuối ngày)
	Fund     string     // sổ quỹ: "" = tất cả, "cash", mã tài khoản
	Funds    []fundOpt
	Notice   string // thiếu quyền xem phần này
	Debts    *reports.DebtReport
	XLSX     string        // nút "Xuất Excel": đường dẫn hiện tại kèm format=xlsx
	Now      time.Time     // lúc xem (công nợ tính tới ngày này)
	Hidden   []hiddenField // giữ trong ô lọc: xem theo, số đo, dòng chọn
}

type hiddenField struct{ Name, Value string }

type fundOpt struct {
	Value, Label string
	On           bool
}

var grainUnit = map[reports.Grain]string{reports.Month: "Tháng", reports.Week: "Tuần", reports.Day: "Ngày"}

// reportFilter đọc ô lọc; sai thì trả lời báo và bộ lọc mặc định.
func (s *Server) reportFilter(r *http.Request, path string) (*reportView, int) {
	f, err := reports.ParseFilter(r.URL.Query(), s.Now())
	v := &reportView{Path: path, F: f}
	status := http.StatusOK
	var fe *reports.FilterError
	if errors.As(err, &fe) {
		v.Error, status = fe.Msg, http.StatusUnprocessableEntity
	}
	v.From, v.To, v.Unit = f.From.Format("2006-01-02"), f.To.Format("2006-01-02"), grainUnit[f.Grain]
	v.Query = f.Values().Encode()
	v.XLSX, v.Now = xlsxHref(r), s.Now().In(vnZone)
	return v, status
}

// reportRender vẽ trang báo cáo; htmx đổi lọc thì chỉ vẽ phần thân.
func (s *Server) reportRender(w http.ResponseWriter, r *http.Request, status int, name, title string, v *reportView) {
	if wantXLSX(r) {
		if status != http.StatusOK || v.Error != "" || v.Notice != "" {
			msg := v.Error
			if msg == "" {
				msg = v.Notice
			}
			http.Error(w, msg, http.StatusUnprocessableEntity)
			return
		}
		sheet, file := reportSheets[name](v)
		s.sendXLSX(w, r, file, sheet)
		return
	}
	if isHX(r) {
		s.renderBlock(w, r, status, name, "rp-hx", title, v)
		return
	}
	s.render(w, r, status, name, title, v)
}

func (s *Server) reportProfit(w http.ResponseWriter, r *http.Request) {
	v, status := s.reportFilter(r, "/reports/profit")
	ctx := r.Context()
	var err error
	if v.Opts, err = reports.FilterOptions(ctx, s.DB, v.F); err != nil {
		s.serverError(w, "đọc ô lọc báo cáo", err)
		return
	}
	if v.Profit, err = reports.Profit(ctx, s.DB, v.F); err != nil {
		s.serverError(w, "tính báo cáo lợi nhuận", err)
		return
	}
	second := "Lợi nhuận"
	if v.Profit.Narrowed {
		second = "Lãi gộp"
	}
	c := &chartData{Kind: "cols", Series: []chartSeries{{Name: "Doanh thu"}, {Name: second, Color: 1}}}
	for _, x := range v.Profit.Rows {
		c.Labels = append(c.Labels, x.Label)
		c.Series[0].Values = append(c.Series[0].Values, x.Revenue)
		if v.Profit.Narrowed {
			c.Series[1].Values = append(c.Series[1].Values, x.Gross)
		} else {
			c.Series[1].Values = append(c.Series[1].Values, x.Profit)
		}
	}
	v.Chart = c
	s.reportRender(w, r, status, "report_profit", "Lợi nhuận", v)
}

// Link là đường dẫn tới báo cáo path, giữ ô lọc đang dùng.
func (v *reportView) Link(path string) string { return path + "?" + v.Query }

type reportNav struct{ Path, Label string }

// Navs là cột trái: 5 báo cáo (FR-1001).
func (v *reportView) Navs() []reportNav {
	return []reportNav{{"/reports/profit", "Lợi nhuận"}, {"/reports/by", "Bán hàng theo…"}, {"/reports/expenses", "Chi phí"},
		{"/reports/cash", "Sổ quỹ"}, {"/reports/debts", "Công nợ"}}
}

type grainOpt struct {
	Value, Label string
	On           bool
}

// Grains là các lựa chọn "Gộp theo".
func (v *reportView) Grains() []grainOpt {
	var out []grainOpt
	for _, g := range []reports.Grain{reports.Month, reports.Week, reports.Day} {
		out = append(out, grainOpt{string(g), grainUnit[g], g == v.F.Grain})
	}
	return out
}

type kpiView struct {
	Key, Label string
	V          int64
	Dash       bool // "—": đang lọc, không tính (T7)
	Extra      string
}

// ProfitKPIs là 6 ô số tổng của báo cáo Lợi nhuận.
func (v *reportView) ProfitKPIs() []kpiView {
	t, nar := v.Profit.Total, v.Profit.Narrowed
	pct := t.GrossPct()
	if pct == "—" {
		pct = ""
	}
	return []kpiView{
		{Key: "revenue", Label: "Doanh thu", V: t.Revenue},
		{Key: "cost", Label: "Giá vốn", V: t.Cost},
		{Key: "gross", Label: "Lãi gộp", V: t.Gross, Extra: pct},
		{Key: "expense", Label: "Chi phí", V: t.Expense, Dash: nar},
		{Key: "other", Label: "Thu khác", V: t.AllOtherIn(), Dash: nar},
		{Key: "profit", Label: "Lợi nhuận", V: t.Profit, Dash: nar},
	}
}
