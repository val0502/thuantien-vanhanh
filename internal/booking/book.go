package booking

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/bankacct"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// MsgRetailPrepay: khách lẻ không được nợ (003), nên đơn đặt của khách lẻ phải trả đủ trước (005 đề xuất 25).
const MsgRetailPrepay = sales.MsgRetailPrepay

// BookInput là tiền khách trả lúc đặt (trả trước, HD-01) và revision, ngày bán, số cần trả khung xem trước đã thấy
// (nil, trống = không kiểm; như sales.Payment).
type BookInput struct {
	Cash     int64
	Transfer int64
	// BankAccountID: tài khoản nhận phần chuyển khoản (specs/009-so-quy FR-903); nil = mặc định.
	BankAccountID *int64
	Revision  *int
	Day       string
	AmountDue *int64
}

// Book lưu nháp draftID thành đơn đặt (câu chuyện 1): chép dòng, giá lúc đặt, giảm, phụ thu, khách, thông tin giao;
// tiền trả lúc đặt thành phiếu thu đơn đặt; một phần giao chứa cả đơn, ở cột Đơn đặt, hoặc ở Soạn hàng trên một
// chuyến chờ nếu nháp đã chọn người đi giao (quyết định 10). Không ra hóa đơn. Nháp đã lưu: trả đơn đặt đã có.
func Book(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, in BookInput) (*Booking, error) {
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		src, err := sales.BuildBooking(ctx, tx, actor, now, draftID, sales.Payment{Cash: in.Cash, Transfer: in.Transfer,
			Revision: in.Revision, Day: in.Day, AmountDue: in.AmountDue})
		if err != nil {
			return err
		}
		if src.BookingID != 0 {
			id = src.BookingID
			return nil
		}
		o := src.Order
		if o.Customer == nil && o.PaidCash+o.PaidTransfer < o.AmountDue {
			return &InputError{MsgRetailPrepay}
		}
		if id, err = insertBooking(ctx, tx, actor, src); err != nil {
			return err
		}
		part, err := insertPart(ctx, tx, id, ColOrder, nil, now)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO part_lines (part_id, booking_line_id, qty)
			SELECT $1, id, qty FROM booking_lines WHERE booking_id = $2`, part, id); err != nil {
			return err
		}
		s := src.Shipping
		if s.Delivers() && (s.VehicleID != nil || s.DriverID != nil || len(s.Helpers) > 0 || s.Carrier != "" || s.CarrierFee != nil) {
			run, err := newRun(ctx, tx, actor.ID, now, s.Method, delivery.AssignInput{VehicleID: s.VehicleID, DriverID: s.DriverID,
				Helpers: s.Helpers, Carrier: s.Carrier, CarrierFee: s.CarrierFee})
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'prep', run_id = $2 WHERE id = $1`, part, run); err != nil {
				return err
			}
		}
		for _, p := range []struct {
			method string
			amount int64
		}{{sales.MethodCash, o.PaidCash}, {sales.MethodTransfer, o.PaidTransfer}} {
			if p.amount == 0 {
				continue
			}
			if _, err := insertPayment(ctx, tx, actor.ID, now, id, "in", p.method, p.amount, "Trả trước lúc đặt", in.BankAccountID); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Booking,
			EntityID: id, New: audit.Text(o.Code)}); err != nil {
			return err
		}
		return sales.MarkDraftBooked(ctx, tx, now, draftID, id)
	})
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}

func insertBooking(ctx context.Context, tx pgx.Tx, actor *auth.User, src *sales.BookingDraft) (int64, error) {
	o, s := src.Order, src.Shipping
	method := s.Method
	if method == "later" {
		method = "pickup"
	}
	var cust *int64
	var code, name, phone, addr *string
	if o.Customer != nil {
		cust, code, name, phone, addr = &o.Customer.ID, &o.Customer.Code, &o.Customer.Name, &o.Customer.Phone, &o.Customer.Address
	}
	var thau *int64
	if o.Contractor != nil {
		thau = &o.Contractor.ID
	}
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO bookings (code, created_at, created_by, customer_id, contractor_id, customer_code,
			customer_name, customer_phone, customer_address, price_list_id, note, ship_method, ship_address, ship_phone,
			ship_date, ship_note, goods_total, discount_pct, discount_amount, charges_total, rounding_step, rounding_mode,
			rounding_adj, amount_due)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, (SELECT id FROM price_lists WHERE code = $10), $11, $12, $13, $14, $15,
			$16, $17, $18, $19, $20, $21, $22, $23, $24) RETURNING id`,
		o.Code, src.Sold, actor.ID, cust, thau, code, name, phone, addr, o.PriceList, o.Note, method, s.Address, s.Phone,
		src.ShipDay, s.Note, o.GoodsTotal, db.Dec(o.DiscountPct), o.DiscountAmount, o.ChargesTotal, o.RoundingStep,
		string(o.RoundingMode), o.RoundingAdj, o.AmountDue).Scan(&id)
	if err != nil {
		return 0, err
	}
	if cust != nil && method != "pickup" { // sổ địa chỉ giao (specs/008-so-dia-chi-giao FR-803)
		if err := delivery.Remember(ctx, tx, actor.ID, *cust, s.Address, s.Phone, src.Sold, o.Code); err != nil {
			return 0, err
		}
	}
	for _, l := range o.Lines {
		var unit *int64
		var side *string
		if l.UnitID != 0 {
			unit = &l.UnitID
			s := string(l.UnitBigSide)
			side = &s
		}
		var lid int64
		if err := tx.QueryRow(ctx, `INSERT INTO booking_lines (booking_id, position, product_id, product_unit_id, product_code,
				product_name, unit_name, unit_big_side, unit_factor, qty, list_price, floor_price, unit_price, discount_pct,
				discount_per_unit, amount, order_discount_share, below_floor, note)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19) RETURNING id`,
			id, l.Position, l.ProductID, unit, l.ProductCode, l.ProductName, l.UnitName, side, db.Dec(l.UnitFactor), db.Dec(l.Qty),
			l.ListPrice, l.FloorPrice, l.UnitPrice, db.Dec(l.DiscountPct), l.DiscountPerUnit, l.Amount, l.OrderDiscountShare,
			l.BelowFloor, l.Note).Scan(&lid); err != nil {
			return 0, err
		}
		if err := sales.InsertPieces(ctx, tx, "booking_line_id", lid, l.Pieces); err != nil {
			return 0, err
		}
	}
	for _, ch := range o.Charges {
		if _, err := tx.Exec(ctx, `INSERT INTO booking_charges (booking_id, name, amount) VALUES ($1, $2, $3)`, id, ch.Name, ch.Amount); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func insertPart(ctx context.Context, tx pgx.Tx, bookingID int64, col string, run *int64, now time.Time) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO parts (booking_id, col, run_id, created_at) VALUES ($1, $2, $3, $4) RETURNING id`,
		bookingID, col, run, now).Scan(&id)
	return id, err
}

func insertPayment(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, bookingID int64, kind, method string, amount int64, note string,
	acctID *int64) (string, error) {
	var xfer int64
	if method == sales.MethodTransfer {
		xfer = amount
	}
	acct, err := bankacct.Resolve(ctx, tx, acctID, xfer)
	var ie *bankacct.InputError
	if errors.As(err, &ie) {
		return "", inputErr("%s", ie.Msg)
	}
	if err != nil {
		return "", err
	}
	code, err := sales.NextCode(ctx, tx, "TN")
	if err != nil {
		return "", err
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO booking_payments (code, booking_id, kind, method, amount, note, created_at, created_by, bank_account_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`, code, bookingID, kind, method, amount, note, now, actor, acct).Scan(&id); err != nil {
		return "", err
	}
	return code, audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Create, EntityType: audit.BookingPayment,
		EntityID: id, New: audit.Text(code)})
}

// newRun tạo một chuyến chờ (Soạn hàng) với người đi giao crew: số chuyến kế trong ngày, màu kế theo vòng 1..5.
func newRun(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, method string, crew delivery.AssignInput) (int64, error) {
	if err := crew.Clean(); err != nil {
		return 0, &InputError{err.Error()}
	}
	if method == "own" {
		crew.Carrier, crew.CarrierFee = "", nil
	} else {
		crew.VehicleID, crew.DriverID = nil, nil
	}
	c, err := delivery.CheckCrew(ctx, tx, crew, nil, "", nil, nil)
	var ie *delivery.InputError
	if errors.As(err, &ie) {
		return 0, &InputError{ie.Msg}
	}
	if err != nil {
		return 0, err
	}
	// Số chuyến tăng theo ngày lập (giờ Việt Nam); khóa theo ngày để hai máy lập cùng lúc không trùng số, màu.
	day := now.In(vnZone).Format(time.DateOnly)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('runs:' || $1))`, day); err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO runs (no, run_date, color, method, vehicle_id, driver_id, carrier, carrier_fee,
			created_at, created_by)
		SELECT COALESCE(max(no), 0) + 1, $1::date, (count(*) % 5) + 1, $2, $3, $4, $5, $6, $7, $8 FROM runs WHERE run_date = $1::date
		RETURNING id`, day, method, crew.VehicleID, crew.DriverID, crew.Carrier, crew.CarrierFee, now, actor).Scan(&id)
	if err != nil {
		return 0, err
	}
	for _, h := range c.Helpers {
		if _, err := tx.Exec(ctx, `INSERT INTO run_helpers (run_id, courier_id) VALUES ($1, $2)`, id, h.ID); err != nil {
			return 0, err
		}
	}
	if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Create, EntityType: audit.Run, EntityID: id}); err != nil {
		return 0, err
	}
	// Người gán lúc lập: mỗi thứ một dòng nhật ký, như Gán người của 004.
	for _, ch := range [][2]string{{"vehicle", c.Vehicle}, {"driver", c.Driver}, {"helpers", c.HelperText()},
		{"carrier", crew.Carrier}, {"carrier_fee", delivery.FeeText(crew.CarrierFee)}} {
		if ch[1] == "" {
			continue
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Run, EntityID: id,
			Field: ch[0], Old: audit.Text(""), New: audit.Text(ch[1])}); err != nil {
			return 0, err
		}
	}
	return id, nil
}
