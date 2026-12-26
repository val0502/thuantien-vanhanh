package booking_test

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"thuantien/internal/booking"
	"thuantien/internal/sales"
)

// Review T022: đơn đặt giao hết (không còn phần ở Đơn đặt, Soạn hàng, Đang giao) thì đóng (done), không còn ở danh
// sách đơn đặt đang mở; thẻ đã giao vẫn ghi liên ký, lùi được; lùi thì đơn mở lại [BH-06].
func TestDD4_GiaoHetDongDon(t *testing.T) {
	f := newFx(t)
	b, p := f.readyBooking()
	f.goRun(p)
	if got, _ := booking.Get(f.ctx, f.tx, b.ID); got.Status != "open" {
		t.Fatalf("đang giao mà đơn %s", got.Status)
	}
	if err := f.deliver(p); err != nil {
		t.Fatal(err)
	}
	got, _ := booking.Get(f.ctx, f.tx, b.ID)
	if got.Status != "done" {
		t.Fatalf("giao hết mà đơn %s", got.Status)
	}
	open, _, err := booking.OpenList(f.ctx, f.tx, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range open {
		if o.ID == b.ID {
			t.Error("đơn giao hết còn ở danh sách đơn đặt đang mở")
		}
	}
	// Đơn đã đóng: thẻ đã giao vẫn ghi liên ký, lùi được; lùi thì đơn mở lại; giao lại thì đóng lại.
	cur := f.part(p.ID)
	if err := booking.Sign(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); err != nil {
		t.Fatalf("liên ký sau khi đơn đóng: %v", err)
	}
	cur = f.part(p.ID)
	if err := booking.BackDone(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); err != nil {
		t.Fatalf("lùi thẻ đã giao của đơn đã đóng: %v", err)
	}
	if got, _ := booking.Get(f.ctx, f.tx, b.ID); got.Status != "open" {
		t.Errorf("lùi mà đơn vẫn %s", got.Status)
	}
	if err := f.deliver(f.part(p.ID)); err != nil {
		t.Fatal(err)
	}
	if got, _ := booking.Get(f.ctx, f.tx, b.ID); got.Status != "done" {
		t.Errorf("giao lại mà đơn %s", got.Status)
	}
	// Đơn đóng vì Khách không lấy: thẻ không thao tác được nữa.
	nb, np := f.readyBooking()
	nbk, _ := booking.Get(f.ctx, f.tx, nb.ID)
	if err := booking.NoTake(f.ctx, f.tx, f.owner, f.now, nb.ID, nbk.Version, booking.NoTakeInput{Reason: "mua chỗ khác"}); err != nil {
		t.Fatal(err)
	}
	var ie *booking.InputError
	if cur := f.part(np.ID); cur.Col != "gone" {
		if err := booking.Back(f.ctx, f.tx, f.owner, f.now, cur.ID, cur.Version); !errors.As(err, &ie) {
			t.Errorf("thẻ của đơn khách không lấy: %v", err)
		}
	}
}

// Hẹn lấy: khách lấy hết thì đơn đóng.
func TestDD4_KhachLayHetDongDon(t *testing.T) {
	f := newFx(t)
	hp := f.pickupPart()
	if _, err := booking.Pickup(f.ctx, f.tx, f.owner, f.now, hp.ID, hp.Version, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := booking.Get(f.ctx, f.tx, hp.BookingID); got.Status != "done" {
		t.Errorf("khách lấy hết mà đơn %s", got.Status)
	}
}

// Review T022: khách đã trả nợ hóa đơn phần bằng phiếu thu thường (trang đơn hàng) thì phiếu thu đơn đặt không thu
// quá số còn phải trả cả đơn [BH-06, HD-01].
func TestDD5_PhieuThuSauPhieuThuHoaDon(t *testing.T) {
	f := newFx(t)
	b, p := f.readyBooking()
	f.goRun(p)
	if err := f.deliver(p); err != nil {
		t.Fatal(err)
	}
	o := f.order(*f.part(p.ID).SaleOrderID)
	if o.Debt != b.AmountDue || o.Debt < 2000 {
		t.Fatalf("nợ hóa đơn phần %d, đơn đặt %d", o.Debt, b.AmountDue)
	}
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.owner, f.now, o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: o.Debt - 1000}); err != nil {
		t.Fatal(err)
	}
	// Thẻ trên bảng (Xong hôm nay) và khối Tiền cũng trừ phiếu thu thường: còn nợ 1.000.
	for _, c := range allCards(col(f.board(), booking.ColDone)) {
		if c.PartID == p.ID && c.Debt != 1000 {
			t.Errorf("thẻ còn nợ %d, muốn 1.000", c.Debt)
		}
	}
	if m, err := booking.GetMoney(f.ctx, f.tx, b.ID); err != nil || m.Other != o.Debt-1000 {
		t.Errorf("khối Tiền: khách trả cách khác %+v %v", m, err)
	}
	var ie *booking.InputError
	cur := f.booking(b.ID)
	if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, booking.PayInput{Amount: 1001, Method: sales.MethodCash}); !errors.As(err, &ie) {
		t.Fatalf("thu quá số còn nợ: %v", err)
	}
	if _, err := booking.Pay(f.ctx, f.tx, f.owner, f.now, b.ID, cur.Version, booking.PayInput{Amount: 1000, Method: sales.MethodCash}); err != nil {
		t.Fatalf("thu đúng số còn nợ: %v", err)
	}
	if o = f.order(o.ID); o.Debt != 0 {
		t.Errorf("thu đủ mà hóa đơn còn nợ %d", o.Debt)
	}
}

// Review T022: hóa đơn phần không hủy ở trang đơn hàng (sales.Cancel); dùng Lùi chuyến, Lùi, Giao thiếu trên trang
// Chờ giao để thẻ và hóa đơn khớp nhau [BH-06].
func TestDD4_KhongHuyHoaDonPhanTrucTiep(t *testing.T) {
	f := newFx(t)
	_, p := f.readyBooking()
	f.goRun(p)
	id := *f.part(p.ID).SaleOrderID
	var ie *sales.InputError
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, id, sales.CancelInput{Reason: "nhầm"}); !errors.As(err, &ie) || !strings.Contains(ie.Error(), "Chờ giao") {
		t.Fatalf("hủy hóa đơn phần: %v", err)
	}
	if o := f.order(id); o.Status == sales.StatusCancelled {
		t.Error("hóa đơn phần đã bị hủy")
	}
}

// Review T022 (bảng chỉ đọc thẻ đang hiện): thẻ giao xong hôm trước không hiện; phần gốc còn lại vẫn ghi "phần 1" (đơn vẫn có hai phần).
func TestDD6_BangKhongDocTheCu(t *testing.T) {
	f := newFx(t)
	b, sat, _, p := f.bigBooking()
	moved, err := f.move(p, booking.ColPrep, map[int64]*big.Rat{sat: big.NewRat(1, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if err := booking.Ready(f.ctx, f.tx, f.owner, f.now, moved.ID, moved.Version); err != nil {
		t.Fatal(err)
	}
	f.goRun(f.part(moved.ID))
	cur := f.part(moved.ID)
	if err := booking.Deliver(f.ctx, f.tx, f.owner, f.now.Add(-24*time.Hour), cur.ID, cur.Version); err != nil {
		t.Fatal(err)
	}
	bd := f.board()
	if hasPart(allCards(col(bd, booking.ColDone)), moved.ID) {
		t.Error("thẻ giao hôm qua còn ở Xong hôm nay")
	}
	var rest *booking.Card
	for _, c := range allCards(col(bd, booking.ColOrder)) {
		if c.BookingID == b.ID {
			c := c
			rest = &c
		}
	}
	if rest == nil || rest.PartLabel != "phần 1" {
		t.Fatalf("phần còn lại ở Đơn đặt: %+v", rest)
	}
}
