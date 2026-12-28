package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
)

// Câu chuyện 4: danh sách đơn còn nợ, lập phiếu thu (contracts/man-hinh.md). Trang tạm: bảng trơn, mỗi đơn
// một biểu mẫu thu thêm; mở từ trang chính.

type debtsData struct {
	From, To string // chữ đã gõ (YYYY-MM-DD)
	List     *sales.DebtList
	XLSX     string // nút "Xuất Excel" (010 câu chuyện 6)
	Error    string
}

// parseDay đọc ngày YYYY-MM-DD (ô ngày của trình duyệt) theo giờ Việt Nam; trống = không lọc.
func parseDay(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, vnZone)
	if err != nil {
		return time.Time{}, errors.New("ngày " + strconv.Quote(s) + " sai, viết dạng 2026-12-31")
	}
	return t, nil
}

// salesDebts: GET /sales/debts?from=&to= (tiêu chí 4.5, 4.7).
func (s *Server) salesDebts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.renderDebts(w, r, http.StatusOK, q.Get("from"), q.Get("to"), "")
}

func (s *Server) renderDebts(w http.ResponseWriter, r *http.Request, status int, fromS, toS, msg string) {
	d := debtsData{From: fromS, To: toS, Error: msg}
	from, err1 := parseDay(fromS)
	to, err2 := parseDay(toS)
	if err := errors.Join(err1, err2); err != nil {
		d.Error = err.Error()
		s.render(w, r, http.StatusUnprocessableEntity, "sale_debts", "Đơn còn nợ", d)
		return
	}
	list, err := sales.Debts(r.Context(), s.DB, sales.DebtFilter{From: from, To: to})
	if err != nil {
		s.serverError(w, "đọc đơn còn nợ", err)
		return
	}
	if wantXLSX(r) {
		s.exportSaleDebts(w, r, list, fromS, toS)
		return
	}
	d.List, d.XLSX = list, xlsxHref(r)
	s.render(w, r, status, "sale_debts", "Đơn còn nợ", d)
}

// saleReceipt: POST /sales/{id}/receipts lập phiếu thu (tiêu chí 4.6, 4.8). back=order: gửi từ trang xem
// đơn, lỗi và kết quả về lại trang đơn; back=sell: từ tab hóa đơn ở màn hình bán hàng, trả mảnh hóa đơn
// (AC 11.10); không thì về danh sách nợ. Số sai, quá nợ: 422 kèm lời báo, không
// ghi gì.
func (s *Server) saleReceipt(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	fromOrder := r.PostForm.Get("back") == "order"
	fromSell := r.PostForm.Get("back") == "sell"
	// Từ khung chi tiết chuyến ở trang Chờ giao (004 tiêu chí 2.7): phiếu ghi chuyến, trả lại khung chi tiết.
	var trip int64
	fromTrip := r.PostForm.Get("back") == "deliveries"
	if fromTrip {
		var err error
		if trip, err = strconv.ParseInt(r.PostForm.Get("trip"), 10, 64); err != nil {
			http.Error(w, "chuyến không đúng", http.StatusUnprocessableEntity)
			return
		}
	}
	fail := func(msg string) {
		if fromTrip {
			s.renderTrip(w, r, http.StatusUnprocessableEntity, trip, msg, "")
			return
		}
		if fromSell {
			s.renderSellSale(w, r, http.StatusUnprocessableEntity, id, msg)
			return
		}
		if fromOrder || r.PostForm.Get("back") == "orders" {
			s.renderSale(w, r, http.StatusUnprocessableEntity, id, msg)
			return
		}
		s.renderDebts(w, r, http.StatusUnprocessableEntity, "", "", msg)
	}
	in := sales.ReceiptInput{Method: r.PostForm.Get("method"), BankAccountID: formAcct(r.PostForm, "bank_account")}
	amount, err := parseMoney(r.PostForm.Get("amount"))
	switch {
	case err != nil:
		fail("Số tiền thu: " + err.Error())
		return
	case amount == nil:
		fail("Chưa nhập số tiền thu")
		return
	}
	in.Amount = *amount
	if fromTrip {
		in.TripID = &trip
	}
	_, err = sales.AddReceipt(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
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
		s.serverError(w, "lập phiếu thu", err)
	case fromTrip:
		s.renderTrip(w, r, http.StatusOK, trip, "", "Đã lập phiếu thu")
	case fromSell:
		s.renderSellSaleNote(w, r, http.StatusOK, id, "", "Đã lập phiếu thu")
	case r.PostForm.Get("back") == "orders":
		s.renderSaleDetail(w, r, http.StatusOK, id, "", "Đã lập phiếu thu")
	case fromOrder:
		s.saved(w, r, "Đã lập phiếu thu", fmt.Sprintf("/sales/%d", id))
	default:
		s.saved(w, r, "Đã lập phiếu thu", "/sales/debts")
	}
}
