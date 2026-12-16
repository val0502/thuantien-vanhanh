package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// Các trường hợp biên của khôi phục và đổi mã (review Phase 7; FR-016, FR-018).
func TestKhoiPhucBien(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_kpb", "mat-khau-dai-du", auth.RoleOwner)
	if err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: u.ID}
	newInput := func(code string) catalog.ProductInput {
		return catalog.ProductInput{Code: code, Name: "Hàng thử khôi phục", CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true}
	}
	create := func(t *testing.T, in catalog.ProductInput) int64 {
		t.Helper()
		id, err := catalog.CreateProduct(ctx, tx, op, in)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	newCodeErr := func(t *testing.T, err error, want string) {
		t.Helper()
		var fe catalog.FieldErrors
		if !errors.As(err, &fe) || !strings.Contains(fe["new_code"], want) {
			t.Fatalf("muốn lỗi ô new_code chứa %q, được %v", want, err)
		}
	}

	// Mã cũ còn trống mà vẫn khôi phục với mã mới: mã cũ thành mã cũ (tra được, không cấp cho hàng khác).
	t.Run("KhoiPhucMaMoiGiuMaCu", func(t *testing.T) {
		id := create(t, newInput("KPB-A"))
		if err := catalog.DeleteProduct(ctx, tx, op, id); err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.RestoreProduct(ctx, tx, op, id, "KPB-A-MOI"); err != nil {
			t.Fatal(err)
		}
		p, err := catalog.GetProductByCode(ctx, tx, "KPB-A-MOI")
		if err != nil || p.ID != id {
			t.Fatalf("mã mới: %v", err)
		}
		hits, err := catalog.Search(ctx, tx, catalog.SearchQuery{Text: "KPB-A"})
		if err != nil {
			t.Fatal(err)
		}
		var note string
		for _, h := range hits {
			if h.ID == id {
				note = h.Note
			}
		}
		if note != "mã cũ" {
			t.Fatalf("tìm mã cũ KPB-A: %q, muốn ra hàng ghi \"mã cũ\"", note)
		}
		_, err = catalog.CreateProduct(ctx, tx, op, newInput("KPB-A"))
		var fe catalog.FieldErrors
		if !errors.As(err, &fe) || fe["code"] == "" {
			t.Fatalf("mã cũ cấp được cho hàng mới: %v", err)
		}
	})

	// Mã hiện tại đã bị lấy, mã mới lại là mã đơn vị của chính hàng: lỗi ở ô, không phải lỗi trùng chung chung.
	t.Run("KhoiPhucMaMoiLaMaDonVi", func(t *testing.T) {
		in := newInput("KPB-B")
		in.Units = []catalog.UnitInput{{Unit: "mét", BigSide: units.BigBase, Factor: units.MustDecimal("6"), OldCodes: []string{"KPB-B-MET"}}}
		id := create(t, in)
		if err := catalog.DeleteProduct(ctx, tx, op, id); err != nil {
			t.Fatal(err)
		}
		create(t, newInput("KPB-B")) // mã hiện tại đã có hàng khác lấy: phải nhập mã mới
		_, err := catalog.RestoreProduct(ctx, tx, op, id, "kpb-b-met")
		newCodeErr(t, err, "đơn vị")
	})

	// Khôi phục hàng chưa xóa (bấm hai lần): lỗi riêng để màn hình không báo lỗi máy chủ.
	t.Run("KhoiPhucHaiLan", func(t *testing.T) {
		id := create(t, newInput("KPB-C"))
		if _, err := catalog.RestoreProduct(ctx, tx, op, id, ""); !errors.Is(err, catalog.ErrNotDeleted) {
			t.Fatalf("muốn ErrNotDeleted, được %v", err)
		}
	})

	// Đổi sang đúng mã đang có: báo lỗi, không ghi nhật ký.
	t.Run("DoiMaGiongMaDangCo", func(t *testing.T) {
		id := create(t, newInput("KPB-D"))
		newCodeErr(t, catalog.ChangeCode(ctx, tx, op, id, "kpb-d"), "trùng mã đang có")
	})
}
