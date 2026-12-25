package sales_test

import (
	"testing"
	"time"

	"thuantien/internal/delivery"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
)

func (f *fx) noTake(id int64, in sales.NoTakeInput) (*sales.Return, error) {
	return sales.NoTake(f.ctx, f.tx, f.staff, f.now, id, in)
}

// Câu chuyện 6 tiêu chí 5, 6, 8 (quyết định 19, 23): phiếu đổi trả toàn bộ, lý do bắt buộc, không phí, thu ngân
// bấm được dù thiết lập "chỉ chủ trả hàng"; bấm lần hai báo đã trả hết.
func TestGH6_5_KhachKhongLay(t *testing.T) {
	f := newFx(t)
	f.set(settings.KeyReturnFeePct, "10")            // phí trả hàng thường 10%: nút này không tính
	f.set(settings.KeyReturnWho, "owner")            // chỉ chủ trả hàng: nút này thu ngân vẫn bấm được
	o := f.sellShip(0, giao, 2, time.Time{}, 418000) // khách lẻ trả đủ
	_, err := f.noTake(o.ID, sales.NoTakeInput{Reason: "  ", Refund: sales.MethodCash})
	wantInputError(t, "không lý do", err, "lý do")
	r, err := f.noTake(o.ID, sales.NoTakeInput{Reason: "khách mua chỗ khác", Refund: sales.MethodTransfer})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 2 || r.FeeAmount != 0 || r.RefundTotal != 418000 || r.RefundTransfer != 418000 || r.RefundCash != 0 || r.Reason != "khách mua chỗ khác" {
		t.Errorf("phiếu: %d dòng, phí %d, tiền trả %d, hoàn CK %d, TM %d, lý do %q", len(r.Lines), r.FeeAmount, r.RefundTotal, r.RefundTransfer, r.RefundCash, r.Reason)
	}
	if g := f.get(o.ID); g.Status != sales.StatusCompleted || len(g.Returns) != 1 {
		t.Errorf("đơn sau Khách không lấy: %s, %d phiếu", g.Status, len(g.Returns))
	}
	_, err = f.noTake(o.ID, sales.NoTakeInput{Reason: "bấm lần hai", Refund: sales.MethodCash})
	wantInputError(t, "bấm lần hai", err, "đã trả hết hàng")
	if g := f.get(o.ID); len(g.Returns) != 1 {
		t.Errorf("bấm hai lần ra %d phiếu", len(g.Returns))
	}
}

// Khách đang nợ: tiền trả trừ vào nợ trước, không hoàn tiền; tiền hoàn tiền mặt mặc định đúng số đã trả.
func TestGH6_5_TienHoan(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	owe := f.sellShip(a.ID, giao, 1, time.Time{}, 0)
	r, err := f.noTake(owe.ID, sales.NoTakeInput{Reason: "khách hoãn công trình", Refund: sales.MethodCash})
	if err != nil {
		t.Fatal(err)
	}
	if r.AppliedToDebt != 209000 || r.RefundCash != 0 || r.RefundTransfer != 0 {
		t.Errorf("khách nợ: trừ nợ %d, hoàn TM %d, CK %d; muốn trừ nợ 209.000", r.AppliedToDebt, r.RefundCash, r.RefundTransfer)
	}
	part := f.sellShip(a.ID, giao, 2, time.Time{}, 100000) // trả 100.000, nợ 318.000
	r, err = f.noTake(part.ID, sales.NoTakeInput{Reason: "đổi ý", Refund: sales.MethodCash})
	if err != nil {
		t.Fatal(err)
	}
	if r.AppliedToDebt != 318000 || r.RefundCash != 100000 {
		t.Errorf("trả một phần: trừ nợ %d, hoàn TM %d; muốn 318.000, 100.000", r.AppliedToDebt, r.RefundCash)
	}
	_, err = f.noTake(f.sellShip(a.ID, giao, 1, time.Time{}, 209000).ID, sales.NoTakeInput{Reason: "x", Refund: "bitcoin"})
	wantInputError(t, "cách hoàn sai", err, "Cách hoàn")
}

// Hàng còn phải giao gồm hàng đổi mới của phiếu trước, trừ hàng đã trả; quá số ngày được trả vẫn được.
func TestGH6_5_ConLaiVaQuaHan(t *testing.T) {
	f := newFx(t)
	f.set(settings.KeyReturnDays, "1")
	f.set(settings.KeyBackdateDays, "30")
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	o := f.sellShip(a.ID, giao, 2, day(12, 10), 418000) // bán 10/12, hôm nay 18/12: quá 1 ngày được trả
	f.mustRet(f.owner, o, "1", sales.ReturnInput{Reason: "đổi loại", NewLines: []sales.LineInput{f.newLine("3", 100000)}})
	r, err := f.noTake(o.ID, sales.NoTakeInput{Reason: "khách không lấy", Refund: sales.MethodCash})
	if err != nil {
		t.Fatalf("quá hạn trả mà nút Khách không lấy bị chặn: %v", err)
	}
	// Còn: dòng 2 của đơn (1 cây) và 3 cây hàng đổi mới; dòng 1 đã trả.
	var qty []string
	for _, l := range r.Lines {
		qty = append(qty, l.Qty.FloatString(0))
	}
	if len(r.Lines) != 2 || r.FeeAmount != 0 {
		t.Errorf("trả %v (%d dòng, phí %d), muốn 2 dòng: 1 cây của đơn, 3 cây hàng đổi", qty, len(r.Lines), r.FeeAmount)
	}
	if _, err := f.noTake(o.ID, sales.NoTakeInput{Reason: "lần hai", Refund: sales.MethodCash}); err == nil {
		t.Error("đã trả hết mà vẫn lập phiếu")
	}
}

// Tiêu chí 6.7: chỉ ở Chờ soạn, Đã soạn; đơn không giao không có nút.
func TestGH6_7_ChiTruocKhiXeDi(t *testing.T) {
	f := newFx(t)
	v, tai := f.mkVehicle("67C-1"), f.mkCourier("Tài")
	o := f.sellShip(0, giao, 1, time.Time{}, 209000)
	tr := f.tripOf(o.ID)
	if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, tr, delivery.AssignInput{VehicleID: &v, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, tr, "waiting", "prepared"); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, tr, "prepared", "on_road"); err != nil {
		t.Fatal(err)
	}
	_, err := f.noTake(o.ID, sales.NoTakeInput{Reason: "khách gọi", Refund: sales.MethodCash})
	wantInputError(t, "đang giao", err, "Xe đã đi")
	counter := f.sellOn(f.staff, time.Time{})
	_, err = f.noTake(counter.ID, sales.NoTakeInput{Reason: "x", Refund: sales.MethodCash})
	wantInputError(t, "đơn không giao", err, "không giao")
}
