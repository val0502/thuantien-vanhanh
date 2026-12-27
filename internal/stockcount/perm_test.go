package stockcount_test

import (
	"errors"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/stockcount"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 3.6, FR-504: lập phiếu kiểm, nhập số đếm, gửi, bỏ phiếu cần Lập phiếu
// kiểm (Thu ngân không có); duyệt, trả lại cần Duyệt phiếu kiểm (Thủ kho không có).
func TestQT3_6_QuyenKiemKho(t *testing.T) {
	f := newFx(t)
	cashier, err := auth.CreateUser(f.ctx, f.tx, "tn_kiem", "mat-khau-dai-3", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := func(what string, err error) {
		t.Helper()
		var fe *auth.ForbiddenError
		if !errors.As(err, &fe) {
			t.Errorf("%s: muốn ForbiddenError, được %v", what, err)
		}
	}
	ids := []int64{f.prod("GACH-1580-POR").ID}
	_, err = stockcount.Start(f.ctx, f.tx, cashier, f.now, stockcount.StartInput{ProductIDs: ids})
	forbidden("Thu ngân lập phiếu kiểm", err)

	c, err := stockcount.Start(f.ctx, f.tx, f.staff, f.now, stockcount.StartInput{ProductIDs: ids})
	if err != nil {
		t.Fatalf("Thủ kho lập phiếu kiểm: %v", err)
	}
	forbidden("Thu ngân thêm hàng", stockcount.AddLines(f.ctx, f.tx, cashier, c.ID, []int64{f.prod("SH-2X4-12").ID}))
	l := c.Lines[0]
	forbidden("Thu ngân nhập số đếm", stockcount.SetLine(f.ctx, f.tx, cashier, c.ID, l.ID, stockcount.LineInput{Qty: rat("1"), UnitID: l.Units[0].ID, Reason: "đếm"}))
	forbidden("Thu ngân gửi", stockcount.Send(f.ctx, f.tx, cashier, f.now, c.ID))
	forbidden("Thu ngân bỏ phiếu", stockcount.Drop(f.ctx, f.tx, cashier, c.ID))
	forbidden("Thủ kho duyệt", stockcount.Approve(f.ctx, f.tx, f.staff, f.now, c.ID))
	if err := stockcount.Drop(f.ctx, f.tx, f.staff, c.ID); err != nil {
		t.Errorf("Thủ kho bỏ phiếu: %v", err)
	}
}
