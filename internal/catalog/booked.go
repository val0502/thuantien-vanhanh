package catalog

import (
	"context"
	"math/big"

	"thuantien/internal/db"
)

// Số đang đặt (specs/005-don-dat câu chuyện 7) [BH-06]: hàng còn chưa giao của món trong mọi đơn đặt đang mở, tính
// theo đơn vị cơ bản: phần giao ở Đơn đặt, Soạn hàng, Đang giao (chưa giao xong). Đọc bảng đơn đặt bằng SQL
// (catalog không phụ thuộc gói booking).

// bookedBase là số đơn vị cơ bản của một dòng phần giao (pl), theo quy đổi chép trên dòng đơn đặt (l).
const bookedBase = `CASE l.unit_big_side WHEN 'unit' THEN pl.qty * l.unit_factor WHEN 'base' THEN pl.qty / l.unit_factor ELSE pl.qty END`

const bookedFrom = ` FROM part_lines pl JOIN parts p ON p.id = pl.part_id JOIN booking_lines l ON l.id = pl.booking_line_id
	JOIN bookings b ON b.id = p.booking_id
	WHERE b.status = 'open' AND p.col IN ('order', 'prep', 'road')`

// Booked trả số đang đặt của các hàng ids (hàng không có thì không có trong map).
func Booked(ctx context.Context, c db.Conn, ids []int64) (map[int64]*big.Rat, error) {
	out := map[int64]*big.Rat{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := c.Query(ctx, `SELECT l.product_id, round(sum(`+bookedBase+`), 3)`+bookedFrom+` AND l.product_id = ANY($1)
		GROUP BY l.product_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var q db.Decimal
		if err := rows.Scan(&id, &q); err != nil {
			return nil, err
		}
		if q.Valid && q.Rat.Sign() > 0 {
			out[id] = q.Rat
		}
	}
	return out, rows.Err()
}

// BookedRow là một đơn đặt có món, ở một cột của trang Chờ giao.
type BookedRow struct {
	BookingID    int64
	Code         string
	CustomerCode string
	Col          string // order, prep, road
	Qty          *big.Rat
}

// BookedList liệt kê đơn đặt đang mở có hàng id chưa giao, theo đơn, theo cột.
func BookedList(ctx context.Context, c db.Conn, id int64) ([]BookedRow, error) {
	rows, err := c.Query(ctx, `SELECT b.id, b.code, COALESCE(b.customer_code, ''), p.col, round(sum(`+bookedBase+`), 3)`+bookedFrom+`
		AND l.product_id = $1
		GROUP BY b.id, b.code, b.customer_code, p.col
		ORDER BY b.ship_date, b.id, array_position(ARRAY['order', 'prep', 'road'], p.col)`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BookedRow
	for rows.Next() {
		var r BookedRow
		var q db.Decimal
		if err := rows.Scan(&r.BookingID, &r.Code, &r.CustomerCode, &r.Col, &q); err != nil {
			return nil, err
		}
		r.Qty = q.Rat
		out = append(out, r)
	}
	return out, rows.Err()
}
