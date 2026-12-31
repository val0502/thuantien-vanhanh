package customers_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/testkit"
)

// Khách theo số điện thoại (specs/011-chuyen-du-lieu câu chuyện 1, FR-1101, T11; KHG-01). Số là giả.

func TestKHG11_ChuanHoaSo(t *testing.T) {
	for _, tc := range []struct{ in, want, err string }{
		{"0900000019", "0900000019", ""},
		{"0900 000 019", "0900000019", ""},
		{" 0900.000.019 ", "0900000019", ""},
		{"0900-000-019", "0900000019", ""},
		{"(0900) 000 019", "0900000019", ""},
		{"+84 900 000 019", "0900000019", ""},
		{"+84900000019", "0900000019", ""},
		{"84900000019", "0900000019", ""},
		{"", "", ""},
		{"090000001", "", customers.MsgPhoneForm},       // 9 số
		{"09000000190", "", customers.MsgPhoneForm},     // 11 số
		{"1900000019", "", customers.MsgPhoneForm},      // không bắt đầu bằng 0
		{"0900000019, 0911222333", "", customers.MsgPhoneForm},
		{"0900000019/0911222333", "", customers.MsgPhoneForm},
		{"0900000019;0911", "", customers.MsgPhoneForm},
		{"09OO000019", "", customers.MsgPhoneForm}, // chữ O
		{"+8490000001", "", customers.MsgPhoneForm}, // +84 thiếu số
	} {
		got, err := customers.NormalizePhone(tc.in)
		if tc.err == "" {
			if err != nil || got != tc.want {
				t.Errorf("NormalizePhone(%q) = %q, %v; muốn %q", tc.in, got, err, tc.want)
			}
			continue
		}
		var ie *customers.InputError
		if !errors.As(err, &ie) || ie.Msg != tc.err {
			t.Errorf("NormalizePhone(%q): lỗi %v, muốn %q", tc.in, err, tc.err)
		}
	}
}

func TestKHG11_1_3_KhachMoiPhaiCoSo(t *testing.T) {
	f := newFx(t)
	_, err := customers.Create(f.ctx, f.tx, f.staff, f.now, customers.Input{Name: "Chủ nhà A"})
	var ie *customers.InputError
	if !errors.As(err, &ie) || ie.Msg != customers.MsgPhoneRequired {
		t.Fatalf("tạo không số: lỗi %v, muốn %q", err, customers.MsgPhoneRequired)
	}
	if customers.MsgPhoneRequired != "Nhập số điện thoại khách. Khách không cho số thì bán khách lẻ" {
		t.Errorf("lời báo %q", customers.MsgPhoneRequired)
	}
	// Chỉ khoảng trắng cũng là không số; tạo hỏng không ăn mã.
	if _, err := customers.Create(f.ctx, f.tx, f.staff, f.now, customers.Input{Name: "Chủ nhà A", Phone: "   "}); !errors.As(err, &ie) {
		t.Fatalf("số toàn khoảng trắng: %v", err)
	}
	f.setCounter(9)
	c := f.create(f.staff, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 010"})
	if c.Code != "KH000010" || c.Phone != "0900 000 010" {
		t.Errorf("tạo: %s %q (giữ cách gõ có khoảng trắng)", c.Code, c.Phone)
	}
	// +84 lưu dạng 0 để so trùng, tìm được.
	d := f.create(f.staff, customers.Input{Name: "Chủ nhà D", Phone: "+84 911 222 333"})
	if d.Phone != "0911222333" {
		t.Errorf("+84 lưu %q, muốn 0911222333", d.Phone)
	}
	// Sai dạng: báo, không lưu.
	if _, err := customers.Create(f.ctx, f.tx, f.staff, f.now, customers.Input{Name: "X", Phone: "0999"}); !errors.As(err, &ie) || ie.Msg != customers.MsgPhoneForm {
		t.Errorf("số ngắn: %v", err)
	}
	if customers.MsgPhoneForm != "Số điện thoại phải 10 chữ số, mỗi khách một số" {
		t.Errorf("lời báo %q", customers.MsgPhoneForm)
	}
}

func TestKHG11_1_4_MotSoMotKhach(t *testing.T) {
	f := newFx(t)
	f.setCounter(9)
	a := f.create(f.owner, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 010"}) // KH000010
	other := f.create(f.owner, customers.Input{Name: "Chủ nhà C", Phone: "0911222333"})
	for _, phone := range []string{"0900000010", "0900.000.010", "+84 900 000 010", "84900000010"} {
		_, err := customers.Create(f.ctx, f.tx, f.staff, f.now, customers.Input{Name: "Chủ nhà B", Phone: phone})
		var de *customers.DuplicatePhoneError
		if !errors.As(err, &de) {
			t.Fatalf("tạo số %q: lỗi %v, muốn DuplicatePhoneError", phone, err)
		}
		if de.ID != a.ID || de.Code != "KH000010" || de.Error() != "Số này là của KH000010 Chủ nhà A" {
			t.Errorf("tạo số %q: %+v %q", phone, de, de.Error())
		}
	}
	// Sửa sang số khách khác: chặn. Sửa giữ số của chính mình: được.
	_, err := customers.Update(f.ctx, f.tx, f.staff, f.now, other.ID, customers.Input{Name: "Chủ nhà C", Phone: "0900-000-010"})
	var de *customers.DuplicatePhoneError
	if !errors.As(err, &de) || de.Code != a.Code {
		t.Errorf("sửa sang số trùng: %v", err)
	}
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, a.ID, customers.Input{Name: "Chủ nhà A1", Phone: "0900000010"}); err != nil {
		t.Errorf("sửa giữ số mình: %v", err)
	}
	// Khách cũ (nhập từ KiotViet) có số dạng +84 trong cơ sở dữ liệu: vẫn tính là trùng.
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO customers (code, name, phone, created_at, created_by) VALUES ('KH000900', 'Cũ', '+84 933 000 001', now(), $1)`, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := customers.Create(f.ctx, f.tx, f.staff, f.now, customers.Input{Name: "Mới", Phone: "0933000001"}); !errors.As(err, &de) || de.Code != "KH000900" {
		t.Errorf("trùng khách cũ dạng +84: %v", err)
	}
}

func TestKHG11_1_7_KhachCuKhongSo(t *testing.T) {
	f := newFx(t)
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO customers (code, name, phone, created_at, created_by) VALUES ('KH000048', 'Cũ không số', '', now(), $1)`, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM customers WHERE code = 'KH000048'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	// Khách đang không số: sửa tên, vẫn để trống số được.
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, id, customers.Input{Name: "Cũ không số 2"}); err != nil {
		t.Fatalf("sửa khách cũ không số: %v", err)
	}
	// Thêm số (câu chuyện 1.6 dùng SetPhone).
	c, err := customers.SetPhone(f.ctx, f.tx, f.staff, f.now, id, "0900 000 048")
	if err != nil || c.Phone != "0900 000 048" {
		t.Fatalf("SetPhone: %+v %v", c, err)
	}
	// Đã có số thì không bỏ trống lại được.
	var ie *customers.InputError
	if _, err := customers.Update(f.ctx, f.tx, f.staff, f.now, id, customers.Input{Name: "Cũ không số 2"}); !errors.As(err, &ie) || ie.Msg != customers.MsgPhoneRequired {
		t.Errorf("bỏ trống số đã có: %v", err)
	}
	if _, err := customers.SetPhone(f.ctx, f.tx, f.staff, f.now, id, ""); !errors.As(err, &ie) {
		t.Errorf("SetPhone trống: %v", err)
	}
	if _, err := customers.SetPhone(f.ctx, f.tx, nil, f.now, id, "0900000049"); err == nil {
		t.Error("chưa đăng nhập vẫn SetPhone được")
	}
	if _, err := customers.SetPhone(f.ctx, f.tx, f.staff, f.now, id+999, "0900000049"); !errors.Is(err, customers.ErrNotFound) {
		t.Errorf("SetPhone khách không có: %v", err)
	}
}

// Hai thu ngân tạo khách cùng một số cùng lúc: chỉ một người lưu được (khóa theo số). Giao dịch thật, dọn sau.
func TestKHG11_HaiNguoiCungSo(t *testing.T) {
	ctx := context.Background()
	pool := testkit.Pool(t)
	var before int64
	if err := pool.QueryRow(ctx, `SELECT last FROM doc_counters WHERE prefix = 'KH'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	tx0, _ := pool.Begin(ctx)
	owner, err := auth.CreateUser(ctx, tx0, fmt.Sprintf("chu_so_%d", time.Now().UnixNano()), "mat-khau-dai-1", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx0.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM customers WHERE created_by = $1`, owner.ID)
		pool.Exec(ctx, `UPDATE doc_counters SET last = $1 WHERE prefix = 'KH'`, before)
	})
	const n = 4
	var wg sync.WaitGroup
	errs := make([]error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			// Mỗi người gõ một kiểu, cùng một số.
			phone := []string{"0977 000 001", "0977000001", "+84 977 000 001", "0977.000.001"}[i]
			_, errs[i] = customers.Create(ctx, pool, owner, time.Now(), customers.Input{Name: "Cùng lúc", Phone: phone})
		}(i)
	}
	close(start)
	wg.Wait()
	ok, dup := 0, 0
	for _, err := range errs {
		var de *customers.DuplicatePhoneError
		switch {
		case err == nil:
			ok++
		case errors.As(err, &de):
			dup++
		default:
			t.Errorf("lỗi lạ: %v", err)
		}
	}
	if ok != 1 || dup != n-1 {
		t.Errorf("lưu %d, trùng %d; muốn 1, %d", ok, dup, n-1)
	}
}
