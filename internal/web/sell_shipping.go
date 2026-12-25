package web

import (
	"net/http"
	"strings"
	"time"

	"thuantien/internal/auth"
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
// viết sẵn, địa chỉ cũ của khách để chọn.
type shipBox struct {
	Date, Min string
	Fee       string
	Addrs     []delivery.Address
}

func newShipBox(d *sales.Draft, day saleDay) shipBox {
	b := shipBox{Date: day.Value, Min: day.Value}
	if !d.Shipping.Date.IsZero() {
		b.Date = d.Shipping.Date.Format(time.DateOnly)
	}
	if d.Shipping.CarrierFee != nil {
		b.Fee = money.Format(*d.Shipping.CarrierFee)
	}
	return b
}

// draftShipping: POST /drafts/{id}/shipping, method = pickup | own | outside, address, receiver, phone,
// date = YYYY-MM-DD (bằng ngày bán hoặc trống = mặc định ngày bán), note, carrier, carrier_fee (Xe thu).
func (s *Server) draftShipping(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	f := r.PostForm.Get
	in := sales.ShippingInput{Method: f("method"), Address: f("address"), Receiver: f("receiver"), Phone: f("phone"),
		Note: f("ship_note"), Carrier: f("carrier")}
	err := func() error {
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
