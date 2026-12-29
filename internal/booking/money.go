package booking

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// Tiền, bớt hàng chưa giao, Khách không lấy (specs/005-don-dat câu chuyện 5, research R3, FR-303, FR-311)
// [BH-06, HD-01].

// PayInput là phiếu thu vào đơn đặt (tiêu chí 5.2).
type PayInput struct {
	Amount int64
	Method string // sales.MethodCash, sales.MethodTransfer
	Note   string
	// BankAccountID: tài khoản nhận khi chuyển khoản (009 FR-903); nil = mặc định.
	BankAccountID *int64
}

// ReduceInput là hộp Bớt hàng chưa giao (tiêu chí 5.5): số bớt từng món trên thẻ, lý do, tiền trả trước dư hoàn
// (0 = giữ làm trả trước).
type ReduceInput struct {
	Qty          map[int64]*big.Rat
	Reason       string
	Refund       int64
	RefundMethod string
	// RefundAccountID: tài khoản chi hoàn chuyển khoản (009 FR-903); nil = mặc định.
	RefundAccountID *int64
}

// NoTakeInput là Khách không lấy (tiêu chí 5.8).
type NoTakeInput struct {
	Reason       string
	Refund       int64
	RefundMethod string
	// RefundAccountID: tài khoản chi hoàn chuyển khoản (009 FR-903); nil = mặc định.
	RefundAccountID *int64
}

// Payment là một phiếu thu (in) hay phiếu chi hoàn (refund) của đơn đặt.
type Payment struct {
	Code      string
	Kind      string
	Method    string
	Amount    int64
	Note      string
	CreatedAt time.Time
}

// Money là khối Tiền của đơn đặt (tiêu chí 5.1, 5.3).
type Money struct {
	Total       int64 // cả đơn (sau bớt)
	Delivered   int64 // tổng các hóa đơn phần chưa hủy
	Paid        int64 // thu trừ hoàn
	Other       int64 // khách trả hóa đơn phần cách khác (lúc lập, phiếu thu thường, đổi trả trừ nợ)
	Debt        int64 // còn nợ trên các hóa đơn phần
	PrepaidLeft int64 // trả trước chưa trừ vào hóa đơn phần nào
	Payments    []Payment
}

// GetMoney đọc khối Tiền của đơn đặt id.
func GetMoney(ctx context.Context, c db.Conn, id int64) (*Money, error) {
	m := &Money{}
	if err := c.QueryRow(ctx, `SELECT b.amount_due,
			COALESCE((SELECT sum(CASE kind WHEN 'in' THEN amount ELSE -amount END) FROM booking_payments WHERE booking_id = b.id), 0),
			COALESCE(sum(o.amount_due), 0), COALESCE(sum(x.debt), 0), COALESCE(sum(x.booking_applied), 0),
			COALESCE(sum(o.amount_due - x.debt - x.booking_applied), 0)
		FROM bookings b LEFT JOIN sale_orders o ON o.booking_id = b.id AND o.status = 'completed'
			LEFT JOIN sale_order_balances x ON x.order_id = o.id
		WHERE b.id = $1 GROUP BY b.id`, id).Scan(&m.Total, &m.Paid, &m.Delivered, &m.Debt, &m.PrepaidLeft, &m.Other); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	m.PrepaidLeft = m.Paid - m.PrepaidLeft
	rows, err := c.Query(ctx, `SELECT code, kind, method, amount, note, created_at FROM booking_payments
		WHERE booking_id = $1 ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	m.Payments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Payment])
	return m, err
}

// withBookingVersion: WithBooking, thêm kiểm version đơn đặt người dùng thấy (bấm hai lần, máy khác vừa đổi).
func withBookingVersion(ctx context.Context, c db.Conn, id int64, version int, fn func(tx pgx.Tx, b *Booking) error) error {
	return WithBooking(ctx, c, id, func(tx pgx.Tx, b *Booking) error {
		if b.Version != version {
			return ErrStale
		}
		return fn(tx, b)
	})
}

// Pay lập phiếu thu vào đơn đặt id (tiêu chí 5.2): tự trừ vào các hóa đơn phần cũ trước, dư là trả trước
// (sale_order_balances). Không quá số còn phải trả cả đơn; đơn đã đóng vẫn thu được nợ hóa đơn đã giao. Trả mã phiếu.
func Pay(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, version int, in PayInput) (string, error) {
	if err := auth.Require(actor, auth.PermSell, "thu tiền đơn đặt"); err != nil {
		return "", err
	}
	if in.Amount <= 0 {
		return "", inputErr("Số tiền thu phải lớn hơn 0")
	}
	if in.Method != sales.MethodCash && in.Method != sales.MethodTransfer {
		return "", inputErr("Chọn tiền mặt hay chuyển khoản")
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 300 {
		return "", inputErr("Ghi chú tối đa 300 ký tự")
	}
	var code string
	err := withBookingVersion(ctx, c, id, version, func(tx pgx.Tx, b *Booking) error {
		paid, err := paidNet(ctx, tx, id)
		if err != nil {
			return err
		}
		// Tiền khách đã trả hóa đơn phần theo cách khác (lúc lập, phiếu thu thường, đổi trả trừ nợ) cũng trừ vào.
		var other int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(x.amount_due - x.debt - x.booking_applied), 0)::bigint
			FROM sale_orders o JOIN sale_order_balances x ON x.order_id = o.id
			WHERE o.booking_id = $1 AND o.status = 'completed'`, id).Scan(&other); err != nil {
			return err
		}
		if left := b.AmountDue - paid - other; in.Amount > left {
			return inputErr("Đơn chỉ còn phải trả %s", money.Format(max(left, 0)))
		}
		code, err = insertPayment(ctx, tx, actor.ID, now, id, "in", in.Method, in.Amount, note, in.BankAccountID)
		return err
	})
	return code, err
}

func paidNet(ctx context.Context, tx pgx.Tx, id int64) (int64, error) {
	var v int64
	err := tx.QueryRow(ctx, `SELECT COALESCE(sum(CASE kind WHEN 'in' THEN amount ELSE -amount END), 0)
		FROM booking_payments WHERE booking_id = $1`, id).Scan(&v)
	return v, err
}

// Reduce bớt hàng chưa giao trên thẻ partID (Đơn đặt, Soạn hàng; tiêu chí 5.4–5.6): đơn đặt bớt số, tổng đơn giảm;
// thẻ hết hàng thì mất; đơn không còn thẻ chưa giao thì đóng.
func Reduce(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int, in ReduceInput) error {
	reason := strings.TrimSpace(in.Reason)
	return withPart(ctx, c, actor, now, partID, version, "bớt hàng chưa giao", func(tx pgx.Tx, b *Booking, p *Part) error {
		if reason == "" {
			return inputErr("Bớt hàng phải ghi lý do")
		}
		if p.Col != ColOrder && p.Col != ColPrep {
			return inputErr("Chỉ bớt được hàng chưa giao (thẻ ở Đơn đặt, Soạn hàng)")
		}
		if in.Qty == nil {
			return inputErr("Chọn món và số bớt")
		}
		whole, err := checkPick(p, in.Qty)
		if err != nil {
			return err
		}
		rid, err := newReduction(ctx, tx, actor.ID, now, b.ID, "reduce", reason)
		if err != nil {
			return err
		}
		if err := takeFromPart(ctx, tx, actor.ID, rid, p, in.Qty, whole); err != nil {
			return err
		}
		return settle(ctx, tx, actor.ID, now, b.ID, reason, in.Refund, in.RefundMethod, in.RefundAccountID)
	})
}

// NoTake: Khách không lấy (tiêu chí 5.8): bớt hết hàng chưa giao của đơn đặt id, giữ các phần đã giao, đóng đơn.
// Còn thẻ Đang giao thì không làm được.
func NoTake(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, version int, in NoTakeInput) error {
	if err := auth.Require(actor, auth.PermSell, "Khách không lấy"); err != nil {
		return err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return inputErr("Khách không lấy phải ghi lý do")
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		// Thẻ trên chuyến chưa đi: khóa chuyến trước đơn đặt (runs.go).
		runs, err := ids(ctx, tx, `SELECT DISTINCT run_id FROM parts WHERE booking_id = $1 AND run_id IS NOT NULL ORDER BY run_id`, id)
		if err != nil {
			return err
		}
		for _, r := range runs {
			if _, err := lockRun(ctx, tx, r, -1, false); err != nil {
				return err
			}
		}
		return withBookingVersion(ctx, tx, id, version, func(tx pgx.Tx, b *Booking) error {
			if b.Status != "open" {
				return &InputError{MsgClosed}
			}
			parts, err := Parts(ctx, tx, id)
			if err != nil {
				return err
			}
			rid, err := newReduction(ctx, tx, actor.ID, now, id, "no_take", reason)
			if err != nil {
				return err
			}
			for i := range parts {
				p := &parts[i]
				switch p.Col {
				case ColRoad:
					return inputErr("Còn thẻ Đang giao: giao xong hoặc lùi chuyến trước")
				case ColOrder, ColPrep:
					if err := takeFromPart(ctx, tx, actor.ID, rid, p, p.Qty, true); err != nil {
						return err
					}
				}
			}
			return settle(ctx, tx, actor.ID, now, id, reason, in.Refund, in.RefundMethod, in.RefundAccountID)
		})
	})
}

func newReduction(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, bookingID int64, kind, reason string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO booking_reductions (booking_id, created_at, created_by, reason, kind)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, bookingID, now, actor, reason, kind).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Booking, EntityID: bookingID,
		Field: kind, New: audit.Text(reason)})
}

// takeFromPart bớt số q khỏi phần p (whole: cả thẻ, thẻ mất) vào lần bớt rid: dòng đơn đặt tăng số đã bớt, tổng đơn
// giảm đúng phần tiền của số bớt. Tiền dòng chia lũy kế như hóa đơn phần (sales.CreatePart): hóa đơn lấy từ đầu số
// đặt, bớt lấy từ cuối, nên hai bên cộng lại đúng bằng dòng đơn đặt.
func takeFromPart(ctx context.Context, tx pgx.Tx, actor, rid int64, p *Part, q map[int64]*big.Rat, whole bool) error {
	var gross, share int64
	for _, line := range sortedLines(q) {
		n := q[line]
		var qty, reduced db.Decimal
		var amount, disc int64
		if err := tx.QueryRow(ctx, `SELECT qty, reduced_qty, amount, order_discount_share FROM booking_lines WHERE id = $1`, line).Scan(
			&qty, &reduced, &amount, &disc); err != nil {
			return err
		}
		before := new(big.Rat).Sub(qty.Rat, reduced.Rat)
		after := new(big.Rat).Sub(before, n)
		cut := func(total int64) int64 {
			at := func(c *big.Rat) int64 {
				return money.Round(new(big.Rat).Quo(new(big.Rat).Mul(new(big.Rat).SetInt64(total), c), qty.Rat))
			}
			return at(before) - at(after)
		}
		g, s := cut(amount), cut(disc)
		gross, share = gross+g, share+s
		if _, err := tx.Exec(ctx, `INSERT INTO booking_reduction_lines (reduction_id, booking_line_id, qty, amount) VALUES ($1, $2, $3, $4)`,
			rid, line, db.Dec(n), g-s); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE booking_lines SET reduced_qty = reduced_qty + $2 WHERE id = $1`, line, db.Dec(n)); err != nil {
			return err
		}
		left := new(big.Rat).Sub(p.Qty[line], n)
		var err error
		if left.Sign() == 0 {
			_, err = tx.Exec(ctx, `DELETE FROM part_lines WHERE part_id = $1 AND booking_line_id = $2`, p.ID, line)
		} else {
			_, err = tx.Exec(ctx, `UPDATE part_lines SET qty = $3 WHERE part_id = $1 AND booking_line_id = $2`, p.ID, line, db.Dec(left))
		}
		if err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE bookings SET goods_total = goods_total - $2, discount_amount = discount_amount - $3,
		amount_due = amount_due - $2 + $3 WHERE id = $1`, p.BookingID, gross, share); err != nil {
		return err
	}
	if whole {
		if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'gone', run_id = NULL, ready_at = NULL, ready_by = NULL,
			version = version + 1 WHERE id = $1`, p.ID); err != nil {
			return err
		}
	} else if _, err := tx.Exec(ctx, `UPDATE parts SET version = version + 1 WHERE id = $1`, p.ID); err != nil {
		return err
	}
	if err := partAudit(ctx, tx, actor, p.ID, "reduce", "", fmt.Sprintf("bớt %s", money.Format(gross-share))); err != nil {
		return err
	}
	if whole && p.RunID != nil {
		if err := touchRun(ctx, tx, *p.RunID); err != nil {
			return err
		}
		return dropIfEmpty(ctx, tx, actor, *p.RunID)
	}
	return nil
}

// settle sau bớt hàng: đơn không còn hóa đơn phần nào và đã bớt hết thì tổng về 0 (không thu phụ thu, làm tròn);
// hoàn trả trước dư nếu chọn (không quá phần dư, không quá trả trước còn); không còn thẻ chưa giao thì đóng đơn
// (chưa giao phần nào: Khách không lấy; có phần đã giao: giao xong).
func settle(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, id int64, reason string, refund int64, method string, acct *int64) error {
	var invoices, open int
	var allCut bool
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM sale_orders WHERE booking_id = $1 AND status = 'completed'),
			(SELECT count(*) FROM parts WHERE booking_id = $1 AND col IN ('order', 'prep', 'road')),
			NOT EXISTS (SELECT 1 FROM booking_lines WHERE booking_id = $1 AND reduced_qty < qty)`, id).Scan(&invoices, &open, &allCut); err != nil {
		return err
	}
	if invoices == 0 && allCut {
		if _, err := tx.Exec(ctx, `UPDATE bookings SET goods_total = 0, discount_amount = 0, charges_total = 0, rounding_adj = 0,
			amount_due = 0 WHERE id = $1`, id); err != nil {
			return err
		}
	}
	if refund < 0 {
		return inputErr("Tiền hoàn không được âm")
	}
	if refund > 0 {
		if method != sales.MethodCash && method != sales.MethodTransfer {
			return inputErr("Hoàn trả trước: chọn tiền mặt hay chuyển khoản")
		}
		var due, applied int64
		if err := tx.QueryRow(ctx, `SELECT b.amount_due, COALESCE((SELECT sum(x.booking_applied) FROM sale_orders o
				JOIN sale_order_balances x ON x.order_id = o.id WHERE o.booking_id = b.id AND o.status = 'completed'), 0)
			FROM bookings b WHERE b.id = $1`, id).Scan(&due, &applied); err != nil {
			return err
		}
		paid, err := paidNet(ctx, tx, id)
		if err != nil {
			return err
		}
		if limit := min(paid-due, paid-applied); refund > limit {
			return inputErr("Chỉ hoàn được tối đa %s (phần trả trước dư)", money.Format(max(limit, 0)))
		}
		if _, err := insertPayment(ctx, tx, actor, now, id, "refund", method, refund, "Hoàn trả trước: "+reason, acct); err != nil {
			return err
		}
	}
	if open > 0 {
		return nil
	}
	status := "done"
	if invoices == 0 {
		status = "no_take"
	}
	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $2, closed_at = $3, closed_by = $4, close_reason = $5 WHERE id = $1`,
		id, status, now, actor, reason); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Booking, EntityID: id,
		Field: "status", Old: audit.Text("open"), New: audit.Text(status)})
}
