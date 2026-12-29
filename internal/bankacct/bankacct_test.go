package bankacct_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/bankacct"
	"thuantien/internal/settings"
	"thuantien/internal/testkit"
)

type fx struct {
	t           *testing.T
	ctx         context.Context
	tx          pgx.Tx
	admin, cash *auth.User
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.Tx(t)}
	var err error
	if f.admin, err = auth.CreateUser(f.ctx, f.tx, "quantri_nh", "mat-khau-dai-1", auth.RoleSysAdmin); err != nil {
		t.Fatal(err)
	}
	if f.cash, err = auth.CreateUser(f.ctx, f.tx, "thungan_nh", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fx) add(in bankacct.Input) *bankacct.Account {
	f.t.Helper()
	a, err := bankacct.Add(f.ctx, f.tx, f.admin, in)
	if err != nil {
		f.t.Fatalf("thêm %+v: %v", in, err)
	}
	return a
}

func wantField(t *testing.T, err error, field, msg string) {
	t.Helper()
	var ie *bankacct.InputError
	if !errors.As(err, &ie) || ie.Field != field || !strings.Contains(ie.Msg, msg) {
		t.Errorf("muốn lỗi ô %s %q, được %v", field, msg, err)
	}
}

func (f *fx) auditCount(id int64) int {
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'bank_account' AND entity_id = $1`, id).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// 009 câu chuyện 1.1–1.4: thêm tài khoản; cái đầu là mặc định; ô thiếu, số sai, trùng; ngân hàng không tạo được QR.
func TestTC9_1_ThemTaiKhoan(t *testing.T) {
	f := newFx(t)
	if _, err := bankacct.Add(f.ctx, f.tx, f.cash, bankacct.Input{BankCode: "VCB", AccountNo: "0001", Holder: "A"}); err == nil {
		t.Error("thu ngân không có quyền Sửa thiết lập: phải bị chặn")
	}
	_, err := bankacct.Add(f.ctx, f.tx, f.admin, bankacct.Input{AccountNo: "000011112222", Holder: "CUA HANG"})
	wantField(t, err, "bank", "Chọn ngân hàng")
	_, err = bankacct.Add(f.ctx, f.tx, f.admin, bankacct.Input{BankCode: "XYZ", AccountNo: "000011112222", Holder: "CUA HANG"})
	wantField(t, err, "bank", "Chọn ngân hàng")
	_, err = bankacct.Add(f.ctx, f.tx, f.admin, bankacct.Input{BankCode: "VCB", AccountNo: "  ", Holder: "CUA HANG"})
	wantField(t, err, "account_no", "Ghi số tài khoản")
	for _, no := range []string{"12345", "12345678901234567890", "0001-ABC-22"} {
		_, err = bankacct.Add(f.ctx, f.tx, f.admin, bankacct.Input{BankCode: "VCB", AccountNo: no, Holder: "CUA HANG"})
		wantField(t, err, "account_no", "6 tới 19 chữ số")
	}
	_, err = bankacct.Add(f.ctx, f.tx, f.admin, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: " "})
	wantField(t, err, "holder", "Ghi chủ tài khoản")

	a := f.add(bankacct.Input{BankCode: "VCB", AccountNo: "0000 1111.2222", Holder: "  công ty   thuận tiến ", Label: " VCB công ty "})
	if a.AccountNo != "000011112222" || a.Holder != "CONG TY THUAN TIEN" || a.Label != "VCB công ty" || !a.Default || !a.Active || !a.QR() {
		t.Errorf("tài khoản thêm: %+v", a)
	}
	if a.Bank.Short != "Vietcombank" || a.Display() != "VCB công ty · 0000 1111 2222" {
		t.Errorf("hiện: %q / %q", a.Bank.Short, a.Display())
	}
	if f.auditCount(a.ID) != 1 {
		t.Error("thêm tài khoản phải ghi nhật ký")
	}
	_, err = bankacct.Add(f.ctx, f.tx, f.admin, bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "X"})
	wantField(t, err, "account_no", "đã có")
	b := f.add(bankacct.Input{BankCode: "HSBC", AccountNo: "000099998888", Holder: "CUA HANG"})
	if b.Default || b.QR() || b.Display() != "HSBC · 0000 9999 8888" {
		t.Errorf("tài khoản thứ hai: %+v %q", b, b.Display())
	}
	if w := bankacct.Warning(b); w != "Ngân hàng này không tạo được mã QR" {
		t.Errorf("cảnh báo HSBC: %q", w)
	}
	if bankacct.Warning(a) != "" {
		t.Error("VCB không có cảnh báo")
	}
}

// 1.2, 1.5: đặt mặc định; thôi dùng, dùng lại; mặc định không thôi dùng khi còn tài khoản khác.
func TestTC9_1_MacDinhThoiDung(t *testing.T) {
	f := newFx(t)
	a := f.add(bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "A"})
	b := f.add(bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "B", Default: true})
	list, err := bankacct.Active(f.ctx, f.tx)
	if err != nil || len(list) != 2 || list[0].ID != b.ID || !list[0].Default || list[1].Default {
		t.Fatalf("thêm b mặc định: %+v %v", list, err)
	}
	if err := bankacct.SetDefault(f.ctx, f.tx, f.admin, a.ID); err != nil {
		t.Fatal(err)
	}
	wantField(t, bankacct.Deactivate(f.ctx, f.tx, f.admin, a.ID), "", "mặc định")
	if err := bankacct.Deactivate(f.ctx, f.tx, f.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := bankacct.Active(f.ctx, f.tx); len(list) != 1 || list[0].ID != a.ID {
		t.Errorf("sau thôi dùng b: %+v", list)
	}
	all, _ := bankacct.List(f.ctx, f.tx)
	if len(all) != 2 || all[1].Active {
		t.Errorf("danh sách đủ phải còn b (thôi dùng): %+v", all)
	}
	wantField(t, bankacct.SetDefault(f.ctx, f.tx, f.admin, b.ID), "", "thôi dùng")
	// Tài khoản cuối cùng thôi dùng được: hết mặc định.
	if err := bankacct.Deactivate(f.ctx, f.tx, f.admin, a.ID); err != nil {
		t.Fatalf("thôi dùng tài khoản cuối: %v", err)
	}
	// Dùng lại: chưa có mặc định thì thành mặc định.
	if err := bankacct.Reactivate(f.ctx, f.tx, f.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := bankacct.Get(f.ctx, f.tx, b.ID); got == nil || !got.Active || !got.Default {
		t.Errorf("dùng lại b: %+v", got)
	}
	// Dùng lại trùng số với tài khoản đang dùng: báo trùng.
	c := f.add(bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "A2"})
	wantField(t, bankacct.Reactivate(f.ctx, f.tx, f.admin, a.ID), "", "đã có")
	_ = c
	if err := bankacct.SetDefault(f.ctx, f.tx, f.cash, b.ID); err == nil {
		t.Error("thu ngân đặt mặc định: phải bị chặn")
	}
}

// FR-901: sửa tên gọi, chủ tài khoản; đổi ngân hàng, số khi chưa có khoản nào.
func TestTC9_1_SuaTaiKhoan(t *testing.T) {
	f := newFx(t)
	a := f.add(bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "A"})
	if err := bankacct.Update(f.ctx, f.tx, f.admin, a.ID, bankacct.Input{BankCode: "VBA", AccountNo: "000055556666", Holder: "B", Label: "Agri"}); err != nil {
		t.Fatal(err)
	}
	got, _ := bankacct.Get(f.ctx, f.tx, a.ID)
	if got.BankCode != "VBA" || got.AccountNo != "000055556666" || got.Holder != "B" || got.Label != "Agri" || !got.Default {
		t.Errorf("sau sửa: %+v", got)
	}
	// Có khoản rồi: không đổi ngân hàng, số; vẫn sửa tên gọi được.
	sys := f.admin.ID
	var order int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, discount_amount, charges_total,
		rounding_step, rounding_mode, rounding_adj, amount_due, paid_transfer, created_at)
		VALUES ('BH990101', $1, (SELECT id FROM price_lists WHERE code = 'retail'), 5000, 0, 0, 100, 'down', 0, 5000, 5000, now()) RETURNING id`, sys).Scan(&order); err != nil {
		t.Fatal(err)
	}
	err := bankacct.Update(f.ctx, f.tx, f.admin, a.ID, bankacct.Input{BankCode: "VBA", AccountNo: "000077778888", Holder: "B"})
	wantField(t, err, "account_no", "đã có khoản")
	if err := bankacct.Update(f.ctx, f.tx, f.admin, a.ID, bankacct.Input{BankCode: "VBA", AccountNo: "000055556666", Holder: "B", Label: "Agri 2"}); err != nil {
		t.Errorf("sửa tên gọi khi đã có khoản: %v", err)
	}
	if f.auditCount(a.ID) < 3 {
		t.Error("sửa phải ghi nhật ký")
	}
	if err := bankacct.Update(f.ctx, f.tx, f.admin, 999999, bankacct.Input{BankCode: "VBA", AccountNo: "000055556666", Holder: "B"}); !errors.Is(err, bankacct.ErrNotFound) {
		t.Errorf("tài khoản không có: %v", err)
	}
}

// T5, 1.9, plan mục 1: Resolve.
func TestTC9_1_Resolve(t *testing.T) {
	f := newFx(t)
	if id, err := bankacct.Resolve(f.ctx, f.tx, nil, 5000); err != nil || id != nil {
		t.Errorf("chưa có tài khoản: %v %v; muốn trống", id, err)
	}
	a := f.add(bankacct.Input{BankCode: "VCB", AccountNo: "000011112222", Holder: "A"})
	b := f.add(bankacct.Input{BankCode: "VBA", AccountNo: "000033334444", Holder: "B"})
	if id, err := bankacct.Resolve(f.ctx, f.tx, nil, 5000); err != nil || id == nil || *id != a.ID {
		t.Errorf("không chọn: %v %v; muốn mặc định", id, err)
	}
	if id, err := bankacct.Resolve(f.ctx, f.tx, &b.ID, 5000); err != nil || id == nil || *id != b.ID {
		t.Errorf("chọn b: %v %v", id, err)
	}
	if id, err := bankacct.Resolve(f.ctx, f.tx, &b.ID, 0); err != nil || id != nil {
		t.Errorf("không chuyển khoản: %v %v; muốn trống", id, err)
	}
	bad := int64(999999)
	_, err := bankacct.Resolve(f.ctx, f.tx, &bad, 5000)
	wantField(t, err, "bank_account", "Tài khoản ngân hàng không có hoặc đã thôi dùng")
	if err := bankacct.Deactivate(f.ctx, f.tx, f.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	_, err = bankacct.Resolve(f.ctx, f.tx, &b.ID, 5000)
	wantField(t, err, "bank_account", "thôi dùng")
}

// T11: thiết lập bank.* cũ đủ và khớp thì thành tài khoản đầu tiên, mặc định; chạy lại không thêm.
func TestTC9_1_ChuyenThietLapCu(t *testing.T) {
	f := newFx(t)
	owner, err := auth.CreateUser(f.ctx, f.tx, "chu_nh", "mat-khau-dai-3", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	set := func(k, v string) {
		if err := settings.Set(f.ctx, f.tx, owner, k, v); err != nil {
			t.Fatal(err)
		}
	}
	// Thiếu số tài khoản: không chuyển.
	set(settings.KeyBankName, "Ngân hàng lạ")
	set(settings.KeyBankHolder, "CUA HANG")
	if ok, err := bankacct.ImportLegacy(f.ctx, f.tx); err != nil || ok {
		t.Errorf("thiếu số: %v %v", ok, err)
	}
	// Tên không khớp: không chuyển.
	set(settings.KeyBankAccount, "0000 1111 2222")
	if ok, err := bankacct.ImportLegacy(f.ctx, f.tx); err != nil || ok {
		t.Errorf("tên lạ: %v %v", ok, err)
	}
	set(settings.KeyBankName, "Ngân hàng TMCP Ngoại Thương Việt Nam")
	if ok, err := bankacct.ImportLegacy(f.ctx, f.tx); err != nil || !ok {
		t.Fatalf("đủ: %v %v", ok, err)
	}
	list, _ := bankacct.Active(f.ctx, f.tx)
	if len(list) != 1 || list[0].BankCode != "VCB" || list[0].AccountNo != "000011112222" || list[0].Holder != "CUA HANG" || !list[0].Default {
		t.Errorf("tài khoản chuyển: %+v", list)
	}
	if ok, _ := bankacct.ImportLegacy(f.ctx, f.tx); ok {
		t.Error("chạy lại không được thêm")
	}
}
