package web

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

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
	s.route("GET /catalog/template", auth.PermEditCatalog, s.templateFile)
}

func op(r *http.Request) catalog.Op { return catalog.Op{ActorID: currentUser(r).ID} }

type importPage struct {
	Error   string
	Preview *catalogfile.Preview
	Result  *catalog.ImportResult
}

func (s *Server) importForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "import", "Nhập danh mục", importPage{})
}

func (s *Server) importUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		s.render(w, r, http.StatusBadRequest, "import", "Nhập danh mục", importPage{Error: "Chưa chọn file hoặc file quá lớn."})
		return
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		s.render(w, r, http.StatusBadRequest, "import", "Nhập danh mục", importPage{Error: "Không đọc được file."})
		return
	}
	_, pv, err := catalogfile.Upload(r.Context(), s.DB, op(r), hdr.Filename, content)
	if err != nil {
		s.render(w, r, http.StatusBadRequest, "import", "Nhập danh mục", importPage{Error: s.userMessage(err)})
		return
	}
	s.render(w, r, http.StatusOK, "import", "Xem trước khi nhập", importPage{Preview: pv})
}

// userMessage trả lời báo cho người dùng: lỗi nghiệp vụ nói nguyên văn; lỗi khác (cơ sở dữ liệu…)
// ghi log, chỉ báo chung để không lộ chi tiết kỹ thuật.
func (s *Server) userMessage(err error) string {
	var fe *catalogfile.FormatError
	switch {
	case errors.As(err, &fe), errors.Is(err, catalog.ErrHasErrors), errors.Is(err, catalog.ErrBatchClosed):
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
	res, err := catalogfile.Confirm(r.Context(), s.DB, op(r), id, opts)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, catalog.ErrHasErrors) {
			status = http.StatusConflict
		}
		pv, perr := catalogfile.PreviewBatch(r.Context(), s.DB, id)
		if perr != nil {
			s.Log.Error("xem trước lần nhập", "batch", id, "err", perr)
		}
		s.render(w, r, status, "import", "Xem trước khi nhập", importPage{Error: "Chưa nhập: " + s.userMessage(err), Preview: pv})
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
		s.render(w, r, http.StatusBadRequest, "import", "Nhập danh mục", importPage{Error: s.userMessage(err)})
		return
	}
	http.Redirect(w, r, "/catalog/import", http.StatusSeeOther)
}

// vietnam là giờ Việt Nam (UTC+7, không đổi giờ), dùng đặt tên file.
var vietnam = time.FixedZone("ICT", 7*3600)

func (s *Server) exportCatalog(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := catalogfile.Export(r.Context(), s.DB, &buf); err != nil {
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
