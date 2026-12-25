package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/db"
	"thuantien/internal/money"
	"thuantien/internal/pricing"
)

// SaveProduct ghi một hàng: existing nil thì thêm, có thì sửa cho giống in. Tạo tên còn thiếu (nhóm,
// thương hiệu, đơn vị, thuộc tính), nhóm cùng loại; ghi nhật ký từng trường đổi (hoặc bản chụp khi
// thêm). Phải chạy trong giao dịch (c là pgx.Tx); kiểm luật nghiệp vụ là việc của nơi gọi (PlanImport,
// màn hình thêm, sửa) trước khi gọi, cơ sở dữ liệu chặn lần cuối bằng ràng buộc.
func SaveProduct(ctx context.Context, c db.Conn, op Op, in ProductInput, existing *Product) (int64, error) {
	in.Normalize()
	r := &resolved{}
	if err := r.resolve(ctx, c, op, in); err != nil {
		return 0, err
	}
	status := StatusActive
	if !in.Active {
		status = StatusDiscontinued
	}
	var id int64
	if existing == nil {
		err := c.QueryRow(ctx, `INSERT INTO products (code, name, category_id, brand_id, base_unit_id, weight_kg, description,
				family_id, attr_signature, is_made_to_order, status, search_text, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13) RETURNING id`,
			in.Code, in.Name, r.category, r.brand, r.baseUnit, db.Dec(in.WeightKg), in.Description,
			r.family, AttrSignature(in.Attributes), in.MadeToOrder, string(status), SearchText(in.Name, in.Attributes), op.ActorID).Scan(&id)
		if err != nil {
			return 0, fmt.Errorf("thêm hàng %s: %w", in.Code, err)
		}
		if _, err := c.Exec(ctx, `INSERT INTO product_codes (code, product_id, kind) VALUES ($1, $2, 'current')`, in.Code, id); err != nil {
			return 0, fmt.Errorf("mã %s: %w", in.Code, err)
		}
	} else {
		id = existing.ID
		_, err := c.Exec(ctx, `UPDATE products SET name = $2, category_id = $3, brand_id = $4, base_unit_id = $5, weight_kg = $6,
				description = $7, family_id = $8, attr_signature = $9, is_made_to_order = $10, status = $11,
				search_text = $12, updated_by = $13, updated_at = now()
			WHERE id = $1`,
			id, in.Name, r.category, r.brand, r.baseUnit, db.Dec(in.WeightKg), in.Description,
			r.family, AttrSignature(in.Attributes), in.MadeToOrder, string(status), SearchText(in.Name, in.Attributes), op.ActorID)
		if err != nil {
			return 0, fmt.Errorf("sửa hàng %s: %w", in.Code, err)
		}
	}
	if err := saveAttributes(ctx, c, id, in, r); err != nil {
		return 0, err
	}
	unitIDs, err := saveUnits(ctx, c, op, id, in, r, existing)
	if err != nil {
		return 0, err
	}
	if err := saveBarcode(ctx, c, id, nil, in.Barcode); err != nil {
		return 0, err
	}
	for i, u := range in.Units {
		uid := unitIDs[i]
		if err := saveBarcode(ctx, c, id, &uid, u.Barcode); err != nil {
			return 0, err
		}
	}
	if err := saveOldCodes(ctx, c, id, in, unitIDs); err != nil {
		return 0, err
	}
	if err := saveRecipe(ctx, c, id, in); err != nil {
		return 0, err
	}
	if err := saveImages(ctx, c, op, id, in.Images); err != nil {
		return 0, err
	}
	if existing != nil && existing.BaseUnit != in.BaseUnit {
		// Tiêu chí 1.7: giá đơn vị cơ bản cũ không thành giá đơn vị cơ bản mới.
		if err := dropPrices(ctx, c, op, id, nil, existing.BaseUnit); err != nil {
			return 0, err
		}
	}
	if err := savePrices(ctx, c, op, id, in, unitIDs, existing); err != nil {
		return 0, err
	}
	if existing == nil {
		return id, op.record(ctx, c, audit.Entry{Action: audit.Create, EntityType: audit.Product, EntityID: id,
			New: audit.Snapshot(in.Code+" "+in.Name, Snapshot(in))})
	}
	for _, ch := range Diff(existing.Input(), in) {
		if IsPriceField(ch.Field) {
			continue // savePrices đã ghi nhật ký giá
		}
		oldV, newV := audit.Text(ch.Old), audit.Text(ch.New)
		switch ch.Field {
		case "category":
			oldV, newV = audit.Ref(existing.CategoryID, ch.Old), audit.Ref(r.category, ch.New)
		case "base_unit":
			oldV, newV = audit.Ref(existing.BaseUnitID, ch.Old), audit.Ref(r.baseUnit, ch.New)
		case "brand":
			oldV, newV = optRef(existing.BrandID, ch.Old), optRef(r.brand, ch.New)
		case "family":
			oldV, newV = optRef(existing.FamilyID, ch.Old), optRef(r.family, ch.New)
		}
		if err := op.record(ctx, c, audit.Entry{Action: audit.Update, EntityType: audit.Product, EntityID: id,
			Field: ch.Field, Old: oldV, New: newV}); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func optRef(id *int64, text string) *audit.Value {
	if id == nil {
		return audit.Text(text)
	}
	return audit.Ref(*id, text)
}

// saveImages ghi ảnh của hàng theo đúng thứ tự imgs (FR-038). Ảnh chưa có dòng trong images thì thêm
// (tệp đã ở kho từ bước xem trước). Ảnh đã gắn với hàng mà imgs không ghi link gốc (vd nhập lại file
// xuất) thì giữ link gốc cũ.
func saveImages(ctx context.Context, c db.Conn, op Op, id int64, imgs []ImageRef) error {
	sources := map[string]string{}
	var oldKeys []string
	rows, err := c.Query(ctx, `SELECT image_key, COALESCE(source_url, '') FROM product_images WHERE product_id = $1 ORDER BY position`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k, src string
		if err := rows.Scan(&k, &src); err != nil {
			rows.Close()
			return err
		}
		sources[k] = src
		oldKeys = append(oldKeys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// Bỏ ảnh lặp (giữ lần đầu); link gốc mới thay link cũ, không có thì giữ link cũ.
	var want []ImageRef
	seen := map[string]bool{}
	same := true
	for _, im := range imgs {
		if seen[im.Key] {
			continue
		}
		seen[im.Key] = true
		if im.SourceURL == "" {
			im.SourceURL = sources[im.Key]
		}
		n := len(want)
		if n >= len(oldKeys) || oldKeys[n] != im.Key || sources[im.Key] != im.SourceURL {
			same = false
		}
		want = append(want, im)
	}
	if same && len(want) == len(oldKeys) {
		return nil // không đổi: giữ nguyên dòng (ai thêm, lúc nào)
	}
	if _, err := c.Exec(ctx, `DELETE FROM product_images WHERE product_id = $1`, id); err != nil {
		return err
	}
	for i, im := range want {
		if _, err := c.Exec(ctx, `INSERT INTO images (key, width, height) VALUES ($1, $2, $3) ON CONFLICT (key) DO NOTHING`,
			im.Key, im.Width, im.Height); err != nil {
			return fmt.Errorf("ảnh %s: %w", im.Key, err)
		}
		if _, err := c.Exec(ctx, `INSERT INTO product_images (product_id, position, image_key, source_url, created_by)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5)`, id, i+1, im.Key, im.SourceURL, op.ActorID); err != nil {
			return fmt.Errorf("ảnh %s: %w", im.Key, err)
		}
	}
	return nil
}

// Snapshot là bản chụp đầy đủ một hàng cho nhật ký (create, delete; restore chưa dùng ở 0.1.0): số viết dạng thập
// phân, để đọc được và dựng lại được hàng.
func Snapshot(in ProductInput) map[string]any {
	us := make([]map[string]any, 0, len(in.Units))
	for _, u := range in.Units {
		us = append(us, map[string]any{"unit": u.Unit, "big_side": string(u.BigSide), "factor": DecimalText(u.Factor),
			"barcode": u.Barcode, "old_codes": u.OldCodes})
	}
	attrs := make([]map[string]string, 0, len(in.Attributes))
	for _, a := range in.Attributes {
		attrs = append(attrs, map[string]string{"name": a.Name, "value": a.Value})
	}
	return map[string]any{
		"code": in.Code, "name": in.Name, "category": in.CategoryPath, "brand": in.Brand, "base_unit": in.BaseUnit,
		"barcode": in.Barcode, "weight_kg": DecimalText(in.WeightKg), "description": in.Description, "images": ImagesText(in.Images),
		"family": in.FamilyCode, "attributes": attrs, "units": us, "old_codes": in.OldCodes,
		"materials": RecipeText(in.Materials), "made_to_order": in.MadeToOrder, "active": in.Active,
	}
}

// resolved là id của các tên trong một ProductInput.
type resolved struct {
	category   int64
	brand      *int64
	baseUnit   int64
	family     *int64
	attributes []int64
	units      []int64
}

func (r *resolved) resolve(ctx context.Context, c db.Conn, op Op, in ProductInput) error {
	var err error
	if r.category, err = EnsureCategoryPath(ctx, c, op, in.CategoryPath); err != nil {
		return err
	}
	if in.Brand != "" {
		b, err := EnsureBrand(ctx, c, op, in.Brand)
		if err != nil {
			return err
		}
		r.brand = &b
	}
	if r.baseUnit, err = EnsureUnit(ctx, c, op, in.BaseUnit); err != nil {
		return err
	}
	for _, a := range in.Attributes {
		id, err := EnsureAttribute(ctx, c, op, a.Name)
		if err != nil {
			return err
		}
		r.attributes = append(r.attributes, id)
	}
	for _, u := range in.Units {
		id, err := EnsureUnit(ctx, c, op, u.Unit)
		if err != nil {
			return err
		}
		r.units = append(r.units, id)
	}
	if in.FamilyCode != "" {
		f, err := ensureFamily(ctx, c, op, in.FamilyCode, in.Name, r.category, r.brand)
		if err != nil {
			return err
		}
		r.family = &f
	}
	return nil
}

// ensureFamily trả id nhóm cùng loại theo mã, tạo nếu chưa có; tên, nhóm, thương hiệu chung của nhóm
// lấy theo hàng đang ghi (data-model.md product_families).
func ensureFamily(ctx context.Context, c db.Conn, op Op, code, name string, category int64, brand *int64) (int64, error) {
	var id, oldCat int64
	var oldName string
	var oldBrand *int64
	err := c.QueryRow(ctx, `SELECT id, name, category_id, brand_id FROM product_families WHERE code = $1`, code).
		Scan(&id, &oldName, &oldCat, &oldBrand)
	if errors.Is(err, pgx.ErrNoRows) {
		err = c.QueryRow(ctx, `INSERT INTO product_families (code, name, category_id, brand_id) VALUES ($1, $2, $3, $4) RETURNING id`,
			code, name, category, brand).Scan(&id)
		if err != nil {
			return 0, fmt.Errorf("tạo nhóm cùng loại %s: %w", code, err)
		}
		return id, op.record(ctx, c, audit.Entry{Action: audit.Create, EntityType: audit.ProductFamily, EntityID: id,
			New: audit.Text(code + " " + name)})
	}
	if err != nil {
		return 0, err
	}
	sameBrand := (oldBrand == nil && brand == nil) || (oldBrand != nil && brand != nil && *oldBrand == *brand)
	if oldName == name && oldCat == category && sameBrand {
		return id, nil
	}
	if _, err := c.Exec(ctx, `UPDATE product_families SET name = $2, category_id = $3, brand_id = $4, updated_at = now() WHERE id = $1`,
		id, name, category, brand); err != nil {
		return 0, err
	}
	if oldName != name {
		if err := op.record(ctx, c, audit.Entry{Action: audit.Update, EntityType: audit.ProductFamily, EntityID: id,
			Field: "name", Old: audit.Text(oldName), New: audit.Text(name)}); err != nil {
			return 0, err
		}
	}
	if oldCat != category {
		if err := op.record(ctx, c, audit.Entry{Action: audit.Update, EntityType: audit.ProductFamily, EntityID: id,
			Field: "category", Old: audit.Ref(oldCat, ""), New: audit.Ref(category, "")}); err != nil {
			return 0, err
		}
	}
	if !sameBrand {
		if err := op.record(ctx, c, audit.Entry{Action: audit.Update, EntityType: audit.ProductFamily, EntityID: id,
			Field: "brand", Old: optRef(oldBrand, ""), New: optRef(brand, "")}); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func saveAttributes(ctx context.Context, c db.Conn, id int64, in ProductInput, r *resolved) error {
	if _, err := c.Exec(ctx, `DELETE FROM product_attributes WHERE product_id = $1`, id); err != nil {
		return err
	}
	for i, a := range in.Attributes {
		if _, err := c.Exec(ctx, `INSERT INTO product_attributes (product_id, attribute_id, value, position) VALUES ($1, $2, $3, $4)`,
			id, r.attributes[i], a.Value, i); err != nil {
			return fmt.Errorf("thuộc tính %s của %s: %w", a.Name, in.Code, err)
		}
	}
	return nil
}

// saveUnits cập nhật đơn vị quy đổi theo tên đơn vị: giữ id của đơn vị còn, thêm đơn vị mới, bỏ đơn vị
// không còn (mã vạch của nó được giải phóng; mã cũ của nó thành mã cũ của hàng). Trả id theo thứ tự
// in.Units.
func saveUnits(ctx context.Context, c db.Conn, op Op, id int64, in ProductInput, r *resolved, existing *Product) ([]int64, error) {
	have := map[int64]int64{}   // unit_id → product_units.id
	names := map[int64]string{} // product_units.id → tên đơn vị
	if existing != nil {
		for _, u := range existing.Units {
			have[u.UnitID] = u.ID
			names[u.ID] = u.Unit
		}
	}
	keep := map[int64]bool{}
	out := make([]int64, len(in.Units))
	for i, u := range in.Units {
		unitID := r.units[i]
		if puID, ok := have[unitID]; ok {
			if _, err := c.Exec(ctx, `UPDATE product_units SET big_side = $2, factor = $3, position = $4 WHERE id = $1`,
				puID, string(u.BigSide), db.Dec(u.Factor), i); err != nil {
				return nil, fmt.Errorf("đơn vị %s của %s: %w", u.Unit, in.Code, err)
			}
			out[i] = puID
			keep[puID] = true
			continue
		}
		err := c.QueryRow(ctx, `INSERT INTO product_units (product_id, unit_id, big_side, factor, position) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			id, unitID, string(u.BigSide), db.Dec(u.Factor), i).Scan(&out[i])
		if err != nil {
			return nil, fmt.Errorf("đơn vị %s của %s: %w", u.Unit, in.Code, err)
		}
	}
	for _, puID := range have {
		if keep[puID] {
			continue
		}
		if _, err := c.Exec(ctx, `UPDATE barcodes SET released_at = now() WHERE product_unit_id = $1 AND released_at IS NULL`, puID); err != nil {
			return nil, err
		}
		if err := dropPrices(ctx, c, op, id, &puID, names[puID]); err != nil {
			return nil, err
		}
		if _, err := c.Exec(ctx, `DELETE FROM product_units WHERE id = $1`, puID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// savePrices ghi giá trong in.Prices (nil: không đụng) qua pricing.Apply: cột file không có thì giữ giá
// đang có. Quyền edit_price do nơi gọi kiểm (ApplyImport).
func savePrices(ctx context.Context, c db.Conn, op Op, id int64, in ProductInput, unitIDs []int64, existing *Product) error {
	if in.Prices == nil {
		return nil
	}
	var cur Prices
	if existing != nil {
		cur = existing.Prices.current(existing.BaseUnit, in.BaseUnit)
		changed := false
		priceDiff(existing.Input(), in, func(string, string, string, string) { changed = true })
		if !changed {
			return nil
		}
	}
	var ups []pricing.UnitPriceInput
	put := func(unitID int64, o, n PriceCell) {
		m := in.Prices.merge(o, n)
		if existing == nil && m.Price == nil && m.Floor == nil {
			return
		}
		ups = append(ups, pricing.UnitPriceInput{UnitID: unitID, Price: m.Price, Floor: m.Floor})
	}
	put(0, cur.Base, in.Prices.Base)
	for i, u := range in.Units {
		put(unitIDs[i], cur.Units[u.Unit], in.Prices.Units[u.Unit])
	}
	var allow *bool
	if in.Prices.HasAllow && (existing != nil || in.Prices.AllowBelowFloor) {
		allow = &in.Prices.AllowBelowFloor
	}
	if len(ups) == 0 && allow == nil {
		return nil
	}
	if err := pricing.Apply(ctx, c, op.ActorID, op.BatchID, id, ups, allow); err != nil {
		return fmt.Errorf("giá của %s: %w", in.Code, err)
	}
	return nil
}

// dropPrices xóa giá (mọi bảng giá) của một đơn vị không còn: đơn vị quy đổi puID sắp bị bỏ (tiêu chí 1.8),
// hoặc đơn vị cơ bản cũ khi đổi đơn vị cơ bản (puID nil, tiêu chí 1.7). Nhật ký ghi giá cũ như sửa giá
// tay (specs/002-ban-hang-tai-quay data-model.md price_list_items, "Nhật ký sửa giá").
func dropPrices(ctx context.Context, c db.Conn, op Op, productID int64, puID *int64, unit string) error {
	rows, err := c.Query(ctx, `DELETE FROM price_list_items WHERE product_id = $1
		AND product_unit_id IS NOT DISTINCT FROM $2 RETURNING price, floor_price`, productID, puID)
	if err != nil {
		return err
	}
	type old struct{ price, floor *int64 }
	var gone []old
	for rows.Next() {
		var o old
		if err := rows.Scan(&o.price, &o.floor); err != nil {
			rows.Close()
			return err
		}
		gone = append(gone, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, o := range gone {
		for _, f := range []struct {
			field string
			v     *int64
		}{{"price:" + unit, o.price}, {"floor_price:" + unit, o.floor}} {
			if f.v == nil {
				continue
			}
			if err := op.record(ctx, c, audit.Entry{Action: audit.Update, EntityType: audit.ProductUnitPrice, EntityID: productID,
				Field: f.field, Old: &audit.Value{Value: *f.v, Text: money.Format(*f.v)}, New: &audit.Value{Text: ""}}); err != nil {
				return err
			}
		}
	}
	return nil
}

// saveBarcode đặt mã vạch của hàng (unit nil) hoặc của một đơn vị: mã vạch cũ khác thì giải phóng.
func saveBarcode(ctx context.Context, c db.Conn, id int64, unit *int64, barcode string) error {
	var cur string
	var curID int64
	err := c.QueryRow(ctx, `SELECT id, barcode FROM barcodes
		WHERE product_id = $1 AND product_unit_id IS NOT DISTINCT FROM $2 AND released_at IS NULL`, id, unit).Scan(&curID, &cur)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if cur == barcode {
		return nil
	}
	if curID != 0 {
		if _, err := c.Exec(ctx, `UPDATE barcodes SET released_at = now() WHERE id = $1`, curID); err != nil {
			return err
		}
	}
	if barcode == "" {
		return nil
	}
	if _, err := c.Exec(ctx, `INSERT INTO barcodes (barcode, product_id, product_unit_id) VALUES ($1, $2, $3)`, barcode, id, unit); err != nil {
		return fmt.Errorf("mã vạch %s: %w", barcode, err)
	}
	return nil
}

// saveOldCodes thêm mã cũ chưa có. Mã cũ không bao giờ bị bỏ (FR-018).
func saveOldCodes(ctx context.Context, c db.Conn, id int64, in ProductInput, unitIDs []int64) error {
	rows, err := c.Query(ctx, `SELECT code FROM product_codes WHERE product_id = $1 AND released_at IS NULL`, id)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			return err
		}
		have[code] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	insert := func(code, kind string, unit *int64) error {
		if have[code] {
			return nil
		}
		have[code] = true
		if _, err := c.Exec(ctx, `INSERT INTO product_codes (code, product_id, product_unit_id, kind) VALUES ($1, $2, $3, $4)`,
			code, id, unit, kind); err != nil {
			return fmt.Errorf("mã cũ %s: %w", code, err)
		}
		return nil
	}
	for _, code := range in.OldCodes {
		if err := insert(code, "former", nil); err != nil {
			return err
		}
	}
	for i, u := range in.Units {
		uid := unitIDs[i]
		for _, code := range u.OldCodes {
			if err := insert(code, "kiotviet_unit", &uid); err != nil {
				return err
			}
		}
	}
	return nil
}

// saveRecipe thay công thức của hàng id bằng in.Materials (rỗng = không còn là hàng chế biến).
func saveRecipe(ctx context.Context, c db.Conn, id int64, in ProductInput) error {
	if _, err := c.Exec(ctx, `DELETE FROM product_recipes WHERE product_id = $1`, id); err != nil {
		return err
	}
	for _, m := range in.Materials {
		var mat int64
		// FOR SHARE: xóa nguyên liệu cùng lúc phải chờ giao dịch này, rồi thấy hàng này dùng nó (FR-017).
		err := c.QueryRow(ctx, `SELECT id FROM products WHERE code = $1 AND deleted_at IS NULL FOR SHARE`, m.Code).Scan(&mat)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("nguyên liệu %s không có", m.Code)
		}
		if err != nil {
			return err
		}
		_, err = c.Exec(ctx, `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, $3)`,
			id, mat, db.Dec(m.Qty))
		if err != nil {
			return fmt.Errorf("công thức %s: %s", in.Code, strings.TrimSpace(err.Error()))
		}
	}
	return nil
}
