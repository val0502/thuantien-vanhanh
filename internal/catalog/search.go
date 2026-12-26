package catalog

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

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
	FilterDeleted      StatusFilter = "deleted"       // chỉ hàng đã xóa (quản trị viên, tiêu chí 3.14)
)

// ProductKind là loại hàng ở thanh lọc (tiêu chí 3.12). Tick nhiều loại là "hoặc".
type ProductKind string

const (
	ProductMadeToOrder ProductKind = "made_to_order"
	ProductProcessed   ProductKind = "processed"
)

// StockFilter là lọc kho ở thanh lọc (specs/006-nhap-hang câu chuyện 6). Tick nhiều là "hoặc". Hàng chế biến không
// có tồn riêng nên không vào.
type StockFilter string

const (
	StockNegative  StockFilter = "neg"       // tồn âm
	StockUncounted StockFilter = "uncounted" // chưa kiểm lần nào
)

// SearchQuery là điều kiện tìm (câu chuyện 3). Mọi trường để trống là không lọc theo trường đó.
type SearchQuery struct {
	Text        string  // mã, mã cũ, mã vạch, hoặc các từ có trong tên, thuộc tính (gõ không dấu được)
	CategoryIDs []int64 // tick nhiều nhóm: hoặc, mỗi nhóm gồm mọi nhóm con
	BrandID     int64
	BrandIDs    []int64       // tick nhiều thương hiệu: hoặc (gộp với BrandID)
	Kinds       []ProductKind // loại hàng: hoặc
	Stock       []StockFilter // lọc kho: hoặc
	// ExcludeUsersOf (khác 0) bỏ hàng này và mọi hàng đang dùng nó làm nguyên liệu, trực tiếp hay qua
	// nhiều bước (gợi ý nguyên liệu, tiêu chí 4.17: chọn chúng sẽ thành vòng); lọc trước khi cắt Limit.
	ExcludeUsersOf int64
	// Attrs: mã thuộc tính → các giá trị được tick. Trong một thuộc tính là hoặc, giữa các thuộc tính là
	// và (tiêu chí 3.13).
	Attrs map[int64][]string
	// AddedFrom, AddedTo: ngày thêm hàng (products.created_at) trong [AddedFrom, AddedTo); số 0 = không
	// chặn đầu đó.
	AddedFrom, AddedTo time.Time
	FamilyID           int64        // chỉ hàng của nhóm cùng loại này (xổ dòng nhóm, tiêu chí 3.8)
	Status             StatusFilter // rỗng = FilterActive
	Limit              int          // 0 = không giới hạn
}

// Narrowed: có điều kiện làm chỉ một phần nhóm cùng loại khớp (tìm chữ, thuộc tính, loại hàng, ngày
// thêm), nên dòng nhóm hiện "khớp k/n" như khi tìm. Nhóm hàng, thương hiệu là chung cả nhóm cùng loại.
func (q SearchQuery) Narrowed() bool {
	return strings.TrimSpace(q.Text) != "" || len(q.Attrs) > 0 || len(q.Kinds) > 0 || len(q.Stock) > 0 ||
		!q.AddedFrom.IsZero() || !q.AddedTo.IsZero()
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
	FamilyID     int64  // 0 = không thuộc nhóm cùng loại
	FamilyCode   string
	Attrs        string // giá trị thuộc tính theo thứ tự, cách nhau " · " (hiện dưới tên)
	Image        string // khóa ảnh đầu tiên (ảnh nhỏ ở danh sách); rỗng = chưa có ảnh
}

// Mức khớp (FR-004): số nhỏ xếp trước, cùng mức thì theo mã.
const (
	rankCode       = iota // đúng mã
	rankOldCode           // đúng mã cũ hoặc mã vạch
	rankFamilyCode        // đúng mã nhóm cùng loại: cả nhóm (mã nhóm KiotViet thường trùng mã một hàng)
	rankCodePrefix        // đầu mã
	rankNameStart         // tên bắt đầu bằng từ gõ đầu tiên, có đủ các từ (trọn chữ)
	rankNameWords         // tên có đủ các từ (trọn chữ)
	rankWords             // tên và thuộc tính có đủ các từ (trọn chữ, bỏ dấu)
	rankText              // còn lại: từ gõ vào nằm trong một chữ khác ("ton" trong "tông")
)

// Search tìm hàng chưa xóa (FR-004, FR-015). Khớp đúng mã, mã cũ, mã vạch, hoặc đầu mã; hoặc mọi từ
// gõ vào có trong products.search_text. Xếp theo mức khớp rồi theo mã: SQL lấy hết hàng khớp, Go tính
// mức khớp chữ (textRank) rồi mới cắt Limit.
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
		// Mã không có dấu: dò cả chữ gõ vào và chữ đã bỏ dấu ("tôn" ra mã TON…).
		raw, folded := NormalizeCode(text), NormalizeCode(textnorm.Fold(text))
		code := arg([]string{raw, folded})
		matches = append(matches,
			fmt.Sprintf(`SELECT product_id, %d, '' FROM product_codes
				WHERE code = ANY(%s) AND kind = 'current' AND released_at IS NULL`, rankCode, code),
			fmt.Sprintf(`SELECT pc.product_id, %d, CASE WHEN u.name IS NULL THEN 'mã cũ' ELSE 'mã cũ của đơn vị ' || u.name END
				FROM product_codes pc
				LEFT JOIN product_units pu ON pu.id = pc.product_unit_id
				LEFT JOIN units u ON u.id = pu.unit_id
				WHERE pc.code = ANY(%s) AND pc.kind <> 'current' AND pc.released_at IS NULL`, rankOldCode, code),
			fmt.Sprintf(`SELECT product_id, %d, 'mã vạch' FROM barcodes WHERE barcode = %s AND released_at IS NULL`,
				rankOldCode, arg(text)),
			// Đúng mã nhóm cùng loại: cả nhóm, ngay sau hàng đúng mã (tiêu chí 3.10).
			fmt.Sprintf(`SELECT p.id, %d, '' FROM products p JOIN product_families f ON f.id = p.family_id
				WHERE f.code = ANY(%s)`, rankFamilyCode, code),
			fmt.Sprintf(`SELECT id, %d, '' FROM products WHERE code LIKE %s OR code LIKE %s`, rankCodePrefix,
				arg(likeEscape(raw)+"%"), arg(likeEscape(folded)+"%")),
		)
		if len(words) > 0 {
			var conds []string
			for _, w := range words {
				conds = append(conds, "search_text LIKE "+arg("%"+likeEscape(w)+"%"))
			}
			matches = append(matches, fmt.Sprintf(`SELECT id, %d, '' FROM products WHERE %s`, rankText, strings.Join(conds, " AND ")))
		}
	}

	where, err := statusWhere(q.Status)
	if err != nil {
		return nil, err
	}
	if q.FamilyID != 0 {
		where = append(where, "p.family_id = "+arg(q.FamilyID))
	}
	brands := q.BrandIDs
	if q.BrandID != 0 {
		brands = append(append([]int64{}, brands...), q.BrandID)
	}
	if len(brands) > 0 {
		where = append(where, "p.brand_id = ANY("+arg(brands)+")")
	}
	if len(q.Kinds) > 0 {
		var or []string
		for _, k := range q.Kinds {
			switch k {
			case ProductMadeToOrder:
				or = append(or, "p.is_made_to_order")
			case ProductProcessed:
				or = append(or, "EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id)")
			default:
				return nil, fmt.Errorf("loại hàng không có: %q", k)
			}
		}
		where = append(where, "("+strings.Join(or, " OR ")+")")
	}
	if len(q.Stock) > 0 {
		var or []string
		for _, k := range q.Stock {
			switch k {
			case StockNegative:
				or = append(or, "EXISTS (SELECT 1 FROM product_stock s WHERE s.product_id = p.id AND s.qty < 0)")
			case StockUncounted:
				or = append(or, "NOT EXISTS (SELECT 1 FROM product_stock s WHERE s.product_id = p.id AND s.counted_on IS NOT NULL)")
			default:
				return nil, fmt.Errorf("lọc kho không có: %q", k)
			}
		}
		where = append(where, "("+strings.Join(or, " OR ")+")",
			"NOT EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id)")
	}
	if q.ExcludeUsersOf != 0 {
		where = append(where, `p.id NOT IN (WITH RECURSIVE up(id) AS (SELECT `+arg(q.ExcludeUsersOf)+`::bigint
			UNION SELECT r.product_id FROM product_recipes r JOIN up ON r.material_id = up.id) SELECT id FROM up)`)
	}
	attrIDs := make([]int64, 0, len(q.Attrs))
	for id, vals := range q.Attrs {
		if len(vals) > 0 {
			attrIDs = append(attrIDs, id)
		}
	}
	sort.Slice(attrIDs, func(i, j int) bool { return attrIDs[i] < attrIDs[j] })
	for _, id := range attrIDs {
		where = append(where, fmt.Sprintf(`EXISTS (SELECT 1 FROM product_attributes pa
			WHERE pa.product_id = p.id AND pa.attribute_id = %s AND pa.value = ANY(%s))`, arg(id), arg(q.Attrs[id])))
	}
	if !q.AddedFrom.IsZero() {
		where = append(where, "p.created_at >= "+arg(q.AddedFrom))
	}
	if !q.AddedTo.IsZero() {
		where = append(where, "p.created_at < "+arg(q.AddedTo))
	}
	cte := ""
	if len(q.CategoryIDs) > 0 {
		cte = fmt.Sprintf(`cat AS (
			SELECT id FROM categories WHERE id = ANY(%s)
			UNION -- không ALL: dữ liệu lỡ có vòng cũng không lặp mãi
			SELECT c.id FROM categories c JOIN cat ON c.parent_id = cat.id), `, arg(q.CategoryIDs))
		where = append(where, "p.category_id IN (SELECT id FROM cat)")
	}
	sql := `WITH RECURSIVE ` + cte + `m (id, rank, note) AS (` + strings.Join(matches, "\nUNION ALL\n") + `),
		best AS (SELECT DISTINCT ON (id) id, rank, note FROM m ORDER BY id, rank)
		SELECT p.id, p.code, p.name, p.category_id, COALESCE(b.name, ''), u.name, p.status, p.is_made_to_order,
			EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id), best.note, best.rank, p.search_text,
			COALESCE(p.family_id, 0), COALESCE(f.code, ''),
			COALESCE((SELECT string_agg(pa.value, ' · ' ORDER BY pa.position, pa.attribute_id)
				FROM product_attributes pa WHERE pa.product_id = p.id), ''),
			COALESCE((SELECT pi.image_key FROM product_images pi WHERE pi.product_id = p.id ORDER BY pi.position LIMIT 1), '')
		FROM best
		JOIN products p ON p.id = best.id
		JOIN units u ON u.id = p.base_unit_id
		LEFT JOIN brands b ON b.id = p.brand_id
		LEFT JOIN product_families f ON f.id = p.family_id
		WHERE ` + strings.Join(where, " AND ")

	paths, err := categoryPaths(ctx, c)
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type ranked struct {
		Hit
		rank int
	}
	var all []ranked
	for rows.Next() {
		var r ranked
		var cat int64
		var searchText string
		if err := rows.Scan(&r.ID, &r.Code, &r.Name, &cat, &r.Brand, &r.BaseUnit, &r.Status, &r.MadeToOrder,
			&r.Processed, &r.Note, &r.rank, &searchText, &r.FamilyID, &r.FamilyCode, &r.Attrs, &r.Image); err != nil {
			return nil, err
		}
		r.CategoryPath = paths[cat]
		if r.rank == rankText && len(words) > 0 {
			r.rank = textRank(text, r.Name, searchText)
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].rank != all[j].rank {
			return all[i].rank < all[j].rank
		}
		return all[i].Code < all[j].Code
	})
	if q.Limit > 0 && len(all) > q.Limit {
		all = all[:q.Limit]
	}
	out := make([]Hit, len(all))
	for i, r := range all {
		out[i] = r.Hit
	}
	return out, nil
}

// statusWhere là điều kiện SQL (bảng products tên p) của bộ lọc trạng thái, gồm cả "chưa xóa".
func statusWhere(f StatusFilter) ([]string, error) {
	if f == FilterDeleted {
		return []string{"p.deleted_at IS NOT NULL"}, nil
	}
	where := []string{"p.deleted_at IS NULL"}
	switch f {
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
		return nil, fmt.Errorf("bộ lọc trạng thái không có: %q", f)
	}
	return where, nil
}

// textRank là mức khớp chữ của một hàng đã khớp (mọi từ gõ vào có trong searchText): rankNameStart,
// rankNameWords, rankWords hoặc rankText (FR-004). Ở tên: từ gõ có dấu phải đúng dấu, từ gõ không dấu
// khớp cả chữ có dấu. searchText là products.search_text (tên và thuộc tính đã bỏ dấu).
func textRank(typed, name, searchText string) int {
	ws := tokens(typed)
	if len(ws) == 0 {
		return rankText
	}
	folded := make(map[string]bool, len(ws)) // từ gõ không dấu
	for _, w := range ws {
		folded[w] = textnorm.Fold(w) == w
	}
	nameToks := tokens(name)
	nameFold := make(map[string]string, len(nameToks))
	for _, t := range nameToks {
		nameFold[t] = textnorm.Fold(t)
	}
	match := func(w, t string) bool {
		if !folded[w] {
			return t == w // gõ có dấu phải đúng dấu
		}
		return nameFold[t] == w
	}
	all := func(toks []string, match func(w, t string) bool) bool {
		for _, w := range ws {
			found := false
			for _, t := range toks {
				if match(w, t) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	if all(nameToks, match) {
		if match(ws[0], nameToks[0]) {
			return rankNameStart
		}
		return rankNameWords
	}
	if all(tokens(searchText), func(w, t string) bool { return w == t || (!folded[w] && textnorm.Fold(w) == t) }) {
		return rankWords
	}
	return rankText
}

// tokens tách chữ thành các chữ thường dạng dựng sẵn (NFC); dấu câu, ngoặc không thuộc chữ, trừ dấu
// chấm giữa số ("1.2mm").
func tokens(s string) []string {
	s = norm.NFC.String(strings.ToLower(s))
	var out []string
	for _, t := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && !unicode.Is(unicode.Mn, r)
	}) {
		if t = strings.Trim(t, "."); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// likeEscape để chữ gõ vào khớp đúng chữ trong LIKE (không coi % _ \ là ký tự đại diện).
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
