package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
)

// maxUpload là cỡ file nhập tối đa (file mẫu 2.356 hàng khoảng 300 KB).
const maxUpload = 20 << 20

func (s *Server) catalogRoutes() {
	s.route("GET /catalog/import", auth.PermEditCatalog, s.importForm)
	s.route("POST /catalog/import", auth.PermEditCatalog, s.importUpload)
	s.route("POST /catalog/import/{batch}/confirm", auth.PermEditCatalog, s.importConfirm)
	s.route("POST /catalog/import/{batch}/cancel", auth.PermEditCatalog, s.importCancel)
	s.route("GET /catalog/export", auth.PermView, s.exportCatalog)
	s.route("POST /catalog/export", auth.PermView, s.exportCatalog)
	s.route("GET /catalog/template", auth.PermEditCatalog, s.templateFile)
}

func op(r *http.Request) catalog.Op { return catalog.Op{ActorID: currentUser(r).ID} }

type importPage struct {
	Error   string
	Preview *catalogfile.Preview
	Result  *catalog.ImportResult
	Popup   bool // vẽ trong popup trên trang danh sách (tiêu chí 2.13)
}

// importRender vẽ trang nhập: htmx gọi thì chỉ trả mảnh cho popup, mở thẳng thì trang đủ.
func (s *Server) importRender(w http.ResponseWriter, r *http.Request, status int, title string, d importPage) {
	if d.Preview != nil && d.Preview.PriceChanges && d.Error == "" && !auth.Can(currentUser(r), auth.PermEditPrice) {
		d.Error = "File có đổi giá; tài khoản này không có quyền sửa giá nên không nhập được file này."
	}
	if isHX(r) {
		d.Popup = true
		s.renderBlock(w, r, status, "import", "body", title, d)
		return
	}
	s.render(w, r, status, "import", title, d)
}

// isHX: yêu cầu do htmx gửi (không phải khôi phục lịch sử, cần trang đủ).
func isHX(r *http.Request) bool {
	return r.Header.Get("HX-Request") != "" && r.Header.Get("HX-History-Restore-Request") == ""
}

func (s *Server) importForm(w http.ResponseWriter, r *http.Request) {
	s.importRender(w, r, http.StatusOK, "Nhập danh mục", importPage{})
}

func (s *Server) importUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		s.importRender(w, r, http.StatusBadRequest, "Nhập danh mục", importPage{Error: "Chưa chọn file hoặc file quá lớn."})
		return
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		s.importRender(w, r, http.StatusBadRequest, "Nhập danh mục", importPage{Error: "Không đọc được file."})
		return
	}
	_, pv, err := s.importer().Upload(r.Context(), s.DB, op(r), hdr.Filename, content)
	if err != nil {
		s.importRender(w, r, http.StatusBadRequest, "Nhập danh mục", importPage{Error: s.userMessage(err)})
		return
	}
	s.importRender(w, r, http.StatusOK, "Xem trước khi nhập", importPage{Preview: pv})
}

// userMessage trả lời báo cho người dùng: lỗi nghiệp vụ nói nguyên văn; lỗi khác (cơ sở dữ liệu…)
// ghi log, chỉ báo chung để không lộ chi tiết kỹ thuật.
func (s *Server) userMessage(err error) string {
	var fe *catalogfile.FormatError
	var forbidden *auth.ForbiddenError
	switch {
	case errors.As(err, &fe), errors.Is(err, catalog.ErrHasErrors), errors.Is(err, catalog.ErrBatchClosed),
		errors.As(err, &forbidden):
		return err.Error()
	}
	s.Log.Error("nhập danh mục", "err", err)
	return "lỗi hệ thống, chưa ghi gì. Thử lại hoặc báo quản trị viên."
}

func batchID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("batch"), 10, 64)
}

func (s *Server) importConfirm(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	opts := catalog.ImportOptions{SkipErrors: r.PostFormValue("skip_errors") == "1"}
	res, err := s.importer().Confirm(r.Context(), s.DB, op(r), id, opts)
	if err != nil {
		status := http.StatusBadRequest
		var forbidden *auth.ForbiddenError
		switch {
		case errors.Is(err, catalog.ErrHasErrors):
			status = http.StatusConflict
		case errors.As(err, &forbidden):
			status = http.StatusForbidden
		}
		pv, perr := s.importer().PreviewBatch(r.Context(), s.DB, id)
		if perr != nil {
			s.Log.Error("xem trước lần nhập", "batch", id, "err", perr)
		}
		s.importRender(w, r, status, "Xem trước khi nhập", importPage{Error: "Chưa nhập: " + s.userMessage(err), Preview: pv})
		return
	}
	if isHX(r) {
		// Popup đóng, bảng tải lại, hiện lời báo kết quả (tiêu chí 2.13).
		triggerChanged(w, fmt.Sprintf("Đã nhập: thêm %d, sửa %d, không đổi %d, bỏ qua %d.",
			res.Added, res.Updated, res.Unchanged, res.Skipped))
		w.Header().Set("HX-Reswap", "none") // không thay nội dung popup (popup đang đóng)
		w.WriteHeader(http.StatusOK)
		return
	}
	s.render(w, r, http.StatusOK, "import", "Đã nhập", importPage{Result: res})
}

func (s *Server) importCancel(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := catalogfile.Cancel(r.Context(), s.DB, op(r), id); err != nil {
		s.importRender(w, r, http.StatusBadRequest, "Nhập danh mục", importPage{Error: s.userMessage(err)})
		return
	}
	if isHX(r) {
		w.WriteHeader(http.StatusNoContent) // popup đã đóng (app.js gửi hủy khi đóng)
		return
	}
	http.Redirect(w, r, "/catalog/import", http.StatusSeeOther)
}

// triggerChanged báo trình duyệt (header HX-Trigger) danh mục vừa đổi: app.js đóng popup, bảng hàng tải
// lại, hiện lời báo msg. Header viết bằng JSON chỉ chữ ASCII (htmx đọc header theo latin-1).
func triggerChanged(w http.ResponseWriter, msg string) { triggerEvent(w, "catalog-changed", msg) }

// triggerEvent đặt HX-Trigger báo sự kiện name kèm lời báo msg (chữ ngoài ASCII viết dạng \uXXXX).
func triggerEvent(w http.ResponseWriter, name, msg string) {
	b, _ := json.Marshal(map[string]map[string]string{name: {"message": msg}})
	var out strings.Builder
	for _, r := range string(b) {
		if r < 128 {
			out.WriteRune(r)
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			fmt.Fprintf(&out, `\u%04x`, u)
		}
	}
	w.Header().Set("HX-Trigger", out.String())
}

// vietnam là giờ Việt Nam (UTC+7, không đổi giờ), dùng đặt tên file.
var vietnam = time.FixedZone("ICT", 7*3600)

func (s *Server) exportCatalog(w http.ResponseWriter, r *http.Request) {
	ids, all, bad, err := s.exportIDs(r)
	if bad != nil {
		http.Error(w, bad.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		s.serverError(w, "tìm hàng để xuất", err)
		return
	}
	var buf bytes.Buffer
	if all {
		err = catalogfile.ExportImages(r.Context(), s.DB, &buf, s.baseURL(r))
	} else {
		err = catalogfile.ExportProducts(r.Context(), s.DB, &buf, s.baseURL(r), ids)
	}
	if err != nil {
		s.Log.Error("xuất danh mục", "err", err)
		http.Error(w, "lỗi xuất danh mục", http.StatusInternalServerError)
		return
	}
	name := fmt.Sprintf("DanhMucHangHoa_%s.xlsx", time.Now().In(vietnam).Format("20060102-1504"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(buf.Bytes())
}

// templateFile trả file mẫu để điền, có sẵn ví dụ (tiêu chí 2.10).
func (s *Server) templateFile(w http.ResponseWriter, r *http.Request) {
	b, err := catalogfile.Template()
	if err != nil {
		s.serverError(w, "dựng file mẫu", err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="MauNhapDanhMuc.xlsx"`)
	_, _ = w.Write(b)
}

// exportFilters: tham số lọc của danh sách hàng; có một trong số này thì xuất theo bộ lọc (T094).
var exportFilters = []string{"q", "category", "brand", "status", "kind", "stock", "attr", "added", "from", "to"}

// exportIDs đọc hàng cần xuất (contracts/man-hinh.md GET /catalog/export): `id` lặp; không có thì theo
// tham số lọc như danh sách; không có gì thì all (cả danh mục). bad: giá trị sai (400); err: lỗi máy chủ.
func (s *Server) exportIDs(r *http.Request) (ids []int64, all bool, bad, err error) {
	if r.Method == http.MethodPost { // POST: tham số trong thân, đọc như trên địa chỉ
		if err := r.ParseForm(); err != nil {
			return nil, false, err, nil
		}
		r = r.Clone(r.Context())
		r.URL.RawQuery = r.PostForm.Encode()
	}
	q := r.URL.Query()
	if vals := q["id"]; len(vals) > 0 {
		for _, v := range vals {
			id, err := strconv.ParseInt(v, 10, 64)
			if err != nil || id <= 0 {
				return nil, false, fmt.Errorf("mã số hàng không đúng: %q", v), nil
			}
			ids = append(ids, id)
		}
		return ids, false, nil, nil
	}
	filtered := false
	for _, k := range exportFilters {
		if q.Has(k) {
			filtered = true
		}
	}
	if !filtered {
		return nil, true, nil, nil
	}
	d, bad := parseFilters(r, s.Now())
	if bad != nil {
		return nil, false, bad, nil
	}
	hits, err := catalog.Search(r.Context(), s.DB, d.query)
	if err != nil {
		return nil, false, nil, err
	}
	ids = make([]int64, 0, len(hits))
	for _, h := range hits {
		ids = append(ids, h.ID)
	}
	return ids, false, nil, nil
}
