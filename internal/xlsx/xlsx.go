// Package xlsx ghi một danh sách ra file Excel cho nút "Xuất Excel" (specs/010-bao-cao T12, FR-1008) [QT-05]:
// dòng ghi lọc ở đầu, dòng tiêu đề, rồi các dòng; tiền là số, ngày là ngày. Ghi luồng để 50.000 dòng không tốn bộ nhớ.
package xlsx

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/xuri/excelize/v2"
)

// MaxRows là số dòng tối đa một file (T12).
const MaxRows = 50000

// ErrTooMany: quá MaxRows dòng.
var ErrTooMany = errors.New("quá 50.000 dòng")

// Kind là kiểu cột.
type Kind int

const (
	Text  Kind = iota
	Money      // đồng, số nguyên, có dấu phân cách
	Qty        // số lượng, tối đa 3 số lẻ
	Date       // ngày (time.Time)
	Pct        // tỷ lệ (0.163 = 16,3%)
)

// Col là một cột.
type Col struct {
	Label string
	Kind  Kind
}

// Sheet là một danh sách để ghi. Giá trị ô: string, int, int64, float64, time.Time, nil (ô trống).
type Sheet struct {
	Name  string
	Notes []string
	Cols  []Col
	Rows  [][]any
}

// Write ghi s ra w dạng .xlsx.
func Write(w io.Writer, s Sheet) error {
	if len(s.Rows) > MaxRows {
		return ErrTooMany
	}
	x := excelize.NewFile()
	defer x.Close()
	name := s.Name
	if name == "" {
		name = "Danh sách"
	}
	if len([]rune(name)) > 31 { // giới hạn tên trang tính của Excel
		name = string([]rune(name)[:31])
	}
	if err := x.SetSheetName("Sheet1", name); err != nil {
		return err
	}
	head, err := x.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return err
	}
	note, err := x.NewStyle(&excelize.Style{Font: &excelize.Font{Italic: true, Color: "666666"}})
	if err != nil {
		return err
	}
	styles := map[Kind]int{}
	for k, fmtCode := range map[Kind]string{Money: "#,##0", Qty: "#,##0.###", Date: "dd/mm/yyyy", Pct: "0.0%"} {
		f := fmtCode
		if styles[k], err = x.NewStyle(&excelize.Style{CustomNumFmt: &f}); err != nil {
			return err
		}
	}
	sw, err := x.NewStreamWriter(name)
	if err != nil {
		return err
	}
	for i, c := range s.Cols {
		width := 14.0
		if c.Kind == Text {
			width = 28
		}
		if err := sw.SetColWidth(i+1, i+1, width); err != nil {
			return err
		}
	}
	row := 1
	put := func(cells []any) error {
		ref, _ := excelize.CoordinatesToCellName(1, row)
		row++
		return sw.SetRow(ref, cells)
	}
	for _, n := range s.Notes {
		if err := put([]any{excelize.Cell{StyleID: note, Value: n}}); err != nil {
			return err
		}
	}
	if len(s.Notes) > 0 {
		row++ // một dòng trống trước tiêu đề
	}
	hdr := make([]any, len(s.Cols))
	for i, c := range s.Cols {
		hdr[i] = excelize.Cell{StyleID: head, Value: c.Label}
	}
	if err := put(hdr); err != nil {
		return err
	}
	for _, r := range s.Rows {
		cells := make([]any, len(s.Cols))
		for i := range s.Cols {
			if i >= len(r) || r[i] == nil {
				continue
			}
			v := r[i]
			if t, ok := v.(time.Time); ok {
				// Ngày theo lịch của t (không đổi múi giờ): Excel lưu số ngày.
				v = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			}
			switch v.(type) {
			case string, int, int64, float64, time.Time:
			default:
				return fmt.Errorf("ô %d,%d: kiểu %T không ghi được", row, i+1, v)
			}
			cells[i] = excelize.Cell{StyleID: styles[s.Cols[i].Kind], Value: v}
		}
		if err := put(cells); err != nil {
			return err
		}
	}
	if err := sw.Flush(); err != nil {
		return err
	}
	return x.Write(w)
}
