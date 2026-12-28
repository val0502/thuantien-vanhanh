// Package catalogfile đọc, ghi và kiểm mẫu nhập, xuất danh mục 2 trang (HH-09; hợp đồng
// specs/001-danh-muc-hang-hoa/contracts/mau-nhap-danh-muc.md). Gói này không viết SQL.
package catalogfile

import (
	"math/big"

	"thuantien/internal/catalog"
)

// SheetProducts là tên trang khi ghi file (mẫu một trang; khi đọc, tên trang không quan trọng).
const SheetProducts = "HangHoa"

// Tên cột thông tin hàng, theo thứ tự ghi ra.
const (
	ColCode        = "Mã hàng"
	ColName        = "Tên hàng"
	ColCategory    = "Nhóm hàng"
	ColBrand       = "Thương hiệu"
	ColBaseUnit    = "Đơn vị cơ bản"
	ColBarcode     = "Mã vạch"
	ColWeight      = "Trọng lượng (kg)"
	ColAttributes  = "Thuộc tính"
	ColFamily      = "Mã nhóm cùng loại"
	ColMaterial    = "Nguyên liệu"
	ColMaterialQty = "Số lượng nguyên liệu"
	ColMadeToOrder = "Hàng đặt"
	ColActive      = "Đang kinh doanh"
	ColImages      = "Hình ảnh"
	ColDescription = "Mô tả"
	ColOldCodes    = "Mã cũ"
)

// Tên cột đơn vị quy đổi (một dòng một đơn vị, cùng Mã hàng). Mã vạch, mã cũ của đơn vị ở cột riêng
// để chép nguyên dòng hàng xuống dòng đơn vị không lẫn.
const (
	ColUnit         = "Đơn vị"
	ColBigUnit      = "Đơn vị lớn"
	ColN            = "N"
	ColUnitBarcode  = "Mã vạch đơn vị"
	ColUnitOldCodes = "Mã cũ đơn vị"
)

// Cột giá (specs/002-ban-hang-tai-quay contracts/mau-nhap-gia.md): ở dòng hàng là giá đơn vị cơ bản, ở
// dòng đơn vị là giá đơn vị đó. Cho bán dưới giá sàn là của cả hàng (ghi ở dòng hàng).
const (
	ColPrice      = "Giá lẻ"
	ColFloor      = "Giá sàn"
	ColAllowBelow = "Cho bán dưới giá sàn"
)

// PriceColumns cho biết file có cột giá nào. Cột không có thì nhập không đổi giá đang có.
type PriceColumns struct {
	Price, Floor, Allow bool
}

// AllPriceColumns: file có đủ ba cột giá (file xuất, file mẫu để điền).
var AllPriceColumns = PriceColumns{Price: true, Floor: true, Allow: true}

// Any: có ít nhất một cột giá.
func (pc PriceColumns) Any() bool { return pc.Price || pc.Floor || pc.Allow }

// columns trả tên các cột giá có, theo thứ tự ghi.
func (pc PriceColumns) columns() []string {
	var out []string
	for _, c := range []struct {
		on   bool
		name string
	}{{pc.Price, ColPrice}, {pc.Floor, ColFloor}, {pc.Allow, ColAllowBelow}} {
		if c.on {
			out = append(out, c.name)
		}
	}
	return out
}

var productColumns = []string{ColCode, ColName, ColCategory, ColBrand, ColBaseUnit, ColBarcode, ColWeight,
	ColAttributes, ColFamily, ColMaterial, ColMaterialQty, ColMadeToOrder, ColActive, ColImages, ColDescription, ColOldCodes}

var unitColumns = []string{ColUnit, ColBigUnit, ColN, ColUnitBarcode, ColUnitOldCodes}

var priceColumns = AllPriceColumns.columns()

// allColumns là mọi cột theo thứ tự ghi ra (cột giá cuối cùng, chỉ ghi các cột File.PriceColumns có).
var allColumns = append(append(append([]string(nil), productColumns...), unitColumns...), priceColumns...)

// requiredColumns có dấu * ở tiêu đề khi ghi.
var requiredColumns = []string{ColCode, ColName, ColCategory, ColBaseUnit}

// keepIfMissing: cột không bắt buộc → trường giữ nguyên khi file không có cột đó (specs/001 câu chuyện 2, mục đổi từ
// 010). Hình ảnh: ô trống đã giữ ảnh cũ (tiêu chí 2.14); giá: PriceColumns.
var keepIfMissing = map[string]catalog.Keep{
	ColBrand: catalog.KeepBrand, ColBarcode: catalog.KeepBarcode, ColWeight: catalog.KeepWeight,
	ColAttributes: catalog.KeepAttributes, ColFamily: catalog.KeepFamily, ColMaterial: catalog.KeepMaterials,
	ColMadeToOrder: catalog.KeepMadeToOrder, ColActive: catalog.KeepActive, ColDescription: catalog.KeepDescription,
	ColOldCodes: catalog.KeepOldCodes, ColUnit: catalog.KeepUnits, ColUnitBarcode: catalog.KeepUnitBarcode,
	ColUnitOldCodes: catalog.KeepUnitOldCodes,
}

// keepFields: các trường giữ nguyên của file f (nil khi file đủ cột).
func (f *File) keepFields() map[catalog.Keep]bool {
	if f.Columns == nil {
		return nil
	}
	var k map[catalog.Keep]bool
	for col, field := range keepIfMissing {
		if !f.Columns[col] {
			if k == nil {
				k = map[catalog.Keep]bool{}
			}
			k[field] = true
		}
	}
	return k
}

// File là nội dung một file mẫu đã đọc.
type File struct {
	Products []ProductRow
	Units    []UnitRow
	// PriceColumns: các cột giá có trong file (đọc), hoặc sẽ ghi (ghi).
	PriceColumns PriceColumns
	// Materials: nguyên liệu thứ hai trở đi của hàng chế biến, mỗi cái một dòng cùng Mã hàng (nguyên liệu
	// đầu ghi ở dòng hàng; sửa 15/12/2026).
	Materials []MaterialRow
	// ExtraColumns: cột không thuộc mẫu, bỏ qua và báo trong xem trước ("Ghi chú").
	ExtraColumns []string
	// Columns: cột của mẫu có trong file (đọc), hoặc sẽ ghi (ghi; luôn kèm cột bắt buộc). nil = đủ mọi cột.
	Columns map[string]bool
	// View, ViewCells: cột chỉ xem (không thuộc mẫu) ghi sau cùng ở dòng hàng; ViewCells[mã hàng][i] là ô cột View[i]
	// (chữ, số, time.Time; nil = trống). Chỉ dùng khi ghi; đọc lại thì thành ExtraColumns.
	View      []ViewCol
	ViewCells map[string][]any
	// Errors: dòng có ô sai dạng (đọc được phần còn lại của file).
	Errors []RowError
}

// ProductRow là một dòng hàng (dòng đầu của mỗi Mã hàng). Mã đã in hoa, đơn vị đã viết thường (quy tắc 0).
type ProductRow struct {
	Row          int // số dòng trong Excel
	Code         string
	Name         string
	CategoryPath string // đã chuẩn hóa "A>>B"
	Brand        string
	BaseUnit     string
	Barcode      string
	WeightKg     *big.Rat // nil = chưa có
	Attributes   []catalog.Attr
	FamilyCode   string
	MaterialCode string
	MaterialQty  *big.Rat
	MadeToOrder  bool
	Active       bool
	ImageURLs    []string
	Description  string
	OldCodes     []string
	// Giá đơn vị cơ bản (nil = chưa có giá / không giới hạn) và dấu cho bán dưới giá sàn.
	Price, Floor    *int64
	AllowBelowFloor bool
}

// UnitRow là một đơn vị quy đổi: "1 [BigUnit] = N [đơn vị còn lại]".
type UnitRow struct {
	Row         int
	ProductCode string
	Unit        string
	BigUnit     string
	N           *big.Rat
	Barcode     string
	OldCodes    []string
	Price       *int64 // giá lẻ đơn vị này (nil = chưa có giá)
	Floor       *int64 // giá sàn đơn vị này (nil = không giới hạn)
}

// MaterialRow là một nguyên liệu thêm của hàng ProductCode: Qty đơn vị cơ bản nguyên liệu Code cho 1
// đơn vị cơ bản hàng.
type MaterialRow struct {
	Row         int
	ProductCode string
	Code        string
	Qty         *big.Rat
}

// RowError là một dòng lỗi và lý do.
type RowError struct {
	Sheet  string
	Row    int
	Code   string // mã hàng của dòng (dòng đơn vị: mã hàng mà đơn vị thuộc về)
	Reason string
}

// ViewCol là một cột chỉ xem của file xuất từ danh sách hàng (Tồn, Giá vốn…).
type ViewCol struct {
	Label string
	Kind  ViewKind
}

// ViewKind là cách ghi ô cột chỉ xem.
type ViewKind int

const (
	ViewText ViewKind = iota
	ViewQty
	ViewMoney
	ViewDate
)
