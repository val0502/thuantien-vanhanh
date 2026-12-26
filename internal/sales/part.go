package sales

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/units"
)

// Hóa đơn phần của đơn đặt (specs/005-don-dat research R4) [BH-06, HD-01]. Gói booking gọi; gói này đọc bảng đơn
// đặt bằng SQL, không gọi gói booking.

// PartLine: số của một dòng đơn đặt (booking_lines.id) đi vào hóa đơn phần.
type PartLine struct {
	BookingLineID int64
	Qty           *big.Rat
}

// CreatePart lập hóa đơn phần kế tiếp (mã <mã đơn đặt>-n) của đơn đặt bookingID với số lines; người gọi đã khóa
// đơn đặt (booking.WithBooking). Hàng, giá, giảm lấy đúng lúc đặt; thành tiền và phần giảm cả đơn mỗi dòng chia theo
// số lũy kế (round(tổng × số đã lập / số đặt) trừ phần đã lập), nên các phần cộng lại đúng bằng dòng đơn đặt. Phụ thu
// nằm ở hóa đơn phần đầu. Mỗi hóa đơn làm tròn theo cách của đơn đặt; hóa đơn làm hết đơn đặt (số đặt trừ đã bớt)
// nhận phần chênh để tổng các hóa đơn phần đúng bằng tổng đơn đặt. Tiền trả trước không ghi trên hóa đơn phần
// (sale_order_balances.booking_applied tính).
func CreatePart(ctx context.Context, tx pgx.Tx, actor *auth.User, now time.Time, bookingID int64, lines []PartLine) (*Order, error) {
	if err := auth.Require(actor, auth.PermSell, "lập hóa đơn phần"); err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, inputErr("Hóa đơn phần phải có ít nhất một món")
	}
	o := &Order{}
	var code string
	var listID int64
	var cid, tid *int64
	var cc, cn, cp, ca *string
	var dueAll int64
	var mode string
	if err := tx.QueryRow(ctx, `SELECT code, created_by, price_list_id, note, customer_id, customer_code, customer_name,
			customer_phone, customer_address, contractor_id, rounding_step, rounding_mode, amount_due
		FROM bookings WHERE id = $1`, bookingID).Scan(&code, &o.SellerID, &listID, &o.Note, &cid, &cc, &cn, &cp, &ca, &tid,
		&o.RoundingStep, &mode, &dueAll); err != nil {
		return nil, err
	}
	o.RoundingMode = money.Mode(mode)
	if cid != nil {
		o.CustomerID = cid
		o.Customer = &customers.Ref{ID: *cid, Code: *cc, Name: *cn, Phone: *cp, Address: *ca}
	}
	if tid != nil {
		o.Contractor = &customers.Ref{ID: *tid}
	}
	var prevParts int
	var prevDue int64
	if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(sum(amount_due), 0) FROM sale_orders
		WHERE booking_id = $1 AND status = 'completed'`, bookingID).Scan(&prevParts, &prevDue); err != nil {
		return nil, err
	}
	var partNo int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(max(part_no), 0) + 1 FROM sale_orders WHERE booking_id = $1`, bookingID).Scan(&partNo); err != nil {
		return nil, err
	}
	o.Code = fmt.Sprintf("%s-%d", code, partNo)

	seen := map[int64]bool{}
	for i, pl := range lines {
		if seen[pl.BookingLineID] {
			return nil, inputErr("Một món ghi hai lần trên hóa đơn phần")
		}
		seen[pl.BookingLineID] = true
		l, err := partLine(ctx, tx, bookingID, pl)
		if err != nil {
			return nil, err
		}
		l.Position = i + 1
		o.Lines = append(o.Lines, *l)
		o.GoodsTotal += l.Amount
		o.DiscountAmount += l.OrderDiscountShare
	}
	if prevParts == 0 {
		rows, err := tx.Query(ctx, `SELECT name, amount FROM booking_charges WHERE booking_id = $1 ORDER BY id`, bookingID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ch Charge
			if err := rows.Scan(&ch.Name, &ch.Amount); err != nil {
				rows.Close()
				return nil, err
			}
			o.Charges = append(o.Charges, ch)
			o.ChargesTotal += ch.Amount
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	raw := o.GoodsTotal - o.DiscountAmount + o.ChargesTotal
	var last bool
	if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM booking_lines l WHERE l.booking_id = $1
			AND (l.qty - l.reduced_qty > COALESCE((SELECT sum(x.qty) FROM sale_lines x JOIN sale_orders so ON so.id = x.order_id WHERE x.booking_line_id = l.id AND so.status = 'completed'), 0)
				+ COALESCE((SELECT q FROM unnest($2::bigint[], $3::numeric[]) AS n(id, q) WHERE n.id = l.id), 0)))`,
		bookingID, lineIDs(lines), lineQtys(lines)).Scan(&last); err != nil {
		return nil, err
	}
	due, err := money.RoundTo(raw, o.RoundingStep, o.RoundingMode)
	if err != nil {
		return nil, err
	}
	if last {
		due = dueAll - prevDue
	}
	if due < 0 {
		return nil, fmt.Errorf("hóa đơn phần %s: khách cần trả âm (%d)", o.Code, due)
	}
	o.AmountDue, o.RoundingAdj = due, due-raw
	o.bookingID, o.partNo, o.priceListID = bookingID, int64(partNo), listID

	id, err := insert(ctx, tx, actor, now, o)
	if err != nil {
		return nil, err
	}
	return Get(ctx, tx, id)
}

// partLine dựng dòng hóa đơn phần từ dòng đơn đặt pl.BookingLineID với số pl.Qty (kiểm số, chia tiền lũy kế).
func partLine(ctx context.Context, tx pgx.Tx, bookingID int64, pl PartLine) (*Line, error) {
	if pl.Qty == nil || pl.Qty.Sign() <= 0 {
		return nil, inputErr("Số lượng trên hóa đơn phần phải lớn hơn 0")
	}
	if _, exact := units.FormatDecimal(pl.Qty); !exact || !new(big.Rat).Mul(pl.Qty, big.NewRat(1000, 1)).IsInt() {
		return nil, inputErr("Số lượng tối đa 3 số lẻ")
	}
	l := &Line{bookingLineID: &pl.BookingLineID}
	var unitID *int64
	var side *string
	var factor, disc, qty, reduced, before db.Decimal
	err := tx.QueryRow(ctx, `SELECT l.product_id, l.product_unit_id, l.product_code, l.product_name, l.unit_name,
			l.unit_big_side, l.unit_factor, l.qty, l.reduced_qty, l.list_price, l.floor_price, l.unit_price, l.discount_pct,
			l.discount_per_unit, l.amount, l.order_discount_share, l.below_floor, l.note,
			COALESCE((SELECT sum(x.qty) FROM sale_lines x JOIN sale_orders so ON so.id = x.order_id WHERE x.booking_line_id = l.id AND so.status = 'completed'), 0)
		FROM booking_lines l WHERE l.id = $1 AND l.booking_id = $2`, pl.BookingLineID, bookingID).Scan(
		&l.ProductID, &unitID, &l.ProductCode, &l.ProductName, &l.UnitName, &side, &factor, &qty, &reduced, &l.ListPrice,
		&l.FloorPrice, &l.UnitPrice, &disc, &l.DiscountPerUnit, &l.Amount, &l.OrderDiscountShare, &l.BelowFloor, &l.Note, &before)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, inputErr("Món không có trong đơn đặt")
	}
	if err != nil {
		return nil, err
	}
	if unitID != nil {
		l.UnitID, l.UnitBigSide, l.UnitFactor = *unitID, units.BigSide(*side), factor.Rat
	}
	l.DiscountPct = disc.Rat
	left := new(big.Rat).Sub(new(big.Rat).Sub(qty.Rat, reduced.Rat), before.Rat)
	if pl.Qty.Cmp(left) > 0 {
		return nil, inputErr("%s: chỉ còn %s chưa lập hóa đơn", l.ProductCode, left.FloatString(3))
	}
	after := new(big.Rat).Add(before.Rat, pl.Qty)
	share := func(total int64) int64 {
		at := func(c *big.Rat) int64 {
			return money.Round(new(big.Rat).Quo(new(big.Rat).Mul(new(big.Rat).SetInt64(total), c), qty.Rat))
		}
		return at(after) - at(before.Rat)
	}
	l.Amount, l.OrderDiscountShare = share(l.Amount), min(share(l.OrderDiscountShare), share(l.Amount))
	l.Qty = new(big.Rat).Set(pl.Qty)
	if pl.Qty.Cmp(qty.Rat) == 0 {
		ps, err := loadPieces(ctx, tx, "booking_line_id", []int64{pl.BookingLineID})
		if err != nil {
			return nil, err
		}
		l.Pieces = ps[pl.BookingLineID]
	}
	return l, nil
}

func lineIDs(ls []PartLine) []int64 {
	out := make([]int64, len(ls))
	for i, l := range ls {
		out[i] = l.BookingLineID
	}
	return out
}

func lineQtys(ls []PartLine) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.Qty.FloatString(3)
	}
	return out
}

// CancelPart hủy hóa đơn phần id với lý do reason (Giao thiếu, Lùi chuyến; research R2). Tài khoản bán hàng làm được
// (FR-321), khác Cancel: chỉ hóa đơn phần chưa có phiếu thu, phiếu đổi trả (không có tiền phải hoàn; trả trước của
// đơn đặt tự chia lại cho các hóa đơn phần còn lại).
func CancelPart(ctx context.Context, tx pgx.Tx, actor *auth.User, now time.Time, id int64, reason string) error {
	if err := auth.Require(actor, auth.PermSell, "hủy hóa đơn phần"); err != nil {
		return err
	}
	var code, status string
	var booking *int64
	var paid int64
	var returns int
	err := tx.QueryRow(ctx, `SELECT o.code, o.status, o.booking_id, o.paid_cash + o.paid_transfer + b.receipts_total,
			(SELECT count(*) FROM sale_returns r WHERE r.order_id = o.id)
		FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id WHERE o.id = $1 FOR UPDATE OF o`, id).Scan(
		&code, &status, &booking, &paid, &returns)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	switch {
	case booking == nil:
		return inputErr("Đơn %s không phải hóa đơn phần", code)
	case status == StatusCancelled:
		return inputErr("Hóa đơn %s đã hủy", code)
	case returns > 0 || paid > 0:
		return inputErr("Hóa đơn %s đã có phiếu thu hoặc phiếu đổi trả: không hủy được", code)
	}
	if _, err := tx.Exec(ctx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = $2, cancelled_by = $3,
		cancel_reason = $4, cancel_refund = 0 WHERE id = $1`, id, now, actor.ID, reason); err != nil {
		return err
	}
	if err := restockOrder(ctx, tx, actor.ID, id); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Cancel, EntityType: audit.SaleOrder,
		EntityID: id, New: audit.Snapshot(fmt.Sprintf("Hủy hóa đơn phần %s, lý do: %s", code, reason),
			map[string]any{"code": code, "reason": reason, "refund": 0})})
}
