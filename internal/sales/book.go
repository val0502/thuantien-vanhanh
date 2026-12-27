package sales

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/units"
)

// MsgMustBook: nháp có giao (Xe nhà, Xe ngoài, Hẹn lấy) không Hoàn thành, mà Lưu đơn đặt (005 FR-301).
const MsgMustBook = "Đơn có giao: Lưu đơn đặt"

// MsgNotBooking: nháp Lấy ngay không là đơn đặt.
const MsgNotBooking = "Khách lấy ngay: Hoàn thành, không lưu đơn đặt"

// Books: nháp có giao là đơn đặt (Xe nhà, Xe ngoài, Hẹn lấy).
func (s Shipping) Books() bool { return s.Delivers() || s.Method == "later" }

// BookingDraft là đơn đặt dựng từ nháp: Order là hóa đơn Create sẽ lập từ nháp (đã quay lui, không lưu): dòng,
// giá, giảm, phụ thu, làm tròn, khách, tiền trả, mã đã giữ. BookingID khác 0: nháp đã lưu đơn đặt đó rồi.
type BookingDraft struct {
	Order     *Order
	Shipping  Shipping
	Sold      time.Time // lúc bán (đơn lùi ngày: 23:59 ngày đã chọn)
	ShipDay   time.Time // ngày giao; trống trên nháp thì ngày bán
	BookingID int64
}

// BuildBooking khóa nháp draftID trong tx và dựng đơn đặt (specs/005-don-dat câu chuyện 1, research R1): giữ mã
// BH cho nháp nếu chưa có, chạy Create trong savepoint rồi quay lui để lấy đúng con số hóa đơn sẽ có. Gói booking
// ghi đơn đặt rồi gọi MarkDraftBooked trong cùng tx.
func BuildBooking(ctx context.Context, tx pgx.Tx, actor *auth.User, now time.Time, draftID int64, p Payment) (*BookingDraft, error) {
	ld, err := lockDraft(ctx, tx, actor, now, draftID, "lưu đơn đặt")
	if err != nil {
		return nil, err
	}
	if ld.status == DraftPaid {
		var b *int64
		if err := tx.QueryRow(ctx, `SELECT booking_id FROM sale_drafts WHERE id = $1`, draftID).Scan(&b); err != nil {
			return nil, err
		}
		if b == nil {
			return nil, inputErr("Nháp đã Hoàn thành thành hóa đơn")
		}
		return &BookingDraft{BookingID: *b}, nil
	}
	d, err := GetDraft(ctx, tx, draftID)
	if err != nil {
		return nil, err
	}
	if p.Revision != nil && *p.Revision != d.Revision {
		return nil, ErrDraftChanged
	}
	if !d.Shipping.Books() {
		return nil, inputErr("%s", MsgNotBooking)
	}
	if msg := d.Shipping.shipCheck(); msg != "" {
		return nil, inputErr("%s", msg)
	}
	if d.ReservedCode == "" {
		if d.ReservedCode, err = nextCode(ctx, tx, "BH"); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE sale_drafts SET reserved_code = $2 WHERE id = $1`, draftID, d.ReservedCode); err != nil {
			return nil, err
		}
	}
	in := draftOrderInput(d, p)
	sold, _, err := soldAt(ctx, tx, now, d.SaleDate)
	if err != nil {
		return nil, err
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer sp.Rollback(ctx)
	o, err := Create(ctx, sp, actor, sold, in)
	if err != nil {
		return nil, err
	}
	if o, err = Get(ctx, sp, o.ID); err != nil {
		return nil, err
	}
	if err := sp.Rollback(ctx); err != nil {
		return nil, err
	}
	if (p.Day != "" && p.Day != vnDay(sold).Format(time.DateOnly)) || (p.AmountDue != nil && *p.AmountDue != o.AmountDue) {
		return nil, ErrDraftChanged
	}
	o.ID = 0
	day := d.Shipping.Date
	if day.IsZero() {
		day = vnDay(sold)
	}
	return &BookingDraft{Order: o, Shipping: d.Shipping, Sold: sold, ShipDay: day}, nil
}

// MarkDraftBooked đánh dấu nháp đã lưu thành đơn đặt bookingID (trong tx của BuildBooking).
func MarkDraftBooked(ctx context.Context, tx pgx.Tx, now time.Time, draftID, bookingID int64) error {
	_, err := tx.Exec(ctx, `UPDATE sale_drafts SET status = 'paid', booking_id = $2, updated_at = $3 WHERE id = $1`,
		draftID, bookingID, now)
	return err
}

// InsertPieces ghi quy cách ps cho dòng lineID ở cột col (booking_line_id cho dòng đơn đặt).
func InsertPieces(ctx context.Context, tx pgx.Tx, col string, lineID int64, ps []units.Piece) error {
	return insertPieces(ctx, tx, col, lineID, ps)
}

// draftOrderInput dựng OrderInput từ nháp với tiền khách trả p (giá lẻ đã điền trên nháp, khách, thầu, mã đã giữ).
func draftOrderInput(d *Draft, p Payment) OrderInput {
	in := OrderInput{OrderDisc: d.OrderDisc, OrderDiscPct: d.OrderDiscPct, Note: d.Note, Cash: p.Cash, Transfer: p.Transfer,
		BankAccountID: p.BankAccountID, code: d.ReservedCode}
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
	return in
}
