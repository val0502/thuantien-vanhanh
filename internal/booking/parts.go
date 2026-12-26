package booking

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Tách, gom, soạn hàng trên phần giao (specs/005-don-dat câu chuyện 2, research R6) [BH-06, GH-02].

// MsgClosed: đơn đặt đã đóng (giao xong, Khách không lấy) không thao tác phần được.
const MsgClosed = "Đơn đặt đã đóng"

var thousand = big.NewRat(1000, 1)

// withPart khóa đơn đặt của phần id (R6), kiểm actor bán hàng, version thẻ người dùng thấy, đơn còn mở; rồi chạy
// fn với phần đã đọc trong giao dịch.
func withPart(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, version int, action string,
	fn func(tx pgx.Tx, b *Booking, p *Part) error) error {
	if err := auth.Require(actor, auth.PermSell, action); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var bookingID int64
		var runID *int64
		err := tx.QueryRow(ctx, `SELECT booking_id, run_id FROM parts WHERE id = $1`, id).Scan(&bookingID, &runID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// Thẻ trên chuyến: khóa chuyến trước đơn đặt, cùng thứ tự với việc trên chuyến (runs.go).
		if runID != nil {
			if _, err := lockRun(ctx, tx, *runID, -1, false); err != nil {
				return err
			}
		}
		return withLockedBooking(ctx, tx, actor.ID, now, bookingID, id, version, fn)
	})
}

func withLockedBooking(ctx context.Context, c db.Conn, actor int64, now time.Time, bookingID, id int64, version int, fn func(tx pgx.Tx, b *Booking, p *Part) error) error {
	return WithBooking(ctx, c, bookingID, func(tx pgx.Tx, b *Booking) error {
		if err := CheckPart(ctx, tx, id, version); err != nil {
			return err
		}
		p, err := GetPart(ctx, tx, id)
		if err != nil {
			return err
		}
		// Đơn đã đóng: chỉ thẻ đã giao của đơn giao hết (done) còn thao tác được (liên ký, lùi).
		if b.Status != "open" && (b.Status != "done" || p.Col != ColDone) {
			return &InputError{MsgClosed}
		}
		if err := fn(tx, b, p); err != nil {
			return err
		}
		return syncStatus(ctx, tx, actor, now, b.ID)
	})
}

// ReasonAllDone là lý do đóng đơn đặt khi mọi phần đã giao (khách đã lấy).
const ReasonAllDone = "Giao hết"

// syncStatus (review T022): đơn đang mở mà không còn phần ở Đơn đặt, Soạn hàng, Đang giao và đã có hóa đơn phần
// thì đóng (done, "Giao hết"); đơn done mà lại có phần chưa giao (lùi thẻ đã giao) thì mở lại.
func syncStatus(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, id int64) error {
	var open, invoices int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM parts WHERE booking_id = $1 AND col IN ('order', 'prep', 'road')),
			(SELECT count(*) FROM sale_orders WHERE booking_id = $1 AND status = 'completed')`, id).Scan(&open, &invoices); err != nil {
		return err
	}
	var cur string
	if err := tx.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, id).Scan(&cur); err != nil {
		return err
	}
	switch {
	case cur == "open" && open == 0 && invoices > 0:
		if _, err := tx.Exec(ctx, `UPDATE bookings SET status = 'done', closed_at = $2, closed_by = $3, close_reason = $4
			WHERE id = $1`, id, now, actor, ReasonAllDone); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Booking, EntityID: id,
			Field: "status", Old: audit.Text("open"), New: audit.Text("done")})
	case cur == "done" && open > 0:
		if _, err := tx.Exec(ctx, `UPDATE bookings SET status = 'open', closed_at = NULL, closed_by = NULL, close_reason = ''
			WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Booking, EntityID: id,
			Field: "status", Old: audit.Text("done"), New: audit.Text("open")})
	}
	return nil
}

// Move chuyển phần id (version người dùng thấy) sang cột to (Đơn đặt hoặc Soạn hàng). q là số từng món
// (booking_lines.id) muốn chuyển; nil = cả thẻ; chọn hết cũng là cả thẻ (không để thẻ rỗng). Phần chuyển một
// phần thành phần mới ở cột to; tới cột có phần cùng đơn chưa lên xe thì gom vào đó (R6). Về Đơn đặt thì rời
// chuyến, bỏ dấu soạn xong. Trả phần ở cột to sau khi gom.
func Move(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, version int, to string, q map[int64]*big.Rat) (*Part, error) {
	var dest int64
	err := withPart(ctx, c, actor, now, id, version, "chuyển phần giao", func(tx pgx.Tx, b *Booking, p *Part) error {
		if to != ColOrder && to != ColPrep || p.Col != ColOrder && p.Col != ColPrep {
			return inputErr("Không chuyển được thẻ sang cột này")
		}
		if to == p.Col {
			return inputErr("Thẻ đã ở cột này")
		}
		whole, err := checkPick(p, q)
		if err != nil {
			return err
		}
		if whole {
			dest = p.ID
			if _, err := tx.Exec(ctx, `UPDATE parts SET col = $2, version = version + 1,
					run_id = CASE WHEN $2 = 'order' THEN NULL ELSE run_id END,
					ready_at = CASE WHEN $2 = 'order' THEN NULL ELSE ready_at END,
					ready_by = CASE WHEN $2 = 'order' THEN NULL ELSE ready_by END
				WHERE id = $1`, p.ID, to); err != nil {
				return err
			}
		} else {
			if dest, err = splitPart(ctx, tx, now, p, to, q); err != nil {
				return err
			}
		}
		if err := partAudit(ctx, tx, actor.ID, dest, "col", p.Col, to); err != nil {
			return err
		}
		if dest, err = merge(ctx, tx, actor.ID, dest); err != nil {
			return err
		}
		// Thẻ trên chuyến về Đơn đặt: chuyến đổi, rỗng thì xóa.
		if p.RunID != nil {
			if err := touchRun(ctx, tx, *p.RunID); err != nil {
				return err
			}
			return dropIfEmpty(ctx, tx, actor.ID, *p.RunID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return GetPart(ctx, c, dest)
}

// Back lùi phần id ở Soạn hàng về Đơn đặt (cả thẻ, tiêu chí 2.4): rời chuyến, bỏ dấu soạn xong, gom.
func Back(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, version int) error {
	p, err := GetPart(ctx, c, id)
	if err != nil {
		return err
	}
	if p.Col != ColPrep {
		return inputErr("Chỉ lùi được thẻ ở Soạn hàng")
	}
	_, err = Move(ctx, c, actor, now, id, version, ColOrder, nil)
	return err
}

// Ready đánh dấu phần id ở Soạn hàng đã soạn xong (tiêu chí 2.4).
func Ready(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, version int) error {
	return withPart(ctx, c, actor, now, id, version, "soạn xong", func(tx pgx.Tx, b *Booking, p *Part) error {
		if p.Col != ColPrep {
			return inputErr("Chỉ thẻ ở Soạn hàng mới soạn xong được")
		}
		if p.Ready {
			return inputErr("Thẻ đã soạn xong")
		}
		if _, err := tx.Exec(ctx, `UPDATE parts SET ready_at = $2, ready_by = $3, version = version + 1 WHERE id = $1`,
			p.ID, now, actor.ID); err != nil {
			return err
		}
		return partAudit(ctx, tx, actor.ID, p.ID, "ready", "", "soạn xong")
	})
}

// checkPick kiểm số chọn q trên phần p (tiêu chí 2.6): mỗi món có trên thẻ, lớn hơn 0, không quá số ở thẻ, tối
// đa 3 số lẻ. whole: chuyển cả thẻ (q nil hoặc chọn hết mọi món).
func checkPick(p *Part, q map[int64]*big.Rat) (whole bool, err error) {
	if q == nil {
		return true, nil
	}
	if len(q) == 0 {
		return false, inputErr("Chọn ít nhất một món")
	}
	whole = len(q) == len(p.Qty)
	for line, n := range q {
		have, ok := p.Qty[line]
		if !ok {
			return false, inputErr("Món không có trên thẻ này")
		}
		if n.Sign() <= 0 {
			return false, inputErr("Số lượng chọn phải lớn hơn 0")
		}
		if n.Cmp(have) > 0 {
			return false, inputErr("Số lượng chọn quá số trên thẻ (%s)", have.FloatString(3))
		}
		if !new(big.Rat).Mul(n, thousand).IsInt() {
			return false, inputErr("Số lượng tối đa 3 số lẻ")
		}
		if n.Cmp(have) < 0 {
			whole = false
		}
	}
	return whole, nil
}

// splitPart bớt số q khỏi phần p và lập phần mới ở cột to chứa số đó; trả id phần mới.
func splitPart(ctx context.Context, tx pgx.Tx, now time.Time, p *Part, to string, q map[int64]*big.Rat) (int64, error) {
	id, err := insertPart(ctx, tx, p.BookingID, to, nil, now)
	if err != nil {
		return 0, err
	}
	for _, line := range sortedLines(q) {
		n := q[line]
		if _, err := tx.Exec(ctx, `INSERT INTO part_lines (part_id, booking_line_id, qty) VALUES ($1, $2, $3)`, id, line, db.Dec(n)); err != nil {
			return 0, err
		}
		left := new(big.Rat).Sub(p.Qty[line], n)
		if left.Sign() == 0 {
			_, err = tx.Exec(ctx, `DELETE FROM part_lines WHERE part_id = $1 AND booking_line_id = $2`, p.ID, line)
		} else {
			_, err = tx.Exec(ctx, `UPDATE part_lines SET qty = $3 WHERE part_id = $1 AND booking_line_id = $2`, p.ID, line, db.Dec(left))
		}
		if err != nil {
			return 0, err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE parts SET version = version + 1 WHERE id = $1`, p.ID)
	return id, err
}

// merge gom phần id vào phần cùng đơn cùng cột, cùng chuyến (hoặc cùng chưa lên xe), ở Đơn đặt hoặc Soạn hàng (R6): cộng số, giữ dấu
// soạn xong chỉ khi cả hai đã soạn; phần id thành gone. Trả id phần còn lại.
func merge(ctx context.Context, tx pgx.Tx, actor, id int64) (int64, error) {
	var into int64
	err := tx.QueryRow(ctx, `SELECT y.id FROM parts x JOIN parts y ON y.booking_id = x.booking_id AND y.col = x.col
			AND y.id <> x.id AND y.run_id IS NOT DISTINCT FROM x.run_id
		WHERE x.id = $1 AND x.col IN ('order', 'prep') ORDER BY y.created_at, y.id LIMIT 1`, id).Scan(&into)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO part_lines (part_id, booking_line_id, qty)
			SELECT $2, booking_line_id, qty FROM part_lines WHERE part_id = $1
		ON CONFLICT (part_id, booking_line_id) DO UPDATE SET qty = part_lines.qty + EXCLUDED.qty`, id, into); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM part_lines WHERE part_id = $1`, id); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE parts y SET version = y.version + 1,
			ready_at = CASE WHEN x.ready_at IS NULL THEN NULL ELSE y.ready_at END,
			ready_by = CASE WHEN x.ready_at IS NULL THEN NULL ELSE y.ready_by END
		FROM parts x WHERE y.id = $2 AND x.id = $1`, id, into); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'gone', run_id = NULL, ready_at = NULL, ready_by = NULL, version = version + 1
		WHERE id = $1`, id); err != nil {
		return 0, err
	}
	return into, partAudit(ctx, tx, actor, into, "merge", "", fmt.Sprintf("gom phần #%d", id))
}

func sortedLines(q map[int64]*big.Rat) []int64 {
	out := make([]int64, 0, len(q))
	for k := range q {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func partAudit(ctx context.Context, tx pgx.Tx, actor, id int64, field, old, new string) error {
	e := audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Part, EntityID: id, Field: field, New: audit.Text(new)}
	if old != "" {
		e.Old = audit.Text(old)
	}
	return audit.Record(ctx, tx, e)
}
