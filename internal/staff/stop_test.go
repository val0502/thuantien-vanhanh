package staff_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
	"thuantien/internal/staff"
	"thuantien/internal/testkit"
)

// specs/007-tai-khoan-phan-quyen câu chuyện 5 [NS-01]: ngưng làm việc, việc đang dở, làm lại (research R7).

var stopNow = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

func (f *fx) emp(name, job string) int64 {
	f.t.Helper()
	e, err := staff.Create(f.ctx, f.tx, f.boss, staff.Input{Name: name, JobID: f.job(job)})
	if err != nil {
		f.t.Fatal(err)
	}
	return e.ID
}

func (f *fx) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.tx.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

var tripN int

// trip ghi thẳng một hóa đơn có giao và một chuyến ở bước step (004).
func (f *fx) trip(step string, driver int64, helpers ...int64) int64 {
	f.t.Helper()
	tripN++
	var order, trip int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due) VALUES ($2, $1, (SELECT id FROM price_lists WHERE code = 'retail'),
		100000, 100, 'down', 0, 100000) RETURNING id`, f.boss.ID, fmt.Sprintf("BH8%05d", tripN)).Scan(&order); err != nil {
		f.t.Fatal(err)
	}
	f.exec(`INSERT INTO deliveries (order_id, method, address, phone, ship_date) VALUES ($1, 'own', 'Ấp 3', '0900', '2026-12-27')`, order)
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO delivery_trips (order_id, driver_id) VALUES ($1, $2) RETURNING id`, order, driver).Scan(&trip); err != nil {
		f.t.Fatal(err)
	}
	for _, h := range helpers {
		f.exec(`INSERT INTO trip_helpers (trip_id, courier_id) VALUES ($1, $2)`, trip, h)
	}
	if step != "waiting" {
		f.exec(`UPDATE delivery_trips SET step = 'delivered', prepared_at = now(), prepared_by = $2, departed_at = now(), departed_by = $2,
			delivered_at = now(), delivered_by = $2 WHERE id = $1`, trip, f.boss.ID)
	}
	return trip
}

// run ghi thẳng một xe đi (005) ở bước step.
func (f *fx) run(step string, driver int64, helpers ...int64) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO runs (no, run_date, color, method, driver_id, created_by) VALUES
		((SELECT count(*) + 1 FROM runs), '2026-12-27', 1, 'own', $1, $2) RETURNING id`, driver, f.boss.ID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	for _, h := range helpers {
		f.exec(`INSERT INTO run_helpers (run_id, courier_id) VALUES ($1, $2)`, id, h)
	}
	if step == "done" {
		f.exec(`UPDATE runs SET step = 'road', departed_at = now(), departed_by = $2 WHERE id = $1`, id, f.boss.ID)
		f.exec(`UPDATE runs SET step = 'done', done_at = now(), done_by = $2 WHERE id = $1`, id, f.boss.ID)
	}
	return id
}

func (f *fx) account(name string, role auth.Role, emp int64) *auth.User {
	f.t.Helper()
	u := f.user(name, role)
	f.exec(`UPDATE users SET employee_id = $1 WHERE id = $2`, emp, u.ID)
	return u
}

func kinds(ws []staff.Work) string {
	var out []string
	for _, w := range ws {
		out = append(out, string(w.Kind))
	}
	return strings.Join(out, ",")
}

// 5.2: việc dở: chuyến 004 chưa giao, xe đi 005 chưa xong (tài xế, phụ), nháp chưa xóa (cả ô người chở), phiếu kiểm
// đang kiểm; việc đã xong không liệt kê.
func TestQT5_ViecDangDo(t *testing.T) {
	f := newFx(t)
	sau := f.emp("Tài xế Sáu", "Tài xế")
	other := f.emp("Phụ Bảy", "Phụ xe")
	sauAcc := f.account("sau", auth.RoleCashier, sau)
	f.trip("waiting", sau)
	f.trip("waiting", other, sau)
	f.trip("delivered", sau)
	f.run("prep", sau)
	f.run("prep", other, sau)
	f.run("done", sau)
	d, err := sales.NewDraft(f.ctx, f.tx, sauAcc, stopNow)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := sales.NewDraft(f.ctx, f.tx, sauAcc, stopNow)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE sale_drafts SET status = 'deleted', deleted_at = now(), deleted_by = $2 WHERE id = $1`, gone.ID, f.boss.ID)
	other2, err := sales.NewDraft(f.ctx, f.tx, f.boss, stopNow)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE sale_drafts SET ship_driver_id = $2, ship_helpers = ARRAY[$3::bigint] WHERE id = $1`, other2.ID, sau, sau)
	f.exec(`INSERT INTO stock_counts (code, scope, status, created_by, sent_at, sent_by) VALUES ('KK900001', 'Sắt', 'open', $1, NULL, NULL),
		('KK900002', 'Tôn', 'waiting', $1, now(), $1)`, sauAcc.ID)
	ws, version, err := staff.PendingWork(f.ctx, f.tx, sau)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := kinds(ws), "trip_driver,trip_helper,run_driver,run_helper,draft_driver,draft_helper,draft,count"; got != want {
		t.Errorf("việc dở: %s; muốn %s", got, want)
	}
	for _, w := range ws {
		if w.Label == "" || w.As == "" {
			t.Errorf("việc %+v thiếu chữ", w)
		}
		if w.Kind == staff.DraftOwner && w.ID != d.ID {
			t.Errorf("nháp liệt kê %d, muốn %d (nháp đã xóa không tính)", w.ID, d.ID)
		}
	}
	if version == "" {
		t.Error("thiếu phiên bản việc dở")
	}
	none, _, err := staff.PendingWork(f.ctx, f.tx, other)
	if err != nil {
		t.Fatal(err)
	}
	if kinds(none) != "trip_driver,run_driver" {
		t.Errorf("việc dở của Phụ Bảy: %s", kinds(none))
	}
}

// 5.2, 5.3, 5.4: chuyển cho người khác, bỏ gán; tài khoản khóa, phiên xóa; đánh dấu nghỉ; chuyến cũ giữ tên; nhật ký.
func TestQT5_NgungLamViec(t *testing.T) {
	f := newFx(t)
	sau := f.emp("Tài xế Sáu", "Tài xế")
	tam := f.emp("Tài xế Tám", "Tài xế")
	sauAcc := f.account("sau", auth.RoleCashier, sau)
	t1 := f.trip("waiting", sau)
	t2 := f.trip("waiting", tam, sau)
	old := f.trip("delivered", sau)
	d, err := sales.NewDraft(f.ctx, f.tx, sauAcc, stopNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.Login(f.ctx, f.tx, auth.Attempt{Username: "sau", Password: "mat-khau-sau", IP: "10.0.0.1", Device: "may-sau", At: stopNow}); err != nil {
		t.Fatal(err)
	}
	ws, version, err := staff.PendingWork(f.ctx, f.tx, sau)
	if err != nil {
		t.Fatal(err)
	}
	re := map[string]int64{}
	for _, w := range ws {
		switch w.Kind {
		case staff.TripDriver:
			re[w.Key()] = tam
		case staff.TripHelper:
			re[w.Key()] = 0 // bỏ gán
		case staff.DraftOwner:
			re[w.Key()] = f.manager.ID
		}
	}
	left := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	if err := staff.StopWork(f.ctx, f.tx, f.manager, stopNow, sau, staff.StopInput{Version: version, LeftOn: left, Reassign: re}); err != nil {
		t.Fatal(err)
	}
	var drv int64
	if err := f.tx.QueryRow(f.ctx, `SELECT driver_id FROM delivery_trips WHERE id = $1`, t1).Scan(&drv); err != nil || drv != tam {
		t.Errorf("chuyến 1 tài xế %d %v; muốn Tám", drv, err)
	}
	if n := f.count(`SELECT count(*) FROM trip_helpers WHERE trip_id = $1`, t2); n != 0 {
		t.Errorf("chuyến 2 còn %d phụ (bỏ gán)", n)
	}
	if err := f.tx.QueryRow(f.ctx, `SELECT driver_id FROM delivery_trips WHERE id = $1`, old).Scan(&drv); err != nil || drv != sau {
		t.Errorf("chuyến đã giao phải giữ tên: %d", drv)
	}
	if n := f.count(`SELECT count(*) FROM sale_drafts WHERE id = $1 AND created_by = $2`, d.ID, f.manager.ID); n != 1 {
		t.Error("nháp phải chuyển cho quanly")
	}
	if n := f.count(`SELECT count(*) FROM users WHERE id = $1 AND NOT active`, sauAcc.ID); n != 1 {
		t.Error("tài khoản phải khóa")
	}
	if n := f.count(`SELECT count(*) FROM sessions WHERE user_id = $1`, sauAcc.ID); n != 0 {
		t.Errorf("còn %d phiên", n)
	}
	e, err := staff.Get(f.ctx, f.tx, sau)
	if err != nil || e.Active || e.LeftOn == nil || e.LeftOn.Format("2006-01-02") != "2026-12-26" {
		t.Errorf("hồ sơ sau ngưng: %+v %v", e, err)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'employee' AND entity_id = $1 AND action = 'stop_work'
		AND new_value->>'text' LIKE '%Tài xế Tám%'`, sau); n != 1 {
		t.Errorf("nhật ký ngưng làm việc ghi việc chuyển cho ai: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1 AND action = 'lock'`, sauAcc.ID); n != 1 {
		t.Errorf("nhật ký khóa tài khoản: %d", n)
	}
	var ie *staff.InputError
	if err := staff.StopWork(f.ctx, f.tx, f.manager, stopNow, sau, staff.StopInput{LeftOn: left}); !errors.As(err, &ie) {
		t.Errorf("ngưng người đã nghỉ: %v", err)
	}

	// 5.5: Làm lại: về Đang làm, tài khoản vẫn khóa.
	if err := staff.Rejoin(f.ctx, f.tx, f.manager, sau); err != nil {
		t.Fatal(err)
	}
	if e, _ := staff.Get(f.ctx, f.tx, sau); !e.Active || e.LeftOn != nil {
		t.Errorf("làm lại: %+v", e)
	}
	if n := f.count(`SELECT count(*) FROM users WHERE id = $1 AND NOT active`, sauAcc.ID); n != 1 {
		t.Error("làm lại: tài khoản vẫn khóa")
	}
}

// 5.2, 5.3: người thay sai loại bị chặn; việc vừa đổi ở máy khác → lỗi, không đổi gì.
func TestQT5_KiemNguoiThayVaPhienBan(t *testing.T) {
	f := newFx(t)
	sau := f.emp("Tài xế Sáu", "Tài xế")
	tam := f.emp("Tài xế Tám", "Tài xế")
	sauAcc := f.account("sau", auth.RoleCashier, sau)
	f.trip("waiting", sau)
	if _, err := sales.NewDraft(f.ctx, f.tx, sauAcc, stopNow); err != nil {
		t.Fatal(err)
	}
	ws, version, err := staff.PendingWork(f.ctx, f.tx, sau)
	if err != nil {
		t.Fatal(err)
	}
	keyOf := func(k staff.WorkKind) string {
		for _, w := range ws {
			if w.Kind == k {
				return w.Key()
			}
		}
		t.Fatalf("không có việc %s", k)
		return ""
	}
	gone := f.emp("Đã nghỉ", "Tài xế")
	f.exec(`UPDATE employees SET active = false WHERE id = $1`, gone)
	var ie *staff.InputError
	for what, re := range map[string]map[string]int64{
		"tài xế là người đã nghỉ":                  {keyOf(staff.TripDriver): gone},
		"tài xế là chính người nghỉ":               {keyOf(staff.TripDriver): sau},
		"nháp chuyển cho người không có tài khoản": {keyOf(staff.DraftOwner): 999999},
		"nháp chuyển cho chính tài khoản bị khóa":  {keyOf(staff.DraftOwner): sauAcc.ID},
	} {
		if err := staff.StopWork(f.ctx, f.tx, f.manager, stopNow, sau, staff.StopInput{Version: version, LeftOn: stopNow, Reassign: re}); !errors.As(err, &ie) {
			t.Errorf("%s: muốn lời báo, được %v", what, err)
		}
	}
	// Máy khác vừa thêm việc: phiên bản cũ bị từ chối, không đổi gì.
	f.trip("waiting", tam, sau)
	err = staff.StopWork(f.ctx, f.tx, f.manager, stopNow, sau, staff.StopInput{Version: version, LeftOn: stopNow, Reassign: map[string]int64{keyOf(staff.TripDriver): tam}})
	if !errors.As(err, &ie) || !strings.Contains(ie.Msg, "vừa đổi") {
		t.Errorf("phiên bản cũ: %v", err)
	}
	if e, _ := staff.Get(f.ctx, f.tx, sau); !e.Active {
		t.Error("lần bị từ chối không được đánh dấu nghỉ")
	}
	if n := f.count(`SELECT count(*) FROM users WHERE id = $1 AND active`, sauAcc.ID); n != 1 {
		t.Error("lần bị từ chối không được khóa tài khoản")
	}
}

// 5.6: không ngưng làm việc chính mình; Quản lý không ngưng được Giám đốc; không mất Giám đốc đang dùng cuối cùng.
func TestQT5_KhongTuNgung(t *testing.T) {
	f := newFx(t)
	me := f.emp("Quản lý Hai", "Quản lý")
	f.exec(`UPDATE users SET employee_id = $1 WHERE id = $2`, me, f.manager.ID)
	var ie *staff.InputError
	if err := staff.StopWork(f.ctx, f.tx, f.manager, stopNow, me, staff.StopInput{LeftOn: stopNow}); !errors.As(err, &ie) || !strings.Contains(ie.Msg, "chính mình") {
		t.Errorf("ngưng chính mình: %v", err)
	}
	gd := f.emp("Giám đốc Một", "Giám đốc")
	f.exec(`UPDATE users SET employee_id = $1 WHERE id = $2`, gd, f.boss.ID)
	f.user("gd_hai", auth.RoleDirector) // còn Giám đốc khác: lần chặn dưới là vì quyền, không vì đề xuất 18
	wantForbidden(t, "Quản lý ngưng Giám đốc", staff.StopWork(f.ctx, f.tx, f.manager, stopNow, gd, staff.StopInput{LeftOn: stopNow}))
	wantForbidden(t, "Thu ngân ngưng làm việc", staff.StopWork(f.ctx, f.tx, f.cashier, stopNow, me, staff.StopInput{LeftOn: stopNow}))
	wantForbidden(t, "Thu ngân làm lại", staff.Rejoin(f.ctx, f.tx, f.cashier, me))
}

// Đề xuất 18: hai Giám đốc ngưng làm việc của nhau cùng lúc: một lần được, lần kia bị chặn.
func TestQT5_HaiGiamDocNgungNhau(t *testing.T) {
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
	var job int64
	if err := pool.QueryRow(ctx, `SELECT id FROM jobs WHERE name = 'Giám đốc'`).Scan(&job); err != nil {
		t.Fatal(err)
	}
	ea, err := staff.Create(ctx, pool, a, staff.Input{Name: "A", JobID: job})
	if err != nil {
		t.Fatal(err)
	}
	eb, err := staff.Create(ctx, pool, a, staff.Input{Name: "B", JobID: job})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET employee_id = CASE id WHEN $1 THEN $3::bigint ELSE $4::bigint END WHERE id IN ($1, $2)`, a.ID, b.ID, ea.ID, eb.ID); err != nil {
		t.Fatal(err)
	}
	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, va, err := staff.PendingWork(ctx, txA, eb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := staff.StopWork(ctx, txA, a, stopNow, eb.ID, staff.StopInput{Version: va, LeftOn: stopNow}); err != nil {
		t.Fatal(err)
	}
	_, vb, err := staff.PendingWork(ctx, pool, ea.ID)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- staff.StopWork(ctx, pool, b, stopNow, ea.ID, staff.StopInput{Version: vb, LeftOn: stopNow})
	}()
	time.Sleep(300 * time.Millisecond)
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Error("lần thứ hai làm mất Giám đốc cuối cùng")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users u JOIN roles r ON r.id = u.role_id WHERE r.is_director AND u.active`).Scan(&n); err != nil || n != 1 {
		t.Errorf("còn %d Giám đốc đang dùng %v; muốn 1", n, err)
	}
}

// Review 007: người thay không được vừa là tài xế vừa là phụ của cùng chuyến, xe đi, đơn nháp (luật "Phụ trùng tài
// xế" của 004, 005).
func TestQT5_NguoiThayKhongTrungTaiXePhu(t *testing.T) {
	f := newFx(t)
	sau := f.emp("Tài xế Sáu", "Tài xế")
	bay := f.emp("Phụ Bảy", "Phụ xe")
	tam := f.emp("Tài xế Tám", "Tài xế")
	f.trip("waiting", sau, bay) // Sáu lái, Bảy phụ
	f.trip("waiting", tam, sau) // Tám lái, Sáu phụ
	f.run("prep", sau, bay)
	d, err := sales.NewDraft(f.ctx, f.tx, f.boss, stopNow)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE sale_drafts SET ship_driver_id = $2, ship_helpers = ARRAY[$3::bigint] WHERE id = $1`, d.ID, sau, bay)
	ws, version, err := staff.PendingWork(f.ctx, f.tx, sau)
	if err != nil {
		t.Fatal(err)
	}
	var ie *staff.InputError
	for _, w := range ws {
		var bad int64
		switch w.Kind {
		case staff.TripDriver, staff.RunDriver, staff.DraftDriver:
			bad = bay // Bảy đang là phụ
		case staff.TripHelper:
			bad = tam // Tám đang lái
		default:
			continue
		}
		err := staff.StopWork(f.ctx, f.tx, f.manager, stopNow, sau, staff.StopInput{Version: version, LeftOn: stopNow, Reassign: map[string]int64{w.Key(): bad}})
		if !errors.As(err, &ie) {
			t.Errorf("%s giao cho người đang giữ vai kia: muốn lời báo, được %v", w.Kind, err)
		}
	}
	if e, _ := staff.Get(f.ctx, f.tx, sau); !e.Active {
		t.Error("lần bị từ chối không được đánh dấu nghỉ")
	}
}

// Review 007: hai người cùng lúc ngưng làm việc A và B, mỗi người giao chuyến cho người kia: lần sau phải bị từ chối
// (không để chuyến nằm ở người đã nghỉ).
func TestQT5_NgungCheoNhauCungLuc(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	boss, err := auth.CreateUser(ctx, pool, "gd_x", "mat-khau-gd-x", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	var job int64
	if err := pool.QueryRow(ctx, `SELECT id FROM jobs WHERE name = 'Tài xế'`).Scan(&job); err != nil {
		t.Fatal(err)
	}
	ea, err := staff.Create(ctx, pool, boss, staff.Input{Name: "A", JobID: job})
	if err != nil {
		t.Fatal(err)
	}
	eb, err := staff.Create(ctx, pool, boss, staff.Input{Name: "B", JobID: job})
	if err != nil {
		t.Fatal(err)
	}
	trip := func(code string, driver int64) {
		if _, err := pool.Exec(ctx, `WITH o AS (INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
			rounding_mode, rounding_adj, amount_due) VALUES ($1, $2, (SELECT id FROM price_lists WHERE code = 'retail'), 100000, 100, 'down', 0, 100000)
			RETURNING id), d AS (INSERT INTO deliveries (order_id, method, address, phone, ship_date) SELECT id, 'own', 'Ấp 3', '0900', '2026-12-27' FROM o
			RETURNING order_id) INSERT INTO delivery_trips (order_id, driver_id) SELECT order_id, $3::bigint FROM d`, code, boss.ID, driver); err != nil {
			t.Fatal(err)
		}
	}
	trip("BH870001", ea.ID)
	trip("BH870002", eb.ID)
	input := func(who, to int64) staff.StopInput {
		ws, v, err := staff.PendingWork(ctx, pool, who)
		if err != nil || len(ws) != 1 {
			t.Fatalf("việc dở của %d: %v %v", who, ws, err)
		}
		return staff.StopInput{Version: v, LeftOn: stopNow, Reassign: map[string]int64{ws[0].Key(): to}}
	}
	inA, inB := input(ea.ID, eb.ID), input(eb.ID, ea.ID)
	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := staff.StopWork(ctx, txA, boss, stopNow, ea.ID, inA); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- staff.StopWork(ctx, pool, boss, stopNow, eb.ID, inB) }()
	time.Sleep(300 * time.Millisecond)
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Error("lần thứ hai giao chuyến cho người vừa nghỉ")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM delivery_trips t JOIN employees e ON e.id = t.driver_id WHERE NOT e.active AND t.step <> 'delivered'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d chuyến chưa giao nằm ở người đã nghỉ %v", n, err)
	}
}

// Review 007: tài khoản vừa được mở khóa ở máy khác đúng lúc ngưng làm việc: sau cả hai, tài khoản vẫn phải khóa.
func TestQT5_MoKhoaCungLucNgung(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	boss, err := auth.CreateUser(ctx, pool, "gd_y", "mat-khau-gd-y", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	var job int64
	if err := pool.QueryRow(ctx, `SELECT id FROM jobs WHERE name = 'Thu ngân'`).Scan(&job); err != nil {
		t.Fatal(err)
	}
	e, err := staff.Create(ctx, pool, boss, staff.Input{Name: "Lan", JobID: job})
	if err != nil {
		t.Fatal(err)
	}
	lan, err := auth.CreateUser(ctx, pool, "lan_y", "mat-khau-lan-y", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET employee_id = $1, active = false WHERE id = $2`, e.ID, lan.ID); err != nil {
		t.Fatal(err)
	}
	_, v, err := staff.PendingWork(ctx, pool, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET active = true WHERE id = $1`, lan.ID); err != nil { // như access.Unlock
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- staff.StopWork(ctx, pool, boss, stopNow, e.ID, staff.StopInput{Version: v, LeftOn: stopNow})
	}()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var active bool
	if err := pool.QueryRow(ctx, `SELECT active FROM users WHERE id = $1`, lan.ID).Scan(&active); err != nil || active {
		t.Errorf("tài khoản người đã nghỉ còn mở: %v %v", active, err)
	}
}

// Review 007: không ghi ngày nghỉ thì lấy hôm nay theo giờ Việt Nam (20:00 UTC ngày 27/12 = sáng 28/12 ở Việt Nam).
func TestQT5_NgayNghiMacDinhGioVN(t *testing.T) {
	f := newFx(t)
	sau := f.emp("Tài xế Sáu", "Tài xế")
	_, v, err := staff.PendingWork(f.ctx, f.tx, sau)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	if err := staff.StopWork(f.ctx, f.tx, f.manager, now, sau, staff.StopInput{Version: v}); err != nil {
		t.Fatal(err)
	}
	if e, _ := staff.Get(f.ctx, f.tx, sau); e.LeftOn == nil || e.LeftOn.Format("2006-01-02") != "2026-12-28" {
		t.Errorf("ngày nghỉ: %v", e.LeftOn)
	}
}
