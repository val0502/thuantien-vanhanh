package vietqr

import (
	"strings"
	"testing"
)

// Ví dụ VietQR động công bố trong README thư viện vietnam-qr-pay
// (https://github.com/xuannghia/vietnam-qr-pay, mục "VietQR Động"): BIN 970416,
// tài khoản 257678859, 10.000 đồng, nội dung "Chuyen tien". Đúng bố cục research R9
// (tag 62 chỉ có 08), CRC 53E6 đã tính lại độc lập khi viết test.
const docExample = "00020101021238530010A0000007270123000697041601092576788590208QRIBFTTA" +
	"53037045405100005802VN62150811Chuyen tien630453E6"

func TestPayload_ViDuTaiLieu(t *testing.T) {
	got := Payload("970416", "257678859", 10000, "Chuyen tien")
	if got != docExample {
		t.Fatalf("Payload =\n%s\nmuốn\n%s", got, docExample)
	}
}

func TestPayload_TungTag(t *testing.T) {
	p := Payload("970403", "0123456789", 1284500, "BH000123")
	want := []string{
		"000201", // phiên bản
		"010212", // QR động, có số tiền
		"38",     // thông tin người nhận
		"0010A000000727",
		"0006970403",
		"01100123456789",
		"0208QRIBFTTA",
		"5303704", // VND
		"54071284500",
		"5802VN",
		"62120808BH000123",
		"6304",
	}
	rest := p
	for _, w := range want {
		i := strings.Index(rest, w)
		if i < 0 {
			t.Fatalf("thiếu %q (theo thứ tự) trong %s", w, p)
		}
		rest = rest[i+len(w):]
	}
	if len(rest) != 4 {
		t.Fatalf("CRC phải 4 ký tự cuối, còn %q", rest)
	}
	if crc16(p[:len(p)-4]) != rest {
		t.Fatalf("CRC %s không khớp %s", rest, crc16(p[:len(p)-4]))
	}
}

// Giá trị kiểm chuẩn của CRC-16/CCITT-FALSE (catalogue reveng): "123456789" -> 29B1.
func TestCRC16_GiaTriChuan(t *testing.T) {
	if got := crc16("123456789"); got != "29B1" {
		t.Fatalf("crc16 = %s, muốn 29B1", got)
	}
}

func TestBIN_TheoTenNganHang(t *testing.T) {
	for _, name := range []string{"Sacombank", "sacombank", " SACOMBANK "} {
		bin, ok := BIN(name)
		if !ok || bin != "970403" {
			t.Fatalf("BIN(%q) = %q, %v; muốn 970403", name, bin, ok)
		}
	}
	if _, ok := BIN("Ngân hàng không có"); ok {
		t.Fatal("ngân hàng lạ phải báo không có")
	}
}

func TestSVG_CoDataPayload(t *testing.T) {
	p := Payload("970403", "0123456789", 50000, "BH000001")
	svg, err := SVG(p)
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	if !strings.HasPrefix(s, "<svg") || !strings.Contains(s, `data-payload="`+p+`"`) {
		t.Fatalf("SVG thiếu data-payload: %.200s", s)
	}
	if !strings.Contains(s, "<path") || !strings.HasSuffix(s, "</svg>") {
		t.Fatalf("SVG không có điểm vẽ: %.200s", s)
	}
}
