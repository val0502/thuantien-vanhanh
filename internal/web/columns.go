package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/prefs"
)

// Cột của bảng danh sách hàng (spec "Bảng danh sách hàng" đợt B, T091): khai báo một chỗ ở đây.
// Cột của các đặc tả sau (tồn kho, giá…) thêm vào productCols khi có.

const productsList = "products" // list_key trong user_list_prefs

// colDef là một cột chọn được.
type colDef struct {
	Key, Label, Group string
	Default           bool      // có trong cách bày mặc định
	HidePhone         bool      // điện thoại không hiện
	Perm              auth.Perm // khác rỗng: chỉ người có quyền này có cột (Giá vốn, FR-413)
}

// productCols: thứ tự ở đây là thứ tự mặc định và thứ tự trong "Cột ▾". Mã hàng (code) luôn hiện,
// đứng đầu, không nằm trong danh sách này. Cột thuộc tính riêng ("attr:<mã>") thêm theo danh mục.
var productCols = []colDef{
	{Key: "image", Label: "Ảnh", Group: "Cơ bản", Default: true},
	{Key: "name", Label: "Tên hàng", Group: "Cơ bản", Default: true},
	{Key: "category", Label: "Nhóm", Group: "Cơ bản", Default: true, HidePhone: true},
	{Key: "brand", Label: "Thương hiệu", Group: "Cơ bản"},
	{Key: "unit", Label: "Đơn vị", Group: "Cơ bản", Default: true},
	{Key: "tags", Label: "Nhãn", Group: "Cơ bản", Default: true, HidePhone: true},
	{Key: "barcode", Label: "Mã vạch", Group: "Mã"},
	{Key: "old_code", Label: "Mã cũ", Group: "Mã"},
	{Key: "attrs", Label: "Thuộc tính", Group: "Thuộc tính"},
	{Key: "weight", Label: "Trọng lượng", Group: "Khác"},
	{Key: "created", Label: "Ngày thêm", Group: "Khác"},
	{Key: "status", Label: "Trạng thái", Group: "Khác"},
	{Key: "booked", Label: "Đang đặt", Group: "Bán hàng"}, // specs/005-don-dat câu chuyện 7
	// specs/006-nhap-hang câu chuyện 6
	{Key: "stock", Label: "Tồn", Group: "Kho"},
	{Key: "cost", Label: "Giá vốn", Group: "Kho", Perm: auth.PermViewCost},
	{Key: "counted", Label: "Kiểm lần cuối", Group: "Kho"},
}

const (
	colMinWidth = 50
	colMaxWidth = 800
	attrPrefix  = "attr:"
)

// column là một cột đang hiện của bảng. AttrID khác 0 với cột thuộc tính riêng.
type column struct {
	colDef
	Width  int // px; 0 = tự co
	AttrID int64
}

// columnSet là mọi cột chọn được lúc này: cột cố định và một cột cho mỗi thuộc tính của danh mục.
type columnSet map[string]colDef

// productColumns trả mọi cột người u chọn được theo thứ tự trong "Cột ▾" (cột thuộc tính riêng ngay sau cột
// "Thuộc tính" gộp) và tập cột để tra theo khóa. Cột cần quyền mà u không có thì không có.
func productColumns(ctx context.Context, c db.Conn, u *auth.User) ([]colDef, columnSet, error) {
	attrs, err := catalog.ListItems(ctx, c, catalog.ListAttributes)
	if err != nil {
		return nil, nil, err
	}
	var list []colDef
	for _, d := range productCols {
		if d.Perm != "" && !auth.Can(u, d.Perm) {
			continue
		}
		list = append(list, d)
		if d.Key == "attrs" {
			for _, a := range attrs {
				k := fmt.Sprintf("%s%d", attrPrefix, a.ID)
				list = append(list, colDef{Key: k, Label: a.Name, Group: "Thuộc tính"})
			}
		}
	}
	set := columnSet{}
	for _, d := range list {
		set[d.Key] = d
	}
	return list, set, nil
}

// colGroup, colItem: một nhóm, một ô tick của "Cột ▾" (giao-dien.md "Bảng danh sách" mục 4).
type colGroup struct {
	Name  string
	Items []colItem
}

type colItem struct {
	colDef
	On, Lock bool
}

// columnMenu dựng "Cột ▾": Mã hàng đầu nhóm Cơ bản (luôn hiện), rồi mọi cột theo nhóm; ô tick theo các
// cột đang hiện.
func columnMenu(list []colDef, shown []column) []colGroup {
	on := map[string]bool{}
	for _, c := range shown {
		on[c.Key] = true
	}
	out := []colGroup{{Name: "Cơ bản", Items: []colItem{{colDef: colDef{Key: "code", Label: "Mã hàng"}, On: true, Lock: true}}}}
	for _, d := range list {
		if out[len(out)-1].Name != d.Group {
			out = append(out, colGroup{Name: d.Group})
		}
		g := &out[len(out)-1]
		g.Items = append(g.Items, colItem{colDef: d, On: on[d.Key]})
	}
	return out
}

func (set columnSet) column(p prefs.Column) (column, bool) {
	d, ok := set[p.Key]
	if !ok {
		return column{}, false
	}
	col := column{colDef: d, Width: p.Width}
	if id, ok := strings.CutPrefix(d.Key, attrPrefix); ok {
		col.AttrID, _ = strconv.ParseInt(id, 10, 64)
	}
	return col, true
}

// shown: các cột đang hiện theo cách bày đã lưu (nil = mặc định). Cột không còn thì bỏ qua.
func (set columnSet) shown(saved []prefs.Column) []column {
	var out []column
	if saved == nil {
		for _, d := range productCols {
			if d.Default {
				out = append(out, column{colDef: d})
			}
		}
		return out
	}
	seen := map[string]bool{}
	for _, p := range saved {
		if col, ok := set.column(p); ok && !seen[p.Key] {
			seen[p.Key] = true
			out = append(out, col)
		}
	}
	return out
}

// parseColumns đọc các giá trị `col` ("<khóa>" hoặc "<khóa>:<độ rộng>") của POST /prefs/products.
func (set columnSet) parseColumns(vals []string) ([]prefs.Column, error) {
	out := []prefs.Column{}
	seen := map[string]bool{}
	for _, v := range vals {
		key, w := v, 0
		// Khóa thuộc tính có dấu ":" ("attr:12"): độ rộng là phần sau dấu ":" cuối nếu còn dư.
		if i := strings.LastIndex(v, ":"); i > 0 {
			if _, isCol := set[v]; !isCol {
				n, err := strconv.Atoi(v[i+1:])
				if err != nil {
					return nil, fmt.Errorf("độ rộng cột không đúng: %q", v)
				}
				key, w = v[:i], n
				if w < colMinWidth || w > colMaxWidth {
					return nil, fmt.Errorf("độ rộng cột phải từ %d đến %d px: %q", colMinWidth, colMaxWidth, v)
				}
			}
		}
		if _, ok := set[key]; !ok {
			return nil, fmt.Errorf("không có cột %q", key)
		}
		if seen[key] {
			return nil, fmt.Errorf("cột %q ghi hai lần", key)
		}
		seen[key] = true
		out = append(out, prefs.Column{Key: key, Width: w})
	}
	return out, nil
}

// withoutDenied bỏ các giá trị `col` của cột cần quyền mà u không có (gửi thẳng cột Giá vốn thì bị bỏ, FR-413).
func withoutDenied(vals []string, u *auth.User) []string {
	out := vals[:0:0]
	for _, v := range vals {
		denied := false
		for _, d := range productCols {
			if d.Perm != "" && !auth.Can(u, d.Perm) && (v == d.Key || strings.HasPrefix(v, d.Key+":")) {
				denied = true
			}
		}
		if !denied {
			out = append(out, v)
		}
	}
	return out
}

// savePrefs là POST /prefs/products (contracts/man-hinh.md): lưu cách bày bảng hàng của người đang
// đăng nhập. Kiểm hết rồi mới ghi; sai thì 400, không ghi gì.
func (s *Server) savePrefs(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "dữ liệu gửi lên không đúng", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	uid := currentUser(r).ID
	_, set, err := productColumns(ctx, s.DB, currentUser(r))
	if err != nil {
		s.serverError(w, "danh sách cột", err)
		return
	}
	var cols []prefs.Column
	if r.PostForm.Get("cols") == "1" {
		if cols, err = set.parseColumns(withoutDenied(r.PostForm["col"], currentUser(r))); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	size, hasSize := -1, r.PostForm.Has("size")
	if hasSize {
		n, ok := pageSizes[r.PostForm.Get("size")]
		if !ok {
			http.Error(w, "số dòng một trang không có", http.StatusBadRequest)
			return
		}
		size = n
	}
	err = db.WithTx(ctx, s.DB, func(tx pgx.Tx) error {
		if r.PostForm.Get("reset") == "1" {
			if err := prefs.ResetColumns(ctx, tx, uid, productsList); err != nil {
				return err
			}
		}
		if cols != nil {
			if err := prefs.SaveColumns(ctx, tx, uid, productsList, cols); err != nil {
				return err
			}
		}
		if hasSize {
			return prefs.SavePageSize(ctx, tx, uid, productsList, size)
		}
		return nil
	})
	if err != nil {
		s.serverError(w, "lưu cách bày", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// tableView là phần dùng chung để dựng dòng hàng: cột đang hiện và dữ liệu thêm của các dòng.
type tableView struct {
	Cols   []column
	Menu   []colGroup // "Cột ▾"; chỉ có khi dựng cả trang
	Extras map[int64]*catalog.RowExtra
}

// rowView, cellView: dữ liệu cho template "item", "cell".
type rowView struct {
	Row catalog.ListRow
	T   tableView
}

type cellView struct {
	H *catalog.Hit
	E *catalog.RowExtra // nil khi không cột nào cần
	C column
}

// needExtras: có cột nào cần catalog.RowExtras không.
func (t tableView) needExtras() bool {
	for _, c := range t.Cols {
		switch {
		case c.AttrID != 0, c.Key == "barcode", c.Key == "old_code", c.Key == "weight", c.Key == "created", c.Key == "booked",
			c.Key == "stock", c.Key == "cost", c.Key == "counted":
			return true
		}
	}
	return false
}

// loadExtras nạp dữ liệu thêm cho các dòng hàng rows khi có cột cần.
func (s *Server) loadExtras(ctx context.Context, t *tableView, rows []catalog.ListRow) error {
	if !t.needExtras() {
		return nil
	}
	var ids []int64
	for _, r := range rows {
		if r.Hit != nil {
			ids = append(ids, r.Hit.ID)
		}
	}
	var err error
	t.Extras, err = catalog.RowExtras(ctx, s.DB, ids)
	return err
}

// tableLayout đọc cách bày của người đang đăng nhập: các cột hiện cùng "Cột ▾", số dòng một trang đã
// lưu ("" = chưa).
func (s *Server) tableLayout(r *http.Request) (tableView, string, error) {
	u := currentUser(r)
	if u == nil {
		return tableView{}, "", errors.New("chưa đăng nhập")
	}
	l, err := prefs.Load(r.Context(), s.DB, u.ID, productsList)
	if err != nil {
		return tableView{}, "", err
	}
	list, set, err := productColumns(r.Context(), s.DB, u)
	if err != nil {
		return tableView{}, "", err
	}
	size := ""
	if l.PageSize != nil {
		for k, v := range pageSizes {
			if v == *l.PageSize {
				size = k
			}
		}
	}
	cols := set.shown(l.Columns)
	return tableView{Cols: cols, Menu: columnMenu(list, cols)}, size, nil
}
