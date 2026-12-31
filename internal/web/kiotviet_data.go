package web

import (
	"errors"
	"net/http"

	"thuantien/internal/auth"
	"thuantien/internal/kiotviet"
	"thuantien/internal/legacy"
)

// Trang "Dữ liệu KiotViet" (specs/011-chuyen-du-lieu, plan mục 4; QT-04): ngày chốt chuyển, nhập file mẫu hóa đơn
// cũ, so nợ với file khách KiotViet, các lần nhập, danh sách lệch. Chỉ quyền Sửa thiết lập (2.10).

func (s *Server) legacyRoutes() {
	s.route("GET /legacy", auth.PermAdmin, s.legacyPage)
	s.route("POST /legacy/cutover", auth.PermAdmin, s.legacyCutover)
	s.route("POST /legacy/import", auth.PermAdmin, s.legacyImport)
	s.route("POST /legacy/debts", auth.PermAdmin, s.legacyDebts)
}

type legacyPage struct {
	Cutover    string // dd/mm/yyyy; trống = chưa đặt
	CutoverISO string
	Error      string
	Rows       []string // lỗi từng dòng của file
	Notice     string
	Result     *legacy.Result
	Debts      *legacy.DebtCheck
	Imports    []legacy.ImportRow
	Diffs      []legacy.DiffRow
}

func (s *Server) renderLegacy(w http.ResponseWriter, r *http.Request, status int, d legacyPage) {
	ctx := r.Context()
	cut, err := legacy.Cutover(ctx, s.DB)
	if err != nil {
		s.serverError(w, "đọc ngày chốt", err)
		return
	}
	if !cut.IsZero() {
		d.Cutover, d.CutoverISO = cut.Format("02/01/2006"), cut.Format("2006-01-02")
	}
	if d.Imports, err = legacy.Imports(ctx, s.DB); err != nil {
		s.serverError(w, "đọc các lần nhập", err)
		return
	}
	if d.Diffs, err = legacy.Diffs(ctx, s.DB); err != nil {
		s.serverError(w, "đọc danh sách lệch", err)
		return
	}
	s.render(w, r, status, "legacy", "Dữ liệu KiotViet", d)
}

func (s *Server) legacyPage(w http.ResponseWriter, r *http.Request) {
	s.renderLegacy(w, r, http.StatusOK, legacyPage{})
}

func (s *Server) legacyCutover(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "form hỏng", http.StatusBadRequest)
		return
	}
	err := legacy.SetCutover(r.Context(), s.DB, currentUser(r), s.Now(), r.PostForm.Get("date"))
	var ie *legacy.InputError
	switch {
	case errors.As(err, &ie):
		s.renderLegacy(w, r, http.StatusUnprocessableEntity, legacyPage{Error: ie.Msg})
	case err != nil:
		s.serverError(w, "đặt ngày chốt", err)
	default:
		s.renderLegacy(w, r, http.StatusOK, legacyPage{Notice: "Đã lưu ngày chốt chuyển."})
	}
}

func (s *Server) legacyImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		s.renderLegacy(w, r, http.StatusBadRequest, legacyPage{Error: "Chưa chọn file hoặc file quá lớn."})
		return
	}
	defer file.Close()
	f, errs, err := legacy.Parse(file)
	if err != nil {
		s.renderLegacy(w, r, http.StatusUnprocessableEntity, legacyPage{Error: err.Error()})
		return
	}
	if len(errs) == 0 {
		var res *legacy.Result
		if res, err = legacy.Import(r.Context(), s.DB, currentUser(r), s.Now(), hdr.Filename, f); err != nil {
			s.serverError(w, "nhập hóa đơn cũ", err)
			return
		}
		if len(res.Errors) == 0 {
			s.renderLegacy(w, r, http.StatusOK, legacyPage{Result: res})
			return
		}
		errs = res.Errors
	}
	d := legacyPage{Error: "File có lỗi, chưa nhập gì. Sửa các dòng sau rồi gửi lại:"}
	for _, e := range errs {
		d.Rows = append(d.Rows, e.Error())
	}
	s.renderLegacy(w, r, http.StatusUnprocessableEntity, d)
}

func (s *Server) legacyDebts(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	file, _, err := r.FormFile("file")
	if err != nil {
		s.renderLegacy(w, r, http.StatusBadRequest, legacyPage{Error: "Chưa chọn file hoặc file quá lớn."})
		return
	}
	defer file.Close()
	ds, err := kiotviet.ReadCustomerDebts(file)
	if err != nil {
		s.renderLegacy(w, r, http.StatusUnprocessableEntity, legacyPage{Error: err.Error()})
		return
	}
	want := make(map[string]int64, len(ds))
	for _, d := range ds {
		want[d.Code] = d.Debt
	}
	chk, err := legacy.CompareDebts(r.Context(), s.DB, want)
	if err != nil {
		s.serverError(w, "so nợ", err)
		return
	}
	s.renderLegacy(w, r, http.StatusOK, legacyPage{Debts: chk})
}
