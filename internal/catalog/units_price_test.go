package catalog_test

import (
	"context"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// T019 (specs/002-ban-hang-tai-quay, data-model.md price_list_items): sửa hàng bỏ một đơn vị quy đổi
// thì giá của đơn vị đó bị xóa trong cùng giao dịch, nhật ký ghi giá cũ; giá đơn vị cơ bản giữ nguyên.
func TestBoDonVi_XoaGiaCuaDonViDo(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	satHop, _, _ := seedSatHop(t, tx)
	p, err := catalog.GetProduct(ctx, tx, satHop)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Units) != 1 {
		t.Fatalf("đơn vị quy đổi: %+v", p.Units)
	}
	exec(t, tx, `INSERT INTO price_list_items (price_list_id, product_id, product_unit_id, price, floor_price)
		SELECT id, $1::bigint, NULL::bigint, 209000, NULL::bigint FROM price_lists WHERE code = 'retail'
		UNION ALL SELECT id, $1::bigint, $2::bigint, 41000, 40000 FROM price_lists WHERE code = 'retail'`, satHop, p.Units[0].ID)

	in := p.Input()
	in.Units = nil
	if _, err := catalog.SaveProduct(ctx, tx, catalog.Op{ActorID: id(t, tx, `SELECT id FROM users WHERE username = 'chu_catalog'`)}, in, p); err != nil {
		t.Fatalf("bỏ đơn vị m: %v", err)
	}
	var n, base int64
	if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(sum(price) FILTER (WHERE product_unit_id IS NULL), 0)
		FROM price_list_items WHERE product_id = $1`, satHop).Scan(&n, &base); err != nil {
		t.Fatal(err)
	}
	if n != 1 || base != 209000 {
		t.Errorf("còn %d dòng giá, giá cây %d; muốn chỉ còn giá cây 209.000", n, base)
	}
	rows, err := audit.List(ctx, tx, audit.ProductUnitPrice, satHop)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]string{}
	for _, r := range rows {
		got[r.Field] = [2]string{r.OldText(), r.NewText()}
	}
	if got["price:m"] != [2]string{"41.000", ""} || got["floor_price:m"] != [2]string{"40.000", ""} || len(rows) != 2 {
		t.Errorf("nhật ký giá: %v", got)
	}
}

// Tiêu chí 1.7: đổi đơn vị cơ bản của hàng đã có giá thì giá đơn vị cơ bản bị xóa (không thành giá của
// đơn vị cơ bản mới), nhật ký ghi giá cũ; file có ghi giá mới cho đơn vị cơ bản mới thì dùng giá đó.
func TestUS1_AC7_DoiDonViCoBanXoaGia(t *testing.T) {
	for _, withNewPrice := range []bool{false, true} {
		t.Run(map[bool]string{false: "khong-gia-moi", true: "co-gia-moi"}[withNewPrice], func(t *testing.T) {
			tx := testkit.Tx(t)
			ctx := context.Background()
			satHop, _, _ := seedSatHop(t, tx)
			p, err := catalog.GetProduct(ctx, tx, satHop)
			if err != nil {
				t.Fatal(err)
			}
			exec(t, tx, `INSERT INTO price_list_items (price_list_id, product_id, product_unit_id, price, floor_price)
				SELECT id, $1::bigint, NULL::bigint, 209000, 200000::bigint FROM price_lists WHERE code = 'retail'
				UNION ALL SELECT id, $1::bigint, $2::bigint, 41000, NULL::bigint FROM price_lists WHERE code = 'retail'`, satHop, p.Units[0].ID)
			p, _ = catalog.GetProduct(ctx, tx, satHop)

			// cây → m (đơn vị m cũ thành cơ bản; cây thành đơn vị quy đổi 1 cây = 6 m).
			in := p.Input()
			in.BaseUnit = "m"
			in.Units = []catalog.UnitInput{{Unit: "cây", BigSide: units.BigUnit, Factor: units.MustDecimal("6")}}
			in.Prices = nil
			if withNewPrice {
				v := int64(35000)
				in.Prices = &catalog.PriceInput{HasPrice: true, Prices: catalog.Prices{Base: catalog.PriceCell{Price: &v}}}
			}
			op := catalog.Op{ActorID: id(t, tx, `SELECT id FROM users WHERE username = 'chu_catalog'`)}
			if _, err := catalog.SaveProduct(ctx, tx, op, in, p); err != nil {
				t.Fatalf("đổi đơn vị cơ bản: %v", err)
			}
			after, _ := catalog.GetProduct(ctx, tx, satHop)
			base := after.Prices.Base
			if withNewPrice {
				if base.Price == nil || *base.Price != 35000 || base.Floor != nil {
					t.Errorf("giá m mới: %+v", base)
				}
			} else if base.Price != nil || base.Floor != nil {
				t.Errorf("giá cây cũ thành giá m: %+v", base)
			}
			if c := after.Prices.Units["cây"]; c.Price != nil {
				t.Errorf("đơn vị cây mới không được có giá: %+v", c)
			}
			rows, _ := audit.List(ctx, tx, audit.ProductUnitPrice, satHop)
			got := map[string][2]string{}
			for _, r := range rows {
				got[r.Field] = [2]string{r.OldText(), r.NewText()}
			}
			if got["price:cây"] != [2]string{"209.000", ""} || got["floor_price:cây"] != [2]string{"200.000", ""} ||
				got["price:m"] != map[bool][2]string{false: {"41.000", ""}, true: {"", "35.000"}}[withNewPrice] {
				t.Errorf("nhật ký giá: %v", got)
			}
		})
	}
}
