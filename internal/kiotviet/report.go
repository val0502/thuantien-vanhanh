package kiotviet

import (
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Tên trang của báo cáo (contracts/cong-cu-chuyen-doi.md, FR-022).
const (
	SheetSummary     = "TongHop"
	SheetConversions = "QuyDoi"
	SheetUnits       = "DonVi"
	SheetCodes       = "DoiMa"
	SheetMadeToOrder = "NghiHangDat"
	SheetFixes       = "SuaTay"
	SheetErrors      = "Loi"
)

// WriteReport ghi báo cáo 7 trang.
func WriteReport(w io.Writer, rep *Report) error {
	x := excelize.NewFile()
	defer x.Close()
	if err := x.SetSheetName("Sheet1", SheetSummary); err != nil {
		return err
	}
	for _, sh := range []string{SheetConversions, SheetUnits, SheetCodes, SheetMadeToOrder, SheetFixes, SheetErrors} {
		if _, err := x.NewSheet(sh); err != nil {
			return err
		}
	}
	var err error
	put := func(sheet string, rows [][]any) {
		for i, r := range rows {
			if err != nil {
				return
			}
			cell, _ := excelize.CoordinatesToCellName(1, i+1)
			err = x.SetSheetRow(sheet, cell, &r)
		}
		if err == nil && len(rows) > 0 {
			err = x.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		}
	}
	s := rep.Summary
	summary := [][]any{
		{"Mục", "Số"},
		{"Số dòng đọc", s.Lines},
		{"Số hàng", s.Products},
		{"Hàng chế biến (từ combo)", s.Processed},
		{"Hàng có đơn vị quy đổi", s.ProductsWithUnits},
		{"Đơn vị quy đổi", s.UnitRows},
		{"Nhóm hàng", s.Categories},
		{"Nhóm cấp 1", s.TopCategories},
		{"Thương hiệu", s.Brands},
		{"Mã vạch", s.Barcodes},
		{"Nhóm cùng loại", s.Families},
		{"Dòng lỗi", len(rep.Errors)},
		{"Đơn vị chưa có giá lẻ", s.Unpriced},
	}
	put(SheetSummary, summary)
	// Danh sách đơn vị chưa có giá lẻ ngay dưới bảng số (giữ 7 trang như cũ).
	if len(rep.Unpriced) > 0 && err == nil {
		start := len(summary) + 2 // một dòng trống sau bảng số
		rows := [][]any{{"Đơn vị chưa có giá lẻ (Giá bán 0 hoặc trống trong KiotViet)"}, {"Mã hàng", "Đơn vị"}}
		for _, u := range rep.Unpriced {
			rows = append(rows, []any{u.Code, u.Unit})
		}
		for i, r := range rows {
			if err != nil {
				break
			}
			cell, _ := excelize.CoordinatesToCellName(1, start+i)
			err = x.SetSheetRow(SheetSummary, cell, &r)
		}
	}
	rows := [][]any{{"Mã hàng", "Đơn vị", "Mã KiotViet", "Quy đổi KiotViet", "Quy đổi mới", "Cách đổi"}}
	for _, c := range rep.Conversions {
		rows = append(rows, []any{c.Code, c.Unit, c.OldCode, c.KiotViet, c.Sentence, c.How})
	}
	put(SheetConversions, rows)
	rows = [][]any{{"Đơn vị", "Cách viết trong KiotViet", "Số hàng dùng"}}
	for _, u := range rep.Units {
		rows = append(rows, []any{u.Name, strings.Join(u.Spellings, ", "), u.Products})
	}
	put(SheetUnits, rows)
	rows = [][]any{{"Loại", "Mã KiotViet", "Mã mới"}}
	for _, c := range rep.CodeChanges {
		rows = append(rows, []any{c.Kind, c.Old, c.New})
	}
	put(SheetCodes, rows)
	rows = [][]any{{"Mã hàng có chữ \"theo đơn\" (xem có nên đánh dấu hàng đặt)"}}
	for _, c := range rep.MadeToOrder {
		rows = append(rows, []any{c})
	}
	put(SheetMadeToOrder, rows)
	rows = [][]any{{"Dòng", "Loại", "Mã", "Cũ", "Mới", "Đã áp", "Kết quả", "Ghi chú"}}
	for _, f := range rep.Fixes {
		rows = append(rows, []any{f.Line, f.Kind, f.Code, f.Old, f.New, map[bool]string{true: "có", false: "KHÔNG"}[f.Applied], f.Note, f.Comment})
	}
	put(SheetFixes, rows)
	rows = [][]any{{"Dòng KiotViet", "Mã", "Lý do"}}
	for _, e := range rep.Errors {
		rows = append(rows, []any{e.Line, e.Code, e.Reason})
	}
	put(SheetErrors, rows)
	if err != nil {
		return fmt.Errorf("ghi báo cáo: %w", err)
	}
	return x.Write(w)
}
