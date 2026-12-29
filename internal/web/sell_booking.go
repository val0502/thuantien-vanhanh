package web

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/booking"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Lưu đơn đặt ở màn bán hàng (specs/005-don-dat câu chuyện 1, T006) [BH-06, HD-01].

func (s *Server) bookingRoutes() {
	s.route("POST /drafts/{id}/book", auth.PermSell, s.draftBook)
	s.route("GET /sell/booking/{id}", auth.PermSell, s.sellBooking)
	s.route("GET /print/booking/{id}", auth.PermSell, s.bookingPrint)
}

// draftBook: POST /drafts/{id}/book, Lưu đơn đặt ở khung xem trước (như Hoàn thành: revision, ngày bán, số cần
// trả khung đã hiện). Nháp vừa đổi: 409 kèm khung xem trước mới. Xong: mảnh đơn đặt chỉ xem.
func (s *Server) draftBook(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	p, err := payForm(r)
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	b, err := booking.Book(r.Context(), s.DB, currentUser(r), s.Now(), id, booking.BookInput{Cash: p.Cash,
		Transfer: p.Transfer, Revision: p.Revision, Day: p.Day, AmountDue: p.AmountDue, BankAccountID: p.BankAccountID})
	if errors.Is(err, sales.ErrDraftChanged) && isHX(r) {
		s.draftPayChanged(w, r, id, p)
		return
	}
	var be *booking.InputError
	if errors.As(err, &be) {
		err = &sales.InputError{Msg: be.Msg}
	}
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	if isHX(r) {
		s.renderSellBooking(w, r, http.StatusOK, b.ID, "")
		return
	}
	http.Redirect(w, r, "/sell", http.StatusSeeOther)
}

// sellBookingData là mảnh đơn đặt chỉ xem trên màn bán hàng.
type sellBookingData struct {
	B     *booking.Sheet
	Error string
}

func (s *Server) sellBooking(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderSellBooking(w, r, http.StatusOK, id, "")
}

// renderSellBooking vẽ mảnh đơn đặt id (status), kèm lời báo lỗi msg.
func (s *Server) renderSellBooking(w http.ResponseWriter, r *http.Request, status int, id int64, msg string) {
	b, err := booking.GetSheet(r.Context(), s.DB, id)
	if errors.Is(err, booking.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn đặt", err)
		return
	}
	s.renderBlock(w, r, status, "sell", "sell_booking", "", sellBookingData{B: b, Error: msg})
}

// bookingPrintData là phiếu đơn đặt: mẫu tạm tính có chữ ĐƠN ĐẶT, trả trước, còn lại (tiêu chí 1.6; chưa có
// chức năng mẫu in, research R8).
type bookingPrintData struct {
	B         *booking.Sheet
	Cfg       *settings.SalesConfig
	PrintedAt time.Time
	Lines     []printLine
	Totals    printTotals
}

// bookingPrint: GET /print/booking/{id}, phiếu đơn đặt.
func (s *Server) bookingPrint(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	b, err := booking.GetSheet(r.Context(), s.DB, id)
	if errors.Is(err, booking.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn đặt", err)
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	data := bookingPrintData{B: b, Cfg: cfg, PrintedAt: s.Now(), Totals: printTotals{Goods: b.GoodsTotal,
		Disc: b.DiscountAmount, Rounding: b.RoundingAdj, Due: b.AmountDue}}
	for _, ch := range b.Charges {
		data.Totals.Charges = append(data.Totals.Charges, sales.Charge{Name: ch.Name, Amount: ch.Amount})
	}
	for _, l := range b.Lines {
		data.Lines = append(data.Lines, newPrintLine(l.Code, l.Name, l.Unit, "", l.Qty, nil, l.UnitPrice, l.Amount))
	}
	s.renderBlock(w, r, http.StatusOK, "print_booking", "print", fmt.Sprintf("Phiếu đơn đặt %s", b.Code), data)
}
