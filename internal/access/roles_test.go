package access_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/access"
	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 2 [QT-01]: vai trò, quyền riêng, không tự nâng quyền (đề xuất 17, 18).

func (f *fx) reload(u *auth.User) *auth.User {
	f.t.Helper()
	got, err := auth.UserByID(f.ctx, f.tx, u.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return got
}

func wantInput(t *testing.T, what string, err error, part string) {
	t.Helper()
	var ie *access.InputError
	var fe access.FieldErrors
	switch {
	case errors.As(err, &ie):
		if !strings.Contains(ie.Msg, part) {
			t.Errorf("%s: lời báo %q, muốn có %q", what, ie.Msg, part)
		}
	case errors.As(err, &fe):
		if !strings.Contains(fe.Error(), part) {
			t.Errorf("%s: lời báo %q, muốn có %q", what, fe.Error(), part)
		}
	default:
		t.Errorf("%s: muốn lời báo %q, được %v", what, part, err)
	}
}

// Kiểm độc lập câu chuyện 2: quyền riêng thắng vai trò; quyền không sửa riêng đổi theo vai trò; Trả về quyền của vai trò.
func TestQT2_KiemDocLap(t *testing.T) {
	f := newFx(t)
	lan, mai := f.user("lan", auth.RoleCashier), f.user("mai", auth.RoleCashier)
	tn := f.roleID("Thu ngân")
	if err := access.SetOverride(f.ctx, f.tx, f.boss, lan.ID, auth.PermViewCost, access.On); err != nil {
		t.Fatal(err)
	}
	if !auth.Can(f.reload(lan), auth.PermViewCost) || auth.Can(f.reload(mai), auth.PermViewCost) {
		t.Error("bật riêng Xem giá vốn chỉ cho lan")
	}
	if err := access.SetRolePerm(f.ctx, f.tx, f.boss, tn, auth.PermCount, true); err != nil {
		t.Fatal(err)
	}
	if !auth.Can(f.reload(lan), auth.PermCount) || !auth.Can(f.reload(mai), auth.PermCount) {
		t.Error("thêm Lập phiếu kiểm cho Thu ngân: lan và mai phải có")
	}
	if err := access.SetOverride(f.ctx, f.tx, f.boss, mai.ID, auth.PermCancelSale, access.Off); err != nil {
		t.Fatal(err)
	}
	if err := access.SetRolePerm(f.ctx, f.tx, f.boss, tn, auth.PermCancelSale, true); err != nil {
		t.Fatal(err)
	}
	if !auth.Can(f.reload(lan), auth.PermCancelSale) || auth.Can(f.reload(mai), auth.PermCancelSale) {
		t.Error("tắt riêng Hủy đơn của mai thắng quyền vai trò")
	}
	if err := access.ClearOverrides(f.ctx, f.tx, f.boss, lan.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.reload(lan); auth.Can(got, auth.PermViewCost) || !auth.Can(got, auth.PermCount) {
		t.Error("Trả về quyền của vai trò: lan mất Xem giá vốn, giữ quyền vai trò")
	}
	if err := access.SetOverride(f.ctx, f.tx, f.boss, mai.ID, auth.PermCancelSale, access.FromRole); err != nil {
		t.Fatal(err)
	}
	if !auth.Can(f.reload(mai), auth.PermCancelSale) {
		t.Error("đặt lại Theo vai trò: mai có Hủy đơn theo vai trò")
	}
	// 2.9: nhật ký "từ → sang".
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1 AND field = 'perm:view_cost'
		AND old_value->>'text' = 'Theo vai trò' AND new_value->>'text' = 'Bật riêng'`, lan.ID); n != 1 {
		t.Errorf("nhật ký bật riêng: %d dòng", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'role' AND entity_id = $1 AND field = 'perm:count'
		AND old_value->>'text' = 'không' AND new_value->>'text' = 'có'`, tn); n != 1 {
		t.Errorf("nhật ký quyền vai trò: %d dòng", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1 AND field = 'perms'
		AND new_value->>'text' = 'Theo vai trò Thu ngân'`, lan.ID); n != 1 {
		t.Errorf("nhật ký trả về quyền vai trò: %d dòng", n)
	}
}

// 2.1, 2.2, 2.3: danh sách vai trò (số quyền, tài khoản, quyền riêng); Giám đốc không sửa, xóa được; + Vai trò chép
// quyền, tên không trùng; xóa khi còn tài khoản bị chặn.
func TestQT2_VaiTro(t *testing.T) {
	f := newFx(t)
	lan := f.user("lan", auth.RoleCashier)
	f.user("mai", auth.RoleCashier)
	if err := access.SetOverride(f.ctx, f.tx, f.boss, lan.ID, auth.PermViewCost, access.On); err != nil {
		t.Fatal(err)
	}
	roles, err := access.Roles(f.ctx, f.tx)
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != 5 || roles[0].Name != "Giám đốc" || !roles[0].Director || roles[0].Perms != len(auth.Perms) {
		t.Fatalf("vai trò: %+v", roles)
	}
	for _, r := range roles {
		if r.Name == "Thu ngân" && (r.Perms != 3 || r.Accounts != 2 || r.Overriders != 1) { // view, sell, cash_slip (009 T6)
			t.Errorf("Thu ngân: %+v; muốn 3 quyền, 2 tài khoản, 1 có quyền riêng", r)
		}
	}
	tn := f.roleID("Thu ngân")
	d, err := access.Role(f.ctx, f.tx, tn)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Has[auth.PermSell] || d.Has[auth.PermViewCost] || len(d.Overrides[auth.PermViewCost]) != 1 ||
		d.Overrides[auth.PermViewCost][0] != (access.Override{Username: "lan", Allow: true}) || strings.Join(d.Usernames, ",") != "lan,mai" {
		t.Errorf("vai trò Thu ngân: %+v", d)
	}

	gd := f.roleID("Giám đốc")
	wantInput(t, "sửa quyền Giám đốc", access.SetRolePerm(f.ctx, f.tx, f.boss, gd, auth.PermViewCost, false), "Giám đốc luôn có mọi quyền")
	wantInput(t, "đổi tên Giám đốc", access.RenameRole(f.ctx, f.tx, f.boss, gd, "Chủ"), "không sửa")
	wantInput(t, "xóa Giám đốc", access.DeleteRole(f.ctx, f.tx, f.boss, gd), "không xóa")

	_, err = access.CreateRole(f.ctx, f.tx, f.boss, " thu NGÂN ", 0)
	wantField(t, err, "name", "đã có")
	_, err = access.CreateRole(f.ctx, f.tx, f.boss, "  ", 0)
	wantField(t, err, "name", "Ghi tên")
	ca, err := access.CreateRole(f.ctx, f.tx, f.boss, "Thu ngân ca tối", tn)
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := access.Role(f.ctx, f.tx, ca); d == nil || !d.Has[auth.PermSell] || !d.Has[auth.PermView] || !d.Has[auth.PermCashSlip] || d.Perms != 3 {
		t.Errorf("chép quyền Thu ngân: %+v", d)
	}
	empty, err := access.CreateRole(f.ctx, f.tx, f.boss, "Thử", 0)
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := access.Role(f.ctx, f.tx, empty); d.Perms != 0 {
		t.Errorf("vai trò trống có %d quyền", d.Perms)
	}
	wantField(t, access.RenameRole(f.ctx, f.tx, f.boss, empty, "Quản lý"), "name", "đã có")
	if err := access.RenameRole(f.ctx, f.tx, f.boss, empty, "Thử việc"); err != nil {
		t.Fatal(err)
	}
	wantInput(t, "xóa vai trò còn tài khoản", access.DeleteRole(f.ctx, f.tx, f.boss, tn), "còn 2 tài khoản")
	if err := access.DeleteRole(f.ctx, f.tx, f.boss, empty); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Role(f.ctx, f.tx, empty); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("vai trò đã xóa: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'role' AND entity_id = $1 AND action IN ('create', 'update', 'delete')`, empty); n != 3 {
		t.Errorf("nhật ký tạo, đổi tên, xóa vai trò: %d", n)
	}
	wantForbidden(t, "Thu ngân tạo vai trò", func() error { _, err := access.CreateRole(f.ctx, f.tx, lan, "X", 0); return err }())
}

// 2.7, đề xuất 17: Quản trị hệ thống (có Sửa phân quyền, không có Xem giá vốn) không cấp được Xem giá vốn cho vai trò
// hay quyền riêng, không gán vai trò Giám đốc; không ai sửa quyền, vai trò của chính mình.
func TestQT2_KhongTuNangQuyen(t *testing.T) {
	f := newFx(t)
	lan := f.user("lan", auth.RoleCashier)
	tn, ql, gd := f.roleID("Thu ngân"), f.roleID("Quản lý"), f.roleID("Giám đốc")
	wantInput(t, "cấp Xem giá vốn cho vai trò", access.SetRolePerm(f.ctx, f.tx, f.admin, tn, auth.PermViewCost, true), "Xem giá vốn")
	wantInput(t, "bật riêng Xem giá vốn", access.SetOverride(f.ctx, f.tx, f.admin, lan.ID, auth.PermViewCost, access.On), "Xem giá vốn")
	wantInput(t, "gán vai trò Quản lý", access.SetRole(f.ctx, f.tx, f.admin, lan.ID, ql), "Xem giá vốn")
	wantInput(t, "gán vai trò Giám đốc", access.SetRole(f.ctx, f.tx, f.admin, lan.ID, gd), "Chỉ Giám đốc")
	_, err := access.CreateRole(f.ctx, f.tx, f.admin, "Như Quản lý", ql)
	wantField(t, err, "copy", "Xem giá vốn")
	// Tắt riêng rồi trả về theo vai trò cũng là cấp lại: vai trò có quyền người làm không có thì chặn.
	if err := access.SetOverride(f.ctx, f.tx, f.boss, lan.ID, auth.PermCount, access.On); err != nil {
		t.Fatal(err)
	}
	if err := access.SetRolePerm(f.ctx, f.tx, f.boss, tn, auth.PermViewCost, true); err != nil {
		t.Fatal(err)
	}
	if err := access.SetOverride(f.ctx, f.tx, f.boss, lan.ID, auth.PermViewCost, access.Off); err != nil {
		t.Fatal(err)
	}
	wantInput(t, "trả về theo vai trò có Xem giá vốn", access.SetOverride(f.ctx, f.tx, f.admin, lan.ID, auth.PermViewCost, access.FromRole), "Xem giá vốn")
	wantInput(t, "Trả về quyền của vai trò có Xem giá vốn", access.ClearOverrides(f.ctx, f.tx, f.admin, lan.ID), "Xem giá vốn")
	if got := f.reload(lan); auth.Can(got, auth.PermViewCost) || !auth.Can(got, auth.PermCount) {
		t.Error("lần bị chặn không được đổi quyền")
	}
	// Bớt quyền, cấp quyền mình có thì được.
	if err := access.SetOverride(f.ctx, f.tx, f.admin, lan.ID, auth.PermSell, access.Off); err != nil {
		t.Errorf("tắt riêng Bán hàng: %v", err)
	}
	if err := access.SetOverride(f.ctx, f.tx, f.admin, lan.ID, auth.PermViewAudit, access.On); err != nil {
		t.Errorf("bật riêng Xem nhật ký (người làm có): %v", err)
	}
	// Chính mình.
	wantInput(t, "sửa quyền riêng chính mình", access.SetOverride(f.ctx, f.tx, f.admin, f.admin.ID, auth.PermView, access.Off), "chính mình")
	wantInput(t, "đổi vai trò chính mình", access.SetRole(f.ctx, f.tx, f.admin, f.admin.ID, tn), "chính mình")
	wantInput(t, "trả về quyền chính mình", access.ClearOverrides(f.ctx, f.tx, f.admin, f.admin.ID), "chính mình")
	wantInput(t, "sửa vai trò của mình", access.SetRolePerm(f.ctx, f.tx, f.admin, f.roleID("Quản trị hệ thống"), auth.PermCount, false), "chính mình")
	wantInput(t, "Giám đốc tự đổi vai trò", access.SetRole(f.ctx, f.tx, f.boss, f.boss.ID, tn), "chính mình")
	// Quyền riêng của tài khoản Giám đốc vô nghĩa (luôn có mọi quyền).
	gd2 := f.user("giamdoc2", auth.RoleDirector)
	wantInput(t, "quyền riêng Giám đốc", access.SetOverride(f.ctx, f.tx, f.boss, gd2.ID, auth.PermViewCost, access.Off), "Giám đốc luôn có mọi quyền")
	wantInput(t, "quyền lạ", access.SetOverride(f.ctx, f.tx, f.boss, lan.ID, auth.Perm("bay"), access.On), "không có quyền")
	wantForbidden(t, "Thu ngân sửa quyền", access.SetOverride(f.ctx, f.tx, lan, lan.ID, auth.PermSell, access.Off))
}

// 2.6: đổi vai trò bỏ hết quyền riêng, đăng xuất mọi máy. Giám đốc đang dùng cuối cùng: test hai Giám đốc đổi nhau
// (một mình thì không tự đổi được vai trò của mình).
func TestQT2_DoiVaiTro(t *testing.T) {
	f := newFx(t)
	lan := f.user("lan", auth.RoleCashier)
	for _, p := range []auth.Perm{auth.PermViewCost, auth.PermCount} {
		if err := access.SetOverride(f.ctx, f.tx, f.boss, lan.ID, p, access.On); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := login(f, "lan", "mat-khau-lan"); err != nil {
		t.Fatal(err)
	}
	if err := access.SetRole(f.ctx, f.tx, f.boss, lan.ID, f.roleID("Thủ kho")); err != nil {
		t.Fatal(err)
	}
	got := f.reload(lan)
	if got.Role != auth.RoleStorekeeper || auth.Can(got, auth.PermViewCost) || !auth.Can(got, auth.PermPurchase) {
		t.Errorf("sau đổi vai trò: %+v", got)
	}
	if n := f.count(`SELECT count(*) FROM user_perms WHERE user_id = $1`, lan.ID); n != 0 {
		t.Errorf("còn %d quyền riêng", n)
	}
	if n := f.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, lan.ID); n != 0 {
		t.Errorf("đổi vai trò phải đăng xuất mọi máy: còn %d phiên", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1 AND field = 'role'
		AND old_value->>'text' = 'Thu ngân (2 quyền riêng)' AND new_value->>'text' = 'Thủ kho'`, lan.ID); n != 1 {
		t.Errorf("nhật ký đổi vai trò: %d", n)
	}
	gd2 := f.user("giamdoc2", auth.RoleDirector)
	if err := access.SetRole(f.ctx, f.tx, f.boss, gd2.ID, f.roleID("Quản lý")); err != nil {
		t.Fatalf("đổi vai trò một trong hai Giám đốc: %v", err)
	}
	if err := access.Lock(f.ctx, f.tx, f.boss, gd2.ID); err != nil {
		t.Fatal(err)
	}
	if err := access.SetRole(f.ctx, f.tx, f.boss, gd2.ID, f.roleID("Giám đốc")); err != nil {
		t.Fatal(err) // gán Giám đốc cho tài khoản đã khóa: được, vẫn chỉ một Giám đốc đang dùng
	}
}

// Đề xuất 18: hai Giám đốc đổi vai trò của nhau cùng lúc: một lần được, lần kia bị chặn.
func TestQT2_HaiGiamDocDoiVaiTroNhau(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	a, err := auth.CreateUser(ctx, pool, "gd_a", "mat-khau-gd-a", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.CreateUser(ctx, pool, "gd_b", "mat-khau-gd-b", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	var ql int64
	if err := pool.QueryRow(ctx, `SELECT id FROM roles WHERE name = 'Quản lý'`).Scan(&ql); err != nil {
		t.Fatal(err)
	}
	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := access.SetRole(ctx, txA, a, b.ID, ql); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- access.SetRole(ctx, pool, b, a.ID, ql) }()
	time.Sleep(300 * time.Millisecond)
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Error("lần đổi thứ hai làm mất Giám đốc cuối cùng")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users u JOIN roles r ON r.id = u.role_id WHERE r.is_director AND u.active`).Scan(&n); err != nil || n != 1 {
		t.Errorf("còn %d Giám đốc đang dùng %v; muốn 1", n, err)
	}
}
