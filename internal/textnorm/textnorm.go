// Package textnorm chuẩn hóa chữ tiếng Việt để tìm không dấu (FR-004, research R8).
package textnorm

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Fold đổi chữ sang dạng so sánh: bỏ dấu, đ → d, chữ thường, gộp khoảng trắng.
// "Sắt hộp  20x40" → "sat hop 20x40".
func Fold(s string) string {
	return strings.Join(Words(s), " ")
}

// Words tách chữ đã chuẩn hóa thành các từ.
func Words(s string) []string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	out = strings.Map(func(r rune) rune {
		switch r {
		case 'đ', 'Đ':
			return 'd'
		}
		return unicode.ToLower(r)
	}, out)
	return strings.Fields(out)
}
