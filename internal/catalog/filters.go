package catalog

import (
	"context"

	"thuantien/internal/db"
)

// AttributeOption là một thuộc tính ở thanh lọc cùng các giá trị đang dùng (tiêu chí 3.12).
type AttributeOption struct {
	ID     int64
	Name   string
	Values []string // không lặp, xếp theo thứ tự byte
}

// AttributeOptions trả mọi thuộc tính có hàng chưa xóa đang dùng, xếp theo tên.
func AttributeOptions(ctx context.Context, c db.Conn) ([]AttributeOption, error) {
	rows, err := c.Query(ctx, `SELECT a.id, a.name, array_agg(DISTINCT pa.value COLLATE "C" ORDER BY pa.value COLLATE "C")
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
		if err := rows.Scan(&o.ID, &o.Name, &o.Values); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
