// Package vietqr dựng chuỗi mã QR chuyển khoản VietQR (chuẩn EMVCo của NAPAS)
// và vẽ mã thành SVG cho trang in (research R9).
package vietqr

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	napasGUID   = "A000000727"
	serviceAcct = "QRIBFTTA" // chuyển khoản nhanh tới số tài khoản
)

// banks: mã BIN theo tên ngân hàng trong thiết lập (chữ thường, bỏ khoảng trắng).
var banks = map[string]string{
	"sacombank":   "970403",
	"agribank":    "970405",
	"vietcombank": "970436",
	"vietinbank":  "970415",
	"bidv":        "970418",
	"acb":         "970416",
	"techcombank": "970407",
	"mbbank":      "970422",
	"mb":          "970422",
}

// BIN trả mã BIN của ngân hàng theo tên (không phân biệt hoa thường, khoảng trắng).
func BIN(bankName string) (string, bool) {
	key := strings.ToLower(strings.Join(strings.Fields(bankName), ""))
	bin, ok := banks[key]
	return bin, ok
}

// tlv: độ dài tính theo byte, 2 chữ số (tối đa 99). Giá trị ở đây là chữ ASCII (BIN, số tài khoản,
// mã đơn), không có chữ có dấu.
func tlv(tag, value string) string {
	return fmt.Sprintf("%s%02d%s", tag, len(value), value)
}

// Payload dựng chuỗi VietQR động: chuyển amount đồng tới tài khoản account
// của ngân hàng bin, nội dung content (mã đơn, chữ không dấu).
func Payload(bin, account string, amount int64, content string) string {
	beneficiary := tlv("00", bin) + tlv("01", account)
	merchant := tlv("00", napasGUID) + tlv("01", beneficiary) + tlv("02", serviceAcct)
	s := tlv("00", "01") +
		tlv("01", "12") +
		tlv("38", merchant) +
		tlv("53", "704") +
		tlv("54", strconv.FormatInt(amount, 10)) +
		tlv("58", "VN") +
		tlv("62", tlv("08", content)) +
		"6304"
	return s + crc16(s)
}

// crc16 là CRC-16/CCITT-FALSE (đa thức 0x1021, khởi đầu 0xFFFF), 4 chữ hex hoa.
func crc16(s string) string {
	crc := uint16(0xFFFF)
	for i := 0; i < len(s); i++ {
		crc ^= uint16(s[i]) << 8
		for b := 0; b < 8; b++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return fmt.Sprintf("%04X", crc)
}

// SVG vẽ mã QR của payload; chuỗi gốc nằm ở thuộc tính data-payload để test đọc lại.
func SVG(payload string) (string, error) {
	q, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		return "", err
	}
	bm := q.Bitmap() // đã gồm viền trắng
	n := len(bm)
	var d strings.Builder
	for y, row := range bm {
		for x, on := range row {
			if on {
				fmt.Fprintf(&d, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" `+
		`shape-rendering="crispEdges" class="qr" data-payload="%s">`+
		`<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`,
		n, n, html.EscapeString(payload), n, n, d.String()), nil
}
