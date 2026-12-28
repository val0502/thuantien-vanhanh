package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
)

// pageSizes: số dòng một trang chọn được (spec "Bảng danh sách hàng"); "all" là Tất cả (0).
var pageSizes = map[string]int{"20": 20, "50": 50, "100": 100, "all": 0}

const defaultPageSize = "20"

type productListData struct {
	Q          string
	CatSel     map[int64]bool // nhóm hàng đã tick
	Status     string
	Brands     map[int64]bool  // thương hiệu đã tick
	Kinds      map[string]bool // loại hàng đã tick
	Stock      map[string]bool // lọc kho đã tick (006 câu chuyện 6)
	AttrSel    map[string]bool // "<mã thuộc tính>:<giá trị>" đã tick
	Added      string          // "", today, 7d, 30d, range
	From, To   string          // YYYY-MM-DD khi Added = range
	query      catalog.SearchQuery
	Categories []categoryItem
	BrandList  []catalog.Option
	AttrShown  []catalog.AttributeOption // thuộc tính hiện sẵn (nhiều hàng nhất, đang chọn)
	AttrMore   []catalog.AttributeOption // còn lại, sau "Thêm N thuộc tính"
	CatChips   []filterChip
	BrandChips []filterChip
	raw        url.Values // tham số lọc đang dùng: dựng link bỏ từng lựa chọn
	IsAdmin    bool
	Rows       []catalog.ListRow
	Count      int    // số hàng ra (không tính dòng nhóm)
	Lines      int    // số dòng cả danh sách (dòng nhóm tính 1)
	Page       int    // trang đang xem
	Pages      int    // số trang
	Size       string // số dòng một trang: 20, 50, 100, all
	Table      tableView
	pageNum    int // trang xin (tham số page)
}

// Searching: chỉ một phần nhóm cùng loại khớp (tìm chữ hoặc lọc thuộc tính, loại, ngày thêm): dòng
// nhóm mở, ghi "khớp k/n".
func (d productListData) Searching() bool { return d.query.Narrowed() }

// attrIDs: các thuộc tính có giá trị đang tick.
func (d productListData) attrIDs() map[int64]bool {
	out := map[int64]bool{}
	for id := range d.query.Attrs {
		out[id] = true
	}
	return out
}

// HasAttr: ô giá trị thuộc tính có được tick không.
func (d productListData) HasAttr(id int64, v string) bool {
	return d.AttrSel[fmt.Sprintf("%d:%s", id, v)]
}

// statusFilters: made_to_order, processed giữ để link cũ vẫn chạy (nay là mục Loại hàng). deleted chỉ
// quản trị viên (tiêu chí 3.14).
var statusFilters = map[string]bool{
	"": true, string(catalog.FilterActive): true, string(catalog.FilterDiscontinued): true,
	string(catalog.FilterMadeToOrder): true, string(catalog.FilterProcessed): true, string(catalog.FilterAll): true,
}

var vnZone = time.FixedZone("ICT", 7*3600) // Việt Nam không đổi giờ theo mùa

func parseStatus(r *http.Request, v string) (catalog.StatusFilter, bool) {
	if v == string(catalog.FilterDeleted) {
		return catalog.FilterDeleted, auth.Can(currentUser(r), auth.PermAdmin)
	}
	return catalog.StatusFilter(v), statusFilters[v]
}

// parseFilters đọc tham số lọc của danh sách (contracts/man-hinh.md GET /products). Sai thì lỗi.
func parseFilters(r *http.Request, now time.Time) (productListData, error) {
	q := r.URL.Query()
	d := productListData{Q: clipQuery(q.Get("q")), Status: q.Get("status"), Brands: map[int64]bool{}, CatSel: map[int64]bool{},
		Kinds: map[string]bool{}, Stock: map[string]bool{}, AttrSel: map[string]bool{}, Added: q.Get("added"), From: q.Get("from"), To: q.Get("to")}
	// Link cũ: status=made_to_order, processed nay là mục Loại hàng.
	if d.Status == string(catalog.FilterMadeToOrder) || d.Status == string(catalog.FilterProcessed) {
		q["kind"] = append(q["kind"], d.Status)
		d.Status = ""
	}
	st, ok := parseStatus(r, d.Status)
	if !ok {
		return d, errors.New("bộ lọc trạng thái không có")
	}
	sq := catalog.SearchQuery{Text: d.Q, Status: st}
	for _, v := range q["category"] {
		if v == "" {
			continue
		}
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return d, errors.New("nhóm hàng không đúng")
		}
		if !d.CatSel[id] {
			d.CatSel[id] = true
			sq.CategoryIDs = append(sq.CategoryIDs, id)
		}
	}
	for _, v := range q["brand"] {
		if v == "" {
			continue
		}
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return d, errors.New("thương hiệu không đúng")
		}
		if !d.Brands[id] {
			d.Brands[id] = true
			sq.BrandIDs = append(sq.BrandIDs, id)
		}
	}
	for _, v := range q["kind"] {
		k := catalog.ProductKind(v)
		if k != catalog.ProductMadeToOrder && k != catalog.ProductProcessed {
			return d, errors.New("loại hàng không có")
		}
		if !d.Kinds[v] {
			d.Kinds[v] = true
			sq.Kinds = append(sq.Kinds, k)
		}
	}
	for _, v := range q["stock"] {
		k := catalog.StockFilter(v)
		if k != catalog.StockNegative && k != catalog.StockUncounted {
			return d, errors.New("lọc kho không có")
		}
		if !d.Stock[v] {
			d.Stock[v] = true
			sq.Stock = append(sq.Stock, k)
		}
	}
	for _, v := range q["attr"] {
		idS, val, ok := strings.Cut(v, ":")
		id, err := strconv.ParseInt(idS, 10, 64)
		if !ok || err != nil || val == "" {
			return d, errors.New("thuộc tính không đúng")
		}
		if sq.Attrs == nil {
			sq.Attrs = map[int64][]string{}
		}
		if !d.AttrSel[v] {
			d.AttrSel[v] = true
			sq.Attrs[id] = append(sq.Attrs[id], val)
		}
	}
	if d.Added == "" && (d.From != "" || d.To != "") {
		d.Added = "range" // gõ ngày mà chưa chọn "Từ ngày đến ngày"
	}
	today := time.Date(now.In(vnZone).Year(), now.In(vnZone).Month(), now.In(vnZone).Day(), 0, 0, 0, 0, vnZone)
	switch d.Added {
	case "":
	case "today":
		sq.AddedFrom = today
	case "7d":
		sq.AddedFrom = today.AddDate(0, 0, -6)
	case "30d":
		sq.AddedFrom = today.AddDate(0, 0, -29)
	case "range":
		day := func(v string) (time.Time, error) { return time.ParseInLocation("2006-01-02", v, vnZone) }
		if d.From != "" {
			var err error
			if sq.AddedFrom, err = day(d.From); err != nil {
				return d, errors.New("ngày không đúng")
			}
		}
		if d.To != "" {
			t, err := day(d.To)
			if err != nil {
				return d, errors.New("ngày không đúng")
			}
			sq.AddedTo = t.AddDate(0, 0, 1) // gồm cả ngày cuối
		}
	default:
		return d, errors.New("ngày thêm hàng không có")
	}
	// Không ghi size thì productList lấy theo cách bày đã lưu (T091).
	d.Size = q.Get("size")
	if _, ok := pageSizes[d.Size]; d.Size != "" && !ok {
		return d, errors.New("số dòng một trang không có")
	}
	d.pageNum = 1
	if v := q.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return d, errors.New("trang không đúng")
		}
		d.pageNum = n
	}
	d.query = sq
	d.raw = url.Values{}
	for k, v := range q {
		// Bỏ trang: link bỏ lọc, đổi lọc thì về trang 1.
		if k == "page" {
			continue
		}
		if k != "part" && k != "status" || k == "status" && d.Status != "" {
			d.raw[k] = v
		}
	}
	return d, nil
}

// productList là màn hình danh sách hàng: tìm, lọc ở thanh bên trái (câu chuyện 3, tiêu chí
// 3.12–3.14). htmx gọi thì chỉ trả mảnh bảng.
func (s *Server) productList(w http.ResponseWriter, r *http.Request) {
	// Trang đủ và mảnh bảng cùng một địa chỉ: báo trình duyệt đừng lấy nhầm từ bộ nhớ đệm.
	w.Header().Add("Vary", "HX-Request")
	d, err := parseFilters(r, s.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	part := r.URL.Query().Get("part")
	if part != "" && part != "filters" && part != "ids" {
		http.Error(w, "phần trang không có", http.StatusBadRequest)
		return
	}
	if part == "ids" {
		s.matchingIDs(w, r, d)
		return
	}
	if part == "filters" {
		if err := s.fillFilters(r, &d); err != nil {
			s.serverError(w, "danh sách lọc", err)
			return
		}
		s.renderBlock(w, r, http.StatusOK, "product_list", "filters", "Hàng hóa", d)
		return
	}
	table, saved, err := s.tableLayout(r)
	if err != nil {
		s.serverError(w, "cách bày bảng", err)
		return
	}
	if wantXLSX(r) {
		s.exportProducts(w, r, d, table)
		return
	}
	d.Table = table
	if d.Size == "" {
		d.Size = saved
	}
	if d.Size == "" {
		d.Size = defaultPageSize
	}
	res, err := catalog.List(r.Context(), s.DB, d.query, catalog.Page{Num: d.pageNum, Size: pageSizes[d.Size]})
	if err != nil {
		s.serverError(w, "tìm hàng", err)
		return
	}
	d.Rows, d.Count, d.Lines, d.Page, d.Pages = res.Rows, res.Hits, res.Lines, res.Page, res.Pages
	if err := s.loadExtras(r.Context(), &d.Table, d.Rows); err != nil {
		s.serverError(w, "dữ liệu cột", err)
		return
	}
	// htmx khôi phục lịch sử (nút Back) cần trang đủ.
	if r.Header.Get("HX-Request") != "" && r.Header.Get("HX-History-Restore-Request") == "" {
		s.renderBlock(w, r, http.StatusOK, "product_list", "rows", "Hàng hóa", d)
		return
	}
	if err := s.fillFilters(r, &d); err != nil {
		s.serverError(w, "danh sách lọc", err)
		return
	}
	s.render(w, r, http.StatusOK, "product_list", "Hàng hóa", d)
}

// fillFilters nạp các lựa chọn của thanh lọc: cây nhóm, thương hiệu, thuộc tính và giá trị.
func (s *Server) fillFilters(r *http.Request, d *productListData) error {
	cats, err := catalog.CategoryOptions(r.Context(), s.DB)
	if err != nil {
		return err
	}
	if d.BrandList, err = catalog.BrandOptions(r.Context(), s.DB); err != nil {
		return err
	}
	attrs, err := catalog.AttributeOptions(r.Context(), s.DB)
	if err != nil {
		return err
	}
	d.AttrShown, d.AttrMore = splitAttrs(attrs, d.attrIDs())
	d.buildCategories(cats)
	d.unknownCategoryChips()
	d.buildBrandChips()
	d.IsAdmin = auth.Can(currentUser(r), auth.PermAdmin)
	return nil
}

// productRow là phần chi tiết mở ngay dưới dòng hàng (tiêu chí 3.11): mảnh <tr class="detail"> có tab.
func (s *Server) productRow(w http.ResponseWriter, r *http.Request) {
	d, ok := s.detailFor(w, r)
	if !ok {
		return
	}
	s.renderBlock(w, r, http.StatusOK, "product_row", "detail", d.Product.Code, d)
}

// detailFor đọc hàng theo {id}; trả false (đã trả lời 404 hoặc lỗi) nếu không có hoặc không được xem.
func (s *Server) detailFor(w http.ResponseWriter, r *http.Request) (*catalog.Detail, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	d, err := catalog.GetDetail(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) || err == nil && d.Product.DeletedAt != nil && !auth.Can(currentUser(r), auth.PermAdmin) {
		http.NotFound(w, r)
		return nil, false
	}
	if err != nil {
		s.serverError(w, "chi tiết hàng", err)
		return nil, false
	}
	return d, true
}

// familyRows là các dòng hàng của một nhóm cùng loại (xổ dòng nhóm, "Xem cả n"; tiêu chí 3.8, 3.9).
func (s *Server) familyRows(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	status, ok := parseStatus(r, r.URL.Query().Get("status"))
	if !ok {
		http.Error(w, "bộ lọc trạng thái không có", http.StatusBadRequest)
		return
	}
	hits, err := catalog.Search(r.Context(), s.DB, catalog.SearchQuery{FamilyID: id, Status: status})
	if err != nil {
		s.serverError(w, "hàng cùng loại", err)
		return
	}
	if len(hits) == 0 {
		http.NotFound(w, r)
		return
	}
	rows := make([]catalog.ListRow, len(hits))
	for i := range hits {
		rows[i] = catalog.ListRow{Hit: &hits[i], MemberOf: id}
	}
	t, _, err := s.tableLayout(r)
	if err == nil {
		err = s.loadExtras(r.Context(), &t, rows)
	}
	if err != nil {
		s.serverError(w, "cách bày bảng", err)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "product_list", "members", "Hàng cùng loại", membersData{Rows: rows, T: t})
}

// membersData: các dòng hàng con của một nhóm cùng loại và cách bày bảng.
type membersData struct {
	Rows []catalog.ListRow
	T    tableView
}

// clipQuery cắt chữ tìm quá dài (không ai gõ hơn 200 ký tự để tìm hàng).
func clipQuery(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

func optID(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	return strconv.ParseInt(s, 10, 64)
}

func (s *Server) serverError(w http.ResponseWriter, what string, err error) {
	s.Log.Error(what, "err", err)
	http.Error(w, "lỗi máy chủ", http.StatusInternalServerError)
}

// matchingIDs là GET /products?part=ids (contracts/man-hinh.md, T093): mã số mọi hàng khớp bộ lọc và ô
// tìm, không chia trang, cho "Chọn cả M hàng đang lọc".
func (s *Server) matchingIDs(w http.ResponseWriter, r *http.Request, d productListData) {
	hits, err := catalog.Search(r.Context(), s.DB, d.query)
	if err != nil {
		s.serverError(w, "tìm hàng", err)
		return
	}
	ids := make([]int64, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(ids); err != nil {
		s.serverError(w, "ghi mã hàng", err)
	}
}
