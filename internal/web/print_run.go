package web

import (
	"errors"
	"math/big"
	"net/http"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/settings"
)

// Bảng kê chuyến (specs/005-don-dat research R8, contracts/man-hinh.md GET /print/run/{id}) [GH-02]: các thẻ trên
// xe theo thứ tự lên xe, mỗi thẻ: hóa đơn phần (chưa đi thì mã đơn đặt), khách theo mã, nơi giao, hàng và số, ô ký
// nhận. Mẫu in riêng chờ đặc tả mẫu in; không in phí, cước của chuyến (FR-316).

type runPrintLine struct {
	Code, Name, Unit string
	Qty              *big.Rat
}

type runPrintCard struct {
	Code, Label, Customer, Address, Phone string
	Lines                                 []runPrintLine
}

type runPrintData struct {
	Run       *booking.Run
	Helpers   string
	Cfg       *settings.SalesConfig
	PrintedAt time.Time
	Cards     []runPrintCard
}

func (s *Server) runPrint(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ri, err := s.runInfo(r, id)
	if errors.Is(err, booking.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc chuyến", err)
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	data := runPrintData{Run: ri.R, Helpers: ri.Helpers, Cfg: cfg, PrintedAt: s.Now()}
	for i, pid := range ri.R.Parts {
		p, err := booking.GetPart(r.Context(), s.DB, pid)
		if err != nil {
			s.serverError(w, "đọc thẻ", err)
			return
		}
		b, err := booking.Get(r.Context(), s.DB, p.BookingID)
		if err != nil {
			s.serverError(w, "đọc đơn đặt", err)
			return
		}
		c := runPrintCard{Code: b.Code, Label: ri.Cards[i].Label, Customer: b.CustomerCode, Address: b.Address, Phone: b.Phone}
		if p.SaleOrderID != nil {
			if err := s.DB.QueryRow(r.Context(), `SELECT code FROM sale_orders WHERE id = $1`, *p.SaleOrderID).Scan(&c.Code); err != nil {
				s.serverError(w, "đọc hóa đơn phần", err)
				return
			}
			c.Label = ""
		}
		for _, l := range b.Lines {
			if q := p.Qty[l.ID]; q != nil && q.Sign() > 0 {
				c.Lines = append(c.Lines, runPrintLine{Code: l.Code, Name: l.Name, Unit: l.Unit, Qty: q})
			}
		}
		data.Cards = append(data.Cards, c)
	}
	s.renderBlock(w, r, http.StatusOK, "print_run", "print", "Bảng kê chuyến", data)
}
