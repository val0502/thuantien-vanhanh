package catalog

import (
	"errors"
	"math/big"
	"sort"
	"strings"
	"time"

	"thuantien/internal/textnorm"
	"thuantien/internal/units"
)

// ErrNotFound: không có hàng.
var ErrNotFound = errors.New("không có hàng này")

// Status là trạng thái kinh doanh (data-model.md products.status). "Đã xóa" nằm riêng ở DeletedAt.
type Status string

const (
	StatusActive       Status = "active"
	StatusDiscontinued Status = "discontinued"
)

// ImageRef là một ảnh của hàng (FR-038; data-model.md images, product_images).
type ImageRef struct {
	Key           string // khóa ảnh trong kho (SHA-256 nội dung gốc)
	SourceURL     string // link gốc khi chép từ ngoài; rỗng khi tải lên từ máy hoặc chưa biết
	Width, Height int    // cỡ bản lớn
}

// Product là một hàng đầy đủ (FR-001; data-model.md products và các bảng con).
type Product struct {
	ID           int64
	Code         string // in hoa
	Name         string
	CategoryID   int64
	CategoryPath string // "SẮT THÉP>>SẮT HỘP"
	BrandID      *int64
	Brand        string
	BaseUnitID   int64
	BaseUnit     string   // viết thường
	WeightKg     *big.Rat // kg trên 1 đơn vị cơ bản; nil = chưa có
	Description  string
	Images       []ImageRef // theo thứ tự; ảnh 1 hiện ở danh sách
	FamilyID     *int64
	FamilyCode   string
	Barcode      string // mã vạch của đơn vị cơ bản
	OldCodes     []string
	Attributes   []Attr // theo thứ tự hiển thị
	Units        []ProductUnit
	Recipes      []Recipe // hàng chế biến: theo mã nguyên liệu
	MadeToOrder  bool
	Status       Status
	Prices       Prices // giá lẻ (specs/002-ban-hang-tai-quay); sửa qua gói pricing hoặc nhập file
	DeletedAt    *time.Time
	DeletedBy    string
}

// Attr là một thuộc tính của hàng (data-model.md product_attributes).
type Attr struct {
	AttributeID int64
	Name        string
	Value       string
}

// ProductUnit là một đơn vị quy đổi của hàng (data-model.md product_units).
type ProductUnit struct {
	ID       int64
	UnitID   int64
	Unit     string
	BigSide  units.BigSide
	Factor   *big.Rat
	Barcode  string
	OldCodes []string // mã KiotViet của đơn vị (kind kiotviet_unit)
}

// Conversion đổi sang kiểu của gói units.
func (u ProductUnit) Conversion() units.Conversion {
	return units.Conversion{Unit: u.Unit, BigSide: u.BigSide, Factor: u.Factor}
}

// Sentence là câu quy đổi, vd "1 cây = 6 m".
func (u ProductUnit) Sentence(base string) string { return u.Conversion().Sentence(base) }

// Recipe là công thức chế biến (data-model.md product_recipes).
type Recipe struct {
	MaterialID   int64
	MaterialCode string
	MaterialName string
	Qty          *big.Rat // đơn vị cơ bản nguyên liệu cho 1 đơn vị cơ bản hàng này
}

// UnitSet là mọi đơn vị của hàng, để quy đổi qua gói units (FR-008).
func (p *Product) UnitSet() units.Set {
	s := units.Set{Base: p.BaseUnit}
	for _, u := range p.Units {
		s.Others = append(s.Others, u.Conversion())
	}
	return s
}

// IsProcessed cho biết hàng là hàng chế biến.
func (p *Product) IsProcessed() bool { return len(p.Recipes) > 0 }

// AttrSignature là chuỗi chuẩn hóa toàn bộ thuộc tính (sắp theo tên, không dấu, chữ thường), để
// kiểm trùng trong nhóm cùng loại (data-model.md products.attr_signature, FR-011).
func AttrSignature(attrs []Attr) string {
	parts := make([]string, 0, len(attrs))
	for _, a := range attrs {
		parts = append(parts, textnorm.Fold(a.Name)+"="+textnorm.Fold(a.Value))
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

// SearchText là chữ để tìm: tên và giá trị thuộc tính, không dấu (data-model.md products.search_text).
func SearchText(name string, attrs []Attr) string {
	parts := []string{name}
	for _, a := range attrs {
		parts = append(parts, a.Value)
	}
	return textnorm.Fold(strings.Join(parts, " "))
}
