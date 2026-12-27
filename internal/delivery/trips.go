package delivery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

// Chuyến giao (specs/004-giao-hang câu chuyện 2, 3; FR-205, FR-206, FR-211; R2, R4) [GH-02, GH-04].

var (
	// ErrStepChanged: chuyến đã sang bước khác bước người bấm thấy (máy khác vừa bấm, R4).
	ErrStepChanged = errors.New("chuyến vừa đổi bước")
	// ErrNeedAssign: Xe đi mà chuyến chưa có xe và tài xế (Xe nhà) hoặc người chở (Xe ngoài), tiêu chí 2.4.
	ErrNeedAssign = errors.New("chuyến chưa gán người")
)

// MsgNeedPeople: Gán người bỏ trống người khi chuyến đang giao (Assign trả ErrNeedAssign).
const MsgNeedPeople = "Chuyến đang giao: phải có xe và tài xế (Xe ngoài: người chở)"

// StepLabelPickup là chữ của bước Đã giao ở chuyến hẹn lấy (câu chuyện 9 tiêu chí 2).
const StepLabelPickup = "Khách đã lấy"

// StepLabel là chữ hiển thị của bước (arrived: Tới nơi, không phải cột riêng).
func StepLabel(s string) string {
	switch s {
	case "waiting":
		return "Chờ soạn"
	case "prepared":
		return "Đã soạn"
	case "on_road":
		return "Đang giao"
	case "arrived":
		return "Tới nơi"
	case "delivered":
		return "Đã giao"
	}
	return s
}

// Ref là một người đi giao gán trên chuyến.
type Ref struct {
	ID   int64
	Name string
}

// Trip là một chuyến giao cùng thông tin giao của đơn và nhật ký (cũ trước).
type Trip struct {
	ID, OrderID int64
	OrderCode   string
	Cancelled   bool
	Backdated   bool // đơn lùi ngày: bấm thẳng Giao xong được (nhập bù)
	Info        Info
	Step        string
	VehicleID   *int64
	Vehicle     string // biển số và tên gọi
	DriverID    *int64
	Driver      string
	Helpers     []Ref // theo tên
	Carrier     string
	CarrierFee  *int64

	PreparedAt, DepartedAt, ArrivedAt, DeliveredAt, SignedAt *time.Time
	PreparedBy, DepartedBy, ArrivedBy, DeliveredBy, SignedBy string
	Backfill                                                 bool
	Log                                                      []audit.Row
}

// NeedFee: chuyến Xe ngoài đã giao mà chưa ghi Xe thu (nhãn "chưa ghi xe thu", tiêu chí 3.2).
func (t *Trip) NeedFee() bool {
	return t.Info.Method == "outside" && t.Step == "delivered" && t.CarrierFee == nil
}

// StepLabel là chữ của bước hiện tại.
func (t *Trip) StepLabel() string { return StepLabel(t.Step) }

func vehicleLabel(plate, name string) string { return strings.TrimSpace(plate + " " + name) }

// Get đọc chuyến id; ErrNotFound nếu không có.
func Get(ctx context.Context, c db.Conn, id int64) (*Trip, error) {
	t := &Trip{ID: id}
	var plate, vname, driver *string
	var by [5]*string
	err := c.QueryRow(ctx, `SELECT t.order_id, o.code, o.status = 'cancelled', o.entered_at IS NOT NULL,
		g.method, g.address, g.receiver, g.phone, g.ship_date, g.note,
		t.step, t.vehicle_id, v.plate, v.name, t.driver_id, d.name, t.carrier, t.carrier_fee,
		t.prepared_at, up.username, t.departed_at, ud.username, t.arrived_at, ua.username,
		t.delivered_at, ul.username, t.signed_at, us.username, t.delivered_backfill
		FROM delivery_trips t JOIN sale_orders o ON o.id = t.order_id JOIN deliveries g ON g.order_id = t.order_id
		LEFT JOIN vehicles v ON v.id = t.vehicle_id LEFT JOIN employees d ON d.id = t.driver_id
		LEFT JOIN users up ON up.id = t.prepared_by LEFT JOIN users ud ON ud.id = t.departed_by
		LEFT JOIN users ua ON ua.id = t.arrived_by LEFT JOIN users ul ON ul.id = t.delivered_by
		LEFT JOIN users us ON us.id = t.signed_by
		WHERE t.id = $1`, id).Scan(&t.OrderID, &t.OrderCode, &t.Cancelled, &t.Backdated,
		&t.Info.Method, &t.Info.Address, &t.Info.Receiver, &t.Info.Phone, &t.Info.Date, &t.Info.Note,
		&t.Step, &t.VehicleID, &plate, &vname, &t.DriverID, &driver, &t.Carrier, &t.CarrierFee,
		&t.PreparedAt, &by[0], &t.DepartedAt, &by[1], &t.ArrivedAt, &by[2], &t.DeliveredAt, &by[3], &t.SignedAt, &by[4], &t.Backfill)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.Info.Date = time.Date(t.Info.Date.Year(), t.Info.Date.Month(), t.Info.Date.Day(), 0, 0, 0, 0, vnZone)
	if plate != nil {
		t.Vehicle = vehicleLabel(*plate, *vname)
	}
	if driver != nil {
		t.Driver = *driver
	}
	for i, p := range []*string{&t.PreparedBy, &t.DepartedBy, &t.ArrivedBy, &t.DeliveredBy, &t.SignedBy} {
		if by[i] != nil {
			*p = *by[i]
		}
	}
	if t.Helpers, err = helpers(ctx, c, id); err != nil {
		return nil, err
	}
	if t.Log, err = audit.List(ctx, c, audit.Trip, id); err != nil {
		return nil, err
	}
	return t, nil
}

func helpers(ctx context.Context, c db.Conn, trip int64) ([]Ref, error) {
	rows, err := c.Query(ctx, `SELECT c.id, c.name FROM trip_helpers h JOIN employees c ON c.id = h.courier_id
		WHERE h.trip_id = $1 ORDER BY c.name, c.id`, trip)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Ref])
}

func helperText(hs []Ref) string {
	names := make([]string, len(hs))
	for i, h := range hs {
		names[i] = h.Name
	}
	return strings.Join(names, ", ")
}

// lockTrip khóa chuyến id trong tx và đọc nó.
func lockTrip(ctx context.Context, tx pgx.Tx, id int64) (*Trip, error) {
	var x int64
	err := tx.QueryRow(ctx, `SELECT id FROM delivery_trips WHERE id = $1 FOR UPDATE`, id).Scan(&x)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t, err := Get(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if t.Cancelled {
		return nil, &InputError{"Đơn " + t.OrderCode + " đã hủy, không giao"}
	}
	return t, nil
}

func feeText(v *int64) string {
	if v == nil {
		return ""
	}
	return money.Format(*v)
}

func stepAudit(ctx context.Context, tx pgx.Tx, actor, trip int64, old, new string) error {
	return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Update, EntityType: audit.Trip, EntityID: trip,
		Field: "step", Old: audit.Text(old), New: audit.Text(new)})
}

// editTrip chạy fn với chuyến id đã khóa (quyền bán hàng), rồi ghi lúc đổi để trang Chờ giao làm mới.
func editTrip(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, fn func(tx pgx.Tx, t *Trip) error) error {
	if err := auth.Require(actor, auth.PermSell, "giao hàng"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		t, err := lockTrip(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := fn(tx, t); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE delivery_trips SET updated_at = $2 WHERE id = $1`, id, now)
		return err
	})
}

// Seen là bước người bấm thấy trên thẻ: như Step, riêng Đang giao đã Tới nơi là "arrived". Step, Undo so bước
// thấy này dưới khóa để hai máy bấm cùng lúc chỉ ghi một lần.
func (t *Trip) Seen() string {
	if t.Step == "on_road" && t.ArrivedAt != nil {
		return "arrived"
	}
	return t.Step
}

// Step bấm bước to (prepared, on_road, arrived, delivered) cho chuyến đang ở bước from (bước người bấm thấy).
// Chuyến đã sang bước khác: ErrStepChanged. Xe đi khi chưa gán người: ErrNeedAssign. Bước phải liền nhau; đơn lùi
// ngày bấm thẳng Giao xong được (ghi "nhập bù", các lúc trước bằng lúc bấm).
func Step(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, from, to string) error {
	return editTrip(ctx, c, actor, now, id, func(tx pgx.Tx, t *Trip) error {
		// Giao xong từ Đang giao: máy khác vừa bấm Tới nơi cũng không sao (cùng một ý).
		if seen := t.Seen(); seen != from && !(to == "delivered" && from == "on_road" && seen == "arrived") {
			return ErrStepChanged
		}
		if from == "arrived" {
			from = "on_road"
		}
		var set, label string
		switch {
		case to == "prepared" && from == "waiting":
			set = `step = 'prepared', prepared_at = $2, prepared_by = $3`
		case to == "on_road" && t.Info.Method == "pickup":
			return &InputError{"Khách hẹn lấy: không có bước Đang giao"}
		case to == "delivered" && from == "prepared" && t.Info.Method == "pickup":
			set = `step = 'delivered', departed_at = $2, departed_by = $3, delivered_at = $2, delivered_by = $3`
		case to == "on_road" && from == "prepared":
			if t.Info.Method == "outside" && t.Carrier == "" || t.Info.Method != "outside" && (t.VehicleID == nil || t.DriverID == nil) {
				return ErrNeedAssign
			}
			set = `step = 'on_road', departed_at = $2, departed_by = $3`
		case to == "arrived" && from == "on_road":
			set = `arrived_at = $2, arrived_by = $3`
		case to == "delivered" && from == "on_road":
			set = `step = 'delivered', delivered_at = $2, delivered_by = $3`
		case to == "delivered" && t.Backdated && (from == "waiting" || from == "prepared"):
			set = `step = 'delivered', delivered_at = $2, delivered_by = $3, delivered_backfill = true,
				prepared_at = COALESCE(prepared_at, $2), prepared_by = COALESCE(prepared_by, $3), departed_at = $2, departed_by = $3`
			label = "Đã giao (nhập bù)"
		default:
			return &InputError{"Không bấm được " + StepLabel(to) + " khi chuyến đang " + StepLabel(from)}
		}
		if label == "" {
			label = StepLabel(to)
		}
		if to == "delivered" && t.Info.Method == "pickup" {
			label = StepLabelPickup
		}
		if _, err := tx.Exec(ctx, `UPDATE delivery_trips SET `+set+` WHERE id = $1`, id, now, actor.ID); err != nil {
			return err
		}
		old := StepLabel(from)
		if to == "delivered" && t.ArrivedAt != nil {
			old = StepLabel("arrived")
		}
		return stepAudit(ctx, tx, actor.ID, id, old, label)
	})
}

// Undo lùi chuyến một bước (tiêu chí 2.5) từ bước from: Đã giao về Đang giao (bỏ liên ký), Tới nơi bỏ trước khi
// lùi Xe đi, Đang giao về Đã soạn, Đã soạn về Chờ soạn. Gán người giữ nguyên. Nhật ký giữ cả hai lần.
func Undo(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, from string) error {
	return editTrip(ctx, c, actor, now, id, func(tx pgx.Tx, t *Trip) error {
		if t.Seen() != from {
			return ErrStepChanged
		}
		var set, old, back string
		switch {
		case from == "delivered" && t.Info.Method == "pickup":
			set, old, back = `step = 'prepared', departed_at = NULL, departed_by = NULL, delivered_at = NULL, delivered_by = NULL,
				delivered_backfill = false, signed_at = NULL, signed_by = NULL`, StepLabelPickup, StepLabel("prepared")
		case from == "delivered":
			set, old, back = `step = 'on_road', delivered_at = NULL, delivered_by = NULL, delivered_backfill = false,
				signed_at = NULL, signed_by = NULL`, StepLabel("delivered"), StepLabel("on_road")
			if t.ArrivedAt != nil {
				back = StepLabel("arrived")
			}
		case from == "arrived":
			set, old, back = `arrived_at = NULL, arrived_by = NULL`, StepLabel("arrived"), StepLabel("on_road")
		case from == "on_road":
			set, old, back = `step = 'prepared', departed_at = NULL, departed_by = NULL`, StepLabel("on_road"), StepLabel("prepared")
		case from == "prepared":
			set, old, back = `step = 'waiting', prepared_at = NULL, prepared_by = NULL`, StepLabel("prepared"), StepLabel("waiting")
		default:
			return &InputError{"Chờ soạn là bước đầu, không lùi được"}
		}
		if _, err := tx.Exec(ctx, `UPDATE delivery_trips SET `+set+` WHERE id = $1`, id); err != nil {
			return err
		}
		return stepAudit(ctx, tx, actor.ID, id, old, back)
	})
}

// AssignInput là khung Gán người (câu chuyện 3). Xe nhà: xe, tài xế, phụ. Xe ngoài: người chở, Xe thu, phụ.
type AssignInput struct {
	Method     string // "own", "outside"; trống = giữ cách giao của đơn
	VehicleID  *int64
	DriverID   *int64
	Helpers    []int64
	Carrier    string
	CarrierFee *int64
}

// Assign gán xe, người của chuyến (tiêu chí 3.1–3.3): ở mọi bước trước Đã giao; phụ không trùng tài xế; xe, người
// gán mới phải còn dùng (đã gán thì giữ được); mỗi thứ đổi ghi một dòng nhật ký.
func Assign(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, in AssignInput) error {
	if err := in.Clean(); err != nil {
		return err
	}
	return editTrip(ctx, c, actor, now, id, func(tx pgx.Tx, t *Trip) error {
		if t.Step == "delivered" {
			return &InputError{"Chuyến đã Đã giao, không đổi người được"}
		}
		switch m := in.Method; {
		case m == "pickup":
			return &InputError{"Cách giao Khách tự lấy: đổi ở khung Sửa"}
		case t.Info.Method == "pickup" && (m == "" || m == "pickup"):
			return &InputError{"Khách hẹn lấy: không có người đi giao"}
		case t.Info.Method == "pickup" && (t.Info.Address == "" || t.Info.Phone == ""):
			return &InputError{MsgInfoMissing}
		}
		return assignCrew(ctx, tx, actor.ID, now, t, in)
	})
}

// Clean chuẩn hóa ô người (bỏ khoảng trắng, phụ trùng) và kiểm độ dài, Xe thu, phụ trùng tài xế.
func (in *AssignInput) Clean() error {
	in.Carrier = strings.TrimSpace(in.Carrier)
	if n := utf8.RuneCountInString(in.Carrier); n > 120 {
		return &InputError{"Người chở dài quá, tối đa 120 ký tự"}
	}
	if in.CarrierFee != nil && *in.CarrierFee < 0 {
		return &InputError{"Xe thu không được âm"}
	}
	slices.Sort(in.Helpers)
	in.Helpers = slices.Compact(in.Helpers)
	if in.DriverID != nil && slices.Contains(in.Helpers, *in.DriverID) {
		return &InputError{"Phụ trùng tài xế"}
	}
	return nil
}

// assignCrew ghi người của chuyến t đã khóa (in đã Clean), ghi nhật ký từng thứ đổi.
func assignCrew(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, t *Trip, in AssignInput) error {
	id := t.ID
	if in.Method != "" && in.Method != t.Info.Method {
		if in.Method != "own" && in.Method != "outside" && in.Method != "pickup" {
			return &InputError{"Cách giao không đúng"}
		}
		if _, err := tx.Exec(ctx, `UPDATE deliveries SET method = $2, updated_at = $3 WHERE order_id = $1`, t.OrderID, in.Method, now); err != nil {
			return err
		}
		if _, err := recordChanges(ctx, tx, actor, audit.Trip, id, []change{{"method", MethodLabel(t.Info.Method), MethodLabel(in.Method)}}); err != nil {
			return err
		}
		t.Info.Method = in.Method
	}
	switch t.Info.Method {
	case "outside":
		in.VehicleID, in.DriverID = nil, nil
	case "pickup":
		in.VehicleID, in.DriverID, in.Helpers, in.Carrier, in.CarrierFee = nil, nil, nil, "", nil
	default:
		in.Carrier, in.CarrierFee = "", nil
	}
	// Đang giao: không bỏ trống người được, như lúc bấm Xe đi (giao xong phải biết ai đi).
	if t.Step == "on_road" && (t.Info.Method == "outside" && in.Carrier == "" ||
		t.Info.Method != "outside" && (in.VehicleID == nil || in.DriverID == nil)) {
		return ErrNeedAssign
	}
	vehicle, err := pickVehicle(ctx, tx, in.VehicleID, t.VehicleID, t.Vehicle)
	if err != nil {
		return err
	}
	// Đã gán thì giữ được dù đã ngưng dùng, nhưng chỉ ở đúng vai đó (phụ ngưng dùng không lên tài xế được).
	hadDriver, hadHelpers := map[int64]string{}, map[int64]string{}
	if t.DriverID != nil {
		hadDriver[*t.DriverID] = t.Driver
	}
	for _, h := range t.Helpers {
		hadHelpers[h.ID] = h.Name
	}
	driver, err := pickCourier(ctx, tx, in.DriverID, hadDriver)
	if err != nil {
		return err
	}
	var hs []Ref
	for _, h := range in.Helpers {
		name, err := pickCourier(ctx, tx, &h, hadHelpers)
		if err != nil {
			return err
		}
		hs = append(hs, Ref{h, name})
	}
	slices.SortFunc(hs, func(a, b Ref) int { return strings.Compare(a.Name, b.Name) })
	if _, err := tx.Exec(ctx, `UPDATE delivery_trips SET vehicle_id = $2, driver_id = $3, carrier = $4, carrier_fee = $5 WHERE id = $1`,
		id, in.VehicleID, in.DriverID, in.Carrier, in.CarrierFee); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM trip_helpers WHERE trip_id = $1`, id); err != nil {
		return err
	}
	for _, h := range hs {
		if _, err := tx.Exec(ctx, `INSERT INTO trip_helpers (trip_id, courier_id) VALUES ($1, $2)`, id, h.ID); err != nil {
			return err
		}
	}
	_, err = recordChanges(ctx, tx, actor, audit.Trip, id, []change{
		{"vehicle", t.Vehicle, vehicle}, {"driver", t.Driver, driver}, {"helpers", helperText(t.Helpers), helperText(hs)},
		{"carrier", t.Carrier, in.Carrier}, {"carrier_fee", feeText(t.CarrierFee), feeText(in.CarrierFee)}})
	return err
}

// pickVehicle trả chữ của xe id; xe khác xe đang gán phải còn dùng.
func pickVehicle(ctx context.Context, tx pgx.Tx, id, cur *int64, curLabel string) (string, error) {
	if id == nil {
		return "", nil
	}
	if cur != nil && *cur == *id {
		return curLabel, nil
	}
	var plate, name string
	var active bool
	err := tx.QueryRow(ctx, `SELECT plate, name, active FROM vehicles WHERE id = $1`, *id).Scan(&plate, &name, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", &InputError{"Không có xe này"}
	}
	if err != nil {
		return "", err
	}
	if !active {
		return "", &InputError{"Xe " + plate + " đã ngưng dùng"}
	}
	return vehicleLabel(plate, name), nil
}

// pickCourier trả tên người đi giao id; người chưa có trên chuyến (had) phải còn dùng.
func pickCourier(ctx context.Context, tx pgx.Tx, id *int64, had map[int64]string) (string, error) {
	if id == nil {
		return "", nil
	}
	if name, ok := had[*id]; ok {
		return name, nil
	}
	var name string
	var active bool
	err := tx.QueryRow(ctx, `SELECT name, active FROM employees WHERE id = $1`, *id).Scan(&name, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", &InputError{"Không có người đi giao này"}
	}
	if err != nil {
		return "", err
	}
	if !active {
		return "", &InputError{name + " đã ngưng dùng"}
	}
	return name, nil
}

// SetCarrierFee ghi Xe thu của chuyến Xe ngoài (nil = chưa ghi), ở mọi bước, cả sau Đã giao (tiêu chí 3.2).
func SetCarrierFee(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, fee *int64) error {
	if fee != nil && *fee < 0 {
		return &InputError{"Xe thu không được âm"}
	}
	return editTrip(ctx, c, actor, now, id, func(tx pgx.Tx, t *Trip) error {
		if t.Info.Method != "outside" {
			return &InputError{"Xe thu chỉ có ở chuyến Xe ngoài"}
		}
		if _, err := tx.Exec(ctx, `UPDATE delivery_trips SET carrier_fee = $2 WHERE id = $1`, id, fee); err != nil {
			return err
		}
		_, err := recordChanges(ctx, tx, actor.ID, audit.Trip, id, []change{{"carrier_fee", feeText(t.CarrierFee), feeText(fee)}})
		return err
	})
}

// MarkSigned ghi "Đã nhận liên ký" (liên khách ký mang về), chỉ khi Đã giao; bấm lại không ghi thêm.
func MarkSigned(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64) error {
	return editTrip(ctx, c, actor, now, id, func(tx pgx.Tx, t *Trip) error {
		if t.Step != "delivered" {
			return &InputError{"Chuyến chưa Đã giao, chưa nhận liên ký được"}
		}
		if t.Info.Method == "pickup" {
			return &InputError{"Khách hẹn lấy: không có liên ký"}
		}
		if t.SignedAt != nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE delivery_trips SET signed_at = $2, signed_by = $3 WHERE id = $1`, id, now, actor.ID); err != nil {
			return err
		}
		_, err := recordChanges(ctx, tx, actor.ID, audit.Trip, id, []change{{"signed", "", "Đã nhận liên ký"}})
		return err
	})
}

// CarrierNames là các người chở đã gõ ở chuyến Xe ngoài trước (R6), mới trước, không trùng, tối đa 20.
func CarrierNames(ctx context.Context, c db.Conn) ([]string, error) {
	rows, err := c.Query(ctx, `SELECT carrier FROM delivery_trips WHERE carrier <> '' GROUP BY carrier ORDER BY max(id) DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// TripOf đọc chuyến của hóa đơn orderID (GĐ1 một chuyến); nil nếu đơn không giao.
func TripOf(ctx context.Context, c db.Conn, orderID int64) (*Trip, error) {
	var id int64
	err := c.QueryRow(ctx, `SELECT id FROM delivery_trips WHERE order_id = $1`, orderID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Get(ctx, c, id)
}

// Crew là người của một chuyến đã kiểm, kèm chữ để ghi nhật ký (dùng cho chuyến nhiều phần, specs/005-don-dat).
type Crew struct {
	Vehicle string // chữ xe (biển số, tên); rỗng = không xe
	Driver  string
	Helpers []Ref // xếp theo tên
}

// HelperText là chữ các phụ, cách nhau dấu phẩy.
func (c Crew) HelperText() string { return helperText(c.Helpers) }

// FeeText là chữ tiền Xe thu (rỗng = chưa ghi).
func FeeText(v *int64) string { return feeText(v) }

// CheckCrew kiểm xe, tài xế, phụ của in (đã Clean) còn dùng, trừ người đã gán sẵn: cur* là xe đang gán và chữ của
// nó, had* là tài xế, phụ đang gán (giữ được dù đã ngưng dùng, đúng vai đó). Lỗi là *InputError.
func CheckCrew(ctx context.Context, tx pgx.Tx, in AssignInput, curVehicle *int64, curVehicleLabel string, hadDriver, hadHelpers map[int64]string) (Crew, error) {
	var c Crew
	var err error
	if c.Vehicle, err = pickVehicle(ctx, tx, in.VehicleID, curVehicle, curVehicleLabel); err != nil {
		return c, err
	}
	if c.Driver, err = pickCourier(ctx, tx, in.DriverID, hadDriver); err != nil {
		return c, err
	}
	for _, h := range in.Helpers {
		name, err := pickCourier(ctx, tx, &h, hadHelpers)
		if err != nil {
			return c, err
		}
		c.Helpers = append(c.Helpers, Ref{h, name})
	}
	slices.SortFunc(c.Helpers, func(a, b Ref) int { return strings.Compare(a.Name, b.Name) })
	return c, nil
}
