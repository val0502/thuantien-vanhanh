package sales

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

// CancelInput là lý do hủy và hình thức hoàn tiền đã thu (FR-044).
type CancelInput struct {
	Reason       string
	RefundMethod string // MethodCash, MethodTransfer; chỉ cần khi đơn đã thu tiền
	// RefundAccountID: tài khoản chi hoàn chuyển khoản (009 FR-903); nil = tài khoản đơn đã thu, không có thì mặc định.
	RefundAccountID *int64
}

// Cancel hủy đơn id (câu chuyện 7): chỉ người có quyền cancel_sale, phải có lý do, đơn chưa hủy và chưa có
// phiếu đổi trả. Tiền đã thu (lúc bán, phiếu thu) ghi là phải hoàn, kèm hình thức hoàn. Trả đơn đã hủy.
func Cancel(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, in CancelInput) (*Order, error) {
	if err := auth.Require(actor, auth.PermCancelSale, "hủy đơn"); err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, inputErr("Hủy đơn phải ghi lý do")
	}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var code, status string
		var bookingID *int64
		err := tx.QueryRow(ctx, `SELECT code, status, booking_id FROM sale_orders WHERE id = $1 FOR UPDATE`, id).Scan(&code, &status, &bookingID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == StatusCancelled {
			return inputErr("Đơn %s đã hủy", code)
		}
		// Hóa đơn phần của đơn đặt (005): hủy qua trang Chờ giao (Lùi chuyến, Lùi, Giao thiếu) để thẻ khớp hóa đơn.
		if bookingID != nil {
			return inputErr("%s là hóa đơn phần của đơn đặt: hủy bằng Lùi chuyến, Lùi hoặc Giao thiếu ở trang Chờ giao", code)
		}
		var returns int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM sale_returns WHERE order_id = $1`, id).Scan(&returns); err != nil {
			return err
		}
		if returns > 0 {
			return inputErr("Đơn %s đã có phiếu trả, không hủy được", code)
		}
		// Tiền đã thu: tiền mặt, chuyển khoản lúc bán và phiếu thu (FR-044; đơn có phiếu đổi trả đã bị chặn ở trên).
		var refund int64
		if err := tx.QueryRow(ctx, `SELECT o.paid_cash + o.paid_transfer + b.receipts_total
			FROM sale_orders o JOIN sale_order_balances b ON b.order_id = o.id WHERE o.id = $1`, id).Scan(&refund); err != nil {
			return err
		}
		var method *string
		if refund > 0 {
			if in.RefundMethod != MethodCash && in.RefundMethod != MethodTransfer {
				return inputErr("Đơn %s đã thu %s: chọn hoàn bằng tiền mặt hay chuyển khoản", code, money.Format(refund))
			}
			method = &in.RefundMethod
		}
		pick := in.RefundAccountID
		if pick == nil { // mặc định là tài khoản đơn đã thu (trường hợp biên của 009), nếu còn dùng
			if err := tx.QueryRow(ctx, `SELECT a.id FROM sale_orders o JOIN bank_accounts a ON a.id = o.bank_account_id AND a.active
				WHERE o.id = $1`, id).Scan(&pick); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var xfer int64
		if method != nil && *method == MethodTransfer {
			xfer = refund
		}
		acct, err := resolveAcct(ctx, tx, pick, xfer)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = $2, cancelled_by = $3,
			cancel_reason = $4, cancel_refund = $5, cancel_refund_method = $6, cancel_refund_account_id = $7 WHERE id = $1`,
			id, now, actor.ID, reason, refund, method, acct); err != nil {
			return err
		}
		if err := restockOrder(ctx, tx, actor.ID, id); err != nil {
			return err
		}
		text := fmt.Sprintf("Hủy đơn %s, lý do: %s", code, reason)
		if refund > 0 {
			text += fmt.Sprintf("; phải hoàn %s (%s)", money.Format(refund), methodText(*method))
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Cancel, EntityType: audit.SaleOrder,
			EntityID: id, New: audit.Snapshot(text, map[string]any{
				"code": code, "reason": reason, "refund": refund, "refund_method": method,
			})})
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}
