package web

import (
	"errors"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/booking"
	"thuantien/internal/customers"
	"thuantien/internal/delivery"
	"thuantien/internal/money"
	"thuantien/internal/sales"
)

// Trang Khách hàng, Thầu, khung chi tiết, thu nợ theo khách (specs/003-khach-hang câu chuyện 4, 5, 8; bản vẽ 8
// tab B, C; contracts/man-hinh.md của 003).

func (s *Server) customerPageRoutes() {
	s.route("GET /customers", auth.PermSell, s.customerList)
	s.route("GET /contractors", auth.PermSell, s.contractorList)
	s.route("GET /customers/{id}", auth.PermSell, s.customerDetail)
	s.route("POST /customers/{id}", auth.PermSell, s.customerEdit)
	s.route("POST /customers/{id}/delete", auth.PermManageCustomers, s.customerDelete)
	s.route("POST /customers/{id}/receipts/plan", auth.PermSell, s.customerReceiptPlan)
	s.route("POST /customers/{id}/receipts", auth.PermSell, s.customerReceipt)
	s.route("GET /customers/import", auth.PermManageCustomers, s.customerImportForm)
	s.route("POST /customers/import", auth.PermManageCustomers, s.customerImport)
}

// custListData là trang Khách hàng (Thau = false) hoặc trang Thầu.
type custListData struct {
	Thau     bool
	Base     string // /customers hoặc /contractors
	Q        string
	DebtOnly bool
	P        *customers.ListPage
	XLSX     string // nút "Xuất Excel" (010 câu chuyện 6)
	Led      map[int64]customers.Led
	Open     string // ?xem={id}: địa chỉ khung chi tiết mở sẵn
	// CanImport: hiện nút "Nhập từ KiotViet" (chỉ người quản lý khách, câu chuyện 6).
	CanImport bool
}

func (d custListData) pageURL(n int) string {
	v := url.Values{}
	if d.Q != "" {
		v.Set("q", d.Q)
	}
	if d.DebtOnly {
		v.Set("no", "1")
	}
	if n > 1 {
		v.Set("page", strconv.Itoa(n))
	}
	if len(v) == 0 {
		return d.Base
	}
	return d.Base + "?" + v.Encode()
}

// PrevURL, NextURL: trang trước, sau (trống nếu không có).
func (d custListData) PrevURL() string {
	if d.P.Page <= 1 {
		return ""
	}
	return d.pageURL(d.P.Page - 1)
}

func (d custListData) NextURL() string {
	if d.P.Page >= d.P.Pages {
		return ""
	}
	return d.pageURL(d.P.Page + 1)
}

func (s *Server) customerList(w http.ResponseWriter, r *http.Request) {
	s.renderCustList(w, r, false)
}

func (s *Server) contractorList(w http.ResponseWriter, r *http.Request) {
	s.renderCustList(w, r, true)
}

func (s *Server) renderCustList(w http.ResponseWriter, r *http.Request, thau bool) {
	q := r.URL.Query()
	d := custListData{Thau: thau, Base: "/customers", Q: strings.TrimSpace(q.Get("q")), DebtOnly: !thau && q.Get("no") == "1",
		CanImport: !thau && auth.Can(currentUser(r), auth.PermManageCustomers)}
	title := "Khách hàng"
	if thau {
		d.Base, title = "/contractors", "Thầu"
	}
	if id, err := strconv.ParseInt(q.Get("xem"), 10, 64); err == nil && id > 0 {
		d.Open = fmt.Sprintf("/customers/%d", id)
	}
	if wantXLSX(r) {
		s.exportCustomers(w, r, customers.ListQuery{Text: d.Q, ContractorsOnly: thau, DebtOnly: d.DebtOnly})
		return
	}
	d.XLSX = xlsxHref(r)
	page, _ := strconv.Atoi(q.Get("page")) // sai: trang 1
	p, err := customers.List(r.Context(), s.DB, customers.ListQuery{Text: d.Q, ContractorsOnly: thau, DebtOnly: d.DebtOnly, Page: page})
	if err != nil {
		s.serverError(w, "đọc danh sách khách", err)
		return
	}
	d.P = p
	if thau {
		ids := make([]int64, len(p.Rows))
		for i, c := range p.Rows {
			ids[i] = c.ID
		}
		if d.Led, err = customers.LedStats(r.Context(), s.DB, ids); err != nil {
			s.serverError(w, "đọc số liệu thầu", err)
			return
		}
	}
	if isHX(r) {
		s.renderBlock(w, r, http.StatusOK, "customers", "cust_rows", "", d)
		return
	}
	s.render(w, r, http.StatusOK, "customers", title, d)
}

// custDetailData là khung chi tiết một khách (tiêu chí 4.2, 5.2, 8.1–8.3).
type custDetailData struct {
	C         *customers.Customer
	Debts     []sales.DebtOrder
	DebtTotal int64
	Led       []customers.LedOrder
	Bookings  []booking.Open     // đơn đặt đang mở (005 tiêu chí 1.7)
	Addrs     []delivery.Address // sổ địa chỉ giao (008 câu chuyện 2), không gồm địa chỉ của khách
	AddrForm  *addrForm          // dòng đang sửa, thêm bị báo lỗi: giữ chữ đã gõ
	Log       []audit.Row
	CanDelete bool // tài khoản có quyền xóa khách
	InUse     bool // khách đã có đơn, nháp: nút Xóa mờ
	Error     string
	Notice    string
	// Ô thu nợ giữ lại khi báo lỗi.
	Plan   *custPlan // dòng "Sẽ trừ…" vẽ sẵn (cách chia vừa đổi, tiêu chí 4.7); nil: lời nhắc
	Amount string
	Method string
	Picked map[int64]bool
}

func custID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return pathID(w, r, "id")
}

func (s *Server) customerDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := custID(w, r)
	if !ok {
		return
	}
	if !isHX(r) {
		http.Redirect(w, r, fmt.Sprintf("/customers?xem=%d", id), http.StatusSeeOther)
		return
	}
	if r.URL.Query().Get("sua") == "1" {
		c, err := customers.Get(r.Context(), s.DB, id)
		if errors.Is(err, customers.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			s.serverError(w, "đọc khách", err)
			return
		}
		s.renderBlock(w, r, http.StatusOK, "sell", "cust_form", "", custForm{Action: fmt.Sprintf("/customers/%d", id), Edit: c.Code,
			Name: c.Name, Phone: c.Phone, Address: c.Address, IsContractor: c.IsContractor})
		return
	}
	s.renderCustDetail(w, r, http.StatusOK, id, custDetailData{})
}

// renderCustDetail đọc khách id và vẽ khung chi tiết; d mang lời báo, ô thu nợ giữ lại.
func (s *Server) renderCustDetail(w http.ResponseWriter, r *http.Request, status int, id int64, d custDetailData) {
	ctx := r.Context()
	c, err := customers.Get(ctx, s.DB, id)
	if errors.Is(err, customers.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err == nil {
		d.C = c
		d.Debts, err = sales.CustomerDebtOrders(ctx, s.DB, id)
	}
	if err == nil && c.IsContractor {
		d.Led, err = customers.LedDebtOrders(ctx, s.DB, id)
	}
	if err == nil {
		d.Bookings, err = booking.OpenFor(ctx, s.DB, id)
	}
	if err == nil {
		d.Addrs, err = bookRows(ctx, s, id)
	}
	if err == nil {
		d.Log, err = customers.History(ctx, s.DB, id)
	}
	if err == nil {
		d.CanDelete = auth.Can(currentUser(r), auth.PermManageCustomers)
		if d.CanDelete {
			d.InUse, err = customers.InUse(ctx, s.DB, id)
		}
	}
	if err != nil {
		s.serverError(w, "đọc khách", err)
		return
	}
	for _, o := range d.Debts {
		d.DebtTotal += o.Debt
	}
	if d.Method == "" {
		d.Method = sales.MethodCash
	}
	s.renderBlock(w, r, status, "customers", "cust_detail", "", d)
}

func (s *Server) customerEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	in := custInput(r)
	f := custForm{Action: fmt.Sprintf("/customers/%d", id), Name: in.Name, Phone: in.Phone, Address: in.Address, IsContractor: in.IsContractor}
	c, err := customers.Update(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
	if c != nil {
		f.Edit = c.Code
	} else if old, e := customers.Get(r.Context(), s.DB, id); e == nil {
		f.Edit = old.Code
	}
	if s.custFail(w, r, f, err) {
		return
	}
	s.renderCustDetail(w, r, http.StatusOK, id, custDetailData{Notice: "Đã lưu thông tin khách"})
}

func (s *Server) customerDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := custID(w, r)
	if !ok {
		return
	}
	err := customers.Delete(r.Context(), s.DB, currentUser(r), s.Now(), id)
	var ie *customers.InputError
	switch {
	case errors.Is(err, customers.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &ie):
		s.renderCustDetail(w, r, http.StatusUnprocessableEntity, id, custDetailData{Error: ie.Msg})
	case err != nil:
		s.serverError(w, "xóa khách", err)
	case isHX(r):
		w.Header().Set("HX-Redirect", "/customers")
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Redirect(w, r, "/customers", http.StatusSeeOther)
	}
}

// receiptForm đọc số tiền, hình thức, các đơn đã tick của khung thu nợ theo khách.
func receiptForm(r *http.Request) (sales.CustomerReceiptInput, custDetailData, error) {
	d := custDetailData{Amount: strings.TrimSpace(r.PostForm.Get("amount")), Method: r.PostForm.Get("method"), Picked: map[int64]bool{}}
	in := sales.CustomerReceiptInput{Method: d.Method, Expect: r.PostForm.Get("plan"), BankAccountID: formAcct(r.PostForm, "bank_account")}
	for _, v := range r.PostForm["order"] {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return in, d, &sales.InputError{Msg: "Đơn đã chọn sai"}
		}
		in.Orders = append(in.Orders, id)
		d.Picked[id] = true
	}
	amt, err := parseMoney(d.Amount)
	if err != nil {
		return in, d, &sales.InputError{Msg: err.Error()}
	}
	if amt != nil {
		in.Amount = *amt
	}
	return in, d, nil
}

// planHint là lời nhắc khi chưa gõ số tiền (bản vẽ 8).
const planHint = "Không tick đơn nào: trừ vào đơn cũ nhất trước. Tick đơn: chỉ trừ các đơn đã tick."

// customerReceiptPlan: dòng "Sẽ trừ: BH… X · BH… Y" cho số tiền, các đơn đã tick (tiêu chí 4.3); không ghi.
func (s *Server) customerReceiptPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	in, _, err := receiptForm(r)
	p := &custPlan{Text: planHint, Class: "hint"}
	if err == nil {
		p, err = s.custPlan(r, id, in)
	}
	var ie *sales.InputError
	if errors.As(err, &ie) {
		p = &custPlan{Text: ie.Msg, Class: "hint warn"}
	} else if err != nil {
		s.serverError(w, "tính thu nợ", err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, p.HTML())
}

// custPlan là dòng "Sẽ trừ…" kèm cách chia (Key, gửi lại lúc lưu, tiêu chí 4.7).
type custPlan struct{ Text, Class, Key string }

func (p *custPlan) HTML() template.HTML {
	out := fmt.Sprintf(`<p class="%s" data-plan>%s</p>`, p.Class, html.EscapeString(p.Text))
	if p.Key != "" {
		out += fmt.Sprintf(`<input type="hidden" name="plan" value="%s">`, html.EscapeString(p.Key))
	}
	return template.HTML(out)
}

// custPlan tính cách chia số tiền in.Amount vào các đơn còn nợ của khách id (không ghi); chưa gõ số: lời nhắc.
func (s *Server) custPlan(r *http.Request, id int64, in sales.CustomerReceiptInput) (*custPlan, error) {
	if in.Amount == 0 {
		return &custPlan{Text: planHint, Class: "hint"}, nil
	}
	debts, err := sales.CustomerDebtOrders(r.Context(), s.DB, id)
	if err != nil {
		return nil, err
	}
	plan, err := sales.PlanCustomerReceipt(debts, in.Orders, in.Amount)
	if err != nil {
		return nil, err
	}
	var p []string
	for _, a := range plan {
		p = append(p, a.Code+" "+money.Format(a.Amount))
	}
	return &custPlan{Text: "Sẽ trừ: " + strings.Join(p, " · "), Class: "hint", Key: sales.PlanKey(plan)}, nil
}

func (s *Server) customerReceipt(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	in, d, err := receiptForm(r)
	var rs []sales.Receipt
	if err == nil {
		rs, err = sales.AddCustomerReceipt(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
	}
	var ie *sales.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.Is(err, customers.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.Is(err, sales.ErrPlanChanged):
		d.Error = err.Error()
		if d.Plan, err = s.custPlan(r, id, in); err != nil {
			var ie *sales.InputError
			if !errors.As(err, &ie) {
				s.serverError(w, "tính thu nợ", err)
				return
			}
			d.Plan = &custPlan{Text: ie.Msg, Class: "hint warn"}
		}
		s.renderCustDetail(w, r, http.StatusConflict, id, d)
	case errors.As(err, &ie):
		d.Error = ie.Msg
		s.renderCustDetail(w, r, http.StatusUnprocessableEntity, id, d)
	case err != nil:
		s.serverError(w, "thu nợ", err)
	default:
		var codes []string
		for _, rc := range rs {
			codes = append(codes, rc.Code+" "+money.Format(rc.Amount))
		}
		s.renderCustDetail(w, r, http.StatusOK, id, custDetailData{Notice: fmt.Sprintf("Đã lập %d phiếu thu: %s", len(rs), strings.Join(codes, ", "))})
	}
}

// custFieldName là tên trường của khách viết trong nhật ký.
func custFieldName(f string) string {
	switch f {
	case "name":
		return "Tên"
	case "phone":
		return "Điện thoại"
	case "address":
		return "Địa chỉ"
	case "is_contractor":
		return "Là thầu"
	case delivery.AuditField:
		return "Địa chỉ giao"
	}
	return f
}
