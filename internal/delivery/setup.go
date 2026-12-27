// Package delivery: giao hàng (specs/004-giao-hang): xe, người đi giao, chuyến và các bước, trang Chờ giao.
// Gói này không gọi sales: đọc đơn bằng SQL; sales gọi CreateForOrder trong giao dịch thanh toán.
package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// ErrNotFound: không có xe, người, chuyến này.
var ErrNotFound = errors.New("không có")

// InputError là lỗi dữ liệu nhập hoặc luật nghiệp vụ, Msg là lời báo cho người dùng.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

const msgUsed = "Đã đi chuyến, chỉ ngưng dùng được"

// Vehicle là một xe của cửa hàng (data-model.md vehicles). Trips: số chuyến đã gán xe này.
type Vehicle struct {
	ID     int64
	Plate  string
	Name   string
	Active bool
	Trips  int
}

// VehicleInput là thông tin nhập khi thêm, sửa xe.
type VehicleInput struct {
	Plate  string
	Name   string
	Active bool
}

// Courier là một người đi giao (data-model.md couriers; 007 đổi tên thành employees). Thêm ở đây thì chức vụ
// Phụ xe, sửa ở hồ sơ nhân viên (specs/007-tai-khoan-phan-quyen). DriverTrips, HelperTrips: số chuyến làm tài xế, làm phụ.
type Courier struct {
	ID          int64
	Name        string
	Phone       string
	Active      bool
	DriverTrips int
	HelperTrips int
}

// CourierInput là thông tin nhập khi thêm, sửa người đi giao.
type CourierInput struct {
	Name   string
	Phone  string
	Active bool
}

func tooLong(what, v string, max int) error {
	if n := utf8.RuneCountInString(v); n > max {
		return &InputError{fmt.Sprintf("%s dài %d ký tự, tối đa %d", what, n, max)}
	}
	return nil
}

func (in *VehicleInput) clean() error {
	in.Plate, in.Name = strings.TrimSpace(in.Plate), strings.TrimSpace(in.Name)
	if in.Plate == "" {
		return &InputError{"Nhập biển số"}
	}
	if err := tooLong("Biển số", in.Plate, 20); err != nil {
		return err
	}
	return tooLong("Tên gọi", in.Name, 60)
}

func (in *CourierInput) clean() error {
	in.Name, in.Phone = strings.TrimSpace(in.Name), strings.TrimSpace(in.Phone)
	if in.Name == "" {
		return &InputError{"Nhập tên người đi giao"}
	}
	if err := tooLong("Tên", in.Name, 80); err != nil {
		return err
	}
	return tooLong("Số điện thoại", in.Phone, 30)
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func isFK(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23503"
}

func yesNo(b bool) string {
	if b {
		return "có"
	}
	return "không"
}

type change struct{ field, old, new string }

// recordChanges ghi mỗi trường đổi một dòng nhật ký; trả false nếu không có gì đổi.
func recordChanges(ctx context.Context, tx pgx.Tx, actor int64, et audit.EntityType, id int64, chs []change) (bool, error) {
	changed := false
	for _, ch := range chs {
		if ch.old == ch.new {
			continue
		}
		changed = true
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: et, EntityID: id,
			Field: ch.field, Old: audit.Text(ch.old), New: audit.Text(ch.new)}); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// CreateVehicle thêm xe (tiêu chí 4.1): chỉ chủ; biển số trùng (bỏ khoảng trắng, hoa thường) thì *InputError.
func CreateVehicle(ctx context.Context, c db.Conn, actor *auth.User, in VehicleInput) (*Vehicle, error) {
	if err := auth.Require(actor, auth.PermManageDeliverySetup, "thêm xe"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO vehicles (plate, name, active) VALUES ($1, $2, $3) RETURNING id`,
			in.Plate, in.Name, in.Active).Scan(&id); err != nil {
			if isUnique(err) {
				return &InputError{"Biển số " + in.Plate + " đã có"}
			}
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Vehicle, EntityID: id,
			New: audit.Snapshot(in.Plate, map[string]any{"plate": in.Plate, "name": in.Name, "active": in.Active})})
	})
	if err != nil {
		return nil, err
	}
	return getVehicle(ctx, c, id)
}

// UpdateVehicle sửa biển số, tên gọi, còn dùng (4.1, 4.3); mỗi trường đổi một dòng nhật ký.
func UpdateVehicle(ctx context.Context, c db.Conn, actor *auth.User, id int64, in VehicleInput) (*Vehicle, error) {
	if err := auth.Require(actor, auth.PermManageDeliverySetup, "sửa xe"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var old VehicleInput
		err := tx.QueryRow(ctx, `SELECT plate, name, active FROM vehicles WHERE id = $1 FOR UPDATE`, id).Scan(&old.Plate, &old.Name, &old.Active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		changed, err := recordChanges(ctx, tx, actor.ID, audit.Vehicle, id, []change{
			{"plate", old.Plate, in.Plate}, {"name", old.Name, in.Name}, {"active", yesNo(old.Active), yesNo(in.Active)}})
		if err != nil || !changed {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE vehicles SET plate = $2, name = $3, active = $4 WHERE id = $1`, id, in.Plate, in.Name, in.Active); err != nil {
			if isUnique(err) {
				return &InputError{"Biển số " + in.Plate + " đã có"}
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return getVehicle(ctx, c, id)
}

// DeleteVehicle xóa xe chưa đi chuyến nào (4.4); đã đi thì *InputError.
func DeleteVehicle(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermManageDeliverySetup, "xóa xe"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var plate string
		err := tx.QueryRow(ctx, `DELETE FROM vehicles WHERE id = $1 RETURNING plate`, id).Scan(&plate)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if isFK(err) {
			return &InputError{msgUsed}
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.Vehicle, EntityID: id,
			Old: audit.Text(plate)})
	})
}

const vehicleCols = `SELECT v.id, v.plate, v.name, v.active, (SELECT count(*) FROM delivery_trips t WHERE t.vehicle_id = v.id) FROM vehicles v`

func scanVehicles(rows pgx.Rows) ([]Vehicle, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Vehicle, error) {
		var v Vehicle
		err := r.Scan(&v.ID, &v.Plate, &v.Name, &v.Active, &v.Trips)
		return v, err
	})
}

func getVehicle(ctx context.Context, c db.Conn, id int64) (*Vehicle, error) {
	rows, err := c.Query(ctx, vehicleCols+` WHERE v.id = $1`, id)
	if err != nil {
		return nil, err
	}
	vs, err := scanVehicles(rows)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, ErrNotFound
	}
	return &vs[0], nil
}

// Vehicles là danh sách xe theo biển số; activeOnly: chỉ xe còn dùng (danh sách chọn ở khung Gán người).
func Vehicles(ctx context.Context, c db.Conn, activeOnly bool) ([]Vehicle, error) {
	rows, err := c.Query(ctx, vehicleCols+` WHERE v.active OR NOT $1 ORDER BY v.plate`, activeOnly)
	if err != nil {
		return nil, err
	}
	return scanVehicles(rows)
}

// CreateCourier thêm người đi giao (4.2): chỉ chủ; không cần tài khoản.
func CreateCourier(ctx context.Context, c db.Conn, actor *auth.User, in CourierInput) (*Courier, error) {
	if err := auth.Require(actor, auth.PermManageDeliverySetup, "thêm người đi giao"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO employees (name, phone, active, job_id)
			VALUES ($1, $2, $3, (SELECT id FROM jobs WHERE name = 'Phụ xe')) RETURNING id`,
			in.Name, in.Phone, in.Active).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.Courier, EntityID: id,
			New: audit.Snapshot(in.Name, map[string]any{"name": in.Name, "phone": in.Phone, "active": in.Active})})
	})
	if err != nil {
		return nil, err
	}
	return getCourier(ctx, c, id)
}

// UpdateCourier sửa tên, số điện thoại, còn làm (4.2, 4.3).
func UpdateCourier(ctx context.Context, c db.Conn, actor *auth.User, id int64, in CourierInput) (*Courier, error) {
	if err := auth.Require(actor, auth.PermManageDeliverySetup, "sửa người đi giao"); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var old CourierInput
		err := tx.QueryRow(ctx, `SELECT name, phone, active FROM employees WHERE id = $1 FOR UPDATE`, id).Scan(&old.Name, &old.Phone, &old.Active)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		changed, err := recordChanges(ctx, tx, actor.ID, audit.Courier, id, []change{
			{"name", old.Name, in.Name}, {"phone", old.Phone, in.Phone}, {"active", yesNo(old.Active), yesNo(in.Active)}})
		if err != nil || !changed {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE employees SET name = $2, phone = $3, active = $4 WHERE id = $1`, id, in.Name, in.Phone, in.Active)
		return err
	})
	if err != nil {
		return nil, err
	}
	return getCourier(ctx, c, id)
}

// DeleteCourier xóa người chưa đi chuyến nào, kể cả làm phụ (4.4).
func DeleteCourier(ctx context.Context, c db.Conn, actor *auth.User, id int64) error {
	if err := auth.Require(actor, auth.PermManageDeliverySetup, "xóa người đi giao"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM employees WHERE id = $1 RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if isFK(err) {
			return &InputError{msgUsed}
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Delete, EntityType: audit.Courier, EntityID: id,
			Old: audit.Text(name)})
	})
}

const courierCols = `SELECT p.id, p.name, p.phone, p.active,
	(SELECT count(*) FROM delivery_trips t WHERE t.driver_id = p.id),
	(SELECT count(*) FROM trip_helpers h WHERE h.courier_id = p.id) FROM employees p`

func scanCouriers(rows pgx.Rows) ([]Courier, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Courier, error) {
		var p Courier
		err := r.Scan(&p.ID, &p.Name, &p.Phone, &p.Active, &p.DriverTrips, &p.HelperTrips)
		return p, err
	})
}

func getCourier(ctx context.Context, c db.Conn, id int64) (*Courier, error) {
	rows, err := c.Query(ctx, courierCols+` WHERE p.id = $1`, id)
	if err != nil {
		return nil, err
	}
	ps, err := scanCouriers(rows)
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, ErrNotFound
	}
	return &ps[0], nil
}

// Couriers là danh sách người đi giao theo tên; activeOnly: chỉ người còn làm.
func Couriers(ctx context.Context, c db.Conn, activeOnly bool) ([]Courier, error) {
	rows, err := c.Query(ctx, courierCols+` WHERE p.active OR NOT $1 ORDER BY p.name, p.id`, activeOnly)
	if err != nil {
		return nil, err
	}
	return scanCouriers(rows)
}
