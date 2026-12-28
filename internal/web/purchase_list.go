package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/money"
	"thuantien/internal/purchasing"
)

// Trang Phiếu nhập (danh sách), xem một phiếu, hủy (specs/006-nhap-hang câu chuyện 4; giao-dien.md mục nhập hàng 3).

type pnListData struct {
	Suppliers  []purchasing.Supplier
	SupplierID int64
	Status     string
	Q          string
	Rows       []purchasing.PurchaseRow
	XLSX       string // nút "Xuất Excel" (010 câu chuyện 6)
}

func (s *Server) purchaseList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := pnListData{Status: q.Get("status"), Q: strings.TrimSpace(q.Get("q"))}
	d.SupplierID, _ = strconv.ParseInt(q.Get("supplier"), 10, 64)
	if d.Status != "owe" && d.Status != "paid" {
		d.Status = ""
	}
	ctx := r.Context()
	rows, err := purchasing.ListPurchases(ctx, s.DB, purchasing.PurchaseQuery{SupplierID: d.SupplierID, Status: d.Status, Q: d.Q})
	if err != nil {
		s.serverError(w, "đọc phiếu nhập", err)
		return
	}
	if wantXLSX(r) {
		s.exportPurchases(w, r, rows, d)
		return
	}
	d.Rows, d.XLSX = rows, xlsxHref(r)
	if r.Header.Get("HX-Request") != "" {
		s.renderBlock(w, r, http.StatusOK, "purchase_list", "pnl_rows", "", d)
		return
	}
	list, err := purchasing.ListSuppliers(ctx, s.DB)
	if err != nil {
		s.serverError(w, "đọc nhà cung cấp", err)
		return
	}
	d.Suppliers = list.Suppliers
	s.render(w, r, http.StatusOK, "purchase_list", "Phiếu nhập", d)
}

type pnvLine struct {
	L        purchasing.Line
	Qty      string
	Kg       string
	UnitCost string // trống khi không xem được giá vốn
}

type pnViewData struct {
	P       *purchasing.Purchase
	Lines   []pnvLine
	Payouts []purchasing.PayoutRow
	CanCost bool
	PaidBy  string // "PC000001, PC000002": có phiếu chi thì không hủy được
	Reason  string
	Error   string
}

func (s *Server) purchaseView(w http.ResponseWriter, r *http.Request) {
	s.renderPurchaseView(w, r, http.StatusOK, "", "")
}

func (s *Server) renderPurchaseView(w http.ResponseWriter, r *http.Request, status int, reason, msg string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	p, err := purchasing.GetPurchase(ctx, s.DB, id)
	if errors.Is(err, purchasing.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc phiếu nhập", err)
		return
	}
	d := pnViewData{P: p, CanCost: auth.Can(currentUser(r), auth.PermViewCost), Reason: reason, Error: msg}
	for _, l := range p.Lines {
		v := pnvLine{L: l, Qty: pnShow(l.Qty)}
		if l.Kg != nil {
			v.Kg = pnShow(l.Kg)
		}
		if d.CanCost && l.UnitCost != nil {
			v.UnitCost = money.Format(money.Round(l.UnitCost))
		}
		d.Lines = append(d.Lines, v)
	}
	if d.Payouts, err = purchasing.PurchasePayouts(ctx, s.DB, id); err != nil {
		s.serverError(w, "đọc phiếu chi", err)
		return
	}
	paid, err := purchasing.PaidBy(ctx, s.DB, id)
	if err != nil {
		s.serverError(w, "đọc phiếu chi", err)
		return
	}
	d.PaidBy = strings.Join(paid, ", ")
	s.render(w, r, status, "purchase_view", p.Code, d)
}

func (s *Server) purchaseCancel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	reason := r.PostForm.Get("reason")
	_, err = purchasing.CancelPurchase(r.Context(), s.DB, currentUser(r), s.Now(), id, reason)
	var ie *purchasing.InputError
	switch {
	case errors.Is(err, purchasing.ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &ie):
		s.renderPurchaseView(w, r, http.StatusUnprocessableEntity, reason, ie.Msg)
		return
	case err != nil:
		s.serverError(w, "hủy phiếu nhập", err)
		return
	}
	http.Redirect(w, r, "/purchases/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}
