package reports

import (
	"context"
	"fmt"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/cashbook"
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/purchasing"
)

// Trang chính (specs/010-bao-cao câu chuyện 1, T10, T11) [QT-03]: người có "Xem báo cáo" thấy bản đầy đủ; người
// khác thấy bản rút gọn (việc của mình hôm nay, không có lãi, không có công nợ tổng).

// HomeNumbers là số bán hàng của một khoảng.
type HomeNumbers struct {
	Revenue       int64
	Gross         int64
	NoCostRevenue int64
	Orders        int
}

// GrossPct như ProfitRow.GrossPct.
func (n HomeNumbers) GrossPct() string { return Pct(n.Gross, n.Revenue-n.NoCostRevenue) }

// HomeDebts là công nợ trên trang chính (quyền "Xem công nợ").
type HomeDebts struct {
	Customers     int64
	Over90        int64
	Over90Count   int
	Suppliers     int64
	SupplierCount int
}

// HomeMine là bản rút gọn: việc của người đang xem hôm nay.
type HomeMine struct {
	Orders     int    // đơn mình bán hôm nay (không tính đơn hủy)
	Deliveries int    // trong đó có giao
	Cash       int64  // tiền mặt mình thu hôm nay
	Transfer   int64  // chuyển khoản mình thu hôm nay
	Drawer     *int64 // két theo sổ (quyền Lập phiếu thu chi hoặc Quản lý quỹ)
}

// Todo là một dòng "Việc cần để ý".
type Todo struct {
	Key, Tag, Text, Href string
	Bad                  bool // việc gấp (tô đỏ)
}

// Home là số liệu trang chính.
type Home struct {
	Full         bool
	Period       string // "day" (Hôm nay) hoặc "month" (Tháng này)
	Today        time.Time
	Now, Prev    HomeNumbers
	CompareLabel string
	ShowProfit   bool  // tháng này: có lợi nhuận tạm tính
	Profit       int64 // lãi gộp − chi phí đã ghi + thu khác (tháng này)
	Funds        *cashbook.Summary
	Debts        *HomeDebts
	Days         []ProfitRow // 14 ngày gần nhất
	Top          []ByRow     // 5 hàng bán chạy trong khoảng đang xem
	Todos        []Todo
	Mine         *HomeMine
}

// Change là "▲ 25%", "▼ 10%" so với khoảng trước; "" khi khoảng trước không bán.
func (h Home) Change() string {
	if h.Prev.Revenue <= 0 {
		return ""
	}
	d := h.Now.Revenue - h.Prev.Revenue
	pct := (d*100 + h.Prev.Revenue/2) / h.Prev.Revenue
	if d < 0 {
		pct = -((-d*100 + h.Prev.Revenue/2) / h.Prev.Revenue)
		return fmt.Sprintf("▼ %d%%", -pct)
	}
	return fmt.Sprintf("▲ %d%%", pct)
}

var weekdayVN = [...]string{"chủ nhật", "thứ hai", "thứ ba", "thứ tư", "thứ năm", "thứ sáu", "thứ bảy"}

func dm(t time.Time) string { return fmt.Sprintf("%d/%d", t.Day(), t.Month()) }

// LoadHome đọc số liệu trang chính cho u lúc now; period "month" là tháng này, còn lại là hôm nay.
func LoadHome(ctx context.Context, c db.Conn, u *auth.User, now time.Time, period string) (*Home, error) {
	today := Today(now)
	h := &Home{Today: today, Period: "day", Full: auth.Can(u, auth.PermViewReports)}
	if !h.Full {
		return h, loadMine(ctx, c, u, now, h)
	}
	cur := Filter{From: today, To: today, Grain: Day}
	prev := Filter{From: today.AddDate(0, 0, -7), To: today.AddDate(0, 0, -7), Grain: Day}
	h.CompareLabel = "so với " + weekdayVN[prev.From.Weekday()] + " " + dm(prev.From)
	if period == "month" {
		h.Period, h.ShowProfit = "month", true
		cur = Filter{From: today.AddDate(0, 0, 1-today.Day()), To: today, Grain: Month}
		ps := cur.From.AddDate(0, -1, 0)
		pe := ps.AddDate(0, 0, today.Day()-1)
		if last := cur.From.AddDate(0, 0, -1); pe.After(last) {
			pe = last
		}
		prev = Filter{From: ps, To: pe, Grain: Month}
		h.CompareLabel = "so với " + dm(ps) + " – " + dm(pe)
	}
	var err error
	if h.Now, err = numbers(ctx, c, cur); err != nil {
		return nil, err
	}
	if h.Prev, err = numbers(ctx, c, prev); err != nil {
		return nil, err
	}
	if h.ShowProfit {
		p, err := Profit(ctx, c, cur)
		if err != nil {
			return nil, err
		}
		h.Profit = p.Total.Profit
	}
	days, err := Profit(ctx, c, Filter{From: today.AddDate(0, 0, -13), To: today, Grain: Day})
	if err != nil {
		return nil, err
	}
	h.Days = days.Rows
	top, err := By(ctx, c, cur, ByQuery{Dim: DimProduct, Measure: MRevenue})
	if err != nil {
		return nil, err
	}
	h.Top = top.Top
	if len(h.Top) > 5 {
		h.Top = h.Top[:5]
	}
	if auth.Can(u, auth.PermManageCash) {
		if h.Funds, err = cashbook.Balances(ctx, c, u); err != nil {
			return nil, err
		}
	}
	if auth.Can(u, auth.PermViewDebts) {
		if h.Debts, err = loadDebts(ctx, c, now); err != nil {
			return nil, err
		}
	}
	return h, loadTodos(ctx, c, u, now, h)
}

func numbers(ctx context.Context, c db.Conn, f Filter) (HomeNumbers, error) {
	r, err := By(ctx, c, f, ByQuery{Dim: DimTime, Measure: MRevenue})
	if err != nil {
		return HomeNumbers{}, err
	}
	t := r.Total
	return HomeNumbers{Revenue: t.Revenue, Gross: t.Gross, NoCostRevenue: t.NoCostRevenue, Orders: t.Orders}, nil
}

func loadDebts(ctx context.Context, c db.Conn, now time.Time) (*HomeDebts, error) {
	d := &HomeDebts{}
	list, err := customers.Debtors(ctx, c, "", false)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		d.Customers += x.Debt
	}
	// Quá 90 ngày tính theo từng đơn, cùng cách với báo cáo Công nợ theo tuổi (khớp cột "Trên 90 ngày").
	aging, err := DebtAging(ctx, c, now, DebtByCustomer)
	if err != nil {
		return nil, err
	}
	d.Over90 = aging.Total.Over
	for _, r := range aging.Rows {
		if r.Over > 0 {
			d.Over90Count++
		}
	}
	sup, err := purchasing.SupplierDebts(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, x := range sup {
		d.Suppliers += x.Debt
		d.SupplierCount++
	}
	return d, nil
}

// loadTodos: "Việc cần để ý" (T10): chỉ việc đang có và người xem có quyền làm.
func loadTodos(ctx context.Context, c db.Conn, u *auth.User, now time.Time, h *Home) error {
	today := h.Today
	day := today.Format("2006-01-02")
	if auth.Can(u, auth.PermSell) {
		var n, free int
		if err := c.QueryRow(ctx, waitingSQL+` SELECT count(*), count(*) FILTER (WHERE NOT assigned) FROM w`, day, nil).Scan(&n, &free); err != nil {
			return err
		}
		if n > 0 {
			text := fmt.Sprintf("%d đơn chờ giao hôm nay", n)
			if free > 0 {
				text += fmt.Sprintf(", %d đơn chưa xếp xe", free)
			}
			h.Todos = append(h.Todos, Todo{Key: "deliveries", Tag: "giao", Text: text, Href: "/deliveries"})
		}
		if err := c.QueryRow(ctx, `SELECT count(*) FROM bookings WHERE status = 'open' AND ship_date = $1::date + 1`, day).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			h.Todos = append(h.Todos, Todo{Key: "bookings", Tag: "đơn đặt", Text: fmt.Sprintf("%d đơn đặt hẹn giao ngày mai", n), Href: "/sales"})
		}
	}
	if auth.Can(u, auth.PermManageCash) {
		yest := today.AddDate(0, 0, -1)
		var open bool
		if err := c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cash_entries WHERE is_cash AND NOT voided AND report_day(at) = $1::date)
				AND NOT EXISTS (SELECT 1 FROM cash_closings WHERE day = $1::date)`, yest.Format("2006-01-02")).Scan(&open); err != nil {
			return err
		}
		if open {
			h.Todos = append(h.Todos, Todo{Key: "close", Tag: "quỹ", Text: "Hôm qua " + dm(yest) + " chưa chốt quỹ tiền mặt", Href: "/cash/close", Bad: true})
		}
	}
	if auth.Can(u, auth.PermView) {
		if err := negativeTodo(ctx, c, h); err != nil {
			return err
		}
	}
	if auth.Can(u, auth.PermApproveCount) {
		var n int
		if err := c.QueryRow(ctx, `SELECT count(*) FROM stock_counts WHERE status = 'waiting'`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			h.Todos = append(h.Todos, Todo{Key: "counts", Tag: "kiểm kho", Text: fmt.Sprintf("%d phiếu kiểm chờ duyệt", n), Href: "/counts"})
		}
	}
	if h.Debts != nil && h.Debts.Over90Count > 0 {
		h.Todos = append(h.Todos, Todo{Key: "debts90", Tag: "nợ", Bad: true, Href: "/debts",
			Text: fmt.Sprintf("%d khách nợ quá 90 ngày, tổng %s", h.Debts.Over90Count, money.Format(h.Debts.Over90))})
	}
	return nil
}

// waitingSQL: đơn chờ giao ngày $1 (chưa giao xong, đơn chưa hủy), $2 = người bán (NULL: mọi người); assigned: đã xếp
// xe (xe nhà) hoặc đã có bên chở (xe ngoài).
const waitingSQL = `WITH w AS (
	SELECT d.order_id, (CASE d.method WHEN 'own' THEN t.vehicle_id IS NOT NULL ELSE coalesce(t.carrier, '') <> '' END) AS assigned
	  FROM deliveries d JOIN sale_orders o ON o.id = d.order_id LEFT JOIN delivery_trips t ON t.order_id = d.order_id
	 WHERE d.ship_date = $1::date AND o.status <> 'cancelled' AND coalesce(t.step, 'waiting') <> 'delivered'
	   AND ($2::bigint IS NULL OR o.seller_id = $2))`

// loadMine: bản rút gọn (T11).
func loadMine(ctx context.Context, c db.Conn, u *auth.User, now time.Time, h *Home) error {
	m := &HomeMine{}
	h.Mine = m
	day := h.Today.Format("2006-01-02")
	if err := c.QueryRow(ctx, `SELECT count(*), count(d.order_id) FROM sale_orders o LEFT JOIN deliveries d ON d.order_id = o.id
			WHERE o.seller_id = $1 AND o.status <> 'cancelled' AND report_day(o.created_at) = $2::date`, u.ID, day).Scan(&m.Orders, &m.Deliveries); err != nil {
		return err
	}
	if err := c.QueryRow(ctx, `SELECT coalesce(sum(amount) FILTER (WHERE is_cash), 0), coalesce(sum(amount) FILTER (WHERE NOT is_cash), 0)
			FROM cash_entries WHERE actor_id = $1 AND amount > 0 AND NOT voided AND kind NOT IN ('transfer_in', 'other_in')
			  AND report_day(at) = $2::date`, u.ID, day).Scan(&m.Cash, &m.Transfer); err != nil {
		return err
	}
	canCash := auth.Can(u, auth.PermCashSlip) || auth.Can(u, auth.PermManageCash)
	if canCash {
		sum, err := cashbook.Balances(ctx, c, u)
		if err != nil {
			return err
		}
		for _, f := range sum.Funds {
			if f.Fund.Cash {
				v := f.Amount
				m.Drawer = &v
			}
		}
	}
	if auth.Can(u, auth.PermSell) {
		var n int
		if err := c.QueryRow(ctx, `SELECT count(*) FROM sale_drafts WHERE created_by = $1 AND status = 'open'`, u.ID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			h.Todos = append(h.Todos, Todo{Key: "drafts", Tag: "nháp", Text: fmt.Sprintf("%d đơn nháp đang dở", n), Href: "/sell"})
		}
		if err := c.QueryRow(ctx, waitingSQL+` SELECT count(*) FROM w`, day, u.ID).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			h.Todos = append(h.Todos, Todo{Key: "mine_deliveries", Tag: "giao", Text: fmt.Sprintf("%d đơn của bạn chờ giao hôm nay", n), Href: "/deliveries"})
		}
	}
	if auth.Can(u, auth.PermCount) { // thủ kho (ghi khi làm câu chuyện 1.7)
		if err := negativeTodo(ctx, c, h); err != nil {
			return err
		}
		var n int
		if err := c.QueryRow(ctx, `SELECT count(*) FROM stock_counts WHERE status = 'open'`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			h.Todos = append(h.Todos, Todo{Key: "counts_open", Tag: "kiểm kho", Text: fmt.Sprintf("%d phiếu kiểm đang làm", n), Href: "/counts"})
		}
	}
	if canCash {
		closed, err := cashbook.TodayClosing(ctx, c, now)
		if err != nil {
			return err
		}
		if closed == nil {
			h.Todos = append(h.Todos, Todo{Key: "close_today", Tag: "quỹ", Text: "Cuối ngày nhớ chốt quỹ tiền mặt", Href: "/cash/close"})
		}
	}
	return nil
}

// negativeTodo: dòng "hàng âm kho" khi có.
func negativeTodo(ctx context.Context, c db.Conn, h *Home) error {
	var n int
	if err := c.QueryRow(ctx, `SELECT count(*) FROM product_stock s JOIN products p ON p.id = s.product_id WHERE s.qty < 0 AND p.deleted_at IS NULL`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		h.Todos = append(h.Todos, Todo{Key: "negative", Tag: "kho", Text: fmt.Sprintf("%d hàng âm kho (bán nhiều hơn số đã nhập)", n), Href: "/products?stock=neg"})
	}
	return nil
}
