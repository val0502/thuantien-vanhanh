package cashbook_test

import (
	"errors"
	"fmt"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/cashbook"
)

func fundAmount(t *testing.T, s *cashbook.Summary, f cashbook.Fund) int64 {
	t.Helper()
	for _, x := range s.Funds {
		if x.Fund == f {
			return x.Amount
		}
	}
	t.Fatalf("không có thẻ quỹ %s", f.Key())
	return 0
}

// specs/009-so-quy câu chuyện 4 [TC-01]: chủ, quản lý chuyển quỹ: mã CQ, quỹ đi chi, quỹ đến thu, tổng không đổi;
// trùng quỹ, số tiền ≤ 0, quỹ thôi dùng hoặc chưa rõ: báo; thu ngân không chuyển; hủy thì cả hai dòng gạch.
func TestTC9_4_ChuyenQuy(t *testing.T) {
	f := newFx(t)
	f.accounts()
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Cash, 8000000, day(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	before, err := cashbook.Balances(f.ctx, f.tx, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	vcb := cashbook.Account(f.acctA.ID)
	tr, err := cashbook.Transfer(f.ctx, f.tx, f.mgr, day(20, 15, 20), cashbook.TransferInput{From: cashbook.Cash, To: vcb, Amount: 5000000, Note: "nộp tiền"})
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Code) != 8 || tr.Code[:2] != "CQ" || tr.FromName != "Tiền mặt" || tr.ToName != f.acctA.Display() || tr.CreatedBy != "quanly_quy" {
		t.Errorf("phiếu chuyển quỹ: %+v", tr)
	}
	after, _ := cashbook.Balances(f.ctx, f.tx, f.owner)
	if fundAmount(t, after, cashbook.Cash) != 3000000 || fundAmount(t, after, vcb) != fundAmount(t, before, vcb)+5000000 || after.Total != before.Total {
		t.Errorf("sau chuyển: %+v, trước %+v", after, before)
	}
	cash := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)})
	bank := f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: vcb, From: day(20, 0, 0), To: day(20, 0, 0)})
	if len(cash.Entries) != 1 || cash.Entries[0].Code != tr.Code || cash.Entries[0].Out() != 5000000 || cash.Entries[0].Kind != "transfer_out" {
		t.Errorf("sổ tiền mặt: %+v", cash.Entries)
	}
	if len(bank.Entries) != 1 || bank.Entries[0].In() != 5000000 || bank.Entries[0].Kind != "transfer_in" {
		t.Errorf("sổ VCB: %+v", bank.Entries)
	}

	for _, c := range []struct {
		what string
		in   cashbook.TransferInput
		msg  string
	}{
		{"trùng quỹ", cashbook.TransferInput{From: vcb, To: vcb, Amount: 1000}, "khác nhau"},
		{"số tiền 0", cashbook.TransferInput{From: cashbook.Cash, To: vcb, Amount: 0}, "Số tiền"},
		{"quỹ đến chưa rõ", cashbook.TransferInput{From: cashbook.Cash, To: cashbook.Unknown, Amount: 1000}, "quỹ"},
		{"tài khoản không có", cashbook.TransferInput{From: cashbook.Cash, To: cashbook.Account(999999), Amount: 1000}, "không có"},
	} {
		_, err := cashbook.Transfer(f.ctx, f.tx, f.owner, day(20, 16, 0), c.in)
		wantInput(t, err, c.what, c.msg)
	}
	if err := bankacct.Deactivate(f.ctx, f.tx, f.owner, f.acctB.ID); err != nil {
		t.Fatal(err)
	}
	_, err = cashbook.Transfer(f.ctx, f.tx, f.owner, day(20, 16, 0), cashbook.TransferInput{From: cashbook.Cash, To: cashbook.Account(f.acctB.ID), Amount: 1000})
	wantInput(t, err, "quỹ đến thôi dùng", "thôi dùng")
	var fe *auth.ForbiddenError
	if _, err := cashbook.Transfer(f.ctx, f.tx, f.cashier, day(20, 16, 0), cashbook.TransferInput{From: cashbook.Cash, To: vcb, Amount: 1000}); !errors.As(err, &fe) {
		t.Errorf("thu ngân chuyển quỹ: %v", err)
	}

	if err := cashbook.Void(f.ctx, f.tx, f.cashier, day(20, 17, 0), tr.Code, "nhầm"); !errors.As(err, &fe) {
		t.Errorf("thu ngân hủy chuyển quỹ: %v", err)
	}
	if err := cashbook.Void(f.ctx, f.tx, f.owner, day(20, 17, 0), tr.Code, "nộp nhầm tài khoản"); err != nil {
		t.Fatal(err)
	}
	got, err := cashbook.GetTransfer(f.ctx, f.tx, tr.Code)
	if err != nil || !got.Voided || got.VoidReason != "nộp nhầm tài khoản" {
		t.Errorf("chuyển quỹ đã hủy: %+v %v", got, err)
	}
	cash = f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: cashbook.Cash, From: day(20, 0, 0), To: day(20, 0, 0)})
	bank = f.load(f.owner, day(20, 18, 0), cashbook.Filter{Fund: vcb, From: day(20, 0, 0), To: day(20, 0, 0)})
	if !cash.Entries[0].Voided || !bank.Entries[0].Voided || cash.Closing != 8000000 || bank.Closing != bank.Opening {
		t.Errorf("sau hủy: tiền mặt %+v, VCB %+v", cash, bank)
	}
	wantInput(t, cashbook.Void(f.ctx, f.tx, f.owner, day(20, 17, 0), tr.Code, "lần hai"), "hủy lại", "đã hủy")
	if _, err := cashbook.GetTransfer(f.ctx, f.tx, "CQ999999"); !errors.Is(err, cashbook.ErrNotFound) {
		t.Errorf("chuyển quỹ không có: %v", err)
	}
}

// specs/009-so-quy câu chuyện 4.4 [TC-01]: tài khoản đã thôi dùng còn tiền, quỹ "chưa rõ tài khoản" còn tiền: chuyển
// đi được sang quỹ đang dùng, tồn về 0; sổ hai bên đúng.
func TestTC9_4_ChuyenDiTuQuyThoiDung(t *testing.T) {
	f := newFx(t)
	f.sell(day(19, 8, 0), 200000, 0, 200000, nil) // trước khi có tài khoản: chưa rõ tài khoản
	f.accounts()
	f.sell(day(20, 8, 0), 300000, 0, 300000, &f.acctB.ID)
	if err := bankacct.Deactivate(f.ctx, f.tx, f.owner, f.acctB.ID); err != nil {
		t.Fatal(err)
	}
	vcb, vba := cashbook.Account(f.acctA.ID), cashbook.Account(f.acctB.ID)
	tr, err := cashbook.Transfer(f.ctx, f.tx, f.mgr, day(20, 9, 0), cashbook.TransferInput{From: vba, To: vcb, Amount: 300000})
	if err != nil {
		t.Fatalf("chuyển đi từ tài khoản thôi dùng: %v", err)
	}
	if tr.FromName != f.acctB.Display() {
		t.Errorf("tên quỹ đi: %q", tr.FromName)
	}
	tu, err := cashbook.Transfer(f.ctx, f.tx, f.mgr, day(20, 9, 30), cashbook.TransferInput{From: cashbook.Unknown, To: vcb, Amount: 200000})
	if err != nil {
		t.Fatalf("chuyển đi từ quỹ chưa rõ: %v", err)
	}
	if tu.FromName == "" || tu.FromName == "Tiền mặt" {
		t.Errorf("tên quỹ chưa rõ: %q", tu.FromName)
	}
	bal, err := cashbook.Balances(f.ctx, f.tx, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	got := map[cashbook.Fund]int64{}
	for _, x := range bal.Funds {
		got[x.Fund] = x.Amount
	}
	if got[vba] != 0 || got[cashbook.Unknown] != 0 || got[vcb] != 500000 || got[cashbook.Cash] != 0 {
		t.Errorf("tồn sau chuyển: %v (muốn thôi dùng 0, chưa rõ 0, VCB 500.000, tiền mặt 0)", got)
	}
	wantRows(t, "chuyển từ chưa rõ", f.entries("fund_transfer", mustID(t, f, tu.Code)),
		fmt.Sprintf("transfer_in 200000 acct:%d", f.acctA.ID), "transfer_out -200000 unknown")
}

func mustID(t *testing.T, f *fx, code string) int64 {
	t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM fund_transfers WHERE code = $1`, code).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
