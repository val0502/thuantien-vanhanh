package prefs_test

import (
	"context"
	"reflect"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/prefs"
	"thuantien/internal/testkit"
)

// Cách bày bảng nhớ theo tài khoản (spec "Bảng danh sách hàng" tiêu chí 4, 6; data-model
// user_list_prefs): mỗi người một cách bày, đổi của người này không đụng người khác.
func TestCachBayTheoTaiKhoan(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	a, err := auth.CreateUser(ctx, tx, "nv_a", "mat-khau-dai-du", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.CreateUser(ctx, tx, "nv_b", "mat-khau-dai-du", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	load := func(uid int64) prefs.List {
		t.Helper()
		l, err := prefs.Load(ctx, tx, uid, "products")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}

	// Chưa lưu gì: mặc định.
	if l := load(a.ID); l.Columns != nil || l.PageSize != nil {
		t.Fatalf("chưa lưu: %+v", l)
	}

	cols := []prefs.Column{{Key: "name"}, {Key: "category", Width: 300}, {Key: "brand"}}
	if err := prefs.SaveColumns(ctx, tx, a.ID, "products", cols); err != nil {
		t.Fatal(err)
	}
	if err := prefs.SavePageSize(ctx, tx, a.ID, "products", 50); err != nil {
		t.Fatal(err)
	}
	l := load(a.ID)
	if !reflect.DeepEqual(l.Columns, cols) || l.PageSize == nil || *l.PageSize != 50 {
		t.Fatalf("đã lưu: %+v", l)
	}
	// Tài khoản khác, danh sách khác: không đổi.
	if l := load(b.ID); l.Columns != nil || l.PageSize != nil {
		t.Fatalf("tài khoản khác bị đổi: %+v", l)
	}
	if l, _ := prefs.Load(ctx, tx, a.ID, "customers"); l.Columns != nil || l.PageSize != nil {
		t.Fatalf("danh sách khác bị đổi: %+v", l)
	}

	// Chỉ còn cột Mã hàng (danh sách rỗng) khác với chưa lưu (nil).
	if err := prefs.SaveColumns(ctx, tx, a.ID, "products", []prefs.Column{}); err != nil {
		t.Fatal(err)
	}
	if l := load(a.ID); l.Columns == nil || len(l.Columns) != 0 {
		t.Fatalf("không cột nào: %+v", l.Columns)
	}

	// Về mặc định: bỏ cột đã lưu, giữ số dòng một trang. Tất cả là 0.
	if err := prefs.ResetColumns(ctx, tx, a.ID, "products"); err != nil {
		t.Fatal(err)
	}
	if err := prefs.SavePageSize(ctx, tx, a.ID, "products", 0); err != nil {
		t.Fatal(err)
	}
	if l := load(a.ID); l.Columns != nil || l.PageSize == nil || *l.PageSize != 0 {
		t.Fatalf("về mặc định: %+v", l)
	}

	// Cơ sở dữ liệu chặn số dòng một trang lạ.
	if err := prefs.SavePageSize(ctx, tx, b.ID, "products", 30); err == nil {
		t.Fatal("số dòng 30 phải bị chặn")
	}
}
