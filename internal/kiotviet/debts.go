package kiotviet

import (
	"fmt"
	"io"
	"regexp"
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
