package web

import (
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/images"
	"thuantien/internal/units"
)

// Thêm, sửa hàng (câu chuyện 4; contracts/man-hinh.md). Mọi địa chỉ ghi đăng ký qua s.route với quyền
// sửa danh mục: thiếu quyền thì handler không chạy, không đọc form (tiêu chí 4.8).
func (s *Server) editRoutes() {
	s.route("GET /products/new", auth.PermEditCatalog, s.productNew)
	s.route("POST /products", auth.PermEditCatalog, s.productCreate)
	s.route("GET /products/{id}/edit", auth.PermEditCatalog, s.productEdit)
	s.route("POST /products/{id}", auth.PermEditCatalog, s.productUpdate)
	// Không có trang riêng của hàng (tiêu chí 3.11 sửa 14/12/2026): GET là 404, không phải 405.
	s.mux.HandleFunc("GET /products/{id}", http.NotFound)
	s.route("POST /products/{id}/images", auth.PermEditCatalog, s.imageUpload)
	s.route("POST /products/{id}/images/{key}/delete", auth.PermEditCatalog, s.imageDelete)
	s.route("GET /families/{id}", auth.PermView, s.familyView)
	s.route("POST /families/{id}", auth.PermEditCatalog, s.familyUpdate)
	s.route("GET /lists/{kind}", auth.PermView, s.listView)
	s.route("POST /lists/{kind}", auth.PermEditCatalog, s.listAdd)
	s.route("POST /lists/{kind}/{id}", auth.PermEditCatalog, s.listRename)
}

type attrRow struct{ Name, Value string }

type unitRow struct{ Name, Side, Factor, Barcode, OldCodes string }

// productForm là dữ liệu form thêm, sửa: chữ đúng như người dùng gõ (lưu lỗi thì vẽ lại y nguyên).
type productForm struct {
	ID       int64 // 0 = thêm mới
	Action   string
	Title    string
	Popup    bool
	Errors   catalog.FieldErrors
	Code     string
	Name     string
	Category string
	Brand    string
	BaseUnit string
	Barcode  string
	Weight   string
	Desc     string
	Family   string
	Material string
	MatQty   string
	MTO      bool
	Attrs    []attrRow
	Units    []unitRow
	OldCodes []string
	// FamilyID khác 0: tên, nhóm, thương hiệu lấy theo nhóm cùng loại, chỉ đọc ở đây.
	FamilyID int64
	Images   imageSection
	Opts     formOptions
	// unitOldCodes: mã cũ của từng đơn vị đang lưu (hiện lại khi lưu lỗi; mã cũ không sửa ở form).
	unitOldCodes map[string]string
}

// imageSection là ô ảnh của form sửa (tiêu chí 4.10), nạp lại riêng khi tải lên, bỏ ảnh.
type imageSection struct {
	ProductID int64
	Images    []catalog.ImageRef
	Error     string
}

// formOptions là các tên đã có để gợi ý khi gõ (datalist).
type formOptions struct {
	Categories, Brands, Units, Attributes []string
}

// blankRows: số dòng trống thêm vào cuối bảng thuộc tính, đơn vị để gõ thêm.
const blankRows = 2

func (f *productForm) padRows() {
	for i := 0; i < blankRows; i++ {
		f.Attrs = append(f.Attrs, attrRow{})
		f.Units = append(f.Units, unitRow{Side: string(units.BigBase)})
	}
}

func (s *Server) loadOptions(r *http.Request, f *productForm) error {
	for kind, dst := range map[catalog.ListKind]*[]string{
		catalog.ListCategories: &f.Opts.Categories, catalog.ListBrands: &f.Opts.Brands,
		catalog.ListUnits: &f.Opts.Units, catalog.ListAttributes: &f.Opts.Attributes,
	} {
		items, err := catalog.ListItems(r.Context(), s.DB, kind)
		if err != nil {
			return err
		}
		for _, it := range items {
			*dst = append(*dst, it.Label)
		}
	}
	return nil
}

// renderForm vẽ form: htmx gọi thì mảnh cho popup, mở thẳng thì trang đủ.
func (s *Server) renderForm(w http.ResponseWriter, r *http.Request, status int, f *productForm) {
	if err := s.loadOptions(r, f); err != nil {
		s.serverError(w, "form hàng", err)
		return
	}
	if isHX(r) {
		f.Popup = true
		s.renderBlock(w, r, status, "product_form", "body", f.Title, f)
		return
	}
	s.render(w, r, status, "product_form", f.Title, f)
}

func formFromProduct(p *catalog.Product) *productForm {
	f := &productForm{
		ID: p.ID, Action: fmt.Sprintf("/products/%d", p.ID), Title: "Sửa hàng " + p.Code,
		Code: p.Code, Name: p.Name, Category: p.CategoryPath, Brand: p.Brand, BaseUnit: p.BaseUnit,
		Barcode: p.Barcode, Weight: catalog.DecimalText(p.WeightKg), Desc: p.Description, Family: p.FamilyCode,
		MTO: p.MadeToOrder, OldCodes: p.OldCodes,
		Images: imageSection{ProductID: p.ID, Images: p.Images},
	}
	if p.FamilyID != nil {
		f.FamilyID = *p.FamilyID
	}
	if p.Recipe != nil {
		f.Material, f.MatQty = p.Recipe.MaterialCode, catalog.DecimalText(p.Recipe.Qty)
	}
	for _, a := range p.Attributes {
		f.Attrs = append(f.Attrs, attrRow{a.Name, a.Value})
	}
	for _, u := range p.Units {
		f.Units = append(f.Units, unitRow{Name: u.Unit, Side: string(u.BigSide), Factor: catalog.DecimalText(u.Factor),
			Barcode: u.Barcode, OldCodes: strings.Join(u.OldCodes, ", ")})
	}
	f.padRows()
	return f
}

// formFromRequest đọc form gửi lên: f giữ chữ đã gõ, in là hàng để ghi, fe là lỗi đọc số.
func formFromRequest(r *http.Request, f *productForm) (catalog.ProductInput, catalog.FieldErrors) {
	v := r.PostForm
	fe := catalog.FieldErrors{}
	f.Code, f.Name, f.Category, f.Brand = v.Get("code"), v.Get("name"), v.Get("category"), v.Get("brand")
	f.BaseUnit, f.Barcode, f.Weight, f.Desc = v.Get("base_unit"), v.Get("barcode"), v.Get("weight_kg"), v.Get("description")
	f.Family, f.Material, f.MatQty, f.MTO = v.Get("family"), v.Get("material"), v.Get("material_qty"), v.Get("made_to_order") == "1"
	in := catalog.ProductInput{Code: f.Code, Name: f.Name, CategoryPath: f.Category, Brand: f.Brand, BaseUnit: f.BaseUnit,
		Barcode: f.Barcode, Description: strings.TrimSpace(f.Desc), FamilyCode: f.Family, MaterialCode: f.Material,
		MadeToOrder: f.MTO, Active: true}
	num := func(field, s string) *big.Rat {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		x, err := units.ParseDecimal(s)
		if err != nil {
			fe[field] = err.Error()
			return nil
		}
		return x
	}
	in.WeightKg = num("weight_kg", f.Weight)
	if in.MaterialCode != "" {
		in.MaterialQty = num("material", f.MatQty)
	}
	names, values := v["attr_name"], v["attr_value"]
	for i, n := range names {
		val := ""
		if i < len(values) {
			val = values[i]
		}
		f.Attrs = append(f.Attrs, attrRow{n, val})
		if strings.TrimSpace(n) == "" && strings.TrimSpace(val) == "" {
			continue
		}
		in.Attributes = append(in.Attributes, catalog.Attr{Name: n, Value: val})
	}
	at := func(xs []string, i int) string {
		if i < len(xs) {
			return xs[i]
		}
		return ""
	}
	for i, n := range v["unit_name"] {
		u := unitRow{Name: n, Side: at(v["unit_side"], i), Factor: at(v["unit_factor"], i), Barcode: at(v["unit_barcode"], i)}
		u.OldCodes = f.unitOldCodes[catalog.NormalizeUnitName(n)]
		f.Units = append(f.Units, u)
		if strings.TrimSpace(u.Name) == "" && strings.TrimSpace(u.Factor) == "" {
			if strings.TrimSpace(u.Barcode) != "" {
				fe["units"] = fmt.Sprintf("mã vạch %s: dòng đơn vị chưa có tên đơn vị và số quy đổi", strings.TrimSpace(u.Barcode))
			}
			continue
		}
		ui := catalog.UnitInput{Unit: u.Name, BigSide: units.BigSide(u.Side), Barcode: u.Barcode}
		if strings.TrimSpace(u.Factor) == "" {
			fe["units"] = fmt.Sprintf("đơn vị %s chưa có số quy đổi", u.Name)
		} else if x := num("units", u.Factor); x != nil {
			ui.Factor = x
		}
		in.Units = append(in.Units, ui)
	}
	return in, fe
}

func (s *Server) productNew(w http.ResponseWriter, r *http.Request) {
	f := &productForm{Action: "/products", Title: "Thêm hàng"}
	if v := r.URL.Query().Get("family"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		fam, err := catalog.GetFamily(r.Context(), s.DB, id)
		if errors.Is(err, catalog.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			s.serverError(w, "nhóm cùng loại", err)
			return
		}
		f.Title = "Thêm hàng vào nhóm " + fam.Code
		f.FamilyID, f.Family, f.Name, f.Category, f.Brand = fam.ID, fam.Code, fam.Name, fam.CategoryPath, fam.Brand
		// Gợi ý: cùng tên thuộc tính, đơn vị như hàng đầu nhóm; chỉ khác giá trị.
		if len(fam.Members) > 0 {
			m := fam.Members[0]
			f.BaseUnit = m.BaseUnit
			for _, a := range m.Attributes {
				f.Attrs = append(f.Attrs, attrRow{Name: a.Name})
			}
		}
	}
	f.padRows()
	s.renderForm(w, r, http.StatusOK, f)
}

func (s *Server) productCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "form sai", http.StatusBadRequest)
		return
	}
	f := &productForm{Action: "/products", Title: "Thêm hàng"}
	in, fe := formFromRequest(r, f)
	if fid := r.PostForm.Get("family_id"); fid != "" {
		f.FamilyID, _ = strconv.ParseInt(fid, 10, 64)
	}
	err := error(fe)
	if len(fe) == 0 {
		err = db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
			_, err := catalog.CreateProduct(r.Context(), tx, op(r), in)
			return err
		})
	}
	if s.formFailed(w, r, err, f) {
		return
	}
	code := catalog.NormalizeCode(in.Code)
	s.saved(w, r, "Đã thêm hàng "+code+".", "/products?q="+url.QueryEscape(code))
}

// formFailed trả lời khi lưu lỗi: lỗi theo ô thì vẽ lại form (422), lỗi khác thì báo chung. Trả false
// khi err nil.
func (s *Server) formFailed(w http.ResponseWriter, r *http.Request, err error, f *productForm) bool {
	if err == nil {
		return false
	}
	err = uniqueViolation(err)
	var fe catalog.FieldErrors
	if errors.As(err, &fe) {
		f.Errors = fe
		f.padRows()
		s.renderForm(w, r, http.StatusUnprocessableEntity, f)
		return true
	}
	if errors.Is(err, catalog.ErrDeleted) || errors.Is(err, catalog.ErrNotFound) {
		http.NotFound(w, r)
		return true
	}
	s.serverError(w, "lưu hàng", err)
	return true
}

// saved trả lời khi lưu xong: htmx thì đóng popup, bảng tải lại (HX-Trigger), mở thẳng thì chuyển trang.
func (s *Server) saved(w http.ResponseWriter, r *http.Request, msg, next string) {
	if isHX(r) {
		triggerChanged(w, msg)
		w.Header().Set("HX-Reswap", "none")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// productFor đọc hàng {id} chưa xóa; false nếu đã trả lời (404, lỗi).
func (s *Server) productFor(w http.ResponseWriter, r *http.Request) (*catalog.Product, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	p, err := catalog.GetProduct(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) || err == nil && p.DeletedAt != nil {
		http.NotFound(w, r)
		return nil, false
	}
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return nil, false
	}
	return p, true
}

func (s *Server) productEdit(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	s.renderForm(w, r, http.StatusOK, formFromProduct(p))
}

func (s *Server) productUpdate(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "form sai", http.StatusBadRequest)
		return
	}
	base := formFromProduct(p)
	f := &productForm{ID: p.ID, Action: base.Action, Title: base.Title, FamilyID: base.FamilyID, OldCodes: p.OldCodes, Images: base.Images,
		unitOldCodes: map[string]string{}}
	for _, u := range p.Units {
		f.unitOldCodes[u.Unit] = strings.Join(u.OldCodes, ", ")
	}
	in, fe := formFromRequest(r, f)
	f.Code, in.Code = p.Code, p.Code // mã đổi bằng nút riêng (câu chuyện 5)
	err := error(fe)
	if len(fe) == 0 {
		err = db.WithTx(r.Context(), s.DB, func(tx pgx.Tx) error {
			return catalog.UpdateProduct(r.Context(), tx, op(r), p.ID, in)
		})
	}
	if s.formFailed(w, r, err, f) {
		return
	}
	s.saved(w, r, "Đã lưu "+p.Code+".", "/products?q="+url.QueryEscape(p.Code)+"&status=all")
}

// maxImageUpload: ảnh 10 MB cộng phần đầu của form nhiều phần.
const maxImageUpload = images.MaxBytes + 1<<20

// imageUpload thêm ảnh tải lên từ máy (tiêu chí 4.10): trả lại ô ảnh; lỗi (sai loại, quá lớn) hiện ngay
// ô ảnh, mã 422.
func (s *Server) imageUpload(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	sec := imageSection{ProductID: p.ID, Images: p.Images}
	fail := func(msg string) {
		sec.Error = msg
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "product_form", "images", "", sec)
	}
	if s.Images == nil {
		fail("chưa có kho ảnh")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImageUpload)
	file, _, err := r.FormFile("image")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(images.ErrTooBig.Error())
			return
		}
		fail("chưa chọn ảnh")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		fail(images.ErrTooBig.Error())
		return
	}
	img, err := images.Process(data)
	if err != nil {
		fail(err.Error())
		return
	}
	// Cất tệp trước giao dịch: giao dịch lỗi thì tệp nằm thừa trong kho, vô hại (khóa là băm nội dung, lần
	// tải lại dùng lại đúng tệp đó).
	if err := s.Images.Put(img); err != nil {
		s.serverError(w, "cất ảnh", err)
		return
	}
	ref := catalog.ImageRef{Key: img.Key, Width: img.Width, Height: img.Height}
	s.imagesChanged(w, r, p.ID, func(tx pgx.Tx) error { return catalog.AddImage(r.Context(), tx, op(r), p.ID, ref) })
}

func (s *Server) imageDelete(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	s.imagesChanged(w, r, p.ID, func(tx pgx.Tx) error { return catalog.RemoveImage(r.Context(), tx, op(r), p.ID, key) })
}

// imagesChanged ghi thay đổi ảnh rồi trả ô ảnh mới; báo danh sách nạp lại (ảnh nhỏ) mà không đóng popup.
func (s *Server) imagesChanged(w http.ResponseWriter, r *http.Request, id int64, fn func(pgx.Tx) error) {
	if err := db.WithTx(r.Context(), s.DB, fn); err != nil {
		if errors.Is(err, catalog.ErrDeleted) || errors.Is(err, catalog.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.serverError(w, "ghi ảnh", err)
		return
	}
	p, err := catalog.GetProduct(r.Context(), s.DB, id)
	if err != nil {
		s.serverError(w, "đọc ảnh", err)
		return
	}
	if !isHX(r) {
		http.Redirect(w, r, fmt.Sprintf("/products/%d/edit", id), http.StatusSeeOther)
		return
	}
	w.Header().Set("HX-Trigger", "images-changed")
	s.renderBlock(w, r, http.StatusOK, "product_form", "images", "", imageSection{ProductID: id, Images: p.Images})
}

// uniqueViolation đổi lỗi trùng của chỉ mục duy nhất (hai người cùng lưu một mã, một tên đúng lúc: kiểm
// trước khi ghi đều qua, người ghi sau gặp chỉ mục) thành lỗi ở ô, thay vì lỗi máy chủ.
func uniqueViolation(err error) error {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != "23505" {
		return err
	}
	field := map[string]string{
		"product_codes_live_key": "code", "products_code_live_key": "code", "barcodes_live_key": "barcode",
		"products_family_attrs_key": "attributes",
	}[pe.ConstraintName]
	if field == "" {
		field = "name"
	}
	return catalog.FieldErrors{field: "vừa có người lưu trùng giá trị này cùng lúc: kiểm lại rồi lưu lại"}
}
