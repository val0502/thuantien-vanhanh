package sales_test

import (
	"strings"
	"testing"
	"time"

	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Câu chuyện 2 của specs/004-giao-hang: bảng 4 cột trang Chờ giao (tiêu chí 2.1, 2.2, 2.8, 2.9; R3, R8) [GH-02].
// Đặt ở gói sales vì cần danh mục hàng mẫu và luồng thanh toán thật. f.now = 18/12/2026 9:30.

func (f *fx) tripOf(orderID int64) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM delivery_trips WHERE order_id = $1`, orderID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) board() *delivery.Board {
	f.t.Helper()
	b, err := delivery.GetBoard(f.ctx, f.tx, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

func (f *fx) version() string {
	f.t.Helper()
	v, err := delivery.Version(f.ctx, f.tx)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func cardCodes(cards []delivery.Card) string {
	var out []string
	for _, c := range cards {
		out = append(out, c.OrderCode)
	}
	return strings.Join(out, ",")
}

// sellShip bán n dòng SH-3X6-12 (209.000/cây) có giao in, ngày bán on (zero = hôm nay), trả cash.
func (f *fx) sellShip(cust int64, in sales.ShippingInput, n int, on time.Time, cash int64) *sales.Order {
	f.t.Helper()
	d := f.newDraft(f.staff)
	for i := 0; i < n; i++ {
		f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	}
	if cust != 0 {
		if err := f.setCust(d.ID, cust); err != nil {
			f.t.Fatal(err)
		}
	}
	if !on.IsZero() {
		if err := sales.SetDraftSaleDate(f.ctx, f.tx, f.staff, f.now, d.ID, on); err != nil {
			f.t.Fatal(err)
		}
	}
	f.mustShip(d.ID, in)
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: cash})
	if err != nil {
		f.t.Fatal(err)
	}
	return o
}

func TestGH2_1_Bang4Cot(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	v0 := f.version()
	// o1: hôm nay, 4 dòng, còn nợ; o2: Xe ngoài, giao 20/12; o3: đơn lùi ngày 16/12 (trễ); o4: hôm nay, lập sau o1.
	o1 := f.sellShip(a.ID, giao, 4, time.Time{}, 500000)
	if f.version() == v0 {
		t.Error("đơn giao mới mà phiên bản không đổi")
	}
	f.now = f.now.Add(time.Minute)
	out := giao
	out.Method, out.Date, out.Carrier = "outside", day(12, 20), "Anh Tám"
	o2 := f.sellShip(0, out, 1, time.Time{}, 209000)
	f.now = f.now.Add(time.Minute)
	o3 := f.sellShip(a.ID, giao, 1, day(12, 16), 209000)
	f.now = f.now.Add(time.Minute)
	o4 := f.sellShip(a.ID, giao, 1, time.Time{}, 209000)
	f.sellOn(f.staff, time.Time{}) // bán tại quầy: không lên bảng

	b := f.board()
	if len(b.Cols) != 4 || b.Cols[0].Label != "Chờ soạn" || b.Cols[1].Label != "Đã soạn" || b.Cols[2].Label != "Đang giao" || b.Cols[3].Label != "Đã giao hôm nay" {
		t.Fatalf("cột: %+v", b.Cols)
	}
	// 2.2: ngày giao sớm trước, cùng ngày thì đơn lập trước.
	if got, want := cardCodes(b.Cols[0].Cards), strings.Join([]string{o3.Code, o1.Code, o4.Code, o2.Code}, ","); got != want {
		t.Errorf("Chờ soạn: %s, muốn %s", got, want)
	}
	cards := map[string]delivery.Card{}
	for _, c := range b.Cols[0].Cards {
		cards[c.OrderCode] = c
	}
	c1 := cards[o1.Code]
	if c1.ShowDate || c1.Late || c1.Address != giao.Address || c1.Receiver != "Chị B" || c1.Phone != giao.Phone ||
		c1.Customer != a.Code+" Chủ nhà A" || len(c1.Goods) != 3 || c1.More != 1 || c1.Debt != 4*209000-500000 {
		t.Errorf("thẻ o1: %+v", c1)
	}
	if !strings.Contains(c1.Goods[0], "· 1 cây") {
		t.Errorf("tóm tắt hàng: %q", c1.Goods)
	}
	if c := cards[o2.Code]; !c.ShowDate || c.Late || c.Customer != "Khách lẻ" || c.Method != "outside" || c.Carrier != "Anh Tám" || c.Debt != 0 {
		t.Errorf("thẻ o2: %+v", c)
	}
	if c := cards[o3.Code]; !c.ShowDate || !c.Late {
		t.Errorf("thẻ o3 (trễ): %+v", c)
	}
	// Phiếu thu: Còn nợ đổi, phiếu bản đổi.
	v1 := f.version()
	if v := f.version(); v != v1 {
		t.Error("phiên bản đổi khi không có gì đổi")
	}
	if _, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o1.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 100000}); err != nil {
		t.Fatal(err)
	}
	if f.version() == v1 {
		t.Error("phiếu thu mà phiên bản không đổi")
	}
	for _, c := range f.board().Cols[0].Cards {
		if c.OrderCode == o1.Code && c.Debt != 4*209000-600000 {
			t.Errorf("còn nợ sau phiếu thu: %d", c.Debt)
		}
	}
	// 2.9: đơn hủy rời bảng.
	v2 := f.version()
	if _, err := sales.Cancel(f.ctx, f.tx, f.owner, f.now, o4.ID, sales.CancelInput{Reason: "khách đổi ý", RefundMethod: sales.MethodCash}); err != nil {
		t.Fatal(err)
	}
	if f.version() == v2 {
		t.Error("hủy đơn mà phiên bản không đổi")
	}
	if got := cardCodes(f.board().Cols[0].Cards); strings.Contains(got, o4.Code) {
		t.Errorf("đơn hủy còn trên bảng: %s", got)
	}
}

func TestGH2_8_DaGiaoHomNay(t *testing.T) {
	f := newFx(t)
	vn := time.FixedZone("ICT", 7*3600)
	f.now = time.Date(2026, 12, 17, 23, 30, 0, 0, vn) // hôm qua 23:30 giờ Việt Nam
	back := giao
	o1 := f.sellShip(0, back, 1, time.Time{}, 209000)
	v, tai := f.mkVehicle("67C-1"), f.mkCourier("Tài")
	t1 := f.tripOf(o1.ID)
	f.drive(t1, v, tai)
	if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, t1, "on_road", "delivered"); err != nil {
		t.Fatal(err)
	}
	f.now = time.Date(2026, 12, 18, 0, 10, 0, 0, vn)
	o2 := f.sellShip(0, giao, 1, time.Time{}, 209000)
	t2 := f.tripOf(o2.ID)
	f.drive(t2, v, tai)
	if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, t2, "on_road", "delivered"); err != nil {
		t.Fatal(err)
	}
	b := f.board()
	if got := cardCodes(b.Cols[3].Cards); got != o2.Code {
		t.Errorf("Đã giao hôm nay: %q, muốn chỉ %s (đơn giao 23:30 hôm qua không hiện)", got, o2.Code)
	}
	if c := b.Cols[3].Cards[0]; !c.NotSigned || c.NeedFee || c.Vehicle != "67C-1 Xe tải nhỏ" || c.Driver != "Tài" {
		t.Errorf("thẻ đã giao: %+v", c)
	}
}

// 3.4: hai chuyến Đang giao cùng xe ghi "cùng xe với"; 3.2: Xe ngoài đã giao chưa ghi Xe thu có nhãn.
func TestGH3_4_CungXe(t *testing.T) {
	f := newFx(t)
	v, tai, hau := f.mkVehicle("67C-1"), f.mkCourier("Tài"), f.mkCourier("Hậu")
	o1 := f.sellShip(0, giao, 1, time.Time{}, 209000)
	o2 := f.sellShip(0, giao, 1, time.Time{}, 209000)
	o3 := f.sellShip(0, giao, 1, time.Time{}, 209000)
	f.drive(f.tripOf(o1.ID), v, tai)
	f.drive(f.tripOf(o2.ID), v, hau)
	out := giao
	out.Method, out.Carrier = "outside", "Chú Bảy"
	o4 := f.sellShip(0, out, 1, time.Time{}, 209000)
	t4 := f.tripOf(o4.ID)
	for _, s := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}, {"on_road", "delivered"}} {
		if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, t4, s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	b := f.board()
	road := map[string]delivery.Card{}
	for _, c := range b.Cols[2].Cards {
		road[c.OrderCode] = c
	}
	if strings.Join(road[o1.Code].SameCar, ",") != o2.Code || strings.Join(road[o2.Code].SameCar, ",") != o1.Code {
		t.Errorf("cùng xe: %+v", road)
	}
	if got := cardCodes(b.Cols[0].Cards); got != o3.Code {
		t.Errorf("Chờ soạn: %s", got)
	}
	if c := b.Cols[3].Cards[0]; c.OrderCode != o4.Code || !c.NeedFee {
		t.Errorf("Xe ngoài chưa ghi Xe thu: %+v", c)
	}
}

func (f *fx) mkVehicle(plate string) int64 {
	f.t.Helper()
	v, err := delivery.CreateVehicle(f.ctx, f.tx, f.owner, delivery.VehicleInput{Plate: plate, Name: "Xe tải nhỏ", Active: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return v.ID
}

func (f *fx) mkCourier(name string) int64 {
	f.t.Helper()
	c, err := delivery.CreateCourier(f.ctx, f.tx, f.owner, delivery.CourierInput{Name: name, Active: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return c.ID
}

// drive: gán xe v, tài xế d, Đã soạn, Xe đi.
func (f *fx) drive(trip, v, d int64) {
	f.t.Helper()
	if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, trip, delivery.AssignInput{VehicleID: &v, DriverID: &d}); err != nil {
		f.t.Fatal(err)
	}
	for _, s := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}} {
		if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, trip, s[0], s[1]); err != nil {
			f.t.Fatal(err)
		}
	}
}
