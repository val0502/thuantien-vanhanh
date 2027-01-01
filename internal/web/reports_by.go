package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"thuantien/internal/reports"
)

// Trang "Bán hàng theo…" (specs/010-bao-cao câu chuyện 3, bản vẽ 17 tab 2) [QT-03]. Xem theo, số đo, ô tìm, dòng chọn
// nằm trên đường dẫn (theo, so, q, sel=id:màu); máy chủ tính và kiểm tối đa 8 (T8).

var dimLabel = map[reports.Dim]string{reports.DimTime: "Thời gian", reports.DimCustomer: "Khách", reports.DimContractor: "Thầu",
	reports.DimProduct: "Món hàng", reports.DimCategory: "Nhóm hàng", reports.DimSeller: "Người bán"}

var measureLabel = map[reports.Measure]string{reports.MRevenue: "Doanh thu", reports.MGross: "Lãi gộp", reports.MOrders: "Số đơn"}

var dimFind = map[reports.Dim]string{reports.DimCustomer: "Tìm khách: mã, tên, số điện thoại", reports.DimContractor: "Tìm thầu: mã, tên, số điện thoại",
	reports.DimProduct: "Tìm món hàng", reports.DimCategory: "Tìm nhóm hàng", reports.DimSeller: "Tìm người bán"}

var dimNoun = map[reports.Dim]string{reports.DimCustomer: "khách", reports.DimContractor: "thầu", reports.DimProduct: "món",
	reports.DimCategory: "nhóm", reports.DimSeller: "người bán"}

func (s *Server) reportBy(w http.ResponseWriter, r *http.Request) {
	v, status := s.reportFilter(r, "/reports/by")
	bq, err := reports.ParseBy(r.URL.Query())
	var fe *reports.FilterError
	if errors.As(err, &fe) {
		if v.Error == "" {
			v.Error = fe.Msg
		}
		status = http.StatusUnprocessableEntity
	}
	ctx := r.Context()
	if v.Opts, err = reports.FilterOptions(ctx, s.DB, v.F); err != nil {
		s.serverError(w, "đọc ô lọc báo cáo", err)
		return
	}
	if v.By, err = reports.By(ctx, s.DB, v.F, bq); err != nil {
		s.serverError(w, "tính báo cáo bán hàng theo", err)
		return
	}
	q := v.byValues(true, true)
	v.Hidden = append(v.Hidden, hiddenField{"theo", string(bq.Dim)}, hiddenField{"so", string(bq.Measure)})
	for _, x := range q["sel"] {
		v.Hidden = append(v.Hidden, hiddenField{"sel", x})
	}
	if status != http.StatusOK && isHX(r) {
		w.Header().Set("HX-Push-Url", "/reports/by?"+q.Encode()) // đường dẫn đã bỏ phần sai (vd dòng chọn thứ 9)
	}
	v.Chart = byChart(v.By)
	s.reportRender(w, r, status, "report_by", "Bán hàng theo…", v)
}

// byChart: theo thời gian → cột theo kỳ; chưa chọn → thanh ngang 10 cao nhất; có chọn → đường theo kỳ.
func byChart(b *reports.ByReport) *chartData {
	m := b.Query.Measure
	if b.Query.Dim == reports.DimTime {
		c := &chartData{Kind: "cols", Series: []chartSeries{{Name: measureLabel[m]}}}
		for _, x := range b.Rows {
			c.Labels = append(c.Labels, x.Label)
			c.Series[0].Values = append(c.Series[0].Values, x.Value(m))
		}
		return c
	}
	if len(b.Series) == 0 {
		c := &chartData{Kind: "hbars", Series: []chartSeries{{Name: measureLabel[m]}}}
		for _, x := range b.Top {
			c.Labels = append(c.Labels, x.Label)
			c.Series[0].Values = append(c.Series[0].Values, x.Value(m))
		}
		return c
	}
	c := &chartData{Kind: "lines"}
	for _, p := range b.Periods {
		c.Labels = append(c.Labels, p.Label)
	}
	for _, x := range b.Series {
		c.Series = append(c.Series, chartSeries{Name: x.Label, Color: x.Slot, Values: x.Values})
	}
	return c
}

// byValues là đường dẫn của trang: ô lọc, xem theo, số đo; withQ thêm ô tìm, withSel thêm dòng chọn.
func (v *reportView) byValues(withQ, withSel bool) url.Values {
	q := v.F.Values()
	b := v.By.Query
	q.Set("theo", string(b.Dim))
	q.Set("so", string(b.Measure))
	if withQ && b.Q != "" {
		q.Set("q", b.Q)
	}
	if withSel {
		for _, x := range b.Sel {
			q.Add("sel", fmt.Sprintf("%d:%d", x.ID, x.Slot))
		}
	}
	return q
}

type byLink struct {
	Label, Href string
	On          bool
}

// DimLinks: nút "Xem theo"; đổi xem theo thì bỏ chọn, bỏ tìm (câu chuyện 3.7).
func (v *reportView) DimLinks() []byLink {
	var out []byLink
	for _, d := range reports.Dims {
		q := v.byValues(false, false)
		q.Set("theo", string(d))
		out = append(out, byLink{dimLabel[d], "/reports/by?" + q.Encode(), d == v.By.Query.Dim})
	}
	return out
}

// MeasureLinks: nút số đo; giữ tìm, giữ chọn.
func (v *reportView) MeasureLinks() []byLink {
	var out []byLink
	for _, m := range reports.Measures {
		q := v.byValues(true, true)
		q.Set("so", string(m))
		out = append(out, byLink{measureLabel[m], "/reports/by?" + q.Encode(), m == v.By.Query.Measure})
	}
	return out
}

// RowHref: bấm dòng thì thêm (ô màu trống đầu tiên) hoặc bỏ dòng đó. Đã đủ 8 thì gửi màu 8 để máy chủ báo.
func (v *reportView) RowHref(row reports.ByRow) string {
	q := v.byValues(true, false)
	b := v.By.Query
	for _, x := range b.Sel {
		if x.ID != row.Key {
			q.Add("sel", fmt.Sprintf("%d:%d", x.ID, x.Slot))
		}
	}
	if row.Slot < 0 {
		slot := reports.NextSlot(b.Sel)
		if slot < 0 {
			slot = reports.MaxSel
		}
		q.Add("sel", strconv.FormatInt(row.Key, 10)+":"+strconv.Itoa(slot))
	}
	return "/reports/by?" + q.Encode()
}

// DimLabel, MeasureLabel, FindHint, NoMatch: chữ trên trang theo xem theo đang chọn.
func (v *reportView) DimLabel() string     { return dimLabel[v.By.Query.Dim] }
func (v *reportView) MeasureLabel() string { return measureLabel[v.By.Query.Measure] }
func (v *reportView) FindHint() string     { return dimFind[v.By.Query.Dim] }
func (v *reportView) NoMatch() string      { return "Không có " + dimNoun[v.By.Query.Dim] + " nào khớp" }
func (v *reportView) ByTime() bool         { return v.By.Query.Dim == reports.DimTime }
func (v *reportView) ByProduct() bool      { return v.By.Query.Dim == reports.DimProduct }

// ClearSelHref: "Bỏ chọn hết", giữ tìm.
func (v *reportView) ClearSelHref() string { return "/reports/by?" + v.byValues(true, false).Encode() }
