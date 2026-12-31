package kiotviet

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ColCustDebt: cột nợ hiện tại của file khách KiotViet (đặc tả 011 câu chuyện 2.2).
const ColCustDebt = "Nợ cần thu hiện tại"

// CustomerDebt là nợ hiện tại của một khách theo file KiotViet.
type CustomerDebt struct {
	Line int
	Code string
	Debt int64
}

var (
	debtThousands = regexp.MustCompile(`^-?[0-9]{1,3}(\.[0-9]{3})+$`) // chữ có dấu chấm nghìn: 1.250.000
	debtRaw       = regexp.MustCompile(`^-?[0-9]+(\.0+)?$`)           // ô số: 1250000 (đuôi .0 được)
)

// parseDebt đọc số đồng nguyên; số lẻ, chữ lạ: false.
func parseDebt(s string) (int64, bool) {
	switch {
	case debtThousands.MatchString(s):
		s = strings.ReplaceAll(s, ".", "")
	case debtRaw.MatchString(s):
		s, _, _ = strings.Cut(s, ".")
	default:
		return 0, false
	}
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil
}

// ReadCustomerDebts đọc mã khách và nợ hiện tại ở trang đầu của file khách KiotViet. Ô trống = 0; số có dấu chấm
// phân cách nghìn được; số lẻ thì báo lỗi kèm dòng.
func ReadCustomerDebts(r io.Reader) ([]CustomerDebt, error) {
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
		return nil, fmt.Errorf("file trống, không phải file danh sách khách KiotViet")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(h)] = i
	}
	for _, c := range []string{ColCustCode, ColCustDebt} {
		if _, ok := col[c]; !ok {
			return nil, fmt.Errorf("không phải file danh sách khách KiotViet: thiếu cột %s", c)
		}
	}
	var out []CustomerDebt
	for i, cells := range rows[1:] {
		get := func(c string) string {
			if j := col[c]; j < len(cells) {
				return strings.TrimSpace(cells[j])
			}
			return ""
		}
		code := get(ColCustCode)
		if code == "" {
			continue
		}
		d := CustomerDebt{Line: i + 2, Code: code}
		if s := get(ColCustDebt); s != "" {
			v, ok := parseDebt(s)
			if !ok {
				return nil, fmt.Errorf("dòng %d: nợ %q không phải số đồng", d.Line, s)
			}
			d.Debt = v
		}
		out = append(out, d)
	}
	return out, nil
}

// MergeCustomerFile chép file khách KiotViet (trang đầu) sang w, bỏ các khách gộp (merge: mã → gộp vào mã) và cộng
// nợ hiện tại của họ vào khách được gộp vào (đặc tả 011 tiêu chí 5.3). Trả số khách đã bỏ. Mã gộp hoặc mã gộp vào
// không có trong file: lỗi.
func MergeCustomerFile(r io.Reader, w io.Writer, merge map[string]string) (int, error) {
	x, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 64 << 20})
	if err != nil {
		return 0, fmt.Errorf("không đọc được file Excel: %w", err)
	}
	defer x.Close()
	sheets := x.GetSheetList()
	if len(sheets) == 0 {
		return 0, fmt.Errorf("file không có trang nào")
	}
	rows, err := x.GetRows(sheets[0], excelize.Options{RawCellValue: true})
	if err != nil || len(rows) == 0 {
		return 0, fmt.Errorf("file khách trống hoặc hỏng: %v", err)
	}
	ci, di := -1, -1
	for i, h := range rows[0] {
		switch strings.TrimSpace(h) {
		case ColCustCode:
			ci = i
		case ColCustDebt:
			di = i
		}
	}
	if ci < 0 || di < 0 {
		return 0, fmt.Errorf("không phải file danh sách khách KiotViet: thiếu cột %s hoặc %s", ColCustCode, ColCustDebt)
	}
	cell := func(r []string, i int) string {
		if i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	at := map[string]int{}
	debt := make([]int64, len(rows))
	for i, r := range rows[1:] {
		at[strings.ToUpper(cell(r, ci))] = i + 1
		v, ok := parseDebt(cell(r, di))
		if !ok && cell(r, di) != "" {
			return 0, fmt.Errorf("dòng %d: nợ %q không phải số đồng nguyên", i+2, cell(r, di))
		}
		debt[i+1] = v
	}
	drop := map[int]bool{}
	for from, to := range merge {
		fi, ok := at[from]
		if !ok {
			return 0, fmt.Errorf("khách gộp %s không có trong file khách", from)
		}
		ti, ok := at[to]
		if !ok {
			return 0, fmt.Errorf("khách %s (gộp %s vào) không có trong file khách", to, from)
		}
		debt[ti] += debt[fi]
		drop[fi] = true
	}
	// Sửa ngay trên file gốc để mọi ô giữ kiểu, định dạng (ngày tạo là ô ngày của Excel).
	for i := range rows {
		if i == 0 || drop[i] {
			continue
		}
		if v, _ := parseDebt(cell(rows[i], di)); v != debt[i] {
			c, _ := excelize.CoordinatesToCellName(di+1, i+1)
			if err := x.SetCellInt(sheets[0], c, debt[i]); err != nil {
				return 0, err
			}
		}
	}
	idx := make([]int, 0, len(drop))
	for i := range drop {
		idx = append(idx, i)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(idx)))
	for _, i := range idx {
		if err := x.RemoveRow(sheets[0], i+1); err != nil {
			return 0, err
		}
	}
	return len(drop), x.Write(w)
}
