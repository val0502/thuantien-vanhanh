package sales

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
)

// NoTakeInput là khung Khách không lấy (specs/004-giao-hang câu chuyện 6 tiêu chí 5–8).
type NoTakeInput struct {
	Reason string
	Refund string // cách hoàn khi khách đã trả: MethodCash, MethodTransfer (đang nợ thì trừ nợ trước)
}

// NoTake lập phiếu đổi trả toàn bộ hàng còn phải giao của hóa đơn orderID (quyết định 19, 23): lý do bắt buộc,
// không phí, không chặn theo số ngày được trả, thu ngân bấm được. Chỉ khi chuyến ở Chờ soạn, Đã soạn. Đã trả hết
// rồi (máy khác vừa bấm): lỗi nhập.
func NoTake(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in NoTakeInput) (*Return, error) {
	return noTake(ctx, c, actor, now, orderID, in, false)
}

// PreviewNoTake như NoTake nhưng không lưu: phiếu sẽ lập (tiền trả, trừ nợ, hoàn) để hiện trong khung.
func PreviewNoTake(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in NoTakeInput) (*Return, error) {
	var r *Return
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var err error
		if r, err = noTake(ctx, tx, actor, now, orderID, in, true); err != nil {
			return err
		}
		return errPreview
	})
	if !errors.Is(err, errPreview) {
		return nil, err
	}
	return r, nil
}

func noTake(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in NoTakeInput, trial bool) (*Return, error) {
	if err := auth.Require(actor, auth.PermSell, "trả hàng"); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" && !trial {
		return nil, inputErr("Ghi lý do khách không lấy")
	}
	if in.Refund == "" {
		in.Refund = MethodCash
	}
	if in.Refund != MethodCash && in.Refund != MethodTransfer {
		return nil, inputErr("Cách hoàn tiền không đúng")
	}
	var r *Return
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var code string
		err := tx.QueryRow(ctx, `SELECT code FROM sale_orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&code)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var step string
		err = tx.QueryRow(ctx, `SELECT step FROM delivery_trips WHERE order_id = $1 ORDER BY id LIMIT 1 FOR UPDATE`, orderID).Scan(&step)
		if errors.Is(err, pgx.ErrNoRows) {
			return inputErr("Đơn %s không giao, không có Khách không lấy", code)
		}
		if err != nil {
			return err
		}
		if step != "waiting" && step != "prepared" {
			return inputErr("Xe đã đi (%s): chờ xe về rồi làm phiếu đổi trả", delivery.StepLabel(step))
		}
		lines, err := soldLines(ctx, tx, orderID)
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(lines))
		for id := range lines {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		var back []ReturnLineInput
		for _, id := range ids {
			if left := new(big.Rat).Sub(lines[id].qty, lines[id].returned); left.Sign() > 0 {
				back = append(back, ReturnLineInput{SaleLineID: id, Qty: left})
			}
		}
		if len(back) == 0 {
			return inputErr("Đơn %s đã trả hết hàng", code)
		}
		r, err = createReturn(ctx, tx, actor, now, orderID, ReturnInput{Lines: back, Reason: in.Reason},
			retOpts{trial: trial, noTake: true, transfer: in.Refund == MethodTransfer})
		return err
	})
	return r, err
}
