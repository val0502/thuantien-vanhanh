package web

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
)

// listLimit: danh sách hiện tối đa chừng này hàng; nhiều hơn thì gõ thêm để lọc.
const listLimit = 300

type productListData struct {
	Q          string
	Category   int64
	Brand      int64
	Status     string
	Categories []catalog.Option
	Brands     []catalog.Option
	Hits       []catalog.Hit
	More       bool // còn hàng chưa hiện
}

var statusFilters = map[string]bool{
	"": true, string(catalog.FilterActive): true, string(catalog.FilterDiscontinued): true,
	string(catalog.FilterMadeToOrder): true, string(catalog.FilterProcessed): true, string(catalog.FilterAll): true,
}

// productList là màn hình danh sách hàng: tìm, lọc (câu chuyện 3). htmx gọi thì chỉ trả mảnh bảng.
func (s *Server) productList(w http.ResponseWriter, r *http.Request) {
	// Trang đủ và mảnh bảng cùng một địa chỉ: báo trình duyệt đừng lấy nhầm từ bộ nhớ đệm.
	w.Header().Add("Vary", "HX-Request")
	q := r.URL.Query()
	d := productListData{Q: clipQuery(q.Get("q")), Status: q.Get("status")}
	if !statusFilters[d.Status] {
		http.Error(w, "bộ lọc trạng thái không có", http.StatusBadRequest)
		return
	}
	var err error
	if d.Category, err = optID(q.Get("category")); err == nil {
		d.Brand, err = optID(q.Get("brand"))
	}
	if err != nil {
		http.Error(w, "bộ lọc không đúng", http.StatusBadRequest)
		return
	}
	hits, err := catalog.Search(r.Context(), s.DB, catalog.SearchQuery{
		Text: d.Q, CategoryID: d.Category, BrandID: d.Brand, Status: catalog.StatusFilter(d.Status), Limit: listLimit + 1,
	})
	if err != nil {
		s.serverError(w, "tìm hàng", err)
		return
	}
	if len(hits) > listLimit {
		hits, d.More = hits[:listLimit], true
	}
	d.Hits = hits
	// htmx khôi phục lịch sử (nút Back) cần trang đủ.
	if r.Header.Get("HX-Request") != "" && r.Header.Get("HX-History-Restore-Request") == "" {
		s.renderBlock(w, r, http.StatusOK, "product_list", "rows", "Hàng hóa", d)
		return
	}
	if d.Categories, err = catalog.CategoryOptions(r.Context(), s.DB); err == nil {
		d.Brands, err = catalog.BrandOptions(r.Context(), s.DB)
	}
	if err != nil {
		s.serverError(w, "danh sách lọc", err)
		return
	}
	s.render(w, r, http.StatusOK, "product_list", "Hàng hóa", d)
}

// productDetail là trang chi tiết một hàng (tiêu chí 3.4, 3.5). Hàng đã xóa chỉ quản trị viên xem.
func (s *Server) productDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	d, err := catalog.GetDetail(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) || err == nil && d.Product.DeletedAt != nil && !auth.Can(currentUser(r), auth.PermAdmin) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "chi tiết hàng", err)
		return
	}
	s.render(w, r, http.StatusOK, "product_detail", d.Product.Code, d)
}

// clipQuery cắt chữ tìm quá dài (không ai gõ hơn 200 ký tự để tìm hàng).
func clipQuery(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

func optID(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	return strconv.ParseInt(s, 10, 64)
}

func (s *Server) serverError(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	http.Error(w, "lỗi máy chủ", http.StatusInternalServerError)
}
