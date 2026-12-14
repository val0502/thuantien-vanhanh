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
	if w.status == 0 && code >= 200 { // 1xx chưa phải kết quả cuối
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
		ok := false
		// defer: yêu cầu làm handler panic (net/http tự chặn) vẫn có dòng log, mã 500.
		defer func() {
			status := sw.status
			switch {
			case !ok:
				status = http.StatusInternalServerError
			case status == 0:
				status = http.StatusOK
			}
			args := []any{"user", info.user, "method", r.Method, "path", r.URL.Path}
			if r.URL.RawQuery != "" {
				// Chỉ có chữ tìm và bộ lọc; không bao giờ đưa mã bí mật vào chuỗi hỏi.
				args = append(args, "query", r.URL.RawQuery)
			}
			args = append(args, "status", status, "ms", time.Since(start).Milliseconds())
			if ok {
				s.Log.Info("yêu cầu", args...)
			} else {
				s.Log.Error("yêu cầu lỗi (panic)", args...)
			}
		}()
		next.ServeHTTP(sw, r)
		ok = true
	})
}
