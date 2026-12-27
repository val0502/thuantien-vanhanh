package sales_test

import (
	"testing"

	"thuantien/internal/bankacct"
	"thuantien/internal/sales"
)

// accts thêm hai tài khoản giả: a (mặc định), b.
func (f *fx) accts() (a, b *bankacct.Account) {
	f.t.Helper()
	var err error
	if a, err = bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "CUA HANG"}); err != nil {
		f.t.Fatal(err)
	}
	if b, err = bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "CUA HANG"}); err != nil {
		f.t.Fatal(err)
	}
	return a, b
}

func (f *fx) acctOf(sql string, id int64) *int64 {
	f.t.Helper()
	var got *int64
	if err := f.tx.QueryRow(f.ctx, sql, id).Scan(&got); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	return got
}

// specs/009-so-quy câu chuyện 1.8, 1.9, FR-903 [TC-01]: đơn bán ghi tài khoản đã chọn; không chọn thì mặc định;
// tài khoản thôi dùng thì báo; tiền mặt không ghi tài khoản.
func TestTC9_1_8_DonBanGhiTaiKhoan(t *testing.T) {
	f := newFx(t)
	a, b := f.accts()
	sh := func(cash, transfer int64, acct *int64) (*sales.Order, error) {
		ln := f.line("SH-3X6-12", "cây", "1")
		ln.Price = i64(200000)
		return f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}, Cash: cash, Transfer: transfer, BankAccountID: acct})
	}
	o, err := sh(0, 200000, &b.ID)
	if err != nil || !i64Eq(o.BankAccountID, &b.ID) || !i64Eq(f.get(o.ID).BankAccountID, &b.ID) {
		t.Fatalf("chọn b: %v %+v", err, o)
	}
	if o, err = sh(50000, 150000, nil); err != nil || !i64Eq(f.get(o.ID).BankAccountID, &a.ID) {
		t.Errorf("cả hai, không chọn: tài khoản phải là mặc định: %v", err)
	}
	if o, err = sh(200000, 0, &b.ID); err != nil || f.get(o.ID).BankAccountID != nil {
		t.Errorf("tiền mặt: không ghi tài khoản: %v", err)
	}
	if err := bankacct.Deactivate(f.ctx, f.tx, f.owner, b.ID); err != nil {
		t.Fatal(err)
	}
	_, err = sh(0, 200000, &b.ID)
	wantInputErr(t, err, "tài khoản thôi dùng")
}

// 1.8: phiếu thu, hủy đơn hoàn chuyển khoản, đổi trả hoàn chuyển khoản ghi tài khoản đã chọn.
func TestTC9_1_8_ThuHuyTraGhiTaiKhoan(t *testing.T) {
	f := newFx(t)
	_, b := f.accts()
	debtor := sh22Cust(f, 0) // nợ 4.400.000
	r, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, debtor.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: 400000, BankAccountID: &b.ID})
	if err != nil || !i64Eq(f.acctOf(`SELECT bank_account_id FROM receipts WHERE id = $1`, r.ID), &b.ID) {
		t.Errorf("phiếu thu chọn b: %v", err)
	}
	bad := int64(999999)
	_, err = sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, debtor.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: 1000, BankAccountID: &bad})
	wantInputErr(t, err, "phiếu thu tài khoản không có")

	paid := sh22(f, 4400000, nil)
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, paid.ID, sales.CancelInput{Reason: "khách đổi ý", RefundMethod: sales.MethodTransfer, RefundAccountID: &b.ID}); err != nil {
		t.Fatal(err)
	}
	if got := f.acctOf(`SELECT cancel_refund_account_id FROM sale_orders WHERE id = $1`, paid.ID); !i64Eq(got, &b.ID) {
		t.Errorf("hủy đơn hoàn chuyển khoản vào b: %v", got)
	}

	o := sh22(f, 4400000, nil)
	rt, err := f.ret(f.owner, o, "2", sales.ReturnInput{RefundTransfer: 400000, BankAccountID: &b.ID})
	if err != nil || !i64Eq(f.acctOf(`SELECT bank_account_id FROM sale_returns WHERE id = $1`, rt.ID), &b.ID) {
		t.Errorf("trả hàng hoàn chuyển khoản từ b: %v", err)
	}
}
