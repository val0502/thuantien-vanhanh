package catalog_test

import (
	"context"
	"math/big"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// SC-004: mọi đơn vị quy đổi của mọi hàng trong file mẫu (sau khi nhập), quy đi rồi quy về lệch 0,
// giữa mọi cặp đơn vị của hàng, với vài số lượng (gồm số lẻ, phân số không hết).
func TestSC004_QuyDoiQuaLaiLech0(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_sc004", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	testkit.LoadSample(t, tx, catalog.Op{ActorID: u.ID})
	ps, err := catalog.ListProducts(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	qtys := []*big.Rat{big.NewRat(1, 1), big.NewRat(12, 1), big.NewRat(1, 2), big.NewRat(7, 3), units.MustDecimal("0.001")}
	var products, pairs int
	for _, p := range ps {
		if len(p.Units) == 0 {
			continue
		}
		products++
		set := p.UnitSet()
		names := set.Names()
		for _, from := range names {
			for _, to := range names {
				if from == to {
					continue
				}
				pairs++
				for _, q := range qtys {
					there, err := set.Convert(q, from, to)
					if err != nil {
						t.Fatalf("%s: %s → %s: %v", p.Code, from, to, err)
					}
					back, err := set.Convert(there, to, from)
					if err != nil {
						t.Fatalf("%s: %s → %s: %v", p.Code, to, from, err)
					}
					if back.Cmp(q) != 0 {
						t.Errorf("%s: %s %s → %s %s → %s %s, lệch", p.Code, q.RatString(), from, there.RatString(), to, back.RatString(), from)
					}
				}
			}
		}
	}
	t.Logf("%d hàng có đơn vị quy đổi, %d cặp đơn vị", products, pairs)
	if products == 0 {
		t.Fatal("file mẫu không có hàng nào có đơn vị quy đổi")
	}

	// Ví dụ của SC-004: 12 mét → 2 cây → 12 mét.
	sh, err := catalog.GetProductByCode(ctx, tx, "SH-2X4-12")
	if err != nil {
		t.Fatal(err)
	}
	set := sh.UnitSet()
	cay, err := set.Convert(big.NewRat(12, 1), "mét", "cây")
	if err != nil || cay.Cmp(big.NewRat(2, 1)) != 0 {
		t.Fatalf("12 mét = %v cây (%v), muốn 2", cay, err)
	}
	met, err := set.Convert(cay, "cây", "mét")
	if err != nil || met.Cmp(big.NewRat(12, 1)) != 0 {
		t.Fatalf("2 cây = %v mét (%v), muốn 12", met, err)
	}
}
