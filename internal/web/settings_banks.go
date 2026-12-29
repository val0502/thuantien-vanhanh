package web

import (
	"context"
	"errors"
	"net/http"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/db"
	"thuantien/internal/vietqr"
)

// ⚙ Thiết lập cửa hàng, tab Tài khoản ngân hàng (specs/009-so-quy câu chuyện 1.1–1.5, bản vẽ 16 tab 1) [TC-01].

func (s *Server) bankRoutes() {
	s.route("GET /settings/banks", auth.PermSell, s.banksPage)
	s.route("POST /settings/banks", auth.PermAdmin, s.bankAdd)
	s.route("POST /settings/banks/{id}", auth.PermAdmin, s.bankEdit)
	s.route("POST /settings/banks/{id}/default", auth.PermAdmin, s.bankAction(bankacct.SetDefault))
	s.route("POST /settings/banks/{id}/deactivate", auth.PermAdmin, s.bankAction(bankacct.Deactivate))
	s.route("POST /settings/banks/{id}/reactivate", auth.PermAdmin, s.bankAction(bankacct.Reactivate))
}

// bankForm: chữ đã gõ ở dòng thêm (ID 0) hoặc dòng sửa, giữ lại khi báo lỗi.
type bankForm struct {
	ID                                 int64
	BankCode, AccountNo, Holder, Label string
	Default                            bool
	Errors                             map[string]string
}

type banksData struct {
	Accounts []bankacct.Account
	Banks    []vietqr.Bank // cho ô chọn ngân hàng (bank_pick.js)
	CanEdit  bool
	Form     *bankForm
	Error    string // lỗi cả dòng (mặc định, thôi dùng)
	Warn     string
}

func (s *Server) renderBanks(w http.ResponseWriter, r *http.Request, status int, d banksData) {
	list, err := bankacct.List(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc tài khoản ngân hàng", err)
		return
	}
	d.Accounts, d.Banks, d.CanEdit = list, vietqr.Banks(), auth.Can(currentUser(r), auth.PermAdmin)
	if r.URL.Query().Get("warn") == "noqr" {
		d.Warn = bankacct.Warning(&bankacct.Account{})
	}
	s.render(w, r, status, "settings_banks", "Tài khoản ngân hàng", d)
}

func (s *Server) banksPage(w http.ResponseWriter, r *http.Request) { s.renderBanks(w, r, http.StatusOK, banksData{}) }

func readBankForm(r *http.Request) bankacct.Input {
	return bankacct.Input{BankCode: r.PostFormValue("bank"), AccountNo: r.PostFormValue("account_no"), Holder: r.PostFormValue("holder"),
		Label: r.PostFormValue("label"), Default: r.PostFormValue("default") != ""}
}

// bankFail trả lỗi thêm, sửa; true nếu đã trả.
func (s *Server) bankFail(w http.ResponseWriter, r *http.Request, f *bankForm, err error) bool {
	var ie *bankacct.InputError
	var fe *auth.ForbiddenError
	switch {
	case err == nil:
		return false
	case errors.Is(err, bankacct.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie):
		d := banksData{Form: f}
		if ie.Field == "" || f == nil {
			d.Error = ie.Msg
		} else {
			f.Errors = map[string]string{ie.Field: ie.Msg}
		}
		s.renderBanks(w, r, http.StatusUnprocessableEntity, d)
	default:
		s.serverError(w, "tài khoản ngân hàng", err)
	}
	return true
}

func bankFormForAccount(a *bankacct.Account) *bankForm {
	if a == nil {
		return &bankForm{}
	}
	return &bankForm{ID: a.ID, BankCode: a.BankCode, AccountNo: a.AccountNo, Holder: a.Holder, Label: a.Label}
}

func bankFormOf(id int64, in bankacct.Input) *bankForm {
	return &bankForm{ID: id, BankCode: in.BankCode, AccountNo: in.AccountNo, Holder: in.Holder, Label: in.Label, Default: in.Default}
}

// bankAdd: POST /settings/banks thêm tài khoản; ngân hàng không tạo được QR thì báo (T10).
func (s *Server) bankAdd(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	in := readBankForm(r)
	a, err := bankacct.Add(r.Context(), s.DB, currentUser(r), in)
	if s.bankFail(w, r, bankFormOf(0, in), err) {
		return
	}
	to := "/settings/banks"
	if bankacct.Warning(a) != "" {
		to += "?warn=noqr"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// bankEdit: POST /settings/banks/{id} sửa tài khoản.
func (s *Server) bankEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	in := readBankForm(r)
	if s.bankFail(w, r, bankFormOf(id, in), bankacct.Update(r.Context(), s.DB, currentUser(r), id, in)) {
		return
	}
	a, _ := bankacct.Get(r.Context(), s.DB, id)
	to := "/settings/banks"
	if bankacct.Warning(a) != "" {
		to += "?warn=noqr"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// bankAction: đặt mặc định, thôi dùng, dùng lại.
func (s *Server) bankAction(do func(ctx context.Context, c db.Conn, actor *auth.User, id int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := formFor(w, r)
		if !ok {
			return
		}
		if s.bankFail(w, r, nil, do(r.Context(), s.DB, currentUser(r), id)) {
			return
		}
		http.Redirect(w, r, "/settings/banks", http.StatusSeeOther)
	}
}
