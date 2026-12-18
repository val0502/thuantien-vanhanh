package web

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"thuantien/internal/catalog"
)

// Thanh lọc bên trái (spec.md "Thanh lọc bên trái", giao-dien.md): mỗi mục một ô chọn có tìm, đã chọn
// gì thì nhãn nằm dưới ô của mục đó. Nhãn và "Bỏ chọn" là link bỏ đúng lựa chọn đó (chạy cả khi không
// có JS; app.js chặn link để bỏ tick rồi lọc lại tại chỗ).

// attrShown: số thuộc tính nhiều hàng nhất hiện sẵn, còn lại sau "Thêm N thuộc tính".
const attrShown = 4

// categoryItem là một nhóm trong cây nhóm ở thanh lọc.
type categoryItem struct {
	ID      int64
	Parent  int64  // 0 = nhóm gốc
	Label   string // tên cấp cuối
	Path    string // "SẮT THÉP › SẮT HỘP": hiện khi gõ tìm, vì nhiều nhóm con trùng tên
	Depth   int
	HasKids bool
	Checked bool // đã chọn, hoặc có nhóm trên đã chọn
}

// attrRowData: một thuộc tính ở thanh lọc kèm dữ liệu trang (để biết ô nào đã tick).
type attrRowData struct {
	D productListData
	A catalog.AttributeOption
}

// filterChip là một nhãn đã chọn: chữ, chữ đầy đủ khi rê chuột, link bỏ nhãn.
type filterChip struct {
	Label, Title, RemoveURL string
	Value                   string // giá trị ô tick của nhãn (app.js bỏ tick đúng ô đó)
}

// filterURL dựng địa chỉ danh sách với các tham số v (bỏ tham số rỗng).
func filterURL(v url.Values) string {
	if enc := v.Encode(); enc != "" {
		return "/products?" + enc
	}
	return "/products"
}

// without trả địa chỉ hiện tại bỏ các giá trị của key mà drop chọn (drop nil: bỏ cả key).
func (d productListData) without(key string, drop func(string) bool) string {
	v := url.Values{}
	for k, vals := range d.raw {
		for _, x := range vals {
			if k == key && (drop == nil || drop(x)) {
				continue
			}
			v.Add(k, x)
		}
	}
	return filterURL(v)
}

// ResetURL: "Bỏ chọn" của một mục (bỏ mọi lựa chọn của tham số đó).
func (d productListData) ResetURL(key string) string { return d.without(key, nil) }

// buildCategories dựng cây nhóm từ đường dẫn "A>>B>>C" (đã xếp theo đường dẫn) và nhãn các nhóm đã
// chọn: nhóm nào có nhóm trên cũng được chọn thì gộp vào nhãn của nhóm trên; bỏ nhãn nhóm trên thì bỏ
// cả các nhóm con.
func (d *productListData) buildCategories(opts []catalog.Option) {
	byPath := map[string]int64{}
	for _, c := range opts {
		byPath[c.Name] = c.ID
	}
	idx := map[int64]int{}
	d.Categories = d.Categories[:0]
	for _, c := range opts {
		parts := strings.Split(c.Name, ">>")
		it := categoryItem{ID: c.ID, Label: parts[len(parts)-1], Path: strings.Join(parts, " › "), Depth: len(parts) - 1}
		if len(parts) > 1 {
			it.Parent = byPath[strings.Join(parts[:len(parts)-1], ">>")]
			if i, ok := idx[it.Parent]; ok {
				d.Categories[i].HasKids = true
			}
		}
		idx[c.ID] = len(d.Categories)
		d.Categories = append(d.Categories, it)
	}
	selectedAbove := func(it categoryItem) bool {
		for p := it.Parent; p != 0; {
			if d.CatSel[p] {
				return true
			}
			i, ok := idx[p]
			if !ok {
				return false
			}
			p = d.Categories[i].Parent
		}
		return false
	}
	d.CatChips = nil
	for i, it := range d.Categories {
		above := selectedAbove(it)
		d.Categories[i].Checked = d.CatSel[it.ID] || above
		if !d.CatSel[it.ID] || above {
			continue
		}
		prefix := opts[idx[it.ID]].Name + ">>"
		drop := map[string]bool{strconv.FormatInt(it.ID, 10): true}
		for _, c := range opts {
			if strings.HasPrefix(c.Name, prefix) {
				drop[strconv.FormatInt(c.ID, 10)] = true
			}
		}
		d.CatChips = append(d.CatChips, filterChip{Label: it.Label, Title: it.Path, Value: strconv.FormatInt(it.ID, 10),
			RemoveURL: d.without("category", func(v string) bool { return drop[v] })})
	}
}

// unknownCategoryChips: nhóm có trong địa chỉ mà không còn (link cũ, nhóm đã xóa) vẫn lọc, nên có nhãn
// để bỏ (review T086). Xếp theo mã cho ổn định.
func (d *productListData) unknownCategoryChips() {
	known := map[int64]bool{}
	for _, c := range d.Categories {
		known[c.ID] = true
	}
	var ids []int64
	for id := range d.CatSel {
		if !known[id] {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		v := strconv.FormatInt(id, 10)
		d.CatChips = append(d.CatChips, filterChip{Label: "Nhóm không còn", Title: "Nhóm " + v + " không còn trong danh mục",
			Value: v, RemoveURL: d.without("category", func(x string) bool { return x == v })})
	}
}

// buildBrandChips: nhãn các thương hiệu đã chọn, theo thứ tự tên.
func (d *productListData) buildBrandChips() {
	d.BrandChips = nil
	for _, b := range d.BrandList {
		if d.Brands[b.ID] {
			id := strconv.FormatInt(b.ID, 10)
			d.BrandChips = append(d.BrandChips, filterChip{Label: b.Name, Title: b.Name, Value: id,
				RemoveURL: d.without("brand", func(v string) bool { return v == id })})
		}
	}
}

// AttrChips: nhãn các giá trị đã chọn của một thuộc tính.
func (d productListData) AttrChips(a catalog.AttributeOption) []filterChip {
	var out []filterChip
	for _, v := range a.Values {
		key := strconv.FormatInt(a.ID, 10) + ":" + v
		if d.AttrSel[key] {
			out = append(out, filterChip{Label: v, Title: a.Name + ": " + v, Value: key,
				RemoveURL: d.without("attr", func(x string) bool { return x == key })})
		}
	}
	return out
}

// splitAttrs chia thuộc tính: hiện sẵn attrShown cái nhiều hàng nhất và mọi cái đang chọn; còn lại để
// sau "Thêm". Mỗi phần giữ thứ tự ban đầu (theo tên).
func splitAttrs(opts []catalog.AttributeOption, selected map[int64]bool) (shown, more []catalog.AttributeOption) {
	top := make([]catalog.AttributeOption, len(opts))
	copy(top, opts)
	sort.SliceStable(top, func(i, j int) bool { return top[i].Products > top[j].Products })
	keep := map[int64]bool{}
	for i := 0; i < len(top) && i < attrShown; i++ {
		keep[top[i].ID] = true
	}
	for _, o := range opts {
		if keep[o.ID] || selected[o.ID] {
			shown = append(shown, o)
		} else {
			more = append(more, o)
		}
	}
	return shown, more
}
