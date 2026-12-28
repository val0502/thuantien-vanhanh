package catalog

import (
	"math/big"
	"sort"
	"strings"

	"thuantien/internal/money"
	"thuantien/internal/units"
)

// ProductInput là một hàng mô tả bằng tên (nhóm, thương hiệu, đơn vị, thuộc tính, mã), như người
// dùng gõ hoặc như một dòng file mẫu. SaveProduct là đường ghi duy nhất từ ProductInput xuống cơ sở
// dữ liệu, dùng chung cho nhập file và màn hình thêm, sửa.
type ProductInput struct {
	Code         string
	Name         string
	CategoryPath string
	Brand        string
	BaseUnit     string
	Barcode      string
	WeightKg     *big.Rat
	Description  string
	Images       []ImageRef // ảnh đã có trong kho (nhập file: link đã chép về; FR-038)
	FamilyCode   string
	Attributes   []Attr
	Units        []UnitInput
	OldCodes     []string
	Materials    []MaterialLine // hàng chế biến: một hoặc nhiều nguyên liệu (FR-012)
	MadeToOrder  bool
	Active       bool
	// Prices: giá trong file nhập (specs/002-ban-hang-tai-quay contracts/mau-nhap-gia.md). nil = không
	// đụng tới giá (màn hình sửa hàng, file không có cột giá).
	Prices *PriceInput
	// Keep: trường lấy lại từ hàng đang có khi nhập (file không có cột đó; specs/001 câu chuyện 2 mục đổi từ 010).
	Keep map[Keep]bool
}

// Keep là một trường có thể giữ nguyên khi nhập file thiếu cột.
type Keep string

const (
	KeepBrand        Keep = "brand"
	KeepBarcode      Keep = "barcode"
	KeepWeight       Keep = "weight"
	KeepAttributes   Keep = "attributes"
	KeepFamily       Keep = "family"
	KeepMaterials    Keep = "materials"
	KeepMadeToOrder  Keep = "made_to_order"
	KeepActive       Keep = "active"
	KeepDescription  Keep = "description"
	KeepOldCodes     Keep = "old_codes"
	KeepUnits        Keep = "units"          // cả đơn vị quy đổi (file không có cột Đơn vị), kèm giá các đơn vị đó
	KeepUnitBarcode  Keep = "unit_barcode"   // mã vạch của đơn vị cùng tên
	KeepUnitOldCodes Keep = "unit_old_codes" // mã cũ của đơn vị cùng tên
)

// KeepFrom trả in với các trường in.Keep lấy từ old (bản đang có của cùng hàng).
func (in ProductInput) KeepFrom(old ProductInput) ProductInput {
	k := in.Keep
	if k[KeepBrand] {
		in.Brand = old.Brand
	}
	if k[KeepBarcode] {
		in.Barcode = old.Barcode
	}
	if k[KeepWeight] {
		in.WeightKg = old.WeightKg
	}
	if k[KeepAttributes] {
		in.Attributes = old.Attributes
	}
	if k[KeepFamily] {
		in.FamilyCode = old.FamilyCode
	}
	if k[KeepMaterials] {
		in.Materials = old.Materials
	}
	if k[KeepMadeToOrder] {
		in.MadeToOrder = old.MadeToOrder
	}
	if k[KeepActive] {
		in.Active = old.Active
	}
	if k[KeepDescription] {
		in.Description = old.Description
	}
	if k[KeepOldCodes] {
		in.OldCodes = old.OldCodes
	}
	if k[KeepUnits] {
		in.Units = old.Units
		if in.Prices != nil && old.Prices != nil {
			units := map[string]PriceCell{}
			for u, c := range in.Prices.Units {
				units[u] = c
			}
			for _, u := range old.Units {
				if _, ok := units[u.Unit]; !ok {
					units[u.Unit] = old.Prices.Units[u.Unit]
				}
			}
			in.Prices.Units = units
		}
	} else if k[KeepUnitBarcode] || k[KeepUnitOldCodes] {
		was := map[string]UnitInput{}
		for _, u := range old.Units {
			was[u.Unit] = u
		}
		units := append([]UnitInput(nil), in.Units...)
		for i, u := range units {
			if o, ok := was[u.Unit]; ok {
				if k[KeepUnitBarcode] {
					units[i].Barcode = o.Barcode
				}
				if k[KeepUnitOldCodes] {
					units[i].OldCodes = o.OldCodes
				}
			}
		}
		in.Units = units
	}
	in.Keep = nil
	return in
}

// PriceCell là giá lẻ, giá sàn của một đơn vị bán (nil = chưa có giá / không giới hạn).
type PriceCell struct {
	Price, Floor *int64
}

// Prices là giá lẻ của một hàng: đơn vị cơ bản, từng đơn vị quy đổi (theo tên), dấu cho bán dưới giá sàn.
type Prices struct {
	Base            PriceCell
	Units           map[string]PriceCell
	AllowBelowFloor bool
}

// PriceInput là giá đọc từ file. Has*: file có cột đó; cột không có thì giữ giá đang có.
type PriceInput struct {
	Prices
	HasPrice, HasFloor, HasAllow bool
}

// Cell trả giá của đơn vị unit (base là tên đơn vị cơ bản).
func (p Prices) Cell(base, unit string) PriceCell {
	if unit == base {
		return p.Base
	}
	return p.Units[unit]
}

// current trả giá đang có để so với giá mới của hàng có đơn vị cơ bản newBase: đổi đơn vị cơ bản thì giá
// đơn vị cơ bản cũ không còn (tiêu chí 1.7, SaveProduct xóa nó).
func (p Prices) current(oldBase, newBase string) Prices {
	if oldBase != newBase {
		p.Base = PriceCell{}
	}
	return p
}

// merge trả giá sau khi áp in lên giá đang có cur: cột file không có thì giữ cur.
func (in PriceInput) merge(cur PriceCell, n PriceCell) PriceCell {
	out := cur
	if in.HasPrice {
		out.Price = n.Price
	}
	if in.HasFloor {
		out.Floor = n.Floor
	}
	return out
}

// MaterialLine là một nguyên liệu của hàng chế biến: mã và số đơn vị cơ bản nguyên liệu cho 1 đơn vị
// cơ bản hàng này.
type MaterialLine struct {
	Code string
	Qty  *big.Rat
}

// UnitInput là một đơn vị quy đổi mô tả bằng tên.
type UnitInput struct {
	Unit     string
	BigSide  units.BigSide
	Factor   *big.Rat
	Barcode  string
	OldCodes []string
}

// Normalize chuẩn hóa mã (in hoa), đơn vị (viết thường), tên (bỏ khoảng trắng thừa).
func (in *ProductInput) Normalize() {
	in.Code = NormalizeCode(in.Code)
	in.Name = NormalizeName(in.Name)
	if parts, err := SplitCategoryPath(in.CategoryPath); err == nil {
		in.CategoryPath = JoinCategoryPath(parts)
	}
	in.Brand = NormalizeName(in.Brand)
	in.BaseUnit = NormalizeUnitName(in.BaseUnit)
	in.Barcode = strings.TrimSpace(in.Barcode)
	in.FamilyCode = NormalizeCode(in.FamilyCode)
	for i := range in.Materials {
		in.Materials[i].Code = NormalizeCode(in.Materials[i].Code)
	}
	sort.SliceStable(in.Materials, func(i, j int) bool { return in.Materials[i].Code < in.Materials[j].Code })
	in.OldCodes = normalizeCodes(in.OldCodes)
	for i := range in.Attributes {
		in.Attributes[i].Name = NormalizeName(in.Attributes[i].Name)
		in.Attributes[i].Value = strings.TrimSpace(in.Attributes[i].Value)
	}
	for i := range in.Units {
		in.Units[i].Unit = NormalizeUnitName(in.Units[i].Unit)
		in.Units[i].Barcode = strings.TrimSpace(in.Units[i].Barcode)
		in.Units[i].OldCodes = normalizeCodes(in.Units[i].OldCodes)
	}
}

func normalizeCodes(cs []string) []string {
	var out []string
	for _, c := range cs {
		if c = NormalizeCode(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// Input đổi một hàng đã lưu sang ProductInput (để so khác, để xuất file).
func (p *Product) Input() ProductInput {
	in := ProductInput{
		Code: p.Code, Name: p.Name, CategoryPath: p.CategoryPath, Brand: p.Brand, BaseUnit: p.BaseUnit,
		Barcode: p.Barcode, WeightKg: p.WeightKg, Description: p.Description,
		Images: append([]ImageRef(nil), p.Images...), FamilyCode: p.FamilyCode,
		Attributes: append([]Attr(nil), p.Attributes...), OldCodes: append([]string(nil), p.OldCodes...),
		MadeToOrder: p.MadeToOrder, Active: p.Status == StatusActive,
		Prices: &PriceInput{Prices: p.Prices.clone(), HasPrice: true, HasFloor: true, HasAllow: true},
	}
	for _, u := range p.Units {
		in.Units = append(in.Units, UnitInput{Unit: u.Unit, BigSide: u.BigSide, Factor: u.Factor, Barcode: u.Barcode,
			OldCodes: append([]string(nil), u.OldCodes...)})
	}
	for _, r := range p.Recipes {
		in.Materials = append(in.Materials, MaterialLine{Code: r.MaterialCode, Qty: r.Qty})
	}
	return in
}

// FieldChange là một trường đổi, giá trị viết thành chữ để hiển thị.
type FieldChange struct {
	Field string // khóa trường, vd "weight_kg"
	Label string // tên trường hiển thị, vd "Trọng lượng (kg)"
	Old   string
	New   string
}

// Nhãn trường, trùng tên cột của file mẫu.
const (
	LabelName        = "Tên hàng"
	LabelCategory    = "Nhóm hàng"
	LabelBrand       = "Thương hiệu"
	LabelBaseUnit    = "Đơn vị cơ bản"
	LabelBarcode     = "Mã vạch"
	LabelWeight      = "Trọng lượng (kg)"
	LabelAttributes  = "Thuộc tính"
	LabelFamily      = "Mã nhóm cùng loại"
	LabelMaterial    = "Nguyên liệu"
	LabelMadeToOrder = "Hàng đặt"
	LabelActive      = "Đang kinh doanh"
	LabelImages      = "Hình ảnh"
	LabelDescription = "Mô tả"
	LabelOldCodes    = "Mã cũ"
	LabelUnits       = "Đơn vị quy đổi"
	LabelAllowBelow  = "Cho bán dưới giá sàn"
)

// Khóa trường giá trong FieldChange, trùng field của nhật ký giá (data-model.md "Nhật ký sửa giá").
const (
	FieldPricePrefix = "price:"
	FieldFloorPrefix = "floor_price:"
	FieldAllowBelow  = "allow_below_floor"
)

// IsPriceField: trường giá (ghi qua gói pricing, nhật ký product_unit_price; cần quyền edit_price).
func IsPriceField(field string) bool {
	return strings.HasPrefix(field, FieldPricePrefix) || strings.HasPrefix(field, FieldFloorPrefix) || field == FieldAllowBelow
}

// MoneyText viết giá: trống khi chưa có.
func MoneyText(v *int64) string {
	if v == nil {
		return ""
	}
	return money.Format(*v)
}

func (p Prices) clone() Prices {
	out := p
	if p.Units != nil {
		out.Units = make(map[string]PriceCell, len(p.Units))
		for k, v := range p.Units {
			out.Units[k] = v
		}
	}
	return out
}

func int64Eq(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// priceDiff liệt kê giá khác giữa old và new (new.Prices nil: không so). Đơn vị cơ bản trước, rồi theo
// thứ tự đơn vị quy đổi của new.
func priceDiff(old, new ProductInput, add func(field, label, o, n string)) {
	if new.Prices == nil {
		return
	}
	var cur Prices
	if old.Prices != nil {
		cur = old.Prices.Prices.current(old.BaseUnit, new.BaseUnit)
	}
	np := *new.Prices
	cmp := func(unit string, o, n PriceCell) {
		m := np.merge(o, n)
		if !int64Eq(o.Price, m.Price) {
			add(FieldPricePrefix+unit, "Giá lẻ ("+unit+")", MoneyText(o.Price), MoneyText(m.Price))
		}
		if !int64Eq(o.Floor, m.Floor) {
			add(FieldFloorPrefix+unit, "Giá sàn ("+unit+")", MoneyText(o.Floor), MoneyText(m.Floor))
		}
	}
	cmp(new.BaseUnit, cur.Base, np.Base)
	for _, u := range new.Units {
		cmp(u.Unit, cur.Units[u.Unit], np.Units[u.Unit])
	}
	if np.HasAllow && cur.AllowBelowFloor != np.AllowBelowFloor {
		add(FieldAllowBelow, LabelAllowBelow, yesNo(cur.AllowBelowFloor), yesNo(np.AllowBelowFloor))
	}
}

// Diff liệt kê các trường khác giữa old và new (cả hai đã Normalize). So giá trị, không so chữ: số so
// như số, tên nhóm, thương hiệu, thuộc tính không phân biệt hoa thường. Mã cũ chỉ tính phần thêm:
// mã cũ không bao giờ bỏ được (FR-018).
func Diff(old, new ProductInput) []FieldChange {
	var out []FieldChange
	add := func(field, label, o, n string) {
		out = append(out, FieldChange{Field: field, Label: label, Old: o, New: n})
	}
	if old.Name != new.Name {
		add("name", LabelName, old.Name, new.Name)
	}
	if !strings.EqualFold(old.CategoryPath, new.CategoryPath) {
		add("category", LabelCategory, old.CategoryPath, new.CategoryPath)
	}
	if !strings.EqualFold(old.Brand, new.Brand) {
		add("brand", LabelBrand, old.Brand, new.Brand)
	}
	if old.BaseUnit != new.BaseUnit {
		add("base_unit", LabelBaseUnit, old.BaseUnit, new.BaseUnit)
	}
	if old.Barcode != new.Barcode {
		add("barcode", LabelBarcode, old.Barcode, new.Barcode)
	}
	if !ratEqual(old.WeightKg, new.WeightKg) {
		add("weight_kg", LabelWeight, DecimalText(old.WeightKg), DecimalText(new.WeightKg))
	}
	if !attrsEqual(old.Attributes, new.Attributes) {
		add("attributes", LabelAttributes, AttrText(old.Attributes), AttrText(new.Attributes))
	}
	if old.FamilyCode != new.FamilyCode {
		add("family", LabelFamily, old.FamilyCode, new.FamilyCode)
	}
	if RecipeText(old.Materials) != RecipeText(new.Materials) {
		add("recipe", LabelMaterial, RecipeText(old.Materials), RecipeText(new.Materials))
	}
	if old.MadeToOrder != new.MadeToOrder {
		add("made_to_order", LabelMadeToOrder, yesNo(old.MadeToOrder), yesNo(new.MadeToOrder))
	}
	if old.Active != new.Active {
		add("status", LabelActive, yesNo(old.Active), yesNo(new.Active))
	}
	if ImagesText(old.Images) != ImagesText(new.Images) {
		add("images", LabelImages, ImagesText(old.Images), ImagesText(new.Images))
	}
	if old.Description != new.Description {
		add("description", LabelDescription, old.Description, new.Description)
	}
	if !unitsEqual(old, new) {
		add("units", LabelUnits, UnitsText(old), UnitsText(new))
	}
	if added := addedOldCodes(old, new); len(added) > 0 {
		all := allOldCodes(old)
		add("old_codes", LabelOldCodes, strings.Join(all, ", "), strings.Join(append(all, added...), ", "))
	}
	priceDiff(old, new, add)
	return out
}

// ImagesText viết danh sách ảnh theo thứ tự bằng khóa ảnh (so khác và nhật ký chỉ theo ảnh, không theo
// link: cùng ảnh chép từ link khác vẫn là cùng ảnh).
func ImagesText(imgs []ImageRef) string {
	keys := make([]string, len(imgs))
	for i, im := range imgs {
		keys[i] = im.Key
	}
	return strings.Join(keys, ", ")
}

func ratEqual(a, b *big.Rat) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Cmp(b) == 0
}

func attrsEqual(a, b []Attr) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i].Name, b[i].Name) || a[i].Value != b[i].Value {
			return false
		}
	}
	return true
}

func unitsEqual(a, b ProductInput) bool {
	if len(a.Units) != len(b.Units) {
		return false
	}
	for i := range a.Units {
		x, y := a.Units[i], b.Units[i]
		if x.Unit != y.Unit || x.BigSide != y.BigSide || !ratEqual(x.Factor, y.Factor) || x.Barcode != y.Barcode {
			return false
		}
	}
	return true
}

func allOldCodes(in ProductInput) []string {
	out := append([]string(nil), in.OldCodes...)
	for _, u := range in.Units {
		out = append(out, u.OldCodes...)
	}
	return out
}

func addedOldCodes(old, new ProductInput) []string {
	have := map[string]bool{}
	for _, c := range allOldCodes(old) {
		have[c] = true
	}
	var out []string
	for _, c := range allOldCodes(new) {
		if !have[c] {
			out = append(out, c)
			have[c] = true
		}
	}
	return out
}

// DecimalText viết số để hiển thị; nil là chữ trống.
func DecimalText(r *big.Rat) string {
	if r == nil {
		return ""
	}
	s, _ := units.FormatDecimal(r)
	return s
}

// AttrText viết thuộc tính dạng "KÍCH THƯỚC:20x40mm|ĐỘ DÀY:1.2mm".
func AttrText(as []Attr) string {
	parts := make([]string, 0, len(as))
	for _, a := range as {
		parts = append(parts, a.Name+":"+a.Value)
	}
	return strings.Join(parts, "|")
}

// RecipeText viết công thức, vd "TON-HS-PHANG-4D × 1; TON-HS-PHANG-3D × 0.2" (theo thứ tự đã có).
func RecipeText(lines []MaterialLine) string {
	parts := make([]string, 0, len(lines))
	for _, m := range lines {
		parts = append(parts, m.Code+" × "+DecimalText(m.Qty))
	}
	return strings.Join(parts, "; ")
}

// UnitsText viết các đơn vị quy đổi thành câu, vd "1 cây = 6 m".
func UnitsText(in ProductInput) string {
	parts := make([]string, 0, len(in.Units))
	for _, u := range in.Units {
		s := units.Conversion{Unit: u.Unit, BigSide: u.BigSide, Factor: u.Factor}.Sentence(in.BaseUnit)
		if u.Barcode != "" {
			s += " (mã vạch " + u.Barcode + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

func yesNo(b bool) string {
	if b {
		return "có"
	}
	return "không"
}
