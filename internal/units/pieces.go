package units

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Quy cách của dòng (specs/002-ban-hang-tai-quay FR-083, data-model.md line_pieces): danh sách đoạn theo kiểu
// của đơn vị. Kiểu suy từ tên đơn vị ở PieceKindOf; luật đặt ở đây để anh Dũng đổi được sau ("Còn để mở").

// PieceKind là kiểu đoạn: len (dài × số tấm), area (dài × rộng × số tấm), vol (dài × rộng × cao × số), text
// (chữ × số lượng).
type PieceKind string

const (
	PieceLen  PieceKind = "len"
	PieceArea PieceKind = "area"
	PieceVol  PieceKind = "vol"
	PieceText PieceKind = "text"
)

// PieceKindOf trả kiểu đoạn của đơn vị: mét → len, m2 → area, khối → vol, còn lại text.
func PieceKindOf(unit string) PieceKind {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "mét":
		return PieceLen
	case "m2":
		return PieceArea
	case "khối":
		return PieceVol
	}
	return PieceText
}

// Piece là một đoạn. Kích thước tính bằng mét; cột nào không thuộc kiểu thì nil (Label rỗng nếu không phải text).
type Piece struct {
	Kind                  PieceKind
	Length, Width, Height *big.Rat
	Count                 *big.Rat
	Label                 string
}

// dims trả các kích thước theo kiểu, theo thứ tự nhập; ok = false nếu kiểu lạ.
func (p Piece) dims() (want int, ok bool) {
	switch p.Kind {
	case PieceLen:
		return 1, true
	case PieceArea:
		return 2, true
	case PieceVol:
		return 3, true
	case PieceText:
		return 0, true
	}
	return 0, false
}

var thousand = big.NewRat(1000, 1)

// threeDigits cho biết r có tối đa 3 chữ số lẻ.
func threeDigits(r *big.Rat) bool {
	return new(big.Rat).Mul(r, thousand).IsInt()
}

func positive3(r *big.Rat) bool { return r != nil && r.Sign() > 0 && threeDigits(r) }

// Valid kiểm một đoạn: đủ cột của kiểu (không thừa), số > 0 và tối đa 3 chữ số lẻ, chữ không trống.
func (p Piece) Valid() error {
	n, ok := p.dims()
	if !ok {
		return fmt.Errorf("kiểu quy cách lạ %q", p.Kind)
	}
	all := []*big.Rat{p.Length, p.Width, p.Height}
	for i, r := range all {
		if i < n && !positive3(r) {
			return errors.New("kích thước phải lớn hơn 0, tối đa 3 chữ số lẻ")
		}
		if i >= n && r != nil {
			return errors.New("quy cách thừa kích thước")
		}
	}
	if !positive3(p.Count) {
		return errors.New("số tấm, số lượng phải lớn hơn 0, tối đa 3 chữ số lẻ")
	}
	if p.Kind == PieceText && strings.TrimSpace(p.Label) == "" {
		return errors.New("quy cách chưa có chữ")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(p.Label)); n > MaxPieceLabel {
		return fmt.Errorf("chữ quy cách dài %d ký tự, tối đa %d", n, MaxPieceLabel)
	}
	if p.Kind != PieceText && p.Label != "" {
		return errors.New("quy cách kích thước không có chữ")
	}
	return nil
}

// qty là số lượng của đoạn: tích kích thước × số (text: số).
func (p Piece) qty() *big.Rat {
	q := new(big.Rat).Set(p.Count)
	n, _ := p.dims()
	for _, r := range []*big.Rat{p.Length, p.Width, p.Height}[:n] {
		q.Mul(q, r)
	}
	return q
}

// RoundQty làm tròn r tới 3 chữ số lẻ, nửa lên (r ≥ 0).
func RoundQty(r *big.Rat) *big.Rat {
	x := new(big.Rat).Mul(r, thousand)
	num, den := x.Num(), x.Denom()
	q, m := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Mul(m, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return new(big.Rat).SetFrac(q, big.NewInt(1000))
}

// Giới hạn quy cách (FR-083, anh Dũng chốt 21/12/2026): để dòng in không dài quá trang.
const (
	MaxPieces     = 30  // đoạn mỗi dòng
	MaxPieceLabel = 100 // ký tự chữ quy cách mỗi đoạn
)

// PiecesQty trả số lượng dòng = Σ số lượng các đoạn, làm tròn 3 chữ số lẻ. Lỗi nếu rỗng, có đoạn sai, các
// đoạn khác kiểu nhau, hoặc tổng sau làm tròn bằng 0.
func PiecesQty(ps []Piece) (*big.Rat, error) {
	if len(ps) == 0 {
		return nil, errors.New("quy cách chưa có đoạn nào")
	}
	if len(ps) > MaxPieces {
		return nil, fmt.Errorf("quy cách có %d đoạn, tối đa %d", len(ps), MaxPieces)
	}
	sum := new(big.Rat)
	for i, p := range ps {
		if err := p.Valid(); err != nil {
			return nil, fmt.Errorf("đoạn %d: %w", i+1, err)
		}
		if p.Kind != ps[0].Kind {
			return nil, errors.New("các đoạn quy cách phải cùng kiểu")
		}
		sum.Add(sum, p.qty())
	}
	q := RoundQty(sum)
	if q.Sign() == 0 {
		return nil, errors.New("tổng quy cách bằng 0 sau khi làm tròn 3 chữ số lẻ")
	}
	return q, nil
}

var (
	quickSplit = regexp.MustCompile(`[\s;]+`)
	quickNum   = regexp.MustCompile(`^\d+([.,]\d+)?$`)
)

// ParseQuick đọc ô gõ nhanh (AC 11.20): đoạn cách nhau khoảng trắng hoặc ";", số nối bằng x, ×, *, số lẻ chấm
// hoặc phẩy; mét 2 số (dài, số tấm), m² 3 số, khối 4 số. Trả các đoạn đúng và nguyên văn các đoạn sai, theo
// thứ tự. Kiểu text không có gõ nhanh: mọi đoạn đều sai.
func ParseQuick(kind PieceKind, s string) (ok []Piece, bad []string) {
	n, valid := Piece{Kind: kind}.dims()
	for _, tok := range quickSplit.Split(strings.TrimSpace(s), -1) {
		if tok == "" {
			continue
		}
		p, good := parseQuickPiece(kind, n, tok)
		if !valid || kind == PieceText || !good {
			bad = append(bad, tok)
			continue
		}
		ok = append(ok, p)
	}
	return ok, bad
}

func parseQuickPiece(kind PieceKind, n int, tok string) (Piece, bool) {
	parts := strings.FieldsFunc(strings.ToLower(tok), func(r rune) bool { return r == 'x' || r == '×' || r == '*' })
	if len(parts) != n+1 || strings.Count(strings.ToLower(tok), "x")+strings.Count(tok, "×")+strings.Count(tok, "*") != n {
		return Piece{}, false
	}
	nums := make([]*big.Rat, len(parts))
	for i, v := range parts {
		if !quickNum.MatchString(v) {
			return Piece{}, false
		}
		r, err := ParseDecimal(strings.Replace(v, ",", ".", 1))
		if err != nil {
			return Piece{}, false
		}
		nums[i] = r
	}
	p := Piece{Kind: kind, Count: nums[n]}
	dims := []**big.Rat{&p.Length, &p.Width, &p.Height}
	for i := 0; i < n; i++ {
		*dims[i] = nums[i]
	}
	return p, p.Valid() == nil
}

// viDecimal viết số kiểu Việt Nam: dấu phẩy thập phân, bỏ số 0 thừa.
func viDecimal(r *big.Rat) string {
	s, _ := FormatDecimal(r)
	return strings.Replace(s, ".", ",", 1)
}

// Text viết đoạn để in dưới tên hàng: "3,3m × 8", "2m × 1,2m × 5", "cắt 2m × 2,5".
func (p Piece) Text() string {
	if p.Kind == PieceText {
		return strings.TrimSpace(p.Label) + " × " + viDecimal(p.Count)
	}
	n, _ := p.dims()
	var parts []string
	for _, r := range []*big.Rat{p.Length, p.Width, p.Height}[:n] {
		parts = append(parts, viDecimal(r)+"m")
	}
	return strings.Join(append(parts, viDecimal(p.Count)), " × ")
}
