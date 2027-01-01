package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// specs/007-tai-khoan-phan-quyen FR-503: 18 quyền, mỗi quyền một mã, tên, nhóm. 009 T6 thêm 3 quyền nhóm "Quỹ, công nợ"; 010 T1 thêm "Xem báo cáo" nhóm "Báo cáo".
func TestQT3_DanhSachQuyen(t *testing.T) {
	want := []auth.Perm{"view", "edit_catalog", "edit_price", "view_cost", "sell", "sell_below_floor", "return_any",
		"cancel_sale", "manage_customers", "purchase", "cancel_purchase", "count", "approve_count", "manage_staff",
		"view_staff_private", "manage_access", "admin", "view_audit", "cash_slip", "manage_cash", "view_debts", "view_reports"}
	if len(auth.Perms) != len(want) {
		t.Fatalf("có %d quyền; muốn %d", len(auth.Perms), len(want))
	}
	groups := map[string]bool{}
	for i, p := range auth.Perms {
		if p.Code != want[i] {
			t.Errorf("quyền %d là %q; muốn %q", i, p.Code, want[i])
		}
		if p.Name == "" || p.Group == "" {
			t.Errorf("quyền %q thiếu tên hay nhóm", p.Code)
		}
		groups[p.Group] = true
		if !auth.KnownPerm(p.Code) {
			t.Errorf("KnownPerm(%q) = false", p.Code)
		}
	}
	if len(groups) != 6 {
		t.Errorf("có %d nhóm quyền; muốn 6 (Hàng hóa, Bán hàng khách, Kho, Nhân sự hệ thống, Quỹ công nợ, Báo cáo)", len(groups))
	}
	if auth.KnownPerm("manage_delivery_setup") || auth.KnownPerm("") {
		t.Error("mã quyền lạ phải không có trong danh sách")
	}
}

// Mã quyền trong bảng role_perms, user_perms đều có trong danh sách (quyền gõ sai trong migration là đỏ).
func TestQT3_MaQuyenTrongBangDeuCo(t *testing.T) {
	tx := testkit.Tx(t)
	rows, err := tx.Query(context.Background(), `SELECT perm FROM role_perms UNION SELECT perm FROM user_perms`)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if !auth.KnownPerm(auth.Perm(p)) {
			t.Errorf("bảng có mã quyền lạ %q", p)
		}
	}
}

// FR-504: quyền mặc định từng vai trò, đọc qua phiên như lúc nhận lệnh (research R2).
func TestQT2_QuyenMacDinhTheoVaiTro(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	notManager := map[auth.Perm]bool{"view_staff_private": true, "manage_access": true, "admin": true, "view_audit": true}
	has := map[auth.Role]func(auth.Perm) bool{
		auth.RoleDirector: func(auth.Perm) bool { return true },
		auth.RoleManager:  func(p auth.Perm) bool { return !notManager[p] },
		auth.RoleCashier:  func(p auth.Perm) bool { return p == "view" || p == "sell" || p == "cash_slip" }, // cash_slip: 009 T6
		auth.RoleStorekeeper: func(p auth.Perm) bool {
			return p == "view" || p == "edit_catalog" || p == "purchase" || p == "count"
		},
		auth.RoleSysAdmin: func(p auth.Perm) bool {
			return p == "view" || p == "manage_access" || p == "admin" || p == "view_audit"
		},
	}
	now := time.Now()
	i := 0
	for role, want := range has {
		i++
		u, err := auth.CreateUser(ctx, tx, "vai_tro_"+itoa(i), "mat-khau-dai-du", role)
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		got := sessionUser(t, tx, u.ID, now)
		if got.Role != role || got.RoleID == 0 {
			t.Errorf("vai trò đọc được %q (%d); muốn %q", got.Role, got.RoleID, role)
		}
		if got.Director != (role == auth.RoleDirector) {
			t.Errorf("%s: Director = %v", role, got.Director)
		}
		for _, p := range auth.Perms {
			if auth.Can(got, p.Code) != want(p.Code) {
				t.Errorf("%s quyền %s = %v; muốn %v", role, p.Code, auth.Can(got, p.Code), want(p.Code))
			}
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func sessionUser(t *testing.T, tx pgx.Tx, id int64, now time.Time) *auth.User {
	t.Helper()
	token, err := auth.NewSession(context.Background(), tx, id, now)
	if err != nil {
		t.Fatal(err)
	}
	u, err := auth.UserBySession(context.Background(), tx, token, now)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// Quyết định 3: quyền riêng thắng vai trò (bật riêng, tắt riêng); Giám đốc luôn đủ; tài khoản khóa không quyền
// nào; đổi quyền vai trò có hiệu lực ở lần đọc phiên kế tiếp (đề xuất 19).
func TestQT2_QuyenRieng(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	now := time.Now()
	lan, err := auth.CreateUser(ctx, tx, "lan_qr", "mat-khau-dai-du", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	kho, err := auth.CreateUser(ctx, tx, "kho_qr", "mat-khau-dai-du", auth.RoleStorekeeper)
	if err != nil {
		t.Fatal(err)
	}
	gd, err := auth.CreateUser(ctx, tx, "gd_qr", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'view_cost', true)`, lan.ID)
	exec(`INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'sell', false)`, lan.ID)
	exec(`INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'edit_catalog', false)`, kho.ID)
	exec(`INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'view_cost', false)`, gd.ID)

	u := sessionUser(t, tx, lan.ID, now)
	if !auth.Can(u, "view_cost") {
		t.Error("bật riêng Xem giá vốn cho Thu ngân phải có quyền")
	}
	if auth.Can(u, "sell") {
		t.Error("tắt riêng Bán hàng phải mất quyền dù vai trò có")
	}
	if !auth.Can(u, "view") {
		t.Error("quyền vai trò không có dòng riêng giữ nguyên")
	}
	if k := sessionUser(t, tx, kho.ID, now); auth.Can(k, "edit_catalog") || !auth.Can(k, "purchase") {
		t.Error("Thủ kho tắt riêng Sửa danh mục: mất đúng quyền đó")
	}
	if g := sessionUser(t, tx, gd.ID, now); !auth.Can(g, "view_cost") {
		t.Error("Giám đốc luôn đủ quyền, dòng tắt riêng không có tác dụng")
	}

	// Đổi quyền của vai trò: lần đọc phiên kế tiếp thấy ngay, không cần đăng nhập lại.
	token, err := auth.NewSession(ctx, tx, kho.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if k, _ := auth.UserBySession(ctx, tx, token, now); auth.Can(k, "sell") {
		t.Fatal("Thủ kho mặc định không bán hàng")
	}
	exec(`INSERT INTO role_perms (role_id, perm) SELECT id, 'sell' FROM roles WHERE name = 'Thủ kho'`)
	if k, _ := auth.UserBySession(ctx, tx, token, now); !auth.Can(k, "sell") {
		t.Error("thêm quyền cho vai trò phải có hiệu lực ở lần bấm kế tiếp")
	}

	// Tài khoản khóa: đọc theo mã vẫn ra nhưng không quyền nào.
	exec(`UPDATE users SET active = false WHERE id = $1`, lan.ID)
	off, err := auth.UserByID(ctx, tx, lan.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range auth.Perms {
		if auth.Can(off, p.Code) {
			t.Errorf("tài khoản khóa còn quyền %s", p.Code)
		}
	}
	if auth.Can(&auth.User{Active: true}, "view") || auth.Can(nil, "view") {
		t.Error("tài khoản không quyền nào hay chưa đăng nhập phải không có quyền")
	}
	if !auth.Can(&auth.User{Active: true, Perms: map[auth.Perm]bool{"view": true}}, "view") {
		t.Error("Can đọc Perms")
	}
}

// Đề xuất 19: đăng xuất mọi máy trừ máy đang dùng (tự đổi mật khẩu).
func TestQT1_DangXuatMayKhac(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	now := time.Now()
	u, err := auth.CreateUser(ctx, tx, "dx_test", "mat-khau-dai-du", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	keep, _ := auth.NewSession(ctx, tx, u.ID, now)
	other, _ := auth.NewSession(ctx, tx, u.ID, now)
	if err := auth.EndSessions(ctx, tx, u.ID, keep); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(ctx, tx, keep, now); err != nil {
		t.Errorf("máy đang dùng phải còn đăng nhập: %v", err)
	}
	if _, err := auth.UserBySession(ctx, tx, other, now); err == nil {
		t.Error("máy khác phải bị đăng xuất")
	}
	if err := auth.EndSessions(ctx, tx, u.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(ctx, tx, keep, now); err == nil {
		t.Error("không giữ máy nào: mọi máy bị đăng xuất")
	}
}

// data-model.md users.last_login_at: ghi khi đăng nhập đúng; sai mật khẩu không ghi.
func TestQT1_LanDangNhapCuoi(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "lan_cuoi", "mat-khau-dai-du", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	if _, _, err := auth.Login(ctx, tx, auth.Attempt{Username: "lan_cuoi", Password: "sai-mat-khau-roi", IP: "1.1.1.1", At: at}); err == nil {
		t.Fatal("sai mật khẩu phải lỗi")
	}
	var last *time.Time
	if err := tx.QueryRow(ctx, `SELECT last_login_at FROM users WHERE id = $1`, u.ID).Scan(&last); err != nil || last != nil {
		t.Fatalf("sai mật khẩu ghi last_login_at %v %v", last, err)
	}
	if _, _, err := auth.Login(ctx, tx, auth.Attempt{Username: "LAN_CUOI", Password: "mat-khau-dai-du", IP: "1.1.1.1", At: at.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT last_login_at FROM users WHERE id = $1`, u.ID).Scan(&last); err != nil || last == nil || !last.Equal(at.Add(time.Minute)) {
		t.Errorf("last_login_at %v %v; muốn %v", last, err, at.Add(time.Minute))
	}
}
