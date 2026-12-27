package delivery_test

import (
	"errors"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/delivery"
)

func dayVN(y int, m time.Month, d int) time.Time {
	z, _ := time.LoadLocation("Asia/Ho_Chi_Minh")
	return time.Date(y, m, d, 0, 0, 0, 0, z)
}

func logFields(tr *delivery.Trip) map[string]string {
	out := map[string]string{}
	for _, r := range tr.Log {
		if r.Field != "" && r.Field != "step" {
			out[r.Field] = r.OldText() + " → " + r.NewText()
		}
	}
	return out
}

// Câu chuyện 6 tiêu chí 1–3 (quyết định 20): sửa thông tin giao giữ mã đơn, nhật ký từng ô, kiểm như lúc bán.
func TestGH6_1_SuaThongTinGiao(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	// Đơn cũ đã ghi người nhận: khung Sửa không còn ô này, người nhận giữ nguyên (quyết định 26).
	f.exec(`UPDATE deliveries SET receiver = 'Chị B' WHERE order_id = (SELECT order_id FROM delivery_trips WHERE id = $1)`, tr)
	in := delivery.EditInput{Address: " Ấp 5, gần chợ ", Phone: "0900 000 099", Date: dayVN(2026, 12, 26), Note: "gọi trước"}
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Fatal(err)
	}
	g := f.trip(tr)
	if g.Info.Address != "Ấp 5, gần chợ" || g.Info.Receiver != "Chị B" || g.Info.Phone != "0900 000 099" || !g.Info.Date.Equal(dayVN(2026, 12, 26)) || g.Info.Note != "gọi trước" {
		t.Errorf("sau khi sửa: %+v", g.Info)
	}
	lf := logFields(g)
	for _, k := range []string{"address", "phone", "ship_date", "note"} {
		if lf[k] == "" {
			t.Errorf("nhật ký thiếu ô %s: %v", k, lf)
		}
	}
	if lf["phone"] != "0900 → 0900 000 099" {
		t.Errorf("nhật ký số điện thoại: %q", lf["phone"])
	}
	// Lưu lại y nguyên: không thêm dòng nhật ký.
	n := len(g.Log)
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Fatal(err)
	}
	if m := len(f.trip(tr).Log); m != n {
		t.Errorf("lưu không đổi gì mà nhật ký thêm %d dòng", m-n)
	}
	// Bắt buộc, ngày trước ngày bán, dài quá.
	for name, c := range map[string]struct {
		mod  func(*delivery.EditInput)
		want string
	}{
		"bỏ trống địa chỉ": {func(x *delivery.EditInput) { x.Address = "  " }, delivery.MsgInfoMissing},
		"bỏ trống số":      {func(x *delivery.EditInput) { x.Phone = "" }, delivery.MsgInfoMissing},
		"không có ngày":    {func(x *delivery.EditInput) { x.Date = time.Time{} }, "Chọn ngày giao"},
		"trước ngày bán":   {func(x *delivery.EditInput) { x.Date = dayVN(2026, 12, 24) }, "Ngày giao không được trước ngày bán"},
		"địa chỉ quá dài":  {func(x *delivery.EditInput) { x.Address = string(make([]rune, 301)) }, "Địa chỉ giao dài"},
		"ghi chú quá dài":  {func(x *delivery.EditInput) { x.Note = string(make([]rune, 301)) }, "Ghi chú giao dài"},
	} {
		x := in
		c.mod(&x)
		wantInput(t, delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, x), c.want)
		_ = name
	}
	if g := f.trip(tr); g.Info.Address != "Ấp 5, gần chợ" {
		t.Errorf("sửa lỗi mà vẫn ghi: %+v", g.Info)
	}
	// Đơn lùi ngày: ngày giao không trước ngày bán (hôm kia), trước hôm nay vẫn được.
	back := f.rawTripBack()
	x := in
	x.Date = dayVN(2026, 12, 23)
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, back, x); err != nil {
		t.Errorf("đơn lùi ngày, ngày giao = ngày bán: %v", err)
	}
}

// Tiêu chí 6.4: Đang giao vẫn sửa được; Đã giao chỉ chủ, chỉ ghi chú; đơn hủy không sửa.
func TestGH6_4_SuaTheoBuoc(t *testing.T) {
	f := newFx(t)
	tr := f.rawTrip()
	car, tai := f.vehicle("67C-123.45"), f.courier("Tài")
	f.assign(tr, delivery.AssignInput{VehicleID: &car, DriverID: &tai})
	f.mustStep(tr, "waiting", "prepared")
	f.mustStep(tr, "prepared", "on_road")
	cur := func() delivery.EditInput {
		i := f.trip(tr).Info
		return delivery.EditInput{Address: i.Address, Phone: i.Phone, Date: i.Date, Note: i.Note}
	}
	in := cur()
	in.Address = "Ấp 7"
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Errorf("Đang giao sửa địa chỉ: %v", err)
	}
	f.mustStep(tr, "on_road", "delivered")
	in = cur()
	in.Note = "đã giao, khách dặn lần sau gọi trước"
	var fe *auth.ForbiddenError
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); !errors.As(err, &fe) {
		t.Errorf("nhân viên sửa đơn đã giao: %v, muốn bị chặn quyền", err)
	}
	if err := delivery.EditInfo(f.ctx, f.tx, f.owner, f.now, tr, in); err != nil {
		t.Errorf("chủ sửa ghi chú đơn đã giao: %v", err)
	}
	in = cur()
	in.Address = "Ấp 8"
	wantInput(t, delivery.EditInfo(f.ctx, f.tx, f.owner, f.now, tr, in), "chỉ sửa ghi chú giao")
	// Đơn hủy.
	tr2 := f.rawTrip()
	f.exec(`UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $1, cancel_reason = 'thử', cancel_refund = 0 WHERE id = (SELECT order_id FROM delivery_trips WHERE id = $2)`, f.owner.ID, tr2)
	wantInput(t, delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr2, delivery.EditInput{Address: "Ấp 1", Phone: "09", Date: dayVN(2026, 12, 25)}), "đã hủy")
}

// Review 008: sửa ở Chờ giao không làm địa chỉ của đơn cũ thành "dùng gần nhất" (FR-804). Chỉ ghi sổ khi địa chỉ, số
// đổi; lần dùng là ngày bán của đơn, không phải lúc sửa.
func TestGH8_3_2_SuaDonCuKhongDoiDienSan(t *testing.T) {
	f := newFx(t)
	a := f.cust("KH000031", "", "")
	// Đơn bán hôm kia của khách a (đơn đã lưu không sửa được: ghi khách ngay lúc tạo).
	var order, tr int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due, created_at, entered_at, customer_id, customer_code, customer_name, customer_phone, customer_address)
		SELECT 'BH931001', $1, (SELECT id FROM price_lists WHERE code = 'retail'), 100000, 100, 'down', 0, 100000, $2, $3,
			c.id, c.code, c.name, c.phone, c.address FROM customers c WHERE c.id = $4 RETURNING id`,
		f.owner.ID, f.now.AddDate(0, 0, -2), f.now, a).Scan(&order); err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO deliveries (order_id, method, address, phone, ship_date) VALUES ($1, 'own', 'Ấp 3', '0900', '2026-12-25')`, order)
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO delivery_trips (order_id) VALUES ($1) RETURNING id`, order).Scan(&tr); err != nil {
		t.Fatal(err)
	}
	old := f.trip(tr)
	if err := delivery.Remember(f.ctx, f.tx, f.staff.ID, a, "Ấp 3", "0900", f.now.AddDate(0, 0, -2), old.OrderCode); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Remember(f.ctx, f.tx, f.staff.ID, a, "Ấp 9", "0999", f.now.AddDate(0, 0, -1), "BH999999"); err != nil {
		t.Fatal(err)
	}
	last := func(want string) {
		t.Helper()
		if got, ok, err := delivery.LastUsed(f.ctx, f.tx, a); err != nil || !ok || got.Address != want {
			t.Errorf("dùng gần nhất = %+v %v, muốn %q", got, err, want)
		}
	}
	in := delivery.EditInput{Method: "own", Address: old.Info.Address, Phone: old.Info.Phone, Date: old.Info.Date, Note: "chỉ đổi ghi chú"}
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Fatal(err)
	}
	last("Ấp 9")
	// Đổi địa chỉ đơn cũ: địa chỉ mới vào sổ, ghi ngày bán của đơn đó; điền sẵn vẫn theo đơn mới hơn.
	in.Address = "Ấp 5, gần chợ"
	if err := delivery.EditInfo(f.ctx, f.tx, f.staff, f.now, tr, in); err != nil {
		t.Fatal(err)
	}
	last("Ấp 9")
	if l, _ := delivery.Book(f.ctx, f.tx, a, "gần chợ"); len(l) != 1 || l[0].OrderCode != old.OrderCode || !l[0].At.Equal(f.now.AddDate(0, 0, -2)) {
		t.Errorf("dòng địa chỉ mới: %+v", l)
	}
}

// Review 008: lần dùng có số trống không xóa số đã có trong sổ (FR-801: SĐT nhận bắt buộc).
func TestGH8_Bien_SoTrongKhongXoaSo(t *testing.T) {
	f := newFx(t)
	a := f.cust("KH000032", "", "")
	if err := delivery.Remember(f.ctx, f.tx, f.staff.ID, a, "Ấp 3", "0900", f.now.AddDate(0, 0, -2), "BH900001"); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Remember(f.ctx, f.tx, f.staff.ID, a, "ấp 3", " ", f.now, "BH900002"); err != nil {
		t.Fatal(err)
	}
	if l, _ := delivery.Book(f.ctx, f.tx, a, "ấp 3"); len(l) != 1 || l[0].Phone != "0900" || l[0].OrderCode != "BH900002" {
		t.Errorf("sổ: %+v", l)
	}
}
