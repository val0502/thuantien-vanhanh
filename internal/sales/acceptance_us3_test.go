package sales_test

import (
	"errors"
	"strings"
	"testing"

	"thuantien/internal/pricing"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Tiêu chí nghiệm thu câu chuyện 3, giá sàn khi bán (spec.md; FR-020, FR-021; research R5; BH-02).

// floorFx: SH-3X6-12 cây giá lẻ 209.000, giá sàn 200.000.
func floorFx(t *testing.T) *fx {
	f := newFx(t)
	f.setPrice(f.product("SH-3X6-12"), "cây", i64(209000), i64(200000))
	return f
}

func shAt(f *fx, qty string, price int64) sales.LineInput {
	l := f.line("SH-3X6-12", "cây", qty)
	l.Price = i64(price)
	return l
}

// wantBelowFloor: err phải là *sales.BelowFloorError nêu đúng các dòng, lời báo nêu hàng, giá bán thực,
// giá sàn.
func wantBelowFloor(t *testing.T, err error, want ...string) *sales.BelowFloorError {
	t.Helper()
	var bf *sales.BelowFloorError
	if !errors.As(err, &bf) {
		t.Fatalf("muốn *sales.BelowFloorError, có %v", err)
	}
	for _, w := range want {
		if !strings.Contains(bf.Error(), w) {
			t.Errorf("lời báo %q thiếu %q", bf.Error(), w)
		}
	}
	return bf
}

// 3.1: nhân viên bán 199.000 khi giá sàn 200.000: không lưu được, không ghi gì.
func TestUS3_AC1_NhanVienDuoiGiaSan(t *testing.T) {
	f := floorFx(t)
	before := f.state()
	_, err := f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "1"), shAt(f, "2", 199000)}})
	bf := wantBelowFloor(t, err, "SH-3X6-12", "199.000", "200.000", "Dòng 2")
	if len(bf.Lines) != 1 || bf.Lines[0].Position != 2 || bf.Lines[0].Floor != 200000 {
		t.Errorf("dòng dưới giá sàn = %+v, muốn chỉ dòng 2", bf.Lines)
	}
	if f.state() != before {
		t.Error("bị từ chối mà vẫn ghi đơn hoặc tăng mã")
	}
}

// 3.2: chủ bán cùng đơn: lưu được, dòng ghi bán dưới giá sàn.
func TestUS3_AC2_ChuDuoc(t *testing.T) {
	f := floorFx(t)
	o := f.mustCreate(f.owner, sales.OrderInput{Lines: []sales.LineInput{f.line("SH-3X6-12", "cây", "1"), shAt(f, "2", 199000)}})
	got := f.get(o.ID)
	if got.Lines[0].BelowFloor || !got.Lines[1].BelowFloor {
		t.Errorf("dấu dưới giá sàn = %v, %v; muốn false, true", got.Lines[0].BelowFloor, got.Lines[1].BelowFloor)
	}
	if !i64Eq(got.Lines[1].FloorPrice, i64(200000)) {
		t.Errorf("giá sàn lúc bán = %v, muốn 200.000", got.Lines[1].FloorPrice)
	}
}

// 3.3: bật thiết lập "thu ngân được bán dưới giá sàn", hoặc dấu "cho bán dưới giá sàn" của hàng: nhân
// viên lưu được, dòng ghi bán dưới giá sàn.
func TestUS3_AC3_ThietLapHoacDauHang(t *testing.T) {
	t.Run("thiet-lap", func(t *testing.T) {
		f := floorFx(t)
		if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyStaffBelowFlr, "true"); err != nil {
			t.Fatal(err)
		}
		o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{shAt(f, "2", 199000)}})
		if !f.get(o.ID).Lines[0].BelowFloor {
			t.Error("dòng phải ghi bán dưới giá sàn")
		}
	})
	t.Run("dau-hang", func(t *testing.T) {
		f := floorFx(t)
		yes := true
		if err := pricing.Set(f.ctx, f.tx, pricing.Op{User: f.owner}, f.product("SH-3X6-12").ID, nil, &yes); err != nil {
			t.Fatal(err)
		}
		o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{shAt(f, "2", 199000)}})
		if !f.get(o.ID).Lines[0].BelowFloor {
			t.Error("dòng phải ghi bán dưới giá sàn")
		}
	})
}

// 3.4: dòng không dưới giá sàn, nhưng giảm đơn chia theo tỷ lệ tiền đẩy giá bán thực xuống dưới:
// 10 cây × 201.000 = 2.010.000, giảm đơn 20.000 → giá bán thực 199.000 < 200.000.
func TestUS3_AC4_GiamDonDayDuoiGiaSan(t *testing.T) {
	f := floorFx(t)
	in := sales.OrderInput{Lines: []sales.LineInput{shAt(f, "10", 201000)}, OrderDisc: i64(20000)}
	_, err := f.create(f.staff, in)
	wantBelowFloor(t, err, "SH-3X6-12", "199.000", "200.000")
	o := f.mustCreate(f.owner, in)
	if l := f.get(o.ID).Lines[0]; !l.BelowFloor || l.OrderDiscountShare != 20000 {
		t.Errorf("dòng = dưới giá sàn %v, phần giảm đơn %d; muốn true, 20.000", l.BelowFloor, l.OrderDiscountShare)
	}
	// Giảm đơn nhỏ hơn: giá bán thực 200.000 đúng bằng giá sàn thì không phải dưới giá sàn.
	in.OrderDisc = i64(10000)
	o = f.mustCreate(f.staff, in)
	if l := f.get(o.ID).Lines[0]; l.BelowFloor {
		t.Error("giá bán thực bằng giá sàn không phải dưới giá sàn")
	}
}

// 3.5: hàng không có giá sàn thì không kiểm (bán 1 đồng vẫn lưu).
func TestUS3_AC5_KhongGiaSanKhongKiem(t *testing.T) {
	f := newFx(t)
	o := f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{shAt(f, "1", 1)}})
	if f.get(o.ID).Lines[0].BelowFloor {
		t.Error("hàng không có giá sàn không được ghi dưới giá sàn")
	}
}

// Lời báo nêu mọi dòng dưới giá sàn; giá sàn theo từng đơn vị (FR-001); giá bán thực lẻ đồng báo phần
// nguyên (không làm tròn lên thành bằng giá sàn).
func TestUS3_LoiBaoMoiDong(t *testing.T) {
	f := floorFx(t)
	sh := f.product("SH-3X6-12")
	f.setPrice(sh, "mét", i64(41000), i64(40000))
	met := f.line("SH-3X6-12", "mét", "3")
	met.Price = i64(39000)
	_, err := f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{shAt(f, "2", 199000), met}})
	bf := wantBelowFloor(t, err, "Dòng 1", "199.000", "200.000", "Dòng 2", "mét", "39.000", "40.000")
	if len(bf.Lines) != 2 {
		t.Errorf("%d dòng, muốn 2: %+v", len(bf.Lines), bf.Lines)
	}
	// 3 m × 40.000 = 120.000, giảm đơn 1 đồng → giá bán thực 39.999,67 < 40.000.
	met.Price = i64(40000)
	_, err = f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{met}, OrderDisc: i64(1)})
	wantBelowFloor(t, err, "giá bán thực 39.999 dưới giá sàn 40.000")
}
