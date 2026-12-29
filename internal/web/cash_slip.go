package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
	"thuantien/internal/settings"
)

// Phiếu chi, phiếu thu khác (specs/009-so-quy câu chuyện 3, bản vẽ 16 tab 4); loại thu chi, hạn mức ở Thiết lập,
// tab Sổ quỹ (3.4, 3.9) [TC-01].

func (s *Server) cashSlipRoutes() {
	slip := []auth.Perm{auth.PermCashSlip, auth.PermManageCash}
	s.route("GET /cash/slips/new", auth.PermCashSlip, s.cashSlipNew)
	s.route("POST /cash/slips", auth.PermCashSlip, s.cashSlipCreate)
	s.routeAny("GET /cash/slips/{code}", slip, s.cashSlipView)
	s.routeAny("GET /cash/slips/{code}/print", slip, s.cashSlipPrint)
	s.route("POST /cash/slips/{code}/void", auth.PermManageCash, s.cashSlipVoid)
	s.route("POST /settings/cash/limit", auth.PermAdmin, s.settingsCashLimit)
	s.route("POST /settings/cash/categories", auth.PermAdmin, s.settingsCashCatAdd)
	s.route("POST /settings/cash/categories/{id}", auth.PermAdmin, s.settingsCashCatRename)
	s.route("POST /settings/cash/categories/{id}/active", auth.PermAdmin, s.settingsCashCatActive)
}

// cashNeedsLabel là chữ "cần chọn gì" của loại.
var cashNeedsLabel = map[string]string{
	cashbook.NeedsNone: "", cashbook.NeedsVehicle: "chọn xe", cashbook.NeedsEmployee: "chọn nhân viên",
	cashbook.NeedsContractor: "chọn thầu",
}

type fundPick struct {
	Key, Name string
}

type slipForm struct {
	Kind       string
	Title      string
	Cats       []cashbook.Category
	Funds      []fundPick
	Picks      *cashbook.Picks
	Form       url.Values
	Error      string
	Negative   string // lời hỏi khi két sẽ âm (3.5)
	NeedsLabel map[string]string
}

// Val là chữ đã gõ ở ô name (giữ khi lỗi).
func (f slipForm) Val(name string) string { return f.Form.Get(name) }

func slipKind(k string) string {
	if k == cashbook.KindIn {
		return cashbook.KindIn
	}
	return cashbook.KindOut
}

func (s *Server) renderSlipForm(w http.ResponseWriter, r *http.Request, status int, kind string, form url.Values, msg, negative string) {
	ctx := r.Context()
	cats, err := cashbook.Categories(ctx, s.DB, kind, false)
	if err != nil {
		s.serverError(w, "đọc loại thu chi", err)
		return
	}
	accts, err := bankacct.Active(ctx, s.DB)
	if err != nil {
		s.serverError(w, "đọc tài khoản ngân hàng", err)
		return
	}
	picks, err := cashbook.Choices(ctx, s.DB)
	if err != nil {
		s.serverError(w, "đọc xe, nhân viên, thầu", err)
		return
	}
	d := slipForm{Kind: kind, Title: "Phiếu chi", Cats: cats, Picks: picks, Form: form, Error: msg, Negative: negative,
		NeedsLabel: cashNeedsLabel, Funds: []fundPick{{"cash", "Tiền mặt (két)"}}}
	if kind == cashbook.KindIn {
		d.Title = "Phiếu thu khác"
	}
	for _, a := range accts {
		d.Funds = append(d.Funds, fundPick{cashbook.Account(a.ID).Key(), a.Display()})
	}
	if d.Form == nil {
		d.Form = url.Values{}
	}
	s.render(w, r, status, "cash_slip_new", d.Title, d)
}

func (s *Server) cashSlipNew(w http.ResponseWriter, r *http.Request) {
	s.renderSlipForm(w, r, http.StatusOK, slipKind(r.URL.Query().Get("kind")), nil, "", "")
}

func slipInt(f url.Values, name string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(f.Get(name)), 10, 64)
	return n
}

func (s *Server) cashSlipCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	kind := slipKind(f.Get("kind"))
	fail := func(msg, negative string) {
		s.renderSlipForm(w, r, http.StatusUnprocessableEntity, kind, f, msg, negative)
	}
	amount, err := parseMoney(f.Get("amount"))
	if err != nil {
		fail("Số tiền: "+err.Error(), "")
		return
	}
	if amount == nil {
		amount = new(int64)
	}
	fund, err := cashbook.ParseFund(f.Get("fund"))
	if err != nil {
		fail(err.Error(), "")
		return
	}
	in := cashbook.SlipInput{Kind: kind, CategoryID: slipInt(f, "category"), Amount: *amount, Fund: fund,
		Party: f.Get("party"), Note: f.Get("note"), AllowNegative: f.Get("allow_negative") == "1"}
	// Chỉ gửi ô xe, nhân viên, thầu mà loại cần (ô khác có thể còn chữ chọn cũ khi đổi loại).
	cats, err := cashbook.Categories(r.Context(), s.DB, kind, false)
	if err != nil {
		s.serverError(w, "đọc loại thu chi", err)
		return
	}
	for _, c := range cats {
		if c.ID == in.CategoryID {
			switch c.Needs {
			case cashbook.NeedsVehicle:
				in.VehicleID = slipInt(f, "vehicle")
			case cashbook.NeedsEmployee:
				in.EmployeeID = slipInt(f, "employee")
			case cashbook.NeedsContractor:
				in.ContractorID = slipInt(f, "contractor")
			}
		}
	}
	slip, err := cashbook.CreateSlip(r.Context(), s.DB, currentUser(r), s.Now(), in)
	var ie *cashbook.InputError
	var ne *cashbook.NegativeError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ne):
		fail("", ne.Error())
	case errors.As(err, &ie):
		fail(ie.Msg, "")
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "lưu phiếu", err)
	default:
		to := "/cash/slips/" + slip.Code
		if f.Get("action") == "print" {
			to += "/print"
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
	}
}

type slipView struct {
	S         *cashbook.Slip
	CanVoid   bool
	VoidError string
	Reason    string
}

func (s *Server) loadSlip(w http.ResponseWriter, r *http.Request) *cashbook.Slip {
	slip, err := cashbook.GetSlip(r.Context(), s.DB, r.PathValue("code"))
	if errors.Is(err, cashbook.ErrNotFound) {
		http.NotFound(w, r)
		return nil
	}
	if err != nil {
		s.serverError(w, "đọc phiếu", err)
		return nil
	}
	return slip
}

func (s *Server) renderSlip(w http.ResponseWriter, r *http.Request, status int, slip *cashbook.Slip, voidErr, reason string) {
	s.render(w, r, status, "cash_slip", slip.Title()+" "+slip.Code, slipView{S: slip, VoidError: voidErr, Reason: reason,
		CanVoid: !slip.Voided && auth.Can(currentUser(r), auth.PermManageCash)})
}

func (s *Server) cashSlipView(w http.ResponseWriter, r *http.Request) {
	if slip := s.loadSlip(w, r); slip != nil {
		s.renderSlip(w, r, http.StatusOK, slip, "", "")
	}
}

type slipPrintData struct {
	S         *cashbook.Slip
	Cfg       *settings.SalesConfig
	PrintedAt time.Time
}

// cashSlipPrint: bản in phiếu chi, phiếu thu khác khổ hóa đơn, có chỗ ký (bản vẽ 16 Quy tắc 5).
func (s *Server) cashSlipPrint(w http.ResponseWriter, r *http.Request) {
	slip := s.loadSlip(w, r)
	if slip == nil {
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "print_cash_slip", "print", slip.Title()+" "+slip.Code,
		slipPrintData{S: slip, Cfg: cfg, PrintedAt: s.Now()})
}

func (s *Server) cashSlipVoid(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	slip := s.loadSlip(w, r)
	if slip == nil {
		return
	}
	reason := r.PostForm.Get("reason")
	err := cashbook.Void(r.Context(), s.DB, currentUser(r), s.Now(), slip.Code, reason)
	var ie *cashbook.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ie):
		s.renderSlip(w, r, http.StatusUnprocessableEntity, slip, ie.Msg, reason)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "hủy phiếu", err)
	default:
		http.Redirect(w, r, "/cash/slips/"+slip.Code, http.StatusSeeOther)
	}
}

// Thiết lập, tab Sổ quỹ: hạn mức, loại thu chi.

func (s *Server) settingsCashLimit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	v := r.PostForm.Get(settings.KeyCashSlipLimit)
	err := settings.Set(r.Context(), s.DB, currentUser(r), settings.KeyCashSlipLimit, v)
	var ve *settings.ValidationError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ve):
		s.renderSettingsCash(w, r, http.StatusUnprocessableEntity, &cashSettingsErr{Limit: v, LimitError: "Hạn mức: " + ve.Msg})
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "lưu hạn mức", err)
	default:
		http.Redirect(w, r, "/settings/cash?saved=1", http.StatusSeeOther)
	}
}

// catDone xử lý kết quả thêm, sửa loại thu chi.
func (s *Server) catDone(w http.ResponseWriter, r *http.Request, err error, failed *cashSettingsErr) {
	var ie *cashbook.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ie):
		failed.CatError = ie.Msg
		s.renderSettingsCash(w, r, http.StatusUnprocessableEntity, failed)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "lưu loại thu chi", err)
	default:
		http.Redirect(w, r, "/settings/cash?saved=1#loai", http.StatusSeeOther)
	}
}

func (s *Server) settingsCashCatAdd(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	in := cashbook.CategoryInput{Kind: f.Get("kind"), Name: f.Get("name"), Needs: f.Get("needs")}
	_, err := cashbook.AddCategory(r.Context(), s.DB, currentUser(r), in)
	s.catDone(w, r, err, &cashSettingsErr{NewCat: in})
}

func (s *Server) settingsCashCatRename(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	err := cashbook.RenameCategory(r.Context(), s.DB, currentUser(r), id, r.PostForm.Get("name"))
	s.catDone(w, r, err, &cashSettingsErr{CatID: id, CatName: r.PostForm.Get("name")})
}

func (s *Server) settingsCashCatActive(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	err := cashbook.SetCategoryActive(r.Context(), s.DB, currentUser(r), id, r.PostForm.Get("active") == "1")
	s.catDone(w, r, err, &cashSettingsErr{})
}
