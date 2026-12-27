// Package units là chỗ duy nhất làm quy đổi đơn vị (constitution V, FR-008).
//
// Quy đổi lưu dạng câu "1 [đơn vị lớn] = N [đơn vị nhỏ]" (FR-007), với N là số thập phân chính xác.
// Mọi phép tính dùng math/big.Rat, không dùng số thực dấu phẩy động.
package units

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// BigSide cho biết bên nào là "1" trong câu quy đổi (data-model.md product_units.big_side).
type BigSide string

const (
	// BigBase: "1 [đơn vị cơ bản] = N [đơn vị này]", vd 1 cây = 6 m.
	BigBase BigSide = "base"
	// BigUnit: "1 [đơn vị này] = N [đơn vị cơ bản]", vd 1 viên = 0,64 m2.
	BigUnit BigSide = "unit"
)

// Conversion là một đơn vị quy đổi của hàng (data-model.md product_units).
type Conversion struct {
	Unit    string
	BigSide BigSide
	Factor  *big.Rat // N > 0 (data-model.md product_units.factor)
}

// Set là mọi đơn vị của một hàng: đơn vị cơ bản và các đơn vị quy đổi.
type Set struct {
	Base   string
	Others []Conversion
}

// Valid kiểm một quy đổi: N dương, big_side hợp lệ.
func (c Conversion) Valid() error {
	if c.BigSide != BigBase && c.BigSide != BigUnit {
		return fmt.Errorf("bên lớn phải là %q hoặc %q, không phải %q", BigBase, BigUnit, c.BigSide)
	}
	if c.Factor == nil || c.Factor.Sign() <= 0 {
		return errors.New("N phải là số dương")
	}
	return nil
}

// baseRate là số đơn vị cơ bản trong 1 đơn vị này.
func (c Conversion) baseRate() *big.Rat {
	if c.BigSide == BigUnit {
		return new(big.Rat).Set(c.Factor)
	}
	return new(big.Rat).Inv(c.Factor)
}

// ToBase quy số qty của một dòng chứng từ về đơn vị cơ bản theo quy đổi chép trên dòng (sale_lines,
// purchase_lines: unit_big_side, unit_factor). side "" là dòng tính bằng đơn vị cơ bản. Chính xác tuyệt đối:
// 1 m của hàng 1 cây = 6 m là 1/6 cây.
func ToBase(qty *big.Rat, side string, factor *big.Rat) *big.Rat {
	c := Conversion{BigSide: BigSide(side), Factor: factor}
	if side == "" || factor == nil {
		return new(big.Rat).Set(qty)
	}
	return new(big.Rat).Mul(qty, c.baseRate())
}

// Sentence viết câu quy đổi để hiển thị, vd "1 cây = 6 m".
func (c Conversion) Sentence(base string) string {
	n, _ := FormatDecimal(c.Factor)
	if c.BigSide == BigUnit {
		return fmt.Sprintf("1 %s = %s %s", c.Unit, n, base)
	}
	return fmt.Sprintf("1 %s = %s %s", base, n, c.Unit)
}

// Names trả đơn vị cơ bản và mọi đơn vị quy đổi.
func (s Set) Names() []string {
	out := []string{s.Base}
	for _, c := range s.Others {
		out = append(out, c.Unit)
	}
	return out
}

// rate là số đơn vị cơ bản trong 1 đơn vị u.
func (s Set) rate(u string) (*big.Rat, error) {
	if u == s.Base {
		return big.NewRat(1, 1), nil
	}
	for _, c := range s.Others {
		if c.Unit == u {
			if err := c.Valid(); err != nil {
				return nil, fmt.Errorf("đơn vị %q: %w", u, err)
			}
			return c.baseRate(), nil
		}
	}
	return nil, fmt.Errorf("hàng không có đơn vị %q", u)
}

// Convert quy qty từ đơn vị from sang đơn vị to, chính xác tuyệt đối.
func (s Set) Convert(qty *big.Rat, from, to string) (*big.Rat, error) {
	rf, err := s.rate(from)
	if err != nil {
		return nil, err
	}
	rt, err := s.rate(to)
	if err != nil {
		return nil, err
	}
	out := new(big.Rat).Mul(qty, rf)
	return out.Quo(out, rt), nil
}

// WeightPer tính trọng lượng của 1 đơn vị u từ trọng lượng 1 đơn vị cơ bản (FR-013).
func (s Set) WeightPer(baseWeight *big.Rat, u string) (*big.Rat, error) {
	r, err := s.rate(u)
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Mul(baseWeight, r), nil
}

var decimalRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// ParseDecimal đọc số thập phân dấu chấm ("0.64", "6.000"). Không nhận dấu phẩy, phân số, số mũ.
func ParseDecimal(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if !decimalRe.MatchString(s) {
		return nil, fmt.Errorf("%q không phải số thập phân (dùng dấu chấm, vd 0.64)", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("%q không phải số", s)
	}
	return r, nil
}

// displayDigits là số chữ số sau dấu chấm khi số không viết hết được dạng thập phân (vd 1/6).
const displayDigits = 6

// FormatDecimal viết số dạng thập phân dấu chấm, bỏ số 0 thừa. exact = false khi số không viết
// hết được (mẫu số có thừa số khác 2 và 5); khi đó làm tròn tới 6 chữ số, chỉ để hiển thị.
func FormatDecimal(r *big.Rat) (s string, exact bool) {
	d := new(big.Int).Set(r.Denom())
	digits := 0
	for _, p := range []int64{2, 5} {
		bp := big.NewInt(p)
		count := 0
		m := new(big.Int)
		for {
			q, rem := new(big.Int).QuoRem(d, bp, m)
			if rem.Sign() != 0 {
				break
			}
			d = q
			count++
		}
		if count > digits {
			digits = count
		}
	}
	exact = d.Cmp(big.NewInt(1)) == 0
	if !exact {
		digits = displayDigits
	}
	s = r.FloatString(digits)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s, exact
}

var sentenceRe = regexp.MustCompile(`^\s*1\s+([^\s=]+)\s*=\s*([^\s=]+)\s+([^\s=]+)\s*$`)

// ParseSentence đọc câu "1 hộp = 140 que": trả đơn vị lớn, đơn vị nhỏ (viết thường) và N > 0.
func ParseSentence(s string) (bigUnit, smallUnit string, n *big.Rat, err error) {
	m := sentenceRe.FindStringSubmatch(s)
	if m == nil {
		return "", "", nil, fmt.Errorf("câu quy đổi %q phải có dạng \"1 hộp = 140 que\"", s)
	}
	n, err = ParseDecimal(m[2])
	if err != nil {
		return "", "", nil, err
	}
	if n.Sign() <= 0 {
		return "", "", nil, fmt.Errorf("câu quy đổi %q: N phải là số dương", s)
	}
	return strings.ToLower(m[1]), strings.ToLower(m[3]), n, nil
}

// MustDecimal như ParseDecimal nhưng panic khi sai; chỉ dùng cho hằng trong code và test.
func MustDecimal(s string) *big.Rat {
	r, err := ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return r
}
