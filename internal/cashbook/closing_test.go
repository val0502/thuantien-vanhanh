package cashbook_test

import (
	"errors"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/cashbook"
)

// specs/009-so-quy câu chuyện 5.1–5.3 [TC-01]: khung chốt có tồn đầu ngày, thu, chi, tồn sổ; lệch khác 0 bắt lý do;
// lưu ghi lần chốt và nhật ký; thu ngân không chốt lại; chủ, quản lý chốt lại (lần cũ còn trong nhật ký).
func TestTC9_5_ChotQuy(t *testing.T) {
	f := newFx(t)
	if err := cashbook.SetOpening(f.ctx, f.tx, f.owner, cashbook.Cash, 10000000, day(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	elec, scrap := f.cat("out", "Điện nước"), f.cat("in", "Bán phế liệu")
	if _, err := cashbook.CreateSlip(f.ctx, f.tx, f.cashier, day(19, 9, 0), cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 1000000, Fund: cashbook.Cash}); err != nil {
		t.Fatal(err)
	}
	if _, err := cashbook.CreateSlip(f.ctx, f.tx, f.cashier, day(20, 9, 0), cashbook.SlipInput{Kind: "in", CategoryID: scrap, Amount: 400000, Fund: cashbook.Cash}); err != nil {
		t.Fatal(err)
	}
	if _, err := cashbook.CreateSlip(f.ctx, f.tx, f.cashier, day(20, 10, 0), cashbook.SlipInput{Kind: "out", CategoryID: elec, Amount: 150000, Fund: cashbook.Cash}); err != nil {
		t.Fatal(err)
	}
	now := day(20, 17, 30)
	sh, err := cashbook.CloseSheet(f.ctx, f.tx, f.cashier, now)
	if err != nil {
		t.Fatal(err)
	}
	if sh.Opening != 9000000 || sh.In != 400000 || sh.Out != 150000 || sh.Book != 9250000 || sh.Closed != nil || !sh.CanClose {
		t.Errorf("khung chốt: %+v", sh)
	}
	_, err = cashbook.Close(f.ctx, f.tx, f.cashier, now, 9200000, " ")
	wantInput(t, err, "lệch không lý do", "lý do")
	_, err = cashbook.Close(f.ctx, f.tx, f.cashier, now, -1, "")
	wantInput(t, err, "đếm âm", "Số đếm")
	c, err := cashbook.Close(f.ctx, f.tx, f.cashier, now, 9200000, "thối nhầm")
	if err != nil {
		t.Fatal(err)
	}
	if c.Book != 9250000 || c.Counted != 9200000 || c.Diff != -50000 || c.Reason != "thối nhầm" || c.ClosedBy != "thungan_quy" || !c.Day.Equal(cashbook.Today(now)) {
		t.Errorf("lần chốt: %+v", c)
	}
	sh, _ = cashbook.CloseSheet(f.ctx, f.tx, f.cashier, day(20, 18, 0))
	if sh.Closed == nil || sh.Closed.Diff != -50000 || sh.CanClose {
		t.Errorf("thu ngân sau khi chốt: %+v", sh)
	}
	_, err = cashbook.Close(f.ctx, f.tx, f.cashier, day(20, 18, 0), 9250000, "")
	wantInput(t, err, "thu ngân chốt lại", "đã chốt")
	if sh, _ := cashbook.CloseSheet(f.ctx, f.tx, f.mgr, day(20, 18, 0)); !sh.CanClose {
		t.Error("quản lý phải chốt lại được")
	}
	c2, err := cashbook.Close(f.ctx, f.tx, f.mgr, day(20, 18, 0), 9250000, "")
	if err != nil || c2.Diff != 0 || c2.ClosedBy != "quanly_quy" {
		t.Errorf("quản lý chốt lại: %+v %v", c2, err)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'cash_closing'`).Scan(&n); err != nil || n != 2 {
		t.Errorf("nhật ký chốt: %d %v", n, err)
	}
	if got, _ := cashbook.TodayClosing(f.ctx, f.tx, day(20, 19, 0)); got == nil || got.Counted != 9250000 {
		t.Errorf("lần chốt hôm nay: %+v", got)
	}
	if got, _ := cashbook.TodayClosing(f.ctx, f.tx, day(21, 8, 0)); got != nil {
		t.Errorf("hôm sau chưa chốt: %+v", got)
	}
	kho, err := auth.CreateUser(f.ctx, f.tx, "thukho_chot", "mat-khau-dai-6", auth.RoleStorekeeper)
	if err != nil {
		t.Fatal(err)
	}
	var fe *auth.ForbiddenError
	if _, err := cashbook.Close(f.ctx, f.tx, kho, day(21, 17, 0), 0, ""); !errors.As(err, &fe) {
		t.Errorf("thủ kho chốt quỹ: %v", err)
	}
}

// 5.4: lịch sử chốt: mỗi ngày trong khoảng (mới trước), ngày không chốt thì trống; chỉ người có Quản lý quỹ.
func TestTC9_5_LichSuChot(t *testing.T) {
	f := newFx(t)
	if _, err := cashbook.Close(f.ctx, f.tx, f.cashier, day(18, 17, 0), 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := cashbook.Close(f.ctx, f.tx, f.cashier, day(20, 17, 0), 100000, "tiền lẻ để quên"); err != nil {
		t.Fatal(err)
	}
	h, err := cashbook.History(f.ctx, f.tx, f.owner, day(18, 0, 0), day(20, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 3 || !h[0].Day.Equal(day(20, 0, 0)) || h[0].Closing == nil || h[0].Closing.Diff != 100000 ||
		h[1].Closing != nil || h[2].Closing == nil || h[2].Closing.Diff != 0 {
		t.Errorf("lịch sử: %+v", h)
	}
	var fe *auth.ForbiddenError
	if _, err := cashbook.History(f.ctx, f.tx, f.cashier, day(18, 0, 0), day(20, 0, 0)); !errors.As(err, &fe) {
		t.Errorf("thu ngân xem lịch sử: %v", err)
	}
	_, err = cashbook.History(f.ctx, f.tx, f.owner, day(20, 0, 0), day(18, 0, 0))
	wantInput(t, err, "ngày ngược", "Từ ngày")
}
