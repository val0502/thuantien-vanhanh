package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Câu chuyện 6 trên web (contracts/man-hinh.md "GET /sales/{id}/return", "POST /sales/{id}/returns",
// "GET /returns/{id}/print"). Trang tạm; luật ai được trả, quá hạn kiểm trong sales.CreateReturn.

func (s *Server) returnRoutes() {
	s.route("GET /sales/{id}/return", auth.PermSell, s.saleReturnForm)
	s.route("POST /sales/{id}/returns", auth.PermSell, s.saleReturnCreate)
	s.route("GET /returns/{id}/print", auth.PermSell, s.returnPrint)
}

type saleReturnData struct {
	O     *sales.Order
	Cfg   *settings.SalesConfig
	Error string
}

func (s *Server) saleReturnForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderReturnForm(w, r, http.StatusOK, id, "")
}

func (s *Server) renderReturnForm(w http.ResponseWriter, r *http.Request, status int, id int64, msg string) {
	o, err := sales.Get(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn", err)
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	s.render(w, r, status, "sale_return", "Trả hàng đơn "+o.Code, saleReturnData{O: o, Cfg: cfg, Error: msg})
}

// saleReturnCreate: POST /sales/{id}/returns. line, qty lặp theo cặp (qty trống = không trả dòng đó),
// refund_cash, refund_transfer, credit, reason. Được: 303 về trang đơn; lỗi nhập: 422 trên trang trả hàng.
func (s *Server) saleReturnCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	fail := func(msg string) { s.renderReturnForm(w, r, http.StatusUnprocessableEntity, id, msg) }
	lines, qtys := r.PostForm["line"], r.PostForm["qty"]
	if len(lines) != len(qtys) {
		fail("Dòng trả và số lượng không khớp")
		return
	}
	var in sales.ReturnInput
	for i, l := range lines {
		if qtys[i] == "" {
			continue
		}
		lid, err := strconv.ParseInt(l, 10, 64)
		if err != nil {
			fail("Dòng trả sai")
			return
		}
		q, err := parseQty(qtys[i])
		if err != nil {
			fail("Số lượng trả: " + err.Error())
			return
		}
		in.Lines = append(in.Lines, sales.ReturnLineInput{SaleLineID: lid, Qty: q})
	}
	for _, f := range []struct {
		name, label string
		dst         *int64
	}{{"refund_cash", "Tiền mặt", &in.RefundCash}, {"refund_transfer", "Chuyển khoản", &in.RefundTransfer},
		{"credit", "Giữ cho đơn mới", &in.Credit}} {
		v, err := parseMoney(r.PostForm.Get(f.name))
		if err != nil {
			fail(f.label + ": " + err.Error())
			return
		}
		if v != nil {
			*f.dst = *v
		}
	}
	in.Reason = r.PostForm.Get("reason")
	_, err := sales.CreateReturn(r.Context(), s.DB, currentUser(r), time.Now(), id, in)
	var ie *sales.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.Is(err, sales.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie):
		fail(ie.Msg)
	case err != nil:
		s.serverError(w, "lập phiếu trả", err)
	default:
		s.saved(w, r, "Đã lập phiếu trả", fmt.Sprintf("/sales/%d", id))
	}
}

type returnPrintData struct {
	R   *sales.Return
	Cfg *settings.SalesConfig
}

// returnPrint: GET /returns/{id}/print phiếu trả (tiêu chí 6.9; contracts/phieu-in.md "Phiếu trả").
func (s *Server) returnPrint(w http.ResponseWriter, r *http.Request) {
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
		s.serverError(w, "đọc phiếu trả", err)
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "print_return", "print", "Phiếu trả "+ret.Code, returnPrintData{R: ret, Cfg: cfg})
}
