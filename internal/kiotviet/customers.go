package kiotviet

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// File "Danh sách khách hàng" xuất từ KiotViet (specs/003-khach-hang câu chuyện 6, research R11): chỉ đọc mã,
// tên, điện thoại, địa chỉ, ngày tạo; các cột khác (khu vực, xuất hóa đơn, nợ, tổng bán…) bỏ qua.
const (
	ColCustCode    = "Mã khách hàng"
	ColCustName    = "Tên khách hàng"
	ColCustPhone   = "Điện thoại"
	ColCustAddress = "Địa chỉ"
	ColCustCreated = "Ngày tạo"
)

var customerColumns = []string{ColCustCode, ColCustName, ColCustPhone, ColCustAddress, ColCustCreated}

var ict = time.FixedZone("ICT", 7*3600)

// CustomerRow là một dòng của file khách, chữ bỏ khoảng trắng đầu cuối. CreatedAt: ngày tạo theo giờ Việt
// Nam; zero khi ô trống hoặc không đọc được (CreatedRaw giữ chữ gốc để báo lỗi).
type CustomerRow struct {
	Line       int // số dòng trong Excel
	Code       string
	Name       string
	Phone      string
	Address    string
	CreatedAt  time.Time
	CreatedRaw string
}

// ReadCustomers đọc trang đầu của file khách KiotViet. Thiếu cột thì báo đủ tên các cột thiếu.
func ReadCustomers(r io.Reader) ([]CustomerRow, error) {
	x, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 64 << 20})
	if err != nil {
		return nil, fmt.Errorf("không đọc được file Excel: %w", err)
	}
	defer x.Close()
	sheets := x.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("file không có trang nào")
	}
	rows, err := x.GetRows(sheets[0])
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
	var missing []string
	for _, c := range customerColumns {
		if _, ok := col[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("không phải file danh sách khách KiotViet: thiếu cột %s", strings.Join(missing, ", "))
	}
	var out []CustomerRow
	for i, cells := range rows[1:] {
		get := func(c string) string {
			if j := col[c]; j < len(cells) {
				return strings.TrimSpace(cells[j])
			}
			return ""
		}
		cr := CustomerRow{Line: i + 2, Code: get(ColCustCode), Name: get(ColCustName), Phone: get(ColCustPhone),
			Address: get(ColCustAddress), CreatedRaw: get(ColCustCreated)}
		if cr == (CustomerRow{Line: cr.Line}) {
			continue // dòng trống
		}
		if cr.CreatedRaw != "" {
			for _, layout := range []string{time.DateTime, "2006-01-02 15:04", time.DateOnly, "02/01/2006 15:04:05", "02/01/2006 15:04", "02/01/2006"} {
				if t, err := time.ParseInLocation(layout, cr.CreatedRaw, ict); err == nil {
					cr.CreatedAt = t
					break
				}
			}
		}
		out = append(out, cr)
	}
	return out, nil
}
