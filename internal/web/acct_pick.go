package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/sales"
	"thuantien/internal/vietqr"
)

// acctPickData là dữ liệu mảnh "acct_pick" (layout.html): ô chọn tài khoản ngân hàng ở mọi biểu mẫu thu, chi có chuyển
// khoản (specs/009-so-quy câu chuyện 1.6–1.8). Không tài khoản: lời nhắc; một: tên và ô ẩn; từ hai: ô chọn.
type acctPickData struct {
	Name, Label string
	For         string // tên ô cách trả điều khiển ẩn hiện (acct_pick.js); trống: luôn hiện
	Accounts    []bankacct.Account
	Sel         int64
	Admin       bool // thấy liên kết Thiết lập
}

// acctPick dựng acctPickData: sel là tài khoản đang chọn (int64, *int64; 0 hoặc nil: mặc định).
func (s *Server) acctPick(name, label, forField string, sel any, u *auth.User) acctPickData {
	d := acctPickData{Name: name, Label: label, For: forField, Admin: auth.Can(u, auth.PermAdmin)}
	switch v := sel.(type) {
	case int64:
		d.Sel = v
	case *int64:
		if v != nil {
			d.Sel = *v
		}
	}
	list, err := bankacct.Active(context.Background(), s.DB)
	if err != nil {
		return d
	}
	d.Accounts = list
	found := false
	for _, a := range list {
		found = found || a.ID == d.Sel
	}
	if !found {
		d.Sel = 0
		for _, a := range list {
			if a.Default {
				d.Sel = a.ID
			}
		}
	}
	return d
}

// formAcct đọc ô tài khoản name của biểu mẫu: trống là nil (mặc định); không phải số thì 0 (Resolve báo không có).
func formAcct(f url.Values, name string) *int64 {
	v := strings.TrimSpace(f.Get(name))
	if v == "" {
		return nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		id = 0
	}
	return &id
}

// draftQR vẽ mã QR ngay ở ô trả tiền của nháp (specs/009-so-quy câu chuyện 1.6): ?account= tài khoản đang chọn,
// ?amount= số chuyển khoản; nội dung là mã đơn giữ cho nháp như xem trước F9. Chưa có số: mảnh trống.
func (s *Server) draftQR(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	q := r.URL.Query()
	var data struct {
		QR        *printQR
		Msg, Code string
		Amount    int64
	}
	amount, err := parseMoney(q.Get("amount"))
	if err != nil || amount == nil || *amount <= 0 {
		s.renderBlock(w, r, http.StatusOK, "sell", "pay_qr", "", data)
		return
	}
	data.Amount = *amount
	acct := formAcct(q, "account")
	resolved, err := bankacct.Resolve(r.Context(), s.DB, acct, data.Amount)
	if err != nil {
		var ie *bankacct.InputError
		if !errors.As(err, &ie) {
			s.serverError(w, "đọc tài khoản", err)
			return
		}
		data.Msg = ie.Msg
		s.renderBlock(w, r, http.StatusOK, "sell", "pay_qr", "", data)
		return
	}
	pv, err := sales.PreviewPay(r.Context(), s.DB, currentUser(r), s.Now(), id, sales.Payment{Transfer: data.Amount})
	if err != nil {
		s.draftFail(w, r, id, err)
		return
	}
	if pv.Order == nil { // nháp vừa thanh toán hoặc thành đơn đặt (ô trả tiền hỏi chậm): không còn QR để vẽ
		s.renderBlock(w, r, http.StatusOK, "sell", "pay_qr", "", data)
		return
	}
	data.Code = pv.Order.Code
	if data.QR, _, err = s.saleQR(r.Context(), acct, data.Amount, data.Code); err != nil {
		s.serverError(w, "dựng mã QR", err)
		return
	}
	if data.QR == nil {
		data.Msg = "Chưa có thông tin tài khoản để tạo mã QR"
		// T10: ngân hàng không tạo được QR: hiện tài khoản để khách chuyển tay.
		if resolved != nil {
			if a, err := bankacct.Get(r.Context(), s.DB, *resolved); err == nil && !a.QR() {
				data.Msg = "Ngân hàng này không tạo được mã QR. Chuyển tay: " + a.Display() + " · " + a.Holder +
					" · số tiền " + formatMoney(data.Amount) + " · nội dung " + data.Code
			}
		}
	}
	s.renderBlock(w, r, http.StatusOK, "sell", "pay_qr", "", data)
}

// bankPickData là ô chọn ngân hàng dùng chung (specs/009-so-quy câu chuyện 7; define "bank_pick" ở layout.html).
type bankPickData struct {
	Name, Code, Legacy string
}

// bankPick dựng ô chọn ngân hàng tên name cho giá trị đã lưu v: mã trong danh sách thì chọn sẵn; tên cũ gõ tay khớp
// theo T11 thì chọn sẵn ngân hàng khớp; không khớp thì giữ chữ cũ (nhãn "chọn lại ngân hàng").
func bankPick(name, v string) bankPickData {
	d := bankPickData{Name: name}
	if b, ok := vietqr.ByCode(v); ok {
		d.Code = b.Code
	} else if b, ok := vietqr.Match(v); ok {
		d.Code = b.Code
	} else {
		d.Legacy = strings.TrimSpace(v)
	}
	return d
}
