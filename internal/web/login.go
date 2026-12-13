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
	u, err := auth.Authenticate(r.Context(), s.DB, username, r.PostFormValue("password"))
	if errors.Is(err, auth.ErrBadLogin) {
		s.render(w, r, http.StatusUnauthorized, "login", "Đăng nhập",
			map[string]string{"Error": "Sai tên đăng nhập hoặc mật khẩu.", "Username": username})
		return
	}
	if err != nil {
		log.Printf("đăng nhập: %v", err)
		http.Error(w, "lỗi máy chủ", http.StatusInternalServerError)
		return
	}
	token, err := auth.NewSession(r.Context(), s.DB, u.ID, auth.SessionTTL)
	if err != nil {
		log.Printf("tạo phiên: %v", err)
		http.Error(w, "lỗi máy chủ", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(auth.SessionTTL.Seconds()),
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
