package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/delivery"
	"thuantien/internal/settings"
	"thuantien/internal/staff"
)

// ⚙ Nhật ký (specs/007-tai-khoan-phan-quyen câu chuyện 6) [QT-02].

func (s *Server) auditRoutes() {
	s.route("GET /audit", auth.PermViewAudit, s.auditPage)
}

type auditData struct {
	Lines            []audit.Line
	Kinds            []audit.Kind
	Actors           []audit.Actor
	UserID           int64
	Kind, From, To   string
	Q                string
	Page             int
	PrevURL, NextURL string
	BadDate          bool
}

func (s *Server) auditPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := auditData{Kinds: audit.Kinds, Kind: q.Get("kind"), From: q.Get("from"), To: q.Get("to"), Q: strings.TrimSpace(q.Get("q"))}
	d.UserID, _ = strconv.ParseInt(q.Get("user"), 10, 64)
	d.Page, _ = strconv.Atoi(q.Get("page"))
	if d.Page < 1 {
		d.Page = 1
	}
	f := audit.Filter{UserID: d.UserID, Kind: d.Kind, Q: d.Q, Page: d.Page}
	for _, p := range []struct {
		v   string
		dst **time.Time
	}{{d.From, &f.From}, {d.To, &f.To}} {
		if p.v == "" {
			continue
		}
		t, err := time.Parse("2006-01-02", p.v)
		if err != nil {
			d.BadDate = true
			continue
		}
		*p.dst = &t
	}
	var more bool
	var err error
	if d.Lines, more, err = audit.Search(r.Context(), s.DB, f); err == nil {
		d.Actors, err = audit.Actors(r.Context(), s.DB)
	}
	for i := range d.Lines {
		d.Lines[i].Field = auditFieldLabel(d.Lines[i].Field)
	}
	if err != nil {
		s.serverError(w, "đọc nhật ký", err)
		return
	}
	page := func(n int) string {
		v := url.Values{}
		for k, x := range map[string]string{"kind": d.Kind, "from": d.From, "to": d.To, "q": d.Q} {
			if x != "" {
				v.Set(k, x)
			}
		}
		if d.UserID != 0 {
			v.Set("user", strconv.FormatInt(d.UserID, 10))
		}
		v.Set("page", strconv.Itoa(n))
		return "/audit?" + v.Encode()
	}
	if d.Page > 1 {
		d.PrevURL = page(d.Page - 1)
	}
	if more {
		d.NextURL = page(d.Page + 1)
	}
	s.render(w, r, http.StatusOK, "audit_log", "Nhật ký", d)
}

// auditFieldLabel là tên hiện của ô trong nhật ký: quyền, thiết lập, ô hồ sơ, tài khoản; ô khác giữ nguyên.
func auditFieldLabel(f string) string {
	if p, ok := strings.CutPrefix(f, "perm:"); ok {
		return "Quyền " + auth.PermName(auth.Perm(p))
	}
	if l := settings.Label(f); l != "" {
		return l
	}
	if l, ok := staff.FieldLabels[f]; ok {
		return l
	}
	switch f {
	case delivery.AuditField:
		return "Địa chỉ giao"
	case "perms":
		return "Quyền riêng"
	case "role":
		return "Vai trò"
	case "password":
		return "Mật khẩu"
	}
	return f
}
