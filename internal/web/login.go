package web

import (
	"errors"
	"log"
	"net/http"

	"thuantien/internal/auth"
)

func (s *Server) loginForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "login", "Đăng nhập", map[string]string{})
}

func (s *Server) loginSubmit(w http.ResponseWriter, r *http.Request) {
	username := r.PostFormValue("username")
	_, token, err := auth.Login(r.Context(), s.DB, username, r.PostFormValue("password"), s.clientIP(r), s.Now())
	switch {
	case errors.Is(err, auth.ErrLocked):
		s.render(w, r, http.StatusTooManyRequests, "login", "Đăng nhập",
			map[string]string{"Error": auth.ErrLocked.Error() + ".", "Username": username})
		return
	case errors.Is(err, auth.ErrBadLogin):
		s.render(w, r, http.StatusUnauthorized, "login", "Đăng nhập",
			map[string]string{"Error": "Sai tên đăng nhập hoặc mật khẩu.", "Username": username})
		return
	case err != nil:
		log.Printf("đăng nhập: %v", err)
		http.Error(w, "lỗi máy chủ", http.StatusInternalServerError)
		return
	}
	// Phiên cũ trong trình duyệt (nếu có) bỏ đi: mỗi lần đăng nhập một phiên mới (tiêu chí 6.3).
	if ck, err := r.Cookie(sessionCookie); err == nil {
		if err := auth.DeleteSession(r.Context(), s.DB, ck.Value); err != nil {
			log.Printf("bỏ phiên cũ: %v", err)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(auth.SessionMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   s.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if ck, err := r.Cookie(sessionCookie); err == nil {
		if err := auth.DeleteSession(r.Context(), s.DB, ck.Value); err != nil {
			log.Printf("đăng xuất: %v", err)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

var loginResults = map[string]string{
	auth.ResultOK:          "Đăng nhập được",
	auth.ResultBadPassword: "Sai mật khẩu hoặc tên",
	auth.ResultLockedUser:  "Bị chặn: tên đăng nhập tạm khóa",
	auth.ResultLockedIP:    "Bị chặn: địa chỉ tạm khóa",
}

type loginLogRow struct {
	At, Username, IP, Result string
	Known                    bool
}

// loginLog là trang "Nhật ký đăng nhập" cho chủ (FR-035).
func (s *Server) loginLog(w http.ResponseWriter, r *http.Request) {
	evs, err := auth.LoginEvents(r.Context(), s.DB, 500)
	if err != nil {
		log.Printf("nhật ký đăng nhập: %v", err)
		http.Error(w, "lỗi máy chủ", http.StatusInternalServerError)
		return
	}
	rows := make([]loginLogRow, 0, len(evs))
	for _, e := range evs {
		rows = append(rows, loginLogRow{At: e.At.In(vietnam).Format("02/01/2006 15:04:05"), Username: e.Username, IP: e.IP,
			Result: loginResults[e.Result], Known: e.UserID != nil})
	}
	s.render(w, r, http.StatusOK, "login_log", "Nhật ký đăng nhập", rows)
}
