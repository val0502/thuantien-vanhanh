package sales_test

import (
	"testing"

	"thuantien/internal/sales"
)

// Tiêu chí 6.8, đổi hàng: phiếu trả giữ tiền (credit_amount), đơn mới trừ bằng mã phiếu trả; hủy đơn đổi
// thì phiếu trả dùng lại được, tiền phải hoàn không gồm phần đó (FR-042, FR-044 chốt 19/12/2026).

// newOrder: 3 cây SH-3X6-12 giá 200.000 = 600.000, trừ tiền trả hàng theo mã code.
func newOrder(f *fx, code string, cash int64) (*sales.Order, error) {
	ln := f.line("SH-3X6-12", "cây", "3")
	ln.Price = i64(200000)
	return f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}, ReturnCode: code, Cash: cash})
}

func TestUS6_AC8_DoiHang(t *testing.T) {
	f := newFx(t)
	o := sh22(f, 4400000, nil)
	// Trả 5 cây (1.000.000): giữ 500.000 để trừ vào đơn mới, hoàn 500.000 tiền mặt.
	r := f.mustRet(f.owner, o, "5", sales.ReturnInput{RefundCash: 500000, Credit: 500000})
	if r.CreditAmount != 500000 || r.RefundCash != 500000 {
		t.Fatalf("phiếu trả: giữ %d, tiền mặt %d", r.CreditAmount, r.RefundCash)
	}
	if _, err := newOrder(f, "TR999999", 0); err == nil {
		t.Error("mã phiếu trả không có mà được")
	} else {
		wantInputErr(t, err, "mã phiếu trả không có")
	}
	n, err := newOrder(f, " tr000001 ", 100000)
	if err != nil {
		t.Fatal(err)
	}
	got := f.get(n.ID)
	if got.PaidReturnCredit != 500000 || got.ReturnCreditCode != "TR000001" || got.PaidCash != 100000 || got.Debt != 0 {
		t.Errorf("đơn đổi: trừ %d (%s), tiền mặt %d, nợ %d; muốn 500.000 TR000001, 100.000, 0",
			got.PaidReturnCredit, got.ReturnCreditCode, got.PaidCash, got.Debt)
	}
	if _, err := newOrder(f, "TR000001", 0); err == nil {
		t.Error("dùng lại phiếu trả đã dùng mà được")
	} else {
		wantInputErr(t, err, "dùng lại phiếu trả")
	}

	// Hủy đơn đổi: chỉ hoàn 100.000 tiền mặt; phiếu trả dùng lại được.
	c, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, n.ID, sales.CancelInput{Reason: "lập sai", RefundMethod: sales.MethodCash})
	if err != nil {
		t.Fatal(err)
	}
	if c.CancelRefund != 100000 {
		t.Errorf("hủy đơn đổi: phải hoàn %d, muốn 100.000 (không gồm 500.000 tiền trả hàng)", c.CancelRefund)
	}
	m, err := newOrder(f, "TR000001", 100000)
	if err != nil {
		t.Fatalf("dùng lại phiếu trả sau khi hủy đơn đổi: %v", err)
	}
	if m.PaidReturnCredit != 500000 {
		t.Errorf("đơn mới trừ %d, muốn 500.000", m.PaidReturnCredit)
	}

	// Phiếu trả không giữ tiền: không trừ được. Tiền giữ lớn hơn khách cần trả: từ chối.
	plain := f.mustRet(f.owner, o, "1", sales.ReturnInput{})
	if _, err := newOrder(f, plain.Code, 0); err == nil {
		t.Error("phiếu trả không giữ tiền mà trừ được")
	} else {
		wantInputErr(t, err, "phiếu không giữ tiền")
	}
	big := f.mustRet(f.owner, o, "4", sales.ReturnInput{Credit: 800000})
	if _, err := newOrder(f, big.Code, 0); err == nil {
		t.Error("tiền giữ 800.000 lớn hơn khách cần trả 600.000 mà được")
	} else {
		wantInputErr(t, err, "giữ lớn hơn cần trả")
	}
	// Chuyển khoản không vượt phần còn lại sau khi trừ tiền trả hàng.
	if _, err := f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{func() sales.LineInput {
		ln := f.line("SH-3X6-12", "cây", "5")
		ln.Price = i64(200000)
		return ln
	}()}, ReturnCode: big.Code, Transfer: 200001}); err == nil {
		t.Error("chuyển khoản vượt phần còn lại mà được")
	} else {
		wantInputErr(t, err, "chuyển khoản vượt")
	}
}
