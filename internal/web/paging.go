package web

import (
	"net/url"
	"strconv"
)

// Thanh trang dưới bảng danh sách (spec "Bảng danh sách hàng", giao-dien.md "Bảng danh sách" mục 3).

// pageLink là một nút trang: số trang và địa chỉ, hoặc dấu … (Gap).
type pageLink struct {
	Num     int
	URL     string
	Current bool
	Gap     bool
}

// pageWindow: số trang hiện hai bên trang đang xem; xa hơn thì thay bằng dấu ….
const pageWindow = 2

// PageURL: địa chỉ trang n với bộ lọc, ô tìm, cỡ trang đang dùng (trang 1 không ghi page).
func (d productListData) PageURL(n int) string {
	v := url.Values{}
	for k, vals := range d.raw {
		v[k] = vals
	}
	if n > 1 {
		v.Set("page", strconv.Itoa(n))
	}
	return filterURL(v)
}

// PageLinks: trang đầu, các trang quanh trang đang xem, trang cuối; khoảng bỏ qua là dấu ….
func (d productListData) PageLinks() []pageLink {
	var out []pageLink
	for n := 1; n <= d.Pages; n++ {
		if n == 1 || n == d.Pages || n >= d.Page-pageWindow && n <= d.Page+pageWindow {
			out = append(out, pageLink{Num: n, URL: d.PageURL(n), Current: n == d.Page})
		} else if len(out) > 0 && !out[len(out)-1].Gap {
			out = append(out, pageLink{Gap: true})
		}
	}
	return out
}

// RowFrom, RowTo: thứ tự dòng đầu, dòng cuối của trang đang xem (đếm từ 1).
func (d productListData) RowFrom() int {
	if d.Lines == 0 {
		return 0
	}
	return (d.Page-1)*pageSizes[d.Size] + 1
}

func (d productListData) RowTo() int {
	if n := pageSizes[d.Size]; n > 0 && d.Page*n < d.Lines {
		return d.Page * n
	}
	return d.Lines
}

// formatInt viết số nguyên có dấu chấm ngăn hàng nghìn (cách viết Việt Nam): 2356 → "2.356".
func formatInt(n int) string {
	s := strconv.Itoa(n)
	neg := n < 0
	if neg {
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}
