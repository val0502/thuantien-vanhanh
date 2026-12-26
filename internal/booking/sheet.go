package booking

import (
	"context"
	"time"

	"thuantien/internal/db"
	"thuantien/internal/delivery"
)

// Charge là một khoản phụ thu của đơn đặt.
type Charge struct {
	Name   string
	Amount int64
}

// Sheet là đơn đặt để xem, in phiếu đơn đặt (câu chuyện 1 tiêu chí 1.6): như Booking, thêm tiền và tên người.
type Sheet struct {
	*Booking
	CustomerName   string
	ContractorCode string
	Note           string
	CreatedByName  string
	DraftID        *int64
	GoodsTotal     int64
	DiscountAmount int64
	Charges        []Charge
	RoundingAdj    int64
	Paid           int64 // trả trước: phiếu thu đơn đặt trừ tiền hoàn
}

// Left là số còn lại phải trả (không âm).
func (s *Sheet) Left() int64 { return max(s.AmountDue-s.Paid, 0) }

// Ship là thông tin giao của đơn đặt (như hóa đơn 004).
func (s *Sheet) Ship() *delivery.Info {
	return &delivery.Info{Method: s.Method, Address: s.Address, Phone: s.Phone, Date: s.ShipDate, Note: s.ShipNote}
}

var vnZone = time.FixedZone("ICT", 7*3600)

// localDate là ngày t (cột DATE đọc ra 0 giờ UTC) lúc 0 giờ giờ Việt Nam, như delivery.InfoFor.
func localDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, vnZone)
}

// GetSheet đọc đơn đặt id để xem, in.
func GetSheet(ctx context.Context, c db.Conn, id int64) (*Sheet, error) {
	b, err := Get(ctx, c, id)
	if err != nil {
		return nil, err
	}
	s := &Sheet{Booking: b}
	b.ShipDate = localDate(b.ShipDate)
	err = c.QueryRow(ctx, `SELECT COALESCE(b.customer_name, ''), COALESCE(t.code, ''), b.note, u.username, b.goods_total,
			b.discount_amount, b.rounding_adj,
			COALESCE((SELECT sum(CASE kind WHEN 'in' THEN amount ELSE -amount END) FROM booking_payments WHERE booking_id = b.id), 0),
			(SELECT id FROM sale_drafts WHERE booking_id = b.id)
		FROM bookings b JOIN users u ON u.id = b.created_by LEFT JOIN customers t ON t.id = b.contractor_id
		WHERE b.id = $1`, id).Scan(&s.CustomerName, &s.ContractorCode, &s.Note, &s.CreatedByName, &s.GoodsTotal,
		&s.DiscountAmount, &s.RoundingAdj, &s.Paid, &s.DraftID)
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, `SELECT name, amount FROM booking_charges WHERE booking_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ch Charge
		if err := rows.Scan(&ch.Name, &ch.Amount); err != nil {
			return nil, err
		}
		s.Charges = append(s.Charges, ch)
	}
	return s, rows.Err()
}
