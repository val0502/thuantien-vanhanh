package web

import (
	"context"
	"errors"
	"html/template"
	"math/big"
	"net/http"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/booking"
	"thuantien/internal/money"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/vietqr"
)

// Trang in (contracts/phieu-in.md, research R9, R10): hóa đơn bán và phiếu tạm tính dùng chung bảng dòng,
// phần tổng (templates/print_parts.html).

// printLine là một dòng trên phiếu in: đơn giá là giá lẻ lúc bán nếu có (giá bán không vượt giá lẻ), giảm
// là phần giá lẻ trừ giá bán.
type printLine struct {
	Code, Name, Unit, Note string
	Qty                    *big.Rat
	Price, Disc, Amount    int64
}

func newPrintLine(code, name, unit, note string, qty *big.Rat, list *int64, unitPrice, amount int64) printLine {
	l := printLine{Code: code, Name: name, Unit: unit, Note: note, Qty: qty, Price: unitPrice, Amount: amount}
	if list != nil && unitPrice <= *list {
		l.Price, l.Disc = *list, *list-unitPrice
	}
	return l
}

// printTotals là phần tổng tới "Khách cần trả".
type printTotals struct {
	Goods, Disc int64
	Charges     []sales.Charge
	Rounding    int64
	Due         int64
}

// printQR là mã VietQR và thông tin tài khoản in cạnh mã.
type printQR struct {
	SVG                   template.HTML
	Bank, Account, Holder string
	Grouped               string // số tài khoản chia nhóm bốn số (ô trả tiền)
}

type salePrintData struct {
	O         *sales.Order
	Cfg       *settings.SalesConfig
	Lines     []printLine
	Totals    printTotals
	Reprint   bool
	Cancelled bool
	QR        *printQR         // nil: đủ trả, hoặc thiếu thông tin tài khoản
	Part      *booking.Invoice // hóa đơn phần của đơn đặt (005 FR-316); nil = hóa đơn thường
	printSign
}

// printSign là phần chung của hóa đơn, phiếu đổi trả in nhiều liên có ký nhận (FR-053, FR-054).
type printSign struct {
	Copies  []string // tên các liên, theo thứ tự in
	Confirm string   // câu xác nhận cuối phiếu
	Signer  string   // tên tài khoản in dưới ô người bán
}

// lienNames là tên liên theo thứ tự (contracts/phieu-in.md "Liên").
var lienNames = []string{"Liên 1: Lưu", "Liên 2: Giao khách", "Liên 3: Liên 3"}

// printCopies trả tên n liên đầu (n theo thiết lập 1–3; ngoài khoảng thì kẹp lại).
func printCopies(n int) []string {
	n = max(1, min(n, len(lienNames)))
	return lienNames[:n]
}

// saleConfirm là câu xác nhận của hóa đơn bán (tiêu chí 5.6); debt là còn nợ lúc in.
func saleConfirm(debt int64) string {
	s := "Khách hàng xác nhận đã nhận đủ hàng, đúng số lượng, quy cách và chất lượng như trên"
	if debt > 0 {
		s += "; xác nhận còn nợ " + money.Format(debt) + " đ"
	}
	return s + "."
}

// returnConfirm là câu xác nhận của phiếu đổi trả (tiêu chí 6.16; contracts/phieu-in.md): refunded là tiền
// hoàn tiền mặt, chuyển khoản; debt là còn nợ đơn gốc lúc in.
func returnConfirm(refunded int64, newGoods bool, debt int64) string {
	s := "Khách hàng xác nhận đã trả lại hàng như trên"
	if refunded > 0 {
		s += ", đã nhận lại " + money.Format(refunded) + " đ"
	}
	if newGoods {
		s += ", đã nhận đủ hàng mới, đúng số lượng, quy cách và chất lượng"
	}
	if debt > 0 {
		s += "; xác nhận còn nợ " + money.Format(debt) + " đ"
	}
	return s + "."
}

func (s *Server) printRoutes() {
	s.route("GET /sales/{id}/print", auth.PermSell, s.salePrint)
	s.route("GET /print/run/{id}", auth.PermSell, s.runPrint)
}

// salePrint: GET /sales/{id}/print[?reprint=1] hóa đơn bán (tiêu chí 5.1–5.4). Còn nợ và QR tính lúc in.
func (s *Server) salePrint(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	o, err := sales.Get(r.Context(), s.DB, id)
	if errors.Is(err, sales.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, "đọc đơn", err)
		return
	}
	cfg, err := settings.Sales(r.Context(), s.DB)
	if err != nil {
		s.serverError(w, "đọc thiết lập", err)
		return
	}
	data := salePrintData{O: o, Cfg: cfg, Reprint: r.URL.Query().Get("reprint") == "1",
		Cancelled: o.Status == sales.StatusCancelled,
		Totals: printTotals{Goods: o.GoodsTotal, Disc: o.DiscountAmount, Charges: o.Charges,
			Rounding: o.RoundingAdj, Due: o.AmountDue},
		printSign: printSign{Copies: printCopies(cfg.PrintCopies), Confirm: saleConfirm(o.Debt), Signer: o.Seller}}
	for _, l := range o.Lines {
		data.Lines = append(data.Lines, newPrintLine(l.ProductCode, l.ProductName, l.UnitName, l.Note, l.Qty, l.ListPrice, l.UnitPrice, l.Amount))
	}
	if data.Part, err = booking.InvoiceOf(r.Context(), s.DB, o.ID); err != nil {
		s.serverError(w, "đọc đơn đặt", err)
		return
	}
	if o.Debt > 0 && o.Source != sales.SourceKiotViet { // hóa đơn cũ: bản xem, không QR (011 tiêu chí 2.8)
		if data.QR, _, err = s.saleQR(r.Context(), o.BankAccountID, o.Debt, o.Code); err != nil {
			s.serverError(w, "vẽ mã QR", err)
			return
		}
	}
	s.renderBlock(w, r, http.StatusOK, "print_sale", "print", "Hóa đơn "+o.Code, data)
}

// saleQR dựng mã VietQR số amount, nội dung content, vào tài khoản acct (specs/009-so-quy T9: tài khoản của đơn hoặc
// đã chọn); nil hoặc tài khoản đó thôi dùng thì tài khoản mặc định. Chưa có tài khoản, ngân hàng không tạo được QR:
// nil (phiếu in dòng "Chưa có thông tin tài khoản…"). msg: tài khoản chọn tay không có (ô trả tiền báo).
func (s *Server) saleQR(ctx context.Context, acct *int64, amount int64, content string) (*printQR, string, error) {
	var a *bankacct.Account
	if acct != nil {
		got, err := bankacct.Get(ctx, s.DB, *acct)
		switch {
		case errors.Is(err, bankacct.ErrNotFound):
		case err != nil:
			return nil, "", err
		case got.Active:
			a = got
		}
	}
	if a == nil {
		var err error
		if a, err = bankacct.Default(ctx, s.DB); err != nil && !errors.Is(err, bankacct.ErrNotFound) {
			return nil, "", err
		}
	}
	if a == nil || !a.QR() {
		return nil, "", nil
	}
	svg, err := vietqr.SVG(vietqr.Payload(a.Bank.BIN, a.AccountNo, amount, content))
	if err != nil {
		return nil, "", err
	}
	// SVG do vietqr dựng, chuỗi gốc đã thoát HTML.
	return &printQR{SVG: template.HTML(svg), Bank: a.Bank.Short, Account: a.AccountNo, Holder: a.Holder, Grouped: a.Grouped()}, "", nil
}
