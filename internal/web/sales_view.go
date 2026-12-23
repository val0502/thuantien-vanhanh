package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
)

// Câu chuyện 9: danh sách đơn, xem đơn (contracts/man-hinh.md "GET /sales", "GET /sales/{id}"). Trang tạm;
// có link in (câu chuyện 5), ô hủy đơn (câu chuyện 7); nút trả hàng thêm khi làm câu chuyện 6.

const maxPage = 100_000

type saleListData struct {
	Q          url.Values // bộ lọc đã gõ
	List       *sales.OrderList
	Page       int
	PrevURL    string
	NextURL    string
	Error      string
	StatusOpts [][2]string
}

var saleStatusOpts = [][2]string{{"", "Mọi trạng thái"}, {sales.StatusCompleted, "Hoàn thành"},
	{sales.StatusCancelled, "Đã hủy"}, {sales.StatusDebt, "Còn nợ"}}

// saleList: GET /sales?code=&from=&to=&seller=&status=&product=&page= (tiêu chí 9.1).
func (s *Server) saleList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !isLegacySaleList(q) {
		s.saleOrders(w, r)
		return
	}
	d := saleListData{Q: q, StatusOpts: saleStatusOpts, Page: 1}
	from, err1 := parseDay(q.Get("from"))
	to, err2 := parseDay(q.Get("to"))
	var err3 error
	if p := q.Get("page"); p != "" {
		// Giới hạn số trang để phép tính vị trí (trang × cỡ trang) không tràn số.
		if d.Page, err3 = strconv.Atoi(p); err3 != nil || d.Page < 1 || d.Page > maxPage {
			err3 = fmt.Errorf("trang %q sai", p)
		}
	}
	if err := errors.Join(err1, err2, err3); err != nil {
		d.Error = err.Error()
		s.render(w, r, http.StatusUnprocessableEntity, "sale_list", "Đơn bán", d)
		return
	}
	list, err := sales.List(r.Context(), s.DB, sales.ListQuery{Code: q.Get("code"), From: from, To: to, Seller: q.Get("seller"),
		Status: q.Get("status"), Product: q.Get("product"), Page: d.Page})
	var ie *sales.InputError
	if errors.As(err, &ie) {
		d.Error = ie.Msg
		s.render(w, r, http.StatusUnprocessableEntity, "sale_list", "Đơn bán", d)
		return
	}
	if err != nil {
		s.serverError(w, "tìm đơn", err)
		return
	}
	d.List = list
	pageURL := func(p int) string {
		v := url.Values{}
		for k, vs := range q {
			v[k] = vs
		}
		v.Set("page", strconv.Itoa(p))
		return "/sales?" + v.Encode()
	}
	if d.Page > 1 {
		d.PrevURL = pageURL(d.Page - 1)
	}
	if d.Page*sales.DefaultPageSize < list.Total {
		d.NextURL = pageURL(d.Page + 1)
	}
	s.render(w, r, http.StatusOK, "sale_list", "Đơn bán", d)
}

type saleViewData struct {
	O     *sales.Order
	Error string
}

// saleView: GET /sales/{id} (tiêu chí 9.2).
func (s *Server) saleView(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderSale(w, r, http.StatusOK, id, "")
}

func (s *Server) renderSale(w http.ResponseWriter, r *http.Request, status int, id int64, msg string) {
	o, err := sales.Get(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn", err)
		return
	}
	s.render(w, r, status, "sale_view", "Đơn "+o.Code, saleViewData{O: o, Error: msg})
}

// saleCancel: POST /sales/{id}/cancel hủy đơn (tiêu chí 7.1–7.4): reason, refund_method khi đã thu tiền.
// Lỗi nhập: 422 trên trang đơn.
func (s *Server) saleCancel(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	fromSell := r.PostForm.Get("back") == "sell" // từ tab hóa đơn ở màn hình bán hàng: trả mảnh (AC 11.10)
	_, err := sales.Cancel(r.Context(), s.DB, currentUser(r), time.Now(), id, sales.CancelInput{
		Reason: r.PostForm.Get("reason"), RefundMethod: r.PostForm.Get("refund_method")})
	var ie *sales.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.Is(err, sales.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie) && fromSell:
		s.renderSellSale(w, r, http.StatusUnprocessableEntity, id, ie.Msg)
	case errors.As(err, &ie):
		s.renderSale(w, r, http.StatusUnprocessableEntity, id, ie.Msg)
	case err != nil:
		s.serverError(w, "hủy đơn", err)
	case fromSell:
		s.renderSellSaleNote(w, r, http.StatusOK, id, "", "Đã hủy đơn")
	default:
		s.saved(w, r, "Đã hủy đơn", fmt.Sprintf("/sales/%d", id))
	}
}
