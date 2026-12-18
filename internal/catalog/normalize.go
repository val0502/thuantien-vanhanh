// Package catalog là danh mục hàng hóa: hàng, đơn vị, nhóm, hàng cùng loại, hàng chế biến, mã cũ
// (đặc tả specs/001-danh-muc-hang-hoa). Gói này không biết Excel; mọi SQL của danh mục nằm ở đây.
package catalog

import (
	"errors"
	"strings"
)

// NormalizeCode là hàm duy nhất chuẩn hóa mã (mã hàng, mã cũ, mã nhóm cùng loại): bỏ khoảng trắng
// đầu cuối, đổi in hoa. Mã không phân biệt hoa thường (quyết định 13/12/2026).
func NormalizeCode(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// NormalizeUnitName chuẩn hóa tên đơn vị: viết thường, gộp khoảng trắng (data-model.md units.name).
func NormalizeUnitName(s string) string {
	return strings.ToLower(NormalizeName(s))
}

// NormalizeName bỏ khoảng trắng đầu cuối và gộp khoảng trắng giữa; giữ hoa thường.
func NormalizeName(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// CategoryPathSep ngăn các cấp nhóm hàng, như KiotViet ("SẮT THÉP>>SẮT HỘP").
const CategoryPathSep = ">>"

// SplitCategoryPath tách đường dẫn nhóm thành các cấp đã chuẩn hóa.
func SplitCategoryPath(path string) ([]string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("thiếu nhóm hàng")
	}
	parts := strings.Split(path, CategoryPathSep)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = NormalizeName(p)
		if p == "" {
			return nil, errors.New("nhóm hàng có cấp trống: " + path)
		}
		out = append(out, p)
	}
	return out, nil
}

// JoinCategoryPath ghép các cấp thành đường dẫn.
func JoinCategoryPath(parts []string) string {
	return strings.Join(parts, CategoryPathSep)
}
