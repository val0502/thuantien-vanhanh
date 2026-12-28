package web

import (
	"cmp"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/staff"
)

// Trang Nhân viên, hồ sơ (specs/007-tai-khoan-phan-quyen câu chuyện 4, bản vẽ 14).

func (s *Server) staffRoutes() {
	p := auth.PermManageStaff
	s.route("GET /staff", p, s.staffList)
	s.route("POST /staff", p, s.staffCreate)
	s.route("GET /staff/{id}", p, s.staffView)
	s.route("POST /staff/{id}", p, s.staffSave)
	s.route("POST /staff/{id}/private", auth.PermViewStaffPrivate, s.staffPrivate)
	s.route("GET /staff/{id}/stop", p, s.staffStopPage)
	s.route("POST /staff/{id}/stop", p, s.staffStop)
	s.route("POST /staff/{id}/rejoin", p, s.staffRejoin)
	s.route("POST /jobs", p, s.jobCreate)
	s.route("POST /jobs/{id}/delete", p, s.jobDelete)
}

// formDate đọc ô ngày (yyyy-mm-dd của ô type=date); trống là nil; sai thì ghi lỗi vào errs.
func formDate(r *http.Request, name string, errs staff.FieldErrors) *time.Time {
	v := strings.TrimSpace(r.PostFormValue(name))
	if v == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		errs[name] = "Ngày không đúng (ngày/tháng/năm)"
		return nil
	}
	return &t
}

// staffInput đọc khối Thông tin chung, Công việc; lỗi ô ngày vào errs.
func staffInput(r *http.Request, errs staff.FieldErrors) staff.Input {
	return staff.Input{Name: r.PostFormValue("name"), Phone: r.PostFormValue("phone"), JobID: formInt(r, "job"),
		Gender: r.PostFormValue("gender"), BirthDate: formDate(r, "birth_date", errs), Zalo: r.PostFormValue("zalo"),
		AddressNow: r.PostFormValue("address_now"), ContactName: r.PostFormValue("contact_name"),
		ContactRelation: r.PostFormValue("contact_relation"), ContactPhone: r.PostFormValue("contact_phone"),
		JoinedOn: formDate(r, "joined_on", errs), ContractKind: r.PostFormValue("contract_kind"),
		ContractFrom: formDate(r, "contract_from", errs), ContractTo: formDate(r, "contract_to", errs),
		LicenseClass: r.PostFormValue("license_class"), LicenseNo: r.PostFormValue("license_no"),
		LicenseUntil: formDate(r, "license_until", errs), Note: r.PostFormValue("note")}
}

// checkStaff gộp lỗi ô ngày với lỗi các ô khác (báo mọi ô sai một lần).
func (s *Server) checkStaff(r *http.Request, in staff.Input, errs staff.FieldErrors) (staff.FieldErrors, error) {
	if len(errs) == 0 {
		return nil, nil
	}
	more, err := staff.Validate(r.Context(), s.DB, in)
	for k, v := range more {
		if _, ok := errs[k]; !ok {
			errs[k] = v
		}
	}
	return errs, err
}

type staffListData struct {
	Off      bool
	XLSX     string // nút "Xuất Excel" (010 câu chuyện 6)
	Rows     []staff.Row
	On, OffN int
	Jobs     []staff.Job
	Form     staff.Input
	Errors   staff.FieldErrors
	JobErr   string
	Open     bool
}

func (s *Server) renderStaffList(w http.ResponseWriter, r *http.Request, status int, d staffListData) {
	ctx := r.Context()
	today := s.Now().In(vnZone)
	on, err := staff.List(ctx, s.DB, true, today)
	if err != nil {
		s.serverError(w, "đọc nhân viên", err)
		return
	}
	off, err := staff.List(ctx, s.DB, false, today)
	if err != nil {
		s.serverError(w, "đọc nhân viên", err)
		return
	}
	d.On, d.OffN, d.Rows = len(on), len(off), on
	if d.Off {
		d.Rows = off
	}
	if d.Jobs, err = staff.Jobs(ctx, s.DB); err != nil {
		s.serverError(w, "đọc chức vụ", err)
		return
	}
	if wantXLSX(r) && status == http.StatusOK {
		s.exportStaff(w, r, d)
		return
	}
	d.XLSX = xlsxHref(r)
	s.render(w, r, status, "staff_list", "Nhân viên", d)
}

func (s *Server) staffList(w http.ResponseWriter, r *http.Request) {
	s.renderStaffList(w, r, http.StatusOK, staffListData{Off: r.URL.Query().Get("tab") == "off"})
}

func (s *Server) staffCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	errs := staff.FieldErrors{}
	in := staffInput(r, errs)
	errs, err := s.checkStaff(r, in, errs)
	if err == nil && errs == nil {
		var e *staff.Employee
		if e, err = staff.Create(r.Context(), s.DB, currentUser(r), in); err == nil {
			http.Redirect(w, r, "/staff/"+strconv.FormatInt(e.ID, 10), http.StatusSeeOther)
			return
		}
	}
	var fe staff.FieldErrors
	var forb *auth.ForbiddenError
	switch {
	case errs != nil || errors.As(err, &fe):
		if errs == nil {
			errs = fe
		}
		s.renderStaffList(w, r, http.StatusUnprocessableEntity, staffListData{Form: in, Errors: errs, Open: true})
	case errors.As(err, &forb):
		s.forbidden(w, r, forb.Perm)
	default:
		s.serverError(w, "thêm nhân viên", err)
	}
}

type staffViewData struct {
	E          *staff.Employee
	Form       staff.Input
	Private    *staff.PrivateInfo // nil: người xem không có Xem hồ sơ riêng (khối không có trong trang)
	CanAccess  bool
	Jobs       []staff.Job
	Genders    []staff.Choice
	Kinds      []staff.Choice
	Contract   staff.Expiry
	License    staff.Expiry
	Errors     staff.FieldErrors
	PrivErrors staff.FieldErrors
	Saved      bool
}

func (s *Server) renderStaff(w http.ResponseWriter, r *http.Request, id int64, status int, form *staff.Input, errs, privErrs staff.FieldErrors, priv *staff.PrivateInfo) {
	ctx := r.Context()
	u := currentUser(r)
	e, err := staff.Get(ctx, s.DB, id)
	if errors.Is(err, staff.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc nhân viên", err)
		return
	}
	d := staffViewData{E: e, Form: e.Input, CanAccess: auth.Can(u, auth.PermManageAccess), Genders: staff.Genders, Kinds: staff.ContractKinds,
		Errors: errs, PrivErrors: privErrs, Saved: r.URL.Query().Get("saved") != ""}
	if form != nil {
		d.Form = *form
	}
	today := s.Now().In(vnZone)
	d.Contract, d.License = staff.ExpiryOf(e.ContractTo, today), staff.ExpiryOf(e.LicenseUntil, today)
	if auth.Can(u, auth.PermViewStaffPrivate) {
		if priv != nil {
			d.Private = priv
		} else if d.Private, err = staff.Private(ctx, s.DB, u, id); err != nil {
			s.serverError(w, "đọc hồ sơ riêng", err)
			return
		}
	}
	if d.Jobs, err = staff.Jobs(ctx, s.DB); err != nil {
		s.serverError(w, "đọc chức vụ", err)
		return
	}
	s.render(w, r, status, "staff_view", e.Code+" · "+e.Name, d)
}

func (s *Server) staffView(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderStaff(w, r, id, http.StatusOK, nil, nil, nil, nil)
}

func (s *Server) staffFail(w http.ResponseWriter, r *http.Request, err error) bool {
	var forb *auth.ForbiddenError
	switch {
	case errors.Is(err, staff.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &forb):
		s.forbidden(w, r, forb.Perm)
	default:
		return false
	}
	return true
}

func (s *Server) staffSave(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	errs := staff.FieldErrors{}
	in := staffInput(r, errs)
	errs, err := s.checkStaff(r, in, errs)
	if err == nil && errs == nil {
		if err = staff.Update(r.Context(), s.DB, currentUser(r), id, in); err == nil {
			http.Redirect(w, r, "/staff/"+strconv.FormatInt(id, 10)+"?saved=1", http.StatusSeeOther)
			return
		}
	}
	var fe staff.FieldErrors
	switch {
	case errs != nil || errors.As(err, &fe):
		if errs == nil {
			errs = fe
		}
		s.renderStaff(w, r, id, http.StatusUnprocessableEntity, &in, errs, nil, nil)
	case s.staffFail(w, r, err):
	default:
		s.serverError(w, "sửa hồ sơ", err)
	}
}

func (s *Server) staffPrivate(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	errs := staff.FieldErrors{}
	p := staff.PrivateInfo{IDNo: r.PostFormValue("id_no"), IDIssuedOn: formDate(r, "id_issued_on", errs), IDIssuedBy: r.PostFormValue("id_issued_by"),
		AddressHome: r.PostFormValue("address_home"), TaxNo: r.PostFormValue("tax_no"), InsuranceNo: r.PostFormValue("insurance_no"),
		BankName: cmp.Or(r.PostFormValue("bank_name"), r.PostFormValue("bank_legacy")), BankAccount: r.PostFormValue("bank_account"), BankHolder: r.PostFormValue("bank_holder")}
	var err error
	if len(errs) == 0 {
		if err = staff.SetPrivate(r.Context(), s.DB, currentUser(r), id, p); err == nil {
			http.Redirect(w, r, "/staff/"+strconv.FormatInt(id, 10)+"?saved=1", http.StatusSeeOther)
			return
		}
	}
	var fe staff.FieldErrors
	switch {
	case len(errs) > 0 || errors.As(err, &fe):
		for k, v := range fe {
			errs[k] = v
		}
		s.renderStaff(w, r, id, http.StatusUnprocessableEntity, nil, nil, errs, &p)
	case s.staffFail(w, r, err):
	default:
		s.serverError(w, "sửa hồ sơ riêng", err)
	}
}

func (s *Server) jobCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	_, err := staff.CreateJob(r.Context(), s.DB, currentUser(r), r.PostFormValue("name"))
	s.jobDone(w, r, err)
}

func (s *Server) jobDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.jobDone(w, r, staff.DeleteJob(r.Context(), s.DB, currentUser(r), id))
}

func (s *Server) jobDone(w http.ResponseWriter, r *http.Request, err error) {
	var fe staff.FieldErrors
	var ie *staff.InputError
	switch {
	case err == nil:
		http.Redirect(w, r, "/staff", http.StatusSeeOther)
	case errors.As(err, &fe):
		s.renderStaffList(w, r, http.StatusUnprocessableEntity, staffListData{JobErr: fe.Error()})
	case errors.As(err, &ie):
		s.renderStaffList(w, r, http.StatusUnprocessableEntity, staffListData{JobErr: ie.Msg})
	case s.staffFail(w, r, err):
	default:
		s.serverError(w, "chức vụ", err)
	}
}

// expiryView là nhãn hết hạn trên trang Nhân viên, hồ sơ (đề xuất 23).
type expiryView struct {
	Show, Expired bool
	Label, Date   string
}

func expiryTag(label string, e staff.Expiry, until *time.Time) expiryView {
	if e == staff.NotSoon || until == nil {
		return expiryView{}
	}
	return expiryView{Show: true, Expired: e == staff.Expired, Label: label, Date: until.Format("02/01/2006")}
}

type stopData struct {
	E          *staff.Employee
	Self       bool
	Work       []staff.Work
	Version    string
	Emps, Accs []staff.Option
	Picked     map[string]int64
	LeftOn     string
	Err        string
	LeftErr    string
}

// staffStopPage là khung Ngưng làm việc (câu chuyện 5.1, 5.2).
func (s *Server) staffStopPage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderStop(w, r, id, http.StatusOK, stopData{LeftOn: s.Now().In(vnZone).Format("2006-01-02")})
}

func (s *Server) renderStop(w http.ResponseWriter, r *http.Request, id int64, status int, d stopData) {
	ctx := r.Context()
	e, err := staff.Get(ctx, s.DB, id)
	if errors.Is(err, staff.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc nhân viên", err)
		return
	}
	if !e.Active {
		http.Redirect(w, r, "/staff/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
		return
	}
	d.E, d.Self = e, e.AccountID != nil && *e.AccountID == currentUser(r).ID
	if d.Work, d.Version, err = staff.PendingWork(ctx, s.DB, id); err == nil {
		d.Emps, d.Accs, err = staff.Replacements(ctx, s.DB, id)
	}
	if err != nil {
		s.serverError(w, "đọc việc dở", err)
		return
	}
	s.render(w, r, status, "staff_stop", "Ngưng làm việc · "+e.Name, d)
}

func (s *Server) staffStop(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	errs := staff.FieldErrors{}
	left := formDate(r, "left_on", errs)
	picked := map[string]int64{}
	for k, v := range r.PostForm {
		if key, ok := strings.CutPrefix(k, "w-"); ok && len(v) > 0 {
			n, _ := strconv.ParseInt(v[0], 10, 64)
			picked[key] = n
		}
	}
	d := stopData{Picked: picked, LeftOn: r.PostFormValue("left_on")}
	if len(errs) > 0 || left == nil {
		d.LeftErr = "Ngày không đúng (ngày/tháng/năm)"
		s.renderStop(w, r, id, http.StatusUnprocessableEntity, d)
		return
	}
	err := staff.StopWork(r.Context(), s.DB, currentUser(r), s.Now(), id, staff.StopInput{Version: r.PostFormValue("version"), LeftOn: *left, Reassign: picked})
	var ie *staff.InputError
	switch {
	case err == nil:
		http.Redirect(w, r, "/staff/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	case errors.As(err, &ie):
		d.Err = ie.Msg
		s.renderStop(w, r, id, http.StatusUnprocessableEntity, d)
	case s.staffFail(w, r, err):
	default:
		s.serverError(w, "ngưng làm việc", err)
	}
}

func (s *Server) staffRejoin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	err := staff.Rejoin(r.Context(), s.DB, currentUser(r), id)
	var ie *staff.InputError
	switch {
	case err == nil || errors.As(err, &ie): // đã đang làm: về hồ sơ
		http.Redirect(w, r, "/staff/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	case s.staffFail(w, r, err):
	default:
		s.serverError(w, "làm lại", err)
	}
}
