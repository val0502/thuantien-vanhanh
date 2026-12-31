package customers_test

import (
	"fmt"
	"errors"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
)

// Tiêu chí nghiệm thu câu chuyện 8, sửa, xóa khách (spec.md; FR-107; quyết định 10, 11).

// order ghi thẳng một hóa đơn của khách cust (thầu thau, 0 = không) để kiểm luật xóa, số đơn.
func (f *fx) order(code string, cust *customers.Customer, thau int64) int64 {
	f.t.Helper()
	var th any
	if thau != 0 {
		th = thau
	}
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due, customer_id, contractor_id, customer_code, customer_name, customer_phone,
		customer_address) VALUES ($1, $2, (SELECT id FROM price_lists WHERE code = 'retail'), 100000, 100, 'down', 0,
		100000, $3, $4, $5, $6, $7, $8) RETURNING id`,
		code, f.owner.ID, cust.ID, th, cust.Code, cust.Name, cust.Phone, cust.Address).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) draft(cust, thau any, status string) {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_drafts (created_by, customer_id, contractor_id) VALUES ($1, $2, $3) RETURNING id`,
		f.owner.ID, cust, thau).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	if status == "deleted" {
		if _, err := f.tx.Exec(f.ctx, `UPDATE sale_drafts SET status = 'deleted', deleted_at = now(), deleted_by = $2 WHERE id = $1`,
			id, f.owner.ID); err != nil {
			f.t.Fatal(err)
		}
	}
}

func history(f *fx, id int64) string {
	f.t.Helper()
	rows, err := customers.History(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	var s []string
	for _, r := range rows {
		s = append(s, r.ActorName+" "+string(r.Action)+" "+r.Field+": "+r.OldText()+" → "+r.NewText())
	}
	return strings.Join(s, "\n")
}

func TestKH8_1_SuaCoNhatKy(t *testing.T) {
	f := newFx(t)
	f.setCounter(52)
	c := f.create(f.owner, customers.Input{Name: "Chủ nhà A", Phone: "0900000019", Address: "Ấp 1"})
	other := f.create(f.owner, customers.Input{Name: "Chủ nhà B", Phone: "0911222333"})
	// Nhân viên sửa được mọi trường (quyết định 10); khoảng trắng đầu cuối bỏ.
	got, err := customers.Update(f.ctx, f.tx, f.staff, f.now, c.ID, customers.Input{Name: " Chủ nhà A1 ",
		Phone: "0900000019", Address: "Ấp 2", IsContractor: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Chủ nhà A1" || got.Address != "Ấp 2" || !got.IsContractor || got.Code != "KH000053" {
		t.Errorf("sau sửa: %+v", got)
	}
	// Nhật ký cũ trước; dòng tạo: cũ trống, mới là bản chép.
	want := "chu_kh create :  → KH000053 Chủ nhà A\n" +
		"nv_kh update name: Chủ nhà A → Chủ nhà A1\n" +
		"nv_kh update address: Ấp 1 → Ấp 2\n" +
		"nv_kh update is_contractor: không → có"
	if h := history(f, c.ID); h != want {
		t.Errorf("nhật ký:\n%s\nmuốn:\n%s", h, want)
	}
	// Không đổi gì: không ghi thêm.
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, c.ID, customers.Input{Name: "Chủ nhà A1",
		Phone: "0900000019", Address: "Ấp 2", IsContractor: true}); err != nil {
		t.Fatal(err)
	}
	if h := history(f, c.ID); h != want {
		t.Errorf("sửa không đổi gì vẫn ghi nhật ký:\n%s", h)
	}
	// Đổi số sang số của khách khác: chặn như lúc tạo (011); số của chính mình không tính là trùng.
	_, err = customers.Update(f.ctx, f.tx, f.staff, f.now, c.ID, customers.Input{Name: "Chủ nhà A1", Phone: "0911 222 333"})
	var de *customers.DuplicatePhoneError
	if !errors.As(err, &de) || de.Code != other.Code {
		t.Errorf("đổi sang số trùng: %v", err)
	}
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, c.ID, customers.Input{Name: ""}); err == nil ||
		err.Error() != "Nhập tên khách" {
		t.Errorf("sửa tên trống: %v", err)
	}
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, c.ID+999, customers.Input{Name: "X"}); !errors.Is(err, customers.ErrNotFound) {
		t.Errorf("sửa khách không có: %v", err)
	}
	if _, err := customers.Update(f.ctx, f.tx, nil, f.now, c.ID, customers.Input{Name: "X"}); err == nil {
		t.Error("chưa đăng nhập sửa được")
	}
}

// Trường hợp biên: đánh dấu thầu sau khi đã có đơn làm khách, các đơn vẫn là của khách đó.
func TestKH8_1_DanhDauThauSauKhiCoDon(t *testing.T) {
	f := newFx(t)
	c := f.create(f.owner, customers.Input{Name: "Chủ nhà A", Phone: "0915 000 014"})
	f.order("BH000001", c, 0)
	f.order("BH000002", c, 0)
	if _, err := customers.Update(f.ctx, f.tx, f.owner, f.now, c.ID, customers.Input{Name: "Chủ nhà A", Phone: "0915 000 014", IsContractor: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := customers.Get(f.ctx, f.tx, c.ID)
	if got.Orders != 2 || got.Debt != 200000 || got.DebtOrders != 2 {
		t.Errorf("sau khi thành thầu: %d đơn, nợ %d (%d đơn); muốn 2 đơn, nợ 200000 (2 đơn)", got.Orders, got.Debt, got.DebtOrders)
	}
}

func TestKH8_2_XoaKhachChuaCoDon(t *testing.T) {
	f := newFx(t)
	blocked := "Khách đã có đơn, không xóa được"
	cases := []struct {
		name  string
		setup func(c *customers.Customer)
		ok    bool
	}{
		{"chưa có gì", func(c *customers.Customer) {}, true},
		{"chỉ có nháp đã xóa", func(c *customers.Customer) { f.draft(c.ID, nil, "deleted") }, true},
		{"có nháp đang mở", func(c *customers.Customer) { f.draft(c.ID, nil, "open") }, false},
		{"có hóa đơn", func(c *customers.Customer) { f.order("BH000010", c, 0) }, false},
		{"là thầu trên hóa đơn người khác", func(c *customers.Customer) {
			k := f.create(f.owner, customers.Input{Name: "Khách khác", Phone: "0915 000 015"})
			f.order("BH000011", k, c.ID)
		}, false},
		{"là thầu trên nháp đang mở", func(c *customers.Customer) {
			k := f.create(f.owner, customers.Input{Name: "Khách khác 2", Phone: "0915 000 016"})
			f.draft(k.ID, c.ID, "open")
		}, false},
	}
	for i, tc := range cases {
		c := f.create(f.owner, customers.Input{Name: "Tạo nhầm " + tc.name, IsContractor: true, Phone: fmt.Sprintf("0917 100 %03d", i)})
		tc.setup(c)
		err := customers.Delete(f.ctx, f.tx, f.owner, f.now, c.ID)
		if tc.ok {
			if err != nil {
				t.Errorf("%s: %v", tc.name, err)
				continue
			}
			if _, err := customers.Get(f.ctx, f.tx, c.ID); !errors.Is(err, customers.ErrNotFound) {
				t.Errorf("%s: còn khách sau khi xóa (%v)", tc.name, err)
			}
			if h := history(f, c.ID); !strings.HasSuffix(h, "chu_kh delete : "+c.Code+" "+c.Name+" → ") {
				t.Errorf("%s: nhật ký xóa:\n%s", tc.name, h)
			}
			continue
		}
		var ie *customers.InputError
		if !errors.As(err, &ie) || ie.Msg != blocked {
			t.Errorf("%s: lỗi %v, muốn %q", tc.name, err, blocked)
		}
		if _, err := customers.Get(f.ctx, f.tx, c.ID); err != nil {
			t.Errorf("%s: khách mất dù xóa bị từ chối: %v", tc.name, err)
		}
	}
	if err := customers.Delete(f.ctx, f.tx, f.owner, f.now, 999999); !errors.Is(err, customers.ErrNotFound) {
		t.Errorf("xóa khách không có: %v", err)
	}
	// Dấu "có đơn" để màn hình làm mờ nút Xóa.
	c := f.create(f.owner, customers.Input{Name: "Có nháp", Phone: "0915 000 018"})
	f.draft(c.ID, nil, "open")
	if used, err := customers.InUse(f.ctx, f.tx, c.ID); err != nil || !used {
		t.Errorf("InUse khách có nháp = %v, %v", used, err)
	}
}

func TestKH8_3_NhanVienKhongXoaDuoc(t *testing.T) {
	f := newFx(t)
	c := f.create(f.staff, customers.Input{Name: "Nhân viên tạo nhầm", Phone: "0915 000 019"})
	err := customers.Delete(f.ctx, f.tx, f.staff, f.now, c.ID)
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) || fe.Perm != auth.PermManageCustomers {
		t.Errorf("nhân viên xóa: %v, muốn ForbiddenError manage_customers", err)
	}
	if _, err := customers.Get(f.ctx, f.tx, c.ID); err != nil {
		t.Errorf("khách mất: %v", err)
	}
}
