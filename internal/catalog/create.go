package catalog

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
	"thuantien/internal/units"
)

// FieldErrors là lỗi theo ô của form thêm, sửa: khóa là tên ô (code, name, category, brand,
// base_unit, barcode, weight_kg, attributes, units, old_codes, family, material), giá trị là lời báo
// tiếng Việt hiện ngay dưới ô (tiêu chí 4.9).
type FieldErrors map[string]string

func (e FieldErrors) Error() string {
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e[k])
	}
	return strings.Join(parts, "; ")
}

func (e FieldErrors) add(field, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if e[field] != "" {
		e[field] += "; " + msg
		return
	}
	e[field] = msg
}

// CreateProduct thêm một hàng từ màn hình (câu chuyện 4). Kiểm luật nghiệp vụ trước khi ghi; có ô sai
// thì trả FieldErrors và không ghi gì. Hàng vào nhóm cùng loại đã có thì lấy tên, nhóm, thương hiệu
// của nhóm. Phải chạy trong giao dịch.
func CreateProduct(ctx context.Context, c db.Conn, op Op, in ProductInput) (int64, error) {
	in.Normalize()
	fe, err := validate(ctx, c, &in, nil)
	if err != nil {
		return 0, err
	}
	if len(fe) > 0 {
		return 0, fe
	}
	return SaveProduct(ctx, c, op, in, nil)
}

// validate kiểm một hàng sắp ghi (self nil = thêm mới). Điền tên, nhóm, thương hiệu từ nhóm cùng loại
// khi ô để trống.
func validate(ctx context.Context, c db.Conn, in *ProductInput, self *Product) (FieldErrors, error) {
	fe := FieldErrors{}
	var selfID int64
	if self != nil {
		selfID = self.ID
	}
	if in.Code == "" {
		fe.add("code", "chưa có mã hàng")
	}

	// Nhóm cùng loại: tên, nhóm, thương hiệu chung (FR-009).
	var familyID int64
	if in.FamilyCode != "" {
		var name, brand string
		var cat int64
		err := c.QueryRow(ctx, `SELECT f.id, f.name, f.category_id, COALESCE(b.name, '') FROM product_families f
			LEFT JOIN brands b ON b.id = f.brand_id WHERE f.code = $1`, in.FamilyCode).Scan(&familyID, &name, &cat, &brand)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			// Nhóm mới: tạo khi ghi, lấy tên, nhóm, thương hiệu của hàng này.
		case err != nil:
			return nil, err
		default:
			path, err := CategoryPath(ctx, c, cat)
			if err != nil {
				return nil, err
			}
			shared := func(field, label string, value *string, want string, same func(a, b string) bool) {
				if *value == "" {
					*value = want
				} else if !same(*value, want) {
					fe.add(field, "hàng thuộc nhóm cùng loại %s có %s %q: sửa %s ở nhóm cùng loại", in.FamilyCode, label, want, label)
				}
			}
			exact := func(a, b string) bool { return a == b }
			shared("name", "tên", &in.Name, name, exact)
			shared("category", "nhóm", &in.CategoryPath, path, strings.EqualFold)
			// Thương hiệu trống được phép ở nhóm: chỉ báo khi gõ một thương hiệu khác.
			if in.Brand == "" {
				in.Brand = brand
			} else if brand == "" {
				fe.add("brand", "nhóm cùng loại %s chưa có thương hiệu: thêm thương hiệu ở nhóm cùng loại", in.FamilyCode)
			} else if !strings.EqualFold(in.Brand, brand) {
				fe.add("brand", "hàng thuộc nhóm cùng loại %s có thương hiệu %q: sửa thương hiệu ở nhóm cùng loại", in.FamilyCode, brand)
			}
		}
	}

	if in.Name == "" && fe["name"] == "" {
		fe.add("name", "chưa có tên hàng")
	}
	if in.CategoryPath == "" {
		if fe["category"] == "" {
			fe.add("category", "chưa chọn nhóm hàng")
		}
	} else if _, err := SplitCategoryPath(in.CategoryPath); err != nil {
		fe.add("category", "%v", err)
	}
	if in.BaseUnit == "" {
		fe.add("base_unit", "chưa có đơn vị cơ bản")
	}
	if in.WeightKg != nil && in.WeightKg.Sign() <= 0 {
		fe.add("weight_kg", "trọng lượng phải lớn hơn 0 (để trống nếu chưa biết)")
	}

	// Thuộc tính.
	seenAttr := map[string]bool{}
	for _, a := range in.Attributes {
		switch {
		case a.Name == "" || a.Value == "":
			fe.add("attributes", "thuộc tính phải có cả tên và giá trị")
		case seenAttr[strings.ToLower(a.Name)]:
			fe.add("attributes", "thuộc tính %s ghi hai lần", a.Name)
		default:
			seenAttr[strings.ToLower(a.Name)] = true
		}
	}
	if familyID != 0 && fe["attributes"] == "" {
		var other string
		err := c.QueryRow(ctx, `SELECT code FROM products WHERE family_id = $1 AND attr_signature = $2
			AND deleted_at IS NULL AND id <> $3 ORDER BY code LIMIT 1`, familyID, AttrSignature(in.Attributes), selfID).Scan(&other)
		switch {
		case err == nil:
			fe.add("attributes", "trùng toàn bộ thuộc tính với hàng %s trong nhóm cùng loại %s", other, in.FamilyCode)
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	}

	// Đơn vị quy đổi (FR-005, FR-007).
	seenUnit := map[string]bool{in.BaseUnit: true}
	for _, u := range in.Units {
		switch {
		case u.Unit == "":
			fe.add("units", "đơn vị quy đổi chưa có tên")
		case u.Unit == in.BaseUnit:
			fe.add("units", "đơn vị %s trùng đơn vị cơ bản", u.Unit)
		case seenUnit[u.Unit]:
			fe.add("units", "đơn vị %s ghi hai lần", u.Unit)
		default:
			if err := (units.Conversion{Unit: u.Unit, BigSide: u.BigSide, Factor: u.Factor}).Valid(); err != nil {
				fe.add("units", "đơn vị %s: %v", u.Unit, err)
			}
		}
		seenUnit[u.Unit] = true
	}

	// Mã, mã cũ, mã vạch: không trùng mã chưa giải phóng của hàng khác (FR-001, FR-018).
	type want struct{ field, code string }
	var codes []want
	if in.Code != "" {
		codes = append(codes, want{"code", in.Code})
	}
	for _, oc := range in.OldCodes {
		codes = append(codes, want{"old_codes", oc})
	}
	for _, u := range in.Units {
		for _, oc := range u.OldCodes {
			codes = append(codes, want{"units", oc})
		}
	}
	seenCode := map[string]bool{}
	var list []string
	for _, w := range codes {
		if seenCode[w.code] {
			fe.add(w.field, "mã %s ghi hai lần", w.code)
		}
		seenCode[w.code] = true
		list = append(list, w.code)
	}
	owners, err := codeOwners(ctx, c, `SELECT pc.code, p.code FROM product_codes pc JOIN products p ON p.id = pc.product_id
		WHERE pc.released_at IS NULL AND pc.code = ANY($1) AND p.id <> $2`, list, selfID)
	if err != nil {
		return nil, err
	}
	for _, w := range codes {
		if o, ok := owners[w.code]; ok {
			fe.add(w.field, "mã %s đã thuộc hàng %s", w.code, o)
		}
	}
	var barcodes []want
	if in.Barcode != "" {
		barcodes = append(barcodes, want{"barcode", in.Barcode})
	}
	for _, u := range in.Units {
		if u.Barcode != "" {
			barcodes = append(barcodes, want{"units", u.Barcode})
		}
	}
	seenCode = map[string]bool{}
	list = nil
	for _, w := range barcodes {
		if seenCode[w.code] {
			fe.add(w.field, "mã vạch %s ghi hai lần", w.code)
		}
		seenCode[w.code] = true
		list = append(list, w.code)
	}
	owners, err = codeOwners(ctx, c, `SELECT b.barcode, p.code FROM barcodes b JOIN products p ON p.id = b.product_id
		WHERE b.released_at IS NULL AND b.barcode = ANY($1) AND p.id <> $2`, list, selfID)
	if err != nil {
		return nil, err
	}
	for _, w := range barcodes {
		if o, ok := owners[w.code]; ok {
			fe.add(w.field, "mã vạch %s đã thuộc hàng %s", w.code, o)
		}
	}

	if len(in.Images) > MaxImages && self == nil { // FR-040: thêm mới; hàng đã có giữ ảnh nhập từ file
		fe.add("images", "tối đa %d ảnh (đang có %d)", MaxImages, len(in.Images))
	}

	// Hàng chế biến: một hoặc nhiều nguyên liệu, được là hàng chế biến, không thành vòng (FR-012).
	if len(in.Materials) > 0 && in.MadeToOrder { // FR-039: một hàng một loại
		fe.add("material", "hàng chế biến không đánh dấu hàng đặt được (một hàng chỉ một loại)")
	}
	seenMat := map[string]bool{}
	for _, m := range in.Materials {
		if m.Qty == nil || m.Qty.Sign() <= 0 {
			fe.add("material", "số lượng nguyên liệu %s phải lớn hơn 0", m.Code)
		}
		if seenMat[m.Code] {
			fe.add("material", "nguyên liệu %s ghi hai lần", m.Code)
			continue
		}
		seenMat[m.Code] = true
		if m.Code == in.Code {
			fe.add("material", "nguyên liệu không được là chính nó")
			continue
		}
		var matID int64
		err := c.QueryRow(ctx, `SELECT id FROM products WHERE code = $1 AND deleted_at IS NULL`, m.Code).Scan(&matID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			fe.add("material", "nguyên liệu %s không có", m.Code)
			continue
		case err != nil:
			return nil, err
		case matID == selfID:
			fe.add("material", "nguyên liệu không được là chính nó")
			continue
		}
		if self == nil {
			continue // hàng mới chưa là nguyên liệu của hàng nào, không thành vòng được
		}
		path, err := recipePath(ctx, c, matID, selfID)
		if err != nil {
			return nil, err
		}
		if len(path) > 0 {
			fe.add("material", "nguyên liệu thành vòng: %s → %s", in.Code, strings.Join(path, " → "))
		}
	}
	return fe, nil
}

// codeOwners trả chủ (mã hàng hiện tại) của từng mã trong codes, trừ hàng exclude; sql nhận $1 là
// danh sách mã, $2 là exclude.
func codeOwners(ctx context.Context, c db.Conn, sql string, codes []string, exclude int64) (map[string]string, error) {
	out := map[string]string{}
	if len(codes) == 0 {
		return out, nil
	}
	rows, err := c.Query(ctx, sql, codes, exclude)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code, owner string
		if err := rows.Scan(&code, &owner); err != nil {
			return nil, err
		}
		out[code] = owner
	}
	return out, rows.Err()
}

// recipePath tìm đường từ hàng from đi xuống các nguyên liệu (qua nhiều bước) tới hàng to; trả mã các
// hàng trên đường (từ from tới to), rỗng nếu không tới.
func recipePath(ctx context.Context, c db.Conn, from, to int64) ([]string, error) {
	var path []string
	err := c.QueryRow(ctx, `WITH RECURSIVE down(id, path) AS (
			SELECT p.id, ARRAY[p.code] FROM products p WHERE p.id = $1
			UNION ALL
			SELECT r.material_id, d.path || m.code
			FROM down d JOIN product_recipes r ON r.product_id = d.id JOIN products m ON m.id = r.material_id
			WHERE NOT m.code = ANY(d.path)
		)
		SELECT path FROM down WHERE id = $2 LIMIT 1`, from, to).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return path, err
}
