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
	v, err := delivery.Version(f.ctx, f.tx, f.now)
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

// sellShip bán n dòng SH-3X6-12 (209.000/cây) có giao in, ngày bán on (zero = hôm nay), trả cash: đơn giao kiểu
// bản 0.5.0 (legacyPay; 005 FR-317).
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
	o, err := f.legacyPay(f.staff, d.ID, sales.Payment{Cash: cash})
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
	if len(b.Cols) != 4 || b.Cols[0].Label != "Chờ soạn" || b.Cols[1].Label != "Đã soạn" || b.Cols[2].Label != "Đang giao" || b.Cols[3].Label != "Xong hôm nay" {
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
	if c1.ShowDate || c1.Late || c1.Address != giao.Address || c1.Receiver != "" || c1.Phone != giao.Phone ||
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

// Tiêu chí 2.7, R7, quyết định 11: phiếu thu lập từ khung chi tiết chuyến ghi chuyến (biết người giao); chuyến của
// đơn khác bị chặn; không có chuyến thì như cũ.
func TestGH2_7_PhieuThuGhiChuyen(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	o1 := f.sellShip(a.ID, giao, 1, time.Time{}, 100000)
	o2 := f.sellShip(a.ID, giao, 1, time.Time{}, 100000)
	t1, t2 := f.tripOf(o1.ID), f.tripOf(o2.ID)
	v, tai, hau := f.mkVehicle("67C-1"), f.mkCourier("Tài"), f.mkCourier("Hậu")
	if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, t1, delivery.AssignInput{VehicleID: &v, DriverID: &tai, Helpers: []int64{hau}}); err != nil {
		t.Fatal(err)
	}
	_, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o1.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 10000, TripID: &t2})
	wantInputErr(t, err, "chuyến của đơn khác")
	r, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o1.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 10000, TripID: &t1})
	if err != nil {
		t.Fatal(err)
	}
	var trip *int64
	f.tx.QueryRow(f.ctx, `SELECT trip_id FROM receipts WHERE id = $1`, r.ID).Scan(&trip)
	if trip == nil || *trip != t1 {
		t.Errorf("phiếu thu ghi chuyến %v, muốn %d", trip, t1)
	}
	r2, err := sales.AddReceipt(f.ctx, f.tx, f.staff, f.now, o2.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: 5000})
	if err != nil {
		t.Fatal(err)
	}
	f.tx.QueryRow(f.ctx, `SELECT trip_id FROM receipts WHERE id = $1`, r2.ID).Scan(&trip)
	if trip != nil {
		t.Errorf("phiếu thu thường mà có chuyến %d", *trip)
	}
	// Phiếu thu ghi thêm người giao của chuyến (quyết định 11): tài xế; phiếu thường thì không.
	if got := f.get(o1.ID).Receipts[0].Courier; got != "Tài" {
		t.Errorf("phiếu thu ghi người giao %q, muốn Tài", got)
	}
	if got := f.get(o2.ID).Receipts[0].Courier; got != "" {
		t.Errorf("phiếu thu thường ghi người giao %q", got)
	}
}

// Câu chuyện 5: lọc đơn giao ở trang Đơn hàng (tiêu chí 5.1, 5.3). Mã mới nhất trước.
func TestGH5_LocGiaoHang(t *testing.T) {
	f := newFx(t)
	v1, v2 := f.mkVehicle("67C-1"), f.mkVehicle("67C-2")
	tai, hau := f.mkCourier("Tài"), f.mkCourier("Hậu")
	o1 := f.sellShip(0, giao, 1, time.Time{}, 209000) // Tài lái xe 1, Hậu phụ; Đã giao, chưa liên ký
	o2 := f.sellShip(0, giao, 1, time.Time{}, 209000) // Hậu lái xe 2, Tài phụ; Đang giao
	o3 := f.sellShip(0, giao, 1, time.Time{}, 209000) // Chờ soạn
	o4 := f.sellOn(f.staff, time.Time{})              // bán tại quầy
	t1, t2 := f.tripOf(o1.ID), f.tripOf(o2.ID)
	assign := func(trip, v, d, h int64) {
		if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, trip, delivery.AssignInput{VehicleID: &v, DriverID: &d, Helpers: []int64{h}}); err != nil {
			t.Fatal(err)
		}
		for _, s := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}} {
			if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, trip, s[0], s[1]); err != nil {
				t.Fatal(err)
			}
		}
	}
	assign(t1, v1, tai, hau)
	assign(t2, v2, hau, tai)
	if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, t1, "on_road", "delivered"); err != nil {
		t.Fatal(err)
	}
	q := func(mod func(*sales.DocQuery)) string {
		x := sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeAny}
		mod(&x)
		return f.docCodes(x)
	}
	join := func(os ...*sales.Order) string {
		var c []string
		for _, o := range os {
			c = append(c, o.Code)
		}
		return strings.Join(c, ",")
	}
	for name, c := range map[string]struct {
		mod  func(*sales.DocQuery)
		want string
	}{
		"Có giao":                       {func(x *sales.DocQuery) { x.Ship = []string{"yes"} }, join(o3, o2, o1)},
		"Không giao":                    {func(x *sales.DocQuery) { x.Ship = []string{"no"} }, join(o4)},
		"Có và không":                   {func(x *sales.DocQuery) { x.Ship = []string{"yes", "no"} }, join(o4, o3, o2, o1)},
		"Chờ soạn":                      {func(x *sales.DocQuery) { x.Steps = []string{"waiting"} }, join(o3)},
		"Đang giao, Đã giao":            {func(x *sales.DocQuery) { x.Steps = []string{"on_road", "delivered"} }, join(o2, o1)},
		"Chưa nhận liên ký":             {func(x *sales.DocQuery) { x.Steps = []string{"unsigned"} }, join(o1)},
		"Xe 2":                          {func(x *sales.DocQuery) { x.Vehicle = v2 }, join(o2)},
		"Tài (chỉ chuyến Đã giao, 5.3)": {func(x *sales.DocQuery) { x.Courier = tai }, join(o1)},
		"Tài, Chờ soạn":                 {func(x *sales.DocQuery) { x.Courier, x.Steps = tai, []string{"waiting"} }, ""},
	} {
		if got := q(c.mod); got != c.want {
			t.Errorf("%s: %q, muốn %q", name, got, c.want)
		}
	}
	// 5.3: người đi giao trong khoảng ngày: số chuyến Đã giao (lái hay phụ đều tính, mỗi chuyến một lần); o2 Hậu
	// lái đang giao chưa tính (anh Dũng 25/12/2026).
	l, err := sales.SearchDocs(f.ctx, f.tx, sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeRange, From: day(12, 18), To: day(12, 18), Courier: hau}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if l.Count != 1 {
		t.Errorf("Hậu: %d chuyến, muốn 1 (o1 đã giao; o2 đang giao không tính)", l.Count)
	}
	l, _ = sales.SearchDocs(f.ctx, f.tx, sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeRange, From: day(12, 19), To: day(12, 20), Courier: hau}, f.now)
	if l.Count != 0 {
		t.Errorf("Hậu ngoài khoảng ngày: %d", l.Count)
	}
	// Lọc giao chỉ có ở hóa đơn: Tất cả thì không có nháp, phiếu đổi trả; giá trị lạ bị chặn.
	f.newDraft(f.staff)
	if got := q(func(x *sales.DocQuery) { x.Kind, x.Ship = sales.KindAll, []string{"no"} }); got != join(o4) {
		t.Errorf("Tất cả, Không giao: %q", got)
	}
	if _, err := sales.SearchDocs(f.ctx, f.tx, sales.DocQuery{Steps: []string{"bay"}}, f.now); err == nil {
		t.Error("bước lạ mà không báo")
	}
}

// R3 (review 25/12/2026): phiên bản bảng đổi theo mọi thứ thẻ hiện, không theo giờ máy: chuyến đổi với giờ bấm
// cũ hơn lần đổi trước, đổi tên người đi giao, sang ngày mới (thẻ Đã giao hôm qua rời bảng).
func TestGH2_R3_PhienBan(t *testing.T) {
	f := newFx(t)
	v, tai := f.mkVehicle("67C-1"), f.mkCourier("Tài")
	o1 := f.sellShip(0, giao, 1, time.Time{}, 209000)
	o2 := f.sellShip(0, giao, 1, time.Time{}, 209000)
	t1, t2 := f.tripOf(o1.ID), f.tripOf(o2.ID)
	if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, t1, delivery.AssignInput{VehicleID: &v, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	v0 := f.version()
	// Máy B bấm muộn hơn nhưng giờ bấm sớm hơn (lấy giờ trước khi máy A ghi xong).
	if err := delivery.Step(f.ctx, f.tx, f.staff, f.now.Add(-time.Minute), t2, "waiting", "prepared"); err != nil {
		t.Fatal(err)
	}
	if f.version() == v0 {
		t.Error("chuyến đổi (giờ bấm sớm hơn) mà phiên bản không đổi")
	}
	v1 := f.version()
	if _, err := delivery.UpdateCourier(f.ctx, f.tx, f.owner, tai, delivery.CourierInput{Name: "Tài lớn", Active: true}); err != nil {
		t.Fatal(err)
	}
	if f.version() == v1 {
		t.Error("đổi tên người đi giao mà phiên bản không đổi")
	}
	for _, st := range [][2]string{{"waiting", "prepared"}, {"prepared", "on_road"}, {"on_road", "delivered"}} {
		if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, t1, st[0], st[1]); err != nil {
			t.Fatal(err)
		}
	}
	today, err := delivery.Version(f.ctx, f.tx, f.now)
	if err != nil {
		t.Fatal(err)
	}
	tomorrow, err := delivery.Version(f.ctx, f.tx, f.now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if today == tomorrow {
		t.Error("sang ngày mới mà phiên bản không đổi (thẻ Đã giao hôm qua còn)")
	}
}

// 5.3 (anh Dũng 25/12/2026): lọc theo người, khoảng ngày theo lúc giao xong, không theo ngày bán.
func TestGH5_3_DemTheoNgayGiao(t *testing.T) {
	f := newFx(t)
	v, tai := f.mkVehicle("67C-1"), f.mkCourier("Tài")
	old := f.sellShip(0, giao, 1, day(12, 17), 209000) // bán hôm qua (lùi ngày), giao xong hôm nay
	tr := f.tripOf(old.ID)
	if err := delivery.Assign(f.ctx, f.tx, f.staff, f.now, tr, delivery.AssignInput{VehicleID: &v, DriverID: &tai}); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, tr, "waiting", "delivered"); err != nil {
		t.Fatal(err)
	}
	count := func(from, to time.Time) int {
		l, err := sales.SearchDocs(f.ctx, f.tx, sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeRange, From: from, To: to, Courier: tai}, f.now)
		if err != nil {
			t.Fatal(err)
		}
		return l.Count
	}
	if n := count(day(12, 18), day(12, 18)); n != 1 {
		t.Errorf("ngày giao 18/12: %d chuyến, muốn 1", n)
	}
	if n := count(day(12, 17), day(12, 17)); n != 0 {
		t.Errorf("ngày bán 17/12 (chưa giao hôm đó): %d chuyến, muốn 0", n)
	}
}
