package web

import (
	"net/http"
	"strings"
	"time"

	"thuantien/internal/images"
)

// imageFile trả một cỡ ảnh hàng: GET /images/{key}/{s|l}.jpg (FR-038). Cần đăng nhập (route). Khóa
// ảnh là băm nội dung nên ảnh không bao giờ đổi: cho trình duyệt giữ lâu.
func (s *Server) imageFile(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	size, ok := strings.CutSuffix(r.PathValue("file"), ".jpg")
	if s.Images == nil || !ok || !images.ValidKey(key) || !images.Sizes[size] {
		http.NotFound(w, r)
		return
	}
	f, err := s.Images.Open(key, size)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, f)
}
