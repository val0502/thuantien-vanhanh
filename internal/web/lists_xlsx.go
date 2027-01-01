package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/customers"
	"thuantien/internal/delivery"
	"thuantien/internal/money"
	"thuantien/internal/purchasing"
	"thuantien/internal/sales"
	"thuantien/internal/stockcount"
	"thuantien/internal/xlsx"
)

// Xuất Excel các danh sách (specs/010-bao-cao câu chuyện 6.1, 6.5, T12) [QT-05]: cùng lọc với trang, mọi dòng khớp
// (bỏ phân trang), cột như trang.

const whenFmt = "02/01/2006 15:04"

// searchDocs là sales.SearchDocs; test thay để đếm số đơn đã nạp.
var searchDocs = sales.SearchDocs

// exportOrders: danh sách Đơn bán (trang Đơn hàng).
func (s *Server) exportOrders(w http.ResponseWriter, r *http.Request, dq sales.DocQuery, feeCol bool) {
	// Đếm trước bằng một trang một dòng, quá giới hạn thì chặn trước khi nạp cả danh sách.
	dq.Page, dq.PageSize = 1, 1
	list, err := searchDocs(r.Context(), s.DB, dq, s.Now())
	if err == nil && list.Count <= exportMax {
		dq.PageSize = max(list.Count, 1)
		list, err = searchDocs(r.Context(), s.DB, dq, s.Now())
	}
	var ie *sales.InputError
	if errors.As(err, &ie) {
		http.Error(w, ie.Msg, http.StatusUnprocessableEntity)
		return
	} else if err != nil {
		s.serverError(w, "tìm đơn", err)
		return
	}
	if list.Count > exportMax {
		http.Error(w, tooManyRows, http.StatusUnprocessableEntity)
		return
	}
	sh := xlsx.Sheet{Name: "Đơn bán", Cols: []xlsx.Col{{Label: "Mã đơn"}, {Label: "Lúc"}, {Label: "Mã khách"}, {Label: "Khách"},
		{Label: "Người bán"}, {Label: "Hàng"}, {Label: "Khách cần trả", Kind: xlsx.Money}, {Label: "Đã trả", Kind: xlsx.Money},
		{Label: "Còn nợ", Kind: xlsx.Money}}}
	if feeCol {
		sh.Cols = append(sh.Cols, xlsx.Col{Label: "Xe thu", Kind: xlsx.Money})
	}
	sh.Cols = append(sh.Cols, xlsx.Col{Label: "Ghi chú"})
	for _, o := range list.Rows {
		code, cust, note := o.Code, o.CustomerName, ""
		switch {
		case o.Kind == "draft":
			code, note = "Nháp", ""
		case o.Kind == "return":
			note = "Đổi trả · " + o.OrderCode
		case o.Cancelled:
			note = "Đã hủy"
		case o.HasReturn:
			note = "Có đổi trả"
		}
		if o.Kind == "sale" && o.CustomerCode == "" {
			cust = "Khách lẻ"
		}
		row := []any{code, o.At.In(vnZone).Format(whenFmt), o.CustomerCode, cust, o.Seller, strings.Join(o.Items, ", "),
			o.AmountDue, o.Paid, o.Debt}
		if feeCol {
			var fee any
			if o.CarrierFee != nil {
				fee = *o.CarrierFee
			}
			row = append(row, fee)
		}
		sh.Rows = append(sh.Rows, append(row, note))
	}
	s.sendXLSX(w, r, "don-ban", sh)
}

// exportCustomers: danh sách Khách hàng hoặc Thầu (q.ContractorsOnly).
func (s *Server) exportCustomers(w http.ResponseWriter, r *http.Request, q customers.ListQuery) {
	q.Page, q.PerPage = 1, exportMax+1
	p, err := customers.List(r.Context(), s.DB, q)
	if err != nil {
		s.serverError(w, "đọc danh sách khách", err)
		return
	}
	if p.Total > exportMax {
		http.Error(w, tooManyRows, http.StatusUnprocessableEntity)
		return
	}
	var notes []string
	if q.Text != "" {
		notes = append(notes, "Tìm: "+q.Text)
	}
	if q.DebtOnly {
		notes = append(notes, "Chỉ khách còn nợ")
	}
	if q.ContractorsOnly {
		ids := make([]int64, len(p.Rows))
		for i, c := range p.Rows {
			ids[i] = c.ID
		}
		led, err := customers.LedStats(r.Context(), s.DB, ids)
		if err != nil {
			s.serverError(w, "đọc số liệu thầu", err)
			return
		}
		sh := xlsx.Sheet{Name: "Thầu", Notes: notes, Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Tên"}, {Label: "Điện thoại"},
			{Label: "Đơn đã dẫn", Kind: xlsx.Qty}, {Label: "Nợ của khách đã dẫn", Kind: xlsx.Money}, {Label: "Tự nợ (kêu đồ)", Kind: xlsx.Money}}}
		for _, c := range p.Rows {
			l := led[c.ID]
			sh.Rows = append(sh.Rows, []any{c.Code, c.Name, c.Phone, l.Orders, l.Debt, c.Debt})
		}
		s.sendXLSX(w, r, "thau", sh)
		return
	}
	sh := xlsx.Sheet{Name: "Khách hàng", Notes: notes, Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Tên"}, {Label: "Thầu"}, {Label: "Điện thoại"},
		{Label: "Địa chỉ"}, {Label: "Số đơn", Kind: xlsx.Qty}, {Label: "Mua gần nhất", Kind: xlsx.Date}, {Label: "Còn nợ", Kind: xlsx.Money}}}
	for _, c := range p.Rows {
		var last any
		if c.LastOrderAt != nil {
			last = *c.LastOrderAt
		}
		thau := ""
		if c.IsContractor {
			thau = "thầu"
		}
		sh.Rows = append(sh.Rows, []any{c.Code, c.Name, thau, c.Phone, c.Address, c.Orders, last, c.Debt})
	}
	s.sendXLSX(w, r, "khach-hang", sh)
}

// exportSaleDebts: Đơn còn nợ (lọc ngày).
func (s *Server) exportSaleDebts(w http.ResponseWriter, r *http.Request, list *sales.DebtList, from, to string) {
	sh := xlsx.Sheet{Name: "Đơn còn nợ", Cols: []xlsx.Col{{Label: "Mã đơn"}, {Label: "Ngày", Kind: xlsx.Date}, {Label: "Người bán"},
		{Label: "Khách cần trả", Kind: xlsx.Money}, {Label: "Đã trả", Kind: xlsx.Money}, {Label: "Còn nợ", Kind: xlsx.Money}}}
	if from != "" || to != "" {
		sh.Notes = []string{"Từ ngày " + from + " đến " + to}
	}
	for _, o := range list.Rows {
		sh.Rows = append(sh.Rows, []any{o.Code, o.CreatedAt, o.Seller, o.AmountDue, o.Paid, o.Debt})
	}
	sh.Rows = append(sh.Rows, []any{"Tổng còn nợ", nil, nil, nil, nil, list.Total})
	s.sendXLSX(w, r, "don-con-no", sh)
}

// exportSuppliers: Nhà cung cấp.
func (s *Server) exportSuppliers(w http.ResponseWriter, r *http.Request, list []purchasing.Supplier) {
	sh := xlsx.Sheet{Name: "Nhà cung cấp", Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Tên"}, {Label: "Điện thoại"},
		{Label: "Số phiếu nhập", Kind: xlsx.Qty}, {Label: "Phiếu chưa trả hết", Kind: xlsx.Qty}, {Label: "Đang nợ", Kind: xlsx.Money}}}
	for _, x := range list {
		sh.Rows = append(sh.Rows, []any{x.Code, x.Name, x.Phone, x.Purchases, x.Unpaid, x.Debt})
	}
	s.sendXLSX(w, r, "nha-cung-cap", sh)
}

// exportPurchases: Phiếu nhập (lọc nhà cung cấp, trạng thái trả, ô tìm).
func (s *Server) exportPurchases(w http.ResponseWriter, r *http.Request, rows []purchasing.PurchaseRow, d pnListData) {
	sh := xlsx.Sheet{Name: "Phiếu nhập", Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Ngày", Kind: xlsx.Date}, {Label: "Nhà cung cấp"},
		{Label: "Tiền hàng", Kind: xlsx.Money}, {Label: "Tiền xe", Kind: xlsx.Money}, {Label: "Đã trả", Kind: xlsx.Money},
		{Label: "Còn nợ", Kind: xlsx.Money}, {Label: "Trạng thái"}}}
	if d.Q != "" {
		sh.Notes = append(sh.Notes, "Tìm: "+d.Q)
	}
	for _, p := range rows {
		paid, debt, st := any(p.Paid), any(p.Debt), "chưa trả"
		switch {
		case p.Status == "cancelled":
			paid, debt, st = nil, nil, "đã hủy"
		case p.Debt == 0:
			st = "đã trả hết"
		case p.Paid > 0:
			st = "trả một phần"
		}
		sh.Rows = append(sh.Rows, []any{p.Code, p.ReceivedOn, p.SupplierName, p.GoodsTotal, p.FreightTotal, paid, debt, st})
	}
	s.sendXLSX(w, r, "phieu-nhap", sh)
}

// exportBoard: Chờ giao (gồm cột Đơn đặt: các đơn đặt đang mở), mỗi thẻ (phần đơn đặt) một dòng.
func (s *Server) exportBoard(w http.ResponseWriter, r *http.Request, b *booking.Board) {
	sh := xlsx.Sheet{Name: "Chờ giao", Notes: []string{"Lúc " + s.Now().In(vnZone).Format(whenFmt)},
		Cols: []xlsx.Col{{Label: "Cột"}, {Label: "Mã đơn đặt"}, {Label: "Phần"}, {Label: "Khách"}, {Label: "Hàng"},
			{Label: "Cách giao"}, {Label: "Ngày giao", Kind: xlsx.Date}, {Label: "Địa chỉ"}, {Label: "Còn nợ", Kind: xlsx.Money},
			{Label: "Ghi chú"}}}
	for _, col := range b.Cols {
		cards := append([]booking.Card(nil), col.Cards...)
		for _, rb := range col.Runs {
			cards = append(cards, rb.Cards...)
		}
		for _, c := range cards {
			goods := strings.Join(c.Goods, ", ")
			if c.More > 0 {
				goods += fmt.Sprintf(" và %d món khác", c.More)
			}
			var notes []string
			if c.Late {
				notes = append(notes, "trễ ngày giao")
			}
			if c.Ready {
				notes = append(notes, "đã soạn")
			}
			if c.HasChange {
				notes = append(notes, "có trả hoặc bớt hàng")
			}
			var ship any
			if !c.ShipDate.IsZero() {
				ship = c.ShipDate
			}
			sh.Rows = append(sh.Rows, []any{col.Label, c.Code, c.PartLabel, c.Customer, goods, delivery.MethodLabel(c.Method), ship,
				c.Address, c.Debt, strings.Join(notes, ", ")})
		}
	}
	s.sendXLSX(w, r, "cho-giao", sh)
}

var countStatus = map[string]string{"open": "đang kiểm", "waiting": "chờ chủ duyệt", "approved": "đã duyệt"}

// exportCounts: Kiểm kho (các phiếu kiểm gần nhất, như trang).
func (s *Server) exportCounts(w http.ResponseWriter, r *http.Request, list []stockcount.Summary) {
	sh := xlsx.Sheet{Name: "Kiểm kho", Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Ngày", Kind: xlsx.Date}, {Label: "Kiểm"},
		{Label: "Số hàng", Kind: xlsx.Qty}, {Label: "Người kiểm"}, {Label: "Trạng thái"}}}
	for _, c := range list {
		st := countStatus[c.Status]
		if st == "" {
			st = "đã duyệt"
		}
		sh.Rows = append(sh.Rows, []any{c.Code, c.CreatedAt, c.Scope, c.Lines, c.CreatedByName, st})
	}
	s.sendXLSX(w, r, "kiem-kho", sh)
}

// exportDebtBook: Công nợ (tab Khách nợ mình, lọc ô tìm; hoặc Mình nợ nhà cung cấp).
func (s *Server) exportDebtBook(w http.ResponseWriter, r *http.Request, d debtBookData) {
	if d.Tab == "suppliers" {
		sh := xlsx.Sheet{Name: "Mình nợ nhà cung cấp", Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Nhà cung cấp"},
			{Label: "Phiếu nhập còn nợ", Kind: xlsx.Qty}, {Label: "Tổng nợ", Kind: xlsx.Money}, {Label: "Phiếu cũ nhất"},
			{Label: "Ngày phiếu cũ nhất", Kind: xlsx.Date}, {Label: "Số ngày", Kind: xlsx.Qty}}}
		for _, x := range d.Suppliers {
			sh.Rows = append(sh.Rows, []any{x.Code, x.Name, x.Purchases, x.Debt, x.OldestCode, x.OldestOn, x.Days})
		}
		sh.Rows = append(sh.Rows, []any{"Cộng", nil, nil, d.Total, nil, nil, nil})
		s.sendXLSX(w, r, "cong-no-nha-cung-cap", sh)
		return
	}
	sh := xlsx.Sheet{Name: "Khách nợ mình", Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Khách"}, {Label: "Điện thoại"},
		{Label: "Số đơn nợ", Kind: xlsx.Qty}, {Label: "Tổng nợ", Kind: xlsx.Money}, {Label: "Đơn cũ nhất"},
		{Label: "Ngày đơn cũ nhất", Kind: xlsx.Date}, {Label: "Số ngày", Kind: xlsx.Qty}}}
	if d.Q != "" {
		sh.Notes = []string{"Tìm: " + d.Q}
	}
	for _, x := range d.Customers {
		sh.Rows = append(sh.Rows, []any{x.Code, x.Name, x.Phone, x.Orders, x.Debt, x.OldestCode, x.OldestAt, x.Days})
	}
	sh.Rows = append(sh.Rows, []any{"Cộng", nil, nil, nil, d.Total, nil, nil, nil})
	s.sendXLSX(w, r, "cong-no-khach", sh)
}

// exportStaff: Nhân viên đang làm hoặc đã nghỉ; chỉ các cột của trang (không có thông tin riêng).
func (s *Server) exportStaff(w http.ResponseWriter, r *http.Request, d staffListData) {
	sh := xlsx.Sheet{Name: "Nhân viên", Cols: []xlsx.Col{{Label: "Mã"}, {Label: "Họ tên"}, {Label: "Chức vụ"}, {Label: "Điện thoại"},
		{Label: "Vào làm", Kind: xlsx.Date}, {Label: "Tài khoản"}}}
	if d.Off {
		sh.Name = "Nhân viên đã nghỉ"
		sh.Cols = append(sh.Cols, xlsx.Col{Label: "Nghỉ từ", Kind: xlsx.Date})
	}
	day := func(t *time.Time) any {
		if t == nil {
			return nil
		}
		return *t
	}
	for _, e := range d.Rows {
		acct := ""
		if e.Username != "" {
			acct = e.Username + " · " + e.Role
			if !e.AccountActive {
				acct += " (đã khóa)"
			}
		}
		row := []any{e.Code, e.Name, e.Job, e.Phone, day(e.JoinedOn), acct}
		if d.Off {
			row = append(row, day(e.LeftOn))
		}
		sh.Rows = append(sh.Rows, row)
	}
	s.sendXLSX(w, r, "nhan-vien", sh)
}

// exportCash: Sổ quỹ của một quỹ trong khoảng ngày (cùng quyền xem như trang), tồn đầu ở dòng ghi.
func (s *Server) exportCash(w http.ResponseWriter, r *http.Request, d cashData) {
	b := d.Book
	sh := xlsx.Sheet{Name: "Sổ quỹ", Notes: []string{"Quỹ: " + d.FundName + " · từ ngày " + d.FromT.Format("02/01/2006") + " đến " +
		d.ToT.Format("02/01/2006"), "Tồn đầu: " + money.Format(b.Opening)},
		Cols: []xlsx.Col{{Label: "Lúc"}, {Label: "Phiếu"}, {Label: "Loại"}, {Label: "Nội dung"}, {Label: "Người"},
			{Label: "Thu", Kind: xlsx.Money}, {Label: "Chi", Kind: xlsx.Money}, {Label: "Tồn quỹ", Kind: xlsx.Money}}}
	for _, row := range d.Rows {
		e := row.E
		detail := e.Detail
		if e.Voided {
			detail = "đã hủy: " + e.VoidReason
		}
		var in, out any
		if e.In() != 0 {
			in = e.In()
		}
		if e.Out() != 0 {
			out = e.Out()
		}
		sh.Rows = append(sh.Rows, []any{e.At.In(vnZone).Format(whenFmt), e.Code, row.Label, detail, e.Actor, in, out, e.Balance})
	}
	sh.Rows = append(sh.Rows, []any{"Cộng", nil, nil, nil, nil, b.In, b.Out, b.Closing})
	s.sendXLSX(w, r, "so-quy", sh)
}
