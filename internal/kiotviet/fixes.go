package kiotviet

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"thuantien/internal/catalog"
)

// Loại sửa tay (contracts/cong-cu-chuyen-doi.md, FR-021).
const (
	FixMergeUnit  = "gop_don_vi" // mọi chỗ dùng đơn vị cu đổi thành moi
	FixRenameUnit = "doi_don_vi" // đổi tên đơn vị của đúng một dòng KiotViet (ma)
	FixConversion = "quy_doi"    // đặt quy đổi cho dòng đơn vị ma, viết như câu "1 hộp = 140 que"
)

// Fix là một dòng bảng sửa tay. Mã đã in hoa; tên đơn vị (cu, moi của gop_don_vi, doi_don_vi) đã viết
// thường.
type Fix struct {
	Line    int
	Kind    string
	Code    string
	Old     string
	New     string
	Comment string // ghi_chu
}

var fixHeader = []string{"loai", "ma", "cu", "moi", "ghi_chu"}

// ReadFixes đọc bảng sửa tay (CSV UTF-8, dòng 1 là tiêu đề loai,ma,cu,moi,ghi_chu). Loại lạ vẫn đọc;
// lúc áp sẽ báo là không áp được.
func ReadFixes(r io.Reader) ([]Fix, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("đọc bảng sửa tay: %w", err)
	}
	if len(recs) == 0 {
		return nil, errors.New("bảng sửa tay trống, thiếu dòng tiêu đề")
	}
	head := recs[0]
	if len(head) > 0 {
		head[0] = strings.TrimPrefix(head[0], "\uFEFF")
	}
	if len(head) < len(fixHeader) || strings.Join(head[:len(fixHeader)], ",") != strings.Join(fixHeader, ",") {
		return nil, fmt.Errorf("bảng sửa tay: dòng tiêu đề phải là %s", strings.Join(fixHeader, ","))
	}
	var out []Fix
	for i, rec := range recs[1:] {
		get := func(j int) string {
			if j < len(rec) {
				return strings.TrimSpace(rec[j])
			}
			return ""
		}
		f := Fix{Line: i + 2, Kind: strings.ToLower(get(0)), Code: catalog.NormalizeCode(get(1)), Old: get(2), New: get(3), Comment: get(4)}
		if f.Kind == "" && f.Code == "" && f.Old == "" && f.New == "" {
			continue
		}
		if f.Kind == FixMergeUnit || f.Kind == FixRenameUnit {
			f.Old, f.New = catalog.NormalizeUnitName(f.Old), catalog.NormalizeUnitName(f.New)
		}
		out = append(out, f)
	}
	return out, nil
}
