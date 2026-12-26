package booking

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// Open là một đơn đặt đang mở trong danh sách (trang khách, trang Đơn hàng; tiêu chí 1.7).
type Open struct {
	ID           int64
	Code         string
	CreatedAt    time.Time
	CustomerCode string
	CustomerName string
	Method       string
	ShipDate     time.Time
	AmountDue    int64
	Paid         int64 // trả trước: phiếu thu đơn đặt trừ tiền hoàn
}

// Left là số còn lại phải trả (không âm).
func (o Open) Left() int64 { return max(o.AmountDue-o.Paid, 0) }

const openCols = `b.id, b.code, b.created_at, COALESCE(b.customer_code, ''), COALESCE(b.customer_name, ''), b.ship_method,
	b.ship_date, b.amount_due,
	COALESCE((SELECT sum(CASE kind WHEN 'in' THEN amount ELSE -amount END) FROM booking_payments WHERE booking_id = b.id), 0)`

func scanOpen(rows pgx.Rows) ([]Open, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Open, error) {
		var o Open
		err := r.Scan(&o.ID, &o.Code, &o.CreatedAt, &o.CustomerCode, &o.CustomerName, &o.Method, &o.ShipDate, &o.AmountDue, &o.Paid)
		o.ShipDate = localDate(o.ShipDate)
		return o, err
	})
}

// OpenFor là các đơn đặt đang mở của khách custID, mới trước.
func OpenFor(ctx context.Context, c db.Conn, custID int64) ([]Open, error) {
	rows, err := c.Query(ctx, `SELECT `+openCols+` FROM bookings b WHERE b.customer_id = $1 AND b.status = 'open'
		ORDER BY b.created_at DESC, b.id DESC`, custID)
	if err != nil {
		return nil, err
	}
	return scanOpen(rows)
}

// OpenList là tối đa limit đơn đặt đang mở (mới trước), của khách mã (hoặc có tên chứa) custCode nếu khác rỗng,
// và tổng số đơn
// (trang Đơn hàng).
func OpenList(ctx context.Context, c db.Conn, custCode string, limit int) ([]Open, int, error) {
	where := `b.status = 'open' AND ($1 = '' OR b.customer_code = $1 OR b.customer_name ILIKE '%' || $1 || '%')`
	var n int
	if err := c.QueryRow(ctx, `SELECT count(*) FROM bookings b WHERE `+where, custCode).Scan(&n); err != nil {
		return nil, 0, err
	}
	rows, err := c.Query(ctx, `SELECT `+openCols+` FROM bookings b WHERE `+where+`
		ORDER BY b.created_at DESC, b.id DESC LIMIT $2`, custCode, limit)
	if err != nil {
		return nil, 0, err
	}
	list, err := scanOpen(rows)
	return list, n, err
}
