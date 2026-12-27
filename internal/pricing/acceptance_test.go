package pricing_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/pricing"
	"thuantien/internal/testkit"
)

type fx struct {
	owner, staff *auth.User
	product      int64 // SH-3X6-12: cơ bản cây, 1 cây = 6 m
	meter        int64 // product_units.id của đơn vị m
	other        int64 // product_units.id của hàng khác
}

func setup(t *testing.T, tx pgx.Tx) fx {
	t.Helper()
	ctx := context.Background()
	q := func(sql string, args ...any) int64 {
		var id int64
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	var f fx
	var err error
	if f.owner, err = auth.CreateUser(ctx, tx, "chu_gia", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.staff, err = auth.CreateUser(ctx, tx, "nv_gia", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	cat := q(`INSERT INTO categories (name) VALUES ('SẮT HỘP') RETURNING id`)
	cay := q(`INSERT INTO units (name) VALUES ('cây') RETURNING id`)
	m := q(`INSERT INTO units (name) VALUES ('m') RETURNING id`)
	f.product = q(`INSERT INTO products (code, name, category_id, base_unit_id) VALUES ('SH-3X6-12', 'Sắt hộp 30x60 1.2ly', $1, $2) RETURNING id`, cat, cay)
	f.meter = q(`INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'base', 6) RETURNING id`, f.product, m)
	p2 := q(`INSERT INTO products (code, name, category_id, base_unit_id) VALUES ('SH-2X4-12', 'Sắt hộp 20x40', $1, $2) RETURNING id`, cat, cay)
	f.other = q(`INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'base', 6) RETURNING id`, p2, m)
	return f
}

func p(v int64) *int64 { return &v }

func price(t *testing.T, ps *pricing.Prices, unitID int64) pricing.UnitPrice {
	t.Helper()
	for _, u := range ps.Units {
		if u.UnitID == unitID {
			return u
		}
	}
	t.Fatalf("không có đơn vị %d trong %+v", unitID, ps.Units)
	return pricing.UnitPrice{}
}

func eqp(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// Hàng chưa đặt giá: mọi đơn vị (cơ bản trước) chưa có giá, không giá sàn.
func TestGet_ChuaCoGia(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	ps, err := pricing.Get(context.Background(), tx, f.product)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps.Units) != 2 || ps.Units[0].UnitID != 0 || ps.Units[0].UnitName != "cây" || ps.Units[1].UnitName != "m" {
		t.Fatalf("đơn vị = %+v, muốn cây (cơ bản) rồi m", ps.Units)
	}
	for _, u := range ps.Units {
		if u.Price != nil || u.Floor != nil {
			t.Errorf("%s: muốn chưa có giá, %+v", u.UnitName, u)
		}
	}
	if ps.AllowBelowFloor {
		t.Error("dấu cho bán dưới giá sàn mặc định phải tắt")
	}
}

// Tiêu chí 1.3: chủ sửa giá lẻ cây 209.000 → 215.000; nhật ký ghi người, cũ, mới.
func TestUS1_AC3_ChuSuaGia(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	f := setup(t, tx)
	op := pricing.Op{User: f.owner}
	if err := pricing.Set(ctx, tx, op, f.product, []pricing.UnitPriceInput{{UnitID: 0, Price: p(209000)}, {UnitID: f.meter, Price: p(41000)}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := pricing.Set(ctx, tx, op, f.product, []pricing.UnitPriceInput{{UnitID: 0, Price: p(215000)}}, nil); err != nil {
		t.Fatal(err)
	}
	ps, _ := pricing.Get(ctx, tx, f.product)
	if got := price(t, ps, 0).Price; !eqp(got, p(215000)) {
		t.Errorf("giá cây = %v, muốn 215.000", got)
	}
	if got := price(t, ps, f.meter).Price; !eqp(got, p(41000)) {
		t.Errorf("giá m = %v, muốn 41.000 (không gửi thì giữ)", got)
	}
	rows, err := audit.List(ctx, tx, audit.ProductUnitPrice, f.product)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("nhật ký %d dòng, muốn 3 (cây, m lần đầu; cây lần hai)", len(rows))
	}
	last := rows[2]
	if last.Field != "price:cây" || last.OldText() != "209.000" || last.NewText() != "215.000" || last.ActorName != "chu_gia" {
		t.Errorf("nhật ký sửa giá: %s %q → %q bởi %s", last.Field, last.OldText(), last.NewText(), last.ActorName)
	}
	if rows[0].OldText() != "" || rows[0].NewText() != "209.000" {
		t.Errorf("đặt giá lần đầu: %q → %q", rows[0].OldText(), rows[0].NewText())
	}
	// Gửi lại đúng giá cũ: không ghi nhật ký.
	if err := pricing.Set(ctx, tx, op, f.product, []pricing.UnitPriceInput{{UnitID: 0, Price: p(215000)}}, nil); err != nil {
		t.Fatal(err)
	}
	if rows, _ := audit.List(ctx, tx, audit.ProductUnitPrice, f.product); len(rows) != 3 {
		t.Errorf("giá không đổi vẫn ghi nhật ký: %d dòng", len(rows))
	}
}

// Tiêu chí 1.4: nhân viên sửa giá bị từ chối, không đổi gì.
func TestUS1_AC4_NhanVienKhongSuaGia(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	f := setup(t, tx)
	err := pricing.Set(ctx, tx, pricing.Op{User: f.staff}, f.product, []pricing.UnitPriceInput{{UnitID: 0, Price: p(1)}}, nil)
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) {
		t.Fatalf("nhân viên sửa giá: lỗi %v, muốn ForbiddenError", err)
	}
	allow := true
	if err := pricing.Set(ctx, tx, pricing.Op{User: f.staff}, f.product, nil, &allow); !errors.As(err, &fe) {
		t.Errorf("nhân viên bật dấu bán dưới giá sàn: lỗi %v", err)
	}
	ps, _ := pricing.Get(ctx, tx, f.product)
	if ps.Units[0].Price != nil || ps.AllowBelowFloor {
		t.Error("giá bị đổi")
	}
}

// Tiêu chí 1.5: giá sàn cao hơn giá lẻ bị từ chối, lời báo nêu hai số.
func TestUS1_AC5_GiaSanCaoHonGiaLe(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	f := setup(t, tx)
	op := pricing.Op{User: f.owner}
	err := pricing.Set(ctx, tx, op, f.product, []pricing.UnitPriceInput{{UnitID: 0, Price: p(209000), Floor: p(210000)}}, nil)
	if err == nil || !strings.Contains(err.Error(), "210.000") || !strings.Contains(err.Error(), "209.000") || !strings.Contains(err.Error(), "cây") {
		t.Fatalf("lỗi = %v, muốn nêu giá sàn 210.000, giá lẻ 209.000, đơn vị cây", err)
	}
	ps, _ := pricing.Get(ctx, tx, f.product)
	if ps.Units[0].Price != nil {
		t.Error("giá bị ghi dù có lỗi")
	}
	if err := pricing.Set(ctx, tx, op, f.product, []pricing.UnitPriceInput{{UnitID: 0, Price: p(209000), Floor: p(200000)}}, nil); err != nil {
		t.Fatalf("giá sàn 200.000 ≤ 209.000: %v", err)
	}
	ps, _ = pricing.Get(ctx, tx, f.product)
	if !eqp(ps.Units[0].Floor, p(200000)) {
		t.Errorf("giá sàn = %v", ps.Units[0].Floor)
	}
}

// Tiêu chí 1.6: bật dấu cho bán dưới giá sàn có nhật ký; dấu của cả hàng.
func TestUS1_AC6_DauBanDuoiGiaSan(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	f := setup(t, tx)
	allow := true
	if err := pricing.Set(ctx, tx, pricing.Op{User: f.owner}, f.product, nil, &allow); err != nil {
		t.Fatal(err)
	}
	ps, _ := pricing.Get(ctx, tx, f.product)
	if !ps.AllowBelowFloor {
		t.Error("dấu chưa bật")
	}
	rows, _ := audit.List(ctx, tx, audit.Product, f.product)
	if len(rows) != 1 || rows[0].Field != "allow_below_floor" || rows[0].OldText() != "Không" || rows[0].NewText() != "Có" {
		t.Errorf("nhật ký dấu bán dưới giá sàn: %+v", rows)
	}
}

// Ô trống là xóa giá (chưa có giá, không giá sàn); số âm, đơn vị của hàng khác, hàng không có bị từ chối.
func TestSet_XoaGiaVaLoi(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	f := setup(t, tx)
	op := pricing.Op{User: f.owner}
	if err := pricing.Set(ctx, tx, op, f.product, []pricing.UnitPriceInput{{UnitID: f.meter, Price: p(41000), Floor: p(40000)}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := pricing.Set(ctx, tx, op, f.product, []pricing.UnitPriceInput{{UnitID: f.meter}}, nil); err != nil {
		t.Fatal(err)
	}
	ps, _ := pricing.Get(ctx, tx, f.product)
	if u := price(t, ps, f.meter); u.Price != nil || u.Floor != nil {
		t.Errorf("xóa giá m: %+v", u)
	}
	for name, in := range map[string][]pricing.UnitPriceInput{
		"giá âm":               {{UnitID: 0, Price: p(-1)}},
		"giá sàn âm":           {{UnitID: 0, Floor: p(-1)}},
		"đơn vị của hàng khác": {{UnitID: f.other, Price: p(1)}},
		"hai lần một đơn vị":   {{UnitID: 0, Price: p(1)}, {UnitID: 0, Price: p(2)}},
	} {
		if err := pricing.Set(ctx, tx, op, f.product, in, nil); err == nil {
			t.Errorf("%s: phải lỗi", name)
		}
	}
	if err := pricing.Set(ctx, tx, op, 999999999, []pricing.UnitPriceInput{{UnitID: 0, Price: p(1)}}, nil); err == nil {
		t.Error("hàng không có: phải lỗi")
	}
}
