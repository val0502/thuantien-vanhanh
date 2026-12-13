package catalog

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/db"
)

// Op là ai đang làm thay đổi, và (nếu có) thuộc lần nhập file nào; đi kèm mọi hàm ghi để nhật ký đủ.
type Op struct {
	ActorID int64
	BatchID *int64
}

func (op Op) record(ctx context.Context, c db.Conn, e audit.Entry) error {
	e.ActorID = op.ActorID
	e.ImportBatchID = op.BatchID
	return audit.Record(ctx, c, e)
}

// EnsureCategoryPath trả id nhóm theo đường dẫn "SẮT THÉP>>SẮT HỘP", tạo các cấp còn thiếu
// (data-model.md categories.parent_id, categories.name). So tên không phân biệt hoa thường.
func EnsureCategoryPath(ctx context.Context, c db.Conn, op Op, path string) (int64, error) {
	parts, err := SplitCategoryPath(path)
	if err != nil {
		return 0, err
	}
	var parent *int64
	var id int64
	for i, name := range parts {
		// INSERT ... ON CONFLICT DO NOTHING: hai người cùng tạo một tên thì người sau dùng lại, không lỗi.
		err := c.QueryRow(ctx, `INSERT INTO categories (parent_id, name) VALUES ($1, $2)
			ON CONFLICT (COALESCE(parent_id, 0), lower(name)) DO NOTHING RETURNING id`, parent, name).Scan(&id)
		switch {
		case err == nil:
			full := JoinCategoryPath(parts[:i+1])
			if err := op.record(ctx, c, audit.Entry{Action: audit.Create, EntityType: audit.Category, EntityID: id, New: audit.Text(full)}); err != nil {
				return 0, err
			}
		case errors.Is(err, pgx.ErrNoRows):
			if err := c.QueryRow(ctx, `SELECT id FROM categories WHERE COALESCE(parent_id, 0) = COALESCE($1, 0) AND lower(name) = lower($2)`,
				parent, name).Scan(&id); err != nil {
				return 0, err
			}
		default:
			return 0, fmt.Errorf("tạo nhóm %q: %w", name, err)
		}
		pid := id
		parent = &pid
	}
	return id, nil
}

// CategoryPath trả đường dẫn đầy đủ của nhóm id.
func CategoryPath(ctx context.Context, c db.Conn, id int64) (string, error) {
	var path string
	err := c.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT id, parent_id, name, 0 AS depth FROM categories WHERE id = $1
			UNION ALL
			SELECT c.id, c.parent_id, c.name, up.depth + 1 FROM categories c JOIN up ON c.id = up.parent_id)
		SELECT string_agg(name, '>>' ORDER BY depth DESC) FROM up`, id).Scan(&path)
	return path, err
}

// EnsureBrand trả id thương hiệu, tạo nếu chưa có (data-model.md brands.name).
func EnsureBrand(ctx context.Context, c db.Conn, op Op, name string) (int64, error) {
	return ensureName(ctx, c, op, "brands", audit.Brand, NormalizeName(name))
}

// EnsureUnit trả id đơn vị, tạo nếu chưa có; tên lưu viết thường (data-model.md units.name).
func EnsureUnit(ctx context.Context, c db.Conn, op Op, name string) (int64, error) {
	return ensureName(ctx, c, op, "units", audit.Unit, NormalizeUnitName(name))
}

// EnsureAttribute trả id tên thuộc tính, tạo nếu chưa có (data-model.md attributes.name).
func EnsureAttribute(ctx context.Context, c db.Conn, op Op, name string) (int64, error) {
	return ensureName(ctx, c, op, "attributes", audit.Attribute, NormalizeName(name))
}

// ensureName: table là hằng trong gói này, không phải dữ liệu người dùng.
func ensureName(ctx context.Context, c db.Conn, op Op, table string, et audit.EntityType, name string) (int64, error) {
	if name == "" {
		return 0, errors.New("tên trống")
	}
	var id int64
	// Bảng units có chỉ mục duy nhất trên name (luôn viết thường), các bảng khác trên lower(name).
	target := "(lower(name))"
	if table == "units" {
		target = "(name)"
	}
	err := c.QueryRow(ctx, `INSERT INTO `+table+` (name) VALUES ($1) ON CONFLICT `+target+` DO NOTHING RETURNING id`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = c.QueryRow(ctx, `SELECT id FROM `+table+` WHERE lower(name) = lower($1)`, name).Scan(&id)
		return id, err
	}
	if err != nil {
		return 0, fmt.Errorf("tạo %q: %w", name, err)
	}
	if err := op.record(ctx, c, audit.Entry{Action: audit.Create, EntityType: et, EntityID: id, New: audit.Text(name)}); err != nil {
		return 0, err
	}
	return id, nil
}

// Names là chỉ mục các tên đã có (khóa viết thường), để biết tên nào sẽ phải tạo mới.
type Names struct {
	categories map[string]int64 // đường dẫn đầy đủ viết thường → id
	brands     map[string]int64
	units      map[string]int64
	attributes map[string]int64
}

func key(s string) string { return strings.ToLower(NormalizeName(s)) }

func categoryKey(path string) string {
	parts, err := SplitCategoryPath(path)
	if err != nil {
		return ""
	}
	return strings.ToLower(JoinCategoryPath(parts))
}

// HasCategory cho biết đường dẫn nhóm đã có chưa (mọi cấp).
func (n *Names) HasCategory(path string) bool { _, ok := n.categories[categoryKey(path)]; return ok }

// HasBrand cho biết thương hiệu đã có chưa.
func (n *Names) HasBrand(name string) bool { _, ok := n.brands[key(name)]; return ok }

// HasUnit cho biết đơn vị đã có chưa.
func (n *Names) HasUnit(name string) bool { _, ok := n.units[key(name)]; return ok }

// HasAttribute cho biết tên thuộc tính đã có chưa.
func (n *Names) HasAttribute(name string) bool { _, ok := n.attributes[key(name)]; return ok }

// LoadNames đọc mọi tên đã có.
func LoadNames(ctx context.Context, c db.Conn) (*Names, error) {
	n := &Names{categories: map[string]int64{}, brands: map[string]int64{}, units: map[string]int64{}, attributes: map[string]int64{}}
	rows, err := c.Query(ctx, `WITH RECURSIVE t AS (
			SELECT id, name::text AS path FROM categories WHERE parent_id IS NULL
			UNION ALL
			SELECT c.id, t.path || '>>' || c.name FROM categories c JOIN t ON c.parent_id = t.id)
		SELECT id, path FROM t`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var path string
		if err := rows.Scan(&id, &path); err != nil {
			rows.Close()
			return nil, err
		}
		n.categories[strings.ToLower(path)] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for table, m := range map[string]map[string]int64{"brands": n.brands, "units": n.units, "attributes": n.attributes} {
		rows, err := c.Query(ctx, `SELECT id, name FROM `+table)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, err
			}
			m[strings.ToLower(name)] = id
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// Option là một dòng chọn trong ô lọc (nhóm, thương hiệu).
type Option struct {
	ID   int64
	Name string
}

// CategoryOptions là mọi nhóm, tên là đường dẫn đầy đủ ("SẮT THÉP>>SẮT HỘP"), sắp theo đường dẫn.
func CategoryOptions(ctx context.Context, c db.Conn) ([]Option, error) {
	paths, err := categoryPaths(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]Option, 0, len(paths))
	for id, p := range paths {
		out = append(out, Option{ID: id, Name: p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// BrandOptions là mọi thương hiệu, sắp theo tên.
func BrandOptions(ctx context.Context, c db.Conn) ([]Option, error) {
	rows, err := c.Query(ctx, `SELECT id, name FROM brands ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Option
	for rows.Next() {
		var o Option
		if err := rows.Scan(&o.ID, &o.Name); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
