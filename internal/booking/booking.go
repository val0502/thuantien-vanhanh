// Package booking: đơn đặt, phần giao, chuyến xe nhiều phần (specs/005-don-dat). Gói này gọi sales (mã chứng từ,
// hóa đơn phần); sales không gọi booking.
package booking

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// ErrNotFound: không có đơn đặt, phần, chuyến này.
var ErrNotFound = errors.New("không có")

// ErrStale: thẻ hoặc chuyến vừa đổi ở máy khác (FR-314).
var ErrStale = errors.New("Thẻ vừa đổi ở máy khác")

// InputError là lỗi dữ liệu nhập hoặc luật nghiệp vụ, Msg là lời báo cho người dùng.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(format string, args ...any) error { return &InputError{fmt.Sprintf(format, args...)} }

// Các cột của phần giao (data-model.md parts.col).
const (
	ColOrder = "order"
	ColPrep  = "prep"
	ColRoad  = "road"
	ColDone  = "done"
	ColGone  = "gone"
)

// Line là một dòng đơn đặt (data-model.md booking_lines).
type Line struct {
	ID        int64
	Position  int
	ProductID int64
	Code      string
	Name      string
	Unit      string
	Qty       *big.Rat // số đặt
	Reduced   *big.Rat // đã bớt
	UnitPrice int64
	Amount    int64
}

// Booking là một đơn đặt (data-model.md bookings).
type Booking struct {
	ID           int64
	Code         string
	CreatedAt    time.Time
	CustomerID   *int64
	CustomerCode string
	Method       string // own, outside, pickup
	Address      string
	Phone        string
	ShipDate     time.Time
	ShipNote     string
	AmountDue    int64
	Status       string // open, done, no_take
	Version      int
	Lines        []Line
}

// Part là một phần giao (thẻ, data-model.md parts). Qty: số theo booking_lines.id.
type Part struct {
	ID          int64
	BookingID   int64
	Col         string
	Ready       bool
	RunID       *int64
	SaleOrderID *int64
	Signed      bool
	Version     int
	Qty         map[int64]*big.Rat
}

const bookingCols = `id, code, created_at, customer_id, COALESCE(customer_code, ''), ship_method, ship_address, ship_phone,
	ship_date, ship_note, amount_due, status, version`

func scanBooking(row pgx.Row) (*Booking, error) {
	var b Booking
	err := row.Scan(&b.ID, &b.Code, &b.CreatedAt, &b.CustomerID, &b.CustomerCode, &b.Method, &b.Address, &b.Phone,
		&b.ShipDate, &b.ShipNote, &b.AmountDue, &b.Status, &b.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &b, err
}

// Get đọc đơn đặt id kèm các dòng.
func Get(ctx context.Context, c db.Conn, id int64) (*Booking, error) {
	b, err := scanBooking(c.QueryRow(ctx, `SELECT `+bookingCols+` FROM bookings WHERE id = $1`, id))
	if err != nil {
		return nil, err
	}
	return b, readLines(ctx, c, b)
}

func readLines(ctx context.Context, c db.Conn, b *Booking) error {
	rows, err := c.Query(ctx, `SELECT id, position, product_id, product_code, product_name, unit_name, qty, reduced_qty,
		unit_price, amount FROM booking_lines WHERE booking_id = $1 ORDER BY position`, b.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	b.Lines = nil
	for rows.Next() {
		var l Line
		var q, r db.Decimal
		if err := rows.Scan(&l.ID, &l.Position, &l.ProductID, &l.Code, &l.Name, &l.Unit, &q, &r, &l.UnitPrice, &l.Amount); err != nil {
			return err
		}
		l.Qty, l.Reduced = q.Rat, r.Rat
		b.Lines = append(b.Lines, l)
	}
	return rows.Err()
}

// Parts đọc các phần chưa gone của đơn đặt, theo thứ tự tạo.
func Parts(ctx context.Context, c db.Conn, bookingID int64) ([]Part, error) {
	return readParts(ctx, c, `p.booking_id = $1 AND p.col <> 'gone'`, bookingID)
}

// GetPart đọc phần id (cả khi đã gone).
func GetPart(ctx context.Context, c db.Conn, id int64) (*Part, error) {
	ps, err := readParts(ctx, c, `p.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, ErrNotFound
	}
	return &ps[0], nil
}

func readParts(ctx context.Context, c db.Conn, cond string, arg int64) ([]Part, error) {
	rows, err := c.Query(ctx, `SELECT p.id, p.booking_id, p.col, p.ready_at IS NOT NULL, p.run_id, p.sale_order_id,
		p.signed_at IS NOT NULL, p.version, l.booking_line_id, l.qty
		FROM parts p LEFT JOIN part_lines l ON l.part_id = p.id WHERE `+cond+` ORDER BY p.created_at, p.id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Part
	for rows.Next() {
		var p Part
		var line *int64
		var q db.Decimal
		if err := rows.Scan(&p.ID, &p.BookingID, &p.Col, &p.Ready, &p.RunID, &p.SaleOrderID, &p.Signed, &p.Version, &line, &q); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].ID != p.ID {
			p.Qty = map[int64]*big.Rat{}
			out = append(out, p)
		}
		if line != nil {
			out[len(out)-1].Qty[*line] = q.Rat
		}
	}
	return out, rows.Err()
}

// WithBooking chạy fn trong một giao dịch, sau khi khóa đơn đặt id (research R6): mọi việc trên phần, tiền của
// một đơn đặt đi lần lượt. Xong thì tăng version đơn đặt.
func WithBooking(ctx context.Context, c db.Conn, id int64, fn func(tx pgx.Tx, b *Booking) error) error {
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		b, err := scanBooking(tx.QueryRow(ctx, `SELECT `+bookingCols+` FROM bookings WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		if err := readLines(ctx, tx, b); err != nil {
			return err
		}
		if err := fn(tx, b); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE bookings SET version = version + 1 WHERE id = $1`, id)
		return err
	})
}

// CheckPart kiểm phần id còn đúng version người dùng thấy; khác thì ErrStale.
func CheckPart(ctx context.Context, tx pgx.Tx, id int64, version int) error {
	var v int
	err := tx.QueryRow(ctx, `SELECT version FROM parts WHERE id = $1`, id).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if v != version {
		return ErrStale
	}
	return nil
}

// CheckBalance kiểm FR-305: mỗi dòng, tổng số qua các phần chưa gone bằng số đặt trừ đã bớt.
func CheckBalance(ctx context.Context, c db.Conn, bookingID int64) error {
	var bad string
	err := c.QueryRow(ctx, `SELECT COALESCE(string_agg(l.product_code || ': ' || (l.qty - l.reduced_qty) || ' ≠ ' ||
			COALESCE(s.total, 0), ', '), '')
		FROM booking_lines l
		LEFT JOIN (SELECT pl.booking_line_id, sum(pl.qty) AS total FROM part_lines pl JOIN parts p ON p.id = pl.part_id
			WHERE p.col <> 'gone' GROUP BY pl.booking_line_id) s ON s.booking_line_id = l.id
		WHERE l.booking_id = $1 AND l.qty - l.reduced_qty <> COALESCE(s.total, 0)`, bookingID).Scan(&bad)
	if err != nil {
		return err
	}
	if bad != "" {
		return fmt.Errorf("đơn đặt %d lệch số: %s", bookingID, bad)
	}
	return nil
}
