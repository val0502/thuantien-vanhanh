package money

import (
	"math/big"
	"testing"
)

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic(s)
	}
	return r
}

// Thành tiền dòng làm tròn tới đồng, nửa lên (FR-012, research R3).
func TestRound(t *testing.T) {
	cases := []struct {
		in   *big.Rat
		want int64
	}{
		{new(big.Rat).Mul(rat("10.3"), rat("85000")), 875500}, // tiêu chí 2.2
		{new(big.Rat).Mul(rat("22"), rat("200000")), 4400000}, // tiêu chí 2.3
		{new(big.Rat).Mul(rat("1.824"), rat("460000")), 839040},
		{rat("1234.5"), 1235},
		{rat("1234.49"), 1234},
		{rat("0.5"), 1},
		{rat("0"), 0},
		{rat("-1234.5"), -1235},
		{rat("-1234.4"), -1234},
	}
	for _, c := range cases {
		if got := Round(c.in); got != c.want {
			t.Errorf("Round(%s) = %d, muốn %d", c.in.FloatString(4), got, c.want)
		}
	}
}

// Làm tròn khách cần trả theo thiết lập (FR-014, HH-13; tiêu chí 2.5).
func TestRoundTo(t *testing.T) {
	cases := []struct {
		x    int64
		step int64
		mode Mode
		want int64
	}{
		{1284567, 100, Down, 1284500},
		{1284567, 100, Up, 1284600},
		{1284567, 100, Nearest, 1284600},
		{1284549, 100, Nearest, 1284500},
		{1284550, 100, Nearest, 1284600},
		{1284500, 100, Down, 1284500},
		{1284500, 100, Up, 1284500},
		{1284500, 100, Nearest, 1284500},
		{1284567, 1, Down, 1284567},
		{1284567, 500, Down, 1284500},
		{1284567, 500, Up, 1285000},
		{1284750, 500, Nearest, 1285000},
		{1284567, 1000, Down, 1284000},
		{1284567, 1000, Up, 1285000},
		{1284499, 1000, Nearest, 1284000},
		{0, 100, Down, 0},
		{0, 100, Up, 0},
		{67, 100, Down, 0},
		{67, 100, Up, 100},
	}
	for _, c := range cases {
		got, err := RoundTo(c.x, c.step, c.mode)
		if err != nil {
			t.Errorf("RoundTo(%d, %d, %s): lỗi %v", c.x, c.step, c.mode, err)
			continue
		}
		if got != c.want {
			t.Errorf("RoundTo(%d, %d, %s) = %d, muốn %d", c.x, c.step, c.mode, got, c.want)
		}
	}
}

func TestRoundToSai(t *testing.T) {
	if _, err := RoundTo(1000, 0, Down); err == nil {
		t.Error("bước 0 phải lỗi")
	}
	if _, err := RoundTo(1000, -100, Down); err == nil {
		t.Error("bước âm phải lỗi")
	}
	if _, err := RoundTo(1000, 100, Mode("abc")); err == nil {
		t.Error("kiểu làm tròn lạ phải lỗi")
	}
	if _, err := RoundTo(-1000, 100, Down); err == nil {
		t.Error("số âm phải lỗi")
	}
}

// Giảm theo phần trăm ra đồng (tiêu chí 2.4, 6.6).
func TestPercent(t *testing.T) {
	cases := []struct {
		x    int64
		pct  string
		want int64
	}{
		{209000, "5", 10450},
		{1000000, "10", 100000},
		{1234567, "5", 61728}, // 61728,35
		{12345, "2.5", 309},   // 308,625
		{1000, "0", 0},
		{1000, "100", 1000},
	}
	for _, c := range cases {
		if got := Percent(c.x, rat(c.pct)); got != c.want {
			t.Errorf("Percent(%d, %s%%) = %d, muốn %d", c.x, c.pct, got, c.want)
		}
	}
}

func sum(xs []int64) int64 {
	var s int64
	for _, x := range xs {
		s += x
	}
	return s
}

// Chia giảm đơn cho từng dòng theo tỷ lệ thành tiền, dư lớn nhất nhận phần lẻ (research R5).
func TestAllocate(t *testing.T) {
	cases := []struct {
		total   int64
		weights []int64
		want    []int64
	}{
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},              // dư bằng nhau: dòng đầu nhận trước
		{100000, []int64{4400000, 875500}, []int64{83404, 16596}}, // 83404,42 / 16595,58
		{1000, []int64{3000, 0, 1000}, []int64{750, 0, 250}},      // dòng 0 đồng nhận 0
		{0, []int64{3000, 1000}, []int64{0, 0}},                   // không giảm
		{5, []int64{1, 1, 1, 1, 1, 1, 1}, []int64{1, 1, 1, 1, 1, 0, 0}},
		{2, []int64{10, 30, 60}, []int64{0, 1, 1}}, // 0,2 / 0,6 / 1,2
	}
	for _, c := range cases {
		got, err := Allocate(c.total, c.weights)
		if err != nil {
			t.Errorf("Allocate(%d, %v): lỗi %v", c.total, c.weights, err)
			continue
		}
		if sum(got) != c.total {
			t.Errorf("Allocate(%d, %v) = %v, tổng %d khác %d", c.total, c.weights, got, sum(got), c.total)
		}
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("Allocate(%d, %v) = %v, muốn %v", c.total, c.weights, got, c.want)
				break
			}
		}
	}
}

func TestAllocateSai(t *testing.T) {
	if _, err := Allocate(100, []int64{0, 0}); err == nil {
		t.Error("chia số khác 0 cho các dòng đều 0 đồng phải lỗi")
	}
	if _, err := Allocate(-1, []int64{10}); err == nil {
		t.Error("số âm phải lỗi")
	}
	if _, err := Allocate(10, []int64{5, -5}); err == nil {
		t.Error("trọng số âm phải lỗi")
	}
	got, err := Allocate(0, nil)
	if err != nil || len(got) != 0 {
		t.Errorf("Allocate(0, nil) = %v, %v; muốn rỗng, không lỗi", got, err)
	}
}

// Viết tiền kiểu Việt Nam (phiếu in, nhật ký, lời báo).
func TestFormat(t *testing.T) {
	cases := map[int64]string{0: "0", 100: "100", 1000: "1.000", 1284500: "1.284.500", -67: "-67", -1284500: "-1.284.500", 999999: "999.999"}
	for in, want := range cases {
		if got := Format(in); got != want {
			t.Errorf("Format(%d) = %q, muốn %q", in, got, want)
		}
	}
}

// Floor lấy phần nguyên đồng (bỏ phần lẻ), để báo giá bán thực không bị làm tròn lên bằng giá sàn.
func TestFloor(t *testing.T) {
	for _, c := range []struct {
		num, den int64
		want     int64
	}{{119999, 3, 39999}, {120000, 3, 40000}, {1, 2, 0}, {0, 1, 0}, {-1, 2, -1}} {
		if got := Floor(big.NewRat(c.num, c.den)); got != c.want {
			t.Errorf("Floor(%d/%d) = %d, muốn %d", c.num, c.den, got, c.want)
		}
	}
}
