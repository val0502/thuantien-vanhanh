package booking

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/sales"
)

// Giao xong, giao thiếu, liên ký, lùi, khách đã lấy (specs/005-don-dat câu chuyện 4, research R2) [BH-06, GH-02].

// Lý do hủy hóa đơn phần.
const (
	ReasonShort   = "Giao thiếu"
	ReasonBackRun = "Lùi chuyến"
	ReasonBackGot = "Lùi khách đã lấy"
)

// invoicePart lập hóa đơn phần cho phần id (số trên thẻ, theo thứ tự dòng đơn đặt) và trả id hóa đơn.
func invoicePart(ctx context.Context, tx pgx.Tx, actor *auth.User, now time.Time, id int64) (int64, error) {
	p, err := GetPart(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	order, err := ids(ctx, tx, `SELECT id FROM booking_lines WHERE booking_id = $1 ORDER BY position`, p.BookingID)
	if err != nil {
		return 0, err
	}
	var lines []sales.PartLine
	for _, l := range order {
		if q, ok := p.Qty[l]; ok {
			lines = append(lines, sales.PartLine{BookingLineID: l, Qty: q})
		}
	}
	o, err := sales.CreatePart(ctx, tx, actor, now, p.BookingID, lines)
	if err != nil {
		return 0, err
	}
	return o.ID, nil
}

// markDone đưa phần id sang Xong hôm nay với hóa đơn orderID.
func markDone(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, id, orderID int64) error {
	_, err := tx.Exec(ctx, `UPDATE parts SET col = 'done', sale_order_id = $2, delivered_at = $3, delivered_by = $4,
		version = version + 1 WHERE id = $1`, id, orderID, now, actor)
	return err
}

// finishRun: chuyến đang giao không còn thẻ Đang giao thì xong (tiêu chí 4.3).
func finishRun(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, runID *int64) error {
	if runID == nil {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE runs SET step = 'done', done_at = $2, done_by = $3, version = version + 1
		WHERE id = $1 AND step = 'road' AND NOT EXISTS (SELECT 1 FROM parts WHERE run_id = $1 AND col = 'road')`, *runID, now, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return touchRun(ctx, tx, *runID)
	}
	return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Run, EntityID: *runID,
		Field: "step", Old: audit.Text("road"), New: audit.Text("done")})
}

// Deliver: Giao xong cả thẻ đang giao (tiêu chí 4.1).
func Deliver(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int) error {
	return withPart(ctx, c, actor, now, partID, version, "giao xong", func(tx pgx.Tx, b *Booking, p *Part) error {
		if p.Col != ColRoad {
			return inputErr("Chỉ thẻ Đang giao mới Giao xong được")
		}
		if err := markDone(ctx, tx, actor.ID, now, p.ID, *p.SaleOrderID); err != nil {
			return err
		}
		if err := partAudit(ctx, tx, actor.ID, p.ID, "col", ColRoad, ColDone); err != nil {
			return err
		}
		return finishRun(ctx, tx, actor.ID, now, p.RunID)
	})
}

// Short: "Chỉ giao số đã nhập, phần thiếu về Đơn đặt" (tiêu chí 4.2, R2). got là số giao được của mọi món trên thẻ
// (0 tới số trên thẻ, ít nhất một món thiếu). Hóa đơn phần cũ hủy (lý do Giao thiếu), hóa đơn mới số phần kế theo số
// giao được, thẻ sang Xong; phần thiếu về Đơn đặt, gom. Giao 0 hết: như không giao, cả thẻ về Đơn đặt.
func Short(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int, got map[int64]*big.Rat) error {
	return withPart(ctx, c, actor, now, partID, version, "giao thiếu", func(tx pgx.Tx, b *Booking, p *Part) error {
		if p.Col != ColRoad {
			return inputErr("Chỉ thẻ Đang giao mới giao thiếu được")
		}
		if len(got) != len(p.Qty) {
			return inputErr("Nhập số giao được cho mọi món trên thẻ")
		}
		missing := map[int64]*big.Rat{}
		gave := false
		for line, n := range got {
			have, ok := p.Qty[line]
			switch {
			case !ok:
				return inputErr("Món không có trên thẻ này")
			case n.Sign() < 0:
				return inputErr("Số giao được không được âm")
			case n.Cmp(have) > 0:
				return inputErr("Số giao được quá số trên thẻ (%s)", have.FloatString(3))
			case !new(big.Rat).Mul(n, thousand).IsInt():
				return inputErr("Số lượng tối đa 3 số lẻ")
			}
			if n.Sign() > 0 {
				gave = true
			}
			if d := new(big.Rat).Sub(have, n); d.Sign() > 0 {
				missing[line] = d
			}
		}
		if len(missing) == 0 {
			return inputErr("Giao đủ số trên thẻ: bấm Giao xong")
		}
		old := *p.SaleOrderID
		if err := lockStock(ctx, tx, []int64{p.ID}); err != nil {
			return err
		}
		if err := sales.CancelPart(ctx, tx, actor, now, old, ReasonShort); err != nil {
			return err
		}
		text := fmt.Sprintf("giao thiếu, hủy hóa đơn #%d", old)
		if !gave {
			if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'order', run_id = NULL, ready_at = NULL, ready_by = NULL,
				sale_order_id = NULL, version = version + 1 WHERE id = $1`, p.ID); err != nil {
				return err
			}
			if err := partAudit(ctx, tx, actor.ID, p.ID, "short", ColRoad, text+", cả thẻ về Đơn đặt"); err != nil {
				return err
			}
			if _, err := merge(ctx, tx, actor.ID, p.ID); err != nil {
				return err
			}
			return finishRun(ctx, tx, actor.ID, now, p.RunID)
		}
		rest, err := splitPart(ctx, tx, now, p, ColOrder, missing)
		if err != nil {
			return err
		}
		if _, err := merge(ctx, tx, actor.ID, rest); err != nil {
			return err
		}
		orderID, err := invoicePart(ctx, tx, actor, now, p.ID)
		if err != nil {
			return err
		}
		if err := markDone(ctx, tx, actor.ID, now, p.ID, orderID); err != nil {
			return err
		}
		if err := partAudit(ctx, tx, actor.ID, p.ID, "short", ColRoad, fmt.Sprintf("%s, hóa đơn mới #%d", text, orderID)); err != nil {
			return err
		}
		return finishRun(ctx, tx, actor.ID, now, p.RunID)
	})
}

// Sign: Đã nhận liên ký của thẻ đã giao (tiêu chí 4.4); hẹn lấy không có liên ký.
func Sign(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int) error {
	return withPart(ctx, c, actor, now, partID, version, "nhận liên ký", func(tx pgx.Tx, b *Booking, p *Part) error {
		switch {
		case b.Method == "pickup":
			return inputErr("Khách hẹn lấy: không có liên ký")
		case p.Col != ColDone:
			return inputErr("Chỉ thẻ đã giao mới nhận liên ký")
		case p.Signed:
			return inputErr("Thẻ đã nhận liên ký")
		}
		if _, err := tx.Exec(ctx, `UPDATE parts SET signed_at = $2, signed_by = $3, version = version + 1 WHERE id = $1`,
			p.ID, now, actor.ID); err != nil {
			return err
		}
		return partAudit(ctx, tx, actor.ID, p.ID, "signed", "", "đã nhận liên ký")
	})
}

// BackRun: ↶ Lùi chuyến ở Đang giao (tiêu chí 4.5): hóa đơn phần của chuyến hủy (Lùi chuyến), thẻ về Soạn hàng trên
// chuyến, giữ soạn xong. Có thẻ đã Giao xong thì không lùi được.
func BackRun(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, runID int64, version int) error {
	if err := auth.Require(actor, auth.PermSell, "lùi chuyến"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := lockRun(ctx, tx, runID, version, false)
		if err != nil {
			return err
		}
		if r.Step != "road" {
			return inputErr("Chỉ chuyến Đang giao mới lùi được")
		}
		var done int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM parts WHERE run_id = $1 AND col = 'done'`, runID).Scan(&done); err != nil {
			return err
		}
		if done > 0 {
			return inputErr("Chuyến có %d thẻ đã Giao xong: không lùi chuyến được", done)
		}
		if _, err := lockBookings(ctx, tx, r.Parts); err != nil {
			return err
		}
		if err := lockStock(ctx, tx, r.Parts); err != nil {
			return err
		}
		for _, id := range r.Parts {
			p, err := GetPart(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := sales.CancelPart(ctx, tx, actor, now, *p.SaleOrderID, ReasonBackRun); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'prep', sale_order_id = NULL, version = version + 1 WHERE id = $1`, id); err != nil {
				return err
			}
			if err := partAudit(ctx, tx, actor.ID, id, "col", ColRoad, ColPrep); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE runs SET step = 'prep', departed_at = NULL, departed_by = NULL, version = version + 1
			WHERE id = $1`, runID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Run, EntityID: runID,
			Field: "step", Old: audit.Text("road"), New: audit.Text("prep")})
	})
}

// BackDone lùi thẻ đã xong: thẻ giao về Đang giao (bỏ liên ký, chuyến xong mở lại); thẻ khách đã lấy về Soạn hàng
// (hủy hóa đơn phần). Đã xong từ ngày trước: chỉ chủ (FR-321).
func BackDone(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int) error {
	return withPart(ctx, c, actor, now, partID, version, "lùi thẻ đã giao", func(tx pgx.Tx, b *Booking, p *Part) error {
		if p.Col != ColDone {
			return inputErr("Chỉ thẻ đã xong mới lùi được")
		}
		var at time.Time
		if err := tx.QueryRow(ctx, `SELECT delivered_at FROM parts WHERE id = $1`, p.ID).Scan(&at); err != nil {
			return err
		}
		if !localDate(at.In(vnZone)).Equal(localDate(now.In(vnZone))) {
			if err := auth.Require(actor, auth.PermManageDeliverySetup, "lùi thẻ đã giao từ ngày trước"); err != nil {
				return err
			}
		}
		if b.Method == "pickup" {
			if err := sales.CancelPart(ctx, tx, actor, now, *p.SaleOrderID, ReasonBackGot); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'prep', sale_order_id = NULL, delivered_at = NULL, delivered_by = NULL,
				version = version + 1 WHERE id = $1`, p.ID); err != nil {
				return err
			}
			if err := partAudit(ctx, tx, actor.ID, p.ID, "col", ColDone, ColPrep); err != nil {
				return err
			}
			_, err := merge(ctx, tx, actor.ID, p.ID)
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'road', delivered_at = NULL, delivered_by = NULL, signed_at = NULL,
			signed_by = NULL, version = version + 1 WHERE id = $1`, p.ID); err != nil {
			return err
		}
		if err := partAudit(ctx, tx, actor.ID, p.ID, "col", ColDone, ColRoad); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE runs SET step = 'road', done_at = NULL, done_by = NULL, version = version + 1
			WHERE id = $1 AND step = 'done'`, *p.RunID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return touchRun(ctx, tx, *p.RunID)
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Run, EntityID: *p.RunID,
			Field: "step", Old: audit.Text("done"), New: audit.Text("road")})
	})
}

// Pickup: Khách đã lấy (tiêu chí 4.6) số q (nil = cả thẻ) của thẻ hẹn lấy ở Soạn hàng: ra hóa đơn phần, sang Xong;
// phần còn lại ở Soạn hàng. Trả phần đã lấy.
func Pickup(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int, q map[int64]*big.Rat) (*Part, error) {
	var dest int64
	err := withPart(ctx, c, actor, now, partID, version, "khách đã lấy", func(tx pgx.Tx, b *Booking, p *Part) error {
		if b.Method != "pickup" {
			return inputErr("Chỉ đơn hẹn lấy mới bấm Khách đã lấy")
		}
		if p.Col != ColPrep {
			return inputErr("Chỉ thẻ ở Soạn hàng mới bấm Khách đã lấy")
		}
		whole, err := checkPick(p, q)
		if err != nil {
			return err
		}
		dest = p.ID
		if !whole {
			if dest, err = splitPart(ctx, tx, now, p, ColPrep, q); err != nil {
				return err
			}
		}
		orderID, err := invoicePart(ctx, tx, actor, now, dest)
		if err != nil {
			return err
		}
		if err := markDone(ctx, tx, actor.ID, now, dest, orderID); err != nil {
			return err
		}
		return partAudit(ctx, tx, actor.ID, dest, "col", ColPrep, ColDone+" (khách đã lấy)")
	})
	if err != nil {
		return nil, err
	}
	return GetPart(ctx, c, dest)
}
