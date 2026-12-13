package catalog

import (
	"context"
	"fmt"
	"strings"

	"thuantien/internal/db"
	"thuantien/internal/textnorm"
)

// StatusFilter là bộ lọc trạng thái của màn hình danh sách (contracts/man-hinh.md `status`).
type StatusFilter string

const (
	FilterActive       StatusFilter = "active" // mặc định
	FilterDiscontinued StatusFilter = "discontinued"
	FilterMadeToOrder  StatusFilter = "made_to_order" // hàng đặt còn kinh doanh
	FilterProcessed    StatusFilter = "processed"     // hàng chế biến còn kinh doanh
	FilterAll          StatusFilter = "all"           // mọi hàng chưa xóa
)

// SearchQuery là điều kiện tìm (câu chuyện 3). Mọi trường để trống là không lọc theo trường đó.
type SearchQuery struct {
	Text       string // mã, mã cũ, mã vạch, hoặc các từ có trong tên, thuộc tính (gõ không dấu được)
	CategoryID int64  // gồm mọi nhóm con
	BrandID    int64
	Status     StatusFilter // rỗng = FilterActive
	Limit      int          // 0 = không giới hạn
}

// Hit là một hàng tìm thấy.
type Hit struct {
	ID           int64
	Code         string
	Name         string
	CategoryPath string
	Brand        string
	BaseUnit     string
	Status       Status
	MadeToOrder  bool
	Processed    bool
	Note         string // vì sao ra: "mã cũ", "mã cũ của đơn vị mét", "mã vạch"; rỗng khi khớp mã hoặc chữ
}

// Hạng khớp: số nhỏ xếp trước (khớp mã xếp trước khớp chữ).
const (
	rankCode    = iota
	rankOldCode // cả mã vạch
	rankCodePrefix
	rankText
)

// Search tìm hàng chưa xóa (FR-004, FR-015). Khớp đúng mã, mã cũ, mã vạch, hoặc đầu mã; hoặc mọi từ
// gõ vào có trong products.search_text. Xếp theo hạng khớp rồi theo mã.
func Search(ctx context.Context, c db.Conn, q SearchQuery) ([]Hit, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	var matches []string
	text := strings.TrimSpace(q.Text)
	words := textnorm.Words(text)
	if text == "" {
		matches = append(matches, fmt.Sprintf(`SELECT id, %d AS rank, '' AS note FROM products`, rankText))
	} else {
		code := arg(NormalizeCode(text))
		matches = append(matches,
			fmt.Sprintf(`SELECT product_id, %d, '' FROM product_codes
				WHERE code = %s AND kind = 'current' AND released_at IS NULL`, rankCode, code),
			fmt.Sprintf(`SELECT pc.product_id, %d, CASE WHEN u.name IS NULL THEN 'mã cũ' ELSE 'mã cũ của đơn vị ' || u.name END
				FROM product_codes pc
				LEFT JOIN product_units pu ON pu.id = pc.product_unit_id
				LEFT JOIN units u ON u.id = pu.unit_id
				WHERE pc.code = %s AND pc.kind <> 'current' AND pc.released_at IS NULL`, rankOldCode, code),
			fmt.Sprintf(`SELECT product_id, %d, 'mã vạch' FROM barcodes WHERE barcode = %s AND released_at IS NULL`,
				rankOldCode, arg(text)),
			fmt.Sprintf(`SELECT id, %d, '' FROM products WHERE code LIKE %s`, rankCodePrefix,
				arg(likeEscape(NormalizeCode(text))+"%")),
		)
		if len(words) > 0 {
			var conds []string
			for _, w := range words {
				conds = append(conds, "search_text LIKE "+arg("%"+likeEscape(w)+"%"))
			}
			matches = append(matches, fmt.Sprintf(`SELECT id, %d, '' FROM products WHERE %s`, rankText, strings.Join(conds, " AND ")))
		}
	}

	where := []string{"p.deleted_at IS NULL"}
	switch q.Status {
	case "", FilterActive:
		where = append(where, "p.status = 'active'")
	case FilterDiscontinued:
		where = append(where, "p.status = 'discontinued'")
	case FilterMadeToOrder:
		where = append(where, "p.status = 'active'", "p.is_made_to_order")
	case FilterProcessed:
		where = append(where, "p.status = 'active'", "EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id)")
	case FilterAll:
	default:
		return nil, fmt.Errorf("bộ lọc trạng thái không có: %q", q.Status)
	}
	if q.BrandID != 0 {
		where = append(where, "p.brand_id = "+arg(q.BrandID))
	}
	cte := ""
	if q.CategoryID != 0 {
		cte = fmt.Sprintf(`cat AS (
			SELECT id FROM categories WHERE id = %s
			UNION -- không ALL: dữ liệu lỡ có vòng cũng không lặp mãi
			SELECT c.id FROM categories c JOIN cat ON c.parent_id = cat.id), `, arg(q.CategoryID))
		where = append(where, "p.category_id IN (SELECT id FROM cat)")
	}
	limit := ""
	if q.Limit > 0 {
		limit = " LIMIT " + arg(q.Limit)
	}

	sql := `WITH RECURSIVE ` + cte + `m (id, rank, note) AS (` + strings.Join(matches, "\nUNION ALL\n") + `),
		best AS (SELECT DISTINCT ON (id) id, rank, note FROM m ORDER BY id, rank)
		SELECT p.id, p.code, p.name, p.category_id, COALESCE(b.name, ''), u.name, p.status, p.is_made_to_order,
			EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id), best.note
		FROM best
		JOIN products p ON p.id = best.id
		JOIN units u ON u.id = p.base_unit_id
		LEFT JOIN brands b ON b.id = p.brand_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY best.rank, p.code` + limit

	paths, err := categoryPaths(ctx, c)
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Hit
	for rows.Next() {
		var h Hit
		var cat int64
		if err := rows.Scan(&h.ID, &h.Code, &h.Name, &cat, &h.Brand, &h.BaseUnit, &h.Status, &h.MadeToOrder,
			&h.Processed, &h.Note); err != nil {
			return nil, err
		}
		h.CategoryPath = paths[cat]
		out = append(out, h)
	}
	return out, rows.Err()
}

// likeEscape để chữ gõ vào khớp đúng chữ trong LIKE (không coi % _ \ là ký tự đại diện).
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
