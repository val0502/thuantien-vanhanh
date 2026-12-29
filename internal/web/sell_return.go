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
)

// Tab phiếu đổi trả mới ở màn hình bán hàng (spec.md tiêu chí 11.11). Mảnh giữ mọi ô đã gõ; sell.js gửi lại
// biểu mẫu (POST /sell/return?order=) mỗi lần đổi số để máy chủ tính bằng sales.PreviewReturn (cùng luật như
// lúc lưu). Lưu: POST /sales/{id}/returns kèm back=sell.

// retNewRow là một dòng hàng mới trên tab đổi trả, như đã gõ.
type retNewRow struct {
	Code, Name, Unit, Qty, Price string
	Units                        []string // đơn vị bán được của hàng (đơn vị cơ bản trước)
}

type sellReturnNewData struct {
	O         *sales.Order
	Lines     []sales.Line     // dòng trả được
	Qty       map[int64]string // số trả đã gõ theo dòng
	Amount    map[int64]int64  // tiền trả theo dòng (xem trước)
	New       []retNewRow      // hàng mới
	NewAmount []int64          // thành tiền hàng mới (xem trước), cùng thứ tự New
	P         *sales.Return    // xem trước; nil khi chưa chọn gì hoặc lỗi
	DebtAfter int64            // nợ đơn gốc sau phiếu (xem trước)
	Cash      string           // khách trả thêm
	Transfer  string           //
	RefundBy  string           // cash | transfer: hoàn bằng
	Reason    string           //
	Error     string           //
}

// sellReturnPreview: POST /sell/return?order= vẽ lại mảnh với số đã gõ và số tiền tính sẵn.
func (s *Server) sellReturnPreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "biểu mẫu sai", http.StatusBadRequest)
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("order"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.renderSellReturnNew(w, r, http.StatusOK, id, true, "")
}

// renderSellReturnNew vẽ mảnh tab đổi trả của đơn id. form: đọc ô đã gõ từ r.PostForm; msg: lời báo lỗi
// (khi có thì không xem trước lại).
func (s *Server) renderSellReturnNew(w http.ResponseWriter, r *http.Request, status int, id int64, form bool, msg string) {
	o, err := sales.Get(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn", err)
		return
	}
	if o.Status == sales.StatusCancelled {
		s.renderBlock(w, r, http.StatusUnprocessableEntity, "sell", "sell_gone", "", fmt.Sprintf("Đơn %s đã hủy, không đổi trả được.", o.Code))
		return
	}
	lines, err := sales.ReturnableLines(r.Context(), s.DB, id)
	if err != nil {
		s.serverError(w, "đọc dòng đơn", err)
		return
	}
	d := sellReturnNewData{O: o, Lines: lines, Qty: map[int64]string{}, Amount: map[int64]int64{}, RefundBy: "cash", Error: msg}
	if form {
		f := r.PostForm
		for i, l := range f["line"] {
			if i < len(f["qty"]) {
				if lid, err := strconv.ParseInt(l, 10, 64); err == nil {
					d.Qty[lid] = f["qty"][i]
				}
			}
		}
		d.Cash, d.Transfer, d.Reason = f.Get("cash"), f.Get("transfer"), f.Get("reason")
		if f.Get("refund_by") == "transfer" {
			d.RefundBy = "transfer"
		}
		in, rows, perr := s.parseReturnForm(r)
		d.New = rows
		switch {
		case msg != "":
		case perr != "":
			d.Error = perr
		case len(in.Lines) > 0 || len(in.NewLines) > 0:
			in.RefundCash, in.RefundTransfer = 0, 0 // hoàn: mặc định tiền mặt, chia sau khi biết số
			p, debt, err := sales.PreviewReturn(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
			if d.Error = returnErrMsg(err); d.Error == "" && err != nil {
				s.serverError(w, "xem trước phiếu đổi trả", err)
				return
			}
			if err == nil {
				d.P, d.DebtAfter = p, debt
				for _, l := range p.Lines {
					d.Amount[l.SaleLineID] = l.Amount
				}
				for _, l := range p.NewLines {
					d.NewAmount = append(d.NewAmount, l.Amount)
				}
			}
		}
	}
	s.renderBlock(w, r, status, "sell", "sell_return_new", "", d)
}

// returnErrMsg đổi lỗi nhập của phiếu đổi trả thành lời báo; lỗi khác: "".
func returnErrMsg(err error) string {
	var ie *sales.InputError
	var fe *auth.ForbiddenError
	var bf *sales.BelowFloorError
	switch {
	case errors.As(err, &ie):
		return ie.Msg
	case errors.As(err, &fe):
		return fe.Error()
	case errors.As(err, &bf):
		return bf.Error()
	}
	return ""
}

// parseReturnForm đọc biểu mẫu đổi trả: line, qty lặp theo cặp (qty trống = không trả); hàng mới new_code,
// new_unit, new_qty, new_price; cash, transfer, refund_cash, refund_transfer; reason. Trả cả các dòng hàng
// mới như đã gõ (kèm tên) để vẽ lại; lời báo khi sai.
func (s *Server) parseReturnForm(r *http.Request) (sales.ReturnInput, []retNewRow, string) {
	f := r.PostForm
	in := sales.ReturnInput{BankAccountID: formAcct(f, "bank_account")}
	lines, qtys := f["line"], f["qty"]
	if len(lines) != len(qtys) {
		return in, nil, "Dòng trả và số lượng không khớp"
	}
	for i, l := range lines {
		if strings.TrimSpace(qtys[i]) == "" {
			continue
		}
		lid, err := strconv.ParseInt(l, 10, 64)
		if err != nil {
			return in, nil, "Dòng trả sai"
		}
		q, err := parseQty(qtys[i])
		if err != nil {
			return in, nil, "Số lượng trả: " + err.Error()
		}
		if q.Sign() == 0 {
			continue // 0 = không trả dòng này (nút − về 0)
		}
		in.Lines = append(in.Lines, sales.ReturnLineInput{SaleLineID: lid, Qty: q})
	}
	rows := s.newRows(r)
	var msg string
	if in.NewLines, msg = s.parseNewLines(r); msg != "" {
		return in, rows, msg
	}
	for _, x := range []struct {
		name, label string
		dst         *int64
	}{{"refund_cash", "Hoàn tiền mặt", &in.RefundCash}, {"refund_transfer", "Hoàn chuyển khoản", &in.RefundTransfer},
		{"cash", "Khách đưa tiền mặt", &in.Cash}, {"transfer", "Khách chuyển khoản", &in.Transfer}} {
		v, err := parseMoney(f.Get(x.name))
		if err != nil {
			return in, rows, x.label + ": " + err.Error()
		}
		if v != nil {
			*x.dst = *v
		}
	}
	in.Reason = f.Get("reason")
	return in, rows, ""
}

// newRows đọc các dòng hàng mới như đã gõ, kèm tên và đơn vị của hàng (mã không có thì giữ mã, tên trống).
func (s *Server) newRows(r *http.Request) []retNewRow {
	f := r.PostForm
	codes := f["new_code"]
	var out []retNewRow
	at := func(k string, i int) string {
		if i < len(f[k]) {
			return f[k][i]
		}
		return ""
	}
	for i, c := range codes {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		row := retNewRow{Code: c, Unit: at("new_unit", i), Qty: at("new_qty", i), Price: at("new_price", i)}
		if p, err := catalog.GetProductByCode(r.Context(), s.DB, strings.ToUpper(c)); err == nil {
			row.Code, row.Name = p.Code, p.Name
			row.Units = append(row.Units, p.BaseUnit)
			for _, u := range p.Units {
				row.Units = append(row.Units, u.Unit)
			}
		}
		out = append(out, row)
	}
	return out
}

// sellReturnCreate lưu phiếu đổi trả từ tab đổi trả (back=sell). refund_by=transfer: số hoàn (sau khi trừ nợ)
// chuyển khoản hết. Được: mảnh phiếu đã lưu (tab thành tab phiếu đổi trả); lỗi nhập: 422, mảnh giữ ô đã gõ.
func (s *Server) sellReturnCreate(w http.ResponseWriter, r *http.Request, id int64) {
	fail := func(msg string) { s.renderSellReturnNew(w, r, http.StatusUnprocessableEntity, id, true, msg) }
	in, _, msg := s.parseReturnForm(r)
	if msg != "" {
		fail(msg)
		return
	}
	if r.PostForm.Get("refund_by") == "transfer" {
		probe := in
		probe.RefundCash, probe.RefundTransfer = 0, 0
		if p, _, err := sales.PreviewReturn(r.Context(), s.DB, currentUser(r), s.Now(), id, probe); err == nil && p.ExtraDue == 0 {
			in.RefundCash, in.RefundTransfer = 0, p.RefundCash
		}
	}
	ret, err := sales.CreateReturn(r.Context(), s.DB, currentUser(r), s.Now(), id, in)
	switch {
	case errors.Is(err, sales.ErrNotFound):
		http.NotFound(w, r)
	case returnErrMsg(err) != "":
		fail(returnErrMsg(err))
	case err != nil:
		s.serverError(w, "lập phiếu đổi trả", err)
	default:
		s.renderBlock(w, r, http.StatusOK, "sell", "sell_return", "", ret)
	}
}
