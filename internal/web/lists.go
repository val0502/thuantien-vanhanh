package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/catalog"
	"thuantien/internal/db"
)

// listPage là màn hình một danh sách chung (FR-030): nhóm hàng, thương hiệu, đơn vị, thuộc tính.
type listPage struct {
	Kind   catalog.ListKind
	Kinds  []listTab
	Items  []catalog.ListItem
	Error  string // lỗi của dòng ErrID (0 = ô thêm mới)
	ErrID  int64
	Typed  string // chữ đã gõ ở dòng lỗi
	Parent int64  // nhóm cha đã chọn ở ô thêm (nhóm hàng)
}

type listTab struct {
	Kind  catalog.ListKind
	Label string
}

var listTabs = []listTab{
	{catalog.ListCategories, "Nhóm hàng"},
	{catalog.ListBrands, "Thương hiệu"},
	{catalog.ListUnits, "Đơn vị"},
	{catalog.ListAttributes, "Thuộc tính"},
}

// IsCategories: danh sách nhóm hàng (có nhóm cha).
func (d listPage) IsCategories() bool { return d.Kind == catalog.ListCategories }

func listKind(w http.ResponseWriter, r *http.Request) (catalog.ListKind, bool) {
	k := catalog.ListKind(r.PathValue("kind"))
	if !catalog.ValidListKind(k) {
		http.NotFound(w, r)
		return "", false
	}
	return k, true
}

func (s *Server) renderList(w http.ResponseWriter, r *http.Request, status int, d *listPage) {
	items, err := catalog.ListItems(r.Context(), s.DB, d.Kind)
	if err != nil {
		s.serverError(w, "danh sách", err)
		return
	}
	d.Items, d.Kinds = items, listTabs
	if isHX(r) {
		s.renderBlock(w, r, status, "lists", "list", "Nhóm, thương hiệu, đơn vị", d)
		return
	}
	s.render(w, r, status, "lists", "Nhóm, thương hiệu, đơn vị", d)
}

func (s *Server) listView(w http.ResponseWriter, r *http.Request) {
	k, ok := listKind(w, r)
	if !ok {
		return
	}
	s.renderList(w, r, http.StatusOK, &listPage{Kind: k})
}

// listSaved trả lời sau khi thêm, đổi tên: lỗi theo ô thì vẽ lại danh sách (422) với lỗi ở dòng đó.
func (s *Server) listSaved(w http.ResponseWriter, r *http.Request, d *listPage, err error) {
	err = uniqueViolation(err)
	var fe catalog.FieldErrors
	switch {
	case errors.As(err, &fe):
		d.Error = fe["name"]
		s.renderList(w, r, http.StatusUnprocessableEntity, d)
	case errors.Is(err, catalog.ErrNotFound):
		http.NotFound(w, r)
	case err != nil:
		s.serverError(w, "sửa danh sách", err)
	case isHX(r):
		d.Typed, d.Parent = "", 0
		s.renderList(w, r, http.StatusOK, d)
	default:
		http.Redirect(w, r, "/lists/"+string(d.Kind), http.StatusSeeOther)
	}
}

func (s *Server) listAdd(w http.ResponseWriter, r *http.Request) {
	k, ok := listKind(w, r)
	if !ok {
		return
	}
	d := &listPage{Kind: k, Typed: r.PostFormValue("name")}
	var parent *int64
	if v := r.PostFormValue("parent"); v != "" && k == catalog.ListCategories {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			http.Error(w, "nhóm cha sai", http.StatusBadRequest)
			return
		}
		parent, d.Parent = &id, id
	}
	err := db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		_, err := catalog.AddListItem(r.Context(), tx, op(r), k, d.Typed, parent)
		return err
	})
	s.listSaved(w, r, d, err)
}

func (s *Server) listRename(w http.ResponseWriter, r *http.Request) {
	k, ok := listKind(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	d := &listPage{Kind: k, ErrID: id, Typed: r.PostFormValue("name")}
	err = db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
		return catalog.RenameListItem(r.Context(), tx, op(r), k, id, d.Typed)
	})
	s.listSaved(w, r, d, err)
}
