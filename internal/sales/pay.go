package sales

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Payment là khoản khách trả khi thanh toán nháp (câu chuyện 4): tiền mặt khách đưa, chuyển khoản.
// Revision: số lần sửa nháp lúc xem trước (specs/003-khach-hang research R5); nil = không kiểm (gọi thẳng,
// như 0.2.0).
type Payment struct {
	Cash     int64
	Transfer int64
	Revision *int
	// Day (YYYY-MM-DD), AmountDue: ngày bán, số khách cần trả khung xem trước đã hiện; khác lúc lưu (qua nửa
	// đêm, chủ đổi làm tròn) thì ErrDraftChanged (tiêu chí 3.10 của 003). Trống/nil: không kiểm.
	Day       string
	AmountDue *int64
}

// ErrDraftChanged: nháp đã đổi sau lần xem trước (tiêu chí 3.8 của 003): không lưu, xem lại.
var ErrDraftChanged = errors.New("Nháp vừa đổi, xem lại")

// MsgRetailDebt: khách lẻ không được nợ (003 quyết định 7, FR-104).
const MsgRetailDebt = "Khách lẻ không được nợ: chọn khách, hoặc thu đủ tiền"

// paid là kết quả thanh toán (thật hoặc thử) trong một giao dịch.
type paid struct {
	orderID  int64
	already  bool   // nháp đã thanh toán từ trước: orderID là hóa đơn đã có
	revision int    // revision nháp lúc thanh toán
	blocked  string // thử: lý do chưa cho Hoàn thành
}

// payTx thanh toán nháp trong tx: khóa nháp, dựng OrderInput với giá lẻ đã điền trên nháp, khách, thầu, mã
// đã giữ, gọi Create (kiểm lại hàng còn kinh doanh, giá sàn hiện tại). trial: chạy để xem trước (không kiểm
// revision; khách lẻ còn nợ thì ghi vào blocked thay vì lỗi; không đánh dấu nháp đã thanh toán).
func payTx(ctx context.Context, tx pgx.Tx, actor *auth.User, now time.Time, draftID int64, p Payment, trial bool) (*paid, error) {
	ld, err := lockDraft(ctx, tx, actor, now, draftID, "thanh toán nháp")
	if err != nil {
		return nil, err
	}
	if ld.status == DraftPaid {
		return &paid{orderID: *ld.orderID, already: true}, nil
	}
	d, err := GetDraft(ctx, tx, draftID)
	if err != nil {
		return nil, err
	}
	if !trial && p.Revision != nil && *p.Revision != d.Revision {
		return nil, ErrDraftChanged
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
	sold, entered, err := soldAt(ctx, tx, now, d.SaleDate)
	if err != nil {
		return nil, err
	}
	in.enteredAt = entered
	o, err := Create(ctx, tx, actor, sold, in)
	if err != nil {
		return nil, err
	}
	if !trial && ((p.Day != "" && p.Day != vnDay(sold).Format(time.DateOnly)) || (p.AmountDue != nil && *p.AmountDue != o.AmountDue)) {
		return nil, ErrDraftChanged
	}
	r := &paid{orderID: o.ID, revision: d.Revision}
	if msg := d.Shipping.shipCheck(); msg != "" {
		if !trial {
			return nil, inputErr("%s", msg)
		}
		r.blocked = msg // xem trước: chưa ghi thông tin giao (ô thiếu), khung xem trước vẽ theo ô của nháp
	} else if err := createDelivery(ctx, tx, actor.ID, now, o.ID, d.Shipping, sold); err != nil {
		return nil, err
	} else if o.Customer == nil && o.Debt > 0 {
		if !trial {
			return nil, inputErr("%s", MsgRetailDebt)
		}
		r.blocked = MsgRetailDebt
	}
	if !trial {
		_, err = tx.Exec(ctx, `UPDATE sale_drafts SET status = 'paid', order_id = $2, updated_at = $3 WHERE id = $1`,
			draftID, o.ID, now)
	}
	return r, err
}

// Pay thanh toán nháp thành hóa đơn trong một giao dịch (FR-073). Nháp đã thanh toán: trả lại đúng hóa đơn
// đã có, không tạo thêm (bấm hai lần, hai máy cùng bấm). p.Revision khác revision hiện tại: ErrDraftChanged.
// Khách lẻ còn nợ: lỗi nhập MsgRetailDebt. Bị từ chối thì nháp giữ nguyên.
func Pay(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, p Payment) (*Order, error) {
	var orderID int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := payTx(ctx, tx, actor, now, draftID, p, false)
		if err != nil {
			return err
		}
		orderID = r.orderID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, orderID)
}

// PayPreview là hóa đơn xem trước (câu chuyện 3 của 003): Order là hóa đơn Pay sẽ lưu (chưa lưu, ID không
// dùng được), mang mã đã giữ. QRAmount: số tiền QR (chuyển khoản; không có thì số còn nợ; 0 = không QR).
// Blocked: lý do không có nút Hoàn thành. PaidOrderID khác 0: nháp đã thanh toán, các trường khác trống.
type PayPreview struct {
	Order       *Order
	Revision    int
	QRAmount    int64
	Blocked     string
	PaidOrderID int64
	Day         string // ngày bán (YYYY-MM-DD, giờ Việt Nam), gửi lại lúc Hoàn thành
}

// PreviewPay giữ mã BH cho nháp ở lần đầu (giao dịch riêng, giữ cả khi tính thử lỗi; R5), rồi tính thử đúng
// đường Pay trong một giao dịch và quay lui: không lưu gì khác. Lỗi dữ liệu, giá sàn trả như Pay.
func PreviewPay(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, p Payment) (*PayPreview, error) {
	var paidID *int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		ld, err := lockDraft(ctx, tx, actor, now, draftID, "thanh toán nháp")
		if err != nil {
			return err
		}
		if ld.status == DraftPaid {
			paidID = ld.orderID
			return nil
		}
		var reserved *string
		if err := tx.QueryRow(ctx, `SELECT reserved_code FROM sale_drafts WHERE id = $1`, draftID).Scan(&reserved); err != nil {
			return err
		}
		if reserved != nil {
			return nil
		}
		code, err := nextCode(ctx, tx, "BH")
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE sale_drafts SET reserved_code = $2 WHERE id = $1`, draftID, code)
		return err
	})
	if err != nil {
		return nil, err
	}
	if paidID != nil {
		return &PayPreview{PaidOrderID: *paidID}, nil
	}
	tx, err := c.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	r, err := payTx(ctx, tx, actor, now, draftID, p, true)
	if err != nil {
		return nil, err
	}
	if r.already {
		return &PayPreview{PaidOrderID: r.orderID}, nil
	}
	o, err := Get(ctx, tx, r.orderID)
	if err != nil {
		return nil, err
	}
	pv := &PayPreview{Order: o, Revision: r.revision, Blocked: r.blocked, Day: vnDay(o.CreatedAt).Format(time.DateOnly)}
	switch {
	case o.PaidTransfer > 0:
		pv.QRAmount = o.PaidTransfer
	case o.Debt > 0:
		pv.QRAmount = o.Debt
	}
	return pv, nil
}
