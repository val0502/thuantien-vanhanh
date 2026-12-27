package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/inventory"
	"thuantien/internal/money"
	"thuantien/internal/purchasing"
)

// Trang Phiếu nhập mới (specs/006-nhap-hang câu chuyện 1, giao-dien.md mục nhập hàng 2). Biểu mẫu không giữ trạng thái
// ở máy chủ: purchase.js gửi cả biểu mẫu (POST /purchases/preview) mỗi lần đổi ô, máy chủ tính bằng
// purchasing.Preview (cùng luật như lúc lưu) rồi vẽ lại. Lưu: POST /purchases.

func (s *Server) purchaseRoutes() {
	s.route("GET /purchases/new", auth.PermPurchase, s.purchaseNew)
	s.route("POST /purchases/preview", auth.PermPurchase, s.purchasePreview)
	s.route("POST /purchases", auth.PermPurchase, s.purchaseCreate)
	s.route("POST /purchases/{id}/weights", auth.PermPurchase, s.purchaseWeight)
	s.route("POST /suppliers", auth.PermPurchase, s.supplierCreate)
	s.countRoutes()
	s.routeAny("GET /purchases", []auth.Perm{auth.PermPurchase, auth.PermCancelPurchase}, s.purchaseList)
	s.routeAny("GET /purchases/{id}", []auth.Perm{auth.PermPurchase, auth.PermCancelPurchase}, s.purchaseView)
	s.route("POST /purchases/{id}/cancel", auth.PermCancelPurchase, s.purchaseCancel)
}

type pnUnit struct {
	ID       int64
	Name     string
	Selected bool
}

// pnLineView là một dòng như đã gõ kèm số máy tính.
type pnLineView struct {
	Index                      int
	ProductID                  int64
	Code, Name, Base           string
	Units                      []pnUnit
	UnitID                     int64
	QtyText, KgText, AmountTxt string
	KgSet                      bool
	L                          *purchasing.Line
	BaseQty                    string // "= 2 cây" khi đơn vị khác đơn vị cơ bản
	KgHint, KgHintClass        string
	Stock                      string // tồn hiện tại
	Avg, NewAvg                string // chỉ khi xem được giá vốn
	UnitCost                   string
	Err                        string
}

type pnView struct {
	Suppliers     []purchasing.Supplier
	SupplierID    int64
	Date          string
	Invoice, Note string
	Mode          string
	PerKgText     string
	TotalText     string
	PayNowText    string
	PayMethod     string
	FreightPaid   bool
	FreightMethod string
	FreightPayee  string
	// PayAccount, FreightAccount: tài khoản chi trả ngay, tiền xe đã chọn (009 câu chuyện 1.8).
	PayAccount, FreightAccount *int64
	Lines                      []pnLineView
	P             *purchasing.Purchase
	TotalKg       string
	OneKg         string // tiền xe một kg khi Tổng tiền
	Owe           int64
	CanCost       bool
	Error         string
	Saved         *purchasing.Purchase
	Hints         []pnHint
}

type pnHint struct {
	H      purchasing.WeightHint
	KgText string
}

// pnForm đọc biểu mẫu: in để tính, v để vẽ lại; errs là lỗi đọc số theo dòng (chỉ số dòng → lời báo), head là lỗi
// đọc số của phần đầu phiếu.
func pnForm(r *http.Request, now time.Time) (purchasing.Input, *pnView, map[int]string, string) {
	f := r.PostForm
	v := &pnView{Mode: f.Get("freight_mode"), PerKgText: f.Get("freight_per_kg"), TotalText: f.Get("freight_total"),
		Invoice: f.Get("invoice"), Note: f.Get("note"), PayNowText: f.Get("pay_now"), PayMethod: f.Get("pay_method"),
		FreightPaid: f.Get("freight_paid") != "", FreightMethod: f.Get("freight_method"), FreightPayee: f.Get("freight_payee"),
		Date: f.Get("received_on"), PayAccount: formAcct(f, "pay_account"), FreightAccount: formAcct(f, "freight_account")}
	if v.Mode != purchasing.FreightTotal {
		v.Mode = purchasing.FreightKg
	}
	if v.PayMethod != purchasing.MethodTransfer {
		v.PayMethod = purchasing.MethodCash
	}
	if v.FreightMethod != purchasing.MethodTransfer {
		v.FreightMethod = purchasing.MethodCash
	}
	in := purchasing.Input{FreightMode: v.Mode, SupplierInvoice: v.Invoice, Note: v.Note, PayMethod: v.PayMethod,
		FreightPaid: v.FreightPaid, FreightPayee: v.FreightPayee, FreightMethod: v.FreightMethod,
		PayAccountID: v.PayAccount, FreightAccountID: v.FreightAccount}
	v.SupplierID, _ = strconv.ParseInt(f.Get("supplier"), 10, 64)
	in.SupplierID = v.SupplierID
	if v.Date == "" {
		v.Date = now.In(vnZone).Format("2006-01-02")
	}
	var head string
	if d, err := time.ParseInLocation("2006-01-02", v.Date, vnZone); err == nil {
		in.ReceivedOn = d
	} else {
		head = "Ngày nhập sai, chọn lại ngày"
	}
	money := func(s, what string) int64 {
		m, err := parseMoney(s)
		if err != nil && head == "" {
			head = what + ": " + err.Error()
		}
		if m == nil {
			return 0
		}
		return *m
	}
	if v.Mode == purchasing.FreightKg {
		in.FreightPerKg = money(v.PerKgText, "Giá một kg")
	} else {
		in.FreightTotal = money(v.TotalText, "Tổng tiền xe")
	}
	in.PayNow = money(v.PayNowText, "Trả ngay")
	errs := map[int]string{}
	at := func(k string, i int) string {
		if i < len(f[k]) {
			return f[k][i]
		}
		return ""
	}
	for i, ps := range f["product"] {
		pid, _ := strconv.ParseInt(ps, 10, 64)
		uid, _ := strconv.ParseInt(at("unit", i), 10, 64)
		lv := pnLineView{Index: i, ProductID: pid, UnitID: uid, QtyText: at("qty", i), KgText: at("kg", i), AmountTxt: at("amount", i),
			KgSet: at("kgset", i) != ""}
		li := purchasing.LineInput{ProductID: pid, UnitID: uid}
		q, err := parseQty(lv.QtyText)
		if err != nil {
			errs[i] = err.Error()
		}
		li.Qty = q
		if lv.KgSet {
			kg, err := parseQty(lv.KgText)
			if err != nil {
				errs[i] = err.Error()
			}
			li.Kg = kg
		}
		m, err := parseMoney(lv.AmountTxt)
		if err != nil {
			errs[i] = "thành tiền: " + err.Error()
		} else if m != nil {
			li.Amount = *m
		}
		in.Lines = append(in.Lines, li)
		v.Lines = append(v.Lines, lv)
	}
	return in, v, errs, head
}

func (s *Server) purchaseNew(w http.ResponseWriter, r *http.Request) {
	v := &pnView{Mode: purchasing.FreightKg, PayMethod: purchasing.MethodCash, FreightMethod: purchasing.MethodCash,
		Date: s.Now().In(vnZone).Format("2006-01-02")}
	if id, err := strconv.ParseInt(r.URL.Query().Get("saved"), 10, 64); err == nil {
		p, err := purchasing.GetPurchase(r.Context(), s.DB, id)
		if err != nil && !errors.Is(err, purchasing.ErrNotFound) {
			s.serverError(w, "đọc phiếu nhập", err)
			return
		}
		if p != nil {
			v.Saved = p
			hints, err := purchasing.WeightHints(r.Context(), s.DB, id)
			if err != nil {
				s.serverError(w, "đọc gợi ý trọng lượng", err)
				return
			}
			for _, h := range hints {
				v.Hints = append(v.Hints, pnHint{H: h, KgText: pnIn(h.KgPerUnit)})
			}
		}
	}
	s.renderPurchase(w, r, http.StatusOK, v, purchasing.Input{}, nil, "layout.html")
}

func (s *Server) purchasePreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	in, v, errs, head := pnForm(r, s.Now())
	v.Error = head
	s.renderPurchase(w, r, http.StatusOK, v, in, errs, "pn_form")
}

func (s *Server) purchaseCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	in, v, errs, head := pnForm(r, s.Now())
	block := "layout.html"
	if r.Header.Get("HX-Request") != "" || r.Header.Get("X-Pn") != "" {
		block = "pn_form"
	}
	if head != "" {
		v.Error = head
		s.renderPurchase(w, r, http.StatusUnprocessableEntity, v, in, errs, block)
		return
	}
	for i := range in.Lines {
		if e, ok := errs[i]; ok {
			v.Error = fmt.Sprintf("Dòng %d: %s", i+1, e)
			s.renderPurchase(w, r, http.StatusUnprocessableEntity, v, in, errs, block)
			return
		}
	}
	p, err := purchasing.CreatePurchase(r.Context(), s.DB, currentUser(r), s.Now(), in)
	var ie *purchasing.InputError
	if errors.As(err, &ie) {
		v.Error = ie.Msg
		s.renderPurchase(w, r, http.StatusUnprocessableEntity, v, in, errs, block)
		return
	}
	if err != nil {
		s.serverError(w, "lưu phiếu nhập", err)
		return
	}
	to := "/purchases/new?saved=" + strconv.FormatInt(p.ID, 10)
	if block == "pn_form" {
		w.Header().Set("HX-Redirect", to)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// renderPurchase tính phiếu (khi có dòng) rồi vẽ block của trang purchase_new.
func (s *Server) renderPurchase(w http.ResponseWriter, r *http.Request, status int, v *pnView, in purchasing.Input,
	errs map[int]string, block string) {
	ctx := r.Context()
	v.CanCost = auth.Can(currentUser(r), auth.PermViewCost)
	list, err := purchasing.ListSuppliers(ctx, s.DB)
	if err != nil {
		s.serverError(w, "đọc nhà cung cấp", err)
		return
	}
	v.Suppliers = list.Suppliers
	ids := make([]int64, len(v.Lines))
	for i, l := range v.Lines {
		ids[i] = l.ProductID
	}
	if len(ids) > 0 {
		ps, err := catalog.ListProductsByID(ctx, s.DB, ids)
		if err != nil {
			s.serverError(w, "đọc hàng", err)
			return
		}
		byID := map[int64]*catalog.Product{}
		for _, p := range ps {
			byID[p.ID] = p
		}
		levels, err := inventory.Stock(ctx, s.DB, ids)
		if err != nil {
			s.serverError(w, "đọc tồn", err)
			return
		}
		pv, err := purchasing.Preview(ctx, s.DB, in)
		if err != nil {
			s.serverError(w, "tính phiếu nhập", err)
			return
		}
		v.P = pv
		v.TotalKg = pnShow(pv.TotalKg)
		if pv.TotalKg.Sign() > 0 && pv.FreightTotal > 0 {
			x := new(big.Rat).Quo(big.NewRat(pv.FreightTotal, 1), pv.TotalKg)
			v.OneKg = money.Format(money.Round(x))
		}
		v.Owe = pv.GoodsTotal - in.PayNow
		if v.Owe < 0 {
			v.Owe = 0
		}
		for i := range v.Lines {
			lv := &v.Lines[i]
			p := byID[lv.ProductID]
			if p != nil {
				lv.Code, lv.Name, lv.Base = p.Code, p.Name, p.BaseUnit
				lv.Units = append(lv.Units, pnUnit{ID: 0, Name: p.BaseUnit, Selected: lv.UnitID == 0})
				for _, u := range p.Units {
					lv.Units = append(lv.Units, pnUnit{ID: u.ID, Name: u.Unit, Selected: u.ID == lv.UnitID})
				}
				lev := levels[p.ID]
				lv.Stock = pnShow(orZero(lev.Qty))
				if v.CanCost && lev.Avg != nil {
					lv.Avg = money.Format(money.Round(lev.Avg))
				}
			}
			l := &pv.Lines[i]
			lv.L = l
			if e, ok := errs[i]; ok {
				lv.Err = e
			} else if l.Problem != "" && l.Problem != "chưa có trọng lượng: gõ kg" {
				lv.Err = l.Problem
			}
			if lv.Err != "" {
				continue
			}
			if l.UnitID != 0 && l.BaseQty != nil {
				lv.BaseQty = "= " + pnShow(l.BaseQty) + " " + lv.Base
			}
			if !lv.KgSet && l.Kg != nil {
				lv.KgText = pnIn(l.Kg)
			}
			switch {
			case l.Problem != "":
				lv.KgHint, lv.KgHintClass = l.Problem, "pn-bad"
			case l.Hint != "":
				lv.KgHint, lv.KgHintClass = l.Hint, "pn-muted"
			case l.KgEdited && l.DeviationPct != nil:
				if t := purchasing.DeviationText(l.DeviationPct); t != "" && !strings.Contains(t, " 0,0%") {
					lv.KgHint, lv.KgHintClass = t, "pn-warn"
				}
			case !l.KgEdited && l.BaremKg != nil:
				lv.KgHint, lv.KgHintClass = "theo barem", "pn-muted"
			}
			if l.UnitCost != nil {
				lv.UnitCost = money.Format(money.Round(l.UnitCost))
				if v.CanCost {
					lev := levels[l.ProductID]
					lv.NewAvg = money.Format(money.Round(inventory.NewAvg(orZero(lev.Qty), lev.Avg, l.BaseQty, l.UnitCost)))
				}
			}
		}
	}
	s.renderBlock(w, r, status, "purchase_new", block, "Phiếu nhập mới", v)
}

// pnIn viết số lượng vào ô nhập: 3 chữ số lẻ, dấu phẩy thập phân, không ngăn nghìn (gửi lại đọc đúng bằng parseQty).
func pnIn(r *big.Rat) string { return strings.Replace(inventory.FormatQty(r), ".", ",", 1) }

// pnShow viết số lượng để đọc: 3 chữ số lẻ, dấu chấm ngăn nghìn, dấu phẩy thập phân (2.268,974).
func pnShow(r *big.Rat) string {
	s := inventory.FormatQty(r)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	ip, fp, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range ip {
		if i > 0 && (len(ip)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	out := b.String()
	if fp != "" {
		out += "," + fp
	}
	if neg {
		out = "-" + out
	}
	return out
}

func orZero(r *big.Rat) *big.Rat {
	if r == nil {
		return new(big.Rat)
	}
	return r
}

// purchaseWeight: POST /purchases/{id}/weights ghi trọng lượng gợi ý vào danh mục (FR-418). Chỉ ghi cho hàng chưa có
// trọng lượng (catalog.SetWeight từ chối ghi đè), nên người lập phiếu nhập ghi được dù không có quyền sửa danh mục.
func (s *Server) purchaseWeight(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	pid, _ := strconv.ParseInt(r.PostForm.Get("product"), 10, 64)
	kg, err := parseQty(r.PostForm.Get("kg"))
	if err != nil || kg == nil || kg.Sign() <= 0 {
		http.Error(w, "Trọng lượng phải là số lớn hơn 0", http.StatusUnprocessableEntity)
		return
	}
	pu, err := purchasing.GetPurchase(r.Context(), s.DB, id)
	if errors.Is(err, purchasing.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc phiếu nhập", err)
		return
	}
	inPurchase := false // chỉ hàng có trong phiếu này (gợi ý ghi trọng lượng của phiếu)
	for _, l := range pu.Lines {
		inPurchase = inPurchase || l.ProductID == pid
	}
	if !inPurchase {
		http.NotFound(w, r)
		return
	}
	err = catalog.SetWeight(r.Context(), s.DB, catalog.Op{ActorID: currentUser(r).ID}, pid, kg)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		http.NotFound(w, r)
		return
	case err != nil && !errors.Is(err, catalog.ErrHasWeight):
		s.serverError(w, "ghi trọng lượng", err)
		return
	}
	http.Redirect(w, r, "/purchases/new?saved="+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// supplierCreate: POST /suppliers thêm NCC (khung thêm từ ô chọn NCC của phiếu nhập, tiêu chí 1.11, và từ trang Nhà
// cung cấp). Accept JSON: trả mã để ô chọn chọn luôn NCC mới; không thì sang trang NCC mới.
func (s *Server) supplierCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	sup, err := purchasing.CreateSupplier(r.Context(), s.DB, currentUser(r), s.Now(), purchasing.SupplierInput{Name: f.Get("name"),
		Phone: f.Get("phone"), Address: f.Get("address"), Note: f.Get("note")})
	var ie *purchasing.InputError
	if errors.As(err, &ie) {
		http.Error(w, ie.Msg, http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		s.serverError(w, "thêm nhà cung cấp", err)
		return
	}
	if !strings.Contains(r.Header.Get("Accept"), "application/json") {
		http.Redirect(w, r, "/suppliers/"+strconv.FormatInt(sup.ID, 10), http.StatusSeeOther)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": sup.ID, "code": sup.Code, "name": sup.Name})
}
