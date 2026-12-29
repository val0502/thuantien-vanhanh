package access_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/access"
	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 1 [QT-01]: tạo tài khoản, đặt lại mật khẩu, khóa, mở khóa.

type fx struct {
	t     *testing.T
	ctx   context.Context
	tx    pgx.Tx
	now   time.Time
	boss  *auth.User // Giám đốc
	admin *auth.User // Quản trị hệ thống
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.Tx(t), now: time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local)}
	f.boss = f.user("giamdoc", auth.RoleDirector)
	f.admin = f.user("quantri", auth.RoleSysAdmin)
	return f
}

func (f *fx) user(name string, role auth.Role) *auth.User {
	f.t.Helper()
	u, err := auth.CreateUser(f.ctx, f.tx, name, "mat-khau-"+name, role)
	if err != nil {
		f.t.Fatal(err)
	}
	return u
}

func (f *fx) roleID(name string) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM roles WHERE name = $1`, name).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) employee(name string, active bool) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO employees (name, active, job_id) VALUES ($1, $2, (SELECT id FROM jobs WHERE name = 'Thu ngân')) RETURNING id`,
		name, active).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.tx.QueryRow(f.ctx, sql, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func wantField(t *testing.T, err error, field, part string) {
	t.Helper()
	var fe access.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("muốn lỗi ô %s, được %v", field, err)
	}
	if !strings.Contains(fe[field], part) {
		t.Errorf("lỗi ô %s = %q; muốn có %q (mọi lỗi: %v)", field, fe[field], part, fe)
	}
}

func wantForbidden(t *testing.T, what string, err error) {
	t.Helper()
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) {
		t.Errorf("%s: muốn ForbiddenError, được %v", what, err)
	}
}

func login(f *fx, name, pass string) (*auth.User, string, error) {
	return auth.Login(f.ctx, f.tx, auth.Attempt{Username: name, Password: pass, IP: "10.0.0.1", Device: "may-" + name, At: f.now})
}

// 1.3, đề xuất 20: tạo tài khoản bắt đổi mật khẩu tạm; tên trùng không phân biệt hoa thường; nhật ký không có mật khẩu.
func TestQT1_3_TaoTaiKhoan(t *testing.T) {
	f := newFx(t)
	lanEmp := f.employee("Lan", true)
	a, err := access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "  lan ", Password: "tam-thoi-123",
		RoleID: f.roleID("Thu ngân"), EmployeeID: &lanEmp})
	if err != nil {
		t.Fatal(err)
	}
	if a.Username != "lan" || a.Role != "Thu ngân" || !a.MustChange || !a.Active || a.EmployeeName != "Lan" {
		t.Errorf("tài khoản tạo ra %+v", a)
	}
	u, _, err := login(f, "lan", "tam-thoi-123")
	if err != nil || !u.MustChange {
		t.Fatalf("đăng nhập mật khẩu tạm: %v %+v", err, u)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1 AND action = 'create'`, a.ID); n != 1 {
		t.Errorf("nhật ký tạo %d dòng", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND (old_value::text LIKE '%tam-thoi%' OR new_value::text LIKE '%tam-thoi%')`); n != 0 {
		t.Error("nhật ký có mật khẩu")
	}

	tn := f.roleID("Thu ngân")
	_, err = access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "LAN", Password: "mat-khau-khac-1", RoleID: tn})
	wantField(t, err, "username", "đã có")
	_, err = access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "mai", Password: "ngan", RoleID: tn})
	wantField(t, err, "password", "10 ký tự")
	_, err = access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "mai", Password: "mat-khau-mai-1"})
	wantField(t, err, "role", "Chọn vai trò")
	_, err = access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "", Password: "mat-khau-mai-1", RoleID: tn})
	wantField(t, err, "username", "Ghi tên đăng nhập")
	_, err = access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "mai", Password: "mat-khau-mai-1", RoleID: tn, EmployeeID: &lanEmp})
	wantField(t, err, "employee", "đã có tài khoản")
	gone := f.employee("Nghỉ", false)
	_, err = access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "mai", Password: "mat-khau-mai-1", RoleID: tn, EmployeeID: &gone})
	wantField(t, err, "employee", "đã nghỉ")
	// Nhiều ô sai báo cùng lúc.
	_, err = access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "lan", Password: "x"})
	var fe access.FieldErrors
	if !errors.As(err, &fe) || len(fe) != 3 {
		t.Errorf("ba ô sai phải báo cả ba: %v", err)
	}
	// Không nối nhân viên, có ghi chú: được.
	if _, err := access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "ketoan", Password: "mat-khau-kt-11", RoleID: tn,
		Note: "tài khoản kế toán thuê ngoài"}); err != nil {
		t.Errorf("tài khoản không nối nhân viên: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM users WHERE lower(username) IN ('lan', 'mai', 'ketoan')`); n != 2 {
		t.Errorf("số tài khoản %d; muốn 2 (lan, ketoan)", n)
	}
}

// FR-507, đề xuất 17: không quyền Sửa phân quyền thì bị chặn; Quản trị hệ thống không gán được vai trò Giám đốc, hay
// vai trò có quyền mình không có.
func TestQT1_3_KhongTuNangQuyen(t *testing.T) {
	f := newFx(t)
	cashier := f.user("thungan", auth.RoleCashier)
	_, err := access.CreateUser(f.ctx, f.tx, cashier, access.UserInput{Username: "x1", Password: "mat-khau-x1-1", RoleID: f.roleID("Thu ngân")})
	wantForbidden(t, "Thu ngân tạo tài khoản", err)
	_, err = access.CreateUser(f.ctx, f.tx, f.admin, access.UserInput{Username: "x2", Password: "mat-khau-x2-1", RoleID: f.roleID("Giám đốc")})
	wantField(t, err, "role", "Chỉ Giám đốc")
	_, err = access.CreateUser(f.ctx, f.tx, f.admin, access.UserInput{Username: "x3", Password: "mat-khau-x3-1", RoleID: f.roleID("Quản lý")})
	wantField(t, err, "role", "Xem giá vốn")
	if _, err := access.CreateUser(f.ctx, f.tx, f.admin, access.UserInput{Username: "x4", Password: "mat-khau-x4-1", RoleID: f.roleID("Quản trị hệ thống")}); err != nil {
		t.Errorf("Quản trị hệ thống tạo tài khoản vai trò của mình: %v", err)
	}
	if _, err := access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "x5", Password: "mat-khau-x5-1", RoleID: f.roleID("Giám đốc")}); err != nil {
		t.Errorf("Giám đốc gán Giám đốc: %v", err)
	}
}

// 1.5: đặt lại mật khẩu: mật khẩu tạm mới, đăng xuất mọi máy, quên máy quen, phải đổi; không ghi mật khẩu.
func TestQT1_5_DatLaiMatKhau(t *testing.T) {
	f := newFx(t)
	lan := f.user("lan", auth.RoleCashier)
	_, token, err := login(f, "lan", "mat-khau-lan")
	if err != nil {
		t.Fatal(err)
	}
	if err := access.ResetPassword(f.ctx, f.tx, f.boss, lan.ID, "ngan"); err == nil {
		t.Error("mật khẩu tạm ngắn phải bị chặn")
	}
	if err := access.ResetPassword(f.ctx, f.tx, f.boss, lan.ID, "tam-moi-12345"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(f.ctx, f.tx, token, f.now); err == nil {
		t.Error("đặt lại mật khẩu phải đăng xuất mọi máy")
	}
	if n := f.count(`SELECT count(*) FROM trusted_devices WHERE user_id = $1`, lan.ID); n != 0 {
		t.Errorf("còn %d máy quen", n)
	}
	if _, _, err := login(f, "lan", "mat-khau-lan"); err == nil {
		t.Error("mật khẩu cũ còn dùng được")
	}
	u, _, err := login(f, "lan", "tam-moi-12345")
	if err != nil || !u.MustChange {
		t.Errorf("mật khẩu tạm mới: %v %+v", err, u)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1 AND action = 'reset_password'
		AND old_value IS NULL AND new_value IS NULL`, lan.ID); n != 1 {
		t.Errorf("nhật ký đặt lại mật khẩu %d dòng (không ghi giá trị)", n)
	}
	// Quản trị hệ thống không đặt lại được mật khẩu Giám đốc (sẽ đăng nhập thay được Giám đốc).
	wantForbidden(t, "Quản trị đặt lại mật khẩu Giám đốc", access.ResetPassword(f.ctx, f.tx, f.admin, f.boss.ID, "tam-moi-12345"))
	// Quản trị hệ thống không có quyền Bán hàng của Thu ngân: không đặt lại được (đặc tả 1.5, anh Dũng chốt 27/12/2026).
	var ie *access.InputError
	if err := access.ResetPassword(f.ctx, f.tx, f.admin, lan.ID, "tam-moi-67890"); !errors.As(err, &ie) {
		t.Errorf("Quản trị đặt lại mật khẩu Thu ngân: %v", err)
	}
	wantForbidden(t, "Thu ngân đặt lại mật khẩu", access.ResetPassword(f.ctx, f.tx, lan, f.admin.ID, "tam-moi-12345"))
}

// 1.6, đề xuất 18: khóa thì đăng xuất ngay, không đăng nhập được (lời báo chung); không tự khóa; luôn còn một Giám đốc
// đang dùng; mở khóa đăng nhập lại được.
func TestQT1_6_KhoaMoKhoa(t *testing.T) {
	f := newFx(t)
	lan := f.user("lan", auth.RoleCashier)
	_, token, err := login(f, "lan", "mat-khau-lan")
	if err != nil {
		t.Fatal(err)
	}
	if err := access.Lock(f.ctx, f.tx, f.boss, lan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.UserBySession(f.ctx, f.tx, token, f.now); err == nil {
		t.Error("khóa phải đăng xuất ngay")
	}
	if _, _, err := login(f, "lan", "mat-khau-lan"); !errors.Is(err, auth.ErrBadLogin) {
		t.Errorf("tài khoản khóa đăng nhập: %v; muốn lời báo chung", err)
	}
	if err := access.Unlock(f.ctx, f.tx, f.boss, lan.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := login(f, "lan", "mat-khau-lan"); err != nil {
		t.Errorf("mở khóa rồi đăng nhập: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1 AND action IN ('lock', 'unlock')`, lan.ID); n != 2 {
		t.Errorf("nhật ký khóa, mở khóa %d dòng", n)
	}

	if err := access.Lock(f.ctx, f.tx, f.boss, f.boss.ID); err == nil {
		t.Error("tự khóa chính mình phải bị chặn")
	}
	// Giám đốc thứ hai: khóa được một; khóa người cuối cùng thì chặn.
	boss2 := f.user("giamdoc2", auth.RoleDirector)
	if err := access.Lock(f.ctx, f.tx, f.boss, boss2.ID); err != nil {
		t.Errorf("khóa Giám đốc thứ hai: %v", err)
	}
	wantForbidden(t, "Quản trị khóa Giám đốc", access.Lock(f.ctx, f.tx, f.admin, f.boss.ID))
	if err := access.Lock(f.ctx, f.tx, f.boss, 999999); !errors.Is(err, access.ErrNotFound) {
		t.Errorf("khóa tài khoản không có: %v", err)
	}
	var he int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM users WHERE username = 'he_thong'`).Scan(&he); err != nil {
		t.Fatal(err)
	}
	if err := access.Unlock(f.ctx, f.tx, f.boss, he); err == nil {
		t.Error("mở khóa he_thong phải bị chặn")
	}
}

// Đề xuất 18: hai Giám đốc khóa nhau cùng lúc: một lần được, lần kia bị chặn (luôn còn một Giám đốc đang dùng).
func TestQT1_6_HaiGiamDocKhoaNhau(t *testing.T) {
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
	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := access.Lock(ctx, txA, a, b.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- access.Lock(ctx, pool, b, a.ID) }()
	time.Sleep(300 * time.Millisecond) // lần B phải chờ lần A
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Error("lần khóa thứ hai làm mất Giám đốc cuối cùng")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users u JOIN roles r ON r.id = u.role_id WHERE r.is_director AND u.active`).Scan(&n); err != nil || n != 1 {
		t.Errorf("còn %d Giám đốc đang dùng %v; muốn 1", n, err)
	}
}

// 1.2: danh sách tài khoản: nhân viên hoặc ghi chú, vai trò, số quyền riêng, đăng nhập lần cuối, trạng thái; không
// có he_thong.
func TestQT1_2_DanhSach(t *testing.T) {
	f := newFx(t)
	e := f.employee("Lan", true)
	a, err := access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: "lan", Password: "tam-thoi-123", RoleID: f.roleID("Thu ngân"), EmployeeID: &e})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'view_cost', true), ($1, 'sell', false)`, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := login(f, "lan", "tam-thoi-123"); err != nil {
		t.Fatal(err)
	}
	list, err := access.Users(f.ctx, f.tx)
	if err != nil {
		t.Fatal(err)
	}
	var got *access.Account
	for i := range list {
		if list[i].Username == "he_thong" {
			t.Error("danh sách có he_thong")
		}
		if list[i].ID == a.ID {
			got = &list[i]
		}
	}
	if got == nil || got.EmployeeName != "Lan" || got.EmployeeCode == "" || got.Role != "Thu ngân" || got.Overrides != 2 ||
		got.LastLogin == nil || !got.Active {
		t.Errorf("dòng lan: %+v", got)
	}
	if one, err := access.User(f.ctx, f.tx, a.ID); err != nil || one.Username != "lan" || one.Overrides != 2 {
		t.Errorf("User(lan): %v %+v", err, one)
	}
}

// 1.5 (anh Dũng chốt 27/12/2026): chỉ đặt lại mật khẩu, mở khóa tài khoản mà mọi quyền của nó mình cũng có; khóa vẫn
// được (không lấy được tài khoản).
func TestQT1_5_KhongLayTaiKhoanQuyenCaoHon(t *testing.T) {
	f := newFx(t)
	lan := f.user("lan", auth.RoleCashier) // sell, view
	xem := f.user("xem", auth.RoleCashier)
	// Bỏ cả cash_slip (Thu ngân có từ 009 T6): "xem" chỉ còn quyền xem, quản trị cũng có.
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'sell', false), ($1, 'cash_slip', false)`, xem.ID); err != nil {
		t.Fatal(err)
	}
	var ie *access.InputError
	if err := access.ResetPassword(f.ctx, f.tx, f.admin, lan.ID, "tam-moi-12345"); !errors.As(err, &ie) || !strings.Contains(ie.Msg, "Bán hàng") {
		t.Errorf("đặt lại mật khẩu tài khoản có quyền mình không có: %v", err)
	}
	if err := access.ResetPassword(f.ctx, f.tx, f.admin, xem.ID, "tam-moi-12345"); err != nil {
		t.Errorf("tài khoản chỉ có quyền mình cũng có: %v", err)
	}
	if err := access.Lock(f.ctx, f.tx, f.admin, lan.ID); err != nil {
		t.Fatalf("khóa vẫn được: %v", err)
	}
	if err := access.Unlock(f.ctx, f.tx, f.admin, lan.ID); !errors.As(err, &ie) {
		t.Errorf("mở khóa tài khoản có quyền mình không có: %v", err)
	}
	if err := access.Unlock(f.ctx, f.tx, f.boss, lan.ID); err != nil {
		t.Errorf("Giám đốc mở khóa: %v", err)
	}
}

// Review 007: tên đăng nhập quá 64 ký tự, có ký tự NUL hay byte hỏng, hoặc trùng (cả tên "kiem-ten-dang-nhap") báo ở
// ô tên, không lỗi máy chủ.
func TestQT1_3_TenDangNhapSai(t *testing.T) {
	f := newFx(t)
	role := f.roleID("Thu ngân")
	for _, name := range []string{strings.Repeat("a", 65), "lan\x00", "lan\xff", "kiem-ten-dang-nhap"} {
		if name == "kiem-ten-dang-nhap" {
			if _, err := access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: name, Password: "tam-moi-12345", RoleID: role}); err != nil {
				t.Fatalf("tạo lần đầu: %v", err)
			}
		}
		_, err := access.CreateUser(f.ctx, f.tx, f.boss, access.UserInput{Username: name, Password: "tam-moi-12345", RoleID: role})
		var fe access.FieldErrors
		if !errors.As(err, &fe) || fe["username"] == "" {
			t.Errorf("tên %q: muốn lỗi ô tên, được %v", name, err)
		}
	}
}
