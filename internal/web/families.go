package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/catalog"
	"thuantien/internal/db"
)

// familyPage là màn hình nhóm cùng loại: xem các hàng; người có quyền sửa danh mục sửa tên, nhóm,
// thương hiệu chung (FR-009).
type familyPage struct {
	Family   *catalog.Family
	Name     string
	Category string
	Brand    string
	Errors   catalog.FieldErrors
	Popup    bool
	Opts     formOptions
}

func (s *Server) familyFor(w http.ResponseWriter, r *http.Request) (*catalog.Family, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	f, err := catalog.GetFamily(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) {
		http.NotFound(w, r)
		return nil, false
	}
	if err != nil {
		s.serverError(w, "nhóm cùng loại", err)
		return nil, false
	}
	return f, true
}

func (s *Server) renderFamily(w http.ResponseWriter, r *http.Request, status int, d *familyPage) {
	var f productForm
	if err := s.loadOptions(r, &f); err != nil {
		s.serverError(w, "nhóm cùng loại", err)
		return
	}
	d.Opts = f.Opts
	title := "Nhóm cùng loại " + d.Family.Code
	if isHX(r) {
		d.Popup = true
		s.renderBlock(w, r, status, "family", "body", title, d)
		return
	}
	s.render(w, r, status, "family", title, d)
}

func (s *Server) familyView(w http.ResponseWriter, r *http.Request) {
	f, ok := s.familyFor(w, r)
	if !ok {
		return
	}
	s.renderFamily(w, r, http.StatusOK, &familyPage{Family: f, Name: f.Name, Category: f.CategoryPath, Brand: f.Brand})
}

func (s *Server) familyUpdate(w http.ResponseWriter, r *http.Request) {
	f, ok := s.familyFor(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "form sai", http.StatusBadRequest)
		return
	}
	d := &familyPage{Family: f, Name: r.PostForm.Get("name"), Category: r.PostForm.Get("category"), Brand: r.PostForm.Get("brand")}
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		return catalog.UpdateFamily(r.Context(), tx, op(r), f.ID, catalog.FamilyInput{Name: d.Name, CategoryPath: d.Category, Brand: d.Brand})
	})
	var fe catalog.FieldErrors
	switch {
	case errors.As(err, &fe):
		d.Errors = fe
		s.renderFamily(w, r, http.StatusUnprocessableEntity, d)
		return
	case err != nil:
		s.serverError(w, "sửa nhóm cùng loại", err)
		return
	}
	s.saved(w, r, fmt.Sprintf("Đã lưu nhóm %s (%d hàng).", f.Code, len(f.Members)), fmt.Sprintf("/families/%d", f.ID))
}
