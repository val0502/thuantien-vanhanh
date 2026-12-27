package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

// Trường hợp biên của đổi mã (review Phase 7; FR-018).
func TestDoiMaBien(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_kpb", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: u.ID}
	newInput := func(code string) catalog.ProductInput {
		return catalog.ProductInput{Code: code, Name: "Hàng thử đổi mã", CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true}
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

	// Đổi sang đúng mã đang có: báo lỗi, không ghi nhật ký.
	t.Run("DoiMaGiongMaDangCo", func(t *testing.T) {
		id := create(t, newInput("KPB-D"))
		newCodeErr(t, catalog.ChangeCode(ctx, tx, op, id, "kpb-d"), "trùng mã đang có")
	})
}
