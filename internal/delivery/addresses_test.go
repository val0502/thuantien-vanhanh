package delivery_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/delivery"
	"thuantien/internal/testkit"
)

// specs/008-so-dia-chi-giao: sổ địa chỉ giao của khách (FR-801–FR-808) [GH-08].
// Thay TestGH1_3_DiaChiCu (004): địa chỉ chọn lại giờ đọc từ sổ, không gom từ đơn cũ, không còn tối đa 8.

func (f *fx) cust(code, phone, addr string) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO customers (code, name, phone, address, created_at, created_by) VALUES ($1, 'Khách', $2, $3, now(), $4) RETURNING id`,
		code, phone, addr, f.owner.ID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func addrs(list []delivery.Address) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.Address)
	}
	return out
}

func sameList(got []delivery.Address, want ...string) bool {
	g := addrs(got)
	if len(g) != len(want) {
		return false
	}
	for i := range want {
		if g[i] != want[i] {
			return false
		}
	}
	return true
}

// FR-805: mới trước theo lần dùng, dòng chưa dùng theo lúc thêm; dòng địa chỉ khách khi chưa trùng; lọc theo chữ gõ.
func TestGH8_1_3_SoDiaChiThuTu(t *testing.T) {
	f := newFx(t)
	a := f.cust("KH000019", "0900 000 019", "Ấp Hòa Bình")
	b := f.cust("KH000020", "", "")
	t0 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.Local)
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "Tổ 5, ấp Vĩnh Lợi", "0901", t0, "BH000001"); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "Công trình chợ", "0902", t0.AddDate(0, 0, 10), "BH000002"); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, b, "Ấp khách khác", "0903", t0, "BH000003"); err != nil {
		t.Fatal(err)
	}
	// Thêm lúc 05/12 (giữa hai lần dùng): đứng giữa.
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_at, created_by) VALUES ($1, 'Nhà con gái', '0904', $2, $3)`,
		a, t0.AddDate(0, 0, 4), f.owner.ID); err != nil {
		t.Fatal(err)
	}
	got, err := delivery.Book(f.ctx, f.tx, a, "")
	if err != nil {
		t.Fatal(err)
	}
	if !sameList(got, "Công trình chợ", "Nhà con gái", "Tổ 5, ấp Vĩnh Lợi", "Ấp Hòa Bình") {
		t.Fatalf("sổ = %q", addrs(got))
	}
	if got[0].Phone != "0902" || got[0].OrderCode != "BH000002" || got[1].OrderCode != "" || got[1].ID == 0 {
		t.Errorf("dòng sổ: %+v", got[:2])
	}
	if own := got[3]; !own.FromCustomer || own.ID != 0 || own.Phone != "0900 000 019" {
		t.Errorf("dòng địa chỉ khách: %+v", own)
	}
	// PastAddresses (chỗ gọi cũ) là cả sổ.
	if past, _ := delivery.PastAddresses(f.ctx, f.tx, a); len(past) != 4 {
		t.Errorf("PastAddresses = %q", addrs(past))
	}
	// Lọc: không phân biệt hoa thường, khoảng trắng thừa; dòng địa chỉ khách cũng lọc.
	if got, _ := delivery.Book(f.ctx, f.tx, a, "  VĨNH   lợi "); !sameList(got, "Tổ 5, ấp Vĩnh Lợi") {
		t.Errorf("lọc vĩnh lợi = %q", addrs(got))
	}
	if got, _ := delivery.Book(f.ctx, f.tx, a, "hòa bình"); !sameList(got, "Ấp Hòa Bình") || !got[0].FromCustomer {
		t.Errorf("lọc hòa bình = %q", addrs(got))
	}
	if got, _ := delivery.Book(f.ctx, f.tx, a, "100%"); len(got) != 0 {
		t.Errorf("lọc ký tự lạ = %q", addrs(got))
	}
	// Địa chỉ khách trùng một dòng sổ (khác hoa thường): không hiện hai lần.
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "ấp  hòa bình", "0905", t0, "BH000004"); err != nil {
		t.Fatal(err)
	}
	if got, _ := delivery.Book(f.ctx, f.tx, a, ""); len(got) != 4 || got[3].FromCustomer {
		t.Errorf("địa chỉ khách trùng sổ: %q", addrs(got))
	}
}

// Câu chuyện 1 tiêu chí 7, 8; FR-801, FR-807: thêm địa chỉ.
func TestGH8_1_7_ThemDiaChi(t *testing.T) {
	f := newFx(t)
	a := f.cust("KH000021", "", "")
	got, dup, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "  Công trình   nhà kho, ấp Bình Phú ", " 0900 000 456 ")
	if err != nil || dup {
		t.Fatalf("thêm: %v %v", dup, err)
	}
	if got.ID == 0 || got.Address != "Công trình nhà kho, ấp Bình Phú" || got.Phone != "0900 000 456" || got.OrderCode != "" {
		t.Errorf("dòng thêm: %+v", got)
	}
	// Trùng (hoa thường, khoảng trắng): không thêm dòng, trả dòng cũ.
	again, dup, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "CÔNG TRÌNH nhà kho, ẤP BÌNH PHÚ", "0999")
	if err != nil || !dup || again.ID != got.ID || again.Phone != "0900 000 456" {
		t.Errorf("thêm trùng: %+v %v %v", again, dup, err)
	}
	if list, _ := delivery.Book(f.ctx, f.tx, a, ""); len(list) != 1 {
		t.Errorf("sổ sau thêm trùng: %q", addrs(list))
	}
	// Nhật ký khách: một dòng thêm (thêm trùng không ghi).
	rows, err := audit.List(f.ctx, f.tx, audit.Customer, a)
	if err != nil || len(rows) != 1 || rows[0].Field != "delivery_address" || !strings.Contains(rows[0].NewText(), "Công trình nhà kho") || rows[0].ActorName != "nv_gh" {
		t.Errorf("nhật ký thêm: %+v %v", rows, err)
	}
	for _, c := range []struct{ addr, phone, msg string }{
		{"", "0900", "Ghi địa chỉ và số điện thoại người nhận"},
		{"Ấp 1", "  ", "Ghi địa chỉ và số điện thoại người nhận"},
		{strings.Repeat("a", 301), "0900", "Địa chỉ tối đa 300 ký tự"},
		{"Ấp 1", strings.Repeat("9", 31), "Số điện thoại tối đa 30 ký tự"},
	} {
		if _, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, c.addr, c.phone); inputMsg(err) != c.msg {
			t.Errorf("thêm %q %q: %v; muốn %q", c.addr[:min(len(c.addr), 8)], c.phone, err, c.msg)
		}
	}
	if _, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, strings.Repeat("ấ", 300), "0900"); err != nil {
		t.Errorf("300 ký tự có dấu: %v", err)
	}
	// Không có quyền Bán hàng.
	kho, err := auth.CreateUser(f.ctx, f.tx, "kho_gh", "mat-khau-dai-3", auth.RoleStorekeeper)
	if err != nil {
		t.Fatal(err)
	}
	var fe *auth.ForbiddenError
	if _, _, err := delivery.AddAddress(f.ctx, f.tx, kho, a, "Ấp 2", "0900"); !errors.As(err, &fe) {
		t.Errorf("thủ kho thêm: %v", err)
	}
	// Khách không có.
	if _, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, 99999999, "Ấp 2", "0900"); !errors.Is(err, delivery.ErrNotFound) {
		t.Errorf("khách không có: %v", err)
	}
}

// Trường hợp biên 1: sổ tối đa 100 dòng; Remember bỏ qua khi đủ.
func TestGH8_Bien_SoDu100(t *testing.T) {
	f := newFx(t)
	a := f.cust("KH000022", "", "")
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO customer_addresses (customer_id, address, phone, created_by)
		SELECT $1, 'Nhà số ' || g, '0900', $2 FROM generate_series(1, 99) g`, a, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "Nhà thứ 100", "0900"); err != nil {
		t.Fatalf("dòng 100: %v", err)
	}
	if _, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "Nhà thứ 101", "0900"); inputMsg(err) != "Sổ địa chỉ đã đủ 100 dòng, xóa bớt ở trang Khách hàng" {
		t.Errorf("dòng 101: %v", err)
	}
	// Thêm trùng khi đủ: vẫn chọn được dòng cũ.
	if _, dup, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "nhà số 5", "0900"); err != nil || !dup {
		t.Errorf("thêm trùng khi đủ: %v %v", dup, err)
	}
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "Nhà thứ 102", "0900", f.now, "BH000009"); err != nil {
		t.Errorf("Remember khi đủ: %v", err)
	}
	if list, _ := delivery.Book(f.ctx, f.tx, a, ""); len(list) != 100 {
		t.Errorf("sổ có %d dòng; muốn 100", len(list))
	}
	// Sổ đủ mà đơn dùng một dòng có sẵn: vẫn đánh dấu dùng.
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "NHÀ SỐ 7", "0977", f.now, "BH000010"); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := delivery.LastUsed(f.ctx, f.tx, a); !ok || got.Address != "Nhà số 7" || got.Phone != "0977" {
		t.Errorf("đánh dấu dùng khi sổ đủ: %+v", got)
	}
}

// Câu chuyện 2 tiêu chí 2, 3, 6: sửa, xóa; dòng của khách khác không đụng được.
func TestGH8_2_SuaXoa(t *testing.T) {
	f := newFx(t)
	a, b := f.cust("KH000023", "", ""), f.cust("KH000024", "", "")
	x, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "Ấp 1, xã A", "0901")
	if err != nil {
		t.Fatal(err)
	}
	y, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "Ấp 2, xã A", "0902")
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, b, "Ấp 9", "0909")
	if err != nil {
		t.Fatal(err)
	}
	// Sửa trùng dòng khác: chặn; sửa chính nó đổi hoa thường: được.
	if err := delivery.UpdateAddress(f.ctx, f.tx, f.staff, a, x.ID, "ấp 2,  XÃ A", "0901"); inputMsg(err) != "Địa chỉ này đã có trong sổ" {
		t.Errorf("sửa trùng dòng khác: %v", err)
	}
	if err := delivery.UpdateAddress(f.ctx, f.tx, f.staff, a, x.ID, "ẤP 1, xã A", "0911"); err != nil {
		t.Errorf("sửa chính nó: %v", err)
	}
	if err := delivery.UpdateAddress(f.ctx, f.tx, f.staff, a, x.ID, "Ấp 1", ""); inputMsg(err) != "Ghi địa chỉ và số điện thoại người nhận" {
		t.Errorf("sửa thiếu ô: %v", err)
	}
	if list, _ := delivery.Book(f.ctx, f.tx, a, "ẤP 1"); len(list) != 1 || list[0].Address != "ẤP 1, xã A" || list[0].Phone != "0911" {
		t.Errorf("sau sửa: %+v", list)
	}
	// Dòng của khách khác, dòng không có.
	if err := delivery.UpdateAddress(f.ctx, f.tx, f.staff, a, other.ID, "Ấp 8", "1"); !errors.Is(err, delivery.ErrNotFound) {
		t.Errorf("sửa dòng khách khác: %v", err)
	}
	if err := delivery.DeleteAddress(f.ctx, f.tx, f.staff, a, other.ID); !errors.Is(err, delivery.ErrNotFound) {
		t.Errorf("xóa dòng khách khác: %v", err)
	}
	if err := delivery.DeleteAddress(f.ctx, f.tx, f.staff, a, y.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := delivery.Book(f.ctx, f.tx, a, ""); !sameList(list, "ẤP 1, xã A") {
		t.Errorf("sau xóa: %q", addrs(list))
	}
	if list, _ := delivery.Book(f.ctx, f.tx, b, ""); len(list) != 1 {
		t.Errorf("sổ khách khác bị đổi: %q", addrs(list))
	}
	// Nhật ký: thêm 2, sửa (từ → sang) 1, xóa 1.
	rows, _ := audit.List(f.ctx, f.tx, audit.Customer, a)
	var acts []string
	for _, r := range rows {
		if r.Field == "delivery_address" {
			acts = append(acts, string(r.Action))
		}
	}
	if len(acts) != 4 {
		t.Fatalf("nhật ký: %q", acts)
	}
	var upd *audit.Row
	for i := range rows {
		if rows[i].Action == audit.Update {
			upd = &rows[i]
		}
	}
	if upd == nil || upd.OldText() != "Ấp 1, xã A · 0901" || upd.NewText() != "ẤP 1, xã A · 0911" {
		t.Errorf("nhật ký sửa: %+v", upd)
	}
	kho, _ := auth.CreateUser(f.ctx, f.tx, "kho_gh2", "mat-khau-dai-4", auth.RoleStorekeeper)
	var fe *auth.ForbiddenError
	if err := delivery.DeleteAddress(f.ctx, f.tx, kho, a, x.ID); !errors.As(err, &fe) {
		t.Errorf("thủ kho xóa: %v", err)
	}
}

// FR-803, FR-804, câu chuyện 1 tiêu chí 10: Remember đánh dấu dùng, không lùi; LastUsed bỏ dòng chưa dùng.
func TestGH8_1_10_DanhDauDung(t *testing.T) {
	f := newFx(t)
	a := f.cust("KH000025", "0900", "Ấp nhà")
	if _, ok, err := delivery.LastUsed(f.ctx, f.tx, a); ok || err != nil {
		t.Errorf("chưa giao lần nào: %v %v", ok, err)
	}
	t0 := time.Date(2026, 12, 10, 8, 0, 0, 0, time.Local)
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "Ấp 3", "0901", t0, "BH000010"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := delivery.AddAddress(f.ctx, f.tx, f.staff, a, "Nhà mới thêm", "0909"); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := delivery.LastUsed(f.ctx, f.tx, a); !ok || got.Address != "Ấp 3" {
		t.Errorf("điền sẵn sau khi thêm dòng chưa dùng: %+v", got)
	}
	// Cùng địa chỉ (khác hoa thường), đơn mới hơn: không thêm dòng, đổi SĐT và mã đơn.
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "ẤP  3", "0902", t0.AddDate(0, 0, 2), "BH000011"); err != nil {
		t.Fatal(err)
	}
	// Đơn cũ hơn (nhập bù): không lùi.
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "Ấp 3", "0903", t0.AddDate(0, 0, -5), "BH000005"); err != nil {
		t.Fatal(err)
	}
	got, ok, _ := delivery.LastUsed(f.ctx, f.tx, a)
	if !ok || got.Address != "Ấp 3" || got.Phone != "0902" || got.OrderCode != "BH000011" {
		t.Errorf("sau hai lần dùng: %+v", got)
	}
	if list, _ := delivery.Book(f.ctx, f.tx, a, ""); len(list) != 3 {
		t.Errorf("sổ: %q", addrs(list))
	}
	// Dùng dòng vừa thêm: thành điền sẵn.
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "nhà mới thêm", "0909", t0.AddDate(0, 0, 3), "BH000012"); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := delivery.LastUsed(f.ctx, f.tx, a); got.Address != "Nhà mới thêm" {
		t.Errorf("điền sẵn sau khi dùng dòng thêm: %+v", got)
	}
	// Địa chỉ trống, khách 0: không ghi.
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, a, "  ", "0900", t0, "BH000013"); err != nil {
		t.Errorf("địa chỉ trống: %v", err)
	}
	if err := delivery.Remember(f.ctx, f.tx, f.owner.ID, 0, "Ấp 4", "0900", t0, "BH000014"); err != nil {
		t.Errorf("khách lẻ: %v", err)
	}
	if list, _ := delivery.Book(f.ctx, f.tx, a, ""); len(list) != 3 {
		t.Errorf("sổ sau địa chỉ trống: %q", addrs(list))
	}
}

// Trường hợp biên 4: hai người thêm cùng một địa chỉ cùng lúc: một dòng, cả hai được dòng đó.
func TestGH8_Bien_ThemCungLuc(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	boss, err := auth.CreateUser(ctx, pool, "gd_gh8", "mat-khau-dai-5", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	var a int64
	if err := pool.QueryRow(ctx, `INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH000026', 'Khách', now(), $1) RETURNING id`, boss.ID).Scan(&a); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, dup, err := delivery.AddAddress(ctx, tx, boss, a, "Ấp 7", "0901")
	if err != nil || dup {
		t.Fatal(dup, err)
	}
	type res struct {
		a   delivery.Address
		dup bool
		err error
	}
	done := make(chan res, 1)
	go func() {
		x, d, e := delivery.AddAddress(ctx, pool, boss, a, "ấp 7", "0902")
		done <- res{x, d, e}
	}()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || !r.dup || r.a.ID != first.ID {
		t.Errorf("người sau: %+v", r)
	}
}
