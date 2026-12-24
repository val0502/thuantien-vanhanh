package sales

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Payment là khoản khách trả khi thanh toán nháp (câu chuyện 4): tiền mặt khách đưa, chuyển khoản.
type Payment struct {
	Cash     int64
	Transfer int64
}

// Pay thanh toán nháp thành hóa đơn trong một giao dịch (FR-073): khóa nháp, dựng OrderInput với giá lẻ
// đã điền trên nháp, gọi Create (kiểm lại hàng còn kinh doanh, giá sàn hiện tại), gắn hóa đơn vào nháp.
// Nháp đã thanh toán: trả lại đúng hóa đơn đã có, không tạo thêm (bấm hai lần, hai máy cùng bấm). Người
// thanh toán là người bán. Bị từ chối thì nháp giữ nguyên.
func Pay(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, p Payment) (*Order, error) {
	var orderID int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		ld, err := lockDraft(ctx, tx, actor, now, draftID, "thanh toán nháp")
		if err != nil {
			return err
		}
		if ld.status == DraftPaid {
			orderID = *ld.orderID
			return nil
		}
		d, err := GetDraft(ctx, tx, draftID)
		if err != nil {
			return err
		}
		in := OrderInput{OrderDisc: d.OrderDisc, OrderDiscPct: d.OrderDiscPct, Note: d.Note, Cash: p.Cash, Transfer: p.Transfer,
			code: d.ReservedCode}
		if d.Customer != nil {
			in.CustomerID = d.Customer.ID
		}
		if d.Contractor != nil {
			in.ContractorID = d.Contractor.ID
		}
		for _, l := range d.Lines {
			in.Lines = append(in.Lines, LineInput{ProductID: l.ProductID, UnitID: l.UnitID, Qty: l.Qty, Price: l.Price,
				Disc: l.Disc, DiscPct: l.DiscPct, Note: l.Note, Pieces: l.Pieces, fromDraft: true, draftList: l.ListPrice})
		}
		for _, ch := range d.Charges {
			in.Charges = append(in.Charges, ChargeInput(ch))
		}
		o, err := Create(ctx, tx, actor, now, in)
		if err != nil {
			return err
		}
		orderID = o.ID
		_, err = tx.Exec(ctx, `UPDATE sale_drafts SET status = 'paid', order_id = $2, updated_at = $3 WHERE id = $1`,
			draftID, o.ID, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, orderID)
}
