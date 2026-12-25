package sales_test

import (
	"strings"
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

func (f *fx) cardOf(orderCode string) *delivery.Card {
	for _, col := range f.board().Cols {
		for i := range col.Cards {
			if col.Cards[i].OrderCode == orderCode {
				return &col.Cards[i]
			}
		}
	}
	return nil
}

func goneLog(f *fx, trip int64) string {
	tr, err := delivery.Get(f.ctx, f.tx, trip)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, r := range tr.Log {
		if r.Field == "goods_gone" {
			return r.NewText()
		}
	}
	return ""
}

// FR-214, quyết định 24: thẻ ghi hàng còn phải giao; trả hết (nút Khách không lấy hay phiếu đổi trả thường) thì rời
// bảng, nhật ký chuyến ghi lý do; đã giao rồi mới trả thì thẻ Đã giao hôm nay vẫn còn.
func TestGH6_TraHetRoiBang(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	o1 := f.sellShip(a.ID, giao, 2, time.Time{}, 0)
	f.mustRet(f.owner, o1, "1", sales.ReturnInput{})
	if c := f.cardOf(o1.Code); c == nil || len(c.Goods) != 1 {
		t.Fatalf("trả một dòng: thẻ %+v, muốn còn 1 dòng hàng", c)
	}
	if _, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o1.ID, sales.ReturnInput{Lines: []sales.ReturnLineInput{{SaleLineID: o1.Lines[1].ID, Qty: rat("1")}}}); err != nil {
		t.Fatal(err)
	}
	if c := f.cardOf(o1.Code); c != nil {
		t.Errorf("trả hết bằng phiếu thường mà thẻ còn: %+v", c)
	}
	if l := goneLog(f, f.tripOf(o1.ID)); !strings.Contains(l, "Đã trả hết hàng") {
		t.Errorf("nhật ký chuyến: %q", l)
	}
	o2 := f.sellShip(a.ID, giao, 1, time.Time{}, 0)
	if _, err := f.noTake(o2.ID, sales.NoTakeInput{Reason: "khách mua chỗ khác", Refund: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	if f.cardOf(o2.Code) != nil {
		t.Error("Khách không lấy mà thẻ còn")
	}
	if l := goneLog(f, f.tripOf(o2.ID)); !strings.Contains(l, "Khách không lấy") || !strings.Contains(l, "khách mua chỗ khác") {
		t.Errorf("nhật ký chuyến Khách không lấy: %q", l)
	}
	// Đổi hàng: thẻ ghi hàng mới.
	o3 := f.sellShip(a.ID, giao, 1, time.Time{}, 0)
	f.mustRet(f.owner, o3, "1", sales.ReturnInput{NewLines: []sales.LineInput{f.newLine("3", 100000)}})
	if c := f.cardOf(o3.Code); c == nil || len(c.Goods) != 1 || !strings.Contains(c.Goods[0], "· 3 cây") {
		t.Errorf("đổi hàng: thẻ %+v, muốn 1 dòng 3 cây", c)
	}
	// Đã giao rồi mới trả hết: vẫn ở Đã giao hôm nay (không có gì phải giao nữa, chuyến đã đi thật).
	o4 := f.sellShip(a.ID, giao, 1, time.Time{}, 0)
	tr4 := f.tripOf(o4.ID)
	v, tai := f.mkVehicle("67C-1"), f.mkCourier("Tài")
	if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, tr4, delivery.AssignInput{VehicleID: &v, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	for _, st := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}, {"on_road", "delivered"}} {
		if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, tr4, st[0], st[1]); err != nil {
			t.Fatal(err)
		}
	}
	f.mustRet(f.owner, o4, "1", sales.ReturnInput{})
	if c := f.cardOf(o4.Code); c == nil || c.Step != "delivered" {
		t.Errorf("đã giao rồi mới trả: thẻ %+v, muốn còn ở Đã giao hôm nay", c)
	}
	if l := goneLog(f, tr4); l != "" {
		t.Errorf("đã giao rồi mới trả mà nhật ký ghi %q", l)
	}
}
