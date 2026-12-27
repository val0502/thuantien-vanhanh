package purchasing_test

import (
	"testing"

	"thuantien/internal/bankacct"
	"thuantien/internal/purchasing"
)

// specs/009-so-quy câu chuyện 1.8, 3.8, FR-903 [TC-01]: phiếu chi trả NCC, trả ngay, tiền xe chuyển khoản ghi tài khoản
// đã chọn; không chọn thì mặc định; tài khoản không có thì báo.
func TestTC9_1_8_PhieuChiNhapGhiTaiKhoan(t *testing.T) {
	f := sampleFx(t)
	a, err := bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "CUA HANG"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "CUA HANG"})
	if err != nil {
		t.Fatal(err)
	}
	acct := func(sql string, args ...any) *int64 {
		t.Helper()
		var v *int64
		if err := f.tx.QueryRow(f.ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	sup := f.supplier("Thép Miền Tây")
	in := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	in.FreightTotal = 50000
	in.PayNow, in.PayMethod, in.PayAccountID = 400000, purchasing.MethodTransfer, &b.ID
	in.FreightPaid, in.FreightPayee, in.FreightMethod = true, "Xe chú Tư", purchasing.MethodTransfer
	pu, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := acct(`SELECT p.bank_account_id FROM payouts p JOIN payout_allocations x ON x.payout_id = p.id WHERE x.purchase_id = $1`, pu.ID); got == nil || *got != b.ID {
		t.Errorf("trả ngay: %v; muốn b", got)
	}
	if got := acct(`SELECT bank_account_id FROM payouts WHERE kind = 'freight' AND purchase_id = $1`, pu.ID); got == nil || *got != a.ID {
		t.Errorf("tiền xe không chọn: %v; muốn mặc định", got)
	}
	po, err := purchasing.Pay(f.ctx, f.tx, f.staff, f.now, purchasing.PayInput{SupplierID: sup.ID, Amount: 100000, Method: purchasing.MethodTransfer, BankAccountID: &b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := acct(`SELECT bank_account_id FROM payouts WHERE id = $1`, po.ID); got == nil || *got != b.ID {
		t.Errorf("phiếu chi trả NCC: %v; muốn b", got)
	}
	bad := int64(999999)
	_, err = purchasing.Pay(f.ctx, f.tx, f.staff, f.now, purchasing.PayInput{SupplierID: sup.ID, Amount: 1000, Method: purchasing.MethodTransfer, BankAccountID: &bad})
	wantInputErr(t, err, "tài khoản không có")
}
