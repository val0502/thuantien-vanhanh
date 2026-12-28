package reports

import (
	"context"
	"fmt"
	"sort"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/cashbook"
	"thuantien/internal/db"
)

// Báo cáo Sổ quỹ, Công nợ (specs/010-bao-cao câu chuyện 5) [QT-03]: đọc sổ quỹ, công nợ của 009 để số khớp các trang đó.

// CashDay là thu, chi, tồn cuối một ngày.
type CashDay struct {
	Day     time.Time
	Label   string
	In, Out int64
	Closing int64
}

// CashReport là sổ quỹ theo ngày của một quỹ hoặc tất cả các quỹ.
type CashReport struct {
	All     bool // tất cả các quỹ: chuyển quỹ không tính là thu, chi
	Days    []CashDay
	In, Out int64
	Opening int64
}

// Closing là tồn cuối ngày cuối cùng (tồn đầu kỳ nếu không có ngày nào).
func (r *CashReport) Closing() int64 {
	if len(r.Days) == 0 {
		return r.Opening
	}
	return r.Days[len(r.Days)-1].Closing
}

// CashDaily đọc thu, chi, tồn cuối mỗi ngày từ from tới to (tối đa cashbook.MaxDays ngày); fund nil = tất cả các quỹ.
// Cần quyền xem sổ quỹ nhiều ngày (Quản lý quỹ) như trang Sổ quỹ.
func CashDaily(ctx context.Context, c db.Conn, u *auth.User, now time.Time, fund *cashbook.Fund, from, to time.Time) (*CashReport, error) {
	var funds []cashbook.Fund
	rep := &CashReport{All: fund == nil}
	if fund != nil {
		funds = []cashbook.Fund{*fund}
	} else {
		sum, err := cashbook.Balances(ctx, c, u)
		if err != nil {
			return nil, err
		}
		for _, x := range sum.Funds {
			funds = append(funds, x.Fund)
		}
	}
	for d := Today(from); !d.After(Today(to)); d = d.AddDate(0, 0, 1) {
		rep.Days = append(rep.Days, CashDay{Day: d, Label: fmt.Sprintf("%d/%d", d.Day(), d.Month())})
	}
	idx := map[time.Time]int{}
	for i, d := range rep.Days {
		idx[d.Day] = i
	}
	for _, fd := range funds {
		b, err := cashbook.Load(ctx, c, u, now, cashbook.Filter{Fund: fd, From: from, To: to})
		if err != nil {
			return nil, err
		}
		rep.Opening += b.Opening
		closing := make([]int64, len(rep.Days))
		bal, last := b.Opening, -1
		for _, e := range b.Entries {
			i, ok := idx[Today(e.At)]
			if !ok {
				continue
			}
			for last < i-1 { // ngày không có khoản: tồn như ngày trước
				last++
				closing[last] = bal
			}
			if !e.Voided {
				bal = e.Balance
				if e.Kind != "opening" && !(rep.All && (e.Kind == "transfer_in" || e.Kind == "transfer_out")) {
					rep.Days[i].In += e.In()
					rep.Days[i].Out += e.Out()
				}
			}
			closing[i], last = bal, i
		}
		for last < len(rep.Days)-1 {
			last++
			closing[last] = bal
		}
		for i := range rep.Days {
			rep.Days[i].Closing += closing[i]
		}
	}
	for _, d := range rep.Days {
		rep.In += d.In
		rep.Out += d.Out
	}
	return rep, nil
}

// DebtBy là cách xem công nợ theo tuổi.
type DebtBy string

const (
	DebtByCustomer   DebtBy = "customer"
	DebtByContractor DebtBy = "contractor"
	DebtBySupplier   DebtBy = "supplier"
)

// DebtRow là nợ của một khách, thầu hoặc nhà cung cấp chia theo tuổi nợ.
type DebtRow struct {
	ID                  int64 // -1 = (không thầu)
	Label               string
	B30, B60, B90, Over int64 // 0–30, 31–60, 61–90, trên 90 ngày
	Total               int64
}

// DebtReport là công nợ theo tuổi.
type DebtReport struct {
	By    DebtBy
	Rows  []DebtRow // nợ nhiều trên cùng
	Total DebtRow
}

// DebtAging tính công nợ theo tuổi lúc now: khách tính từ ngày đơn (như trang Công nợ), nhà cung cấp từ ngày phiếu nhập.
func DebtAging(ctx context.Context, c db.Conn, now time.Time, by DebtBy) (*DebtReport, error) {
	var q string
	switch by {
	case DebtBySupplier:
		q = `SELECT s.id, s.code || ' · ' || s.name, $1::date - p.received_on, ` + "(p.goods_total - coalesce((SELECT sum(a.amount) FROM payout_allocations a WHERE a.purchase_id = p.id), 0))" + `
			FROM purchases p JOIN suppliers s ON s.id = p.supplier_id WHERE p.status = 'done'`
	case DebtByContractor:
		q = `SELECT coalesce(t.id, -1), coalesce(t.code || ' · ' || t.name, '(không thầu)'), $1::date - report_day(o.created_at), b.debt
			FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id LEFT JOIN customers t ON t.id = o.contractor_id
			WHERE o.customer_id IS NOT NULL AND o.status = 'completed'`
	default:
		by = DebtByCustomer
		q = `SELECT k.id, k.code || ' · ' || k.name, $1::date - report_day(o.created_at), b.debt
			FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id JOIN customers k ON k.id = o.customer_id
			WHERE o.status = 'completed'`
	}
	rows, err := c.Query(ctx, `SELECT * FROM (`+q+`) x(id, label, age, debt) WHERE debt > 0`, Today(now))
	if err != nil {
		return nil, err
	}
	rep := &DebtReport{By: by}
	rep.Total.Label = "Cộng"
	m := map[int64]*DebtRow{}
	var order []int64
	for rows.Next() {
		var id, debt int64
		var label string
		var age int
		if err := rows.Scan(&id, &label, &age, &debt); err != nil {
			rows.Close()
			return nil, err
		}
		r, ok := m[id]
		if !ok {
			r = &DebtRow{ID: id, Label: label}
			m[id] = r
			order = append(order, id)
		}
		for _, x := range []*DebtRow{r, &rep.Total} {
			switch {
			case age <= 30:
				x.B30 += debt
			case age <= 60:
				x.B60 += debt
			case age <= 90:
				x.B90 += debt
			default:
				x.Over += debt
			}
			x.Total += debt
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range order {
		rep.Rows = append(rep.Rows, *m[id])
	}
	sort.SliceStable(rep.Rows, func(i, j int) bool {
		if rep.Rows[i].Total != rep.Rows[j].Total {
			return rep.Rows[i].Total > rep.Rows[j].Total
		}
		return rep.Rows[i].Label < rep.Rows[j].Label
	})
	return rep, nil
}
