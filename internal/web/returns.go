package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

// Câu chuyện 6 trên web (contracts/man-hinh.md "GET /sales/{id}/return", "POST /sales/{id}/returns",
// "GET /returns/{id}/print"). Trang tạm đổi trả; luật ai được trả, quá hạn, giá sàn, tiền kiểm trong
// sales.CreateReturn.

func (s *Server) returnRoutes() {
	s.route("GET /sales/{id}/return", auth.PermSell, s.saleReturnForm)
	s.route("POST /sales/{id}/returns", auth.PermSell, s.saleReturnCreate)
	s.route("GET /returns/{id}/print", auth.PermSell, s.returnPrint)
	s.route("GET /returns/{id}", auth.PermSell, s.returnView)
}

type saleReturnData struct {
	O     *sales.Order
	Lines []sales.Line // dòng trả được: dòng đơn và hàng mới của các phiếu trước
	Cfg   *settings.SalesConfig
	Error string
}

func (s *Server) saleReturnForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/sell?mo=return-%d", id), http.StatusSeeOther) // FR-087: tab đổi trả
}

func (s *Server) renderReturnForm(w http.ResponseWriter, r *http.Request, status int, id int64, msg string) {
	o, err := sales.Get(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn", err)
		return
	}
	lines, err := sales.ReturnableLines(r.Context(), s.DB, id)
	if err != nil {
		s.serverError(w, "đọc dòng đơn", err)
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	s.render(w, r, status, "sale_return", "Đổi trả đơn "+o.Code, saleReturnData{O: o, Lines: lines, Cfg: cfg, Error: msg})
}

// saleReturnCreate: POST /sales/{id}/returns. line, qty lặp theo cặp (qty trống = không trả dòng đó); hàng
// mới new_code, new_unit (trống = đơn vị cơ bản), new_qty, new_price (trống = giá lẻ) lặp theo dòng (mã trống
// = bỏ qua); cash, transfer (khách trả thêm); refund_cash, refund_transfer (hoàn); reason. Được: 303 về trang
// đơn; lỗi nhập: 422 trên trang đổi trả. back=sell: từ tab đổi trả ở màn hình bán hàng (sellReturnCreate).
func (s *Server) saleReturnCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := formFor(w, r)
	if !ok {
		return
	}
	if r.PostForm.Get("back") == "sell" {
		s.sellReturnCreate(w, r, id)
		return
	}
	fail := func(msg string) { s.renderReturnForm(w, r, http.StatusUnprocessableEntity, id, msg) }
	lines, qtys := r.PostForm["line"], r.PostForm["qty"]
	if len(lines) != len(qtys) {
		fail("Dòng trả và số lượng không khớp")
		return
	}
	in := sales.ReturnInput{BankAccountID: formAcct(r.PostForm, "bank_account")}
	for i, l := range lines {
		if qtys[i] == "" {
			continue
		}
		lid, err := strconv.ParseInt(l, 10, 64)
		if err != nil {
			fail("Dòng trả sai")
			return
		}
		q, err := parseQty(qtys[i])
		if err != nil {
			fail("Số lượng trả: " + err.Error())
			return
		}
		in.Lines = append(in.Lines, sales.ReturnLineInput{SaleLineID: lid, Qty: q})
	}
	var msg string
	if in.NewLines, msg = s.parseNewLines(r); msg != "" {
		fail(msg)
		return
	}
	for _, f := range []struct {
		name, label string
		dst         *int64
	}{{"refund_cash", "Hoàn tiền mặt", &in.RefundCash}, {"refund_transfer", "Hoàn chuyển khoản", &in.RefundTransfer},
		{"cash", "Khách đưa tiền mặt", &in.Cash}, {"transfer", "Khách chuyển khoản", &in.Transfer}} {
		v, err := parseMoney(r.PostForm.Get(f.name))
		if err != nil {
			fail(f.label + ": " + err.Error())
			return
		}
		if v != nil {
			*f.dst = *v
		}
	}
	in.Reason = r.PostForm.Get("reason")
	_, err := sales.CreateReturn(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
	var ie *sales.InputError
	var fe *auth.ForbiddenError
	var bf *sales.BelowFloorError
	switch {
	case errors.Is(err, sales.ErrNotFound):
		http.NotFound(w, r)
	case errors.As(err, &fe):
		s.forbidden(w, r, fe.Perm)
	case errors.As(err, &ie):
		fail(ie.Msg)
	case errors.As(err, &bf):
		fail(bf.Error())
	case err != nil:
		s.serverError(w, "lập phiếu đổi trả", err)
	default:
		s.saved(w, r, "Đã lập phiếu đổi trả", fmt.Sprintf("/sales/%d", id))
	}
}

// parseNewLines đọc hàng mới của biểu mẫu đổi trả; trả lời báo khi sai.
func (s *Server) parseNewLines(r *http.Request) ([]sales.LineInput, string) {
	codes, unitNames, qtys, prices := r.PostForm["new_code"], r.PostForm["new_unit"], r.PostForm["new_qty"], r.PostForm["new_price"]
	if len(unitNames) != len(codes) || len(qtys) != len(codes) || len(prices) != len(codes) {
		return nil, "Hàng mới: các ô không khớp"
	}
	var out []sales.LineInput
	for i, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		p, err := catalog.GetProductByCode(r.Context(), s.DB, strings.ToUpper(code))
		if errors.Is(err, catalog.ErrNotFound) {
			return nil, fmt.Sprintf("Hàng mới: không có mã hàng %s", code)
		}
		if err != nil {
			return nil, "Hàng mới: " + err.Error()
		}
		ln := sales.LineInput{ProductID: p.ID}
		if u := strings.TrimSpace(unitNames[i]); u != "" && u != p.BaseUnit {
			for _, pu := range p.Units {
				if pu.Unit == u {
					ln.UnitID = pu.ID
				}
			}
			if ln.UnitID == 0 {
				return nil, fmt.Sprintf("Hàng mới %s: không có đơn vị %q", p.Code, u)
			}
		}
		if ln.Qty, err = parseQty(qtys[i]); err != nil {
			return nil, fmt.Sprintf("Hàng mới %s, số lượng: %s", p.Code, err)
		}
		if ln.Price, err = parseMoney(prices[i]); err != nil {
			return nil, fmt.Sprintf("Hàng mới %s, giá bán: %s", p.Code, err)
		}
		out = append(out, ln)
	}
	return out, ""
}

type returnPrintData struct {
	R        *sales.Return
	Cfg      *settings.SalesConfig
	Debt     int64    // còn nợ của đơn gốc lúc in
	QR       *printQR // nil: hết nợ, hoặc thiếu thông tin tài khoản
	NewLines []printLine
	printSign
}

// returnPrint: GET /returns/{id}/print phiếu đổi trả (tiêu chí 6.14; contracts/phieu-in.md "Phiếu đổi trả").
// Còn nợ của đơn gốc và QR tính lúc in.
func (s *Server) returnPrint(w http.ResponseWriter, r *http.Request) {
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
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	o, err := sales.Get(r.Context(), s.DB, ret.OrderID)
	if err != nil {
		s.serverError(w, "đọc đơn gốc", err)
		return
	}
	data := returnPrintData{R: ret, Cfg: cfg, Debt: o.Debt, printSign: printSign{Copies: printCopies(cfg.PrintCopies),
		Confirm: returnConfirm(ret.RefundCash+ret.RefundTransfer, len(ret.NewLines) > 0, o.Debt), Signer: ret.CreatedByName}}
	for _, l := range ret.NewLines {
		data.NewLines = append(data.NewLines, newPrintLine(l.ProductCode, l.ProductName, l.UnitName, l.Note, l.Qty, l.ListPrice, l.UnitPrice, l.Amount))
	}
	if o.Debt > 0 {
		if data.QR, _, err = s.saleQR(r.Context(), o.BankAccountID, o.Debt, o.Code); err != nil {
			s.serverError(w, "vẽ mã QR", err)
			return
		}
	}
	s.renderBlock(w, r, http.StatusOK, "print_return", "print", "Phiếu đổi trả "+ret.Code, data)
}
