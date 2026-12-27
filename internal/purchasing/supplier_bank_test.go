package purchasing_test

import (
	"testing"

	"thuantien/internal/purchasing"
)

// specs/009-so-quy câu chuyện 7.1 [TC-01]: NCC có ngân hàng (mã trong danh sách), số tài khoản (6–19 chữ số, bỏ dấu
// cách), chủ tài khoản (viết hoa không dấu); để trống cả ba được; có số mà không chọn ngân hàng thì báo; sửa ghi nhật ký.
func TestTC9_7_NganHangNCC(t *testing.T) {
	f := newFx(t)
	s, err := purchasing.CreateSupplier(f.ctx, f.tx, f.staff, f.now, purchasing.SupplierInput{Name: "Thép Miền Tây",
		BankCode: "VCB", BankAccount: "0000 1111 2222", BankHolder: "thép miền tây"})
	if err != nil {
		t.Fatal(err)
	}
	if s.BankCode != "VCB" || s.BankAccount != "000011112222" || s.BankHolder != "THEP MIEN TAY" {
		t.Errorf("ngân hàng NCC: %q %q %q", s.BankCode, s.BankAccount, s.BankHolder)
	}
	for _, in := range []purchasing.SupplierInput{
		{Name: "A", BankCode: "KHONGCO", BankAccount: "000011112222"},
		{Name: "A", BankAccount: "000011112222"},
		{Name: "A", BankCode: "VCB", BankAccount: "12ab"},
		{Name: "A", BankCode: "VCB", BankAccount: "123"},
	} {
		_, err := purchasing.CreateSupplier(f.ctx, f.tx, f.staff, f.now, in)
		wantInputErr(t, err, "ngân hàng sai "+in.BankCode+" "+in.BankAccount)
	}
	if _, err := purchasing.CreateSupplier(f.ctx, f.tx, f.staff, f.now, purchasing.SupplierInput{Name: "Không ngân hàng"}); err != nil {
		t.Errorf("không ngân hàng: %v", err)
	}
	if _, err := purchasing.UpdateSupplier(f.ctx, f.tx, f.staff, f.now, s.ID, purchasing.SupplierInput{Name: "Thép Miền Tây",
		BankCode: "VBA", BankAccount: "000033334444", BankHolder: "THEP MIEN TAY"}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'supplier' AND entity_id = $1 AND action = 'update'
		AND field IN ('bank_code', 'bank_account')`, s.ID).Scan(&n); err != nil || n != 2 {
		t.Errorf("nhật ký sửa ngân hàng: %d %v", n, err)
	}
}
