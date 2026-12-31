package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/sales"
)

// Ô Khách, ô Thầu, khung Khách mới, khung xem trước trên màn hình bán hàng (specs/003-khach-hang câu chuyện
// 2, 3; contracts/man-hinh.md của 003).

func (s *Server) customerRoutes() {
	s.route("GET /customers/search", auth.PermSell, s.customerSearch)
	s.route("GET /customers/new", auth.PermSell, s.customerNew)
	s.route("POST /customers", auth.PermSell, s.customerCreate)
	s.route("POST /drafts/{id}/customer", auth.PermSell, s.draftCustomer)
	s.route("POST /drafts/{id}/contractor", auth.PermSell, s.draftContractor)
	s.route("POST /drafts/{id}/customer-phone", auth.PermSell, s.draftCustomerPhone)
	s.route("POST /drafts/{id}/preview", auth.PermSell, s.draftPreview)
	s.route("POST /drafts/{id}/sale-date", auth.PermSell, s.draftSaleDate)
}

// draftSaleDate: POST /drafts/{id}/sale-date, day = YYYY-MM-DD (ô chọn ngày; trống = hôm nay). Câu chuyện 9.
func (s *Server) draftSaleDate(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	var day time.Time
	var err error
	if v := strings.TrimSpace(r.PostForm.Get("day")); v != "" {
		if day, err = time.ParseInLocation(time.DateOnly, v, vnZone); err != nil {
			err = &sales.InputError{Msg: "Ngày bán không hợp lệ"}
		}
	}
	if err == nil {
		err = sales.SetDraftSaleDate(r.Context(), s.DB, currentUser(r), s.Now(), id, day)
	}
	s.draftChanged(w, r, id, "", err)
}

// custPicks là danh sách chọn của ô Khách / ô Thầu.
type custPicks struct {
	Q    string
	Thau bool
	Hits []customers.Customer
	// Phone: chữ gõ là đúng một số (011 câu chuyện 1); Taken: số đó đã là của một khách trong Hits.
	Phone, Taken bool
}

func (s *Server) customerSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	d := custPicks{Q: q, Thau: r.URL.Query().Get("thau") == "1"}
	if q != "" {
		hits, err := customers.Search(r.Context(), s.DB, customers.SearchQuery{Text: q, ContractorsOnly: d.Thau})
		if err != nil {
			s.serverError(w, "tìm khách", err)
			return
		}
		d.Hits = hits
		if norm := customers.PhoneOf(q); norm != "" {
			d.Phone = true
			for _, h := range hits {
				d.Taken = d.Taken || customers.SamePhone(h.Phone, norm)
			}
		}
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "cust_picks", "", d)
}

// custForm là khung Khách mới (cũng dùng để sửa khách ở trang Khách hàng).
type custForm struct {
	Action       string
	Name         string
	Phone        string
	Address      string
	IsContractor bool
	Error        string
	Dup          string // số đã là của khách khác (011 tiêu chí 1.4): lời báo; không lưu được
	DupID        int64  // khách đang giữ số đó: nút "Chọn <mã>" ở màn bán hàng
	DupCode      string
	Edit         string // mã khách đang sửa; trống = tạo mới
}

func (f custForm) Title() string {
	if f.Edit != "" {
		return "Sửa thông tin " + f.Edit
	}
	if f.IsContractor {
		return "Thầu mới"
	}
	return "Khách mới"
}

// customerNew: chữ đã gõ ở ô chọn vào ô Tên, hoặc ô Điện thoại khi có từ 6 chữ số và chỉ gồm số, khoảng
// trắng, . - (tiêu chí 2.4).
func (s *Server) customerNew(w http.ResponseWriter, r *http.Request) {
	ten := strings.TrimSpace(r.URL.Query().Get("ten"))
	f := custForm{Action: "/customers", IsContractor: r.URL.Query().Get("thau") == "1"}
	digits := strings.Map(func(c rune) rune {
		if c >= '0' && c <= '9' {
			return c
		}
		return -1
	}, ten)
	if len(digits) >= 6 && strings.Trim(ten, "0123456789 .-") == "" {
		f.Phone = ten
	} else {
		f.Name = ten
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "cust_form", "", f)
}

func custInput(r *http.Request) customers.Input {
	return customers.Input{Name: r.PostForm.Get("name"), Phone: r.PostForm.Get("phone"), Address: r.PostForm.Get("address"),
		IsContractor: r.PostForm.Get("is_contractor") == "1"}
}

// custFail trả lời lỗi khi lưu khách: không quyền 403; dữ liệu sai, trùng số 422 kèm khung đã điền.
func (s *Server) custFail(w http.ResponseWriter, r *http.Request, f custForm, err error) bool {
	var fe *auth.ForbiddenError
	var ie *customers.InputError
	var de *customers.DuplicatePhoneError
	switch {
	case err == nil:
		return false
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.Is(err, customers.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &ie):
		f.Error = ie.Msg
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "sell", "cust_form", "", f)
	case errors.As(err, &de):
		f.Dup, f.DupID, f.DupCode = de.Error(), de.ID, de.Code
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "sell", "cust_form", "", f)
	default:
		s.serverError(w, "lưu khách", err)
	}
	return true
}

func (s *Server) customerCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	in := custInput(r)
	f := custForm{Action: "/customers", Name: in.Name, Phone: in.Phone, Address: in.Address, IsContractor: in.IsContractor}
	c, err := customers.Create(r.Context(), s.DB, currentUser(r), s.Now(), in)
	if s.custFail(w, r, f, err) {
		return
	}
	s.renderBlock(w, r, http.StatusCreated, "sell", "cust_created", "", c)
}

// idField đọc ô name: trống = 0; không phải số: lỗi nhập msg.
func idField(r *http.Request, name, msg string) (int64, error) {
	v := strings.TrimSpace(r.PostForm.Get(name))
	if v == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return 0, &sales.InputError{Msg: msg}
	}
	return id, nil
}

func (s *Server) draftCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	cust, err := idField(r, "customer", "Chưa chọn khách")
	if err == nil {
		err = sales.SetDraftCustomer(r.Context(), s.DB, currentUser(r), s.Now(), id, cust)
	}
	s.draftChanged(w, r, id, "", err)
}

// draftCustomerPhone: thêm số cho khách (đang không số) của nháp (011 tiêu chí 1.6). Lỗi số: 422 kèm lời báo.
func (s *Server) draftCustomerPhone(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	d, err := sales.GetDraft(r.Context(), s.DB, id)
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	if d.Customer == nil {
		s.draftFail(w, r, id, &sales.InputError{Msg: "Nháp chưa có khách"})
		return
	}
	_, err = customers.SetPhone(r.Context(), s.DB, currentUser(r), s.Now(), d.Customer.ID, r.PostForm.Get("phone"))
	var ie *customers.InputError
	var de *customers.DuplicatePhoneError
	switch {
	case errors.As(err, &ie):
		err = &sales.InputError{Msg: ie.Msg}
	case errors.As(err, &de):
		err = &sales.InputError{Msg: de.Error()}
	}
	s.draftChanged(w, r, id, "", err)
}

func (s *Server) draftContractor(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	thau, err := idField(r, "contractor", "Chưa chọn thầu")
	if err == nil {
		err = sales.SetDraftContractor(r.Context(), s.DB, currentUser(r), s.Now(), id, thau)
	}
	s.draftChanged(w, r, id, "", err)
}

// payForm đọc tiền mặt, chuyển khoản (và revision nếu có) của khung thanh toán, xem trước.
func payForm(r *http.Request) (sales.Payment, error) {
	var p sales.Payment
	cash, err1 := parseMoney(r.PostForm.Get("cash"))
	transfer, err2 := parseMoney(r.PostForm.Get("transfer"))
	if err := errors.Join(err1, err2); err != nil {
		return p, &sales.InputError{Msg: err.Error()}
	}
	if cash != nil {
		p.Cash = *cash
	}
	if transfer != nil {
		p.Transfer = *transfer
	}
	p.BankAccountID = formAcct(r.PostForm, "bank_account")
	if v := strings.TrimSpace(r.PostForm.Get("revision")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return p, &sales.InputError{Msg: "Khung xem trước sai, mở lại (F9)"}
		}
		p.Revision = &n
	}
	// Ngày bán, số khách cần trả khung đã hiện (tiêu chí 3.10 của 003).
	p.Day = strings.TrimSpace(r.PostForm.Get("pv_day"))
	if v := strings.TrimSpace(r.PostForm.Get("pv_due")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return p, &sales.InputError{Msg: "Khung xem trước sai, mở lại (F9)"}
		}
		p.AmountDue = &n
	}
	return p, nil
}

// sellPreviewData là khung hóa đơn xem trước (câu chuyện 3 của 003).
type sellPreviewData struct {
	DraftID int64
	P       *sales.PayPreview
	Cash    int64 // tiền mặt khách đưa (chưa trừ tiền thối)
	QR      *printQR
	NoBank  bool // có số tiền QR nhưng thiếu thông tin tài khoản
	Notice  string
	Account *int64 // tài khoản chọn ở ô trả tiền, giữ khi Hoàn thành (009 câu chuyện 1.10)
}

// Prepaid là số khách trả lúc đặt (đơn đặt, 005): tiền mặt tính vào đơn và chuyển khoản.
func (d sellPreviewData) Prepaid() int64 { return d.P.Order.PaidCash + d.P.Order.PaidTransfer }

func (s *Server) draftPreview(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	p, err := payForm(r)
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	p.Revision = nil
	s.renderPreview(w, r, http.StatusOK, id, p, "")
}

// renderPreview tính khung xem trước của nháp id với khoản trả p và vẽ nó (status), kèm lời báo notice.
func (s *Server) renderPreview(w http.ResponseWriter, r *http.Request, status int, id int64, p sales.Payment, notice string) {
	pv, err := sales.PreviewPay(r.Context(), s.DB, currentUser(r), s.Now(), id, p)
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	if pv.PaidOrderID != 0 {
		s.renderSellSale(w, r, http.StatusOK, pv.PaidOrderID, "")
		return
	}
	if pv.PaidBookingID != 0 {
		s.renderSellBooking(w, r, http.StatusOK, pv.PaidBookingID, "")
		return
	}
	data := sellPreviewData{DraftID: id, P: pv, Cash: p.Cash, Notice: notice, Account: p.BankAccountID}
	if pv.QRAmount > 0 {
		if data.QR, _, err = s.saleQR(r.Context(), p.BankAccountID, pv.QRAmount, pv.Order.Code); err != nil {
			s.serverError(w, "dựng mã QR", err)
			return
		}
		data.NoBank = data.QR == nil
	}
	s.renderBlock(w, r, status, "sell", "sell_preview", "", data)
}

// draftPayChanged: Hoàn thành với revision cũ (nháp vừa đổi): 409 kèm khung xem trước vẽ lại theo số mới.
func (s *Server) draftPayChanged(w http.ResponseWriter, r *http.Request, id int64, p sales.Payment) {
	p.Revision = nil
	s.renderPreview(w, r, http.StatusConflict, id, p, sales.ErrDraftChanged.Error())
}

// tabName là tên tab nháp: tên khách, khách lẻ thì trống (sell.js dùng "Nháp <số>").
func tabName(d *sales.Draft) string {
	if d.Customer == nil {
		return ""
	}
	return d.Customer.Name
}
