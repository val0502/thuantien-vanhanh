package web

import (
	"errors"
	"net/http"

	"thuantien/internal/auth"
	"thuantien/internal/cashbook"
	"thuantien/internal/money"
)

// Chốt quỹ tiền mặt cuối ngày, lịch sử chốt (specs/009-so-quy câu chuyện 5, bản vẽ 16 tab 5) [TC-01].

func (s *Server) cashCloseRoutes() {
	both := []auth.Perm{auth.PermCashSlip, auth.PermManageCash}
	s.routeAny("GET /cash/close", both, s.cashClosePage)
	s.routeAny("POST /cash/close", both, s.cashCloseSave)
	s.route("GET /cash/closings", auth.PermManageCash, s.cashClosings)
}

// signedMoney viết số tiền có dấu: +50.000, -50.000, 0.
func signedMoney(x int64) string {
	if x > 0 {
		return "+" + money.Format(x)
	}
	return money.Format(x)
}

// closedText là chữ trên thẻ tiền mặt khi hôm nay đã chốt (5.3).
func closedText(c *cashbook.Closing) string {
	return "đã chốt lúc " + c.ClosedAt.In(vnZone).Format("15:04") + ", lệch " + signedMoney(c.Diff)
}

type closeData struct {
	Sh              *cashbook.Sheet
	Counted, Reason string
	Error           string
	ClosedText      string
	DiffText        string
}

func (s *Server) renderClose(w http.ResponseWriter, r *http.Request, status int, counted, reason, msg string) {
	sh, err := cashbook.CloseSheet(r.Context(), s.DB, currentUser(r), s.Now())
	var fe *auth.ForbiddenError
	if errors.As(err, &fe) {
		s.forbidden(w, r, fe.Perm)
		return
	}
	if err != nil {
		s.serverError(w, "đọc khung chốt quỹ", err)
		return
	}
	d := closeData{Sh: sh, Counted: counted, Reason: reason, Error: msg}
	if sh.Closed != nil {
		d.ClosedText = closedText(sh.Closed)
	}
	if v, err := parseMoney(counted); err == nil && v != nil {
		d.DiffText = signedMoney(*v - sh.Book)
	}
	s.render(w, r, status, "cash_close", "Chốt quỹ tiền mặt", d)
}

func (s *Server) cashClosePage(w http.ResponseWriter, r *http.Request) {
	s.renderClose(w, r, http.StatusOK, "", "", "")
}

func (s *Server) cashCloseSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	counted, reason := r.PostForm.Get("counted"), r.PostForm.Get("reason")
	v, err := parseMoney(counted)
	if err != nil || v == nil {
		s.renderClose(w, r, http.StatusUnprocessableEntity, counted, reason, "Số đếm được: nhập số tiền trong két")
		return
	}
	_, err = cashbook.Close(r.Context(), s.DB, currentUser(r), s.Now(), *v, reason)
	var ie *cashbook.InputError
	var fe *auth.ForbiddenError
	switch {
	case errors.As(err, &ie):
		s.renderClose(w, r, http.StatusUnprocessableEntity, counted, reason, ie.Msg)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case err != nil:
		s.serverError(w, "chốt quỹ", err)
	default:
		http.Redirect(w, r, "/cash", http.StatusSeeOther)
	}
}

type closingsData struct {
	Days       []cashbook.HistoryDay
	From, To   string
	Error      string
	SignedDiff func(int64) string
}

// cashClosings: lịch sử chốt (5.4), mặc định 30 ngày tới hôm nay.
func (s *Server) cashClosings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	today := cashbook.Today(s.Now())
	from, err1 := cashDay(q.Get("from"), today.AddDate(0, 0, -29))
	to, err2 := cashDay(q.Get("to"), today)
	d := closingsData{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), SignedDiff: signedMoney}
	if err := errors.Join(err1, err2); err != nil {
		d.Error = err.Error()
		s.render(w, r, http.StatusUnprocessableEntity, "cash_closings", "Lịch sử chốt quỹ", d)
		return
	}
	days, err := cashbook.History(r.Context(), s.DB, currentUser(r), from, to)
	var ie *cashbook.InputError
	switch {
	case errors.As(err, &ie):
		d.Error = ie.Msg
		s.render(w, r, http.StatusUnprocessableEntity, "cash_closings", "Lịch sử chốt quỹ", d)
		return
	case err != nil:
		s.cashFail(w, r, err)
		return
	}
	d.Days = days
	s.render(w, r, http.StatusOK, "cash_closings", "Lịch sử chốt quỹ", d)
}
