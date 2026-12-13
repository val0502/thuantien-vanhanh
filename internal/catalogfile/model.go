// Package catalogfile đọc, ghi và kiểm mẫu nhập, xuất danh mục 2 trang (HH-09; hợp đồng
// specs/001-danh-muc-hang-hoa/contracts/mau-nhap-danh-muc.md). Gói này không viết SQL.
package catalogfile

import (
	"math/big"

	"thuantien/internal/catalog"
)

// Tên trang trong file.
const (
	SheetProducts = "HangHoa"
	SheetUnits    = "DonViQuyDoi"
)

// Tên cột trang HangHoa, theo thứ tự ghi ra.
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

// Tên cột trang DonViQuyDoi (Mã hàng, Mã vạch, Mã cũ dùng chung tên với trang HangHoa).
const (
	ColUnit    = "Đơn vị"
	ColBigUnit = "Đơn vị lớn"
	ColN       = "N"
)

var productColumns = []string{ColCode, ColName, ColCategory, ColBrand, ColBaseUnit, ColBarcode, ColWeight,
	ColAttributes, ColFamily, ColMaterial, ColMaterialQty, ColMadeToOrder, ColActive, ColImages, ColDescription, ColOldCodes}

var requiredProductColumns = []string{ColCode, ColName, ColCategory, ColBaseUnit}

var unitColumns = []string{ColCode, ColUnit, ColBigUnit, ColN, ColBarcode, ColOldCodes}

var requiredUnitColumns = []string{ColCode, ColUnit, ColBigUnit, ColN}

// File là nội dung một file mẫu đã đọc.
type File struct {
	Products []ProductRow
	Units    []UnitRow
	// ExtraColumns: cột không thuộc mẫu, bỏ qua và báo trong xem trước ("HangHoa: Ghi chú").
	ExtraColumns []string
	// Errors: dòng có ô sai dạng (đọc được phần còn lại của file).
	Errors []RowError
}

// ProductRow là một dòng trang HangHoa. Mã đã in hoa, đơn vị đã viết thường (quy tắc 0).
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

// UnitRow là một dòng trang DonViQuyDoi: "1 [BigUnit] = N [đơn vị còn lại]".
type UnitRow struct {
	Row         int
	ProductCode string
	Unit        string
	BigUnit     string
	N           *big.Rat
	Barcode     string
	OldCodes    []string
}

// RowError là một dòng lỗi và lý do.
type RowError struct {
	Sheet  string
	Row    int
	Code   string // mã hàng của dòng (trang DonViQuyDoi: mã hàng mà đơn vị thuộc về)
	Reason string
}
