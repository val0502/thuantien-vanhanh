package web

import (
	"context"
	"net/http"
	"time"
)

type logKey struct{}

// requestInfo là phần log của một yêu cầu mà lớp trong mới biết (tài khoản).
type requestInfo struct{ user string }

// statusWriter nhớ mã kết quả đã trả.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// logRequests ghi mỗi yêu cầu một dòng log (FR-037): tài khoản, phương thức, địa chỉ, chuỗi hỏi, mã
// kết quả, thời gian. Không ghi cookie, tiêu đề, thân yêu cầu (mật khẩu, nội dung biểu mẫu).
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		info := &requestInfo{user: "-"}
		r = r.WithContext(context.WithValue(r.Context(), logKey{}, info))
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		args := []any{"user", info.user, "method", r.Method, "path", r.URL.Path}
		if r.URL.RawQuery != "" {
			args = append(args, "query", r.URL.RawQuery)
		}
		args = append(args, "status", sw.status, "ms", time.Since(start).Milliseconds())
		s.Log.Info("yêu cầu", args...)
	})
}
