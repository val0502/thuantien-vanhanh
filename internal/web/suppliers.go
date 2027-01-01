package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/purchasing"
)

// Trang Nhà cung cấp (specs/006-nhap-hang câu chuyện 3; giao-dien.md mục nhập hàng 4): danh sách kèm nợ, chi tiết
// (phiếu nhập, phiếu chi, khối Công nợ, khối Trả tiền), sửa NCC, lập phiếu chi.

func (s *Server) supplierRoutes() {
	s.route("GET /suppliers", auth.PermPurchase, s.supplierList)
	s.route("GET /suppliers/{id}", auth.PermPurchase, s.supplierView)
	s.route("POST /suppliers/{id}", auth.PermPurchase, s.supplierUpdate)
	s.route("POST /suppliers/{id}/payouts", auth.PermPurchase, s.supplierPay)
	s.route("POST /suppliers/{id}/opening", auth.PermAdmin, s.supplierOpening)
}

func (s *Server) supplierList(w http.ResponseWriter, r *http.Request) {
	list, err := purchasing.ListSuppliers(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc nhà cung cấp", err)
		return
	}
	if wantXLSX(r) {
		s.exportSuppliers(w, r, list.Suppliers)
		return
	}
	s.render(w, r, http.StatusOK, "suppliers", "Nhà cung cấp", list)
}

// supPayForm là khối Trả tiền như đã gõ.
type supPayForm struct {
	Amount   string
	Purchase int64
	Method   string
	Note     string
	Account  *int64 // tài khoản chi chuyển khoản đã chọn (009 câu chuyện 1.8)
	Error    string
}

// supEditForm là khung Sửa như đã gõ.
type supEditForm struct {
	In    purchasing.SupplierInput
	Error string
}

type supDetail struct {
	S         *purchasing.Supplier
	Purchases []purchasing.PurchaseRow
	Payouts   []purchasing.PayoutRow
	Goods     int64 // tổng tiền hàng phiếu chưa hủy
	Paid      int64
	Open      []purchasing.PurchaseRow // phiếu còn nợ (Trừ vào)
	Pay       supPayForm
	Edit      *supEditForm // khác nil: mở khung Sửa (lỗi)
	Done      string       // mã phiếu chi vừa lập
	// Nợ đầu kỳ (đặc tả 011 T7): khung nhập cho chủ khi NCC chưa có khoản nào chưa hủy.
	CanOpening bool
	Opening    supOpeningForm
}

// supOpeningForm là khung Nợ đầu kỳ như đã gõ.
type supOpeningForm struct {
	Day, Amount, Note, Error string
}

func (s *Server) supplierView(w http.ResponseWriter, r *http.Request) {
	s.renderSupplier(w, r, http.StatusOK, supPayForm{Method: purchasing.MethodCash}, nil)
}

// renderSupplier vẽ trang chi tiết NCC {id} với khối Trả tiền pay và khung Sửa edit (nil: đóng).
func (s *Server) renderSupplier(w http.ResponseWriter, r *http.Request, status int, pay supPayForm, edit *supEditForm) {
	s.renderSupplierWith(w, r, status, pay, edit, nil)
}

// renderSupplierOpening vẽ lại trang NCC với khung Nợ đầu kỳ báo lỗi (422).
func (s *Server) renderSupplierOpening(w http.ResponseWriter, r *http.Request, form supOpeningForm) {
	s.renderSupplierWith(w, r, http.StatusUnprocessableEntity, supPayForm{Method: purchasing.MethodCash}, nil, &form)
}

func (s *Server) renderSupplierWith(w http.ResponseWriter, r *http.Request, status int, pay supPayForm, edit *supEditForm, opening *supOpeningForm) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	sup, err := purchasing.GetSupplier(ctx, s.DB, id)
	if errors.Is(err, purchasing.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc nhà cung cấp", err)
		return
	}
	d := supDetail{S: sup, Pay: pay, Edit: edit, Done: r.URL.Query().Get("paid")}
	if opening != nil {
		d.Opening = *opening
	}
	if d.Pay.Amount == "" && pay.Error == "" && sup.Debt > 0 {
		d.Pay.Amount = formatMoney(sup.Debt)
	}
	if d.Purchases, err = purchasing.SupplierPurchases(ctx, s.DB, id); err != nil {
		s.serverError(w, "đọc phiếu nhập", err)
		return
	}
	if d.Payouts, err = purchasing.SupplierPayouts(ctx, s.DB, id); err != nil {
		s.serverError(w, "đọc phiếu chi", err)
		return
	}
	d.CanOpening = auth.Can(currentUser(r), auth.PermAdmin)
	for _, p := range d.Purchases {
		if p.Opening && p.Status == "done" {
			d.CanOpening = false
		}
	}
	for i := len(d.Purchases) - 1; i >= 0; i-- { // Trừ vào: cũ nhất trước
		p := d.Purchases[i]
		if p.Status != "done" {
			continue
		}
		d.Goods += p.GoodsTotal
		d.Paid += p.Paid
		if p.Debt > 0 {
			d.Open = append(d.Open, p)
		}
	}
	s.render(w, r, status, "supplier", sup.Code+" · "+sup.Name, d)
}

// supplierOpening: POST /suppliers/{id}/opening nhập nợ đầu kỳ (đặc tả 011 T7). Lỗi: 422, khung mở, giữ chữ đã gõ.
func (s *Server) supplierOpening(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	f := r.PostForm
	form := supOpeningForm{Day: f.Get("day"), Amount: f.Get("amount"), Note: f.Get("note")}
	fail := func(msg string) {
		form.Error = msg
		s.renderSupplierOpening(w, r, form)
	}
	day, err := time.ParseInLocation("2006-01-02", form.Day, vnZone)
	if err != nil {
		fail("Chọn ngày nợ")
		return
	}
	amount, err := parseMoney(form.Amount)
	if err != nil || amount == nil {
		fail("Số nợ: nhập số tiền, vd 5.000.000")
		return
	}
	_, err = purchasing.CreateOpening(r.Context(), s.DB, currentUser(r), s.Now(), id, day, *amount, form.Note)
	var ie *purchasing.InputError
	switch {
	case errors.As(err, &ie):
		fail(ie.Msg)
	case err != nil:
		s.serverError(w, "nhập nợ đầu kỳ", err)
	default:
		http.Redirect(w, r, "/suppliers/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	}
}

func (s *Server) supplierPay(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	f := r.PostForm
	form := supPayForm{Amount: f.Get("amount"), Method: f.Get("method"), Note: f.Get("note"), Account: formAcct(f, "bank_account")}
	form.Purchase, _ = strconv.ParseInt(f.Get("purchase"), 10, 64)
	amount, err := parseMoney(form.Amount)
	if err != nil {
		form.Error = "Số tiền trả: " + err.Error()
		s.renderSupplier(w, r, http.StatusUnprocessableEntity, form, nil)
		return
	}
	var a int64
	if amount != nil {
		a = *amount
	}
	po, err := purchasing.Pay(r.Context(), s.DB, currentUser(r), s.Now(), purchasing.PayInput{SupplierID: id, PurchaseID: form.Purchase,
		Amount: a, Method: form.Method, Note: form.Note, BankAccountID: form.Account})
	var ie *purchasing.InputError
	if errors.As(err, &ie) {
		form.Error = ie.Msg
		s.renderSupplier(w, r, http.StatusUnprocessableEntity, form, nil)
		return
	}
	if err != nil {
		s.serverError(w, "lập phiếu chi", err)
		return
	}
	http.Redirect(w, r, "/suppliers/"+strconv.FormatInt(id, 10)+"?"+url.Values{"paid": {po.Code}}.Encode(), http.StatusSeeOther)
}

func (s *Server) supplierUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	f := r.PostForm
	in := purchasing.SupplierInput{Name: f.Get("name"), Phone: f.Get("phone"), Address: f.Get("address"), Note: f.Get("note"),
		BankCode: f.Get("bank_code"), BankAccount: f.Get("bank_account"), BankHolder: f.Get("bank_holder")}
	_, err = purchasing.UpdateSupplier(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
	var ie *purchasing.InputError
	switch {
	case errors.Is(err, purchasing.ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &ie):
		s.renderSupplier(w, r, http.StatusUnprocessableEntity, supPayForm{Method: purchasing.MethodCash}, &supEditForm{In: in, Error: ie.Msg})
		return
	case err != nil:
		s.serverError(w, "sửa nhà cung cấp", err)
		return
	}
	http.Redirect(w, r, "/suppliers/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// formatMoney viết số tiền vào ô nhập (1.284.500).
func formatMoney(x int64) string { return funcs["vnd"].(func(int64) string)(x) }
