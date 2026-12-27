package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"thuantien/internal/access"
	"thuantien/internal/auth"
)

// Trang Tài khoản, Đổi mật khẩu của tôi (specs/007-tai-khoan-phan-quyen câu chuyện 1, bản vẽ 14).

func (s *Server) accountRoutes() {
	p := auth.PermManageAccess
	s.route("GET /accounts", p, s.accountList)
	s.route("POST /accounts", p, s.accountCreate)
	s.route("GET /accounts/{id}", p, s.accountView)
	s.route("POST /accounts/{id}/password", p, s.accountReset)
	s.route("POST /accounts/{id}/lock", p, s.accountLock)
	s.route("POST /accounts/{id}/unlock", p, s.accountLock)
	// Đổi mật khẩu của tôi: mọi tài khoản đã đăng nhập, kể cả đang phải đổi mật khẩu tạm (FR-505).
	s.public("GET /account/password", http.HandlerFunc(s.passwordForm))
	s.public("POST /account/password", http.HandlerFunc(s.passwordSave))
}

// accForm là khung + Tài khoản như đã gõ.
type accForm struct {
	Username   string
	Password   string
	RoleID     int64
	EmployeeID int64
	Note       string
}

type accListData struct {
	Accounts  []access.Account
	Roles     []access.RoleOption
	Employees []access.EmployeeOption
	Form      accForm
	Errors    access.FieldErrors
	Open      bool // mở sẵn khung tạo (lỗi, hay đến từ hồ sơ nhân viên)
}

func (s *Server) accountListData(r *http.Request, f accForm, errs access.FieldErrors, open bool) (*accListData, error) {
	ctx := r.Context()
	d := &accListData{Form: f, Errors: errs, Open: open}
	var err error
	if d.Accounts, err = access.Users(ctx, s.DB); err != nil {
		return nil, err
	}
	if d.Roles, err = access.RoleOptions(ctx, s.DB); err != nil {
		return nil, err
	}
	if d.Employees, err = access.FreeEmployees(ctx, s.DB); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Server) accountList(w http.ResponseWriter, r *http.Request) {
	f := accForm{Password: access.SuggestPassword()}
	open := false
	if e, err := strconv.ParseInt(r.URL.Query().Get("employee"), 10, 64); err == nil && e > 0 {
		f.EmployeeID, open = e, true
	}
	d, err := s.accountListData(r, f, nil, open)
	if err != nil {
		s.serverError(w, "đọc tài khoản", err)
		return
	}
	if f.RoleID == 0 {
		f.RoleID = suggestRole(d)
		d.Form = f
	}
	s.render(w, r, http.StatusOK, "account_list", "Tài khoản", d)
}

// suggestRole: vai trò chọn sẵn: theo chức vụ của nhân viên đã chọn, không thì Thu ngân (bản vẽ 14).
func suggestRole(d *accListData) int64 {
	for _, e := range d.Employees {
		if e.ID == d.Form.EmployeeID && e.SuggestRoleID != 0 {
			return e.SuggestRoleID
		}
	}
	for _, r := range d.Roles {
		if r.Name == string(auth.RoleCashier) {
			return r.ID
		}
	}
	return 0
}

func formInt(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(r.PostFormValue(name)), 10, 64)
	return n
}

func (s *Server) accountCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	f := accForm{Username: r.PostFormValue("username"), Password: r.PostFormValue("password"), RoleID: formInt(r, "role"),
		EmployeeID: formInt(r, "employee"), Note: r.PostFormValue("note")}
	in := access.UserInput{Username: f.Username, Password: f.Password, RoleID: f.RoleID, Note: f.Note}
	if f.EmployeeID > 0 {
		in.EmployeeID = &f.EmployeeID
	}
	a, err := access.CreateUser(r.Context(), s.DB, currentUser(r), in)
	var fe access.FieldErrors
	switch {
	case err == nil:
		http.Redirect(w, r, "/accounts/"+strconv.FormatInt(a.ID, 10), http.StatusSeeOther)
	case errors.As(err, &fe):
		d, err := s.accountListData(r, f, fe, true)
		if err != nil {
			s.serverError(w, "đọc tài khoản", err)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, "account_list", "Tài khoản", d)
	default:
		s.accountFail(w, r, 0, err)
	}
}

type accViewData struct {
	A      *access.Account
	Self   bool
	Error  string
	Reset  access.FieldErrors // lỗi khung Đặt lại mật khẩu (mở lại khung)
	Temp   string             // mật khẩu tạm gợi ý
	Roles  []roleChoice
	Groups []permGroup
	Locked bool // ô vai trò, bảng quyền mờ hết (chính mình, Giám đốc khi người xem không phải Giám đốc)
	// Takeover: lý do nút Đặt lại mật khẩu, Mở khóa mờ (tài khoản có quyền người xem không có, đặc tả 1.5); "" là được.
	Takeover string
}

// roleChoice là một vai trò trong ô Vai trò của trang tài khoản; Lock: người xem không gán được (đề xuất 17).
type roleChoice struct {
	access.RoleOption
	Lock bool
	Why  string
}

func (s *Server) renderAccount(w http.ResponseWriter, r *http.Request, id int64, status int, msg string, reset access.FieldErrors) {
	a, err := access.User(r.Context(), s.DB, id)
	if errors.Is(err, access.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc tài khoản", err)
		return
	}
	u := currentUser(r)
	d := accViewData{A: a, Self: a.ID == u.ID, Error: msg, Reset: reset, Temp: access.SuggestPassword()}
	if err := s.accountGrid(r, u, &d); err != nil {
		s.serverError(w, "đọc quyền tài khoản", err)
		return
	}
	s.render(w, r, status, "account_view", a.Username, d)
}

// accountGrid điền ô Vai trò và bảng quyền (câu chuyện 2.4): cột vai trò, ô Theo vai trò / Bật riêng / Tắt riêng,
// kết quả; ô nào làm tài khoản có thêm quyền người xem không có thì mờ (máy chủ cũng chặn, access.SetOverride).
func (s *Server) accountGrid(r *http.Request, u *auth.User, d *accViewData) error {
	ctx := r.Context()
	target, err := auth.UserByID(ctx, s.DB, d.A.ID)
	if err != nil {
		return err
	}
	d.Takeover = access.TakeoverError(u, target)
	role, err := access.Role(ctx, s.DB, d.A.RoleID)
	if err != nil {
		return err
	}
	over, err := access.Overrides(ctx, s.DB, d.A.ID)
	if err != nil {
		return err
	}
	opts, err := access.RoleOptions(ctx, s.DB)
	if err != nil {
		return err
	}
	for _, o := range opts {
		why, err := access.RoleGrantError(ctx, s.DB, u, o.ID)
		if err != nil {
			return err
		}
		d.Roles = append(d.Roles, roleChoice{RoleOption: o, Lock: why != "" && o.ID != d.A.RoleID, Why: why})
	}
	d.Locked = d.Self || target.Director && !u.Director
	d.Groups = groupPerms(func(p auth.PermInfo) permLine {
		has := role.Director || role.Has[p.Code]
		l := permLine{RoleHas: has, State: access.FromRole, Result: auth.Can(target, p.Code)}
		if allow, ok := over[p.Code]; ok {
			l.State = access.Off
			if allow {
				l.State = access.On
			}
		}
		grant := auth.Can(u, p.Code) || l.Result
		all := d.Locked || target.Director
		l.LockOn, l.LockRole, l.LockOff = all || !grant, all || has && !grant, all
		return l
	})
	return nil
}

func (s *Server) accountView(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderAccount(w, r, id, http.StatusOK, "", nil)
}

// accountFail báo lỗi của việc trên tài khoản id (0: trang danh sách).
func (s *Server) accountFail(w http.ResponseWriter, r *http.Request, id int64, err error) {
	var fe *auth.ForbiddenError
	var ie *access.InputError
	var ferr access.FieldErrors
	switch {
	case errors.Is(err, access.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe) && r.Header.Get("HX-Request") != "":
		// htmx không thay phần trang bằng trang 403; app.js hiện lời báo chữ này.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, fe.Error())
	case errors.As(err, &fe) && id > 0:
		s.renderAccount(w, r, id, http.StatusForbidden, fe.Error(), nil)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie) && id > 0:
		s.renderAccount(w, r, id, http.StatusUnprocessableEntity, ie.Msg, nil)
	case errors.As(err, &ferr) && id > 0:
		s.renderAccount(w, r, id, http.StatusUnprocessableEntity, "", ferr)
	default:
		s.serverError(w, "tài khoản", err)
	}
}

func (s *Server) accountReset(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	if err := access.ResetPassword(r.Context(), s.DB, currentUser(r), id, r.PostFormValue("password")); err != nil {
		s.accountFail(w, r, id, err)
		return
	}
	http.Redirect(w, r, "/accounts/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) accountLock(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var err error
	if strings.HasSuffix(r.URL.Path, "/unlock") {
		err = access.Unlock(r.Context(), s.DB, currentUser(r), id)
	} else {
		err = access.Lock(r.Context(), s.DB, currentUser(r), id)
	}
	if err != nil {
		s.accountFail(w, r, id, err)
		return
	}
	http.Redirect(w, r, "/accounts/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

type passwordData struct {
	MustChange bool
	Errors     access.FieldErrors
}

// signedIn trả tài khoản đang đăng nhập; chưa đăng nhập thì đưa về trang đăng nhập (đường dẫn public).
func (s *Server) signedIn(w http.ResponseWriter, r *http.Request) *auth.User {
	u := currentUser(r)
	if u == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
	return u
}

func (s *Server) passwordForm(w http.ResponseWriter, r *http.Request) {
	u := s.signedIn(w, r)
	if u == nil {
		return
	}
	s.render(w, r, http.StatusOK, "account_password", "Đổi mật khẩu", passwordData{MustChange: u.MustChange})
}

func (s *Server) passwordSave(w http.ResponseWriter, r *http.Request) {
	u := s.signedIn(w, r)
	if u == nil {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	token := ""
	if ck, err := r.Cookie(sessionCookie); err == nil {
		token = ck.Value
	}
	err := access.ChangeOwnPassword(r.Context(), s.DB, u, token, r.PostFormValue("current"), r.PostFormValue("new"), r.PostFormValue("again"))
	var fe access.FieldErrors
	switch {
	case err == nil:
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case errors.As(err, &fe):
		s.render(w, r, http.StatusUnprocessableEntity, "account_password", "Đổi mật khẩu", passwordData{MustChange: u.MustChange, Errors: fe})
	default:
		s.serverError(w, "đổi mật khẩu", err)
	}
}
