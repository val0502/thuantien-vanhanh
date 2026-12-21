package units

import (
	"strings"
	"testing"
)

// Kiểu đoạn quy cách theo tên đơn vị (data-model.md line_pieces; spec.md FR-083, "Còn để mở").
func TestPieceKindOf(t *testing.T) {
	for u, want := range map[string]PieceKind{
		"mét": PieceLen, "Mét": PieceLen, " mét ": PieceLen,
		"m2": PieceArea, "M2": PieceArea,
		"khối": PieceVol,
		"cây":  PieceText, "tấm": PieceText, "m": PieceText, "": PieceText, "kg": PieceText,
	} {
		if got := PieceKindOf(u); got != want {
			t.Errorf("PieceKindOf(%q) = %q, muốn %q", u, got, want)
		}
	}
}

func fmtQty(t *testing.T, ps []Piece) string {
	t.Helper()
	q, err := PiecesQty(ps)
	if err != nil {
		t.Fatalf("PiecesQty: %v", err)
	}
	s, _ := FormatDecimal(q)
	return s
}

// Số lượng dòng = Σ (tích kích thước × số), làm tròn 3 chữ số lẻ (tròn nửa lên); text = Σ số. Bắt: cộng số
// tấm thay vì mét; làm tròn từng đoạn thay vì tổng; dùng số thực (0,1 + 0,2).
func TestPiecesQty(t *testing.T) {
	d := MustDecimal
	cases := []struct {
		name string
		ps   []Piece
		want string
	}{
		{"mét: 3,3×8 + 1,5×4 = 32,4", []Piece{{Kind: PieceLen, Length: d("3.3"), Count: d("8")}, {Kind: PieceLen, Length: d("1.5"), Count: d("4")}}, "32.4"},
		{"không sai số thực", []Piece{{Kind: PieceLen, Length: d("0.1"), Count: d("1")}, {Kind: PieceLen, Length: d("0.2"), Count: d("1")}}, "0.3"},
		{"m²: 2×1,2×5 = 12", []Piece{{Kind: PieceArea, Length: d("2"), Width: d("1.2"), Count: d("5")}}, "12"},
		{"khối: 2×1×0,5×1 = 1", []Piece{{Kind: PieceVol, Length: d("2"), Width: d("1"), Height: d("0.5"), Count: d("1")}}, "1"},
		// 0,5 × 0,001 = 0,0005 mỗi đoạn; tổng 0,001. Làm tròn từng đoạn sẽ ra 0,001 + 0,001 = 0,002.
		{"làm tròn tổng, không từng đoạn", []Piece{
			{Kind: PieceArea, Length: d("0.5"), Width: d("0.001"), Count: d("1")},
			{Kind: PieceArea, Length: d("0.5"), Width: d("0.001"), Count: d("1")}}, "0.001"},
		{"tròn nửa lên", []Piece{{Kind: PieceArea, Length: d("0.5"), Width: d("0.001"), Count: d("1")}}, "0.001"}, // 0,0005
		{"text: Σ số", []Piece{{Kind: PieceText, Label: "cắt 2m", Count: d("2.5")}, {Kind: PieceText, Label: "nguyên", Count: d("1")}}, "3.5"},
	}
	for _, c := range cases {
		if got := fmtQty(t, c.ps); got != c.want {
			t.Errorf("%s: %s, muốn %s", c.name, got, c.want)
		}
	}
}

// Đoạn sai bị từ chối: thiếu cột của kiểu, ≤ 0, quá 3 chữ số lẻ, chữ trống, khác kiểu nhau, danh sách rỗng,
// tổng 0 sau làm tròn.
func TestPiecesQty_Sai(t *testing.T) {
	d := MustDecimal
	for name, ps := range map[string][]Piece{
		"rỗng":            nil,
		"mét thiếu dài":   {{Kind: PieceLen, Count: d("1")}},
		"mét thiếu số":    {{Kind: PieceLen, Length: d("1")}},
		"m² thiếu rộng":   {{Kind: PieceArea, Length: d("1"), Count: d("1")}},
		"khối thiếu cao":  {{Kind: PieceVol, Length: d("1"), Width: d("1"), Count: d("1")}},
		"dài 0":           {{Kind: PieceLen, Length: d("0"), Count: d("1")}},
		"số âm":           {{Kind: PieceLen, Length: d("1"), Count: d("-2")}},
		"4 chữ số lẻ":     {{Kind: PieceLen, Length: d("1.0001"), Count: d("1")}},
		"chữ trống":       {{Kind: PieceText, Label: "  ", Count: d("1")}},
		"hai kiểu":        {{Kind: PieceLen, Length: d("1"), Count: d("1")}, {Kind: PieceArea, Length: d("1"), Width: d("1"), Count: d("1")}},
		"kiểu lạ":         {{Kind: "weight", Length: d("1"), Count: d("1")}},
		"tổng 0 sau tròn": {{Kind: PieceArea, Length: d("0.001"), Width: d("0.001"), Count: d("1")}},
	} {
		if _, err := PiecesQty(ps); err == nil {
			t.Errorf("%s: muốn lỗi", name)
		}
	}
}

// Gõ nhanh (AC 11.20, bản vẽ 5): đoạn cách nhau khoảng trắng hoặc ";"; số nối bằng x, ×, *; số lẻ chấm hoặc
// phẩy; mét 2 số (dài x số tấm), m² 3 số, khối 4 số. Đoạn sai trả lại nguyên văn theo thứ tự, đoạn đúng vẫn
// lấy. text không có gõ nhanh.
func TestParseQuick(t *testing.T) {
	ps, bad := ParseQuick(PieceLen, "3.3x8  1,5×4;2*1 abc 3x 1x2x3 0x5")
	if len(ps) != 3 || fmtQty(t, ps) != "34.4" {
		t.Errorf("mét: %d đoạn, muốn 3 (3,3×8, 1,5×4, 2×1 = 34,4)", len(ps))
	}
	if strings.Join(bad, " ") != "abc 3x 1x2x3 0x5" {
		t.Errorf("đoạn sai = %q, muốn \"abc 3x 1x2x3 0x5\"", strings.Join(bad, " "))
	}
	if ps, bad := ParseQuick(PieceArea, "2x1.2x5"); len(ps) != 1 || len(bad) != 0 || fmtQty(t, ps) != "12" {
		t.Errorf("m²: %v %v", ps, bad)
	}
	if ps, bad := ParseQuick(PieceArea, "2x1.2"); len(ps) != 0 || len(bad) != 1 {
		t.Errorf("m² thiếu số tấm phải sai: %v %v", ps, bad)
	}
	if ps, bad := ParseQuick(PieceVol, "2x1x0.5x1 2x1x0,5"); len(ps) != 1 || len(bad) != 1 {
		t.Errorf("khối: %v %v", ps, bad)
	}
	if ps, bad := ParseQuick(PieceLen, "   "); len(ps) != 0 || len(bad) != 0 {
		t.Errorf("trống: %v %v", ps, bad)
	}
	if ps, bad := ParseQuick(PieceLen, "1.0001x2 1,2,3x2 -1x2"); len(ps) != 0 || len(bad) != 3 {
		t.Errorf("4 chữ số lẻ, số hai dấu phẩy, số âm phải sai: %v %v", ps, bad)
	}
	if ps, bad := ParseQuick(PieceText, "2x3"); len(ps) != 0 || len(bad) != 1 {
		t.Errorf("text không có gõ nhanh: %v %v", ps, bad)
	}
}

// Chữ quy cách in dưới tên hàng (AC 11.16): "3,3m × 8", "2m × 1,2m × 5", "2m × 1m × 0,5m × 1", "cắt 2m × 2,5".
func TestPieceText(t *testing.T) {
	d := MustDecimal
	for want, p := range map[string]Piece{
		"3,3m × 8":           {Kind: PieceLen, Length: d("3.3"), Count: d("8")},
		"2m × 1,2m × 5":      {Kind: PieceArea, Length: d("2"), Width: d("1.2"), Count: d("5")},
		"2m × 1m × 0,5m × 1": {Kind: PieceVol, Length: d("2"), Width: d("1"), Height: d("0.5"), Count: d("1")},
		"cắt 2m × 2,5":       {Kind: PieceText, Label: "cắt 2m", Count: d("2.5")},
	} {
		if got := p.Text(); got != want {
			t.Errorf("Text() = %q, muốn %q", got, want)
		}
	}
}

// Gõ nhanh, các ca biên (review T080): thiếu, thừa số; dấu nối đôi; X hoa; nhiều chữ số lẻ; số kiểu nghìn.
func TestParseQuick_Bien(t *testing.T) {
	for _, tok := range []string{"x8", "3x", "3xx8", "3.3x8x2", "0x8", "3.3333x8", "1.000,5x2", "3,x2", ",5x2"} {
		if ps, bad := ParseQuick(PieceLen, tok); len(ps) != 0 || len(bad) != 1 || bad[0] != tok {
			t.Errorf("%q phải là đoạn sai, giữ nguyên: %v %v", tok, ps, bad)
		}
	}
	if ps, bad := ParseQuick(PieceLen, "3X8"); len(ps) != 1 || len(bad) != 0 {
		t.Errorf("X hoa: %v %v", ps, bad)
	}
	// 0,0004 làm tròn về 0: tổng 0 bị từ chối; 0,0005 lên 0,001.
	if _, err := PiecesQty([]Piece{{Kind: PieceArea, Length: MustDecimal("0.4"), Width: MustDecimal("0.001"), Count: MustDecimal("1")}}); err == nil {
		t.Error("tổng 0,0004 phải bị từ chối (làm tròn về 0)")
	}
}

// Giới hạn (FR-083, chốt 21/12/2026): tối đa 30 đoạn mỗi dòng; chữ quy cách tối đa 100 ký tự (đếm ký tự,
// chữ có dấu tính 1, sau khi bỏ khoảng trắng đầu cuối). Bắt: đếm byte; lệch một ở biên.
func TestPiecesQty_GioiHan(t *testing.T) {
	one := Piece{Kind: PieceLen, Length: MustDecimal("1"), Count: MustDecimal("1")}
	many := func(n int) []Piece {
		ps := make([]Piece, n)
		for i := range ps {
			ps[i] = one
		}
		return ps
	}
	if _, err := PiecesQty(many(MaxPieces)); err != nil {
		t.Errorf("%d đoạn phải được: %v", MaxPieces, err)
	}
	if _, err := PiecesQty(many(MaxPieces + 1)); err == nil || !strings.Contains(err.Error(), "30") {
		t.Errorf("%d đoạn phải bị từ chối, lời báo nêu 30: %v", MaxPieces+1, err)
	}
	label := func(n int) []Piece {
		return []Piece{{Kind: PieceText, Label: "  " + strings.Repeat("ữ", n) + "  ", Count: MustDecimal("1")}}
	}
	if _, err := PiecesQty(label(MaxPieceLabel)); err != nil {
		t.Errorf("chữ %d ký tự có dấu phải được: %v", MaxPieceLabel, err)
	}
	if _, err := PiecesQty(label(MaxPieceLabel + 1)); err == nil || !strings.Contains(err.Error(), "100") {
		t.Errorf("chữ %d ký tự phải bị từ chối, lời báo nêu 100: %v", MaxPieceLabel+1, err)
	}
}
