package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
	"thuantien/internal/settings"
)

// Sổ quỹ (specs/009-so-quy câu chuyện 2, bản vẽ 16 tab 3) và Thiết lập, tab Sổ quỹ (2.7) [TC-01].

func (s *Server) cashRoutes() {
	s.routeAny("GET /cash", []auth.Perm{auth.PermCashSlip, auth.PermManageCash}, s.cashPage)
	s.route("GET /settings/cash", auth.PermAdmin, s.settingsCashPage)
	s.route("POST /settings/cash/opening", auth.PermAdmin, s.settingsCashOpening)
}

// cashKinds là loại dòng sổ quỹ theo thứ tự ở ô lọc, kèm chữ hiện.
var cashKinds = []struct{ Kind, Label string }{
	{"sale", "Bán hàng"}, {"receipt", "Thu nợ"}, {"booking", "Trả trước đơn đặt"}, {"booking_refund", "Hoàn trả trước"},
	{"return", "Khách trả thêm (đổi trả)"}, {"return_refund", "Hoàn tiền trả hàng"}, {"cancel", "Hoàn tiền hủy đơn"},
	{"supplier", "Trả NCC"}, {"freight", "Tiền xe nhập"}, {"expense", "Phiếu chi"}, {"other_in", "Phiếu thu khác"},
	{"transfer_out", "Chuyển quỹ đi"}, {"transfer_in", "Chuyển quỹ đến"},
}

// cashKindLabel là chữ loại của dòng: phiếu chi, phiếu thu khác ghi tên loại thu chi.
func cashKindLabel(e cashbook.Entry) string {
	if e.Kind == "opening" {
		return "Số dư đầu"
	}
	if e.Category != "" {
		return e.Category
	}
	for _, k := range cashKinds {
		if k.Kind == e.Kind {
			return k.Label
		}
	}
	return e.Kind
}

// cashEntryHref là đường dẫn chứng từ gốc của dòng; trống nếu không có trang xem.
func cashEntryHref(e cashbook.Entry) string {
	switch e.DocType {
	case "sale_order":
		return fmt.Sprintf("/sales/%d", e.DocID)
	case "receipt":
		return fmt.Sprintf("/sales/%d", e.Ref)
	case "sale_return":
		return fmt.Sprintf("/returns/%d", e.DocID)
	case "other_receipt":
		return "/cash/slips/" + e.Code
	case "fund_transfer":
		return "/cash/transfers/" + e.Code
	case "payout":
		switch e.Kind {
		case "expense":
			return "/cash/slips/" + e.Code
		case "supplier":
			return fmt.Sprintf("/suppliers/%d", e.Ref)
		case "freight":
			return fmt.Sprintf("/purchases/%d", e.Ref)
		}
	}
	return ""
}

type cashRow struct {
	E           cashbook.Entry
	Label, Href string
}

type cashData struct {
	XLSX       string // nút "Xuất Excel" (010 câu chuyện 6)
	Sum        *cashbook.Summary
	Book       *cashbook.Book
	Rows       []cashRow
	Fund       cashbook.Fund
	FundName   string
	From, To   string // yyyy-mm-dd
	FromT, ToT time.Time
	Kind       string
	Kinds      []struct{ Kind, Label string }
	Manage     bool // xem mọi quỹ, mọi ngày (Quản lý quỹ)
	CanSlip    bool // lập phiếu chi, phiếu thu khác (Lập phiếu thu chi)
	CanClose   bool // nút "Chốt quỹ hôm nay": chưa chốt, hoặc người có Quản lý quỹ (chốt lại)
	CloseText  string // thẻ tiền mặt: "đã chốt lúc …, lệch …" hoặc "chưa chốt hôm nay"
	CanSetting bool
	Error      string
}

// Href là đường dẫn sổ của quỹ f trong cùng khoảng ngày.
func (d cashData) Href(f cashbook.Fund) string {
	q := url.Values{"fund": {f.Key()}}
	if d.Manage {
		q.Set("from", d.From)
		q.Set("to", d.To)
	}
	return "/cash?" + q.Encode()
}

func cashDay(v string, def time.Time) (time.Time, error) {
	if strings.TrimSpace(v) == "" {
		return def, nil
	}
	t, err := time.ParseInLocation("2006-01-02", v, vnZone)
	if err != nil {
		return t, fmt.Errorf("Ngày %q không đúng", v)
	}
	return t, nil
}

func (s *Server) cashPage(w http.ResponseWriter, r *http.Request) {
	u, q := currentUser(r), r.URL.Query()
	today := cashbook.Today(s.Now())
	d := cashData{Manage: auth.Can(u, auth.PermManageCash), CanSlip: auth.Can(u, auth.PermCashSlip), CanSetting: auth.Can(u, auth.PermAdmin), Kinds: cashKinds,
		Kind: q.Get("kind"), From: today.Format("2006-01-02"), To: today.Format("2006-01-02"), FromT: today, ToT: today}
	sum, err := cashbook.Balances(r.Context(), s.DB, u)
	if err != nil {
		s.cashFail(w, r, err)
		return
	}
	d.Sum = sum
	closed, err := cashbook.TodayClosing(r.Context(), s.DB, s.Now())
	if err != nil {
		s.cashFail(w, r, err)
		return
	}
	d.CloseText, d.CanClose = "chưa chốt hôm nay", true
	if closed != nil {
		d.CloseText, d.CanClose = closedText(closed), d.Manage
	}
	status := http.StatusOK
	fund, err1 := cashbook.ParseFund(q.Get("fund"))
	from, err2 := cashDay(q.Get("from"), today)
	to, err3 := cashDay(q.Get("to"), from)
	if err := errors.Join(err1, err2, err3); err != nil {
		d.Error, status = strings.ReplaceAll(err.Error(), "\n", "; "), http.StatusUnprocessableEntity
		s.render(w, r, status, "cash", "Sổ quỹ", d)
		return
	}
	d.Fund, d.From, d.To, d.FromT, d.ToT = fund, from.Format("2006-01-02"), to.Format("2006-01-02"), from, to
	flt := cashbook.Filter{Fund: fund, From: from, To: to}
	if c, ok := strings.CutPrefix(d.Kind, "cat:"); ok {
		fmt.Sscan(c, &flt.Category)
	} else {
		flt.Kind = d.Kind
	}
	b, err := cashbook.Load(r.Context(), s.DB, u, s.Now(), flt)
	var ie *cashbook.InputError
	if errors.As(err, &ie) {
		d.Error = ie.Msg
		s.render(w, r, http.StatusUnprocessableEntity, "cash", "Sổ quỹ", d)
		return
	}
	if err != nil {
		s.cashFail(w, r, err)
		return
	}
	d.Book = b
	for _, e := range b.Entries {
		d.Rows = append(d.Rows, cashRow{E: e, Label: cashKindLabel(e), Href: cashEntryHref(e)})
	}
	d.FundName = fundName(sum, fund)
	if wantXLSX(r) {
		s.exportCash(w, r, d)
		return
	}
	d.XLSX = xlsxHref(r)
	s.render(w, r, status, "cash", "Sổ quỹ", d)
}

func fundName(sum *cashbook.Summary, f cashbook.Fund) string {
	for _, x := range sum.Funds {
		if x.Fund == f {
			return x.Name
		}
	}
	return "Tài khoản " + f.Key()
}

// cashFail trả lỗi quyền (403) hoặc lỗi máy (500).
func (s *Server) cashFail(w http.ResponseWriter, r *http.Request, err error) {
	var fe *auth.ForbiddenError
	if errors.As(err, &fe) {
		s.forbidden(w, r, fe.Perm)
		return
	}
	s.serverError(w, "đọc sổ quỹ", err)
}

// ⚙ Thiết lập cửa hàng, tab Sổ quỹ: số dư đầu mỗi quỹ (T4).

type openingRow struct {
	Fund      cashbook.Fund
	Name      string
	Amount    int64
	AsOf      string // yyyy-mm-dd
	Set       bool
	Error     string
	AmountTxt string
}

type settingsCashData struct {
	Openings   []openingRow
	Saved      bool
	Limit      settings.Item
	LimitError string
	Groups     []catGroup
	NeedsLabel map[string]string
	NeedsKeys  []string
	Failed     cashSettingsErr
}

type catGroup struct {
	Title, Kind string
	Cats        []cashbook.Category
}

// cashSettingsErr là ô sai khi lưu ở tab Sổ quỹ (giữ chữ đã gõ).
type cashSettingsErr struct {
	Opening           *openingRow
	Limit, LimitError string
	NewCat            cashbook.CategoryInput
	CatID             int64
	CatName, CatError string
}

func (s *Server) renderSettingsCash(w http.ResponseWriter, r *http.Request, status int, fe *cashSettingsErr) {
	if fe == nil {
		fe = &cashSettingsErr{}
	}
	failed := fe.Opening
	d := settingsCashData{Saved: r.URL.Query().Get("saved") == "1", Failed: *fe, NeedsLabel: cashNeedsLabel, LimitError: fe.LimitError}
	items, err := settings.Items(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	for _, it := range items {
		if it.Key == settings.KeyCashSlipLimit {
			d.Limit = it
			if it.Value == "0" {
				d.Limit.Value = ""
			} else {
				d.Limit.Value = it.Text
			}
		}
	}
	if fe.LimitError != "" {
		d.Limit.Value = fe.Limit
	}
	d.NeedsKeys = []string{cashbook.NeedsNone, cashbook.NeedsVehicle, cashbook.NeedsEmployee, cashbook.NeedsContractor}
	for _, g := range []catGroup{{Title: "Loại chi", Kind: cashbook.KindOut}, {Title: "Loại thu", Kind: cashbook.KindIn}} {
		if g.Cats, err = cashbook.Categories(r.Context(), s.DB, g.Kind, true); err != nil {
			s.serverError(w, "đọc loại thu chi", err)
			return
		}
		d.Groups = append(d.Groups, g)
	}
	list, err := cashbook.Openings(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc số dư đầu", err)
		return
	}
	accts, err := bankacct.Active(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc tài khoản ngân hàng", err)
		return
	}
	rows := []openingRow{{Fund: cashbook.Cash, Name: "Tiền mặt (két)"}}
	for _, a := range accts {
		rows = append(rows, openingRow{Fund: cashbook.Account(a.ID), Name: a.Display()})
	}
	for i := range rows {
		for _, o := range list {
			if o.Fund == rows[i].Fund {
				rows[i].Amount, rows[i].AsOf, rows[i].Set = o.Amount, o.AsOf.In(vnZone).Format("2006-01-02"), true
				rows[i].AmountTxt = formatMoney(o.Amount)
			}
		}
		if failed != nil && failed.Fund == rows[i].Fund {
			rows[i].Error, rows[i].AmountTxt, rows[i].AsOf = failed.Error, failed.AmountTxt, failed.AsOf
		}
	}
	d.Openings = rows
	s.render(w, r, status, "settings_cash", "Sổ quỹ", d)
}

func (s *Server) settingsCashPage(w http.ResponseWriter, r *http.Request) {
	s.renderSettingsCash(w, r, http.StatusOK, nil)
}

func (s *Server) settingsCashOpening(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	fund, err := cashbook.ParseFund(f.Get("fund"))
	row := &openingRow{Fund: fund, AmountTxt: f.Get("amount"), AsOf: f.Get("as_of")}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	fail := func(msg string) {
		row.Error = msg
		s.renderSettingsCash(w, r, http.StatusUnprocessableEntity, &cashSettingsErr{Opening: row})
	}
	amount, err := parseMoney(f.Get("amount"))
	if err != nil || amount == nil {
		fail("Số dư đầu: nhập số tiền (0 nếu quỹ trống)")
		return
	}
	asOf, err := cashDay(f.Get("as_of"), time.Time{})
	if err != nil || asOf.IsZero() {
		fail("Số dư đầu: chọn ngày tính từ")
		return
	}
	err = cashbook.SetOpening(r.Context(), s.DB, currentUser(r), fund, *amount, asOf)
	var ie *cashbook.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ie):
		fail("Số dư đầu: " + ie.Msg)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "lưu số dư đầu", err)
	default:
		http.Redirect(w, r, "/settings/cash?saved=1", http.StatusSeeOther)
	}
}
