package vietqr

import (
	_ "embed"
	"encoding/json"
	"strings"

	"thuantien/internal/textnorm"
)

// Bank là một ngân hàng, ví trong danh sách thành viên NAPAS do VietQR công bố (specs/009-so-quy FR-902).
// Code là khóa (BIN có thể trùng giữa hai ví); QR: tạo được mã chuyển nhanh tới số tài khoản.
type Bank struct {
	BIN   string `json:"bin"`
	Code  string `json:"code"`
	Short string `json:"short"`
	Name  string `json:"name"`
	QR    bool   `json:"qr"`
}

// banks.json: lấy từ https://api.vietqr.io/v2/banks (dữ liệu công khai), cập nhật bằng tools/capnhat-nganhang.
//
//go:embed banks.json
var banksJSON []byte

var (
	bankList  []Bank
	bankCodes = map[string]int{}
	bankKeys  = map[string]int{} // chữ gọn (không dấu, không khoảng trắng) của mã, tên viết tắt, tên đầy đủ
)

func init() {
	if err := json.Unmarshal(banksJSON, &bankList); err != nil {
		panic("vietqr: banks.json sai: " + err.Error())
	}
	for i, b := range bankList {
		bankCodes[b.Code] = i
		for _, k := range []string{b.Code, b.Short, b.Name} {
			if _, dup := bankKeys[key(k)]; !dup {
				bankKeys[key(k)] = i
			}
		}
	}
}

func key(s string) string { return strings.ReplaceAll(textnorm.Fold(s), " ", "") }

// Banks trả bản sao danh sách, theo thứ tự VietQR (ngân hàng lớn trước).
func Banks() []Bank { return append([]Bank(nil), bankList...) }

// ByCode tìm ngân hàng theo mã (VCB, VBA, MB…).
func ByCode(code string) (Bank, bool) {
	i, ok := bankCodes[code]
	if !ok {
		return Bank{}, false
	}
	return bankList[i], true
}

// Match khớp tên ngân hàng gõ tay (T11): bằng mã, tên viết tắt hoặc tên đầy đủ sau khi bỏ dấu, hoa thường, khoảng
// trắng. Không khớp một phần.
func Match(text string) (Bank, bool) {
	k := key(text)
	if k == "" {
		return Bank{}, false
	}
	i, ok := bankKeys[k]
	if !ok {
		return Bank{}, false
	}
	return bankList[i], true
}
