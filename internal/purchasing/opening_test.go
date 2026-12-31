package purchasing_test

import (
	"errors"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/purchasing"
)

// specs/011-chuyen-du-lieu T7 (QT-04): nợ đầu kỳ nhà cung cấp: chủ nhập một khoản có ngày; vào công nợ NCC như phiếu
// nhập còn nợ, trả bằng phiếu chi trả NCC; mỗi NCC một khoản.
func TestQT11_T7_NoDauKyNCC(t *testing.T) {
	f := newFx(t)
	s := f.supplier("NCC thử")
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local)
	if _, err := purchasing.CreateOpening(f.ctx, f.tx, f.staff, f.now, s.ID, day, 5000000, ""); !errors.As(err, new(*auth.ForbiddenError)) {
		t.Errorf("quản lý nhập nợ đầu kỳ: %v, muốn bị chặn (chỉ chủ)", err)
	}
	wantInputErr(t, mustErr(purchasing.CreateOpening(f.ctx, f.tx, f.owner, f.now, s.ID, day, 0, "")), "lớn hơn 0")
	wantInputErr(t, mustErr(purchasing.CreateOpening(f.ctx, f.tx, f.owner, f.now, s.ID, time.Time{}, 1000, "")), "ngày")
	p, err := purchasing.CreateOpening(f.ctx, f.tx, f.owner, f.now, s.ID, day, 5000000, "nợ theo sổ")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Opening || p.Debt != 5000000 || len(p.Lines) != 0 || p.FreightTotal != 0 || p.ReceivedOn.Format("2006-01-02") != "2026-12-31" || p.Note != "nợ theo sổ" {
		t.Errorf("nợ đầu kỳ: %+v", p)
	}
	wantInputErr(t, mustErr(purchasing.CreateOpening(f.ctx, f.tx, f.owner, f.now, s.ID, day, 1000, "")), "đã có nợ đầu kỳ")
	ds, err := purchasing.SupplierDebts(f.ctx, f.tx)
	if err != nil || len(ds) != 1 || ds[0].ID != s.ID || ds[0].Debt != 5000000 {
		t.Fatalf("công nợ NCC: %+v %v", ds, err)
	}
	if _, err := purchasing.Pay(f.ctx, f.tx, f.owner, f.now, purchasing.PayInput{SupplierID: s.ID, Amount: 2000000, Method: "cash"}); err != nil {
		t.Fatal(err)
	}
	if got := f.debt(p.ID); got != 3000000 {
		t.Errorf("còn nợ sau khi trả 2.000.000: %d", got)
	}
}

func mustErr[T any](_ T, err error) error { return err }
