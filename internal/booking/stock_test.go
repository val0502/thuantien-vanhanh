package booking_test

import (
	"math/big"
	"testing"

	"thuantien/internal/booking"
	"thuantien/internal/inventory"
)

// specs/006-nhap-hang câu chuyện 2 tiêu chí 4, 5: đơn đặt không trừ kho; hóa đơn phần trừ; Giao thiếu, Lùi chuyến
// theo số thật giao (T004) [NH-01].

func (f *fx) stock(product int64) *big.Rat {
	f.t.Helper()
	m, err := inventory.Stock(f.ctx, f.tx, []int64{product})
	if err != nil {
		f.t.Fatal(err)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM product_stock s WHERE s.qty <>
		COALESCE((SELECT sum(m.qty) FROM stock_moves m WHERE m.product_id = s.product_id), 0)`).Scan(&n); err != nil || n != 0 {
		f.t.Fatalf("tồn lệch sổ kho ở %d hàng (%v)", n, err)
	}
	return m[product].Qty
}

func (f *fx) wantStock(what string, product int64, want string) {
	f.t.Helper()
	if got := f.stock(product); got.Cmp(rat(want)) != 0 {
		f.t.Errorf("%s: tồn %s, muốn %s", what, got.FloatString(3), want)
	}
}

// 2.4: Lưu đơn đặt không đổi tồn; Xe đi trừ theo hóa đơn phần; Giao thiếu (hủy -1, tạo -2) tồn theo số thật giao.
func TestNH2_4_DonDatTruTheoHoaDonPhan(t *testing.T) {
	f := newFx(t)
	d := f.draft(f.customer(), xeNha)
	f.addTon(d, "60.5")
	b, err := booking.Book(f.ctx, f.tx, f.owner, f.now, d, booking.BookInput{Cash: 300000})
	if err != nil {
		t.Fatal(err)
	}
	sat, ton := b.Lines[0], b.Lines[1]
	f.wantStock("Lưu đơn đặt, sắt", sat.ProductID, "0")
	f.wantStock("Lưu đơn đặt, tôn", ton.ProductID, "0")
	moved, err := f.move(f.parts(b.ID)[0], booking.ColPrep, map[int64]*big.Rat{sat.ID: rat("10"), ton.ID: rat("50.5")})
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, moved.ID, moved.Version); err != nil {
		t.Fatal(err)
	}
	f.wantStock("Soạn xong, chưa đi", ton.ProductID, "0")
	f.goRun(*moved)
	f.wantStock("Xe đi, sắt", sat.ProductID, "-10")
	f.wantStock("Xe đi, tôn", ton.ProductID, "-50.5")
	p := f.part(moved.ID)
	if err := booking.Short(f.ctx, f.tx, f.owner, f.now, p.ID, p.Version, map[int64]*big.Rat{sat.ID: rat("10"), ton.ID: rat("40.5")}); err != nil {
		t.Fatal(err)
	}
	f.wantStock("Giao thiếu, sắt", sat.ProductID, "-10")
	f.wantStock("Giao thiếu, tôn", ton.ProductID, "-40.5")
}

// 2.5: Lùi chuyến hủy hóa đơn phần: tồn cộng lại đúng số đã trừ; Xe đi lại trừ lần nữa.
func TestNH2_5_LuiChuyen(t *testing.T) {
	f := newFx(t)
	b, p := f.readyBooking()
	total := map[int64]*big.Rat{} // đơn đặt mẫu tính bằng đơn vị cơ bản (cây, mét)
	for _, l := range b.Lines {
		if total[l.ProductID] == nil {
			total[l.ProductID] = new(big.Rat)
		}
		total[l.ProductID].Add(total[l.ProductID], l.Qty)
	}
	r := f.goRun(p)
	for id, q := range total {
		f.wantStock("Xe đi", id, new(big.Rat).Neg(q).RatString())
	}
	if err := booking.BackRun(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		t.Fatal(err)
	}
	for id := range total {
		f.wantStock("Lùi chuyến", id, "0")
	}
	r = f.run(r.ID)
	if err := booking.Go(f.ctx, f.tx, f.owner, f.now, r.ID, r.Version); err != nil {
		t.Fatal(err)
	}
	for id, q := range total {
		f.wantStock("Xe đi lại", id, new(big.Rat).Neg(q).RatString())
	}
}
