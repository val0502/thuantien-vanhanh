package sales

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
)

// Ô giao trên nháp (specs/004-giao-hang câu chuyện 1; FR-201–203, FR-207).

// MsgShipMissing: đơn giao thiếu địa chỉ hoặc số điện thoại người nhận (tiêu chí 1.4, FR-202).
const MsgShipMissing = "Đơn giao cần địa chỉ và số điện thoại người nhận"

// Shipping là ô giao của nháp. Method: "pickup" (Khách lấy), "own" (Xe nhà), "outside" (Xe ngoài). Date zero =
// ngày bán. Carrier, CarrierFee: người chở, Xe thu của Xe ngoài (nội bộ, không in, không tính vào đơn).
type Shipping struct {
	Method     string
	Address    string
	Receiver   string
	Phone      string
	Date       time.Time
	Note       string
	Carrier    string
	CarrierFee *int64
}

// Delivers: nháp có giao (Xe nhà hoặc Xe ngoài).
func (s Shipping) Delivers() bool { return s.Method == "own" || s.Method == "outside" }

// ShippingInput là ô giao gửi lên khi lưu (thay cả ô giao).
type ShippingInput = Shipping

func (in *ShippingInput) clean() error {
	switch in.Method {
	case "pickup", "own", "outside":
	default:
		return inputErr("Cách giao không đúng")
	}
	for _, f := range []struct {
		what string
		v    *string
		max  int
	}{{"Địa chỉ giao", &in.Address, 300}, {"Người nhận", &in.Receiver, 120}, {"Số điện thoại", &in.Phone, 30},
		{"Ghi chú giao", &in.Note, 300}, {"Người chở", &in.Carrier, 120}} {
		*f.v = strings.TrimSpace(*f.v)
		if n := utf8.RuneCountInString(*f.v); n > f.max {
			return inputErr("%s dài %d ký tự, tối đa %d", f.what, n, f.max)
		}
	}
	if in.CarrierFee != nil && *in.CarrierFee < 0 {
		return inputErr("Xe thu không được âm")
	}
	return nil
}

// SetDraftShipping lưu ô giao của nháp (tiêu chí 1.2, 1.8). Đổi về Khách lấy giữ các ô. Chọn Xe nhà, Xe ngoài
// mà địa chỉ, người nhận, số đều trống và nháp có khách: điền theo lần giao gần nhất (hoặc danh bạ). Ngày giao
// trước ngày bán: lỗi nhập.
func SetDraftShipping(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, in ShippingInput) error {
	if err := in.clean(); err != nil {
		return err
	}
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		var sale *time.Time
		if err := tx.QueryRow(ctx, `SELECT sale_date FROM sale_drafts WHERE id = $1`, draftID).Scan(&sale); err != nil {
			return err
		}
		var date any
		if !in.Date.IsZero() {
			day := vnDay(in.Date)
			saleDay := vnDay(now)
			if sale != nil {
				saleDay = time.Date(sale.Year(), sale.Month(), sale.Day(), 0, 0, 0, 0, vnZone)
			}
			if day.Before(saleDay) {
				return inputErr("Ngày giao không được trước ngày bán")
			}
			date = day.Format(time.DateOnly)
		}
		if _, err := tx.Exec(ctx, `UPDATE sale_drafts SET ship_method = $2, ship_address = $3, ship_receiver = $4, ship_phone = $5,
			ship_date = $6::date, ship_note = $7, ship_carrier = $8, ship_carrier_fee = $9 WHERE id = $1`,
			draftID, in.Method, in.Address, in.Receiver, in.Phone, date, in.Note, in.Carrier, in.CarrierFee); err != nil {
			return err
		}
		return prefillShipping(ctx, tx, draftID)
	})
}

// prefillShipping điền địa chỉ, người nhận, số của nháp có giao mà ba ô còn trống, theo địa chỉ gần nhất của
// khách (tiêu chí 1.2); khách chưa có địa chỉ: người nhận, số theo danh bạ.
func prefillShipping(ctx context.Context, tx pgx.Tx, draftID int64) error {
	var method, addr, rcv, phone string
	var cust *int64
	if err := tx.QueryRow(ctx, `SELECT ship_method, ship_address, ship_receiver, ship_phone, customer_id FROM sale_drafts WHERE id = $1`,
		draftID).Scan(&method, &addr, &rcv, &phone, &cust); err != nil {
		return err
	}
	if method == "pickup" || cust == nil || addr != "" || rcv != "" || phone != "" {
		return nil
	}
	addr, rcv, phone, err := suggestShipping(ctx, tx, *cust)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE sale_drafts SET ship_address = $2, ship_receiver = $3, ship_phone = $4 WHERE id = $1`,
		draftID, addr, rcv, phone)
	return err
}

// suggestShipping là địa chỉ, người nhận, số tự điền cho khách cust: lần giao gần nhất, không có thì danh bạ.
func suggestShipping(ctx context.Context, tx pgx.Tx, cust int64) (addr, rcv, phone string, err error) {
	list, err := delivery.PastAddresses(ctx, tx, cust)
	if err != nil {
		return "", "", "", err
	}
	if len(list) > 0 {
		return list[0].Address, list[0].Receiver, list[0].Phone, nil
	}
	err = tx.QueryRow(ctx, `SELECT name, phone FROM customers WHERE id = $1`, cust).Scan(&rcv, &phone)
	return "", rcv, phone, err
}

// unfillShipping xóa địa chỉ, người nhận, số của nháp khi còn đúng chữ tự điền theo khách old (đổi khách sau khi
// chọn nhầm); đã sửa tay thì giữ.
func unfillShipping(ctx context.Context, tx pgx.Tx, draftID, old int64) error {
	var addr, rcv, phone string
	if err := tx.QueryRow(ctx, `SELECT ship_address, ship_receiver, ship_phone FROM sale_drafts WHERE id = $1`, draftID).
		Scan(&addr, &rcv, &phone); err != nil {
		return err
	}
	a, r, p, err := suggestShipping(ctx, tx, old)
	if err != nil || addr != a || rcv != r || phone != p || addr+rcv+phone == "" {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE sale_drafts SET ship_address = '', ship_receiver = '', ship_phone = '' WHERE id = $1`, draftID)
	return err
}

// loadShipping đọc ô giao của nháp d.
func loadShipping(ctx context.Context, c db.Conn, d *Draft) error {
	var date *time.Time
	s := &d.Shipping
	if err := c.QueryRow(ctx, `SELECT ship_method, ship_address, ship_receiver, ship_phone, ship_date, ship_note, ship_carrier,
		ship_carrier_fee FROM sale_drafts WHERE id = $1`, d.ID).Scan(&s.Method, &s.Address, &s.Receiver, &s.Phone, &date, &s.Note,
		&s.Carrier, &s.CarrierFee); err != nil {
		return err
	}
	if date != nil {
		s.Date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, vnZone)
	}
	return nil
}

// shipCheck: lý do đơn giao chưa Hoàn thành được (rỗng = được).
func (s Shipping) shipCheck() string {
	if s.Delivers() && (s.Address == "" || s.Phone == "") {
		return MsgShipMissing
	}
	return ""
}

// createDelivery ghi thông tin giao và chuyến của hóa đơn vừa lập từ nháp (tiêu chí 1.6); ngày giao trống là
// ngày bán sold.
func createDelivery(ctx context.Context, tx pgx.Tx, orderID int64, s Shipping, sold time.Time) error {
	if !s.Delivers() {
		return nil
	}
	date := s.Date
	if date.IsZero() {
		date = vnDay(sold)
	}
	return delivery.CreateForOrder(ctx, tx, orderID, delivery.Info{Method: s.Method, Address: s.Address, Receiver: s.Receiver,
		Phone: s.Phone, Date: date, Note: s.Note}, s.Carrier, s.CarrierFee)
}
