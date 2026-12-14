package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// FamilyInput là phần chung của một nhóm cùng loại sửa được ở màn hình nhóm (FR-009).
type FamilyInput struct {
	Name         string
	CategoryPath string
	Brand        string
}

// UpdateFamily sửa tên, nhóm, thương hiệu chung của nhóm cùng loại familyID và đổi theo cho mọi hàng
// (chưa xóa) trong nhóm, cùng một giao dịch; nhật ký ghi từng hàng (data-model.md
// product_families.code). Có ô sai thì trả FieldErrors, không ghi gì.
func UpdateFamily(ctx context.Context, c db.Conn, op Op, familyID int64, in FamilyInput) error {
	in.Name = NormalizeName(in.Name)
	in.Brand = NormalizeName(in.Brand)
	fe := FieldErrors{}
	if in.Name == "" {
		fe.add("name", "chưa có tên hàng")
	}
	if in.CategoryPath == "" {
		fe.add("category", "chưa chọn nhóm hàng")
	} else if parts, err := SplitCategoryPath(in.CategoryPath); err != nil {
		fe.add("category", "%v", err)
	} else {
		in.CategoryPath = JoinCategoryPath(parts)
	}
	if len(fe) > 0 {
		return fe
	}
	var code string
	err := c.QueryRow(ctx, `SELECT code FROM product_families WHERE id = $1`, familyID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	cat, err := EnsureCategoryPath(ctx, c, op, in.CategoryPath)
	if err != nil {
		return err
	}
	var brand *int64
	if in.Brand != "" {
		b, err := EnsureBrand(ctx, c, op, in.Brand)
		if err != nil {
			return err
		}
		brand = &b
	}
	if _, err := ensureFamily(ctx, c, op, code, in.Name, cat, brand); err != nil {
		return err
	}
	members, err := loadProducts(ctx, c, `p.family_id = $1 AND p.deleted_at IS NULL`, familyID)
	if err != nil {
		return err
	}
	for _, p := range members {
		pin := p.Input()
		pin.Name, pin.CategoryPath, pin.Brand = in.Name, in.CategoryPath, in.Brand
		if len(Diff(p.Input(), pin)) == 0 {
			continue
		}
		if _, err := SaveProduct(ctx, c, op, pin, p); err != nil {
			return fmt.Errorf("hàng %s: %w", p.Code, err)
		}
	}
	return nil
}
