package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// auditLine là một dòng nhật ký đọc thô (JSON) để kiểm phần máy đọc được.
type auditLine struct {
	action, entity, field string
	old, new              map[string]any
	batch                 *int64
}

// T073 (data-model.md audit_log): mỗi hàm ghi của catalog sinh dòng nhật ký, và giá trị cũ, mới có phần
// máy đọc được để sau này "quay lại giá trị cũ": trường trỏ tới bản ghi khác (nhóm, thương hiệu, đơn vị
// cơ bản, nhóm cùng loại) có `id`; trường thường có `value`; thêm, xóa chép cả hàng (`snapshot`).
func TestNhatKyDuMoiThaoTac(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_audit", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: u.ID}
	var mark int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM audit_log`).Scan(&mark); err != nil {
		t.Fatal(err)
	}
	// since trả các dòng nhật ký mới từ lần gọi trước.
	since := func(t *testing.T) []auditLine {
		t.Helper()
		rows, err := tx.Query(ctx, `SELECT id, action, entity_type, COALESCE(field, ''), old_value, new_value, import_batch_id
			FROM audit_log WHERE id > $1 ORDER BY id`, mark)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []auditLine
		for rows.Next() {
			var l auditLine
			var id int64
			var oldRaw, newRaw []byte
			if err := rows.Scan(&id, &l.action, &l.entity, &l.field, &oldRaw, &newRaw, &l.batch); err != nil {
				t.Fatal(err)
			}
			if oldRaw != nil {
				json.Unmarshal(oldRaw, &l.old)
			}
			if newRaw != nil {
				json.Unmarshal(newRaw, &l.new)
			}
			mark = id
			out = append(out, l)
		}
		return out
	}
	refFields := map[string]bool{"category": true, "brand": true, "base_unit": true, "family": true}
	// readable: giá trị v (nếu có) có phần máy đọc được đúng loại trường.
	readable := func(l auditLine, v map[string]any) error {
		if v == nil {
			return nil
		}
		if _, ok := v["text"]; !ok {
			return fmt.Errorf("thiếu text: %v", v)
		}
		switch {
		case l.field == "" && (l.action == "create" || l.action == "delete") && l.entity == "product":
			if v["snapshot"] == nil {
				return fmt.Errorf("thêm, xóa hàng phải chép cả hàng: %v", v)
			}
		case refFields[l.field] && l.entity == "product":
			// Thương hiệu, nhóm cùng loại để trống thì không có id.
			if v["id"] == nil && v["text"] != "" {
				return fmt.Errorf("trường %s phải có id: %v", l.field, v)
			}
		case l.field != "":
			if v["id"] == nil && v["value"] == nil && v["text"] != "" {
				return fmt.Errorf("trường %s phải có value hoặc id: %v", l.field, v)
			}
		}
		return nil
	}
	// expect chạy fn, đòi có dòng nhật ký action trên entity, mọi dòng mới đọc được.
	expect := func(t *testing.T, name, action, entity string, fn func() error) []auditLine {
		t.Helper()
		since(t)
		if err := fn(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		lines := since(t)
		hit := false
		for _, l := range lines {
			if l.action == action && l.entity == entity {
				hit = true
			}
			for _, v := range []map[string]any{l.old, l.new} {
				if err := readable(l, v); err != nil {
					t.Errorf("%s: dòng %s %s %s: %v", name, l.action, l.entity, l.field, err)
				}
			}
		}
		if !hit {
			t.Errorf("%s: không có dòng nhật ký %s %s (có %d dòng: %+v)", name, action, entity, len(lines), lines)
		}
		return lines
	}

	in := catalog.ProductInput{Code: "NK-1", Name: "Hàng nhật ký", CategoryPath: "NK NHÓM>>NK CON", Brand: "NK Thương hiệu",
		BaseUnit: "nk-cây", Active: true, WeightKg: units.MustDecimal("2"),
		Attributes: []catalog.Attr{{Name: "NK THUỘC TÍNH", Value: "a"}},
		Units:      []catalog.UnitInput{{Unit: "nk-mét", BigSide: units.BigBase, Factor: units.MustDecimal("6")}}}
	var id int64
	lines := expect(t, "thêm hàng", "create", "product", func() (err error) {
		id, err = catalog.CreateProduct(ctx, tx, op, in)
		return err
	})
	for _, want := range []string{"category", "brand", "unit", "attribute"} {
		found := false
		for _, l := range lines {
			found = found || l.action == "create" && l.entity == want
		}
		if !found {
			t.Errorf("thêm hàng: tên tự tạo %s không có nhật ký", want)
		}
	}
	_, err = catalog.CreateProduct(ctx, tx, op, catalog.ProductInput{Code: "NK-NL", Name: "Nguyên liệu nhật ký",
		CategoryPath: "NK NHÓM", BaseUnit: "nk-cây", Active: true})
	if err != nil {
		t.Fatal(err)
	}

	expect(t, "sửa hàng", "update", "product", func() error {
		p, err := catalog.GetProduct(ctx, tx, id)
		if err != nil {
			return err
		}
		e := p.Input()
		e.Name, e.CategoryPath, e.Brand, e.WeightKg = "Hàng nhật ký sửa", "NK NHÓM", "NK Thương hiệu 2", units.MustDecimal("3")
		e.FamilyCode = "NK-NHOM-CL"
		e.Barcode = "8930000000001"
		e.OldCodes = []string{"NK-1-CU"}
		e.Materials = []catalog.MaterialLine{{Code: "NK-NL", Qty: units.MustDecimal("1")}}
		e.Attributes = []catalog.Attr{{Name: "NK THUỘC TÍNH", Value: "b"}}
		e.Units = []catalog.UnitInput{{Unit: "nk-mét", BigSide: units.BigBase, Factor: units.MustDecimal("5")}}
		return catalog.UpdateProduct(ctx, tx, op, id, e)
	})
	p, err := catalog.GetProduct(ctx, tx, id)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "sửa nhóm cùng loại", "update", "product_family", func() error {
		return catalog.UpdateFamily(ctx, tx, op, *p.FamilyID, catalog.FamilyInput{Name: "Tên chung mới", CategoryPath: "NK NHÓM>>NK CON", Brand: "NK Thương hiệu 2"})
	})
	expect(t, "thêm ảnh", "update", "product", func() error {
		return catalog.AddImage(ctx, tx, op, id, catalog.ImageRef{Key: fmt.Sprintf("%064x", 7), Width: 10, Height: 10})
	})
	expect(t, "bỏ ảnh", "update", "product", func() error {
		return catalog.RemoveImage(ctx, tx, op, id, fmt.Sprintf("%064x", 7))
	})
	var brandID int64
	expect(t, "thêm thương hiệu", "create", "brand", func() (err error) {
		brandID, err = catalog.AddListItem(ctx, tx, op, catalog.ListBrands, "NK Thương hiệu 3", nil)
		return err
	})
	expect(t, "đổi tên thương hiệu", "update", "brand", func() error {
		return catalog.RenameListItem(ctx, tx, op, catalog.ListBrands, brandID, "NK Thương hiệu 3b")
	})
	expect(t, "ngừng", "discontinue", "product", func() error {
		_, err := catalog.Discontinue(ctx, tx, op, id, true)
		return err
	})
	expect(t, "kinh doanh lại", "reactivate", "product", func() error { return catalog.Reactivate(ctx, tx, op, id) })
	expect(t, "đổi mã", "change_code", "product", func() error { return catalog.ChangeCode(ctx, tx, op, id, "NK-1-MOI") })
	other, err := catalog.CreateProduct(ctx, tx, op, catalog.ProductInput{Code: "NK-XOA", Name: "Hàng xóa nhật ký",
		CategoryPath: "NK NHÓM", BaseUnit: "nk-cây", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "xóa", "delete", "product", func() error { return catalog.DeleteProduct(ctx, tx, op, other) })

	// Nhập file: dòng nhật ký của từng hàng có import_batch_id, và có dòng của lần nhập.
	file := &catalogfile.File{Products: []catalogfile.ProductRow{
		{Code: "NK-NHAP", Name: "Hàng nhập nhật ký", CategoryPath: "NK NHÓM", BaseUnit: "nk-cây", Active: true},
		{Code: "NK-NL", Name: "Nguyên liệu nhật ký đổi tên", CategoryPath: "NK NHÓM", BaseUnit: "nk-cây", Active: true},
	}}
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, file); err != nil {
		t.Fatal(err)
	}
	lines = expect(t, "nhập file", "import", "import_batch", func() error {
		bid, _, err := catalogfile.Upload(ctx, tx, op, "NhatKy.xlsx", buf.Bytes())
		if err != nil {
			return err
		}
		_, err = catalogfile.Confirm(ctx, tx, op, bid, catalog.ImportOptions{})
		return err
	})
	var created, updated bool
	for _, l := range lines {
		if l.entity != "product" {
			continue
		}
		if l.batch == nil {
			t.Errorf("nhập file: dòng %s %s không có import_batch_id", l.action, l.field)
		}
		created = created || l.action == "create"
		updated = updated || l.action == "update" && l.field == "name"
	}
	if !created || !updated {
		t.Errorf("nhập file: thiếu dòng thêm (%v) hoặc sửa tên (%v)", created, updated)
	}
}
