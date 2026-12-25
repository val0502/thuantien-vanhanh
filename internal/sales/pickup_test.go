package sales_test

import (
	"errors"
	"testing"
	"time"

	"thuantien/internal/delivery"
	"thuantien/internal/sales"
)

// Câu chuyện 9 của specs/004-giao-hang (phần thêm 2) phía máy chủ: Khách lấy · Hẹn lấy (FR-223, FR-224) [GH-01].

func TestGH9_1_HenLayTaoChuyenChoSoan(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	tai := f.mkCourier("Tài")
	tomorrow := f.now.AddDate(0, 0, 1)
	// Hẹn lấy: không cần địa chỉ, số; không điền sẵn theo khách; người đi giao (nếu lỡ gửi) không ghi.
	d := f.shipDraft(a.ID, sales.ShippingInput{Method: "later", Date: tomorrow, DriverID: &tai})
	if s := d.Shipping; s.Method != "later" || s.Address != "" || s.Phone != "" {
		t.Errorf("nháp hẹn lấy: %+v", s)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatalf("Hoàn thành hẹn lấy: %v", err)
	}
	if o.Delivery == nil || o.Delivery.Method != "pickup" || o.Delivery.Date.Day() != tomorrow.Day() {
		t.Fatalf("thông tin giao của đơn hẹn lấy: %+v", o.Delivery)
	}
	tr, err := delivery.Get(f.ctx, f.tx, f.tripOf(o.ID))
	if err != nil {
		t.Fatal(err)
	}
	if tr.Step != "waiting" || tr.DriverID != nil {
		t.Errorf("chuyến hẹn lấy: bước %s, tài xế %v", tr.Step, tr.DriverID)
	}
	// Lấy ngay: không có chuyến (như 1.1).
	d2 := f.shipDraft(a.ID, sales.ShippingInput{Method: "pickup"})
	o2, err := f.pay(f.staff, d2.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	if o2.Delivery != nil {
		t.Errorf("Lấy ngay mà có giao: %+v", o2.Delivery)
	}
}

func TestGH9_3_CotXongHomNay(t *testing.T) {
	f := newFx(t)
	a := f.custAt("Chủ nhà A", "0900 000 019", "Ấp 1")
	o := f.sellShip(a.ID, sales.ShippingInput{Method: "later"}, 1, time.Time{}, 209000)
	b := f.board()
	if len(b.Cols) != 4 || b.Cols[3].Label != "Xong hôm nay" {
		t.Fatalf("cột cuối: %+v", b.Cols)
	}
	if c := b.Cols[0].Cards; len(c) != 1 || c[0].OrderCode != o.Code || c[0].Method != "pickup" {
		t.Fatalf("thẻ hẹn lấy ở Chờ soạn: %+v", c)
	}
	tr := f.tripOf(o.ID)
	for _, s := range [][2]string{{"waiting", "prepared"}, {"prepared", "delivered"}} {
		if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, tr, s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	if c := f.board().Cols[3].Cards; len(c) != 1 || c[0].OrderCode != o.Code {
		t.Errorf("khách đã lấy: thẻ ở Xong hôm nay: %+v", c)
	}
}

// Tiêu chí 9.7: trang Đơn hàng lọc được "Hẹn lấy" và bước "Khách đã lấy"; "Có giao" không gồm đơn hẹn lấy.
func TestGH9_7_LocHenLay(t *testing.T) {
	f := newFx(t)
	o1 := f.sellShip(0, giao, 1, time.Time{}, 209000)                                 // Xe nhà, Chờ soạn
	o2 := f.sellShip(0, sales.ShippingInput{Method: "later"}, 1, time.Time{}, 209000) // hẹn lấy, Chờ soạn
	o3 := f.sellShip(0, sales.ShippingInput{Method: "later"}, 1, time.Time{}, 209000) // hẹn lấy, khách đã lấy
	o4 := f.sellOn(f.staff, time.Time{})                                              // bán tại quầy
	tr := f.tripOf(o3.ID)
	for _, s := range [][2]string{{"waiting", "prepared"}, {"prepared", "delivered"}} {
		if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, tr, s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	q := func(mod func(*sales.DocQuery)) string {
		x := sales.DocQuery{Kind: sales.KindSale, Time: sales.TimeAny}
		mod(&x)
		return f.docCodes(x)
	}
	for name, c := range map[string]struct {
		mod  func(*sales.DocQuery)
		want string
	}{
		"Có giao":       {func(x *sales.DocQuery) { x.Ship = []string{"yes"} }, o1.Code},
		"Hẹn lấy":       {func(x *sales.DocQuery) { x.Ship = []string{"later"} }, o3.Code + "," + o2.Code},
		"Không giao":    {func(x *sales.DocQuery) { x.Ship = []string{"no"} }, o4.Code},
		"Khách đã lấy":  {func(x *sales.DocQuery) { x.Steps = []string{"picked"} }, o3.Code},
		"Đã giao":       {func(x *sales.DocQuery) { x.Steps = []string{"delivered"} }, ""},
		"Chờ soạn (cả)": {func(x *sales.DocQuery) { x.Steps = []string{"waiting"} }, o2.Code + "," + o1.Code},
	} {
		if got := q(c.mod); got != c.want {
			t.Errorf("%s: %q, muốn %q", name, got, c.want)
		}
	}
}

// Review phần thêm 2 (25/12/2026): chuyến hẹn lấy không có liên ký: thẻ "Khách đã lấy" không mang nhãn "chưa
// nhận liên ký", không bấm Đã nhận liên ký được.
func TestGH9_3_KhachDaLayKhongLienKy(t *testing.T) {
	f := newFx(t)
	o := f.sellShip(0, sales.ShippingInput{Method: "later"}, 1, time.Time{}, 209000)
	tr := f.tripOf(o.ID)
	for _, s := range [][2]string{{"waiting", "prepared"}, {"prepared", "delivered"}} {
		if err := delivery.Step(f.ctx, f.tx, f.staff, f.now, tr, s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	if c := f.board().Cols[3].Cards; len(c) != 1 || c[0].NotSigned {
		t.Errorf("thẻ khách đã lấy: %+v, muốn không có nhãn chưa nhận liên ký", c)
	}
	var ie *delivery.InputError
	if err := delivery.MarkSigned(f.ctx, f.tx, f.staff, f.now, tr); !errors.As(err, &ie) {
		t.Errorf("Đã nhận liên ký chuyến hẹn lấy: %v, muốn báo lỗi", err)
	}
}
