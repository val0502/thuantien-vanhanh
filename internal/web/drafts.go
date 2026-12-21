package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Câu chuyện 10: trang tạm đơn nháp, phiếu tạm tính, thanh toán (contracts/man-hinh.md các địa chỉ
// /drafts…). Biểu mẫu trơn, không cần JavaScript; mở từ trang chính (anh Dũng chọn 19/12/2026, menu làm ở
// đợt giao diện). Quyền người lập hoặc chủ kiểm trong gói sales.

func (s *Server) draftRoutes() {
	s.route("GET /drafts", auth.PermSell, s.draftList)
	s.route("POST /drafts", auth.PermSell, s.draftNew)
	s.route("GET /drafts/{id}", auth.PermSell, s.draftEdit)
	s.route("POST /drafts/{id}", auth.PermSell, s.draftUpdateOrder)
	s.route("POST /drafts/{id}/lines", auth.PermSell, s.draftAddLine)
	s.route("POST /drafts/{id}/lines/{line}", auth.PermSell, s.draftUpdateLine)
	s.route("POST /drafts/{id}/lines/{line}/delete", auth.PermSell, s.draftRemoveLine)
	s.route("GET /drafts/{id}/print", auth.PermSell, s.draftPrint)
	s.route("POST /drafts/{id}/pay", auth.PermSell, s.draftPay)
	s.route("POST /drafts/{id}/delete", auth.PermSell, s.draftDelete)
}

// defaultChargeName là tên mặc định của khoản thu khác mới (docs/tai-lieu-chot/mau-in.md: xe của cửa hàng
// là xe nội bộ, không ghi chữ thu tiền chở hàng).
const defaultChargeName = "Phụ xe"

func (s *Server) draftList(w http.ResponseWriter, r *http.Request) {
	now := time.Now() // một đồng hồ cho cả lọc hết hạn và "còn N giờ"
	ds, err := sales.ListDrafts(r.Context(), s.DB, now)
	if err != nil {
		s.serverError(w, "đọc danh sách nháp", err)
		return
	}
	rows := make([]draftListRow, len(ds))
	for i, d := range ds {
		rows[i] = draftListRow{Draft: d}
		rows[i].Left, rows[i].Expiring = timeLeft(d.ExpiresAt.Sub(now))
	}
	s.render(w, r, http.StatusOK, "draft_list", "Đơn nháp", rows)
}

// draftListRow là một nháp trong danh sách, kèm thời gian còn lại tới hạn (FR-074, tiêu chí 10.12).
type draftListRow struct {
	*sales.Draft
	Left     string // "còn 3 ngày", "còn 5 giờ"
	Expiring bool   // còn dưới 1 ngày: tô màu nhắc
}

// timeLeft viết thời gian còn lại: từ 1 ngày trở lên tính ngày (làm tròn xuống), dưới 1 ngày tính giờ
// (làm tròn lên, ít nhất 1 giờ).
func timeLeft(d time.Duration) (string, bool) {
	if d >= 24*time.Hour {
		return fmt.Sprintf("còn %d ngày", int(d/(24*time.Hour))), false
	}
	h := int((d + time.Hour - 1) / time.Hour)
	if h < 1 {
		h = 1
	}
	return fmt.Sprintf("còn %d giờ", h), true
}

func (s *Server) draftNew(w http.ResponseWriter, r *http.Request) {
	d, err := sales.NewDraft(r.Context(), s.DB, currentUser(r), time.Now())
	if err != nil {
		s.draftFail(w, r, 0, err)
		return
	}
	if isHX(r) {
		s.renderSellDraft(w, r, http.StatusOK, d.ID, "", "")
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/drafts/%d", d.ID), http.StatusSeeOther)
}

// draftEditData là trang soạn nháp: nháp, kết quả tìm hàng để thêm, lời báo, có được sửa không.
type draftEditData struct {
	D       *sales.Draft
	Q       string
	Hits    []sales.SaleProduct
	Error   string
	CanEdit bool
}

func (s *Server) draftEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	s.renderDraft(w, r, http.StatusOK, id, "")
}

// renderDraft vẽ trang soạn nháp id kèm lời báo msg. Nháp đã thanh toán: chuyển tới hóa đơn. Gọi từ
// htmx (màn hình bán hàng): mảnh nháp.
func (s *Server) renderDraft(w http.ResponseWriter, r *http.Request, status int, id int64, msg string) {
	if isHX(r) {
		s.renderSellDraft(w, r, status, id, msg, "")
		return
	}
	d, err := sales.GetDraft(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrDraftNotFound) || err == nil && d.Expired(time.Now()) { // hết hạn: như đã xóa (FR-075)
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc nháp", err)
		return
	}
	if d.Status == sales.DraftPaid {
		http.Redirect(w, r, fmt.Sprintf("/sales/%d", *d.OrderID), http.StatusSeeOther)
		return
	}
	u := currentUser(r)
	data := draftEditData{D: d, Error: msg, CanEdit: u.ID == d.CreatedBy || auth.Can(u, auth.PermAdmin)}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" && r.Method == http.MethodGet {
		data.Q = q
		if data.Hits, err = sales.SearchProducts(r.Context(), s.DB, q); err != nil {
			s.serverError(w, "tìm hàng để bán", err)
			return
		}
	}
	s.render(w, r, status, "draft_edit", fmt.Sprintf("Nháp #%d", d.ID), data)
}

// draftFail trả lời lỗi của một việc trên nháp id: không có nháp 404; không quyền 403; dữ liệu sai, dưới
// giá sàn 422 kèm trang nháp và lời báo; còn lại lỗi máy chủ.
func (s *Server) draftFail(w http.ResponseWriter, r *http.Request, id int64, err error) {
	var fe *auth.ForbiddenError
	var ie *sales.InputError
	var bf *sales.BelowFloorError
	switch {
	case isHX(r) && errors.Is(err, sales.ErrDraftGone):
		s.sellGone(w, r, fmt.Sprintf("Nháp %d không còn (đã xóa hoặc quá hạn giữ nháp).", id))
	case errors.Is(err, sales.ErrDraftNotFound), errors.Is(err, sales.ErrDraftLineNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie), errors.As(err, &bf):
		s.renderDraft(w, r, http.StatusUnprocessableEntity, id, err.Error())
	default:
		s.serverError(w, "sửa nháp", err)
	}
}

// draftDone: việc trên nháp xong (hoặc hỏng) thì về trang nháp.
func (s *Server) draftDone(w http.ResponseWriter, r *http.Request, id int64, err error) {
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	if isHX(r) {
		s.renderSellDraft(w, r, http.StatusOK, id, "", "")
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/drafts/%d", id), http.StatusSeeOther)
}

func (s *Server) draftAddLine(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	pid, err1 := strconv.ParseInt(r.PostForm.Get("product"), 10, 64)
	unit, err2 := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("unit")), 10, 64)
	if err1 != nil || err2 != nil {
		s.renderDraft(w, r, http.StatusUnprocessableEntity, id, "Chưa chọn hàng, đơn vị")
		return
	}
	qty, err := parseQty(r.PostForm.Get("qty"))
	if err != nil {
		s.renderDraft(w, r, http.StatusUnprocessableEntity, id, "Số lượng: "+err.Error())
		return
	}
	_, err = sales.AddDraftLine(r.Context(), s.DB, currentUser(r), time.Now(), id, sales.DraftLineAdd{ProductID: pid, UnitID: unit, Qty: qty})
	s.draftDone(w, r, id, err)
}

func (s *Server) draftUpdateLine(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	line, ok := pathID(w, r, "line")
	if !ok {
		return
	}
	f := r.PostForm
	var e sales.DraftLineEdit
	var errs []error
	collect := func(label string, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", label, err))
		}
	}
	var err error
	e.Qty, err = parseQty(f.Get("qty"))
	collect("Số lượng", err)
	e.Price, err = parseMoney(f.Get("price"))
	collect("Giá bán", err)
	e.Disc, err = parseMoney(f.Get("disc"))
	collect("Giảm", err)
	e.DiscPct, err = parsePct(f.Get("disc_pct"))
	collect("Giảm %", err)
	e.Note = f.Get("line_note")
	if err := errors.Join(errs...); err != nil {
		s.renderDraft(w, r, http.StatusUnprocessableEntity, id, err.Error())
		return
	}
	s.draftDone(w, r, id, sales.UpdateDraftLine(r.Context(), s.DB, currentUser(r), time.Now(), id, line, e))
}

func (s *Server) draftRemoveLine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	line, ok := pathID(w, r, "line")
	if !ok {
		return
	}
	s.draftDone(w, r, id, sales.RemoveDraftLine(r.Context(), s.DB, currentUser(r), time.Now(), id, line))
}

func (s *Server) draftUpdateOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	f := r.PostForm
	var e sales.DraftOrderEdit
	var errs []error
	var err error
	if e.OrderDisc, err = parseMoney(f.Get("order_disc")); err != nil {
		errs = append(errs, fmt.Errorf("Giảm đơn: %w", err))
	}
	if e.OrderDiscPct, err = parsePct(f.Get("order_disc_pct")); err != nil {
		errs = append(errs, fmt.Errorf("Giảm đơn %%: %w", err))
	}
	names, amounts := f["charge_name"], f["charge_amount"]
	for i := 0; i < max(len(names), len(amounts)); i++ {
		name, amt := strings.TrimSpace(at(names, i)), at(amounts, i)
		if strings.TrimSpace(amt) == "" && (name == "" || name == defaultChargeName) {
			continue // dòng thu khác để trống, hoặc ô "Phụ xe" điền sẵn chưa nhập tiền
		}
		if name == "" {
			name = defaultChargeName // có tiền mà không tên: tên mặc định (mau-in.md)
		}
		v, err := parseMoney(amt)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("Thu khác %q: %w", name, err))
		case v == nil:
			errs = append(errs, fmt.Errorf("Thu khác %q chưa có số tiền", name))
		default:
			e.Charges = append(e.Charges, sales.ChargeInput{Name: name, Amount: *v})
		}
	}
	e.Note = f.Get("note")
	if err := errors.Join(errs...); err != nil {
		s.renderDraft(w, r, http.StatusUnprocessableEntity, id, err.Error())
		return
	}
	s.draftDone(w, r, id, sales.UpdateDraftOrder(r.Context(), s.DB, currentUser(r), time.Now(), id, e))
}

func at(v []string, i int) string {
	if i < len(v) {
		return v[i]
	}
	return ""
}

// draftPay: POST /drafts/{id}/pay thanh toán (tiêu chí 10.6–10.8, 4.1–4.4). Được, hoặc nháp đã thanh
// toán: 303 tới /sales/{id}.
func (s *Server) draftPay(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	var p sales.Payment
	cash, err1 := parseMoney(r.PostForm.Get("cash"))
	transfer, err2 := parseMoney(r.PostForm.Get("transfer"))
	if err1 != nil || err2 != nil {
		s.renderDraft(w, r, http.StatusUnprocessableEntity, id, errors.Join(err1, err2).Error())
		return
	}
	if cash != nil {
		p.Cash = *cash
	}
	if transfer != nil {
		p.Transfer = *transfer
	}
	o, err := sales.Pay(r.Context(), s.DB, currentUser(r), time.Now(), id, p)
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	if isHX(r) {
		s.renderSellSale(w, r, http.StatusOK, o.ID, "")
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/sales/%d", o.ID), http.StatusSeeOther)
}

func (s *Server) draftDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := sales.DeleteDraft(r.Context(), s.DB, currentUser(r), time.Now(), id); err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	http.Redirect(w, r, "/drafts", http.StatusSeeOther)
}

// draftPrintData là phiếu tạm tính (contracts/phieu-in.md).
type draftPrintData struct {
	D         *sales.Draft
	Cfg       *settings.SalesConfig
	PrintedAt time.Time
	Lines     []printLine
	Totals    printTotals
}

// draftPrint: GET /drafts/{id}/print phiếu tạm tính (tiêu chí 10.3; FR-072): không menu, tự mở hộp thoại in.
func (s *Server) draftPrint(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	d, err := sales.GetDraft(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrDraftNotFound) || err == nil && d.Expired(time.Now()) { // hết hạn: như đã xóa (FR-075)
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc nháp", err)
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	data := draftPrintData{D: d, Cfg: cfg, PrintedAt: time.Now(), Totals: printTotals{Goods: d.Totals.GoodsTotal,
		Disc: d.Totals.DiscountAmount, Charges: d.Charges, Rounding: d.Totals.RoundingAdj, Due: d.Totals.AmountDue}}
	for _, l := range d.Lines {
		data.Lines = append(data.Lines, newPrintLine(l.ProductCode, l.ProductName, l.UnitName, l.Note, l.Qty, l.ListPrice, l.UnitPrice, l.Amount))
	}
	s.renderBlock(w, r, http.StatusOK, "print_draft", "print", "Phiếu tạm tính", data)
}

// pathID đọc mã số {name} trên đường dẫn; sai thì 404.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

// formFor đọc {id} và biểu mẫu.
func formFor(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return 0, false
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}
