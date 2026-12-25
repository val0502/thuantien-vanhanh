package catalog

import (
	"context"
	"time"

	"thuantien/internal/db"
	"thuantien/internal/units"
)

// GetProduct đọc một hàng theo id (kể cả hàng đã xóa).
func GetProduct(ctx context.Context, c db.Conn, id int64) (*Product, error) {
	ps, err := loadProducts(ctx, c, `p.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, ErrNotFound
	}
	return ps[0], nil
}

// GetProductByCode đọc hàng chưa xóa có mã hiện tại code (không phân biệt hoa thường).
func GetProductByCode(ctx context.Context, c db.Conn, code string) (*Product, error) {
	ps, err := loadProducts(ctx, c, `p.code = $1 AND p.deleted_at IS NULL`, NormalizeCode(code))
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, ErrNotFound
	}
	return ps[0], nil
}

// ListProducts đọc mọi hàng chưa xóa (cả hàng đã ngừng), sắp theo mã.
func ListProducts(ctx context.Context, c db.Conn) ([]*Product, error) {
	return loadProducts(ctx, c, `p.deleted_at IS NULL`)
}

// ListProductsByID đọc các hàng có mã số trong ids (trừ hàng đã xóa), theo mã hàng; mã không có thì bỏ qua
// (xuất các hàng đã chọn, T094).
func ListProductsByID(ctx context.Context, c db.Conn, ids []int64) ([]*Product, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return loadProducts(ctx, c, `p.deleted_at IS NULL AND p.id = ANY($1)`, ids)
}

// loadProducts đọc các hàng thỏa where (điều kiện trên bảng products p) cùng mọi bảng con, ít truy
// vấn để đọc cả danh mục nhanh.
func loadProducts(ctx context.Context, c db.Conn, where string, args ...any) ([]*Product, error) {
	paths, err := categoryPaths(ctx, c)
	if err != nil {
		return nil, err
	}
	rows, err := c.Query(ctx, `SELECT p.id, p.code, p.name, p.category_id, p.brand_id, COALESCE(b.name, ''),
			p.base_unit_id, u.name, p.weight_kg, p.description, p.family_id, COALESCE(f.code, ''),
			p.is_made_to_order, p.status, p.deleted_at, COALESCE(du.username, '')
		FROM products p
		JOIN units u ON u.id = p.base_unit_id
		LEFT JOIN brands b ON b.id = p.brand_id
		LEFT JOIN product_families f ON f.id = p.family_id
		LEFT JOIN users du ON du.id = p.deleted_by
		WHERE `+where+` ORDER BY p.code, p.id`, args...)
	if err != nil {
		return nil, err
	}
	var out []*Product
	byID := map[int64]*Product{}
	var ids []int64
	for rows.Next() {
		p := &Product{}
		var w db.Decimal
		var status string
		var deletedAt *time.Time
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.CategoryID, &p.BrandID, &p.Brand, &p.BaseUnitID, &p.BaseUnit,
			&w, &p.Description, &p.FamilyID, &p.FamilyCode, &p.MadeToOrder, &status, &deletedAt, &p.DeletedBy); err != nil {
			rows.Close()
			return nil, err
		}
		if w.Valid {
			p.WeightKg = w.Rat
		}
		p.Status = Status(status)
		p.DeletedAt = deletedAt
		p.CategoryPath = paths[p.CategoryID]
		out = append(out, p)
		byID[p.ID] = p
		ids = append(ids, p.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return out, nil
	}
	if err := loadAttributes(ctx, c, ids, byID); err != nil {
		return nil, err
	}
	unitByID, err := loadUnits(ctx, c, ids, byID)
	if err != nil {
		return nil, err
	}
	if err := loadCodes(ctx, c, ids, byID, unitByID); err != nil {
		return nil, err
	}
	if err := loadRecipes(ctx, c, ids, byID); err != nil {
		return nil, err
	}
	if err := loadImages(ctx, c, ids, byID); err != nil {
		return nil, err
	}
	if err := loadPrices(ctx, c, ids, byID, unitByID); err != nil {
		return nil, err
	}
	return out, nil
}

// loadPrices đọc giá lẻ (bảng giá retail) và dấu cho bán dưới giá sàn.
func loadPrices(ctx context.Context, c db.Conn, ids []int64, byID map[int64]*Product, unitByID map[int64]*ProductUnit) error {
	rows, err := c.Query(ctx, `SELECT id FROM products WHERE id = ANY($1) AND allow_below_floor`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		byID[id].Prices.AllowBelowFloor = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = c.Query(ctx, `SELECT i.product_id, i.product_unit_id, i.price, i.floor_price
		FROM price_list_items i JOIN price_lists l ON l.id = i.price_list_id
		WHERE l.code = 'retail' AND i.product_id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var pu *int64
		var cell PriceCell
		if err := rows.Scan(&pid, &pu, &cell.Price, &cell.Floor); err != nil {
			return err
		}
		p := byID[pid]
		if pu == nil {
			p.Prices.Base = cell
			continue
		}
		u, ok := unitByID[*pu]
		if !ok {
			continue
		}
		if p.Prices.Units == nil {
			p.Prices.Units = map[string]PriceCell{}
		}
		p.Prices.Units[u.Unit] = cell
	}
	return rows.Err()
}

func loadImages(ctx context.Context, c db.Conn, ids []int64, byID map[int64]*Product) error {
	rows, err := c.Query(ctx, `SELECT pi.product_id, pi.image_key, COALESCE(pi.source_url, ''), i.width, i.height
		FROM product_images pi JOIN images i ON i.key = pi.image_key
		WHERE pi.product_id = ANY($1) ORDER BY pi.product_id, pi.position`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var im ImageRef
		if err := rows.Scan(&pid, &im.Key, &im.SourceURL, &im.Width, &im.Height); err != nil {
			return err
		}
		byID[pid].Images = append(byID[pid].Images, im)
	}
	return rows.Err()
}

// categoryPaths đọc đường dẫn đầy đủ của mọi nhóm.
func categoryPaths(ctx context.Context, c db.Conn) (map[int64]string, error) {
	rows, err := c.Query(ctx, `WITH RECURSIVE t AS (
			SELECT id, name::text AS path FROM categories WHERE parent_id IS NULL
			UNION ALL
			SELECT c.id, t.path || '>>' || c.name FROM categories c JOIN t ON c.parent_id = t.id)
		SELECT id, path FROM t`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var path string
		if err := rows.Scan(&id, &path); err != nil {
			return nil, err
		}
		out[id] = path
	}
	return out, rows.Err()
}

func loadAttributes(ctx context.Context, c db.Conn, ids []int64, byID map[int64]*Product) error {
	rows, err := c.Query(ctx, `SELECT pa.product_id, pa.attribute_id, a.name, pa.value
		FROM product_attributes pa JOIN attributes a ON a.id = pa.attribute_id
		WHERE pa.product_id = ANY($1) ORDER BY pa.product_id, pa.position, a.name`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var a Attr
		if err := rows.Scan(&pid, &a.AttributeID, &a.Name, &a.Value); err != nil {
			return err
		}
		byID[pid].Attributes = append(byID[pid].Attributes, a)
	}
	return rows.Err()
}

func loadUnits(ctx context.Context, c db.Conn, ids []int64, byID map[int64]*Product) (map[int64]*ProductUnit, error) {
	rows, err := c.Query(ctx, `SELECT pu.id, pu.product_id, pu.unit_id, u.name, pu.big_side, pu.factor
		FROM product_units pu JOIN units u ON u.id = pu.unit_id
		WHERE pu.product_id = ANY($1) ORDER BY pu.product_id, pu.position, pu.id`, ids)
	if err != nil {
		return nil, err
	}
	type row struct {
		pid int64
		u   ProductUnit
	}
	var all []row
	for rows.Next() {
		var r row
		var side string
		var f db.Decimal
		if err := rows.Scan(&r.u.ID, &r.pid, &r.u.UnitID, &r.u.Unit, &side, &f); err != nil {
			rows.Close()
			return nil, err
		}
		r.u.BigSide = units.BigSide(side)
		r.u.Factor = f.Rat
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, r := range all {
		p := byID[r.pid]
		p.Units = append(p.Units, r.u)
	}
	// Con trỏ tới phần tử trong slice chỉ lấy sau khi slice đã đủ.
	unitByID := map[int64]*ProductUnit{}
	for _, p := range byID {
		for i := range p.Units {
			unitByID[p.Units[i].ID] = &p.Units[i]
		}
	}
	return unitByID, nil
}

func loadCodes(ctx context.Context, c db.Conn, ids []int64, byID map[int64]*Product, unitByID map[int64]*ProductUnit) error {
	// Hàng đã xóa: mã đã giải phóng vẫn hiện (để quản trị viên xem); hàng còn: chỉ mã chưa giải phóng.
	rows, err := c.Query(ctx, `SELECT pc.product_id, pc.product_unit_id, pc.code, pc.kind
		FROM product_codes pc JOIN products p ON p.id = pc.product_id
		WHERE pc.product_id = ANY($1) AND (pc.released_at IS NULL OR p.deleted_at IS NOT NULL)
		ORDER BY pc.product_id, pc.created_at, pc.id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pid int64
		var puID *int64
		var code, kind string
		if err := rows.Scan(&pid, &puID, &code, &kind); err != nil {
			rows.Close()
			return err
		}
		switch {
		case kind == "current":
		case puID != nil && unitByID[*puID] != nil:
			u := unitByID[*puID]
			u.OldCodes = append(u.OldCodes, code)
		default:
			byID[pid].OldCodes = append(byID[pid].OldCodes, code)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = c.Query(ctx, `SELECT b.product_id, b.product_unit_id, b.barcode
		FROM barcodes b JOIN products p ON p.id = b.product_id
		WHERE b.product_id = ANY($1) AND (b.released_at IS NULL OR p.deleted_at IS NOT NULL)
		ORDER BY b.product_id, b.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var puID *int64
		var bc string
		if err := rows.Scan(&pid, &puID, &bc); err != nil {
			return err
		}
		if puID != nil && unitByID[*puID] != nil {
			unitByID[*puID].Barcode = bc
		} else {
			byID[pid].Barcode = bc
		}
	}
	return rows.Err()
}

func loadRecipes(ctx context.Context, c db.Conn, ids []int64, byID map[int64]*Product) error {
	rows, err := c.Query(ctx, `SELECT r.product_id, r.material_id, m.code, m.name, r.material_qty
		FROM product_recipes r JOIN products m ON m.id = r.material_id
		WHERE r.product_id = ANY($1) ORDER BY r.product_id, m.code COLLATE "C"`, ids) // khớp sort trong Go (so từng byte)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		r := Recipe{}
		var q db.Decimal
		if err := rows.Scan(&pid, &r.MaterialID, &r.MaterialCode, &r.MaterialName, &q); err != nil {
			return err
		}
		r.Qty = q.Rat
		byID[pid].Recipes = append(byID[pid].Recipes, r)
	}
	return rows.Err()
}
