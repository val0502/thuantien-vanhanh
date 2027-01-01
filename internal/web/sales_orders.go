package web

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/textnorm"
)

// Trang Đơn hàng (tiêu chí 9.3–9.12, bản vẽ 7, giao-dien.md "Danh sách đơn"; T103). GET /sales với tham số
// mới; địa chỉ cũ của trang tạm (from, to, status, product không kèm tham số mới) vẫn ra trang tạm cũ
// (contracts/man-hinh.md).

type timeOpt struct{ Value, Label string }

// timeGroups là danh sách mốc thời gian theo nhóm (khung "Tháng này ›").
var timeGroups = []struct {
	Label string
	Opts  []timeOpt
}{
	{"Theo ngày", []timeOpt{{sales.TimeToday, "Hôm nay"}, {sales.TimeYesterday, "Hôm qua"}}},
	{"Theo tuần", []timeOpt{{sales.TimeWeek, "Tuần này"}, {sales.TimeLastWeek, "Tuần trước"}, {sales.Time7Days, "7 ngày qua"}}},
	{"Theo tháng", []timeOpt{{sales.TimeMonth, "Tháng này"}, {sales.TimeLastMonth, "Tháng trước"}, {sales.Time30Days, "30 ngày qua"}}},
	{"Khác", []timeOpt{{sales.TimeYear, "Năm nay"}, {sales.TimeAny, "Toàn thời gian"}}},
}

func timeLabel(v string) string {
	for _, g := range timeGroups {
		for _, o := range g.Opts {
			if o.Value == v {
				return o.Label
			}
		}
	}
	return ""
}

type orderChip struct{ Key, Label, Value string }

type orderPageData struct {
	XLSX       string        // nút "Xuất Excel" (010 câu chuyện 6.1)
	Detail     template.HTML // khung chi tiết mở sẵn (xem=, tiêu chí 9.13)
	Q          sales.DocQuery
	Preset     string // mốc của chấm tròn trên (giữ cả khi đang dùng khoảng ngày)
	Range      bool
	From, To   string // YYYY-MM-DD
	RangeLabel string
	List       *sales.DocList
	Error      string
	Hint       string
	Chips      []orderChip
	Sellers    []string
	FeeCol     bool               // hiện cột Xe thu (004 tiêu chí 3.5), ?xethu=1
	Vehicles   []delivery.Vehicle // lọc giao (004 câu chuyện 5)
	Couriers   []delivery.Courier
	Page       int
	Pages      int
	PrevURL    string
	NextURL    string
	TimeGroups any
	// Đơn đặt đang mở (005 tiêu chí 1.7): chưa có hóa đơn nên không nằm trong List; trang 1, theo ô Khách.
	Bookings     []booking.Open
	BookingCount int
}

func (d orderPageData) TimeLabel() string { return timeLabel(d.Preset) }
func (d orderPageData) Has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// isLegacySaleList: địa chỉ của trang tạm cũ (tiêu chí 9.1).
func isLegacySaleList(q url.Values) bool {
	for _, k := range []string{"f", "kind", "time", "tmode", "item", "note", "pay", "method"} {
		if q.Has(k) {
			return false
		}
	}
	for _, k := range []string{"from", "to", "status", "product"} {
		if q.Has(k) {
			return true
		}
	}
	return false
}

// saleOrders: GET /sales (trang Đơn hàng). Gọi bằng htmx thì chỉ trả phần bảng (block "orders_rows").
func (s *Server) saleOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := orderPageData{Page: 1, TimeGroups: timeGroups}
	dq := sales.DefaultDocQuery()
	if v := q.Get("kind"); v != "" {
		dq.Kind = v
	}
	d.Preset = sales.TimeMonth
	var errs []error
	if v := q.Get("time"); v != "" && v != sales.TimeRange {
		if timeLabel(v) == "" {
			errs = append(errs, errors.New("Mốc thời gian "+strconv.Quote(v)+" sai"))
		} else {
			d.Preset = v
		}
	}
	d.Range = q.Get("tmode") == "range" || q.Get("time") == sales.TimeRange
	d.From, d.To = q.Get("from"), q.Get("to")
	dq.Time = d.Preset
	if d.Range {
		dq.Time = sales.TimeRange
		f, err1 := parseDay(d.From)
		t, err2 := parseDay(d.To)
		if d.From == "" || d.To == "" {
			err1 = errors.New("Chọn đủ từ ngày, đến ngày")
		}
		errs = append(errs, err1, err2)
		dq.From, dq.To = f, t
		if err1 == nil && err2 == nil {
			d.RangeLabel = f.Format("02/01/2006") + " – " + t.Format("02/01/2006")
		}
	}
	dq.Code, dq.Item, dq.Note, dq.Seller, dq.Cust = q.Get("code"), q.Get("item"), q.Get("note"), q.Get("seller"), q.Get("cust")
	dq.Pay, dq.Method = q["pay"], q["method"]
	dq.Backdated = q.Get("lui") == "1"
	dq.Ship, dq.Steps = q["ship"], q["step"]
	d.FeeCol = q.Get("xethu") == "1"
	for _, f := range []struct {
		key, what string
		to        *int64
	}{{"xe", "Xe", &dq.Vehicle}, {"nguoi", "Người đi giao", &dq.Courier}} {
		if v := q.Get(f.key); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 1 {
				errs = append(errs, errors.New(f.what+" "+strconv.Quote(v)+" sai"))
			}
			*f.to = n
		}
	}
	if q.Has("f") || q.Has("status") { // form đã gửi: không tick trạng thái nào = không lọc
		dq.Status = q["status"]
	}
	if p := q.Get("page"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > maxPage {
			errs = append(errs, errors.New("trang "+strconv.Quote(p)+" sai"))
		}
		d.Page = n
	}
	dq.Page = d.Page
	d.Q = dq
	for _, c := range []orderChip{{"item", "Hàng", dq.Item}, {"cust", "Khách", dq.Cust}, {"note", "Ghi chú", dq.Note}} {
		if strings.TrimSpace(c.Value) != "" {
			d.Chips = append(d.Chips, c)
		}
	}
	if dq.Backdated {
		d.Chips = append(d.Chips, orderChip{"lui", "Đơn lùi ngày", "có"})
	}
	if strings.TrimSpace(dq.Code) != "" {
		d.Hint = "Đang tìm theo mã đơn: bỏ qua Thời gian, Loại, Trạng thái"
	}
	rows, err := s.DB.Query(r.Context(), `SELECT username FROM users WHERE username <> 'he_thong' ORDER BY username`)
	if err == nil {
		for rows.Next() {
			var u string
			if rows.Scan(&u) == nil {
				d.Sellers = append(d.Sellers, u)
			}
		}
		rows.Close()
	}
	if d.Vehicles, err = delivery.Vehicles(r.Context(), s.DB, false); err != nil {
		s.serverError(w, "đọc xe", err)
		return
	}
	if d.Couriers, err = delivery.Couriers(r.Context(), s.DB, false); err != nil {
		s.serverError(w, "đọc người đi giao", err)
		return
	}
	if wantXLSX(r) {
		if err := errors.Join(errs...); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		s.exportOrders(w, r, dq, d.FeeCol)
		return
	}
	d.XLSX = xlsxHref(r)
	status := http.StatusOK
	if err := errors.Join(errs...); err != nil {
		d.Error = err.Error()
	} else {
		list, err := sales.SearchDocs(r.Context(), s.DB, dq, s.Now())
		var ie *sales.InputError
		switch {
		case errors.As(err, &ie):
			d.Error = ie.Msg
		case err != nil:
			s.serverError(w, "tìm đơn", err)
			return
		default:
			d.List = list
		}
		if err == nil && d.Page <= 1 {
			if d.Bookings, d.BookingCount, err = booking.OpenList(r.Context(), s.DB, strings.TrimSpace(dq.Cust), 20); err != nil {
				s.serverError(w, "đọc đơn đặt", err)
				return
			}
		}
	}
	if d.Error != "" {
		status = http.StatusUnprocessableEntity
		if strings.HasPrefix(d.Error, "Mã đơn") {
			d.Hint = d.Error
		}
	}
	if d.List != nil {
		d.Pages = max(1, (d.List.Count+sales.DefaultPageSize-1)/sales.DefaultPageSize)
		pageURL := func(p int) string {
			v := url.Values{}
			for k, vs := range q {
				v[k] = vs
			}
			v.Set("page", strconv.Itoa(p))
			return "/sales?" + v.Encode()
		}
		if d.Page > 1 {
			d.PrevURL = pageURL(d.Page - 1)
		}
		if d.Page < d.Pages {
			d.NextURL = pageURL(d.Page + 1)
		}
	}
	// Quay lại (Back) luôn hỏi máy chủ: không lấy bản cũ trong bộ nhớ đệm, không lẫn phần bảng (htmx) với cả
	// trang cùng địa chỉ; trình duyệt cũng không điền lại ô tick cũ.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "HX-Request")
	if d.Error != "" {
		w.Header().Set("X-Orders-Error", "1") // orders.js: không ghi địa chỉ lỗi vào lịch sử
	}
	if r.Header.Get("HX-Request") == "true" {
		// htmx không thay phần bảng khi mã lỗi; lỗi ghi trong phần bảng, trả 200.
		s.renderBlock(w, r, http.StatusOK, "sale_orders", "orders_rows", "Đơn hàng", d)
		return
	}
	d.Detail = s.detailHTML(r, r.URL.Query().Get("xem"))
	s.render(w, r, status, "sale_orders", "Đơn hàng", d)
}

// markWords tô (<mark>) phần của text khớp các chữ của q, so không dấu (tiêu chí 9.7).
func markWords(text, q string) template.HTML {
	words := textnorm.Words(q)
	rs := []rune(text)
	if len(words) == 0 || len(rs) == 0 {
		return template.HTML(template.HTMLEscapeString(text))
	}
	// folded[i] là chữ đã bỏ dấu của rune i (một rune ra một rune, trừ khoảng trắng); pos ánh xạ về rune gốc.
	var folded []rune
	var pos []int
	for i, r := range rs {
		f := []rune(textnorm.Fold(string(r)))
		if len(f) != 1 {
			f = []rune{' '}
		}
		folded = append(folded, f[0])
		pos = append(pos, i)
	}
	on := make([]bool, len(rs))
	for _, w := range words {
		wr := []rune(w)
		for i := 0; i+len(wr) <= len(folded); i++ {
			if string(folded[i:i+len(wr)]) == w {
				for j := i; j < i+len(wr); j++ {
					on[pos[j]] = true
				}
			}
		}
	}
	var b strings.Builder
	for i, r := range rs {
		if on[i] && (i == 0 || !on[i-1]) {
			b.WriteString("<mark>")
		}
		b.WriteString(template.HTMLEscapeString(string(r)))
		if on[i] && (i == len(rs)-1 || !on[i+1]) {
			b.WriteString("</mark>")
		}
	}
	return template.HTML(b.String())
}

// orderItems viết các hàng của dòng, phần khớp ô Hàng được tô.
func orderItems(items []string, q string) template.HTML {
	var parts []string
	for _, it := range items {
		parts = append(parts, string(markWords(it, q)))
	}
	return template.HTML(strings.Join(parts, ", "))
}

// orderWhen: lúc của dòng (giờ Việt Nam).
func orderWhen(t time.Time) string { return t.In(vnZone).Format("02/01/2006 15:04") }
