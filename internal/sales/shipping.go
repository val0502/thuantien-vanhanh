package sales

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
)

// Ô giao trên nháp (specs/004-giao-hang câu chuyện 1; FR-201–203, FR-207).

// MsgShipMissing: đơn giao thiếu địa chỉ hoặc số điện thoại người nhận (tiêu chí 1.4, FR-202).
const MsgShipMissing = "Đơn giao cần địa chỉ và số điện thoại người nhận"

// Shipping là ô giao của nháp. Method: "pickup" (Khách lấy · Lấy ngay), "later" (Khách lấy · Hẹn lấy, câu
// chuyện 9), "own" (Xe nhà), "outside" (Xe ngoài). Date zero = ngày bán (Hẹn lấy: ngày hẹn). Người nhận là khách
// (quyết định 26). Người đi giao chọn lúc bán (câu chuyện 7): VehicleID, DriverID (Xe nhà), Carrier, CarrierFee
// (Xe ngoài: người chở, Xe thu nội bộ, không in), Helpers (phụ, cả hai cách).
type Shipping struct {
	Method     string
	Address    string
	Phone      string
	Date       time.Time
	Note       string
	VehicleID  *int64
	DriverID   *int64
	Helpers    []int64
	Carrier    string
	CarrierFee *int64
}

// Delivers: nháp có giao (Xe nhà hoặc Xe ngoài).
func (s Shipping) Delivers() bool { return s.Method == "own" || s.Method == "outside" }

// ShippingInput là ô giao gửi lên khi lưu (thay cả ô giao).
type ShippingInput = Shipping

func (in *ShippingInput) clean() error {
	switch in.Method {
	case "pickup", "later", "own", "outside":
	default:
		return inputErr("Cách giao không đúng")
	}
	for _, f := range []struct {
		what string
		v    *string
		max  int
	}{{"Địa chỉ giao", &in.Address, 300}, {"Số điện thoại", &in.Phone, 30},
		{"Ghi chú giao", &in.Note, 300}, {"Người chở", &in.Carrier, 120}} {
		*f.v = strings.TrimSpace(*f.v)
		if n := utf8.RuneCountInString(*f.v); n > f.max {
			return inputErr("%s dài %d ký tự, tối đa %d", f.what, n, f.max)
		}
	}
	if in.CarrierFee != nil && *in.CarrierFee < 0 {
		return inputErr("Xe thu không được âm")
	}
	crew := delivery.AssignInput{DriverID: in.DriverID, Helpers: in.Helpers}
	if err := crew.Clean(); err != nil {
		return inputErr("%s", err.Error())
	}
	in.Helpers = crew.Helpers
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
		helpers := in.Helpers
		if helpers == nil {
			helpers = []int64{}
		}
		if _, err := tx.Exec(ctx, `UPDATE sale_drafts SET ship_method = $2, ship_address = $3, ship_phone = $4,
			ship_date = $5::date, ship_note = $6, ship_carrier = $7, ship_carrier_fee = $8, ship_vehicle_id = $9,
			ship_driver_id = $10, ship_helpers = $11 WHERE id = $1`,
			draftID, in.Method, in.Address, in.Phone, date, in.Note, in.Carrier, in.CarrierFee, in.VehicleID, in.DriverID,
			helpers); err != nil {
			if pe := (*pgconn.PgError)(nil); errors.As(err, &pe) && pe.Code == "23503" {
				return inputErr("Không có xe hoặc người đi giao này")
			}
			return err
		}
		return prefillShipping(ctx, tx, draftID)
	})
}

// prefillShipping điền địa chỉ, số của nháp có giao mà hai ô còn trống, theo địa chỉ gần nhất của khách (tiêu
// chí 1.2, 7.2); khách chưa có địa chỉ: số theo danh bạ.
func prefillShipping(ctx context.Context, tx pgx.Tx, draftID int64) error {
	var method, addr, phone string
	var cust *int64
	if err := tx.QueryRow(ctx, `SELECT ship_method, ship_address, ship_phone, customer_id FROM sale_drafts WHERE id = $1`,
		draftID).Scan(&method, &addr, &phone, &cust); err != nil {
		return err
	}
	if (method != "own" && method != "outside") || cust == nil || addr != "" || phone != "" {
		return nil
	}
	addr, phone, err := suggestShipping(ctx, tx, *cust)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE sale_drafts SET ship_address = $2, ship_phone = $3 WHERE id = $1`, draftID, addr, phone)
	return err
}

// suggestShipping là địa chỉ, số tự điền cho khách cust: dòng sổ dùng gần nhất (lần giao gần nhất), không có thì
// thông tin khách (FR-804; dòng mới thêm chưa dùng không đổi điền sẵn, FR-805).
func suggestShipping(ctx context.Context, tx pgx.Tx, cust int64) (addr, phone string, err error) {
	a, ok, err := delivery.LastUsed(ctx, tx, cust)
	if err != nil || ok {
		return a.Address, a.Phone, err
	}
	err = tx.QueryRow(ctx, `SELECT address, phone FROM customers WHERE id = $1`, cust).Scan(&addr, &phone)
	return addr, phone, err
}

// unfillShipping xóa địa chỉ, số của nháp khi còn đúng chữ tự điền theo khách old (đổi khách sau khi chọn nhầm);
// đã sửa tay thì giữ.
func unfillShipping(ctx context.Context, tx pgx.Tx, draftID, old int64) error {
	var addr, phone string
	if err := tx.QueryRow(ctx, `SELECT ship_address, ship_phone FROM sale_drafts WHERE id = $1`, draftID).
		Scan(&addr, &phone); err != nil {
		return err
	}
	a, p, err := suggestShipping(ctx, tx, old)
	if err != nil || addr != a || phone != p || addr+phone == "" {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE sale_drafts SET ship_address = '', ship_phone = '' WHERE id = $1`, draftID)
	return err
}

// loadShipping đọc ô giao của nháp d.
func loadShipping(ctx context.Context, c db.Conn, d *Draft) error {
	var date *time.Time
	s := &d.Shipping
	if err := c.QueryRow(ctx, `SELECT ship_method, ship_address, ship_phone, ship_date, ship_note, ship_carrier,
		ship_carrier_fee, ship_vehicle_id, ship_driver_id, ship_helpers FROM sale_drafts WHERE id = $1`, d.ID).Scan(&s.Method,
		&s.Address, &s.Phone, &date, &s.Note, &s.Carrier, &s.CarrierFee, &s.VehicleID, &s.DriverID, &s.Helpers); err != nil {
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

// createDelivery ghi thông tin giao và chuyến của hóa đơn vừa lập từ nháp (tiêu chí 1.6, 7.5, 9.1); ngày giao
// trống là ngày bán sold. Hẹn lấy: chuyến hẹn lấy, không người đi. Xe, người đã thôi dùng: lỗi nhập.
func createDelivery(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, orderID int64, s Shipping, sold time.Time) error {
	info := draftDelivery(s, sold)
	if info == nil {
		return nil
	}
	var crew delivery.AssignInput
	switch s.Method {
	case "own":
		crew = delivery.AssignInput{VehicleID: s.VehicleID, DriverID: s.DriverID, Helpers: s.Helpers}
	case "outside":
		crew = delivery.AssignInput{Helpers: s.Helpers, Carrier: s.Carrier, CarrierFee: s.CarrierFee}
	}
	err := delivery.CreateForOrder(ctx, tx, actor, now, orderID, *info, crew)
	var ie *delivery.InputError
	if errors.As(err, &ie) {
		return inputErr("%s", ie.Msg)
	}
	return err
}

// draftDelivery là thông tin giao của ô giao s (hẹn lấy ghi là pickup), ngày giao trống = ngày bán sold; nil = Lấy
// ngay.
func draftDelivery(s Shipping, sold time.Time) *delivery.Info {
	method := s.Method
	switch {
	case s.Method == "later":
		method = "pickup"
	case !s.Delivers():
		return nil
	}
	date := s.Date
	if date.IsZero() {
		date = vnDay(sold)
	}
	return &delivery.Info{Method: method, Address: s.Address, Phone: s.Phone, Date: date, Note: s.Note}
}
