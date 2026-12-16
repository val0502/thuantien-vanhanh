package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
)

// Ngừng, cho bán lại, đổi mã, xóa, khôi phục (câu chuyện 5; contracts/man-hinh.md). Nút nằm ở popup
// Sửa; hàng đã xóa xem bằng lọc "Đã xóa" (chỉ Quản trị), nút Khôi phục ở dòng chi tiết.
func (s *Server) statusRoutes() {
	s.route("POST /products/{id}/discontinue", auth.PermEditCatalog, s.productDiscontinue)
	s.route("POST /products/{id}/reactivate", auth.PermEditCatalog, s.productReactivate)
	s.route("POST /products/{id}/code", auth.PermEditCatalog, s.productChangeCode)
	s.route("POST /products/{id}/delete", auth.PermEditCatalog, s.productDelete)
	s.route("GET /products/deleted", auth.PermAdmin, s.productsDeleted)
	s.route("POST /products/{id}/restore", auth.PermAdmin, s.productRestore)
	s.route("GET /products/{id}/history", auth.PermView, s.productHistory)
}

// listURL là danh sách lọc đúng một hàng (mở thẳng, không htmx, sau khi làm xong).
func listURL(code string) string { return "/products?q=" + url.QueryEscape(code) + "&status=all" }

// statusFailed trả lời lỗi chung của các nút trạng thái; false nếu err nil.
func (s *Server) statusFailed(w http.ResponseWriter, r *http.Request, what string, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, catalog.ErrDeleted) || errors.Is(err, catalog.ErrNotFound) || errors.Is(err, catalog.ErrNotDeleted) {
		http.NotFound(w, r) // hàng đã đổi trạng thái (vd người khác vừa khôi phục, bấm hai lần)
		return true
	}
	s.serverError(w, what, err)
	return true
}

// discontinueWarning là trang cảnh báo khi ngừng một nguyên liệu (tiêu chí 5.6).
type discontinueWarning struct {
	Product *catalog.Product
	Users   []catalog.MaterialUser
	Popup   bool
}

func (s *Server) productDiscontinue(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	confirmed := r.PostFormValue("confirm") == "1"
	var users []catalog.MaterialUser
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		var err error
		users, err = catalog.Discontinue(r.Context(), tx, op(r), p.ID, confirmed)
		return err
	})
	if errors.Is(err, catalog.ErrConfirmNeeded) {
		d := discontinueWarning{Product: p, Users: users, Popup: isHX(r)}
		title := "Ngừng kinh doanh " + p.Code
		if d.Popup {
			s.renderBlock(w, r, http.StatusOK, "discontinue_warning", "body", title, d)
			return
		}
		s.render(w, r, http.StatusOK, "discontinue_warning", title, d)
		return
	}
	if s.statusFailed(w, r, "ngừng kinh doanh", err) {
		return
	}
	s.saved(w, r, "Đã ngừng kinh doanh "+p.Code+".", listURL(p.Code))
}

func (s *Server) productReactivate(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		return catalog.Reactivate(r.Context(), tx, op(r), p.ID)
	})
	if s.statusFailed(w, r, "cho bán lại", err) {
		return
	}
	s.saved(w, r, "Đã cho bán lại "+p.Code+".", listURL(p.Code))
}

func (s *Server) productChangeCode(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	newCode := catalog.NormalizeCode(r.PostFormValue("new_code"))
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		return catalog.ChangeCode(r.Context(), tx, op(r), p.ID, newCode)
	})
	var fe catalog.FieldErrors
	if errors.As(uniqueViolation(err), &fe) {
		f := formFromProduct(p)
		f.Errors = catalog.FieldErrors{"new_code": firstError(fe)}
		f.NewCode = newCode
		s.renderForm(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	if s.statusFailed(w, r, "đổi mã", err) {
		return
	}
	s.saved(w, r, fmt.Sprintf("Đã đổi mã %s thành %s.", p.Code, newCode), listURL(newCode))
}

// firstError là lời báo của ô new_code, không có thì lời báo đầu tiên (vd hai người cùng đổi một mã).
func firstError(fe catalog.FieldErrors) string {
	if m := fe["new_code"]; m != "" {
		return m
	}
	for _, m := range fe {
		return m
	}
	return ""
}

func (s *Server) productDelete(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		return catalog.DeleteProduct(r.Context(), tx, op(r), p.ID)
	})
	var iu *catalog.InUseError
	if errors.As(err, &iu) {
		f := formFromProduct(p)
		f.StatusError = iu.Error()
		s.renderForm(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	if s.statusFailed(w, r, "xóa hàng", err) {
		return
	}
	s.saved(w, r, "Đã xóa "+p.Code+".", "/products")
}

// productsDeleted: mục "Hàng đã xóa" là danh sách lọc trạng thái "Đã xóa" (sửa 14/12/2026).
func (s *Server) productsDeleted(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/products?status="+string(catalog.FilterDeleted), http.StatusSeeOther)
}

// restoreForm là form khôi phục khi cần mã mới hoặc có lỗi (tiêu chí 5.7).
type restoreForm struct {
	Product *catalog.Product
	Errors  catalog.FieldErrors
	NewCode string
	Popup   bool
}

// deletedProduct đọc hàng {id} đã xóa; false nếu đã trả lời (404, lỗi).
func (s *Server) deletedProduct(w http.ResponseWriter, r *http.Request) (*catalog.Product, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	p, err := catalog.GetProduct(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) || err == nil && p.DeletedAt == nil {
		http.NotFound(w, r)
		return nil, false
	}
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return nil, false
	}
	return p, true
}

func (s *Server) productRestore(w http.ResponseWriter, r *http.Request) {
	p, ok := s.deletedProduct(w, r)
	if !ok {
		return
	}
	newCode := catalog.NormalizeCode(r.PostFormValue("new_code"))
	var lost []string
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		var err error
		lost, err = catalog.RestoreProduct(r.Context(), tx, op(r), p.ID, newCode)
		return err
	})
	var fe catalog.FieldErrors
	if errors.As(uniqueViolation(err), &fe) {
		f := restoreForm{Product: p, Errors: fe, NewCode: newCode, Popup: isHX(r)}
		title := "Khôi phục " + p.Code
		if f.Popup {
			s.renderBlock(w, r, http.StatusUnprocessableEntity, "restore_form", "body", title, f)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, "restore_form", title, f)
		return
	}
	if s.statusFailed(w, r, "khôi phục hàng", err) {
		return
	}
	code := p.Code
	if newCode != "" {
		code = newCode
	}
	msg := "Đã khôi phục " + code + "."
	if len(lost) > 0 {
		msg += " Không lấy lại được (đã thuộc hàng khác): " + strings.Join(lost, ", ") + "."
	}
	s.saved(w, r, msg, listURL(code))
}

// historyView là nhật ký của một hàng (tiêu chí 4.7, 5.3): phần chữ của giá trị cũ, mới.
type historyView struct {
	Product *catalog.Product
	Rows    []historyRow
}

type historyRow struct {
	At              string
	Actor, Action   string
	Field, Old, New string
	ImportBatch     int64
}

var actionLabels = map[string]string{
	"create": "Thêm", "update": "Sửa", "discontinue": "Ngừng kinh doanh", "reactivate": "Cho bán lại",
	"delete": "Xóa", "restore": "Khôi phục", "change_code": "Đổi mã", "import": "Nhập file",
}

var fieldLabels = map[string]string{
	"code": "Mã hàng", "name": "Tên", "category": "Nhóm", "brand": "Thương hiệu", "base_unit": "Đơn vị cơ bản",
	"barcode": "Mã vạch", "weight_kg": "Trọng lượng (kg)", "description": "Mô tả", "images": "Hình ảnh",
	"family": "Nhóm cùng loại", "attributes": "Thuộc tính", "units": "Đơn vị quy đổi", "old_codes": "Mã cũ",
	"materials": "Nguyên liệu", "made_to_order": "Hàng đặt", "active": "Kinh doanh", "status": "Trạng thái",
}

func (s *Server) productHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, err := catalog.GetProduct(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) || err == nil && p.DeletedAt != nil && !auth.Can(currentUser(r), auth.PermAdmin) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return
	}
	rows, err := productAudit(r, s, id)
	if err != nil {
		s.serverError(w, "đọc nhật ký", err)
		return
	}
	v := historyView{Product: p, Rows: rows}
	title := "Lịch sử thay đổi " + p.Code
	if isHX(r) {
		s.renderBlock(w, r, http.StatusOK, "history", "rows", title, v)
		return
	}
	s.render(w, r, http.StatusOK, "history", title, v)
}

var statusLabels = map[string]string{"active": "đang kinh doanh", "discontinued": "đã ngừng"}

// productAudit đọc nhật ký của hàng id, mới trước, viết thành chữ để hiện.
func productAudit(r *http.Request, s *Server, id int64) ([]historyRow, error) {
	entries, err := audit.List(r.Context(), s.DB, audit.Product, id)
	if err != nil {
		return nil, err
	}
	out := make([]historyRow, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		h := historyRow{At: e.At.In(vnZone).Format("02/01/2006 15:04"), Actor: e.ActorName, Action: string(e.Action),
			Field: e.Field, Old: e.OldText(), New: e.NewText()}
		if l, ok := actionLabels[h.Action]; ok {
			h.Action = l
		}
		if l, ok := fieldLabels[h.Field]; ok {
			h.Field = l
		}
		if e.Field == "status" {
			h.Old, h.New = labelOr(statusLabels, h.Old), labelOr(statusLabels, h.New)
		}
		if e.ImportBatchID != nil {
			h.ImportBatch = *e.ImportBatchID
		}
		out = append(out, h)
	}
	return out, nil
}

func labelOr(m map[string]string, k string) string {
	if l, ok := m[k]; ok {
		return l
	}
	return k
}
