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
	s.route("GET /products/materials", auth.PermEditCatalog, s.materialOptions)
	s.route("POST /products/new/form", auth.PermEditCatalog, s.productReform)
	s.route("POST /products/{id}/form", auth.PermEditCatalog, s.productReform)
	// Không có trang riêng của hàng (tiêu chí 3.11 sửa 14/12/2026): GET là 404, không phải 405.
	s.public("GET /products/{id}", http.NotFoundHandler())
	s.route("POST /products/{id}/images", auth.PermEditCatalog, s.imageUpload)
	s.route("POST /products/new/images", auth.PermEditCatalog, s.newImageUpload)
	s.route("POST /products/new/images/remove", auth.PermEditCatalog, s.newImageRemove)
	s.route("POST /products/{id}/images/{key}/delete", auth.PermEditCatalog, s.imageDelete)
	s.route("GET /families/{id}", auth.PermView, s.familyView)
	s.route("POST /families/{id}", auth.PermEditCatalog, s.familyUpdate)
	s.route("GET /lists/{kind}", auth.PermView, s.listView)
	s.route("POST /lists/{kind}", auth.PermEditCatalog, s.listAdd)
	s.route("POST /lists/{kind}/{id}", auth.PermEditCatalog, s.listRename)
}

// productKind là loại hàng chọn khi thêm, sửa (spec.md "Form theo loại hàng", FR-039): mỗi loại một
// form. Loại quyết định hàng có công thức nguyên liệu, có là hàng đặt hay không.
type productKind string

const (
	kindNormal      productKind = "normal"
	kindProcessed   productKind = "processed"
	kindMadeToOrder productKind = "made_to_order"
)

type kindOption struct {
	Value productKind
	Label string
}

// productKinds theo thứ tự hiện ở menu "+ Thêm hàng" và ô Loại hàng.
var productKinds = []kindOption{
	{kindNormal, "Hàng thường"}, {kindProcessed, "Hàng chế biến"}, {kindMadeToOrder, "Hàng đặt"},
}

// parseKind đọc loại hàng; trống hoặc lạ là hàng thường.
func parseKind(s string) productKind {
	for _, k := range productKinds {
		if string(k.Value) == s {
			return k.Value
		}
	}
	return kindNormal
}

func (k productKind) label() string {
	for _, o := range productKinds {
		if o.Value == k {
			return o.Label
		}
	}
	return ""
}

func kindOf(p *catalog.Product) productKind {
	switch {
	case p.IsProcessed():
		return kindProcessed
	case p.MadeToOrder:
		return kindMadeToOrder
	}
	return kindNormal
}

// addMenu là dữ liệu menu "+ Thêm hàng ▾" (template "addmenu" ở layout.html): base là địa chỉ form thêm
// có sẵn "?" hoặc "&" ở cuối, loại hàng ghi tiếp sau.
func addMenu(base, label string) map[string]any {
	return map[string]any{"Base": base, "Label": label, "Kinds": productKinds}
}

type attrRow struct{ Name, Value string }

type unitRow struct{ Name, Side, Factor, Barcode, OldCodes string }

// matRow là một dòng bảng nguyên liệu: mã, tên (hiện dưới ô tìm), số lượng cho 1 đơn vị cơ bản.
// matRow là một dòng nguyên liệu: Qty là hệ số (specs/006-nhap-hang câu chuyện 6), Unit là đơn vị cơ bản của nguyên liệu.
type matRow struct{ Code, Name, Unit, Qty string }

// productForm là dữ liệu form thêm, sửa: chữ đúng như người dùng gõ (lưu lỗi thì vẽ lại y nguyên).
type productForm struct {
	ID     int64 // 0 = thêm mới
	Action string
	Title  string
	Kind   productKind
	Kinds  []kindOption
	// ReformURL vẽ lại form khi đổi ô Loại hàng (giữ chữ đã gõ, không ghi).
	ReformURL string
	Popup     bool
	Errors    catalog.FieldErrors
	Code      string
	Name      string
	Category  string
	Brand     string
	BaseUnit  string
	Barcode   string
	Weight    string
	Desc      string
	Family    string
	Mats      []matRow // hàng chế biến: một hoặc nhiều nguyên liệu (tiêu chí 4.18)
	MTO       bool
	Attrs     []attrRow
	Units     []unitRow
	OldCodes  []string
	// Phần trạng thái, mã của form sửa (câu chuyện 5): đang kinh doanh, mã mới đã gõ khi đổi mã lỗi, lời
	// báo khi xóa bị từ chối.
	Active      bool
	NewCode     string
	StatusError string
	// FamilyID khác 0: tên, nhóm, thương hiệu lấy theo nhóm cùng loại, chỉ đọc ở đây.
	FamilyID int64
	Images   imageSection
	Opts     formOptions
	// unitOldCodes: mã cũ của từng đơn vị đang lưu (hiện lại khi lưu lỗi; mã cũ không sửa ở form).
	unitOldCodes map[string]string
}

// imageSection là ô ảnh của form sửa (tiêu chí 4.10), nạp lại riêng khi tải lên, bỏ ảnh.
type imageSection struct {
	New       bool // ô ảnh của form thêm: ảnh giữ trong ô ẩn "image", lưu form thì gắn
	ProductID int64
	Images    []catalog.ImageRef
	Error     string
}

// formOptions là các tên đã có để gợi ý khi gõ (datalist).
type formOptions struct {
	Categories, Brands, Units, Attributes []string
}

// padRows cho bảng thuộc tính, đơn vị ít nhất 1 dòng (tiêu chí 4.15); thêm dòng bằng nút "+ Thêm …"
// ở trình duyệt.
func (f *productForm) padRows() {
	if len(f.Attrs) == 0 {
		f.Attrs = append(f.Attrs, attrRow{})
	}
	if len(f.Units) == 0 {
		f.Units = append(f.Units, unitRow{Side: string(units.BigBase)})
	}
	if len(f.Mats) == 0 {
		f.Mats = append(f.Mats, matRow{Qty: "1"}) // hệ số mặc định 1 (FR-414)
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
	f.Kinds = productKinds
	for i := range f.Mats { // tên lấy theo mã, không theo chữ gửi lên
		f.Mats[i].Name, f.Mats[i].Unit = "", ""
		if code := catalog.NormalizeCode(f.Mats[i].Code); code != "" {
			if m, err := catalog.GetProductByCode(r.Context(), s.DB, code); err == nil && m.DeletedAt == nil {
				f.Mats[i].Name, f.Mats[i].Unit = m.Name, m.BaseUnit
			}
		}
	}
	if msg := f.Errors["images"]; msg != "" {
		f.Images.Error = msg
	}
	if f.ID == 0 {
		f.ReformURL = "/products/new/form"
		f.Title = "Thêm " + strings.ToLower(f.Kind.label())
		if f.FamilyID != 0 {
			f.Title += " vào nhóm " + f.Family
		}
	} else {
		f.ReformURL = f.Action + "/form"
	}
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
		MTO: p.MadeToOrder, OldCodes: p.OldCodes, Kind: kindOf(p), Active: p.Status == catalog.StatusActive,
		Images: imageSection{ProductID: p.ID, Images: p.Images},
	}
	if p.FamilyID != nil {
		f.FamilyID = *p.FamilyID
	}
	for _, r := range p.Recipes {
		f.Mats = append(f.Mats, matRow{Code: r.MaterialCode, Name: r.MaterialName, Qty: catalog.DecimalText(r.Qty)})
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
	f.Family, f.MTO = v.Get("family"), v.Get("made_to_order") == "1"
	codes, qtys := v["material"], v["material_qty"]
	hasMat := false
	for i := 0; i < len(codes) || i < len(qtys); i++ {
		m := matRow{}
		if i < len(codes) {
			m.Code = codes[i]
		}
		if i < len(qtys) {
			m.Qty = qtys[i]
		}
		f.Mats = append(f.Mats, m)
		hasMat = hasMat || strings.TrimSpace(m.Code) != ""
	}
	// Loại hàng quyết định (FR-039): hàng thường, hàng đặt bỏ qua nguyên liệu gửi kèm. Không gửi loại (form
	// cũ, gửi thẳng) thì lấy theo dữ liệu gửi lên.
	switch {
	case v.Has("kind"):
		f.Kind = parseKind(v.Get("kind"))
		f.MTO = f.Kind == kindMadeToOrder
	case hasMat:
		f.Kind = kindProcessed
	case f.MTO:
		f.Kind = kindMadeToOrder
	default:
		f.Kind = kindNormal
	}
	if f.Kind == kindProcessed && !hasMat {
		fe["material"] = "hàng chế biến cần mã nguyên liệu và số nguyên liệu cho 1 đơn vị cơ bản"
	}
	in := catalog.ProductInput{Code: f.Code, Name: f.Name, CategoryPath: f.Category, Brand: f.Brand, BaseUnit: f.BaseUnit,
		Barcode: f.Barcode, Description: strings.TrimSpace(f.Desc), FamilyCode: f.Family,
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
	if f.ID == 0 { // form thêm: ảnh đã tải giữ trong ô ẩn (tiêu chí 4.16)
		f.Images = imageSection{New: true, Images: postedImages(v["image"])}
		in.Images = f.Images.Images
		if len(in.Images) != len(v["image"]) {
			fe["images"] = "có ảnh sai dạng: tải lại ảnh"
		}
	}
	in.WeightKg = num("weight_kg", f.Weight)
	if f.Kind == kindProcessed { // hàng thường, hàng đặt bỏ qua nguyên liệu gửi kèm (FR-039)
		for _, m := range f.Mats {
			code, qty := catalog.NormalizeCode(m.Code), strings.TrimSpace(m.Qty)
			switch {
			case code == "" && qty == "":
				continue // dòng trống
			case code == "":
				fe["material"] = "có số lượng mà thiếu mã nguyên liệu"
				continue
			}
			in.Materials = append(in.Materials, catalog.MaterialLine{Code: code, Qty: num("material", qty)})
		}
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
	f := &productForm{Action: "/products", Kind: parseKind(r.URL.Query().Get("kind")), Images: imageSection{New: true}}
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
	f := &productForm{Action: "/products"}
	in, fe := formFromRequest(r, f)
	if fid := r.PostForm.Get("family_id"); fid != "" {
		f.FamilyID, _ = strconv.ParseInt(fid, 10, 64)
	}
	for _, im := range in.Images {
		if s.Images == nil || !s.Images.Has(im.Key) {
			fe["images"] = "ảnh không có trong kho ảnh: tải lại ảnh"
		}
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

// editFormBase là phần form sửa không đến từ chữ gửi lên: địa chỉ, tiêu đề, nhóm cùng loại, mã cũ, ảnh.
func editFormBase(p *catalog.Product) *productForm {
	base := formFromProduct(p)
	f := &productForm{ID: p.ID, Action: base.Action, Title: base.Title, FamilyID: base.FamilyID, OldCodes: p.OldCodes, Images: base.Images,
		Active:       base.Active,
		unitOldCodes: map[string]string{}}
	for _, u := range p.Units {
		f.unitOldCodes[u.Unit] = strings.Join(u.OldCodes, ", ")
	}
	return f
}

// materialLimit: số gợi ý nguyên liệu tối đa (tiêu chí 4.17).
const materialLimit = 10

// materialOptions gợi ý nguyên liệu cho ô tìm ở form hàng chế biến (tiêu chí 4.17): hàng khớp chữ gõ,
// bỏ hàng chế biến (chế biến một bước), hàng exclude (chính hàng đang sửa). Ô tìm gửi chữ gõ ở tham số
// "material" (tên ô), gọi thẳng thì "q".
func (s *Server) materialOptions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	text := strings.TrimSpace(q.Get("q"))
	if text == "" {
		text = strings.TrimSpace(q.Get("material"))
	}
	exclude, _ := strconv.ParseInt(q.Get("exclude"), 10, 64)
	var opts []catalog.Hit
	if text != "" {
		// Hàng ngừng kinh doanh vẫn làm nguyên liệu được (lưu cũng nhận), nên tìm mọi hàng chưa xóa.
		hits, err := catalog.Search(r.Context(), s.DB, catalog.SearchQuery{Text: text, ExcludeUsersOf: exclude,
			Status: catalog.FilterAll, Limit: materialLimit + 1})
		if err != nil {
			s.serverError(w, "tìm nguyên liệu", err)
			return
		}
		for _, h := range hits {
			if h.ID != exclude && len(opts) < materialLimit {
				opts = append(opts, h)
			}
		}
	}
	s.renderBlock(w, r, http.StatusOK, "product_form", "matopts", "", map[string]any{"Text": text, "Hits": opts})
}

// productReform vẽ lại form khi đổi ô Loại hàng (tiêu chí 4.13): chữ đã gõ giữ nguyên, không báo lỗi, không
// ghi gì.
func (s *Server) productReform(w http.ResponseWriter, r *http.Request) {
	f := &productForm{Action: "/products"}
	var p *catalog.Product
	if r.PathValue("id") != "" {
		var ok bool
		if p, ok = s.productFor(w, r); !ok {
			return
		}
		f = editFormBase(p)
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "form sai", http.StatusBadRequest)
		return
	}
	formFromRequest(r, f)
	if p != nil {
		f.Code = p.Code
	} else if fid := r.PostForm.Get("family_id"); fid != "" {
		f.FamilyID, _ = strconv.ParseInt(fid, 10, 64)
	}
	f.padRows()
	s.renderForm(w, r, http.StatusOK, f)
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
	f := editFormBase(p)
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

// maxImageUpload: một lần chọn tối đa MaxImages ảnh 10 MB, cộng phần đầu của form nhiều phần.
const maxImageUpload = catalog.MaxImages*images.MaxBytes + 1<<20

// readUploads đọc các tệp ở trường "image" (chọn nhiều ảnh một lần, tiêu chí 4.16), kiểm, thu nhỏ, cất vào
// kho. have cho số ảnh đã có (đọc sau khi đọc form): quá catalog.MaxImages thì tệp dư báo lỗi. Tệp sai báo lỗi theo tên tệp,
// tệp đúng vẫn nhận. Cất tệp trước khi ghi hàng: ghi lỗi thì tệp nằm thừa trong kho, vô hại (khóa là băm
// nội dung, lần tải lại dùng lại đúng tệp đó).
func (s *Server) readUploads(w http.ResponseWriter, r *http.Request, have func() int) (refs []catalog.ImageRef, errs []string, err error) {
	if s.Images == nil {
		return nil, []string{"chưa có kho ảnh"}, nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImageUpload)
	if perr := r.ParseMultipartForm(8 << 20); perr != nil { // phần dư ra tệp tạm, máy chủ tự dọn
		var tooBig *http.MaxBytesError
		if errors.As(perr, &tooBig) {
			return nil, []string{images.ErrTooBig.Error()}, nil
		}
		return nil, []string{"chưa chọn ảnh"}, nil
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		return nil, []string{"chưa chọn ảnh"}, nil
	}
	n := have()
	for _, fh := range files {
		if n+len(refs) >= catalog.MaxImages {
			errs = append(errs, fh.Filename+": "+catalog.ErrTooManyImages.Error())
			continue
		}
		if fh.Size > images.MaxBytes {
			errs = append(errs, fh.Filename+": "+images.ErrTooBig.Error())
			continue
		}
		file, oerr := fh.Open()
		if oerr != nil {
			return nil, nil, oerr
		}
		data, rerr := io.ReadAll(file)
		file.Close()
		if rerr != nil {
			return nil, nil, rerr
		}
		img, perr := images.Process(data)
		if perr != nil {
			errs = append(errs, fh.Filename+": "+perr.Error())
			continue
		}
		if err := s.Images.Put(img); err != nil {
			return nil, nil, err
		}
		refs = append(refs, catalog.ImageRef{Key: img.Key, Width: img.Width, Height: img.Height})
	}
	return refs, errs, nil
}

// imageUpload thêm ảnh tải lên cho hàng đang sửa (tiêu chí 4.10, 4.16): trả lại ô ảnh; lỗi (sai loại, quá
// lớn, quá số ảnh) hiện ngay ô ảnh. Không nhận được ảnh nào thì mã 422.
func (s *Server) imageUpload(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	refs, errs, err := s.readUploads(w, r, func() int { return len(p.Images) })
	if err != nil {
		s.serverError(w, "cất ảnh", err)
		return
	}
	if len(refs) == 0 {
		sec := imageSection{ProductID: p.ID, Images: p.Images, Error: strings.Join(errs, "; ")}
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "product_form", "images", "", sec)
		return
	}
	s.imagesChanged(w, r, p.ID, func() string { return strings.Join(errs, "; ") }, func(tx pgx.Tx) error {
		for _, ref := range refs {
			err := catalog.AddImage(r.Context(), tx, op(r), p.ID, ref)
			if errors.Is(err, catalog.ErrTooManyImages) { // người khác vừa tải thêm cùng lúc
				errs = append(errs, err.Error())
				return nil
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// parseImageRef đọc ô ẩn ảnh của form thêm: "khóa:rộng:cao".
func parseImageRef(v string) (catalog.ImageRef, bool) {
	parts := strings.Split(v, ":")
	if len(parts) != 3 || !images.ValidKey(parts[0]) {
		return catalog.ImageRef{}, false
	}
	wd, err1 := strconv.Atoi(parts[1])
	ht, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || wd <= 0 || ht <= 0 {
		return catalog.ImageRef{}, false
	}
	return catalog.ImageRef{Key: parts[0], Width: wd, Height: ht}, true
}

// postedImages đọc các ảnh đã tải ở form thêm (ô ẩn "image"); bỏ ô sai dạng, bỏ trùng.
func postedImages(vals []string) []catalog.ImageRef {
	var out []catalog.ImageRef
	seen := map[string]bool{}
	for _, v := range vals {
		if ref, ok := parseImageRef(v); ok && !seen[ref.Key] {
			seen[ref.Key] = true
			out = append(out, ref)
		}
	}
	return out
}

// newImageUpload: ô ảnh của form thêm (tiêu chí 4.16). Ảnh cất vào kho, chưa gắn hàng nào; trả lại ô ảnh
// gồm ảnh đã có (gửi kèm) và ảnh mới, lưu form thì gắn.
func (s *Server) newImageUpload(w http.ResponseWriter, r *http.Request) {
	refs, errs, err := s.readUploads(w, r, func() int { return len(postedImages(r.MultipartForm.Value["image"])) })
	if err != nil {
		s.serverError(w, "cất ảnh", err)
		return
	}
	if r.MultipartForm == nil {
		// Không đọc được form (vd quá lớn): không có ô ẩn ảnh đã tải để vẽ lại, nên giữ nguyên ô ảnh, báo bằng
		// lời báo nhanh.
		triggerEvent(w, "notice", strings.Join(errs, "; "))
		w.Header().Set("HX-Reswap", "none")
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	have := postedImages(r.MultipartForm.Value["image"])
	sec := imageSection{New: true, Images: postedImages(append(refsText(have), refsText(refs)...)), Error: strings.Join(errs, "; ")}
	status := http.StatusOK
	if len(refs) == 0 && len(errs) > 0 {
		status = http.StatusUnprocessableEntity
	}
	s.renderBlock(w, r, status, "product_form", "images", "", sec)
}

func refsText(refs []catalog.ImageRef) []string {
	var out []string
	for _, x := range refs {
		out = append(out, fmt.Sprintf("%s:%d:%d", x.Key, x.Width, x.Height))
	}
	return out
}

// newImageRemove bỏ một ảnh khỏi ô ảnh của form thêm (chưa gắn hàng nào nên không ghi gì).
func (s *Server) newImageRemove(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "form sai", http.StatusBadRequest)
		return
	}
	key := r.URL.Query().Get("key")
	var left []catalog.ImageRef
	for _, x := range postedImages(r.PostForm["image"]) {
		if x.Key != key {
			left = append(left, x)
		}
	}
	s.renderBlock(w, r, http.StatusOK, "product_form", "images", "", imageSection{New: true, Images: left})
}

func (s *Server) imageDelete(w http.ResponseWriter, r *http.Request) {
	p, ok := s.productFor(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	s.imagesChanged(w, r, p.ID, func() string { return "" }, func(tx pgx.Tx) error { return catalog.RemoveImage(r.Context(), tx, op(r), p.ID, key) })
}

// imagesChanged ghi thay đổi ảnh rồi trả ô ảnh mới; báo danh sách nạp lại (ảnh nhỏ) mà không đóng popup.
func (s *Server) imagesChanged(w http.ResponseWriter, r *http.Request, id int64, msg func() string, fn func(pgx.Tx) error) {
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
	s.renderBlock(w, r, http.StatusOK, "product_form", "images", "", imageSection{ProductID: id, Images: p.Images, Error: msg()})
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
