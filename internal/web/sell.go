package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Màn hình bán hàng (specs/002-ban-hang-tai-quay câu chuyện 11; contracts/man-hinh.md "Màn hình bán hàng").
// Một trang /sell; mỗi chứng từ là một mảnh HTML (<section class="doc" …>) do máy chủ dựng, sell.js tải
// vào vùng làm việc. Sửa nháp đi qua các POST /drafts/... đã có: gửi kèm HX-Request thì trả mảnh.

func (s *Server) sellRoutes() {
	s.route("GET /sell", auth.PermSell, s.sellPage)
	s.route("GET /sell/draft/{id}", auth.PermSell, s.sellDraft)
	s.route("GET /sell/sale/{id}", auth.PermSell, s.sellSale)
	s.route("GET /sell/returns/{id}", auth.PermSell, s.sellReturnView)
	s.route("GET /sell/return", auth.PermSell, s.sellReturnNew)
	s.route("POST /sell/return", auth.PermSell, s.sellReturnPreview)
	s.route("GET /sell/open", auth.PermSell, s.sellOpen)
	s.route("GET /sell/pick", auth.PermSell, s.sellPick)
	s.route("GET /sell/waiting", auth.PermSell, s.sellWaiting)
	s.route("GET /sell/browse", auth.PermSell, s.sellBrowse)
	s.route("GET /sell/product/{id}", auth.PermSell, s.sellProduct)
	s.route("POST /drafts/{id}/lines/{line}/product", auth.PermSell, s.draftLineProduct)
	s.route("POST /drafts/{id}/lines/{line}/pieces", auth.PermSell, s.draftLinePieces)
	s.route("POST /drafts/{id}/lines/{line}/unit", auth.PermSell, s.draftLineUnit)
}

// sellPageData là trang /sell: thiết lập in (khung In, chỉ xem).
type sellPageData struct {
	Cfg *settings.SalesConfig
}

func (s *Server) sellPage(w http.ResponseWriter, r *http.Request) {
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	s.render(w, r, http.StatusOK, "sell", "Bán hàng", sellPageData{Cfg: cfg})
}

// sellUnit là một đơn vị chọn được của dòng (cơ bản: ID 0), kèm câu quy đổi để rê chuột (AC 11.16).
type sellUnit struct {
	ID       int64
	Name     string
	Sentence string
}

// sellLine là một dòng nháp để vẽ: dòng, số thứ tự, thuộc tính, các đơn vị, kiểu quy cách, chữ quy cách.
type sellLine struct {
	sales.DraftLine
	N         int
	Attrs     []catalog.Attr
	Units     []sellUnit
	Kind      units.PieceKind
	PieceText []string
	PieceData string // các đoạn (JSON) để khung quy cách mở lại
	Family    bool
}

// sellDraftData là mảnh nháp.
type sellDraftData struct {
	D       *sales.Draft
	Lines   []sellLine
	CanEdit bool
	Error   string
	Notice  string
	Cfg     *settings.SalesConfig
	Day     saleDay
	Ship    shipBox
}

// saleDay là ô Ngày bán (câu chuyện 9 của 003): giá trị, giới hạn của ô type=date; Back: khác hôm nay.
type saleDay struct {
	Value, Min, Max string
	Back            bool
	Label           string // 14/12
}

func newSaleDay(d *sales.Draft, cfg *settings.SalesConfig, now time.Time) saleDay {
	n := now.In(vnZone)
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, vnZone)
	sd := saleDay{Value: today.Format(time.DateOnly), Max: today.Format(time.DateOnly),
		Min: today.AddDate(0, 0, -cfg.BackdateDays).Format(time.DateOnly)}
	if !d.SaleDate.IsZero() && !d.SaleDate.Equal(today) {
		sd.Value, sd.Back, sd.Label = d.SaleDate.Format(time.DateOnly), true, d.SaleDate.Format("02/01")
	}
	return sd
}

// piecesJSON viết các đoạn cho khung quy cách: [{"len":"3,3","count":"8"}, …], số viết dấu phẩy.
func piecesJSON(ps []units.Piece) string {
	out := make([]map[string]string, len(ps))
	for i, p := range ps {
		m := map[string]string{}
		for k, r := range map[string]*big.Rat{"len": p.Length, "wid": p.Width, "hei": p.Height, "count": p.Count} {
			if r != nil {
				s, _ := units.FormatDecimal(r)
				m[k] = strings.Replace(s, ".", ",", 1)
			}
		}
		if p.Label != "" {
			m["label"] = p.Label
		}
		out[i] = m
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func pieceTexts(ps []units.Piece) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Text()
	}
	return out
}

// renderSellDraft vẽ mảnh nháp id (status, lời báo msg lỗi, notice thông tin). Nháp đã thanh toán: mảnh
// hóa đơn. Đã xóa, hết hạn: 410; không có: 404.
func (s *Server) renderSellDraft(w http.ResponseWriter, r *http.Request, status int, id int64, msg, notice string) {
	ctx := r.Context()
	d, err := sales.GetDraft(ctx, s.DB, id)
	if errors.Is(err, sales.ErrDraftGone) || err == nil && d.Expired(s.Now()) {
		s.sellGone(w, r, fmt.Sprintf("Nháp %d không còn (đã xóa hoặc quá hạn giữ nháp).", id))
		return
	}
	if errors.Is(err, sales.ErrDraftNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc nháp", err)
		return
	}
	if d.Status == sales.DraftPaid && d.OrderID != nil {
		if msg != "" { // sửa nháp đã thanh toán (máy khác, hoặc F9 rồi sửa ngay): báo, không im lặng bỏ
			s.renderSellSale(w, r, http.StatusUnprocessableEntity, *d.OrderID,
				"Nháp đã thanh toán thành hóa đơn: phần vừa sửa không lưu. Muốn đổi thì lập phiếu đổi trả.")
			return
		}
		s.renderSellSale(w, r, http.StatusOK, *d.OrderID, "")
		return
	}
	if d.Status == sales.DraftPaid && d.BookingID != nil {
		if msg != "" {
			s.renderSellBooking(w, r, http.StatusUnprocessableEntity, *d.BookingID,
				"Nháp đã lưu thành đơn đặt: phần vừa làm không lưu. Việc tiếp theo của đơn làm ở trang Chờ giao.")
			return
		}
		s.renderSellBooking(w, r, http.StatusOK, *d.BookingID, "")
		return
	}
	cfg, err := settings.Sales(ctx, s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	ids := make([]int64, len(d.Lines))
	for i, l := range d.Lines {
		ids[i] = l.ProductID
	}
	ps, err := catalog.ListProductsByID(ctx, s.DB, ids)
	if err != nil {
		s.serverError(w, "đọc hàng của nháp", err)
		return
	}
	byID := map[int64]*catalog.Product{}
	for _, p := range ps {
		byID[p.ID] = p
	}
	u := currentUser(r)
	data := sellDraftData{D: d, CanEdit: u.ID == d.CreatedBy || auth.Can(u, auth.PermAdmin), Error: msg, Notice: notice, Cfg: cfg,
		Day: newSaleDay(d, cfg, s.Now())}
	data.Ship = newShipBox(d, data.Day, s.Now())
	if err := data.Ship.loadCrew(ctx, s.DB); err != nil {
		s.serverError(w, "đọc xe, người đi giao", err)
		return
	}
	if d.Customer != nil && d.Shipping.Delivers() && data.CanEdit {
		if data.Ship.Addrs, err = delivery.PastAddresses(ctx, s.DB, d.Customer.ID); err != nil {
			s.serverError(w, "đọc địa chỉ cũ", err)
			return
		}
	}
	for i, l := range d.Lines {
		sl := sellLine{DraftLine: l, N: i + 1, Kind: units.PieceKindOf(l.UnitName), PieceText: pieceTexts(l.Pieces), PieceData: piecesJSON(l.Pieces)}
		if p := byID[l.ProductID]; p != nil {
			sl.Attrs, sl.Family = p.Attributes, p.FamilyID != nil
			sl.Units = append(sl.Units, sellUnit{Name: p.BaseUnit})
			for _, pu := range p.Units {
				sl.Units = append(sl.Units, sellUnit{ID: pu.ID, Name: pu.Unit, Sentence: pu.Sentence(p.BaseUnit)})
			}
		}
		data.Lines = append(data.Lines, sl)
	}
	s.renderBlock(w, r, status, "sell", "sell_draft", "", data)
}

// sellGone: chứng từ không còn (410) kèm lời báo, để sell.js đóng tab và báo.
func (s *Server) sellGone(w http.ResponseWriter, r *http.Request, msg string) {
	s.renderBlock(w, r, http.StatusGone, "sell", "sell_gone", "", msg)
}

func (s *Server) sellDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderSellDraft(w, r, http.StatusOK, id, "", "")
}

// sellSaleData là mảnh hóa đơn chỉ xem (AC 11.10).
type sellSaleData struct {
	O      *sales.Order
	Error  string
	Notice string
}

func (s *Server) renderSellSale(w http.ResponseWriter, r *http.Request, status int, id int64, msg string) {
	s.renderSellSaleNote(w, r, status, id, msg, "")
}

// renderSellSaleNote như renderSellSale, kèm lời báo đã làm (vd "Đã lập phiếu thu").
func (s *Server) renderSellSaleNote(w http.ResponseWriter, r *http.Request, status int, id int64, msg, notice string) {
	o, err := sales.Get(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn", err)
		return
	}
	s.renderBlock(w, r, status, "sell", "sell_sale", "", sellSaleData{O: o, Error: msg, Notice: notice})
}

func (s *Server) sellSale(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderSellSale(w, r, http.StatusOK, id, "")
}

func (s *Server) sellReturnView(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ret, err := sales.GetReturn(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc phiếu đổi trả", err)
		return
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "sell_return", "", ret)
}

// sellReturnNew: GET /sell/return?order= mảnh phiếu đổi trả mới (AC 11.11); đơn đã hủy: 422.
func (s *Server) sellReturnNew(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.URL.Query().Get("order"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.renderSellReturnNew(w, r, http.StatusOK, id, false, "")
}

// sellOpen: GET /sell/open?code= tìm hóa đơn, phiếu đổi trả theo mã (AC 11.9): JSON {type, id} hoặc 404.
func (s *Server) sellOpen(w http.ResponseWriter, r *http.Request) {
	kind, id, err := sales.FindDoc(r.Context(), s.DB, r.URL.Query().Get("code"))
	if errors.Is(err, sales.ErrNotFound) {
		http.Error(w, "Không có đơn, phiếu đổi trả mã này", http.StatusNotFound)
		return
	}
	if err != nil {
		s.serverError(w, "tìm mã đơn", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"type": kind, "id": id})
}

// sellWaitingRow là một nháp trong "Nháp chờ" (AC 11.4).
type sellWaitingRow struct {
	*sales.Draft
	Left     string
	Expiring bool
}

// sellWaiting: GET /sell/waiting?open= nháp chưa thanh toán, bỏ các nháp đang mở ở máy này.
func (s *Server) sellWaiting(w http.ResponseWriter, r *http.Request) {
	open := map[int64]bool{}
	for _, p := range strings.Split(r.URL.Query().Get("open"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil {
			open[id] = true
		}
	}
	now := s.Now()
	ds, err := sales.ListDrafts(r.Context(), s.DB, now)
	if err != nil {
		s.serverError(w, "đọc nháp", err)
		return
	}
	var rows []sellWaitingRow
	for _, d := range ds {
		if open[d.ID] {
			continue
		}
		left, expiring := timeLeft(d.ExpiresAt.Sub(now))
		rows = append(rows, sellWaitingRow{Draft: d, Left: left, Expiring: expiring})
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "sell_waiting", "", rows)
}

// sellPickData là danh sách hóa đơn của khung chọn đổi trả (AC 11.12).
type sellPickData struct {
	Q, Range string
	Rows     []sellPickRow
	Days     int // số ngày được trả (thiết lập)
	ByCode   bool
	Error    string
}

type sellPickRow struct {
	sales.DocRow
	Late bool // quá số ngày được trả: chỉ chủ trả được
}

// pickCode: chữ tìm là mã hóa đơn (12, bh12, 000012) thì tìm theo mã, không thì theo hàng.
var pickCode = regexp.MustCompile(`(?i)^\s*(bh)?\d+\s*$`)

// sellPick: GET /sell/pick?q=&range= khung chọn hóa đơn để đổi trả (AC 11.12): q là mã đơn hoặc tên, mã hàng
// (gõ không dấu); range today, 7d (mặc định), 30d, any. Đơn đã hủy vẫn hiện (mờ, không chọn được).
func (s *Server) sellPick(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := sellPickData{Q: strings.TrimSpace(q.Get("q")), Range: q.Get("range")}
	switch d.Range {
	case sales.TimeToday, sales.Time30Days, sales.TimeAny:
	default:
		d.Range = sales.Time7Days
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	d.Days = cfg.ReturnDays
	dq := sales.DocQuery{Kind: sales.KindSale, Time: d.Range, PageSize: 30}
	if pickCode.MatchString(d.Q) {
		dq.Code, d.ByCode = d.Q, true
	} else {
		dq.Item = d.Q
	}
	now := s.Now()
	list, err := sales.SearchDocs(r.Context(), s.DB, dq, now)
	var ie *sales.InputError
	switch {
	case errors.As(err, &ie):
		d.Error = ie.Msg
	case err != nil:
		s.serverError(w, "tìm đơn", err)
		return
	default:
		for _, row := range list.Rows {
			d.Rows = append(d.Rows, sellPickRow{DocRow: row, Late: sales.DaysSince(row.At, now) > cfg.ReturnDays})
		}
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "sell_pick", "", d)
}

// sellBrowsePage: số ô hàng một trang của khung lọc.
const sellBrowsePage = 24

// sellBrowseCat: một nhóm trong cây của khung lọc. Locked: nhóm trên đã tick nên nhóm này đã gồm trong đó.
type sellBrowseCat struct {
	ID      int64
	Name    string // tên riêng (phần cuối đường dẫn)
	Depth   int
	Checked bool
	Locked  bool
}

type sellBrowseData struct {
	Cats    []sellBrowseCat
	Attrs   []catalog.AttributeOption
	AttrSel map[string]bool // "mã:giá trị" đã tick
	Q       string
	Picked  bool // có chọn nhóm: mới bày thuộc tính
	Res     *sales.BrowseResult
	Prev    int // trang trước, 0 = không có
	Next    int // trang sau, 0 = không có
}

// sellBrowse: GET /sell/browse?groups=&attr=&q=&page= khung lọc (AC 11.15): cây nhóm (tick nhóm lớn gồm nhóm
// con), thuộc tính của các nhóm đã chọn, ô lọc chữ, lưới hàng đang bán chia trang. Tham số sai: 422.
func (s *Server) sellBrowse(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bq := sales.BrowseQuery{Text: strings.TrimSpace(q.Get("q")), Page: 1, Size: sellBrowsePage}
	d := sellBrowseData{AttrSel: map[string]bool{}, Q: bq.Text}
	bad := func(msg string) { http.Error(w, msg, http.StatusUnprocessableEntity) }
	sel := map[int64]bool{}
	for _, v := range q["groups"] {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			bad("Nhóm hàng không đúng")
			return
		}
		if !sel[id] {
			sel[id] = true
			bq.CategoryIDs = append(bq.CategoryIDs, id)
		}
	}
	for _, v := range q["attr"] {
		idS, val, ok := strings.Cut(v, ":")
		id, err := strconv.ParseInt(idS, 10, 64)
		if !ok || err != nil || val == "" {
			bad("Thuộc tính không đúng")
			return
		}
		if bq.Attrs == nil {
			bq.Attrs = map[int64][]string{}
		}
		if !d.AttrSel[v] {
			d.AttrSel[v] = true
			bq.Attrs[id] = append(bq.Attrs[id], val)
		}
	}
	if p := q.Get("page"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			bad("Trang không đúng")
			return
		}
		bq.Page = n
	}
	ctx := r.Context()
	opts, err := catalog.CategoryOptions(ctx, s.DB)
	if err != nil {
		s.serverError(w, "đọc nhóm hàng", err)
		return
	}
	var chosen []string // đường dẫn các nhóm đã tick
	for _, o := range opts {
		if sel[o.ID] {
			chosen = append(chosen, o.Name)
		}
	}
	for _, o := range opts {
		parts := strings.Split(o.Name, ">>")
		c := sellBrowseCat{ID: o.ID, Name: parts[len(parts)-1], Depth: len(parts) - 1, Checked: sel[o.ID]}
		for _, p := range chosen {
			if strings.HasPrefix(o.Name, p+">>") {
				c.Checked, c.Locked = true, true
			}
		}
		d.Cats = append(d.Cats, c)
	}
	if len(bq.CategoryIDs) > 0 {
		d.Picked = true
		if d.Attrs, err = catalog.AttributeOptionsIn(ctx, s.DB, bq.CategoryIDs); err != nil {
			s.serverError(w, "đọc thuộc tính", err)
			return
		}
	}
	// Thuộc tính còn tick mà nhóm đang chọn không có (vừa bỏ tick, đổi nhóm): bỏ, không lọc ngầm thứ không bày.
	shown := map[string]bool{}
	for _, a := range d.Attrs {
		for _, v := range a.Values {
			shown[fmt.Sprintf("%d:%s", a.ID, v)] = true
		}
	}
	bq.Attrs = nil
	for k := range d.AttrSel {
		if !shown[k] {
			delete(d.AttrSel, k)
			continue
		}
		idS, val, _ := strings.Cut(k, ":")
		id, _ := strconv.ParseInt(idS, 10, 64)
		if bq.Attrs == nil {
			bq.Attrs = map[int64][]string{}
		}
		bq.Attrs[id] = append(bq.Attrs[id], val)
	}
	if d.Res, err = sales.Browse(ctx, s.DB, bq); err != nil {
		s.serverError(w, "lọc hàng", err)
		return
	}
	if d.Res.Page > 1 {
		d.Prev = d.Res.Page - 1
	}
	if d.Res.Page < d.Res.Pages {
		d.Next = d.Res.Page + 1
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "sell_browse", "", d)
}

// sellProductData là khung chi tiết: hàng, hàng nút mẫu cùng họ, dòng nháp đang xem (nếu có).
type sellProductData struct {
	D       *catalog.Detail
	Rows    []sellAttrRow
	Line    *sellLine
	DraftID int64
	Edit    bool
}

// sellProduct: GET /sell/product/{id}?draft=&line= khung chi tiết hàng, kèm mẫu cùng họ (AC 11.23, 11.24).
// Có draft, line: thêm giá bán, số lượng của dòng; dòng phải thuộc nháp và đang là hàng id.
func (s *Server) sellProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	d, err := catalog.GetDetail(r.Context(), s.DB, id)
	if errors.Is(err, catalog.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc hàng", err)
		return
	}
	data := sellProductData{D: d, Rows: variantRows(d.Product, d.Family)}
	if q := r.URL.Query(); q.Get("draft") != "" {
		did, err1 := strconv.ParseInt(q.Get("draft"), 10, 64)
		lid, err2 := strconv.ParseInt(q.Get("line"), 10, 64)
		if err1 != nil || err2 != nil {
			http.Error(w, "nháp, dòng sai", http.StatusUnprocessableEntity)
			return
		}
		dr, err := sales.GetDraft(r.Context(), s.DB, did)
		if errors.Is(err, sales.ErrDraftNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			s.serverError(w, "đọc nháp", err)
			return
		}
		for i, l := range dr.Lines {
			if l.ID == lid && l.ProductID == id {
				data.Line = &sellLine{DraftLine: l, N: i + 1, PieceText: pieceTexts(l.Pieces)}
			}
		}
		if data.Line == nil {
			http.NotFound(w, r)
			return
		}
		u := currentUser(r)
		data.DraftID, data.Edit = did, u.ID == dr.CreatedBy || auth.Can(u, auth.PermAdmin)
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "sell_product", "", data)
}

// sellAttrRow là một hàng nút giá trị của một thuộc tính trong khung chi tiết (AC 11.23, 11.24).
type sellAttrRow struct {
	Name string
	Opts []sellOpt
}

// sellOpt là một nút giá trị: Target là mẫu sẽ đổi sang; On là giá trị đang dùng; Near là không có mẫu
// khớp đủ các thuộc tính còn lại (viền đứt).
type sellOpt struct {
	Value  string
	Target int64
	On     bool
	Near   bool
}

// variantRows dựng các hàng nút giá trị cho hàng cur trong họ fam (fam theo thứ tự mã). Với mỗi giá trị v
// của thuộc tính a: đích là mẫu đang bán có a = v, giống cur nhiều thuộc tính còn lại nhất, bằng nhau thì
// mẫu đứng trước. Mẫu ngừng bán không là đích (trừ chính cur).
func variantRows(cur *catalog.Product, fam []catalog.FamilyMember) []sellAttrRow {
	if len(fam) == 0 {
		return nil
	}
	val := func(as []catalog.Attr, id int64) (string, bool) {
		for _, a := range as {
			if a.AttributeID == id {
				return a.Value, true
			}
		}
		return "", false
	}
	var rows []sellAttrRow
	for _, a := range cur.Attributes {
		row := sellAttrRow{Name: a.Name}
		idx := map[string]int{}
		add := func(o sellOpt) {
			if i, ok := idx[o.Value]; ok {
				if o.On {
					row.Opts[i] = o
				}
				return
			}
			idx[o.Value] = len(row.Opts)
			row.Opts = append(row.Opts, o)
		}
		best := map[string]int{}
		for _, m := range fam {
			v, ok := val(m.Attributes, a.AttributeID)
			if !ok {
				continue
			}
			if m.ID == cur.ID {
				add(sellOpt{Value: v, Target: cur.ID, On: true})
				continue
			}
			if m.Status != catalog.StatusActive || v == a.Value {
				continue
			}
			same, others := 0, 0
			for _, o := range cur.Attributes {
				if o.AttributeID == a.AttributeID {
					continue
				}
				others++
				if mv, ok := val(m.Attributes, o.AttributeID); ok && mv == o.Value {
					same++
				}
			}
			if i, ok := idx[v]; ok {
				if same > best[v] {
					best[v] = same
					row.Opts[i].Target, row.Opts[i].Near = m.ID, same < others
				}
				continue
			}
			best[v] = same
			add(sellOpt{Value: v, Target: m.ID, Near: same < others})
		}
		if _, ok := idx[a.Value]; !ok {
			add(sellOpt{Value: a.Value, Target: cur.ID, On: true})
		}
		// Giá trị theo thứ tự xuất hiện đầu tiên trong họ (họ theo mã).
		order := map[string]int{}
		for _, m := range fam {
			if v, ok := val(m.Attributes, a.AttributeID); ok {
				if _, seen := order[v]; !seen {
					order[v] = len(order)
				}
			}
		}
		sort.SliceStable(row.Opts, func(i, j int) bool { return order[row.Opts[i].Value] < order[row.Opts[j].Value] })
		rows = append(rows, row)
	}
	return rows
}

// lineChangeNotice là lời báo sau khi đổi đơn vị, đổi mẫu (AC 11.18, 11.24).
func lineChangeNotice(ch sales.LineChange) string {
	var parts []string
	if ch.UnitReset {
		parts = append(parts, "mẫu mới không có đơn vị đang bán: dòng về đơn vị cơ bản, số lượng giữ nguyên, kiểm lại số lượng")
	}
	if ch.Dropped {
		parts = append(parts, "đơn vị mới tính khác kiểu nên đã bỏ quy cách, số lượng giữ nguyên")
	}
	if len(parts) == 0 {
		return ""
	}
	s := strings.Join(parts, "; ")
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// draftChanged trả lời sau một việc sửa nháp kèm lời báo notice (htmx: mảnh; không: về trang nháp).
func (s *Server) draftChanged(w http.ResponseWriter, r *http.Request, id int64, notice string, err error) {
	if err != nil || !isHX(r) {
		s.draftDone(w, r, id, err)
		return
	}
	s.renderSellDraft(w, r, http.StatusOK, id, "", notice)
}

// draftLineUnit: POST /drafts/{id}/lines/{line}/unit, unit = mã đơn vị (0 = cơ bản).
func (s *Server) draftLineUnit(w http.ResponseWriter, r *http.Request) {
	id, line, ok := draftLineForm(w, r)
	if !ok {
		return
	}
	unit, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("unit")), 10, 64)
	if err != nil {
		s.draftFail(w, r, id, &sales.InputError{Msg: "Chưa chọn đơn vị"})
		return
	}
	ch, err := sales.ChangeDraftUnit(r.Context(), s.DB, currentUser(r), s.Now(), id, line, unit)
	s.draftChanged(w, r, id, lineChangeNotice(ch), err)
}

// draftLineProduct: POST /drafts/{id}/lines/{line}/product, product = mã hàng cùng họ.
func (s *Server) draftLineProduct(w http.ResponseWriter, r *http.Request) {
	id, line, ok := draftLineForm(w, r)
	if !ok {
		return
	}
	pid, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("product")), 10, 64)
	if err != nil {
		s.draftFail(w, r, id, &sales.InputError{Msg: "Chưa chọn mẫu"})
		return
	}
	ch, err := sales.ChangeDraftProduct(r.Context(), s.DB, currentUser(r), s.Now(), id, line, pid)
	s.draftChanged(w, r, id, lineChangeNotice(ch), err)
}

// draftLinePieces: POST /drafts/{id}/lines/{line}/pieces. kind, len, wid, hei, count, label lặp theo đoạn
// (ô trống = không có); không đoạn nào = bỏ quy cách.
func (s *Server) draftLinePieces(w http.ResponseWriter, r *http.Request) {
	id, line, ok := draftLineForm(w, r)
	if !ok {
		return
	}
	f := r.PostForm
	var ps []units.Piece
	var errs []error
	for i, k := range f["kind"] {
		p := units.Piece{Kind: units.PieceKind(k), Label: at(f["label"], i)}
		for _, c := range []struct {
			name, label string
			dst         **big.Rat
		}{{"len", "Dài", &p.Length}, {"wid", "Rộng", &p.Width}, {"hei", "Cao", &p.Height}, {"count", "Số", &p.Count}} {
			v, err := parseQty(at(f[c.name], i))
			if err != nil {
				errs = append(errs, fmt.Errorf("Đoạn %d, %s: %w", i+1, c.label, err))
			}
			*c.dst = v
		}
		ps = append(ps, p)
	}
	if err := errors.Join(errs...); err != nil {
		s.draftFail(w, r, id, &sales.InputError{Msg: err.Error()})
		return
	}
	s.draftChanged(w, r, id, "", sales.SetDraftPieces(r.Context(), s.DB, currentUser(r), s.Now(), id, line, ps))
}

// draftLineForm đọc {id}, {line} và biểu mẫu.
func draftLineForm(w http.ResponseWriter, r *http.Request) (id, line int64, ok bool) {
	if id, ok = formFor(w, r); !ok {
		return 0, 0, false
	}
	line, ok = pathID(w, r, "line")
	return id, line, ok
}
