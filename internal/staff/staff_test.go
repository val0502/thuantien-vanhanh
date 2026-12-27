package staff_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/staff"
	"thuantien/internal/testkit"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 4 [NS-01]: hồ sơ nhân viên, chức vụ, nhắc hết hạn, khối hồ sơ riêng.

type fx struct {
	t       *testing.T
	ctx     context.Context
	tx      pgx.Tx
	boss    *auth.User // Giám đốc: có Xem hồ sơ riêng
	manager *auth.User // Quản lý: có Quản lý nhân viên, không có Xem hồ sơ riêng
	cashier *auth.User
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.Tx(t)}
	f.boss = f.user("giamdoc", auth.RoleDirector)
	f.manager = f.user("quanly", auth.RoleManager)
	f.cashier = f.user("thungan", auth.RoleCashier)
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

func (f *fx) job(name string) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `SELECT id FROM jobs WHERE name = $1`, name).Scan(&id); err != nil {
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

func day(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &t
}

func wantField(t *testing.T, err error, field, part string) {
	t.Helper()
	var fe staff.FieldErrors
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

// 4.2, 4.3: + Nhân viên: họ tên, chức vụ bắt buộc, mã NV tự đặt; ràng buộc độ dài, ngày hợp đồng; báo mọi ô sai một lần.
func TestQT4_TaoSua(t *testing.T) {
	f := newFx(t)
	_, err := staff.Create(f.ctx, f.tx, f.manager, staff.Input{Name: "  ", Phone: strings.Repeat("9", 31),
		ContractFrom: day(2026, 12, 1), ContractTo: day(2026, 11, 30), Gender: "khác", ContractKind: "dài hạn", Note: strings.Repeat("x", 301)})
	for field, part := range map[string]string{"name": "Ghi họ tên", "job": "Chọn chức vụ", "phone": "30 ký tự", "contract_to": "sau ngày bắt đầu",
		"gender": "Giới tính", "contract_kind": "Loại hợp đồng", "note": "300 ký tự"} {
		wantField(t, err, field, part)
	}
	before := f.count(`SELECT count(*) FROM employees`)
	e, err := staff.Create(f.ctx, f.tx, f.manager, staff.Input{Name: " Tài xế Sáu ", Phone: "0900000006", JobID: f.job("Tài xế"),
		JoinedOn: day(2026, 1, 5), ContractKind: "official", ContractFrom: day(2026, 1, 5), LicenseClass: "C", LicenseNo: "LX-01",
		LicenseUntil: day(2028, 6, 30)})
	if err != nil {
		t.Fatal(err)
	}
	if e.Name != "Tài xế Sáu" || !strings.HasPrefix(e.Code, "NV") || len(e.Code) < 5 || e.Job != "Tài xế" || !e.Active || e.AccountID != nil {
		t.Errorf("nhân viên mới: %+v", e)
	}
	if n := f.count(`SELECT count(*) FROM employees`); n != before+1 {
		t.Errorf("số nhân viên %d, muốn %d", n, before+1)
	}
	wantForbidden(t, "Thu ngân thêm nhân viên", func() error {
		_, err := staff.Create(f.ctx, f.tx, f.cashier, staff.Input{Name: "X", JobID: f.job("Phụ xe")})
		return err
	}())

	// 4.8: sửa ghi nhật ký từng ô (cũ → mới), ô không đổi không ghi.
	in := staff.InputOf(e)
	in.Phone, in.JobID, in.ContractTo = "0900000066", f.job("Phụ xe"), day(2027, 1, 4)
	if err := staff.Update(f.ctx, f.tx, f.manager, e.ID, in); err != nil {
		t.Fatal(err)
	}
	got, err := staff.Get(f.ctx, f.tx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Phone != "0900000066" || got.Job != "Phụ xe" || got.ContractTo == nil || got.ContractTo.Format("2006-01-02") != "2027-01-04" {
		t.Errorf("sau sửa: %+v", got)
	}
	for field, want := range map[string][2]string{"phone": {"0900000006", "0900000066"}, "job": {"Tài xế", "Phụ xe"}, "contract_to": {"", "04/01/2027"}} {
		if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND entity_id = $1 AND action = 'update' AND field = $2
			AND COALESCE(old_value->>'text', '') = $3 AND new_value->>'text' = $4`, e.ID, field, want[0], want[1]); n != 1 {
			t.Errorf("nhật ký ô %s %q → %q: %d dòng", field, want[0], want[1], n)
		}
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND entity_id = $1 AND action = 'update'`, e.ID); n != 3 {
		t.Errorf("nhật ký sửa: %d dòng, muốn 3 (ô không đổi không ghi)", n)
	}
	if _, err := staff.Get(f.ctx, f.tx, 999999); !errors.Is(err, staff.ErrNotFound) {
		t.Errorf("nhân viên không có: %v", err)
	}
}

// 4.1, đề xuất 23: danh sách theo tab; tài khoản (tên · vai trò); nhãn hết hạn: còn ≤ 30 ngày (tính cả ngày hết hạn)
// thì nhắc, đã qua ngày hết hạn thì đỏ.
func TestQT4_DanhSachVaHetHan(t *testing.T) {
	f := newFx(t)
	today := time.Date(2026, 12, 27, 15, 0, 0, 0, time.UTC)
	mk := func(name string, contractTo, license *time.Time) int64 {
		e, err := staff.Create(f.ctx, f.tx, f.boss, staff.Input{Name: name, JobID: f.job("Tài xế"), ContractKind: "seasonal",
			ContractFrom: day(2026, 1, 1), ContractTo: contractTo, LicenseClass: "C", LicenseUntil: license})
		if err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	far := mk("Xa hạn", day(2027, 1, 26), nil)   // còn 31 ngày tính cả ngày hết hạn
	soon := mk("Gần hạn", day(2027, 1, 25), nil) // còn 30 ngày
	todayID := mk("Hết hôm nay", day(2026, 12, 27), nil)
	gone := mk("Đã hết", day(2026, 12, 26), nil) // hết từ hôm qua
	lic := mk("Bằng lái", nil, day(2027, 1, 10))
	if _, err := f.tx.Exec(f.ctx, `UPDATE users SET employee_id = $1 WHERE id = $2`, far, f.cashier.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO employees (name, job_id, active, left_on) VALUES ('Nghỉ rồi', $1, false, '2026-11-30')`, f.job("Phụ xe")); err != nil {
		t.Fatal(err)
	}
	rows, err := staff.List(f.ctx, f.tx, true, today)
	if err != nil {
		t.Fatal(err)
	}
	by := map[int64]staff.Row{}
	for _, r := range rows {
		by[r.ID] = r
		if r.Name == "Nghỉ rồi" {
			t.Error("tab Đang làm có người đã nghỉ")
		}
	}
	for id, want := range map[int64]staff.Expiry{far: staff.NotSoon, soon: staff.Soon, todayID: staff.Soon, gone: staff.Expired, lic: staff.NotSoon} {
		if got := by[id].Contract; got != want {
			t.Errorf("%s: hợp đồng %v, muốn %v", by[id].Name, got, want)
		}
	}
	if by[lic].License != staff.Soon || by[far].License != staff.NotSoon {
		t.Errorf("bằng lái: %v / %v", by[lic].License, by[far].License)
	}
	if r := by[far]; r.Username != "thungan" || r.Role != "Thu ngân" || r.Job != "Tài xế" {
		t.Errorf("cột tài khoản: %+v", r)
	}
	left, err := staff.List(f.ctx, f.tx, false, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0].Name != "Nghỉ rồi" || left[0].LeftOn == nil {
		t.Errorf("tab Đã nghỉ: %+v", left)
	}
}

// 4.3, 4.4, đề xuất 24: khối hồ sơ riêng chỉ người có Xem hồ sơ riêng đọc, sửa; mỗi lần đọc ghi nhật ký "xem"; sửa ô
// riêng ghi "đã đổi", không ghi số; danh sách, hồ sơ chung không có số CCCD.
func TestQT4_HoSoRieng(t *testing.T) {
	f := newFx(t)
	e, err := staff.Create(f.ctx, f.tx, f.boss, staff.Input{Name: "Thu ngân Bảy", JobID: f.job("Thu ngân")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = staff.Private(f.ctx, f.tx, f.manager, e.ID)
	wantForbidden(t, "Quản lý xem hồ sơ riêng", err)
	wantForbidden(t, "Quản lý sửa hồ sơ riêng", staff.SetPrivate(f.ctx, f.tx, f.manager, e.ID, staff.PrivateInfo{IDNo: "000000000001"}))
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND action = 'view'`); n != 0 {
		t.Errorf("lần bị từ chối không ghi nhật ký xem: %d", n)
	}
	err = staff.SetPrivate(f.ctx, f.tx, f.boss, e.ID, staff.PrivateInfo{IDNo: strings.Repeat("1", 21), BankAccount: strings.Repeat("2", 31)})
	wantField(t, err, "id_no", "20 ký tự")
	wantField(t, err, "bank_account", "30 ký tự")
	p := staff.PrivateInfo{IDNo: "000000000001", IDIssuedOn: day(2021, 3, 4), IDIssuedBy: "Cục CS QLHC", BankName: "Ngân hàng A",
		BankAccount: "0001112223", BankHolder: "THU NGAN BAY"}
	if err := staff.SetPrivate(f.ctx, f.tx, f.boss, e.ID, p); err != nil {
		t.Fatal(err)
	}
	got, err := staff.Private(f.ctx, f.tx, f.boss, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.IDNo != p.IDNo || got.BankAccount != p.BankAccount || got.IDIssuedOn == nil {
		t.Errorf("hồ sơ riêng: %+v", got)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND entity_id = $1 AND action = 'view' AND actor_id = $2`, e.ID, f.boss.ID); n != 1 {
		t.Errorf("nhật ký xem: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND entity_id = $1 AND action = 'update'
		AND field = 'bank_account' AND new_value->>'text' = 'đã đổi'`, e.ID); n != 1 {
		t.Errorf("nhật ký ô số tài khoản phải ghi 'đã đổi': %d", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE (old_value::text || new_value::text) LIKE '%0001112223%' OR
		(old_value::text || new_value::text) LIKE '%000000000001%'`); n != 0 {
		t.Errorf("nhật ký có số riêng: %d dòng", n)
	}
	// Sửa lại cùng số: không ghi gì.
	before := f.count(`SELECT count(*) FROM audit_log WHERE action = 'update'`)
	if err := staff.SetPrivate(f.ctx, f.tx, f.boss, e.ID, p); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'update'`); n != before {
		t.Errorf("lưu không đổi mà ghi %d dòng", n-before)
	}
	full, err := staff.Get(f.ctx, f.tx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := staff.List(f.ctx, f.tx, true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{*full, rows} {
		if s := strings.ToLower(strings.ReplaceAll(fmtAny(v), " ", "")); strings.Contains(s, "000000000001") || strings.Contains(s, "0001112223") {
			t.Errorf("Get/List có số riêng: %s", s)
		}
	}
}

// 4.6: chức vụ thêm được (tên không trùng); xóa chỉ khi không ai dùng.
func TestQT4_ChucVu(t *testing.T) {
	f := newFx(t)
	jobs, err := staff.Jobs(f.ctx, f.tx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, j := range jobs {
		names = append(names, j.Name)
	}
	if strings.Join(names, ",") != "Giám đốc,Quản lý,Thu ngân,Thủ kho,Tài xế,Phụ xe,Công nhân" {
		t.Errorf("chức vụ mặc định: %v", names)
	}
	_, err = staff.CreateJob(f.ctx, f.tx, f.manager, " tài XẾ ")
	wantField(t, err, "name", "đã có")
	id, err := staff.CreateJob(f.ctx, f.tx, f.manager, "Bốc xếp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := staff.Create(f.ctx, f.tx, f.manager, staff.Input{Name: "Tám", JobID: id}); err != nil {
		t.Fatal(err)
	}
	var ie *staff.InputError
	if err := staff.DeleteJob(f.ctx, f.tx, f.manager, id); !errors.As(err, &ie) || !strings.Contains(ie.Msg, "1 nhân viên") {
		t.Errorf("xóa chức vụ đang dùng: %v", err)
	}
	other, err := staff.CreateJob(f.ctx, f.tx, f.manager, "Tạp vụ")
	if err != nil {
		t.Fatal(err)
	}
	if err := staff.DeleteJob(f.ctx, f.tx, f.manager, other); err != nil {
		t.Fatal(err)
	}
	wantForbidden(t, "Thu ngân thêm chức vụ", func() error { _, err := staff.CreateJob(f.ctx, f.tx, f.cashier, "X"); return err }())
}

func fmtAny(v any) string { return fmt.Sprintf("%+v", v) }
