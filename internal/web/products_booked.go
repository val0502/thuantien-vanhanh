package web

import (
	"errors"
	"math/big"
	"net/http"
	"strconv"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
)

// Đơn đặt có một món (specs/005-don-dat câu chuyện 7 tiêu chí 2, contracts/man-hinh.md GET /products/{id}/booked)
// [BH-06]: mở từ ô Đang đặt của trang hàng hóa.

type bookedView struct {
	Product *catalog.Product
	Rows    []catalog.BookedRow
	Total   *big.Rat
	Cols    map[string]string
}

func (s *Server) productBooked(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, err := catalog.GetProduct(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return
	}
	rows, err := catalog.BookedList(r.Context(), s.DB, id)
	if err != nil {
		s.serverError(w, "đọc đơn đặt", err)
		return
	}
	v := bookedView{Product: p, Rows: rows, Total: new(big.Rat), Cols: map[string]string{"order": "Đơn đặt", "prep": "Soạn hàng", "road": "Đang giao"}}
	for _, x := range rows {
		v.Total.Add(v.Total, x.Qty)
	}
	s.render(w, r, http.StatusOK, "product_booked", "Đang đặt "+p.Code, v)
}

func (s *Server) productBookedRoutes() {
	s.route("GET /products/{id}/booked", auth.PermView, s.productBooked)
	s.route("GET /products/{id}/stock", auth.PermView, s.productStock)
}
