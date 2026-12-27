package customers_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/customers"
	"thuantien/internal/testkit"
)

// Tiêu chí nghiệm thu câu chuyện 1, danh bạ khách, thầu (specs/003-khach-hang/spec.md; FR-101, FR-102;
// KHG-01). Tên, số điện thoại là giả.

type fx struct {
	t            *testing.T
	ctx          context.Context
	tx           pgx.Tx
	owner, staff *auth.User
	now          time.Time
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.Tx(t), now: time.Date(2026, 12, 24, 9, 0, 0, 0, time.Local)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_kh", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.staff, err = auth.CreateUser(f.ctx, f.tx, "nv_kh", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	return f
}

// setCounter đặt bộ đếm KH như sau khi đã có khách tới số n.
func (f *fx) setCounter(n int64) {
	f.t.Helper()
	if _, err := f.tx.Exec(f.ctx, `UPDATE doc_counters SET last = $1 WHERE prefix = 'KH'`, n); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) create(actor *auth.User, in customers.Input) *customers.Customer {
	f.t.Helper()
	c, err := customers.Create(f.ctx, f.tx, actor, f.now, in)
	if err != nil {
		f.t.Fatalf("tạo %q: %v", in.Name, err)
	}
	return c
}

func codes(cs []customers.Customer) string {
	var s []string
	for _, c := range cs {
		s = append(s, c.Code)
	}
	return strings.Join(s, ",")
}

func TestKH1_1_CapMaTiepTheo(t *testing.T) {
	f := newFx(t)
	f.setCounter(512)
	c := f.create(f.owner, customers.Input{Name: "  Chủ nhà A  ", Phone: " 0900 000 019 ", Address: " Ấp 1 "})
	if c.Code != "KH000513" {
		t.Errorf("mã = %s, muốn KH000513 (tiếp sau KH000512)", c.Code)
	}
	if c.Name != "Chủ nhà A" || c.Phone != "0900 000 019" || c.Address != "Ấp 1" {
		t.Errorf("chưa bỏ khoảng trắng đầu cuối: %+v", c)
	}
	if c.CreatedBy != f.owner.ID || !c.CreatedAt.Equal(f.now) || c.IsContractor {
		t.Errorf("người tạo, lúc tạo, dấu thầu sai: %+v", c)
	}
	if c2 := f.create(f.owner, customers.Input{Name: "Chủ nhà B"}); c2.Code != "KH000514" {
		t.Errorf("khách tiếp theo mã %s, muốn KH000514", c2.Code)
	}
	// Mã vượt 6 chữ số vẫn cấp được (KH + ít nhất 6 chữ số).
	f.setCounter(999999)
	if c3 := f.create(f.owner, customers.Input{Name: "Khách thứ một triệu"}); c3.Code != "KH1000000" {
		t.Errorf("mã sau KH999999 = %s, muốn KH1000000", c3.Code)
	}
	// Nhật ký tạo có bản chép.
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'customer' AND action = 'create'
		AND entity_id = $1 AND new_value->'snapshot'->>'code' = 'KH000513'`, c.ID).Scan(&n); err != nil || n != 1 {
		t.Errorf("nhật ký tạo khách: %d dòng, %v", n, err)
	}
}

func TestKH1_2_TenBatBuoc(t *testing.T) {
	f := newFx(t)
	f.setCounter(10)
	for _, tc := range []struct{ name, want string }{
		{"", "Nhập tên khách"},
		{"   ", "Nhập tên khách"},
		{strings.Repeat("ắ", 121), "Tên khách dài 121 ký tự, tối đa 120"},
	} {
		_, err := customers.Create(f.ctx, f.tx, f.owner, f.now, customers.Input{Name: tc.name})
		var ie *customers.InputError
		if !errors.As(err, &ie) || ie.Msg != tc.want {
			t.Errorf("tên %q: lỗi %v, muốn %q", tc.name, err, tc.want)
		}
	}
	for _, tc := range []struct {
		in   customers.Input
		want string
	}{
		{customers.Input{Name: "A", Phone: strings.Repeat("9", 31)}, "Số điện thoại dài 31 ký tự, tối đa 30"},
		{customers.Input{Name: "A", Address: strings.Repeat("a", 301)}, "Địa chỉ dài 301 ký tự, tối đa 300"},
	} {
		_, err := customers.Create(f.ctx, f.tx, f.owner, f.now, tc.in)
		var ie *customers.InputError
		if !errors.As(err, &ie) || ie.Msg != tc.want {
			t.Errorf("%+v: lỗi %v, muốn %q", tc.in, err, tc.want)
		}
	}
	// Tên đúng 120 ký tự có dấu được; tạo hỏng không ăn số.
	c := f.create(f.owner, customers.Input{Name: strings.Repeat("ắ", 120)})
	if c.Code != "KH000011" {
		t.Errorf("sau các lần tạo hỏng, mã = %s, muốn KH000011", c.Code)
	}
}

func TestKH1_3_TrungSoDienThoai(t *testing.T) {
	f := newFx(t)
	f.setCounter(52)
	a := f.create(f.owner, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019"})
	if a.Code != "KH000053" {
		t.Fatalf("mã = %s", a.Code)
	}
	f.create(f.owner, customers.Input{Name: "Chủ nhà C", Phone: "0900000099"})
	// Gõ khác khoảng trắng, dấu chấm vẫn là trùng.
	for _, phone := range []string{"0900000019", "0900.000.019", " 0900-000-019"} {
		_, err := customers.Create(f.ctx, f.tx, f.staff, f.now, customers.Input{Name: "Chủ nhà B", Phone: phone})
		var de *customers.DuplicatePhoneError
		if !errors.As(err, &de) {
			t.Fatalf("số %q: lỗi %v, muốn DuplicatePhoneError", phone, err)
		}
		if len(de.Codes) != 1 || de.Codes[0] != "KH000053" {
			t.Errorf("số %q: mã trùng %v, muốn [KH000053]", phone, de.Codes)
		}
		if !strings.HasPrefix(de.Error(), "Số này đã có ở KH000053") {
			t.Errorf("lời nhắc %q", de.Error())
		}
	}
	// Không có số: không phải trùng (hai khách không số).
	f.create(f.owner, customers.Input{Name: "Không số 1"})
	f.create(f.owner, customers.Input{Name: "Không số 2"})
	// Xác nhận thì lưu, kể cả trùng hai khách.
	b := f.create(f.staff, customers.Input{Name: "Chủ nhà B", Phone: "0900000019", ConfirmPhone: true})
	_, err := customers.Create(f.ctx, f.tx, f.staff, f.now, customers.Input{Name: "Chủ nhà D", Phone: "0900000019"})
	var de *customers.DuplicatePhoneError
	if !errors.As(err, &de) || strings.Join(de.Codes, ",") != "KH000053,"+b.Code {
		t.Errorf("trùng hai khách: %v", err)
	}
}

func TestKH1_4_Tim(t *testing.T) {
	f := newFx(t)
	f.setCounter(18)
	a := f.create(f.owner, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 019"}) // KH000019
	f.create(f.owner, customers.Input{Name: "Chủ nhà B", Phone: "0911222333"})        // KH000020
	f.create(f.owner, customers.Input{Name: "Anh Tư Kênh", Phone: "0900000190"})      // KH000021
	f.create(f.owner, customers.Input{Name: "Cô Ba 100%_x"})                          // KH000022
	if a.Code != "KH000019" {
		t.Fatalf("mã = %s", a.Code)
	}
	for _, tc := range []struct{ q, want string }{
		{"19", "KH000019"},           // mã chứa (2 chữ số: chưa tìm theo số điện thoại)
		{"kh000019", "KH000019"},     // mã không phân biệt hoa thường
		{"chu nha a", "KH000019"},    // tên không dấu; "Chủ nhà B" không ra dù "nha" chứa chữ a
		{"CHỦ NHÀ A", "KH000019"},    // có dấu, hoa
		{"chủ", "KH000020,KH000019"}, // đầu từ; mới tạo trước khi chưa ai mua
		{"0900 000 019", "KH000019"}, // số điện thoại bỏ khoảng trắng (0900000190 không chứa số này)
		{"0900000019", "KH000019"},
		{"000 019", "KH000021,KH000019"},
		{"tu kenh", "KH000021"},
		{"ư", ""},            // chữ đứng giữa từ không phải đầu từ
		{"100%", "KH000022"}, // % là chữ thường
		{"_", ""},
		{"xyz", ""},
	} {
		got, err := customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: tc.q})
		if err != nil {
			t.Fatalf("%q: %v", tc.q, err)
		}
		if codes(got) != tc.want {
			t.Errorf("tìm %q = %q, muốn %q", tc.q, codes(got), tc.want)
		}
	}
	// Tối đa 20 kết quả.
	for i := 0; i < 25; i++ {
		f.create(f.owner, customers.Input{Name: "Khách Lô"})
	}
	if got, _ := customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: "lo"}); len(got) != 20 {
		t.Errorf("tìm 'lo' ra %d, muốn tối đa 20", len(got))
	}
}

func TestKH1_5_ChiTimThau(t *testing.T) {
	f := newFx(t)
	f.setCounter(2)
	thau := f.create(f.owner, customers.Input{Name: "Thầu Ba", IsContractor: true}) // KH000003
	f.create(f.owner, customers.Input{Name: "Thầu giả (khách)"})
	got, err := customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: "thau", ContractorsOnly: true})
	if err != nil || codes(got) != "KH000003" {
		t.Errorf("ô Thầu tìm 'thau' = %q, %v; muốn KH000003", codes(got), err)
	}
	if !got[0].IsContractor || got[0].ID != thau.ID {
		t.Errorf("kết quả %+v", got[0])
	}
	if got, _ := customers.Search(f.ctx, f.tx, customers.SearchQuery{Text: "thau"}); len(got) != 2 {
		t.Errorf("ô Khách tìm 'thau' ra %d, muốn 2 (thầu vẫn làm khách được)", len(got))
	}
}

func TestKH1_6_QuyenTao(t *testing.T) {
	f := newFx(t)
	f.create(f.staff, customers.Input{Name: "Nhân viên tạo"})
	locked := &auth.User{ID: f.staff.ID, Role: auth.RoleCashier, Perms: map[auth.Perm]bool{auth.PermView: true, auth.PermSell: true}, Active: false}
	if _, err := customers.Create(f.ctx, f.tx, locked, f.now, customers.Input{Name: "X"}); err == nil {
		t.Error("tài khoản đã khóa tạo được khách")
	}
	if _, err := customers.Create(f.ctx, f.tx, nil, f.now, customers.Input{Name: "X"}); err == nil {
		t.Error("chưa đăng nhập tạo được khách")
	}
}

func TestKH1_GetVaKhongCo(t *testing.T) {
	f := newFx(t)
	c := f.create(f.owner, customers.Input{Name: "Chủ nhà A", IsContractor: true})
	got, err := customers.Get(f.ctx, f.tx, c.ID)
	if err != nil || got.Code != c.Code || !got.IsContractor || got.Debt != 0 || got.Orders != 0 || got.LastOrderAt != nil {
		t.Errorf("Get = %+v, %v", got, err)
	}
	if _, err := customers.Get(f.ctx, f.tx, c.ID+1000); !errors.Is(err, customers.ErrNotFound) {
		t.Errorf("khách không có: %v, muốn ErrNotFound", err)
	}
}

// Trường hợp biên: hai thu ngân tạo khách cùng lúc, mỗi người một mã. Chạy hai giao dịch thật (commit), dọn
// sau.
func TestKH1_TaoCungLucKhongTrungMa(t *testing.T) {
	ctx := context.Background()
	pool := testkit.Pool(t)
	var owner *auth.User
	var before int64
	err := pool.QueryRow(ctx, `SELECT last FROM doc_counters WHERE prefix = 'KH'`).Scan(&before)
	if err != nil {
		t.Fatal(err)
	}
	tx0, _ := pool.Begin(ctx)
	if owner, err = auth.CreateUser(ctx, tx0, fmt.Sprintf("chu_cl_%d", time.Now().UnixNano()), "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if err := tx0.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// Nhật ký không xóa được nên người dùng thử còn lại (tên khác nhau mỗi lần); khách, bộ đếm dọn lại.
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM customers WHERE created_by = $1`, owner.ID)
		pool.Exec(ctx, `UPDATE doc_counters SET last = $1 WHERE prefix = 'KH'`, before)
	})
	const n = 6
	var wg sync.WaitGroup
	got := make([]string, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			c, err := customers.Create(ctx, pool, owner, time.Now(), customers.Input{Name: "Cùng lúc"})
			if err == nil {
				got[i] = c.Code
			}
			errs[i] = err
		}(i)
	}
	close(start)
	wg.Wait()
	seen := map[string]bool{}
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("lần %d: %v", i, errs[i])
		}
		if seen[got[i]] {
			t.Errorf("trùng mã %s", got[i])
		}
		seen[got[i]] = true
	}
}
