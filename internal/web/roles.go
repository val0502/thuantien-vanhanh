package web

import (
	"errors"
	"net/http"
	"strconv"

	"thuantien/internal/access"
	"thuantien/internal/auth"
)

// Trang Vai trò và quyền, bảng quyền của một tài khoản (specs/007-tai-khoan-phan-quyen câu chuyện 2, bản vẽ 14).

func (s *Server) roleRoutes() {
	p := auth.PermManageAccess
	s.route("GET /roles", p, s.roleList)
	s.route("POST /roles", p, s.roleCreate)
	s.route("GET /roles/{id}", p, s.roleView)
	s.route("POST /roles/{id}/perms", p, s.rolePerm)
	s.route("POST /roles/{id}/rename", p, s.roleRename)
	s.route("POST /roles/{id}/delete", p, s.roleDelete)
	s.route("POST /accounts/{id}/role", p, s.accountRole)
	s.route("POST /accounts/{id}/perms", p, s.accountPerm)
	s.route("POST /accounts/{id}/reset-perms", p, s.accountResetPerms)
}

type roleListData struct {
	Roles  []access.RoleRow
	All    int
	Name   string
	Copy   int64
	Errors access.FieldErrors
}

func (s *Server) renderRoles(w http.ResponseWriter, r *http.Request, status int, d roleListData) {
	var err error
	if d.Roles, err = access.Roles(r.Context(), s.DB); err != nil {
		s.serverError(w, "đọc vai trò", err)
		return
	}
	d.All = len(auth.Perms)
	s.render(w, r, status, "role_list", "Vai trò và quyền", d)
}

func (s *Server) roleList(w http.ResponseWriter, r *http.Request) {
	s.renderRoles(w, r, http.StatusOK, roleListData{})
}

func (s *Server) roleCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	d := roleListData{Name: r.PostFormValue("name"), Copy: formInt(r, "copy")}
	id, err := access.CreateRole(r.Context(), s.DB, currentUser(r), d.Name, d.Copy)
	var fe access.FieldErrors
	var forb *auth.ForbiddenError
	switch {
	case err == nil:
		http.Redirect(w, r, "/roles/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	case errors.As(err, &fe):
		d.Errors = fe
		s.renderRoles(w, r, http.StatusUnprocessableEntity, d)
	case errors.As(err, &forb):
		s.forbidden(w, r, forb.Perm)
	default:
		s.serverError(w, "tạo vai trò", err)
	}
}

// permLine là một quyền trong bảng (trang vai trò, trang tài khoản).
type permLine struct {
	Code    auth.Perm
	Name    string
	RoleHas bool
	Lock    bool // trang vai trò: ô tick mờ
	// Trang tài khoản:
	State                     access.OverrideState
	Result                    bool
	LockOn, LockRole, LockOff bool
	Overrides                 []access.Override // trang vai trò: ai có quyền riêng ở quyền này
}

type permGroup struct {
	Name  string
	Lines []permLine
}

func groupPerms(line func(p auth.PermInfo) permLine) []permGroup {
	var gs []permGroup
	for _, p := range auth.Perms {
		if len(gs) == 0 || gs[len(gs)-1].Name != p.Group {
			gs = append(gs, permGroup{Name: p.Group})
		}
		l := line(p)
		l.Code, l.Name = p.Code, p.Name
		gs[len(gs)-1].Lines = append(gs[len(gs)-1].Lines, l)
	}
	return gs
}

type roleViewData struct {
	R      *access.RoleDetail
	Groups []permGroup
	Self   bool // vai trò của người đang xem
	Error  string
	Errors access.FieldErrors
}

func (s *Server) renderRole(w http.ResponseWriter, r *http.Request, id int64, status int, msg string, fe access.FieldErrors) {
	d, err := access.Role(r.Context(), s.DB, id)
	if errors.Is(err, access.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc vai trò", err)
		return
	}
	u := currentUser(r)
	self := u.RoleID == id
	v := roleViewData{R: d, Self: self, Error: msg, Errors: fe}
	v.Groups = groupPerms(func(p auth.PermInfo) permLine {
		has := d.Director || d.Has[p.Code]
		return permLine{RoleHas: has, Lock: d.Director || self || (!has && !auth.Can(u, p.Code)), Overrides: d.Overrides[p.Code]}
	})
	s.render(w, r, status, "role_view", d.Name, v)
}

func (s *Server) roleView(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderRole(w, r, id, http.StatusOK, "", nil)
}

// roleDone: xong một việc trên vai trò id: htmx thì vẽ lại trang (bảng quyền được thay), không thì sang to.
func (s *Server) roleDone(w http.ResponseWriter, r *http.Request, id int64, err error, to string) {
	var ie *access.InputError
	var fe access.FieldErrors
	var forb *auth.ForbiddenError
	switch {
	case err == nil && r.Header.Get("HX-Request") != "":
		s.renderRole(w, r, id, http.StatusOK, "", nil)
	case err == nil:
		http.Redirect(w, r, to, http.StatusSeeOther)
	case errors.Is(err, access.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &forb):
		s.forbidden(w, r, forb.Perm)
	case errors.As(err, &ie):
		s.renderRole(w, r, id, http.StatusUnprocessableEntity, ie.Msg, nil)
	case errors.As(err, &fe):
		s.renderRole(w, r, id, http.StatusUnprocessableEntity, "", fe)
	default:
		s.serverError(w, "vai trò", err)
	}
}

func (s *Server) rolePerm(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	err := access.SetRolePerm(r.Context(), s.DB, currentUser(r), id, auth.Perm(r.PostFormValue("perm")), r.PostFormValue("on") != "")
	s.roleDone(w, r, id, err, "/roles/"+strconv.FormatInt(id, 10))
}

func (s *Server) roleRename(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	err := access.RenameRole(r.Context(), s.DB, currentUser(r), id, r.PostFormValue("name"))
	s.roleDone(w, r, id, err, "/roles/"+strconv.FormatInt(id, 10))
}

func (s *Server) roleDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	err := access.DeleteRole(r.Context(), s.DB, currentUser(r), id)
	if err == nil {
		http.Redirect(w, r, "/roles", http.StatusSeeOther)
		return
	}
	s.roleDone(w, r, id, err, "/roles")
}

// accountDone: xong một việc trên tài khoản id: htmx thì vẽ lại trang, không thì về trang tài khoản.
func (s *Server) accountDone(w http.ResponseWriter, r *http.Request, id int64, err error) {
	switch {
	case err == nil && r.Header.Get("HX-Request") != "":
		s.renderAccount(w, r, id, http.StatusOK, "", nil)
	case err == nil:
		http.Redirect(w, r, "/accounts/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	default:
		s.accountFail(w, r, id, err)
	}
}

func (s *Server) accountRole(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	s.accountDone(w, r, id, access.SetRole(r.Context(), s.DB, currentUser(r), id, formInt(r, "role")))
}

func (s *Server) accountPerm(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	err := access.SetOverride(r.Context(), s.DB, currentUser(r), id, auth.Perm(r.PostFormValue("perm")), access.OverrideState(r.PostFormValue("state")))
	s.accountDone(w, r, id, err)
}

func (s *Server) accountResetPerms(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.accountDone(w, r, id, access.ClearOverrides(r.Context(), s.DB, currentUser(r), id))
}
