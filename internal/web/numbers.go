package web

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"thuantien/internal/catalogfile"
)

// Đọc số kiểu Việt Nam trên các trang tạm bán hàng (contracts/man-hinh.md "Tham số dòng và phần đơn").
// Ô trống trả nil, nil. Số sai trả lỗi tiếng Việt; số âm, quá chữ số lẻ để sales kiểm (lời báo nêu dòng).

// qtyRe: số lượng; dấu phẩy là dấu thập phân; dấu chấm là dấu thập phân khi chỉ có một dấu chấm và không
// có dấu phẩy ("10.3"), là dấu ngăn nghìn khi có cả dấu phẩy ("1.284,5").
var (
	qtyCommaRe = regexp.MustCompile(`^-?[0-9]{1,3}(\.[0-9]{3})*(,[0-9]+)?$|^-?[0-9]+(,[0-9]+)?$`)
	qtyDotRe   = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
)

// parseQty đọc số lượng: "10,3", "10.3", "1.284,5". Khác parseMoney: "1.284" là 1,284 (một dấu chấm là
// dấu thập phân), vì số lượng thường lẻ còn số tiền không bao giờ lẻ.
func parseQty(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var norm string
	switch {
	case !strings.Contains(s, ",") && qtyDotRe.MatchString(s):
		norm = s
	case qtyCommaRe.MatchString(s):
		norm = strings.Replace(strings.ReplaceAll(s, ".", ""), ",", ".", 1)
	default:
		return nil, fmt.Errorf("%q không phải số lượng (vd 10,3)", s)
	}
	r, ok := new(big.Rat).SetString(norm)
	if !ok {
		return nil, fmt.Errorf("%q không phải số lượng (vd 10,3)", s)
	}
	return r, nil
}

// parseMoney đọc số tiền đồng: "1.284.500", "209000". Không nhận số âm, phần lẻ đồng.
func parseMoney(s string) (*int64, error) {
	v, err := catalogfile.ParsePrice(s)
	if err != nil {
		return nil, errors.New(strings.Replace(err.Error(), "giá là số nguyên đồng", "tiền là số nguyên đồng", 1))
	}
	return v, nil
}

var pctRe = regexp.MustCompile(`^[0-9]+([.,][0-9]+)?$`)

// parsePct đọc phần trăm: "5", "2,5", "2.5".
func parsePct(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !pctRe.MatchString(s) {
		return nil, fmt.Errorf("%q không phải phần trăm (vd 5 hoặc 2,5)", s)
	}
	r, _ := new(big.Rat).SetString(strings.Replace(s, ",", ".", 1))
	return r, nil
}
