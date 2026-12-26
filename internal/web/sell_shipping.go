package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// Ô Giao hàng trên màn bán hàng (specs/004-giao-hang câu chuyện 1; contracts/man-hinh.md) [GH-01, GH-08].

func (s *Server) shippingRoutes() {
	s.route("POST /drafts/{id}/shipping", auth.PermSell, s.draftShipping)
	s.route("GET /customers/{id}/addresses", auth.PermSell, s.customerAddresses)
}

// shipBox là phần ô Giao hàng của mảnh nháp: ngày giao hiện trong ô (trống = ngày bán), ngày nhỏ nhất, Xe thu
// viết sẵn, địa chỉ cũ của khách để chọn. Sum: đã đủ địa chỉ và số, ô thu thành hai dòng (DayText là dòng hai).
// Vehicles, Couriers: xe, người còn dùng (và cái nháp đang chọn dù đã thôi dùng, để Hoàn thành báo, tiêu chí 7.6).
type shipBox struct {
	Date, Min string
	Fee       string
	Addrs     []delivery.Address
	Sum       bool
	DayText   string
	Vehicles  []delivery.Vehicle
	Couriers  []delivery.Courier
	Helpers   map[int64]bool
	vehicle   *int64
	driver    *int64
}

// IsVehicle, IsDriver: xe, tài xế id là cái nháp đang chọn.
func (b shipBox) IsVehicle(id int64) bool { return b.vehicle != nil && *b.vehicle == id }
func (b shipBox) IsDriver(id int64) bool  { return b.driver != nil && *b.driver == id }

func newShipBox(d *sales.Draft, day saleDay, now time.Time) shipBox {
	sh := d.Shipping
	b := shipBox{Date: day.Value, Min: day.Value, Helpers: map[int64]bool{}, vehicle: sh.VehicleID, driver: sh.DriverID}
	if !sh.Date.IsZero() {
		b.Date = sh.Date.Format(time.DateOnly)
	}
	if sh.CarrierFee != nil {
		b.Fee = money.Format(*sh.CarrierFee)
	}
	for _, h := range sh.Helpers {
		b.Helpers[h] = true
	}
	b.Sum = sh.Delivers() && sh.Address != "" && sh.Phone != ""
	if dt, err := time.ParseInLocation(time.DateOnly, b.Date, vnZone); err == nil {
		b.DayText = "Giao " + dt.Format("02/01")
		if n := now.In(vnZone); dt.Year() == n.Year() && dt.YearDay() == n.YearDay() {
			b.DayText = "Giao hôm nay " + dt.Format("02/01")
		}
	}
	return b
}

// loadCrew đọc xe, người để chọn trong nhóm Người đi giao.
func (b *shipBox) loadCrew(ctx context.Context, c db.Conn) error {
	vs, err := delivery.Vehicles(ctx, c, false)
	if err != nil {
		return err
	}
	for _, v := range vs {
		if v.Active || b.IsVehicle(v.ID) {
			b.Vehicles = append(b.Vehicles, v)
		}
	}
	cs, err := delivery.Couriers(ctx, c, false)
	if err != nil {
		return err
	}
	for _, x := range cs {
		if x.Active || b.IsDriver(x.ID) || b.Helpers[x.ID] {
			b.Couriers = append(b.Couriers, x)
		}
	}
	return nil
}

// draftShipping: POST /drafts/{id}/shipping, method = pickup | own | outside (pickup kèm later=1: Hẹn lấy), address,
// phone, date = YYYY-MM-DD (bằng ngày bán hoặc trống = mặc định ngày bán), ship_note, vehicle_id, driver_id,
// helpers (nhiều), carrier, carrier_fee (Xe thu).
func (s *Server) draftShipping(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	f := r.PostForm.Get
	in := sales.ShippingInput{Method: f("method"), Address: f("address"), Phone: f("phone"),
		Note: f("ship_note"), Carrier: f("carrier")}
	if in.Method == "pickup" && f("later") == "1" {
		in.Method = "later"
	}
	err := func() error {
		var err error
		if in.VehicleID, err = optIDPtr(f("vehicle_id")); err != nil {
			return &sales.InputError{Msg: "Xe không đúng"}
		}
		if in.DriverID, err = optIDPtr(f("driver_id")); err != nil {
			return &sales.InputError{Msg: "Tài xế không đúng"}
		}
		for _, v := range r.PostForm["helpers"] {
			h, err := optIDPtr(v)
			if err != nil {
				return &sales.InputError{Msg: "Phụ không đúng"}
			}
			if h != nil {
				in.Helpers = append(in.Helpers, *h)
			}
		}
		if v := strings.TrimSpace(f("carrier_fee")); v != "" {
			fee, err := parseMoney(v)
			if err != nil {
				return &sales.InputError{Msg: "Xe thu: " + err.Error()}
			}
			in.CarrierFee = fee
		}
		v := strings.TrimSpace(f("date"))
		if v == "" {
			return nil
		}
		day, err := time.ParseInLocation(time.DateOnly, v, vnZone)
		if err != nil {
			return &sales.InputError{Msg: "Ngày giao không hợp lệ"}
		}
		d, err := sales.GetDraft(r.Context(), s.DB, id)
		if err != nil {
			return err
		}
		sale := d.SaleDate
		if sale.IsZero() {
			n := s.Now().In(vnZone)
			sale = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, vnZone)
		}
		if !day.Equal(sale) {
			in.Date = day
		}
		return nil
	}()
	if err == nil {
		err = sales.SetDraftShipping(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
	}
	s.draftChanged(w, r, id, "", err)
}

// customerAddresses: GET /customers/{id}/addresses, danh sách địa chỉ giao cũ của khách (R5), mới trước.
func (s *Server) customerAddresses(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	list, err := delivery.PastAddresses(r.Context(), s.DB, id)
	if err != nil {
		s.serverError(w, "đọc địa chỉ cũ", err)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "addr_picks", "", list)
}

// optIDPtr đọc mã số trong ô chọn; trống là nil.
func optIDPtr(v string) (*int64, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return nil, strconv.ErrSyntax
	}
	return &n, nil
}
