package staff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// Ngưng làm việc (specs/007-tai-khoan-phan-quyen câu chuyện 5, research R7).

// WorkKind là loại việc đang dở của một nhân viên.
type WorkKind string

const (
	TripDriver  WorkKind = "trip_driver"  // tài xế chuyến 004 chưa giao
	TripHelper  WorkKind = "trip_helper"  // phụ chuyến 004 chưa giao
	RunDriver   WorkKind = "run_driver"   // tài xế xe đi 005 chưa xong
	RunHelper   WorkKind = "run_helper"   // phụ xe đi 005 chưa xong
	DraftDriver WorkKind = "draft_driver" // tài xế ghi sẵn ở đơn nháp (giao sau)
	DraftHelper WorkKind = "draft_helper" // phụ ghi sẵn ở đơn nháp
	DraftOwner  WorkKind = "draft"        // đơn nháp tài khoản người đó lập
	CountOwner  WorkKind = "count"        // phiếu kiểm đang kiểm tài khoản người đó lập
)

// Work là một việc đang dở: Label là việc, As là người đó đang là gì; Account: người thay là tài khoản (không thì
// là nhân viên).
type Work struct {
	Kind    WorkKind
	ID      int64
	Label   string
	As      string
	Account bool
}

// Key là khóa của việc trong StopInput.Reassign.
func (w Work) Key() string { return string(w.Kind) + ":" + fmt.Sprint(w.ID) }

func accountOf(ctx context.Context, c db.Conn, id int64) (int64, error) {
	var acc int64
	err := c.QueryRow(ctx, `SELECT id FROM users WHERE employee_id = $1`, id).Scan(&acc)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return acc, err
}

// PendingWork là việc đang dở của nhân viên id (câu chuyện 5.2) và phiên bản của danh sách đó (StopWork từ chối khi
// việc đã đổi từ lúc mở khung).
func PendingWork(ctx context.Context, c db.Conn, id int64) ([]Work, string, error) {
	acc, err := accountOf(ctx, c, id)
	if err != nil {
		return nil, "", err
	}
	var ws []Work
	add := func(kind WorkKind, as string, account bool, sql string, args ...any) error {
		rows, err := c.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Work, error) {
			w := Work{Kind: kind, As: as, Account: account}
			return w, r.Scan(&w.ID, &w.Label)
		})
		ws = append(ws, got...)
		return err
	}
	trip := `SELECT t.id, 'Chuyến ' || o.code || ' · ' || CASE t.step WHEN 'waiting' THEN 'Chờ soạn' WHEN 'prepared' THEN 'Đã soạn' ELSE 'Đang giao' END
		FROM delivery_trips t JOIN sale_orders o ON o.id = t.order_id WHERE t.step <> 'delivered'`
	run := `SELECT r.id, 'Xe đi số ' || r.no || ' ngày ' || to_char(r.run_date, 'DD/MM') || ' · ' || CASE r.step WHEN 'prep' THEN 'Chờ đi' ELSE 'Đang đi' END
		FROM runs r WHERE r.step IN ('prep', 'road')`
	draft := `SELECT d.id, 'Đơn nháp mở ' || to_char(d.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'DD/MM HH24:MI') FROM sale_drafts d WHERE d.status = 'open'`
	steps := []func() error{
		func() error {
			return add(TripDriver, "Tài xế", false, trip+` AND t.driver_id = $1 ORDER BY t.id`, id)
		},
		func() error {
			return add(TripHelper, "Phụ", false, trip+` AND EXISTS (SELECT 1 FROM trip_helpers h WHERE h.trip_id = t.id AND h.courier_id = $1) ORDER BY t.id`, id)
		},
		func() error { return add(RunDriver, "Tài xế", false, run+` AND r.driver_id = $1 ORDER BY r.id`, id) },
		func() error {
			return add(RunHelper, "Phụ", false, run+` AND EXISTS (SELECT 1 FROM run_helpers h WHERE h.run_id = r.id AND h.courier_id = $1) ORDER BY r.id`, id)
		},
		func() error {
			return add(DraftDriver, "Tài xế (giao sau)", false, draft+` AND d.ship_driver_id = $1 ORDER BY d.id`, id)
		},
		func() error {
			return add(DraftHelper, "Phụ (giao sau)", false, draft+` AND $1 = ANY(d.ship_helpers) ORDER BY d.id`, id)
		},
		func() error {
			return add(DraftOwner, "Người lập", true, draft+` AND d.created_by = $1 ORDER BY d.id`, acc)
		},
		func() error {
			return add(CountOwner, "Người lập", true, `SELECT k.id, 'Phiếu kiểm ' || k.code || ' · đang kiểm' FROM stock_counts k
				WHERE k.status = 'open' AND k.created_by = $1 ORDER BY k.id`, acc)
		},
	}
	for _, f := range steps {
		if err := f(); err != nil {
			return nil, "", err
		}
	}
	keys := make([]string, len(ws))
	for i, w := range ws {
		keys[i] = w.Key()
	}
	sum := sha256.Sum256([]byte(strings.Join(keys, ",")))
	return ws, hex.EncodeToString(sum[:8]), nil
}

// StopInput là khung Ngưng làm việc: Reassign theo Work.Key(): người thay (nhân viên hay tài khoản), 0 = bỏ gán (việc
// của tài khoản: để nguyên).
type StopInput struct {
	Version  string
	LeftOn   time.Time
	Reassign map[string]int64
}

// StopWork ngưng làm việc nhân viên id trong một giao dịch (câu chuyện 5.3): chuyển việc dở, khóa tài khoản, đăng
// xuất mọi máy, đánh dấu nghỉ; việc vừa đổi ở máy khác thì không làm gì.
func StopWork(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, in StopInput) error {
	if err := auth.Require(actor, auth.PermManageStaff, "ngưng làm việc"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var name string
		var active bool
		err := tx.QueryRow(ctx, `SELECT name, active FROM employees WHERE id = $1 FOR UPDATE`, id).Scan(&name, &active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !active {
			return &InputError{name + " đã nghỉ"}
		}
		var acc int64
		var accActive, director bool
		err = tx.QueryRow(ctx, `SELECT u.id, u.active, r.is_director FROM users u JOIN roles r ON r.id = u.role_id WHERE u.employee_id = $1 FOR UPDATE OF u`, id).
			Scan(&acc, &accActive, &director)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if acc != 0 && acc == actor.ID {
			return &InputError{"Không ngưng làm việc chính mình"}
		}
		if director && !actor.Director {
			return &auth.ForbiddenError{Perm: auth.PermManageAccess, Action: "ngưng làm việc của Giám đốc"}
		}
		if director && accActive {
			if err := keepDirector(ctx, tx, acc); err != nil {
				return err
			}
		}
		ws, version, err := PendingWork(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.Version != version {
			return &InputError{"Việc của " + name + " vừa đổi ở máy khác; mở lại khung Ngưng làm việc"}
		}
		var log []string
		for _, w := range ws {
			to := in.Reassign[w.Key()]
			who, err := target(ctx, tx, w, to, id, acc)
			if err != nil {
				return err
			}
			if err := reassign(ctx, tx, w, id, to); err != nil {
				return err
			}
			log = append(log, w.Label+" ("+w.As+") → "+who)
		}
		left := in.LeftOn
		if left.IsZero() {
			left = now.In(vnZone) // hôm nay theo giờ Việt Nam
		}
		if _, err := tx.Exec(ctx, `UPDATE employees SET active = false, left_on = $2, updated_at = now() WHERE id = $1`, id, left.Format("2006-01-02")); err != nil {
			return err
		}
		if acc != 0 && accActive {
			if _, err := tx.Exec(ctx, `UPDATE users SET active = false WHERE id = $1`, acc); err != nil {
				return err
			}
			if err := auth.EndSessions(ctx, tx, acc, ""); err != nil {
				return err
			}
			if err := auth.ForgetDevices(ctx, tx, acc); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Lock, EntityType: audit.Account, EntityID: acc}); err != nil {
				return err
			}
		}
		text := "Nghỉ từ " + left.Format("02/01/2006")
		if len(log) > 0 {
			text += "; " + strings.Join(log, "; ")
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.StopWork, EntityType: audit.Employee, EntityID: id, New: audit.Text(text)})
	})
}

// target kiểm người thay to cho việc w (nhân viên đang làm khác người nghỉ; tài khoản đang dùng khác tài khoản bị khóa)
// và trả tên để ghi nhật ký.
func target(ctx context.Context, tx pgx.Tx, w Work, to, emp, acc int64) (string, error) {
	if to == 0 {
		if w.Account {
			return "để nguyên", nil
		}
		return "bỏ gán", nil
	}
	var name string
	var err error
	if w.Account {
		err = tx.QueryRow(ctx, `SELECT username FROM users WHERE id = $1 AND active AND id <> $2 AND lower(username) <> $3 FOR SHARE`, to, acc, auth.SystemUsername).Scan(&name)
	} else {
		err = tx.QueryRow(ctx, `SELECT name FROM employees WHERE id = $1 AND active AND id <> $2 FOR SHARE`, to, emp).Scan(&name)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", &InputError{"Người thay cho " + w.Label + " không đúng (đã nghỉ, đã khóa, hay là chính người nghỉ)"}
	}
	if err != nil {
		return "", err
	}
	if q, ok := otherRole[w.Kind]; ok { // luật "Phụ trùng tài xế" của 004, 005
		var clash bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (`+q+`)`, w.ID, to).Scan(&clash); err != nil {
			return "", err
		}
		if clash {
			return "", &InputError{name + " đang là " + map[bool]string{true: "phụ", false: "tài xế"}[strings.Contains(string(w.Kind), "driver")] +
				" của " + w.Label + ": chọn người khác"}
		}
	}
	return name, nil
}

// otherRole: người thay to ($2) đã giữ vai kia trên cùng chuyến, xe đi, đơn nháp ($1) chưa.
var otherRole = map[WorkKind]string{
	TripDriver:  `SELECT 1 FROM trip_helpers WHERE trip_id = $1 AND courier_id = $2`,
	TripHelper:  `SELECT 1 FROM delivery_trips WHERE id = $1 AND driver_id = $2`,
	RunDriver:   `SELECT 1 FROM run_helpers WHERE run_id = $1 AND courier_id = $2`,
	RunHelper:   `SELECT 1 FROM runs WHERE id = $1 AND driver_id = $2`,
	DraftDriver: `SELECT 1 FROM sale_drafts WHERE id = $1 AND $2 = ANY(ship_helpers)`,
	DraftHelper: `SELECT 1 FROM sale_drafts WHERE id = $1 AND ship_driver_id = $2`,
}

func reassign(ctx context.Context, tx pgx.Tx, w Work, emp, to int64) error {
	var p any
	if to != 0 {
		p = to
	}
	var err error
	switch w.Kind {
	case TripDriver:
		_, err = tx.Exec(ctx, `UPDATE delivery_trips SET driver_id = $2 WHERE id = $1`, w.ID, p)
	case RunDriver:
		_, err = tx.Exec(ctx, `UPDATE runs SET driver_id = $2 WHERE id = $1`, w.ID, p)
	case TripHelper, RunHelper:
		table, col := "trip_helpers", "trip_id"
		if w.Kind == RunHelper {
			table, col = "run_helpers", "run_id"
		}
		if _, err = tx.Exec(ctx, `DELETE FROM `+table+` WHERE `+col+` = $1 AND courier_id = $2`, w.ID, emp); err == nil && to != 0 {
			_, err = tx.Exec(ctx, `INSERT INTO `+table+` (`+col+`, courier_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, w.ID, to)
		}
	case DraftDriver:
		_, err = tx.Exec(ctx, `UPDATE sale_drafts SET ship_driver_id = $2 WHERE id = $1`, w.ID, p)
	case DraftHelper:
		var hs []int64
		if err = tx.QueryRow(ctx, `SELECT ship_helpers FROM sale_drafts WHERE id = $1`, w.ID).Scan(&hs); err == nil {
			hs = slices.DeleteFunc(hs, func(h int64) bool { return h == emp })
			if to != 0 && !slices.Contains(hs, to) {
				hs = append(hs, to)
			}
			_, err = tx.Exec(ctx, `UPDATE sale_drafts SET ship_helpers = $2 WHERE id = $1`, w.ID, hs)
		}
	case DraftOwner:
		if to != 0 {
			_, err = tx.Exec(ctx, `UPDATE sale_drafts SET created_by = $2 WHERE id = $1`, w.ID, to)
		}
	case CountOwner:
		if to != 0 {
			_, err = tx.Exec(ctx, `UPDATE stock_counts SET created_by = $2 WHERE id = $1`, w.ID, to)
		}
	}
	return err
}

// keepDirector khóa các dòng tài khoản Giám đốc đang dùng (theo id) rồi báo lỗi nếu bỏ acc ra thì không còn ai
// (đề xuất 18; cùng luật access.Lock).
func keepDirector(ctx context.Context, tx pgx.Tx, acc int64) error {
	rows, err := tx.Query(ctx, `SELECT u.id FROM users u JOIN roles r ON r.id = u.role_id
		WHERE r.is_director AND u.active ORDER BY u.id FOR UPDATE OF u`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if slices.Contains(ids, acc) && len(ids) == 1 {
		return &InputError{"Phải còn ít nhất một tài khoản Giám đốc đang dùng"}
	}
	return nil
}

// Rejoin: nhân viên đã nghỉ làm lại (câu chuyện 5.5): về Đang làm; tài khoản vẫn khóa, mở riêng nếu cần.
func Rejoin(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermManageStaff, "đánh dấu làm lại"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var active bool
		err := tx.QueryRow(ctx, `SELECT active FROM employees WHERE id = $1 FOR UPDATE`, id).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if active {
			return &InputError{"Nhân viên này đang làm"}
		}
		if _, err := tx.Exec(ctx, `UPDATE employees SET active = true, left_on = NULL, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Employee, EntityID: id,
			Field: "active", Old: audit.Text("đã nghỉ"), New: audit.Text("đang làm")})
	})
}

// Option là một người thay trong khung Ngưng làm việc.
type Option struct {
	ID   int64
	Name string
}

// Replacements là người thay cho nhân viên id: nhân viên đang làm khác (việc tài xế, phụ) và tài khoản đang dùng
// khác (nháp, phiếu kiểm), câu chuyện 5.2.
func Replacements(ctx context.Context, c db.Conn, id int64) (emps, accs []Option, err error) {
	rows, err := c.Query(ctx, `SELECT id, name || ' · ' || (SELECT name FROM jobs WHERE jobs.id = e.job_id) FROM employees e
		WHERE active AND id <> $1 ORDER BY name, id`, id)
	if err != nil {
		return nil, nil, err
	}
	if emps, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Option]); err != nil {
		return nil, nil, err
	}
	rows, err = c.Query(ctx, `SELECT u.id, u.username || ' · ' || r.name FROM users u JOIN roles r ON r.id = u.role_id
		WHERE u.active AND u.employee_id IS DISTINCT FROM $1 AND lower(u.username) <> $2 ORDER BY u.username`, id, auth.SystemUsername)
	if err != nil {
		return nil, nil, err
	}
	accs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Option])
	return emps, accs, err
}

// vnZone là giờ Việt Nam (như các gói booking, delivery, sales).
var vnZone = time.FixedZone("ICT", 7*3600)
