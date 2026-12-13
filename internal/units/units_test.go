package units

import (
	"math/big"
	"testing"
)

func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, err := ParseDecimal(s)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", s, err)
	}
	return r
}

func mustEqual(t *testing.T, got *big.Rat, want string) {
	t.Helper()
	w, ok := new(big.Rat).SetString(want)
	if !ok {
		t.Fatalf("bad want %q", want)
	}
	if got.Cmp(w) != 0 {
		t.Fatalf("got %s, want %s", got.RatString(), w.RatString())
	}
}

// SH-2X4-12: đơn vị cơ bản cây, 1 cây = 6 m (data-model.md product_units: big_side=base, factor=6).
func satHop(t *testing.T) Set {
	return Set{Base: "cây", Others: []Conversion{{Unit: "m", BigSide: BigBase, Factor: rat(t, "6")}}}
}

// GACH-8080-XO: đơn vị cơ bản m2, 1 viên = 0,64 m2 (big_side=unit, factor=0.64).
func gach(t *testing.T) Set {
	return Set{Base: "m2", Others: []Conversion{{Unit: "viên", BigSide: BigUnit, Factor: rat(t, "0.64")}}}
}

// QUE-HAN: đơn vị cơ bản hộp, 1 hộp = 140 que.
func queHan(t *testing.T) Set {
	return Set{Base: "hộp", Others: []Conversion{{Unit: "que", BigSide: BigBase, Factor: rat(t, "140")}}}
}

func TestConvert_SatHop(t *testing.T) {
	s := satHop(t)
	got, err := s.Convert(rat(t, "1"), "cây", "m")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, got, "6")
	got, err = s.Convert(rat(t, "3"), "m", "cây")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, got, "1/2")
}

func TestConvert_GachVien(t *testing.T) {
	s := gach(t)
	got, err := s.Convert(rat(t, "10"), "viên", "m2")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, got, "32/5") // 6,4 m2
	got, err = s.Convert(rat(t, "6.4"), "m2", "viên")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, got, "10")
}

func TestConvert_QueHan(t *testing.T) {
	s := queHan(t)
	got, err := s.Convert(rat(t, "280"), "que", "hộp")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, got, "2")
}

func TestConvert_CungDonVi(t *testing.T) {
	got, err := satHop(t).Convert(rat(t, "2.5"), "cây", "cây")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, got, "5/2")
}

func TestConvert_DonViKhongCo(t *testing.T) {
	if _, err := satHop(t).Convert(rat(t, "1"), "kg", "cây"); err == nil {
		t.Fatal("muốn lỗi khi đơn vị không thuộc hàng")
	}
}

// Tiêu chí 4.2: thêm đơn vị "m" cho sắt ống SO-60-14 (cây) với 1 cây = 6 m thì 12 m ra đúng 2 cây,
// và 2 cây ra đúng 12 m.
func TestUS4_AC2_SatOng12mRa2Cay(t *testing.T) {
	s := Set{Base: "cây", Others: []Conversion{{Unit: "m", BigSide: BigBase, Factor: rat(t, "6")}}}
	cay, err := s.Convert(rat(t, "12"), "m", "cây")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, cay, "2")
	m, err := s.Convert(rat(t, "2"), "cây", "m")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, m, "12")
}

// FR-008: quy đi rồi quy về ra đúng số ban đầu.
func TestConvert_QuyDiQuyVeKhongLech(t *testing.T) {
	sets := []Set{satHop(t), gach(t), queHan(t)}
	qtys := []string{"1", "0.1", "7", "12.345", "1000"}
	for _, s := range sets {
		units := s.Names()
		for _, from := range units {
			for _, to := range units {
				for _, q := range qtys {
					x := rat(t, q)
					y, err := s.Convert(x, from, to)
					if err != nil {
						t.Fatal(err)
					}
					back, err := s.Convert(y, to, from)
					if err != nil {
						t.Fatal(err)
					}
					if back.Cmp(x) != 0 {
						t.Fatalf("%s %s → %s → %s ra %s", q, from, to, from, back.RatString())
					}
				}
			}
		}
	}
}

func TestParseSentence(t *testing.T) {
	big1, small, n, err := ParseSentence("1 hộp = 140 que")
	if err != nil {
		t.Fatal(err)
	}
	if big1 != "hộp" || small != "que" {
		t.Fatalf("got %q %q", big1, small)
	}
	mustEqual(t, n, "140")

	big1, small, n, err = ParseSentence("  1 Viên=0.64 M2 ")
	if err != nil {
		t.Fatal(err)
	}
	if big1 != "viên" || small != "m2" {
		t.Fatalf("got %q %q", big1, small)
	}
	mustEqual(t, n, "16/25")

	for _, bad := range []string{"", "hộp = 140 que", "2 hộp = 140 que", "1 hộp = -3 que", "1 hộp = 0 que", "1 hộp = x que", "1 hộp 140 que"} {
		if _, _, _, err := ParseSentence(bad); err == nil {
			t.Errorf("ParseSentence(%q) muốn lỗi", bad)
		}
	}
}

func TestSentence(t *testing.T) {
	cases := []struct {
		s    Set
		want string
	}{
		{satHop(t), "1 cây = 6 m"},
		{gach(t), "1 viên = 0.64 m2"},
		{queHan(t), "1 hộp = 140 que"},
	}
	for _, c := range cases {
		if got := c.s.Others[0].Sentence(c.s.Base); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

// FR-013: trọng lượng đơn vị quy đổi tính từ trọng lượng đơn vị cơ bản (data-model.md
// products.weight_kg). SH-2X4-12: 5,94 kg/cây → 0,99 kg/m.
func TestWeightPerUnit(t *testing.T) {
	s := satHop(t)
	w, err := s.WeightPer(rat(t, "5.94"), "m")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, w, "0.99")
	w, err = s.WeightPer(rat(t, "5.94"), "cây")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, w, "5.94")
	w, err = gach(t).WeightPer(rat(t, "20"), "viên")
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, w, "12.8")
}

func TestParseDecimal(t *testing.T) {
	ok := map[string]string{"6": "6", "6.000": "6", "0.64": "16/25", " 1.2 ": "6/5", "0.167": "167/1000"}
	for in, want := range ok {
		mustEqual(t, rat(t, in), want)
	}
	for _, bad := range []string{"", "abc", "1,5", "1/6", "1e3", "NaN"} {
		if _, err := ParseDecimal(bad); err == nil {
			t.Errorf("ParseDecimal(%q) muốn lỗi", bad)
		}
	}
}

func TestFormatDecimal(t *testing.T) {
	cases := map[string]string{"6": "6", "16/25": "0.64", "99/100": "0.99", "1/2": "0.5", "-3/2": "-1.5"}
	for in, want := range cases {
		r, _ := new(big.Rat).SetString(in)
		got, exact := FormatDecimal(r)
		if got != want || !exact {
			t.Errorf("FormatDecimal(%s) = %q,%v want %q,true", in, got, exact, want)
		}
	}
	r := big.NewRat(1, 6)
	got, exact := FormatDecimal(r)
	if exact || got != "0.166667" {
		t.Errorf("FormatDecimal(1/6) = %q,%v want 0.166667,false", got, exact)
	}
}
