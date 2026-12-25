package catalog

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"thuantien/internal/db"
)

// AttributeOption là một thuộc tính ở thanh lọc cùng các giá trị đang dùng (tiêu chí 3.12).
type AttributeOption struct {
	ID       int64
	Name     string
	Values   []string // không lặp, xếp theo số (NaturalLess)
	Products int      // số hàng (chưa xóa) có thuộc tính này: thanh lọc hiện mấy cái nhiều hàng nhất trước
}

// AttributeOptions trả mọi thuộc tính có hàng chưa xóa đang dùng, xếp theo tên.
func AttributeOptions(ctx context.Context, c db.Conn) ([]AttributeOption, error) {
	rows, err := c.Query(ctx, `SELECT a.id, a.name, array_agg(DISTINCT pa.value COLLATE "C" ORDER BY pa.value COLLATE "C"),
			count(DISTINCT pa.product_id)
		FROM attributes a JOIN product_attributes pa ON pa.attribute_id = a.id
		JOIN products p ON p.id = pa.product_id AND p.deleted_at IS NULL
		GROUP BY a.id, a.name ORDER BY a.name, a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AttributeOption
	for rows.Next() {
		var o AttributeOption
		if err := rows.Scan(&o.ID, &o.Name, &o.Values, &o.Products); err != nil {
			return nil, err
		}
		sort.SliceStable(o.Values, func(i, j int) bool { return NaturalLess(o.Values[i], o.Values[j]) })
		out = append(out, o)
	}
	return out, rows.Err()
}

// AttributeOptionsIn trả các thuộc tính (và giá trị) mà hàng đang bán trong các nhóm cats, kể cả mọi nhóm
// con, đang dùng; xếp theo tên (khung lọc màn hình bán hàng, đặc tả 002 tiêu chí 11.15).
func AttributeOptionsIn(ctx context.Context, c db.Conn, cats []int64) ([]AttributeOption, error) {
	rows, err := c.Query(ctx, `WITH RECURSIVE cat AS (
			SELECT id FROM categories WHERE id = ANY($1)
			UNION SELECT c.id FROM categories c JOIN cat ON c.parent_id = cat.id)
		SELECT a.id, a.name, array_agg(DISTINCT pa.value COLLATE "C" ORDER BY pa.value COLLATE "C"),
			count(DISTINCT pa.product_id)
		FROM attributes a JOIN product_attributes pa ON pa.attribute_id = a.id
		JOIN products p ON p.id = pa.product_id AND p.deleted_at IS NULL AND p.status = 'active'
		WHERE p.category_id IN (SELECT id FROM cat)
		GROUP BY a.id, a.name ORDER BY a.name, a.id`, cats)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AttributeOption
	for rows.Next() {
		var o AttributeOption
		if err := rows.Scan(&o.ID, &o.Name, &o.Values, &o.Products); err != nil {
			return nil, err
		}
		sort.SliceStable(o.Values, func(i, j int) bool { return NaturalLess(o.Values[i], o.Values[j]) })
		out = append(out, o)
	}
	return out, rows.Err()
}

// NaturalLess so hai giá trị như người đọc: phần số so theo giá trị ("1.2mm" < "10mm", "2" < "10"),
// phần chữ so theo chữ.
func NaturalLess(a, b string) bool {
	for a != "" && b != "" {
		na, ra, okA := leadNumber(a)
		nb, rb, okB := leadNumber(b)
		switch {
		case okA && okB:
			if na != nb {
				return na < nb
			}
			a, b = ra, rb
		case okA != okB:
			return okA // số đứng trước chữ
		default:
			ca, sa := firstRune(a)
			cb, sb := firstRune(b)
			if ca != cb {
				return ca < cb
			}
			a, b = a[sa:], b[sb:]
		}
	}
	return len(a) < len(b)
}

func leadNumber(s string) (float64, string, bool) {
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' && i > 0 && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9') {
		i++
	}
	if i == 0 {
		return 0, s, false
	}
	n, err := strconv.ParseFloat(strings.TrimSuffix(s[:i], "."), 64)
	if err != nil {
		return 0, s, false
	}
	return n, s[i:], true
}

func firstRune(s string) (rune, int) {
	for i, r := range s {
		if i == 0 {
			return unicode.ToLower(r), len(string(r))
		}
	}
	return 0, 0
}
