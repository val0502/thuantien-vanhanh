package booking

import (
	"context"
	"errors"
	"math/big"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// Số in thêm trên hóa đơn phần (specs/005-don-dat FR-316, research R8) [BH-06, HD-01]: đơn đặt, số phần, mỗi dòng
// đơn đặt đã giao tới hóa đơn này và còn lại, trả trước đã trừ vào hóa đơn này.

// InvoiceLine là một dòng đơn đặt trên hóa đơn phần. Ordered: số đặt trừ đã bớt; ToDate: tổng các hóa đơn phần
// (chưa hủy) tới phần này; Left = Ordered − ToDate (không âm).
type InvoiceLine struct {
	Code, Name, Unit      string
	Ordered, ToDate, Left *big.Rat
}

// Invoice là phần in thêm của một hóa đơn phần.
type Invoice struct {
	BookingID   int64
	BookingCode string
	PartNo      int
	Applied     int64 // trả trước đã trừ vào hóa đơn này (sale_order_balances.booking_applied)
	Lines       []InvoiceLine
}

// InvoiceOf đọc phần in thêm của hóa đơn orderID; nil khi không phải hóa đơn phần.
func InvoiceOf(ctx context.Context, c db.Conn, orderID int64) (*Invoice, error) {
	inv := &Invoice{}
	err := c.QueryRow(ctx, `SELECT o.booking_id, b.code, o.part_no, COALESCE(sb.booking_applied, 0)
		FROM sale_orders o JOIN bookings b ON b.id = o.booking_id
		LEFT JOIN sale_order_balances sb ON sb.order_id = o.id
		WHERE o.id = $1`, orderID).Scan(&inv.BookingID, &inv.BookingCode, &inv.PartNo, &inv.Applied)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, `SELECT l.product_code, l.product_name, l.unit_name, l.qty - l.reduced_qty,
			COALESCE((SELECT sum(pl.qty) FROM part_lines pl JOIN parts p ON p.id = pl.part_id
				JOIN sale_orders so ON so.id = p.sale_order_id
				WHERE pl.booking_line_id = l.id AND so.status = 'completed' AND so.part_no <= $2), 0)
		FROM booking_lines l WHERE l.booking_id = $1 ORDER BY l.position`, inv.BookingID, inv.PartNo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l InvoiceLine
		var ord, got db.Decimal
		if err := rows.Scan(&l.Code, &l.Name, &l.Unit, &ord, &got); err != nil {
			return nil, err
		}
		l.Ordered, l.ToDate = ord.Rat, got.Rat
		l.Left = new(big.Rat).Sub(l.Ordered, l.ToDate)
		if l.Left.Sign() < 0 {
			l.Left.SetInt64(0)
		}
		inv.Lines = append(inv.Lines, l)
	}
	return inv, rows.Err()
}
