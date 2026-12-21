package catalog

import (
	"context"
	"math/big"
	"strings"

	"thuantien/internal/db"
	"thuantien/internal/units"
)

// Detail là trang chi tiết một hàng (tiêu chí 3.4, 3.5).
type Detail struct {
	Product *Product
	Weight  string     // kg trên 1 đơn vị cơ bản; rỗng = chưa có
	Units   []UnitLine // đơn vị quy đổi (không gồm đơn vị cơ bản)
	Family  []FamilyMember
	UsedBy  []Ref // hàng chế biến dùng hàng này làm nguyên liệu
}

// UnitLine là một đơn vị quy đổi kèm câu quy đổi và trọng lượng (FR-013).
type UnitLine struct {
	Unit     string
	Sentence string // "1 cây = 6 mét"
	Weight   string // kg trên 1 đơn vị này; rỗng = chưa có
	Barcode  string
	OldCodes []string
}

// FamilyMember là một hàng cùng loại; Attrs là giá trị thuộc tính để phân biệt (vd "20x40mm, 1.2mm").
type FamilyMember struct {
	ID         int64
	Code       string
	Name       string
	Attrs      string
	Attributes []Attr // theo thứ tự của hàng
	Status     Status
}

// Ref là tham chiếu ngắn tới một hàng.
type Ref struct {
	ID   int64
	Code string
	Name string
}

// GetDetail đọc hàng id cùng đơn vị, hàng cùng loại, hàng chế biến dùng nó.
func GetDetail(ctx context.Context, c db.Conn, id int64) (*Detail, error) {
	p, err := GetProduct(ctx, c, id)
	if err != nil {
		return nil, err
	}
	d := &Detail{Product: p, Weight: kg(p.WeightKg)}
	set := p.UnitSet()
	for _, u := range p.Units {
		line := UnitLine{Unit: u.Unit, Sentence: u.Sentence(p.BaseUnit), Barcode: u.Barcode, OldCodes: u.OldCodes}
		if p.WeightKg != nil {
			if w, err := set.WeightPer(p.WeightKg, u.Unit); err == nil {
				line.Weight = kg(w)
			}
		}
		d.Units = append(d.Units, line)
	}
	if p.FamilyID != nil {
		members, err := loadProducts(ctx, c, `p.family_id = $1 AND p.deleted_at IS NULL`, *p.FamilyID)
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			var vals []string
			for _, a := range m.Attributes {
				vals = append(vals, a.Value)
			}
			d.Family = append(d.Family, FamilyMember{ID: m.ID, Code: m.Code, Name: m.Name, Attrs: strings.Join(vals, ", "), Attributes: m.Attributes, Status: m.Status})
		}
	}
	rows, err := c.Query(ctx, `SELECT p.id, p.code, p.name FROM product_recipes r JOIN products p ON p.id = r.product_id
		WHERE r.material_id = $1 AND p.deleted_at IS NULL ORDER BY p.code`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Ref
		if err := rows.Scan(&r.ID, &r.Code, &r.Name); err != nil {
			return nil, err
		}
		d.UsedBy = append(d.UsedBy, r)
	}
	return d, rows.Err()
}

// kg viết trọng lượng để hiển thị; nil = rỗng; số không viết hết được có dấu "≈".
func kg(r *big.Rat) string {
	if r == nil {
		return ""
	}
	s, exact := units.FormatDecimal(r)
	if !exact {
		return "≈" + s
	}
	return s
}
