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

var productColumns = []string{ColCode, ColName, ColCategory, ColBrand, ColBaseUnit, ColBarcode, ColWeight,
	ColAttributes, ColFamily, ColMaterial, ColMaterialQty, ColMadeToOrder, ColActive, ColImages, ColDescription, ColOldCodes}

var unitColumns = []string{ColUnit, ColBigUnit, ColN, ColUnitBarcode, ColUnitOldCodes}

// allColumns là mọi cột theo thứ tự ghi ra.
var allColumns = append(append([]string(nil), productColumns...), unitColumns...)

// requiredColumns có dấu * ở tiêu đề khi ghi.
var requiredColumns = []string{ColCode, ColName, ColCategory, ColBaseUnit}

// File là nội dung một file mẫu đã đọc.
type File struct {
	Products []ProductRow
	Units    []UnitRow
	// Materials: nguyên liệu thứ hai trở đi của hàng chế biến, mỗi cái một dòng cùng Mã hàng (nguyên liệu
	// đầu ghi ở dòng hàng; sửa 15/12/2026).
	Materials []MaterialRow
	// ExtraColumns: cột không thuộc mẫu, bỏ qua và báo trong xem trước ("Ghi chú").
	ExtraColumns []string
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
