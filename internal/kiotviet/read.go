// Package kiotviet đổi file "Danh sách sản phẩm" xuất từ KiotViet sang mẫu nhập của hệ thống
// (contracts/cong-cu-chuyen-doi.md; HH-09, FR-019 đến FR-023).
package kiotviet

import (
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Tên cột KiotViet cần có (contracts/cong-cu-chuyen-doi.md). Cột khác bỏ qua, gồm Mô tả (có giá vốn).
const (
	ColType       = "Loại hàng"
	ColCategory   = "Nhóm hàng(3 Cấp)"
	ColCode       = "Mã hàng"
	ColBarcode    = "Mã vạch"
	ColName       = "Tên hàng"
	ColBrand      = "Thương hiệu"
	ColUnit       = "ĐVT"
	ColBaseCode   = "Mã ĐVT Cơ bản"
	ColConversion = "Quy đổi"
	ColAttributes = "Thuộc tính"
	ColRelated    = "Mã HH Liên quan"
	ColImages     = "Hình ảnh (url1,url2...)"
	ColWeight     = "Trọng lượng"
	ColActive     = "Đang kinh doanh"
	ColComponents = "Hàng thành phần"
	// ColPrice: giá bán của dòng (đơn vị của dòng). Không bắt buộc; 0 = chưa có giá (specs/002 research R2).
	ColPrice = "Giá bán"
)

var requiredColumns = []string{ColType, ColCategory, ColCode, ColBarcode, ColName, ColBrand, ColUnit, ColBaseCode,
	ColConversion, ColAttributes, ColRelated, ColImages, ColWeight, ColActive, ColComponents}

// TypeCombo là "Loại hàng" của combo; công cụ đổi thành hàng chế biến.
const TypeCombo = "Combo - đóng gói"

// Row là một dòng KiotViet, giữ nguyên chữ (chỉ bỏ khoảng trắng đầu cuối); số đọc dạng thô.
type Row struct {
	Line       int // số dòng trong Excel
	Type       string
	Category   string
	Code       string
	Barcode    string
	Name       string
	Brand      string
	Unit       string
	BaseCode   string
	Conversion string
	Attributes string
	Related    string
	Images     string
	Weight     string
	Active     string
	Components string
	Price      string
}

// Read đọc trang đầu của file KiotViet. Thiếu cột thì báo đủ tên từng cột thiếu (tiêu chí 1.8).
func Read(r io.Reader) ([]Row, error) {
	x, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 64 << 20})
	if err != nil {
		return nil, fmt.Errorf("không đọc được file Excel: %w", err)
	}
	defer x.Close()
	sheets := x.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("file không có trang nào")
	}
	rows, err := x.GetRows(sheets[0], excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("đọc trang %s: %w", sheets[0], err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("file trống, không phải file danh sách sản phẩm KiotViet")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(h)] = i
	}
	var missing []string
	for _, c := range requiredColumns {
		if _, ok := col[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("không phải file danh sách sản phẩm KiotViet: thiếu cột %s", strings.Join(missing, ", "))
	}
	var out []Row
	for i, cells := range rows[1:] {
		get := func(c string) string {
			if j := col[c]; j < len(cells) {
				return strings.TrimSpace(cells[j])
			}
			return ""
		}
		r := Row{Line: i + 2, Type: get(ColType), Category: get(ColCategory), Code: get(ColCode), Barcode: get(ColBarcode),
			Name: get(ColName), Brand: get(ColBrand), Unit: get(ColUnit), BaseCode: get(ColBaseCode),
			Conversion: get(ColConversion), Attributes: get(ColAttributes), Related: get(ColRelated), Images: get(ColImages),
			Weight: get(ColWeight), Active: get(ColActive), Components: get(ColComponents)}
		if _, ok := col[ColPrice]; ok {
			r.Price = get(ColPrice)
		}
		if r == (Row{Line: r.Line}) {
			continue // dòng trống
		}
		out = append(out, r)
	}
	return out, nil
}
