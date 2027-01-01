package web

import (
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/money"
	"thuantien/internal/stockcount"
)

// Trang Kiểm kho (specs/006-nhap-hang câu chuyện 5; giao-dien.md mục nhập hàng 5) [KH-04]. Mỗi lần đổi ô của một
// dòng: counts.js gửi dòng tới POST /counts/{id}/lines/{lid}, thay dòng bằng mảnh máy chủ vẽ.

func (s *Server) countRoutes() {
	s.routeAny("GET /counts", []auth.Perm{auth.PermCount, auth.PermApproveCount}, s.countList)
	s.route("POST /counts", auth.PermCount, s.countStart)
	s.routeAny("GET /counts/{id}", []auth.Perm{auth.PermCount, auth.PermApproveCount}, s.countView)
	s.route("POST /counts/{id}/lines", auth.PermCount, s.countAdd)
	s.route("POST /counts/{id}/lines/{lid}", auth.PermCount, s.countLine)
	s.route("POST /counts/{id}/send", auth.PermCount, s.countStep)
	s.route("POST /counts/{id}/back", auth.PermApproveCount, s.countStep)
	s.route("POST /counts/{id}/approve", auth.PermApproveCount, s.countStep)
	s.route("POST /counts/{id}/drop", auth.PermCount, s.countStep)
}

type kkListData struct {
	Counts []stockcount.Summary
	Groups []stockcount.Group
	Error  string
}

func (s *Server) countList(w http.ResponseWriter, r *http.Request) {
	s.renderCountList(w, r, http.StatusOK, "")
}

func (s *Server) renderCountList(w http.ResponseWriter, r *http.Request, status int, msg string) {
	d := kkListData{Error: msg}
	var err error
	if d.Counts, err = stockcount.List(r.Context(), s.DB); err != nil {
		s.serverError(w, "đọc phiếu kiểm", err)
		return
	}
	if d.Groups, err = stockcount.Groups(r.Context(), s.DB); err != nil {
		s.serverError(w, "đọc nhóm hàng", err)
		return
	}
	if wantXLSX(r) {
		s.exportCounts(w, r, d.Counts)
		return
	}
	s.render(w, r, status, "counts", "Kiểm kho", d)
}

func (s *Server) countStart(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil {
		http.Error(w, "biểu mẫu hỏng", http.StatusBadRequest)
		return
	}
	var in stockcount.StartInput
	in.CategoryID, _ = strconv.ParseInt(r.PostForm.Get("category"), 10, 64)
	for _, v := range r.PostForm["product"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.ProductIDs = append(in.ProductIDs, id)
		}
	}
	c, err := stockcount.Start(r.Context(), s.DB, currentUser(r), s.Now(), in)
	var ie *stockcount.InputError
	switch {
	case errors.As(err, &ie):
		s.renderCountList(w, r, http.StatusUnprocessableEntity, ie.Msg)
	case err != nil:
		s.serverError(w, "mở phiếu kiểm", err)
	default:
		http.Redirect(w, r, "/counts/"+strconv.FormatInt(c.ID, 10), http.StatusSeeOther)
	}
}

// kkRow là một dòng phiếu đã chuẩn bị để vẽ.
type kkRow struct {
	CountID  int64
	L        stockcount.Line
	Edit     bool
	Pending  bool   // số vừa gõ lệch tồn máy, chưa có lý do: chưa lưu
	Err      string // lỗi của lần gõ vừa rồi
	Qty      string // ô số đếm
	Unit     string // "", "kg" hoặc mã đơn vị đang chọn
	Est      bool
	Reason   string
	System   string
	Live     bool
	Diff     string
	DiffSign int
	Val      string // lệch thành tiền; trống khi không xem được giá vốn hoặc không lệch
	ValRaw   int64
	BaseHint string // "= 10 cây" khi đếm bằng đơn vị khác
	KgOK     bool
	CanCost  bool
	Reasons  []string
}

type kkViewData struct {
	C        *stockcount.Count
	Rows     []kkRow
	CanCost  bool
	CanOwner bool
	Diffs    int
	Total    string
	Error    string
}

func (s *Server) countView(w http.ResponseWriter, r *http.Request) {
	s.renderCount(w, r, http.StatusOK, "")
}

func pathNum(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id
}

func (s *Server) renderCount(w http.ResponseWriter, r *http.Request, status int, msg string) {
	c, err := stockcount.Get(r.Context(), s.DB, pathNum(r, "id"))
	if errors.Is(err, stockcount.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc phiếu kiểm", err)
		return
	}
	u := currentUser(r)
	d := kkViewData{C: c, CanCost: auth.Can(u, auth.PermViewCost), CanOwner: auth.Can(u, auth.PermApproveCount), Error: msg}
	var total int64
	for _, l := range c.Lines {
		row := kkSaved(c, l, d.CanCost)
		if row.DiffSign != 0 {
			d.Diffs++
			total += row.ValRaw
		}
		d.Rows = append(d.Rows, row)
	}
	if d.CanCost {
		d.Total = money.Format(total)
	}
	s.render(w, r, status, "count", c.Code, d)
}

// kkSaved dựng dòng theo số đã lưu.
func kkSaved(c *stockcount.Count, l stockcount.Line, canCost bool) kkRow {
	row := kkRow{CountID: c.ID, L: l, Edit: c.Status == stockcount.StatusOpen, Est: l.Estimate, Reason: l.Reason,
		Live: l.Live, KgOK: l.WeightKg != nil && l.WeightKg.Sign() > 0, CanCost: canCost, Reasons: stockcount.Reasons}
	if l.Qty != nil {
		row.Qty = pnIn(l.Qty)
		switch {
		case l.ByKg:
			row.Unit = "kg"
		case l.UnitID != 0:
			row.Unit = strconv.FormatInt(l.UnitID, 10)
		}
	}
	row.fill(l.BaseQty, l.SystemQty, l.Diff, canCost)
	return row
}

// fill điền tồn máy, lệch, lệch thành tiền, dòng quy đổi.
func (row *kkRow) fill(base, system, diff *big.Rat, canCost bool) {
	row.System = pnShow(system)
	if diff == nil {
		return
	}
	row.DiffSign = diff.Sign()
	if row.DiffSign != 0 {
		row.Diff = pnShow(diff)
		if row.DiffSign > 0 {
			row.Diff = "+" + row.Diff
		}
		if canCost && row.L.Avg != nil {
			row.ValRaw = money.Round(new(big.Rat).Mul(diff, row.L.Avg))
			row.Val = money.Format(row.ValRaw)
		}
	}
	if row.Unit != "" && base != nil {
		row.BaseHint = "= " + pnShow(base) + " " + row.L.BaseUnit
	}
}

func (s *Server) countLine(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, lid := pathNum(r, "id"), pathNum(r, "lid")
	if r.ParseForm() != nil {
		http.Error(w, "biểu mẫu hỏng", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	row := kkRow{CountID: id, Edit: true, Qty: strings.TrimSpace(f.Get("qty")), Unit: f.Get("unit"), Est: f.Get("est") != "",
		Reason: f.Get("reason"), Reasons: stockcount.Reasons}
	in := stockcount.LineInput{Estimate: row.Est, Reason: row.Reason, ByKg: row.Unit == "kg"}
	if !in.ByKg {
		in.UnitID, _ = strconv.ParseInt(row.Unit, 10, 64)
	}
	q, perr := parseQty(row.Qty)
	in.Qty = q
	var err error
	switch {
	case perr != nil:
		err = &stockcount.InputError{Msg: "Số đếm không đọc được"}
	default:
		err = stockcount.SetLine(ctx, s.DB, currentUser(r), id, lid, in)
	}
	var ie *stockcount.InputError
	if errors.Is(err, stockcount.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil && !errors.As(err, &ie) {
		s.serverError(w, "ghi số đếm", err)
		return
	}
	c, gerr := stockcount.Get(ctx, s.DB, id)
	if gerr != nil {
		s.serverError(w, "đọc phiếu kiểm", gerr)
		return
	}
	var line *stockcount.Line
	for i := range c.Lines {
		if c.Lines[i].ID == lid {
			line = &c.Lines[i]
		}
	}
	if line == nil {
		http.NotFound(w, r)
		return
	}
	canCost := auth.Can(currentUser(r), auth.PermViewCost)
	if err == nil {
		row = kkSaved(c, *line, canCost)
		s.renderBlock(w, r, http.StatusOK, "count", "kk_row", "", row)
		return
	}
	// Lỗi: giữ số vừa gõ. Lệch chưa có lý do là bước bình thường (chờ chọn lý do), không phải lỗi.
	row.CanCost = canCost
	row.L, row.Live, row.KgOK, row.Edit = *line, true, line.WeightKg != nil && line.WeightKg.Sign() > 0, c.Status == stockcount.StatusOpen
	status := http.StatusUnprocessableEntity
	if in.Qty != nil && row.Edit {
		if pv, perr := stockcount.Preview(ctx, s.DB, id, lid, in); perr == nil {
			row.Live = line.Qty == nil
			row.fill(pv.BaseQty, pv.SystemQty, pv.Diff, canCost)
			if pv.Diff.Sign() != 0 && strings.TrimSpace(in.Reason) == "" {
				row.Pending, status = true, http.StatusOK
			}
		}
	}
	if row.System == "" {
		row.System = pnShow(line.SystemQty)
	}
	row.Err = ie.Msg
	if row.Pending {
		row.Err = "Lệch tồn máy: chọn lý do"
	}
	s.renderBlock(w, r, status, "count", "kk_row", "", row)
}

func (s *Server) countAdd(w http.ResponseWriter, r *http.Request) {
	id := pathNum(r, "id")
	if r.ParseForm() != nil {
		http.Error(w, "biểu mẫu hỏng", http.StatusBadRequest)
		return
	}
	var ids []int64
	for _, v := range r.PostForm["product"] {
		if pid, err := strconv.ParseInt(v, 10, 64); err == nil {
			ids = append(ids, pid)
		}
	}
	s.countDone(w, r, stockcount.AddLines(r.Context(), s.DB, currentUser(r), id, ids), "/counts/"+strconv.FormatInt(id, 10))
}

// countStep: Gửi chủ duyệt, Trả lại người kiểm, Duyệt, Bỏ phiếu.
func (s *Server) countStep(w http.ResponseWriter, r *http.Request) {
	ctx, u, id := r.Context(), currentUser(r), pathNum(r, "id")
	back := "/counts/" + strconv.FormatInt(id, 10)
	var err error
	switch r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] {
	case "send":
		err = stockcount.Send(ctx, s.DB, u, s.Now(), id)
	case "back":
		err = stockcount.Back(ctx, s.DB, u, id)
	case "approve":
		err = stockcount.Approve(ctx, s.DB, u, s.Now(), id)
	case "drop":
		err, back = stockcount.Drop(ctx, s.DB, u, id), "/counts"
	}
	s.countDone(w, r, err, back)
}

func (s *Server) countDone(w http.ResponseWriter, r *http.Request, err error, to string) {
	var ie *stockcount.InputError
	var fe *auth.ForbiddenError
	switch {
	case err == nil:
		http.Redirect(w, r, to, http.StatusSeeOther)
	case errors.Is(err, stockcount.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie):
		s.renderCount(w, r, http.StatusUnprocessableEntity, ie.Msg)
	default:
		s.serverError(w, "kiểm kho", err)
	}
}
