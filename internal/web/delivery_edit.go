package web

import (
	"errors"
	"net/http"

	"thuantien/internal/auth"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Câu chuyện 6 (specs/004-giao-hang quyết định 19, 20): nút Sửa thông tin giao, Khách không lấy trên thẻ Chờ giao.

func (s *Server) deliveryEditRoutes() {
	s.route("GET /deliveries/trip/{trip}/edit", auth.PermSell, s.tripEditForm)
	s.route("POST /deliveries/{trip}/edit", auth.PermSell, s.tripEdit)
	s.route("GET /deliveries/trip/{trip}/notake", auth.PermSell, s.tripNoTakeForm)
	s.route("POST /deliveries/{trip}/notake", auth.PermSell, s.tripNoTake)
}

// editView là khung Sửa. Method: cách giao đang chọn (câu chuyện 9 tiêu chí 4–6: Xe nhà, Xe ngoài, Khách tự lấy);
// OnRoad: xe đã đi, không đổi sang Khách tự lấy được.
type editView struct {
	Method                     string
	OnRoad                     bool
	T                          *delivery.Trip
	O                          *sales.Order
	Address, Phone, Date, Note string
	Addrs                      []delivery.Address
	Done                       bool // chuyến đã giao: chỉ ghi chú, chỉ chủ
	Error                      string
}

func (s *Server) renderEdit(w http.ResponseWriter, r *http.Request, status int, id int64, form *editView) {
	tv, err := s.tripView(r, id)
	if errors.Is(err, delivery.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc chuyến", err)
		return
	}
	v := form
	if v == nil {
		i := tv.T.Info
		v = &editView{Method: i.Method, Address: i.Address, Phone: i.Phone, Date: i.Date.Format("2006-01-02"), Note: i.Note}
	}
	if v.Method == "" {
		v.Method = tv.T.Info.Method
	}
	v.T, v.O, v.Done = tv.T, tv.O, tv.T.Step == "delivered"
	v.OnRoad = tv.T.Step == "on_road" && tv.T.Info.Method != "pickup"
	if c := tv.O.Customer; c != nil && !v.Done {
		if v.Addrs, err = delivery.PastAddresses(r.Context(), s.DB, c.ID); err != nil {
			s.serverError(w, "đọc địa chỉ cũ", err)
			return
		}
	}
	s.renderBlock(w, r, status, "deliveries", "deliv_edit", "", v)
}

func (s *Server) tripEditForm(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "trip"); ok {
		s.renderEdit(w, r, http.StatusOK, id, nil)
	}
}

// tripEdit: POST /deliveries/{trip}/edit (tiêu chí 6.1–6.4). Lỗi: khung Sửa 422 giữ chữ đã gõ.
func (s *Server) tripEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	f := r.PostForm
	form := &editView{Method: f.Get("method"), Address: f.Get("address"), Phone: f.Get("phone"), Date: f.Get("date"), Note: f.Get("note")}
	day, err := parseDay(form.Date)
	if err != nil {
		form.Error = "Ngày giao không hợp lệ"
		s.renderEdit(w, r, http.StatusUnprocessableEntity, id, form)
		return
	}
	err = delivery.EditInfo(r.Context(), s.DB, currentUser(r), s.Now(), id, delivery.EditInput{Method: form.Method, Address: form.Address,
		Phone: form.Phone, Date: day, Note: form.Note})
	var ie *delivery.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ie):
		form.Error = ie.Msg
	case errors.As(err, &fe):
		form.Error = "Chuyến đã giao xong: chỉ chủ sửa được ghi chú giao"
	default:
		s.tripDone(w, r, id, err)
		return
	}
	s.renderEdit(w, r, http.StatusUnprocessableEntity, id, form)
}

type noTakeView struct {
	T              *delivery.Trip
	O              *sales.Order
	Goods          []string
	R              *sales.Return // phiếu sẽ lập (xem trước)
	Reason, Refund string
	Error          string
}

func (s *Server) renderNoTake(w http.ResponseWriter, r *http.Request, status int, id int64, v *noTakeView) {
	tv, err := s.tripView(r, id)
	if errors.Is(err, delivery.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc chuyến", err)
		return
	}
	if v == nil {
		v = &noTakeView{Refund: sales.MethodCash}
	}
	v.T, v.O, v.Goods = tv.T, tv.O, tv.Goods
	v.R, err = sales.PreviewNoTake(r.Context(), s.DB, currentUser(r), s.Now(), tv.O.ID, sales.NoTakeInput{Refund: v.Refund})
	var ie *sales.InputError
	if errors.As(err, &ie) { // xe đã đi, đã trả hết: báo, không mở khung
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "deliveries", "deliv_msg", "", ie.Msg)
		return
	}
	if err != nil {
		s.tripDone(w, r, id, err)
		return
	}
	s.renderBlock(w, r, status, "deliveries", "deliv_notake", "", v)
}

func (s *Server) tripNoTakeForm(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r, "trip"); ok {
		s.renderNoTake(w, r, http.StatusOK, id, nil)
	}
}

// tripNoTake: POST /deliveries/{trip}/notake (tiêu chí 6.5–6.8). Xong: bảng mới (thẻ đã rời bảng).
func (s *Server) tripNoTake(w http.ResponseWriter, r *http.Request) {
	id, ok := tripForm(w, r)
	if !ok {
		return
	}
	v := &noTakeView{Reason: r.PostForm.Get("reason"), Refund: r.PostForm.Get("refund")}
	t, err := delivery.Get(r.Context(), s.DB, id)
	if err != nil {
		s.tripDone(w, r, id, err)
		return
	}
	_, err = sales.NoTake(r.Context(), s.DB, currentUser(r), s.Now(), t.OrderID, sales.NoTakeInput{Reason: v.Reason, Refund: v.Refund})
	var ie *sales.InputError
	if errors.As(err, &ie) {
		v.Error = ie.Msg
		s.renderNoTake(w, r, http.StatusUnprocessableEntity, id, v)
		return
	}
	s.tripDone(w, r, id, err)
}
