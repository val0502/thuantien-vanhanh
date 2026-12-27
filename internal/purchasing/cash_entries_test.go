package purchasing_test

import (
	"fmt"
	"testing"

	"thuantien/internal/bankacct"
	"thuantien/internal/purchasing"
)

// specs/009-so-quy câu chuyện 2.3, SC-902 [TC-01]: sổ quỹ trừ trả ngay lúc nhập, tiền xe, phiếu chi trả NCC, đúng quỹ.
func TestTC9_2_SoQuyNhapHang(t *testing.T) {
	f := sampleFx(t)
	b, err := bankacct.Add(f.ctx, f.tx, f.owner, bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "CUA HANG"})
	if err != nil {
		t.Fatal(err)
	}
	sup := f.supplier("Thép Miền Tây")
	in := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	in.FreightTotal = 50000
	in.PayNow, in.PayMethod, in.PayAccountID = 400000, purchasing.MethodTransfer, &b.ID
	in.FreightPaid, in.FreightPayee, in.FreightMethod = true, "Xe chú Tư", purchasing.MethodCash
	if _, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, in); err != nil {
		t.Fatal(err)
	}
	if _, err := purchasing.Pay(f.ctx, f.tx, f.staff, f.now, purchasing.PayInput{SupplierID: sup.ID, Amount: 100000, Method: purchasing.MethodCash}); err != nil {
		t.Fatal(err)
	}
	rows, err := f.tx.Query(f.ctx, `SELECT kind, amount, is_cash, coalesce(account_id, 0) FROM cash_entries WHERE doc_type = 'payout'
		ORDER BY doc_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var kind string
		var amount, acct int64
		var cash bool
		if err := rows.Scan(&kind, &amount, &cash, &acct); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %d %v %d", kind, amount, cash, acct))
	}
	want := []string{fmt.Sprintf("supplier -400000 false %d", b.ID), "freight -50000 true 0", "supplier -100000 true 0"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("sổ quỹ nhập hàng: %v, muốn %v", got, want)
	}
}
