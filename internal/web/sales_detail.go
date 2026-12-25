package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Khung chi tiết đơn, phiếu trên trang Đơn hàng (tiêu chí 9.13, 9.14; FR-087 sửa 23/12/2026).

type saleDetailData struct {
	O      *sales.Order
	Trip   *delivery.Trip // chuyến giao (004 tiêu chí 5.2); nil = Khách lấy
	Log    []logLine
	Error  string
	Notice string
}

// saleDetail dựng khung chi tiết của đơn o, kèm chuyến giao nếu có.
func (s *Server) saleDetail(r *http.Request, o *sales.Order, msg, notice string) (saleDetailData, error) {
	d := saleDetailData{O: o, Error: msg, Notice: notice}
	t, err := delivery.TripOf(r.Context(), s.DB, o.ID)
	if err != nil || t == nil {
		return d, err
	}
	d.Trip, d.Log = t, tripLog(t, o)
	return d, nil
}

type returnDetailData struct{ Ret *sales.Return }

// saleView: GET /sales/{id}. HX: mảnh khung chi tiết; không: chuyển về trang Đơn hàng mở sẵn khung.
func (s *Server) saleView(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if !isHX(r) {
		if _, err := sales.Get(r.Context(), s.DB, id); errors.Is(err, sales.ErrNotFound) {
			http.NotFound(w, r)
			return
		} else if err != nil {
			s.serverError(w, "đọc đơn", err)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/sales?xem=sale-%d", id), http.StatusSeeOther)
		return
	}
	s.renderSaleDetail(w, r, http.StatusOK, id, "", "")
}

// returnView: GET /returns/{id}, như saleView cho phiếu đổi trả.
func (s *Server) returnView(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ret, err := sales.GetReturn(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc phiếu đổi trả", err)
		return
	}
	if !isHX(r) {
		http.Redirect(w, r, fmt.Sprintf("/sales?xem=return-%d", id), http.StatusSeeOther)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "sale_orders", "return_detail", "", returnDetailData{Ret: ret})
}

// renderSaleDetail vẽ mảnh khung chi tiết hóa đơn id, kèm lời báo lỗi msg hoặc lời báo đã làm notice.
func (s *Server) renderSaleDetail(w http.ResponseWriter, r *http.Request, status int, id int64, msg, notice string) {
	o, err := sales.Get(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn", err)
		return
	}
	d, err := s.saleDetail(r, o, msg, notice)
	if err != nil {
		s.serverError(w, "đọc chuyến giao", err)
		return
	}
	s.renderBlock(w, r, status, "sale_orders", "sale_detail", "", d)
}

var xemRe = regexp.MustCompile(`^(sale|return)-([0-9]{1,18})$`)

// detailHTML: mảnh khung cho xem= của trang Đơn hàng (mở sẵn khi tải lại, gửi link). Mã sai, không có: rỗng.
func (s *Server) detailHTML(r *http.Request, xem string) template.HTML {
	m := xemRe.FindStringSubmatch(strings.TrimSpace(xem))
	if m == nil {
		return ""
	}
	id, _ := strconv.ParseInt(m[2], 10, 64)
	var block string
	var data any
	if m[1] == "sale" {
		o, err := sales.Get(r.Context(), s.DB, id)
		if err != nil {
			return ""
		}
		d, err := s.saleDetail(r, o, "", "")
		if err != nil {
			return ""
		}
		block, data = "sale_detail", d
	} else {
		ret, err := sales.GetReturn(r.Context(), s.DB, id)
		if err != nil {
			return ""
		}
		block, data = "return_detail", returnDetailData{Ret: ret}
	}
	var b strings.Builder
	if err := s.pages["sale_orders"].ExecuteTemplate(&b, block, page{User: currentUser(r), Data: data}); err != nil {
		s.Log.Error("vẽ khung chi tiết", "err", err)
		return ""
	}
	return template.HTML(b.String())
}
