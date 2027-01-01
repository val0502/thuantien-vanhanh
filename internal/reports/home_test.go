package reports_test

import (
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/reports"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// homeNow: thứ hai 28/12/2026 15:00.
var homeNow = time.Date(2026, 12, 28, 15, 0, 0, 0, vn)

// sellAt bán n cây SH-2X4-12 giá p, giá vốn bình quân lúc bán cost.
func (f *fx) sellAt(at time.Time, u *auth.User, n, p, cost int64) *sales.Order {
	f.t.Helper()
	f.setCost(f.pa, cost)
	o, err := sales.Create(f.ctx, f.tx, u, at, sales.OrderInput{Cash: n * p, Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal(itoa(n)), Price: price(p)}}})
	if err != nil {
		f.t.Fatal(err)
	}
	return o
}

func (f *fx) home(u *auth.User, period string) *reports.Home {
	f.t.Helper()
	h, err := reports.LoadHome(f.ctx, f.tx, u, homeNow, period)
	if err != nil {
		f.t.Fatal(err)
	}
	return h
}

func todoKeys(h *reports.Home) string {
	var out []string
	for _, x := range h.Todos {
		out = append(out, x.Key+">"+x.Href)
	}
	return strings.Join(out, " ")
}

// specs/010-bao-cao câu chuyện 1.1–1.3, T10 [QT-03]: hôm nay 3 đơn (1.000.000/800.000, 2.000.000/1.500.000,
// 500.000/400.000) và 1 đơn hủy 9.000.000: doanh thu 3.500.000, lãi gộp 800.000 (22,9%), 3 đơn; thứ hai tuần trước
// 2.800.000 → "▲ 25%"; tháng này tính từ ngày 1, có lợi nhuận tạm tính; 14 ngày; hàng bán chạy.
func TestQT10_1_TrangChinh_So(t *testing.T) {
	f := newFx(t)
	f.sellAt(time.Date(2026, 12, 21, 10, 0, 0, 0, vn), f.owner, 28, 100000, 70000) // tuần trước: 2.800.000, lãi 840.000
	f.sellAt(homeNow.Add(-5*time.Hour), f.owner, 10, 100000, 80000)
	f.sellAt(homeNow.Add(-4*time.Hour), f.owner, 20, 100000, 75000)
	f.sellAt(homeNow.Add(-3*time.Hour), f.cashier, 10, 50000, 40000)
	gone := f.sellAt(homeNow.Add(-2*time.Hour), f.owner, 90, 100000, 40000)
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, homeNow.Add(-time.Hour), gone.ID, sales.CancelInput{Reason: "ghi nhầm", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	f.payout(time.Date(2026, 12, 10, 9, 0, 0, 0, vn), "expense", "Xăng", 100000, false)

	h := f.home(f.owner, "day")
	if !h.Full || h.Now.Revenue != 3500000 || h.Now.Gross != 800000 || h.Now.Orders != 3 || h.Now.GrossPct() != "22,9%" {
		t.Errorf("hôm nay: %+v", h.Now)
	}
	if h.Prev.Revenue != 2800000 || h.Change() != "▲ 25%" || !strings.Contains(h.CompareLabel, "21/12") {
		t.Errorf("so tuần trước: %+v %q %q", h.Prev, h.Change(), h.CompareLabel)
	}
	if h.ShowProfit {
		t.Error("hôm nay không có lợi nhuận tạm tính")
	}
	m := f.home(f.owner, "month")
	if m.Now.Revenue != 6300000 || m.Now.Gross != 1640000 || !m.ShowProfit || m.Profit != 1540000 || m.Prev.Revenue != 0 || m.Change() != "" {
		t.Errorf("tháng này: %+v lợi nhuận %d, so %+v %q", m.Now, m.Profit, m.Prev, m.Change())
	}
	if !strings.Contains(m.CompareLabel, "1/11") || !strings.Contains(m.CompareLabel, "28/11") {
		t.Errorf("so cùng kỳ tháng trước: %q", m.CompareLabel)
	}
	if len(h.Days) != 14 || h.Days[13].Revenue != 3500000 || h.Days[6].Revenue != 2800000 || h.Days[0].Label != "15/12" {
		t.Errorf("14 ngày: %d ngày, %+v", len(h.Days), h.Days)
	}
	if len(h.Top) != 1 || h.Top[0].Key != f.pa || h.Top[0].Revenue != 3500000 {
		t.Errorf("bán chạy hôm nay: %+v", h.Top)
	}
	if p := (reports.Home{Now: reports.HomeNumbers{Revenue: 900}, Prev: reports.HomeNumbers{Revenue: 1000}}).Change(); p != "▼ 10%" {
		t.Errorf("giảm: %q", p)
	}
}

// Câu chuyện 1.4, 1.5: việc cần để ý chỉ hiện việc đang có, mở đúng trang; người không có quyền quỹ thì không có ô
// quỹ, không có dòng chốt quỹ.
func TestQT10_1_TrangChinh_ViecCanDeY(t *testing.T) {
	f := newFx(t)
	h := f.home(f.owner, "day")
	if len(h.Todos) != 0 || h.Funds == nil {
		t.Errorf("chưa có việc: %s; quỹ %+v", todoKeys(h), h.Funds)
	}
	f.sellAt(time.Date(2026, 12, 27, 10, 0, 0, 0, vn), f.owner, 1, 100000, 30000) // hôm qua có thu tiền mặt, chưa chốt
	for i, veh := range []bool{true, false} {
		o := f.sellAt(homeNow.Add(-time.Duration(3-i)*time.Hour), f.owner, 1, 100000, 30000)
		if _, err := f.tx.Exec(f.ctx, `INSERT INTO deliveries (order_id, method, address, phone, ship_date) VALUES ($1, 'own', 'Ấp 1', '0900000000', '2026-12-28')`, o.ID); err != nil {
			t.Fatal(err)
		}
		var vid any
		if veh {
			if err := f.tx.QueryRow(f.ctx, `INSERT INTO vehicles (plate) VALUES ('67C-000.01') RETURNING id`).Scan(&vid); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := f.tx.Exec(f.ctx, `INSERT INTO delivery_trips (order_id, vehicle_id) VALUES ($1, $2)`, o.ID, vid); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE product_stock SET qty = -3 WHERE product_id = $1`, f.pb); err != nil {
		t.Fatal(err)
	}
	h = f.home(f.owner, "day")
	if got := todoKeys(h); got != "deliveries>/deliveries close>/cash/close negative>/products?stock=neg" {
		t.Errorf("việc cần để ý: %q", got)
	}
	if !strings.Contains(h.Todos[0].Text, "2 đơn chờ giao hôm nay") || !strings.Contains(h.Todos[0].Text, "1 đơn chưa xếp xe") ||
		!strings.Contains(h.Todos[1].Text, "27/12") || !strings.Contains(h.Todos[2].Text, "1 hàng âm kho") {
		t.Errorf("chữ: %+v", h.Todos)
	}
	ql := &auth.User{ID: f.owner.ID, Username: "ql", Active: true, Perms: map[auth.Perm]bool{auth.PermViewReports: true, auth.PermSell: true, auth.PermView: true}}
	q := f.home(ql, "day")
	if q.Funds != nil || strings.Contains(todoKeys(q), "close") || !strings.Contains(todoKeys(q), "deliveries") || q.Debts != nil {
		t.Errorf("quản lý không có quyền quỹ, công nợ: quỹ %+v, nợ %+v, việc %q", q.Funds, q.Debts, todoKeys(q))
	}
}

// T11: người không có "Xem báo cáo" thấy bản rút gọn: đơn mình bán hôm nay, tiền mình thu, két theo sổ (khi có quyền
// Lập phiếu thu chi), việc của mình; không có lãi, không có công nợ tổng.
func TestQT10_1_TrangChinh_RutGon(t *testing.T) {
	f := newFx(t)
	f.sellAt(homeNow.Add(-3*time.Hour), f.cashier, 2, 100000, 30000)
	f.sellAt(homeNow.Add(-2*time.Hour), f.owner, 5, 100000, 30000)
	if _, err := sales.NewDraft(f.ctx, f.tx, f.cashier, homeNow); err != nil {
		t.Fatal(err)
	}
	h := f.home(f.cashier, "day")
	if h.Full || h.Mine == nil || h.Mine.Orders != 1 || h.Mine.Cash != 200000 || h.Mine.Transfer != 0 || h.Days != nil || h.Top != nil || h.Debts != nil {
		t.Errorf("rút gọn: %+v %+v", h, h.Mine)
	}
	if h.Mine.Drawer == nil || *h.Mine.Drawer != 700000 {
		t.Errorf("két theo sổ (thu ngân có Lập phiếu thu chi): %v", h.Mine.Drawer)
	}
	if got := todoKeys(h); !strings.Contains(got, "drafts>/sell") || !strings.Contains(got, "close_today>/cash/close") {
		t.Errorf("việc của mình: %q", got)
	}
}

// Câu chuyện 1.7 (ghi khi làm 28/12/2026): thủ kho (Kiểm kho, không Bán hàng) thấy bản rút gọn có hàng âm kho và phiếu
// kiểm đang làm; không có việc bán hàng, không có két.
func TestQT10_1_TrangChinh_ThuKho(t *testing.T) {
	f := newFx(t)
	if _, err := f.tx.Exec(f.ctx, `UPDATE product_stock SET qty = -3 WHERE product_id = $1`, f.pb); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO stock_counts (code, scope, created_by) VALUES ('KK000901', 'Kệ sắt', $1)`, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	tk := &auth.User{ID: f.cashier.ID, Username: "tk", Active: true, Perms: map[auth.Perm]bool{auth.PermView: true, auth.PermCount: true}}
	h := f.home(tk, "day")
	if got := todoKeys(h); got != "negative>/products?stock=neg counts_open>/counts" || h.Mine.Drawer != nil {
		t.Errorf("thủ kho: %q, két %v", got, h.Mine.Drawer)
	}
	if got := todoKeys(f.home(f.cashier, "day")); strings.Contains(got, "negative") || strings.Contains(got, "counts") {
		t.Errorf("thu ngân không có việc kho: %q", got)
	}
}

// Review 010: ô "quá 90 ngày" của trang chính tính theo từng đơn, khớp cột "Trên 90 ngày" của báo cáo Công nợ theo tuổi
// (một khách có đơn nợ 120 ngày và đơn nợ 10 ngày: chỉ đơn 120 ngày là quá 90 ngày).
func TestQT10_1_TrangChinh_NoQua90KhopBaoCao(t *testing.T) {
	f := newFx(t)
	owe := func(at time.Time, amount int64) {
		t.Helper()
		if _, err := sales.Create(f.ctx, f.tx, f.owner, at, sales.OrderInput{CustomerID: f.cust,
			Lines: []sales.LineInput{{ProductID: f.pa, Qty: units.MustDecimal("1"), Price: price(amount)}}}); err != nil {
			t.Fatal(err)
		}
	}
	owe(homeNow.AddDate(0, 0, -120), 300000)
	owe(homeNow.AddDate(0, 0, -10), 200000)
	h, err := reports.LoadHome(f.ctx, f.tx, f.owner, homeNow, "day")
	if err != nil {
		t.Fatal(err)
	}
	aging, err := reports.DebtAging(f.ctx, f.tx, homeNow, reports.DebtByCustomer)
	if err != nil {
		t.Fatal(err)
	}
	if h.Debts == nil || h.Debts.Customers != 500000 || h.Debts.Over90 != 300000 || h.Debts.Over90 != aging.Total.Over {
		t.Errorf("trang chính %+v, báo cáo trên 90 ngày %d", h.Debts, aging.Total.Over)
	}
}
