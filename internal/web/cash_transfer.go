package web

import (
	"errors"
	"net/http"
	"net/url"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
)

// Chuyển quỹ (specs/009-so-quy câu chuyện 4, bản vẽ 16 tab 4) [TC-01]: chủ, quản lý.

func (s *Server) cashTransferRoutes() {
	s.route("GET /cash/transfers/new", auth.PermManageCash, s.cashTransferNew)
	s.route("POST /cash/transfers", auth.PermManageCash, s.cashTransferCreate)
	s.route("GET /cash/transfers/{code}", auth.PermManageCash, s.cashTransferView)
	s.route("POST /cash/transfers/{code}/void", auth.PermManageCash, s.cashTransferVoid)
}

type transferForm struct {
	Funds []fundPick // quỹ đến: tiền mặt, tài khoản đang dùng
	From  []fundPick // quỹ đi: thêm tài khoản thôi dùng, quỹ chưa rõ tài khoản còn tiền (câu chuyện 4.4)
	Form  url.Values
	Error string
}

func (f transferForm) Val(name string) string { return f.Form.Get(name) }

func (s *Server) renderTransferForm(w http.ResponseWriter, r *http.Request, status int, form url.Values, msg string) {
	accts, err := bankacct.Active(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc tài khoản ngân hàng", err)
		return
	}
	d := transferForm{Funds: []fundPick{{"cash", "Tiền mặt (két)"}}, Form: form, Error: msg}
	for _, a := range accts {
		d.Funds = append(d.Funds, fundPick{cashbook.Account(a.ID).Key(), a.Display()})
	}
	d.From = append([]fundPick(nil), d.Funds...)
	bal, err := cashbook.Balances(r.Context(), s.DB, currentUser(r))
	if err != nil {
		s.serverError(w, "đọc tồn quỹ", err)
		return
	}
	for _, x := range bal.Funds {
		if x.Amount != 0 && (!x.Active || x.Fund == cashbook.Unknown) {
			state := "thôi dùng, "
			if x.Fund == cashbook.Unknown {
				state = ""
			}
			d.From = append(d.From, fundPick{x.Fund.Key(), x.Name + " (" + state + "còn " + formatMoney(x.Amount) + ")"})
		}
	}
	if d.Form == nil {
		d.Form = url.Values{"from": {"cash"}}
		if len(accts) > 0 {
			d.Form.Set("to", cashbook.Account(accts[0].ID).Key())
		}
	}
	s.render(w, r, status, "cash_transfer_new", "Chuyển quỹ", d)
}

func (s *Server) cashTransferNew(w http.ResponseWriter, r *http.Request) {
	s.renderTransferForm(w, r, http.StatusOK, nil, "")
}

func (s *Server) cashTransferCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	fail := func(msg string) { s.renderTransferForm(w, r, http.StatusUnprocessableEntity, f, msg) }
	amount, err := parseMoney(f.Get("amount"))
	if err != nil {
		fail("Số tiền: " + err.Error())
		return
	}
	if amount == nil {
		amount = new(int64)
	}
	from, err1 := cashbook.ParseFund(f.Get("from"))
	to, err2 := cashbook.ParseFund(f.Get("to"))
	if err := errors.Join(err1, err2); err != nil {
		fail(err.Error())
		return
	}
	t, err := cashbook.Transfer(r.Context(), s.DB, currentUser(r), s.Now(), cashbook.TransferInput{From: from, To: to, Amount: *amount, Note: f.Get("note")})
	var ie *cashbook.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ie):
		fail(ie.Msg)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "chuyển quỹ", err)
	default:
		http.Redirect(w, r, "/cash/transfers/"+t.Code, http.StatusSeeOther)
	}
}

type transferView struct {
	T         *cashbook.FundTransfer
	CanVoid   bool
	VoidError string
	Reason    string
}

func (s *Server) loadTransfer(w http.ResponseWriter, r *http.Request) *cashbook.FundTransfer {
	t, err := cashbook.GetTransfer(r.Context(), s.DB, r.PathValue("code"))
	if errors.Is(err, cashbook.ErrNotFound) {
		http.NotFound(w, r)
		return nil
	}
	if err != nil {
		s.serverError(w, "đọc chuyển quỹ", err)
		return nil
	}
	return t
}

func (s *Server) renderTransfer(w http.ResponseWriter, r *http.Request, status int, t *cashbook.FundTransfer, voidErr, reason string) {
	s.render(w, r, status, "cash_transfer", "Chuyển quỹ "+t.Code, transferView{T: t, CanVoid: !t.Voided, VoidError: voidErr, Reason: reason})
}

func (s *Server) cashTransferView(w http.ResponseWriter, r *http.Request) {
	if t := s.loadTransfer(w, r); t != nil {
		s.renderTransfer(w, r, http.StatusOK, t, "", "")
	}
}

func (s *Server) cashTransferVoid(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	t := s.loadTransfer(w, r)
	if t == nil {
		return
	}
	reason := r.PostForm.Get("reason")
	err := cashbook.Void(r.Context(), s.DB, currentUser(r), s.Now(), t.Code, reason)
	var ie *cashbook.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ie):
		s.renderTransfer(w, r, http.StatusUnprocessableEntity, t, ie.Msg, reason)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "hủy chuyển quỹ", err)
	default:
		http.Redirect(w, r, "/cash/transfers/"+t.Code, http.StatusSeeOther)
	}
}
