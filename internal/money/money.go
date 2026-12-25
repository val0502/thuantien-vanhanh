// Package money là chỗ duy nhất làm tròn tiền và chia tiền (constitution V; research R3, R5 của
// specs/002-ban-hang-tai-quay). Tiền là int64 đồng; phép nhân với số lượng thập phân làm bằng big.Rat,
// không dùng số thực dấu phẩy động.
package money

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
)

// Mode là kiểu làm tròn tới một bước tiền (thiết lập sales.rounding_mode).
type Mode string

const (
	Down    Mode = "down"
	Up      Mode = "up"
	Nearest Mode = "nearest"
)

// Valid cho biết m có phải một kiểu làm tròn đã biết.
func (m Mode) Valid() bool { return m == Down || m == Up || m == Nearest }

var half = big.NewRat(1, 2)

// Round làm tròn x tới đồng, nửa ra xa số 0 (10,3 × 85.000 = 875.500; 1.234,5 → 1.235).
func Round(x *big.Rat) int64 {
	a := new(big.Rat).Abs(x)
	a.Add(a, half)
	q := new(big.Int).Quo(a.Num(), a.Denom()) // phần nguyên của |x| + 1/2
	if x.Sign() < 0 {
		q.Neg(q)
	}
	return q.Int64()
}

// Floor lấy phần nguyên của x (về phía âm vô cùng): 39.999,67 → 39.999. Dùng khi báo giá bán thực dưới
// giá sàn, để số báo không bị làm tròn lên bằng giá sàn.
func Floor(x *big.Rat) int64 {
	q, _ := new(big.Int).DivMod(x.Num(), x.Denom(), new(big.Int))
	return q.Int64()
}

// RoundTo làm tròn số tiền x ≥ 0 tới bội của step theo mode (FR-014): 1.284.567 bước 100 xuống ra
// 1.284.500. Gần nhất: đúng nửa bước thì lên.
func RoundTo(x, step int64, mode Mode) (int64, error) {
	if step <= 0 {
		return 0, fmt.Errorf("bước làm tròn phải là số dương, không phải %d", step)
	}
	if !mode.Valid() {
		return 0, fmt.Errorf("kiểu làm tròn %q không có (chỉ có down, up, nearest)", mode)
	}
	if x < 0 {
		return 0, fmt.Errorf("số tiền làm tròn không được âm (%d)", x)
	}
	low := x / step * step
	rem := x - low
	switch {
	case rem == 0:
		return x, nil
	case mode == Up:
		return low + step, nil
	case mode == Nearest && 2*rem >= step:
		return low + step, nil
	}
	return low, nil
}

// Percent là pct phần trăm của x, làm tròn tới đồng (5% của 209.000 = 10.450).
func Percent(x int64, pct *big.Rat) int64 {
	r := new(big.Rat).SetInt64(x)
	r.Mul(r, pct)
	r.Quo(r, big.NewRat(100, 1))
	return Round(r)
}

// Allocate chia total ≥ 0 cho các phần theo tỷ lệ weights (≥ 0); tổng kết quả đúng bằng total. Mỗi phần
// nhận phần nguyên của total × weight / Σweights; số đồng còn dư chia cho các phần có phần lẻ lớn
// nhất, bằng nhau thì phần đứng trước nhận trước (research R5).
func Allocate(total int64, weights []int64) ([]int64, error) {
	if total < 0 {
		return nil, fmt.Errorf("số tiền chia không được âm (%d)", total)
	}
	var sum int64
	for _, w := range weights {
		if w < 0 {
			return nil, fmt.Errorf("thành tiền dòng không được âm (%d)", w)
		}
		sum += w
	}
	out := make([]int64, len(weights))
	if total == 0 {
		return out, nil
	}
	if sum == 0 {
		return nil, errors.New("không chia được giảm giá cho các dòng đều 0 đồng")
	}
	type part struct {
		i   int
		rem *big.Int
	}
	parts := make([]part, len(weights))
	bigTotal, bigSum := big.NewInt(total), big.NewInt(sum)
	var given int64
	for i, w := range weights {
		q, r := new(big.Int).QuoRem(new(big.Int).Mul(bigTotal, big.NewInt(w)), bigSum, new(big.Int))
		out[i] = q.Int64()
		given += out[i]
		parts[i] = part{i, r}
	}
	sort.SliceStable(parts, func(a, b int) bool { return parts[a].rem.Cmp(parts[b].rem) > 0 })
	for k := int64(0); k < total-given; k++ {
		out[parts[k].i]++
	}
	return out, nil
}

// Format viết số tiền kiểu Việt Nam: 1284500 → "1.284.500".
func Format(x int64) string {
	neg := x < 0
	u := uint64(x)
	if neg {
		u = uint64(-x)
	}
	s := fmt.Sprint(u)
	var b []byte
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			b = append(b, '.')
		}
		b = append(b, s[i])
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
