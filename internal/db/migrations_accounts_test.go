package db_test

import (
	"context"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"thuantien/internal/testkit"
)

// specs/007-tai-khoan-phan-quyen/data-model.md (migration 00030): vai trò, quyền vai trò, quyền riêng, chức vụ,
// nhân viên (đổi tên từ couriers), hồ sơ riêng, nhật ký.

func rolePerms(t *testing.T, tx pgx.Tx, role string) string {
	t.Helper()
	rows, err := tx.Query(context.Background(), `SELECT rp.perm FROM role_perms rp JOIN roles r ON r.id = rp.role_id WHERE r.name = $1`, role)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(ps)
	return strings.Join(ps, ",")
}

func sortedCSV(s string) string {
	ps := strings.Split(s, ",")
	sort.Strings(ps)
	return strings.Join(ps, ",")
}

// FR-504: quyền mặc định của 5 vai trò; Giám đốc không có dòng role_perms (luôn đủ quyền, research R1).
// 009 T6 (migration 00032) thêm cash_slip cho Thu ngân; cash_slip, manage_cash, view_debts cho Quản lý.
func TestMigrations_VaiTroMacDinh(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	var dir string
	if err := tx.QueryRow(ctx, `SELECT string_agg(name, ',') FROM roles WHERE is_director`).Scan(&dir); err != nil || dir != "Giám đốc" {
		t.Fatalf("vai trò Giám đốc: %q %v", dir, err)
	}
	want := map[string]string{
		"Giám đốc": "",
		"Quản lý": "approve_count,cancel_purchase,cancel_sale,count,edit_catalog,edit_price,manage_customers," +
			"manage_staff,purchase,return_any,sell,sell_below_floor,view,view_cost,cash_slip,manage_cash,view_debts,view_reports",
		"Thu ngân":          "sell,view,cash_slip",
		"Thủ kho":           "count,edit_catalog,purchase,view",
		"Quản trị hệ thống": "admin,manage_access,view,view_audit",
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM roles`).Scan(&n); err != nil || n != len(want) {
		t.Errorf("số vai trò %d %v; muốn %d", n, err, len(want))
	}
	for role, perms := range want {
		if perms != "" {
			perms = sortedCSV(perms)
		}
		if got := rolePerms(t, tx, role); got != perms {
			t.Errorf("quyền %s = %q; muốn %q", role, got, perms)
		}
	}
}

// data-model.md roles.name, roles.is_director, role_perms, user_perms, users.role_id, users.employee_id.
func TestMigrations_VaiTroRangBuoc(t *testing.T) {
	tx := testkit.Tx(t)
	expectFail(t, tx, "hai vai trò Giám đốc", `INSERT INTO roles (name, is_director) VALUES ('Chủ', true)`)
	expectFail(t, tx, "tên vai trò trùng hoa thường", `INSERT INTO roles (name) VALUES ('thu ngân')`)
	expectFail(t, tx, "tên vai trò trống", `INSERT INTO roles (name) VALUES ('  ')`)
	expectFail(t, tx, "tên vai trò quá 60", `INSERT INTO roles (name) VALUES ($1)`, strings.Repeat("a", 61))
	r := mustID(t, tx, `INSERT INTO roles (name) VALUES ('Bán hàng ca tối') RETURNING id`)
	mustExec(t, tx, `INSERT INTO role_perms (role_id, perm) VALUES ($1, 'sell')`, r)
	expectFail(t, tx, "quyền trùng trong vai trò", `INSERT INTO role_perms (role_id, perm) VALUES ($1, 'sell')`, r)
	u := mustID(t, tx, `INSERT INTO users (username, password_hash, role_id) VALUES ('ca_toi', 'x', $1) RETURNING id`, r)
	expectFail(t, tx, "tài khoản không vai trò", `INSERT INTO users (username, password_hash) VALUES ('khong_vt', 'x')`)
	expectFail(t, tx, "xóa vai trò còn tài khoản", `DELETE FROM roles WHERE id = $1`, r)
	expectFail(t, tx, "xóa vai trò Giám đốc", `DELETE FROM roles WHERE is_director`)

	mustExec(t, tx, `INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'view_cost', true)`, u)
	expectFail(t, tx, "quyền riêng trùng", `INSERT INTO user_perms (user_id, perm, allow) VALUES ($1, 'view_cost', false)`, u)

	// Một nhân viên tối đa một tài khoản; tài khoản không cần nhân viên.
	e := mustID(t, tx, `INSERT INTO employees (name, job_id) VALUES ('Lan', (SELECT id FROM jobs WHERE name = 'Thu ngân')) RETURNING id`)
	mustExec(t, tx, `UPDATE users SET employee_id = $2 WHERE id = $1`, u, e)
	expectFail(t, tx, "hai tài khoản một nhân viên",
		`INSERT INTO users (username, password_hash, role_id, employee_id) VALUES ('lan2', 'x', $1, $2)`, r, e)
	mustExec(t, tx, `INSERT INTO users (username, password_hash, role_id) VALUES ('qtht', 'x', $1)`, r)

	var must bool
	if err := tx.QueryRow(context.Background(), `SELECT must_change_password FROM users WHERE id = $1`, u).Scan(&must); err != nil || must {
		t.Errorf("must_change_password mặc định %v %v; muốn false", must, err)
	}
	// Xóa vai trò không còn tài khoản: quyền vai trò xóa theo.
	r2 := mustID(t, tx, `INSERT INTO roles (name) VALUES ('Tạm') RETURNING id`)
	mustExec(t, tx, `INSERT INTO role_perms (role_id, perm) VALUES ($1, 'view')`, r2)
	mustExec(t, tx, `DELETE FROM roles WHERE id = $1`, r2)
}

// data-model.md jobs, employees, employee_private; doc_counters NV.
func TestMigrations_NhanVien(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	var jobs string
	if err := tx.QueryRow(ctx, `SELECT string_agg(j.name || '>' || COALESCE(r.name, ''), ',' ORDER BY j.id)
		FROM jobs j LEFT JOIN roles r ON r.id = j.suggest_role_id`).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if want := "Giám đốc>Giám đốc,Quản lý>Quản lý,Thu ngân>Thu ngân,Thủ kho>Thủ kho,Tài xế>,Phụ xe>,Công nhân>"; jobs != want {
		t.Errorf("chức vụ mặc định %q; muốn %q", jobs, want)
	}
	expectFail(t, tx, "chức vụ trùng hoa thường", `INSERT INTO jobs (name) VALUES ('tài xế')`)
	driver := mustID(t, tx, `SELECT id FROM jobs WHERE name = 'Tài xế'`)

	// Mã NV máy tự đặt theo bộ đếm, nối tiếp nhau.
	var before int64
	if err := tx.QueryRow(ctx, `SELECT last FROM doc_counters WHERE prefix = 'NV'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	var c1, c2 string
	e1 := mustID(t, tx, `INSERT INTO employees (name, job_id) VALUES ('Tài', $1) RETURNING id`, driver)
	mustID(t, tx, `INSERT INTO employees (name, job_id) VALUES ('Hậu', $1) RETURNING id`, driver)
	if err := tx.QueryRow(ctx, `SELECT (SELECT code FROM employees WHERE name = 'Tài'), (SELECT code FROM employees WHERE name = 'Hậu')`).Scan(&c1, &c2); err != nil {
		t.Fatal(err)
	}
	if want1, want2 := nvCode(before+1), nvCode(before+2); c1 != want1 || c2 != want2 {
		t.Errorf("mã %q %q; muốn %q %q", c1, c2, want1, want2)
	}
	expectFail(t, tx, "mã NV trùng", `INSERT INTO employees (name, job_id, code) VALUES ('X', $1, $2)`, driver, c1)
	expectFail(t, tx, "thiếu chức vụ", `INSERT INTO employees (name) VALUES ('Không chức vụ')`)
	expectFail(t, tx, "tên trống", `INSERT INTO employees (name, job_id) VALUES (' ', $1)`, driver)
	expectFail(t, tx, "giới tính lạ", `UPDATE employees SET gender = 'x' WHERE id = $1`, e1)
	expectFail(t, tx, "loại hợp đồng lạ", `UPDATE employees SET contract_kind = 'forever' WHERE id = $1`, e1)
	expectFail(t, tx, "hợp đồng hết trước khi bắt đầu",
		`UPDATE employees SET contract_from = '2026-12-01', contract_to = '2026-11-30' WHERE id = $1`, e1)
	mustExec(t, tx, `UPDATE employees SET gender = 'male', contract_kind = 'official', contract_from = '2026-12-01',
		contract_to = NULL, license_class = 'C', license_until = '2027-01-15', joined_on = '2026-01-02' WHERE id = $1`, e1)
	expectFail(t, tx, "xóa chức vụ đang dùng", `DELETE FROM jobs WHERE id = $1`, driver)

	// Hồ sơ riêng: một dòng mỗi nhân viên, xóa nhân viên xóa theo.
	mustExec(t, tx, `INSERT INTO employee_private (employee_id, id_no, bank_account) VALUES ($1, '000000000000', '0000')`, e1)
	expectFail(t, tx, "hai dòng hồ sơ riêng", `INSERT INTO employee_private (employee_id) VALUES ($1)`, e1)
	expectFail(t, tx, "CCCD quá 20", `UPDATE employee_private SET id_no = $2 WHERE employee_id = $1`, e1, strings.Repeat("0", 21))
	mustExec(t, tx, `DELETE FROM employees WHERE id = $1`, e1)

	// Nhật ký nhận loại mới.
	f := setup(t, tx)
	for _, e := range []string{"user", "role", "employee", "job"} {
		mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'create', $2, 1)`, f.user, e)
	}
	for _, a := range []string{"lock", "unlock", "reset_password", "stop_work", "view"} {
		mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, $2, 'user', 1)`, f.user, a)
	}
}

func nvCode(n int64) string {
	s := itoa64(n)
	for len(s) < 3 {
		s = "0" + s
	}
	return "NV" + s
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// FR-512, đề xuất 22, research R10: lên bản từ 00029 chuyển chủ → Giám đốc, nhân viên → Thu ngân; người đi giao →
// nhân viên (Tài xế nếu từng là tài xế của chuyến 004 hay xe đi 005, còn lại Phụ xe; ngưng → đã nghỉ), chuyến cũ
// vẫn trỏ đúng người; xuống lại trả cột role, bảng couriers.
func TestMigrations_TaiKhoanLenBan(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 29); err != nil {
		t.Fatalf("xuống về 00029: %v", err)
	}
	q := func(sql string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	owner := q(`INSERT INTO users (username, password_hash, role) VALUES ('chu_cu', 'x', 'owner') RETURNING id`)
	staff := q(`INSERT INTO users (username, password_hash, role) VALUES ('nv_cu', 'x', 'staff') RETURNING id`)
	// c1: tài xế chuyến 004; c2: tài xế xe đi 005; c3: chỉ là phụ; c4: ngưng, chưa đi chuyến nào.
	c1 := q(`INSERT INTO couriers (name, phone) VALUES ('Tài', '0900') RETURNING id`)
	c2 := q(`INSERT INTO couriers (name) VALUES ('Tư') RETURNING id`)
	c3 := q(`INSERT INTO couriers (name) VALUES ('Hậu') RETURNING id`)
	c4 := q(`INSERT INTO couriers (name, active) VALUES ('Năm', false) RETURNING id`)
	order := q(`INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, discount_amount, charges_total,
		rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, cash_given)
		VALUES ('BH000001', $1, (SELECT id FROM price_lists WHERE code = 'retail'), 0, 0, 0, 100, 'down', 0, 0, 0, 0)
		RETURNING id`, owner)
	q(`INSERT INTO deliveries (order_id, method, address, receiver, phone, ship_date)
		VALUES ($1, 'own', 'Ấp 3', '', '0900', '2026-12-25') RETURNING order_id`, order)
	trip := q(`INSERT INTO delivery_trips (order_id, driver_id) VALUES ($1, $2) RETURNING id`, order, c1)
	q(`INSERT INTO trip_helpers (trip_id, courier_id) VALUES ($1, $2) RETURNING trip_id`, trip, c3)
	run := q(`INSERT INTO runs (no, run_date, color, method, driver_id, created_by)
		VALUES (1, '2026-12-25', 1, 'own', $1, $2) RETURNING id`, c2, staff)
	q(`INSERT INTO run_helpers (run_id, courier_id) VALUES ($1, $2) RETURNING run_id`, run, c3)

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("lên 00030: %v", err)
	}
	str := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	role := `SELECT r.name FROM users u JOIN roles r ON r.id = u.role_id WHERE u.id = $1`
	if got := str(role, owner); got != "Giám đốc" {
		t.Errorf("chủ cũ thành %q; muốn Giám đốc", got)
	}
	if got := str(role, staff); got != "Thu ngân" {
		t.Errorf("nhân viên cũ thành %q; muốn Thu ngân", got)
	}
	if got := str(`SELECT r.name FROM users u JOIN roles r ON r.id = u.role_id WHERE u.username = 'he_thong'`); got != "Thu ngân" {
		t.Errorf("he_thong thành %q; muốn Thu ngân (không đăng nhập được, không đổi gì)", got)
	}
	emp := `SELECT e.code || '|' || j.name || '|' || e.active::text || '|' || e.phone FROM employees e JOIN jobs j ON j.id = e.job_id WHERE e.id = $1`
	for _, c := range []struct {
		id   int64
		want string
	}{
		{c1, "NV001|Tài xế|true|0900"},
		{c2, "NV002|Tài xế|true|"},
		{c3, "NV003|Phụ xe|true|"},
		{c4, "NV004|Phụ xe|false|"},
	} {
		if got := str(emp, c.id); got != c.want {
			t.Errorf("người đi giao %d thành %q; muốn %q", c.id, got, c.want)
		}
	}
	if got := str(`SELECT last::text FROM doc_counters WHERE prefix = 'NV'`); got != "4" {
		t.Errorf("bộ đếm NV %s; muốn 4", got)
	}
	if got := str(`SELECT d.name || '+' || h.name FROM delivery_trips t JOIN employees d ON d.id = t.driver_id
		JOIN trip_helpers th ON th.trip_id = t.id JOIN employees h ON h.id = th.courier_id WHERE t.id = $1`, trip); got != "Tài+Hậu" {
		t.Errorf("chuyến cũ hiện %q; muốn Tài+Hậu", got)
	}
	if got := str(`SELECT d.name FROM runs r JOIN employees d ON d.id = r.driver_id WHERE r.id = $1`, run); got != "Tư" {
		t.Errorf("xe đi cũ hiện %q; muốn Tư", got)
	}
	// Nhân viên mới sau khi lên bản nối tiếp mã.
	if got := str(`INSERT INTO employees (name, job_id) VALUES ('Mới', (SELECT id FROM jobs WHERE name = 'Công nhân')) RETURNING code`); got != "NV005" {
		t.Errorf("mã nhân viên mới %q; muốn NV005", got)
	}
	// Quá 999 thì thêm chữ số, không cắt.
	if _, err := pool.Exec(ctx, `UPDATE doc_counters SET last = 999 WHERE prefix = 'NV'`); err != nil {
		t.Fatal(err)
	}
	if got := str(`INSERT INTO employees (name, job_id) VALUES ('Nghìn', (SELECT id FROM jobs WHERE name = 'Công nhân')) RETURNING code`); got != "NV1000" {
		t.Errorf("mã thứ 1000 %q; muốn NV1000", got)
	}

	// Xuống lại: role, couriers trở về; Giám đốc → owner.
	if _, err := p.DownTo(ctx, 29); err != nil {
		t.Fatalf("xuống về 00029: %v", err)
	}
	if got := str(`SELECT role FROM users WHERE id = $1`, owner); got != "owner" {
		t.Errorf("xuống: chủ cũ role %q", got)
	}
	if got := str(`SELECT role FROM users WHERE id = $1`, staff); got != "staff" {
		t.Errorf("xuống: nhân viên cũ role %q", got)
	}
	if got := str(`SELECT name FROM couriers WHERE id = $1`, c1); got != "Tài" {
		t.Errorf("xuống: couriers %q", got)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("lên lại: %v", err)
	}
}
