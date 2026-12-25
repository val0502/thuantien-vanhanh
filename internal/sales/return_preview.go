package sales

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// errPreview dừng giao dịch xem trước để mọi thứ đã ghi bị bỏ.
var errPreview = errors.New("xem trước: bỏ")

// PreviewReturn tính phiếu đổi trả như CreateReturn (cùng luật, cùng làm tròn, cùng lỗi nhập) nhưng không ghi
// gì: chạy CreateReturn trong một giao dịch rồi bỏ. Trả thêm nợ đơn gốc sau phiếu. Dùng cho tab đổi trả ở
// màn hình bán hàng (tiêu chí 11.11).
func PreviewReturn(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, orderID int64, in ReturnInput) (*Return, int64, error) {
	var r *Return
	var debt int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var err error
		if r, err = createReturn(ctx, tx, actor, now, orderID, in, retOpts{trial: true}); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT debt FROM sale_order_balances WHERE order_id = $1`, orderID).Scan(&debt); err != nil {
			return err
		}
		return errPreview
	})
	if !errors.Is(err, errPreview) {
		return nil, 0, err
	}
	r.ID, r.Code = 0, ""
	return r, debt, nil
}
