package sales_test

import (
	"errors"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/sales"
)

// Trường hợp biên của đặc tả 002 (spec.md "Trường hợp biên", FR-011, FR-013; BH-02). Mỗi lỗi không ghi
// gì: không có đơn, không tăng doc_counters.
func TestEdge_TuChoiKhongGhiGi(t *testing.T) {
	f := newFx(t)
	sh := f.product("SH-3X6-12")
	discontinued := f.product("VIT-GO-5P")
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET status = 'discontinued' WHERE id = $1`, discontinued.ID); err != nil {
		t.Fatal(err)
	}
	deleted := f.product("GACH-8080-XO")
	if err := catalog.DeleteProduct(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, deleted.ID); err != nil {
		t.Fatal(err)
	}
	ln := func(mod func(*sales.LineInput)) sales.OrderInput {
		l := sales.LineInput{ProductID: sh.ID, Qty: rat("2")}
		mod(&l)
		return sales.OrderInput{Lines: []sales.LineInput{l}}
	}
	cases := []struct {
		name string
		in   sales.OrderInput
	}{
		{"không có dòng", sales.OrderInput{}},
		{"số lượng 0", ln(func(l *sales.LineInput) { l.Qty = rat("0") })},
		{"số lượng âm", ln(func(l *sales.LineInput) { l.Qty = rat("-1") })},
		{"số lượng 4 chữ số lẻ", ln(func(l *sales.LineInput) { l.Qty = rat("1.8245") })},
		{"thiếu số lượng", ln(func(l *sales.LineInput) { l.Qty = nil })},
		{"giá bán âm", ln(func(l *sales.LineInput) { l.Price = i64(-1) })},
		{"giảm lớn hơn giá lẻ", ln(func(l *sales.LineInput) { l.Disc = i64(209001) })},
		{"giảm âm", ln(func(l *sales.LineInput) { l.Disc = i64(-5000) })},
		{"giảm trên 100%", ln(func(l *sales.LineInput) { l.DiscPct = rat("100.5") })},
		{"giảm % âm", ln(func(l *sales.LineInput) { l.DiscPct = rat("-5") })},
		{"vừa giá bán vừa giảm", ln(func(l *sales.LineInput) { l.Price = i64(200000); l.Disc = i64(9000) })},
		{"vừa giảm đồng vừa giảm %", ln(func(l *sales.LineInput) { l.Disc = i64(9000); l.DiscPct = rat("5") })},
		{"hàng ngừng kinh doanh", ln(func(l *sales.LineInput) { l.ProductID = discontinued.ID; l.Price = i64(1000) })},
		{"hàng đã xóa", ln(func(l *sales.LineInput) { l.ProductID = deleted.ID; l.Price = i64(1000) })},
		{"hàng không có", ln(func(l *sales.LineInput) { l.ProductID = -1 })},
		{"đơn vị không thuộc hàng", ln(func(l *sales.LineInput) { l.UnitID = f.unit(f.product("GACH-2540-MEN"), "thùng") })},
		{"giảm đơn lớn hơn tiền hàng", func() sales.OrderInput { in := ln(func(*sales.LineInput) {}); in.OrderDisc = i64(418001); return in }()},
		{"giảm đơn âm", func() sales.OrderInput { in := ln(func(*sales.LineInput) {}); in.OrderDisc = i64(-1); return in }()},
		{"giảm đơn trên 100%", func() sales.OrderInput { in := ln(func(*sales.LineInput) {}); in.OrderDiscPct = rat("101"); return in }()},
		{"giảm đơn cả đồng lẫn %", func() sales.OrderInput {
			in := ln(func(*sales.LineInput) {})
			in.OrderDisc, in.OrderDiscPct = i64(1000), rat("5")
			return in
		}()},
		{"thu khác không tên", func() sales.OrderInput {
			in := ln(func(*sales.LineInput) {})
			in.Charges = []sales.ChargeInput{{Name: " ", Amount: 50000}}
			return in
		}()},
		{"thành tiền quá lớn", ln(func(l *sales.LineInput) { l.Qty = rat("1000000000000") })},
		{"thành tiền tràn số", ln(func(l *sales.LineInput) { l.Qty = rat("100000000000000000") })},
		{"thu khác quá lớn", func() sales.OrderInput {
			in := ln(func(*sales.LineInput) {})
			in.Charges = []sales.ChargeInput{{Name: "Phí giao", Amount: 9000000000000000000}}
			return in
		}()},
		{"thu khác 0 đồng", func() sales.OrderInput {
			in := ln(func(*sales.LineInput) {})
			in.Charges = []sales.ChargeInput{{Name: "Phí giao", Amount: 0}}
			return in
		}()},
	}
	before := f.state()
	for _, c := range cases {
		_, err := f.create(f.staff, c.in)
		wantInputErr(t, err, c.name)
		if s := f.state(); s != before {
			t.Errorf("%s: lỗi mà vẫn ghi (đơn, mã) = %v, trước %v", c.name, s, before)
		}
	}
}

// Lời báo lỗi dòng nêu số thứ tự dòng.
func TestEdge_LoiNeuDong(t *testing.T) {
	f := newFx(t)
	bad := f.line("SH-3X6-12", "cây", "0")
	_, err := f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "1"), bad}})
	var ie *sales.InputError
	if !errors.As(err, &ie) {
		t.Fatalf("muốn *sales.InputError, có %v", err)
	}
	if want := "Dòng 2"; len(ie.Msg) < len(want) || ie.Msg[:len(want)] != want {
		t.Errorf("lời báo = %q, muốn bắt đầu bằng %q", ie.Msg, want)
	}
}

// Cùng hàng, cùng đơn vị hai lần: giữ hai dòng (hai kích thước cắt tôn).
func TestEdge_CungHangHaiDong(t *testing.T) {
	f := newFx(t)
	a := f.line("SH-3X6-12", "mét", "3.5")
	a.Note = "3.5m"
	b := f.line("SH-3X6-12", "mét", "3.4")
	b.Note = "3.4m"
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{a, b}})
	got := f.get(o.ID)
	if len(got.Lines) != 2 || got.Lines[0].Note != "3.5m" || got.Lines[1].Note != "3.4m" {
		t.Errorf("dòng = %+v, muốn hai dòng giữ thứ tự, ghi chú", got.Lines)
	}
}

// Số lượng 3 chữ số lẻ lưu được; thành tiền làm tròn tới đồng gần nhất (FR-012).
func TestEdge_BaChuSoLe(t *testing.T) {
	f := newFx(t)
	ln := f.line("SH-3X6-12", "mét", "1.824")
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	// 1,824 × 41.000 = 74.784
	if l := f.get(o.ID).Lines[0]; !ratEq(l.Qty, rat("1.824")) || l.Amount != 74784 {
		t.Errorf("dòng = %v × giá → %d, muốn 1,824 → 74.784", l.Qty, l.Amount)
	}
	ln.Qty, ln.Price = rat("0.333"), i64(1001) // 333,333 → 333
	o = f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	if l := f.get(o.ID).Lines[0]; l.Amount != 333 {
		t.Errorf("0,333 × 1.001 = %d, muốn 333 (gần nhất)", l.Amount)
	}
	ln.Qty, ln.Price = rat("0.5"), i64(1001) // 500,5 → 501
	o = f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	if l := f.get(o.ID).Lines[0]; l.Amount != 501 {
		t.Errorf("0,5 × 1.001 = %d, muốn 501 (nửa thì lên)", l.Amount)
	}
}

// Tổng đơn 0 đồng (hàng tặng giá 0): chủ lưu được.
func TestEdge_TongKhongDong(t *testing.T) {
	f := newFx(t)
	ln := f.line("SH-3X6-12", "cây", "1")
	ln.Price = i64(0)
	o := f.mustCreate(f.owner, sales.OrderInput{Lines: []sales.LineInput{ln}})
	if got := f.get(o.ID); got.GoodsTotal != 0 || got.AmountDue != 0 {
		t.Errorf("đơn = tiền hàng %d, cần trả %d; muốn 0, 0", got.GoodsTotal, got.AmountDue)
	}
}

// Giá bán nhập tay thấp hơn giá lẻ: giảm trên đơn giá = giá lẻ − giá bán (data-model.md sale_lines).
func TestEdge_GiaBanNhapTay(t *testing.T) {
	f := newFx(t)
	ln := f.line("SH-3X6-12", "cây", "22")
	ln.Price = i64(200000)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}})
	if l := f.get(o.ID).Lines[0]; l.UnitPrice != 200000 || l.DiscountPerUnit != 9000 || l.Amount != 4400000 {
		t.Errorf("dòng = giá bán %d, giảm %d, thành tiền %d; muốn 200.000, 9.000, 4.400.000", l.UnitPrice, l.DiscountPerUnit, l.Amount)
	}
}

// Cần quyền bán hàng (FR-062): tài khoản đã khóa, chưa đăng nhập bị từ chối, không ghi gì.
func TestEdge_QuyenBan(t *testing.T) {
	f := newFx(t)
	in := sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "1")}}
	locked := *f.staff
	locked.Active = false
	before := f.state()
	for name, u := range map[string]*auth.User{"đã khóa": &locked, "chưa đăng nhập": nil} {
		_, err := f.create(u, in)
		var fe *auth.ForbiddenError
		if !errors.As(err, &fe) {
			t.Errorf("%s: muốn *auth.ForbiddenError, có %v", name, err)
		}
	}
	if f.state() != before {
		t.Error("bị từ chối mà vẫn ghi")
	}
}
