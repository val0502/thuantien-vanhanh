package sales_test

import (
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// 2.8 và 1.3 (phần đơn cũ): đổi tên, mã, giá hàng sau khi lập thì đơn đã lập vẫn như lúc lập
// (FR-017; constitution IV, HH-08).
func TestUS2_AC8_DonGiuGiaTriLucLap(t *testing.T) {
	f := newFx(t)
	sh := f.product("SH-3X6-12")
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "2")}})
	before := f.get(o.ID)

	if err := catalog.ChangeCode(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, sh.ID, "SH-3X6-12-MOI"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET name = 'Sắt hộp đổi tên' WHERE id = $1`, sh.ID); err != nil {
		t.Fatal(err)
	}
	f.setPrice(f.product("SH-3X6-12-MOI"), "cây", i64(215000), i64(200000))

	after := f.get(o.ID)
	l := after.Lines[0]
	if l.ProductCode != "SH-3X6-12" || l.ProductName != before.Lines[0].ProductName || l.UnitName != "cây" ||
		!i64Eq(l.ListPrice, i64(209000)) || l.FloorPrice != nil || l.UnitPrice != 209000 || l.Amount != 418000 {
		t.Errorf("dòng sau khi đổi hàng = %+v, muốn như lúc lập %+v", l, before.Lines[0])
	}
	if after.GoodsTotal != before.GoodsTotal || after.AmountDue != before.AmountDue {
		t.Errorf("tổng đổi: %d/%d → %d/%d", before.GoodsTotal, before.AmountDue, after.GoodsTotal, after.AmountDue)
	}
}

// 1.3 phần "đơn đã lập giữ giá cũ, đơn sau dùng giá mới".
func TestUS1_AC3_DonCu(t *testing.T) {
	f := newFx(t)
	sh := f.product("SH-3X6-12")
	in := sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "1")}}
	old := f.mustCreate(f.staff, in)
	f.setPrice(sh, "cây", i64(215000), nil)
	fresh := f.mustCreate(f.staff, in)
	if l := f.get(old.ID).Lines[0]; l.UnitPrice != 209000 || !i64Eq(l.ListPrice, i64(209000)) {
		t.Errorf("đơn cũ = %d (giá lẻ %v), muốn giữ 209.000", l.UnitPrice, l.ListPrice)
	}
	if l := f.get(fresh.ID).Lines[0]; l.UnitPrice != 215000 || !i64Eq(l.ListPrice, i64(215000)) {
		t.Errorf("đơn mới = %d (giá lẻ %v), muốn 215.000", l.UnitPrice, l.ListPrice)
	}
}

// 2.1: tìm hàng để bán ra như tìm trong danh mục, kèm đơn vị và giá; hàng ngừng kinh doanh không có
// (FR-010).
func TestUS2_AC1_TimHangDeBan(t *testing.T) {
	f := newFx(t)
	sh := f.product("SH-3X6-12")
	for _, q := range []string{"sat hop 30x60", "tôn lạnh đông á"} {
		got, err := sales.SearchProducts(f.ctx, f.tx, q)
		if err != nil {
			t.Fatal(err)
		}
		want, err := catalog.Search(f.ctx, f.tx, catalog.SearchQuery{Text: q, Status: catalog.FilterActive, Limit: sales.SearchLimit})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || len(got) != len(want) {
			t.Fatalf("%q: %d hàng, tìm danh mục %d", q, len(got), len(want))
		}
		for i := range want {
			if got[i].ID != want[i].ID {
				t.Errorf("%q hàng %d = %s, tìm danh mục ra %s", q, i, got[i].Code, want[i].Code)
			}
			if len(got[i].Units) == 0 || got[i].Units[0].UnitID != 0 || got[i].Units[0].UnitName != got[i].BaseUnit {
				t.Errorf("%q %s: đơn vị = %+v, muốn đơn vị cơ bản trước", q, got[i].Code, got[i].Units)
			}
		}
	}
	hits, _ := sales.SearchProducts(f.ctx, f.tx, "sat hop 30x60")
	var found bool
	for _, h := range hits {
		if h.ID != sh.ID {
			continue
		}
		found = true
		if len(h.Units) != 2 || !i64Eq(h.Units[0].Price, i64(209000)) || h.Units[1].UnitName != "mét" || !i64Eq(h.Units[1].Price, i64(41000)) {
			t.Errorf("SH-3X6-12 đơn vị, giá = %+v; muốn cây 209.000, mét 41.000", h.Units)
		}
	}
	if !found {
		t.Fatal("không ra SH-3X6-12")
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET status = 'discontinued' WHERE id = $1`, sh.ID); err != nil {
		t.Fatal(err)
	}
	hits, _ = sales.SearchProducts(f.ctx, f.tx, "SH-3X6-12")
	for _, h := range hits {
		if h.ID == sh.ID {
			t.Error("hàng ngừng kinh doanh vẫn ra khi tìm để bán")
		}
	}
}

// 1.8 với hàng đã bán (spec.md "Quyết định khi lập đơn", 18/12/2026): bỏ đơn vị quy đổi đã có trên đơn
// bán, nháp vẫn được; đơn đã lập vẫn đọc ra tên đơn vị, câu quy đổi lúc bán.
func TestUS1_AC8_BoDonViDaBan(t *testing.T) {
	f := newFx(t)
	sh := f.product("SH-3X6-12")
	met := f.unit(sh, "mét")
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "mét", "3.5")}})
	var draft int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, f.staff.ID).Scan(&draft); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO sale_draft_lines (draft_id, position, product_id, product_unit_id, qty)
		VALUES ($1, 1, $2, $3, 2)`, draft, sh.ID, met); err != nil {
		t.Fatal(err)
	}
	in := sh.Input()
	in.Units = nil
	if _, err := catalog.SaveProduct(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, in, sh); err != nil {
		t.Fatalf("bỏ đơn vị mét đã bán: %v", err)
	}
	l := f.get(o.ID).Lines[0]
	if l.UnitName != "mét" || l.UnitID != met || l.UnitBigSide != units.BigBase || !ratEq(l.UnitFactor, rat("6")) || l.Amount != 143500 {
		t.Errorf("dòng sau khi bỏ đơn vị = %+v, muốn giữ mét, 1 cây = 6 m, 143.500", l)
	}
}
