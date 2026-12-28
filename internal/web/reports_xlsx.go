package web

import (
	"strconv"
	"strings"

	"thuantien/internal/money"
	"thuantien/internal/reports"
	"thuantien/internal/xlsx"
)

// Xuất Excel các báo cáo (specs/010-bao-cao câu chuyện 6.3) [QT-05]: bảng đang hiện, kèm dòng ghi khoảng ngày và
// các ô lọc.

// reportSheets: bảng xuất và tên file (không ngày) của mỗi trang báo cáo.
var reportSheets = map[string]func(*reportView) (xlsx.Sheet, string){
	"report_profit":   func(v *reportView) (xlsx.Sheet, string) { return profitSheet(v), "loi-nhuan" },
	"report_by":       func(v *reportView) (xlsx.Sheet, string) { return bySheet(v), "ban-hang-theo" },
	"report_expenses": func(v *reportView) (xlsx.Sheet, string) { return expensesSheet(v), "chi-phi" },
	"report_cash":     func(v *reportView) (xlsx.Sheet, string) { return cashSheet(v), "so-quy" },
	"report_debts":    func(v *reportView) (xlsx.Sheet, string) { return debtsSheet(v), "cong-no-theo-tuoi" },
}

// filterNotes là các dòng ghi lọc đầu file báo cáo.
func (v *reportView) filterNotes(grain bool) []string {
	line := "Từ ngày " + v.F.From.Format("02/01/2006") + " đến " + v.F.To.Format("02/01/2006")
	if grain {
		line += " · Gộp theo: " + v.Unit
	}
	notes := []string{line}
	var parts []string
	pick := func(label string, id int64, opts []reports.Option, special string) {
		if id == 0 {
			return
		}
		name := special
		if id > 0 {
			name = "#" + strconv.FormatInt(id, 10)
			for _, o := range opts {
				if o.ID == id {
					name = o.Label
				}
			}
		}
		parts = append(parts, label+": "+name)
	}
	var o reports.Options
	if v.Opts != nil {
		o = *v.Opts
	}
	pick("Khách", v.F.Customer, o.Customers, "Khách lẻ")
	pick("Thầu", v.F.Contractor, o.Contractors, "Không thầu")
	pick("Nhóm", v.F.Category, o.Categories, "")
	pick("Món", v.F.Product, o.Products, "")
	pick("Người bán", v.F.Seller, o.Sellers, "")
	if len(parts) > 0 {
		notes = append(notes, "Lọc: "+strings.Join(parts, " · "))
	}
	return notes
}

func profitSheet(v *reportView) xlsx.Sheet {
	p := v.Profit
	sh := xlsx.Sheet{Name: "Lợi nhuận", Notes: v.filterNotes(true),
		Cols: []xlsx.Col{{Label: "Kỳ"}, {Label: "Doanh thu", Kind: xlsx.Money}, {Label: "Giá vốn", Kind: xlsx.Money},
			{Label: "Lãi gộp", Kind: xlsx.Money}, {Label: "% lãi", Kind: xlsx.Pct}}}
	if p.Narrowed {
		sh.Notes = append(sh.Notes, "Đang lọc: chỉ tính tới lãi gộp (chi phí chung không chia được cho khách, món).")
	} else {
		sh.Cols = append(sh.Cols, xlsx.Col{Label: "Chi phí", Kind: xlsx.Money}, xlsx.Col{Label: "Thu khác", Kind: xlsx.Money},
			xlsx.Col{Label: "Lợi nhuận", Kind: xlsx.Money})
	}
	row := func(label string, r reports.ProfitRow) []any {
		out := []any{label, r.Revenue, r.Cost, r.Gross, ratio(r.Gross, r.Revenue-r.NoCostRevenue)}
		if !p.Narrowed {
			out = append(out, r.Expense, r.AllOtherIn(), r.Profit)
		}
		return out
	}
	for _, r := range p.Rows {
		sh.Rows = append(sh.Rows, row(r.Label, r))
	}
	sh.Rows = append(sh.Rows, row("Cộng", p.Total))
	return sh
}

func bySheet(v *reportView) xlsx.Sheet {
	b := v.By
	first := v.DimLabel()
	if v.ByTime() {
		first = "Kỳ"
	}
	sh := xlsx.Sheet{Name: "Bán hàng theo " + strings.ToLower(v.DimLabel()), Notes: v.filterNotes(v.ByTime()),
		Cols: []xlsx.Col{{Label: first}}}
	if b.Query.Q != "" {
		sh.Notes = append(sh.Notes, "Tìm: "+b.Query.Q)
	}
	if v.ByProduct() {
		sh.Cols = append(sh.Cols, xlsx.Col{Label: "Số lượng", Kind: xlsx.Qty}, xlsx.Col{Label: "Đơn vị"})
	}
	sh.Cols = append(sh.Cols, xlsx.Col{Label: "Số đơn", Kind: xlsx.Qty}, xlsx.Col{Label: "Doanh thu", Kind: xlsx.Money},
		xlsx.Col{Label: "Giá vốn", Kind: xlsx.Money}, xlsx.Col{Label: "Lãi gộp", Kind: xlsx.Money}, xlsx.Col{Label: "% lãi", Kind: xlsx.Pct})
	row := func(r reports.ByRow, label string, total bool) []any {
		out := []any{label}
		if v.ByProduct() {
			if total {
				out = append(out, nil, nil)
			} else {
				q, _ := strconv.ParseFloat(r.Qty, 64)
				out = append(out, q, r.Unit)
			}
		}
		return append(out, r.Orders, r.Revenue, r.Cost, r.Gross, ratio(r.Gross, r.Revenue-r.NoCostRevenue))
	}
	for _, r := range b.Rows {
		sh.Rows = append(sh.Rows, row(r, r.Label, false))
	}
	sh.Rows = append(sh.Rows, row(b.Total, "Cộng", true))
	return sh
}

func expensesSheet(v *reportView) xlsx.Sheet {
	e := v.Expenses
	sh := xlsx.Sheet{Name: "Chi phí", Notes: v.filterNotes(false),
		Cols: []xlsx.Col{{Label: "Loại chi"}, {Label: "Số phiếu", Kind: xlsx.Qty}, {Label: "Tiền", Kind: xlsx.Money}, {Label: "Tỷ lệ", Kind: xlsx.Pct}}}
	if e.IgnoredFilter {
		sh.Notes = append(sh.Notes, "Ô lọc khách, thầu, nhóm, món, người bán không áp cho chi phí.")
	}
	sh.Notes = append(sh.Notes, "Doanh thu cùng kỳ: "+money.Format(e.Revenue)+" · Chi phí so doanh thu: "+e.RevenuePct())
	for _, r := range e.Rows {
		sh.Rows = append(sh.Rows, []any{r.Name, r.Count, r.Amount, ratio(r.Amount, e.Total)})
	}
	sh.Rows = append(sh.Rows, []any{"Cộng", nil, e.Total, nil})
	return sh
}

func cashSheet(v *reportView) xlsx.Sheet {
	c := v.Cash
	fund := "Tất cả các quỹ (không tính chuyển quỹ là thu, chi)"
	for _, f := range v.Funds {
		if f.On && f.Value != "" {
			fund = f.Label
		}
	}
	sh := xlsx.Sheet{Name: "Sổ quỹ", Notes: []string{"Từ ngày " + v.F.From.Format("02/01/2006") + " đến " + v.F.To.Format("02/01/2006") +
		" · Quỹ: " + fund, "Tồn đầu kỳ: " + money.Format(c.Opening)},
		Cols: []xlsx.Col{{Label: "Ngày", Kind: xlsx.Date}, {Label: "Thu", Kind: xlsx.Money}, {Label: "Chi", Kind: xlsx.Money},
			{Label: "Tồn cuối ngày", Kind: xlsx.Money}}}
	for _, d := range c.Days {
		sh.Rows = append(sh.Rows, []any{d.Day, d.In, d.Out, d.Closing})
	}
	sh.Rows = append(sh.Rows, []any{"Cộng", c.In, c.Out, nil})
	return sh
}

func debtsSheet(v *reportView) xlsx.Sheet {
	d := v.Debts
	sh := xlsx.Sheet{Name: "Công nợ theo tuổi", Notes: []string{"Theo " + strings.ToLower(debtByLabel[d.By]) + " · tính tới " +
		v.Now.Format("02/01/2006")},
		Cols: []xlsx.Col{{Label: debtByLabel[d.By]}, {Label: "0–30 ngày", Kind: xlsx.Money}, {Label: "31–60 ngày", Kind: xlsx.Money},
			{Label: "61–90 ngày", Kind: xlsx.Money}, {Label: "Trên 90 ngày", Kind: xlsx.Money}, {Label: "Cộng", Kind: xlsx.Money}}}
	for _, r := range append(append([]reports.DebtRow(nil), d.Rows...), d.Total) {
		sh.Rows = append(sh.Rows, []any{r.Label, r.B30, r.B60, r.B90, r.Over, r.Total})
	}
	return sh
}
