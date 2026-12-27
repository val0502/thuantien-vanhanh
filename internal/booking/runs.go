package booking

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/delivery"
	"thuantien/internal/inventory"
	"thuantien/internal/sales"
)

// Chuyến xe nhiều phần (specs/005-don-dat câu chuyện 3, research R5) [BH-06, GH-02, GH-03]. Khóa: chuyến trước, rồi
// các đơn đặt theo id tăng dần, để hai việc cùng lúc không khóa chéo nhau.

// ErrNeedCrew: Xe đi mà chuyến chưa có xe và tài xế (Xe nhà) hoặc người chở (Xe ngoài), tiêu chí 3.8.
var ErrNeedCrew = errors.New("Chuyến chưa đủ người: Xe nhà cần xe và tài xế, Xe ngoài cần người chở")

// PartRef là một thẻ người dùng chọn, với version người đó thấy (FR-314).
type PartRef struct {
	ID      int64
	Version int
}

// Run là một chuyến xe (data-model.md runs).
type Run struct {
	ID         int64
	No         int
	Color      int    // 1..5
	Method     string // own, outside
	Step       string // prep, road, done
	VehicleID  *int64
	Vehicle    string // chữ xe
	DriverID   *int64
	Driver     string
	Helpers    []int64
	Carrier    string
	CarrierFee *int64
	Version    int
	Parts      []int64 // các phần trên chuyến, theo thứ tự lên xe
}

// GetRun đọc chuyến id.
func GetRun(ctx context.Context, c db.Conn, id int64) (*Run, error) {
	r := &Run{ID: id}
	err := c.QueryRow(ctx, `SELECT r.no, r.color, r.method, r.step, r.vehicle_id, COALESCE(btrim(v.plate || ' ' || v.name), ''),
			r.driver_id, COALESCE(d.name, ''), r.carrier, r.carrier_fee, r.version
		FROM runs r LEFT JOIN vehicles v ON v.id = r.vehicle_id LEFT JOIN employees d ON d.id = r.driver_id
		WHERE r.id = $1`, id).Scan(&r.No, &r.Color, &r.Method, &r.Step, &r.VehicleID, &r.Vehicle, &r.DriverID, &r.Driver,
		&r.Carrier, &r.CarrierFee, &r.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if r.Helpers, err = ids(ctx, c, `SELECT courier_id FROM run_helpers WHERE run_id = $1 ORDER BY courier_id`, id); err != nil {
		return nil, err
	}
	r.Parts, err = ids(ctx, c, `SELECT id FROM parts WHERE run_id = $1 AND col <> 'gone' ORDER BY created_at, id`, id)
	return r, err
}

func ids(ctx context.Context, c db.Conn, sql string, args ...any) ([]int64, error) {
	rows, err := c.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// lockRun khóa chuyến id; version < 0 thì không kiểm version. Chuyến phải còn ở Soạn hàng nếu prepOnly.
func lockRun(ctx context.Context, tx pgx.Tx, id int64, version int, prepOnly bool) (*Run, error) {
	var v int
	var step string
	err := tx.QueryRow(ctx, `SELECT version, step FROM runs WHERE id = $1 FOR UPDATE`, id).Scan(&v, &step)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if version >= 0 && v != version {
		return nil, ErrStale
	}
	if prepOnly && step != "prep" {
		return nil, inputErr("Chuyến đã đi, không xếp lại được")
	}
	return GetRun(ctx, tx, id)
}

// lockStock khóa trước tồn kho mọi hàng của các đơn đặt có phần partIDs, theo mã hàng tăng dần (specs/006-nhap-hang
// plan "Thứ tự khóa"). Gọi trước vòng lặp ra hoặc hủy nhiều hóa đơn phần trong một giao dịch: mỗi hóa đơn tự khóa
// hàng của nó, nên không khóa trước thì thứ tự khóa qua cả vòng lặp không tăng dần và có thể khóa chéo.
func lockStock(ctx context.Context, tx pgx.Tx, partIDs []int64) error {
	products, err := ids(ctx, tx, `SELECT DISTINCT l.product_id FROM booking_lines l
		WHERE l.booking_id IN (SELECT booking_id FROM parts WHERE id = ANY($1))`, partIDs)
	if err != nil {
		return err
	}
	return inventory.Lock(ctx, tx, products)
}

// lockBookings khóa các đơn đặt của các phần partIDs theo id tăng dần, kiểm còn mở, rồi tăng version; trả đơn đặt
// theo id.
func lockBookings(ctx context.Context, tx pgx.Tx, partIDs []int64) (map[int64]*Booking, error) {
	rows, err := tx.Query(ctx, `SELECT `+bookingCols+` FROM bookings
		WHERE id IN (SELECT booking_id FROM parts WHERE id = ANY($1)) ORDER BY id FOR UPDATE`, partIDs)
	if err != nil {
		return nil, err
	}
	out := map[int64]*Booking{}
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out[b.ID] = b
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, b := range out {
		if b.Status != "open" {
			return nil, &InputError{MsgClosed}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE bookings SET version = version + 1 WHERE id IN (SELECT booking_id FROM parts WHERE id = ANY($1))`, partIDs)
	return out, err
}

// canBoard kiểm phần p của đơn đặt b lên xe được: ở Soạn hàng, chưa trên chuyến, không hẹn lấy (tiêu chí 3.12).
func canBoard(p *Part, b *Booking) error {
	if b.Method == "pickup" {
		return inputErr("Thẻ hẹn lấy không lên xe được")
	}
	if p.Col != ColPrep {
		return inputErr("Chỉ thẻ ở Soạn hàng mới lên xe được")
	}
	if p.RunID != nil {
		return inputErr("Thẻ đã ở trên chuyến khác")
	}
	return nil
}

// NewRun lập chuyến mới chở các thẻ parts (tiêu chí 3.1, 3.11). Cách giao của chuyến lấy theo đơn của thẻ đầu.
func NewRun(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, parts []PartRef) (*Run, error) {
	if err := auth.Require(actor, auth.PermSell, "xếp chuyến"); err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return nil, inputErr("Chọn ít nhất một thẻ")
	}
	var id int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var method string
		if err := tx.QueryRow(ctx, `SELECT b.ship_method FROM parts p JOIN bookings b ON b.id = p.booking_id WHERE p.id = $1`,
			parts[0].ID).Scan(&method); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if method == "pickup" {
			return inputErr("Thẻ hẹn lấy không lên xe được")
		}
		var err error
		if id, err = newRun(ctx, tx, actor.ID, now, method, delivery.AssignInput{}); err != nil {
			return err
		}
		return board(ctx, tx, actor.ID, id, parts)
	})
	if err != nil {
		return nil, err
	}
	return GetRun(ctx, c, id)
}

// AddToRun thêm các thẻ parts vào chuyến runID đang chờ (tiêu chí 3.1, 3.2).
func AddToRun(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, runID int64, version int, parts []PartRef) error {
	if err := auth.Require(actor, auth.PermSell, "xếp chuyến"); err != nil {
		return err
	}
	if len(parts) == 0 {
		return inputErr("Chọn ít nhất một thẻ")
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if _, err := lockRun(ctx, tx, runID, version, true); err != nil {
			return err
		}
		return board(ctx, tx, actor.ID, runID, parts)
	})
}

// board đưa các thẻ parts (cả thẻ) lên chuyến runID đã khóa; thẻ cùng đơn trên chuyến thì gom.
func board(ctx context.Context, tx pgx.Tx, actor, runID int64, parts []PartRef) error {
	pids := make([]int64, len(parts))
	for i, r := range parts {
		pids[i] = r.ID
	}
	bs, err := lockBookings(ctx, tx, pids)
	if err != nil {
		return err
	}
	for _, r := range parts {
		if err := CheckPart(ctx, tx, r.ID, r.Version); err != nil {
			return err
		}
		p, err := GetPart(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		if err := canBoard(p, bs[p.BookingID]); err != nil {
			return err
		}
		if err := putOnRun(ctx, tx, actor, p.ID, runID); err != nil {
			return err
		}
	}
	return touchRun(ctx, tx, runID)
}

// putOnRun đặt phần id lên chuyến runID, ghi nhật ký, gom với phần cùng đơn trên chuyến đó.
func putOnRun(ctx context.Context, tx pgx.Tx, actor, id, runID int64) error {
	if _, err := tx.Exec(ctx, `UPDATE parts SET run_id = $2, version = version + 1 WHERE id = $1`, id, runID); err != nil {
		return err
	}
	if err := partAudit(ctx, tx, actor, id, "run", "", fmt.Sprintf("chuyến #%d", runID)); err != nil {
		return err
	}
	_, err := merge(ctx, tx, actor, id)
	return err
}

func touchRun(ctx context.Context, tx pgx.Tx, runID int64) error {
	_, err := tx.Exec(ctx, `UPDATE runs SET version = version + 1 WHERE id = $1`, runID)
	return err
}

// SplitToRun đưa số q (nil = cả thẻ) của thẻ partID ở Soạn hàng lên chuyến runID (0 = chuyến mới), tiêu chí 3.5:
// phần chọn lên xe giữ dấu soạn xong như thẻ gốc; phần còn lại ở Soạn hàng. Trả phần trên chuyến (sau khi gom).
func SplitToRun(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int, runID int64, q map[int64]*big.Rat) (*Part, error) {
	if err := auth.Require(actor, auth.PermSell, "xếp chuyến"); err != nil {
		return nil, err
	}
	var dest int64
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if runID != 0 {
			if _, err := lockRun(ctx, tx, runID, -1, true); err != nil {
				return err
			}
		}
		bs, err := lockBookings(ctx, tx, []int64{partID})
		if err != nil {
			return err
		}
		if err := CheckPart(ctx, tx, partID, version); err != nil {
			return err
		}
		p, err := GetPart(ctx, tx, partID)
		if err != nil {
			return err
		}
		b := bs[p.BookingID]
		if err := canBoard(p, b); err != nil {
			return err
		}
		whole, err := checkPick(p, q)
		if err != nil {
			return err
		}
		if runID == 0 {
			if runID, err = newRun(ctx, tx, actor.ID, now, b.Method, delivery.AssignInput{}); err != nil {
				return err
			}
		}
		dest = p.ID
		if !whole {
			if dest, err = splitPart(ctx, tx, now, p, ColPrep, q); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE parts d SET ready_at = s.ready_at, ready_by = s.ready_by FROM parts s
				WHERE d.id = $1 AND s.id = $2`, dest, p.ID); err != nil {
				return err
			}
		}
		if err := putOnRun(ctx, tx, actor.ID, dest, runID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT id FROM parts WHERE run_id = $1 AND booking_id = $2 AND col = 'prep'), $3)`,
			runID, p.BookingID, dest).Scan(&dest); err != nil {
			return err
		}
		return touchRun(ctx, tx, runID)
	})
	if err != nil {
		return nil, err
	}
	return GetPart(ctx, c, dest)
}

// Unrun rút thẻ partID khỏi chuyến chưa đi (tiêu chí 3.6): về Soạn hàng, gom với phần cùng đơn ở đó; chuyến rỗng
// thì xóa.
func Unrun(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, partID int64, version int) error {
	if err := auth.Require(actor, auth.PermSell, "rút khỏi xe"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		var runID *int64
		if err := tx.QueryRow(ctx, `SELECT run_id FROM parts WHERE id = $1`, partID).Scan(&runID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if runID == nil {
			return inputErr("Thẻ không ở trên chuyến nào")
		}
		if _, err := lockRun(ctx, tx, *runID, -1, true); err != nil {
			return err
		}
		if _, err := lockBookings(ctx, tx, []int64{partID}); err != nil {
			return err
		}
		if err := CheckPart(ctx, tx, partID, version); err != nil {
			return err
		}
		if err := offRun(ctx, tx, actor.ID, partID, *runID); err != nil {
			return err
		}
		return dropIfEmpty(ctx, tx, actor.ID, *runID)
	})
}

// offRun đưa phần id khỏi chuyến runID về Soạn hàng, ghi nhật ký, gom.
func offRun(ctx context.Context, tx pgx.Tx, actor, id, runID int64) error {
	if _, err := tx.Exec(ctx, `UPDATE parts SET run_id = NULL, version = version + 1 WHERE id = $1`, id); err != nil {
		return err
	}
	if err := partAudit(ctx, tx, actor, id, "run", fmt.Sprintf("chuyến #%d", runID), "rút khỏi xe"); err != nil {
		return err
	}
	if _, err := merge(ctx, tx, actor, id); err != nil {
		return err
	}
	return touchRun(ctx, tx, runID)
}

// dropIfEmpty xóa chuyến runID chưa đi khi không còn thẻ nào (biên của câu chuyện 3).
func dropIfEmpty(ctx context.Context, tx pgx.Tx, actor, runID int64) error {
	var left int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM parts WHERE run_id = $1`, runID).Scan(&left); err != nil {
		return err
	}
	if left > 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM run_helpers WHERE run_id = $1`, runID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM runs WHERE id = $1 AND step = 'prep'`, runID); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: audit.Delete, EntityType: audit.Run, EntityID: runID,
		Old: audit.Text("chuyến rỗng")})
}

// BreakRun bỏ xếp chuyến chưa đi (tiêu chí 3.10): mọi thẻ về Soạn hàng (gom theo đơn), chuyến bị xóa.
func BreakRun(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, runID int64, version int) error {
	if err := auth.Require(actor, auth.PermSell, "bỏ xếp chuyến"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := lockRun(ctx, tx, runID, version, true)
		if err != nil {
			return err
		}
		if _, err := lockBookings(ctx, tx, r.Parts); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Run, EntityID: runID,
			Field: "break", New: audit.Text(fmt.Sprintf("bỏ xếp %d thẻ", len(r.Parts)))}); err != nil {
			return err
		}
		for _, id := range r.Parts {
			if err := offRun(ctx, tx, actor.ID, id, runID); err != nil {
				return err
			}
		}
		return dropIfEmpty(ctx, tx, actor.ID, runID)
	})
}

// SetCrew lưu người đi giao của chuyến (tiêu chí 3.7, như Gán người của 004): Xe nhà xe, tài xế, phụ; Xe ngoài người
// chở, Xe thu, phụ. Mỗi thứ đổi một dòng nhật ký. Chuyến đang giao không bỏ trống người được.
func SetCrew(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, runID int64, version int, in delivery.AssignInput) error {
	if err := auth.Require(actor, auth.PermSell, "gán người đi giao"); err != nil {
		return err
	}
	if err := in.Clean(); err != nil {
		var ie *delivery.InputError
		if errors.As(err, &ie) {
			return &InputError{ie.Msg}
		}
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := lockRun(ctx, tx, runID, version, false)
		if err != nil {
			return err
		}
		if r.Step != "prep" && r.Step != "road" {
			return inputErr("Chuyến đã giao xong, không đổi người được")
		}
		method := r.Method
		if in.Method != "" {
			if in.Method != "own" && in.Method != "outside" {
				return inputErr("Cách giao của chuyến không đúng")
			}
			method = in.Method
		}
		if method == "own" {
			in.Carrier, in.CarrierFee = "", nil
		} else {
			in.VehicleID, in.DriverID = nil, nil
		}
		if r.Step == "road" && !crewOK(method, in.VehicleID, in.DriverID, in.Carrier) {
			return ErrNeedCrew
		}
		had, err := names(ctx, tx, `SELECT c.id, c.name FROM run_helpers h JOIN employees c ON c.id = h.courier_id WHERE h.run_id = $1`, runID)
		if err != nil {
			return err
		}
		hadDriver := map[int64]string{}
		if r.DriverID != nil {
			hadDriver[*r.DriverID] = r.Driver
		}
		crew, err := delivery.CheckCrew(ctx, tx, in, r.VehicleID, r.Vehicle, hadDriver, had)
		var ie *delivery.InputError
		if errors.As(err, &ie) {
			return &InputError{ie.Msg}
		}
		if err != nil {
			return err
		}
		oldHelpers := make([]string, 0, len(had))
		for _, n := range had {
			oldHelpers = append(oldHelpers, n)
		}
		slices.Sort(oldHelpers)
		if _, err := tx.Exec(ctx, `UPDATE runs SET method = $2, vehicle_id = $3, driver_id = $4, carrier = $5, carrier_fee = $6,
			version = version + 1 WHERE id = $1`, runID, method, in.VehicleID, in.DriverID, in.Carrier, in.CarrierFee); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM run_helpers WHERE run_id = $1`, runID); err != nil {
			return err
		}
		for _, h := range crew.Helpers {
			if _, err := tx.Exec(ctx, `INSERT INTO run_helpers (run_id, courier_id) VALUES ($1, $2)`, runID, h.ID); err != nil {
				return err
			}
		}
		for _, ch := range [][3]string{{"method", delivery.MethodLabel(r.Method), delivery.MethodLabel(method)},
			{"vehicle", r.Vehicle, crew.Vehicle}, {"driver", r.Driver, crew.Driver},
			{"helpers", strings.Join(oldHelpers, ", "), crew.HelperText()},
			{"carrier", r.Carrier, in.Carrier}, {"carrier_fee", delivery.FeeText(r.CarrierFee), delivery.FeeText(in.CarrierFee)}} {
			if ch[1] == ch[2] {
				continue
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Run, EntityID: runID,
				Field: ch[0], Old: audit.Text(ch[1]), New: audit.Text(ch[2])}); err != nil {
				return err
			}
		}
		return nil
	})
}

func crewOK(method string, vehicle, driver *int64, carrier string) bool {
	if method == "outside" {
		return carrier != ""
	}
	return vehicle != nil && driver != nil
}

func names(ctx context.Context, c db.Conn, sql string, args ...any) (map[int64]string, error) {
	rows, err := c.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var n string
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// Go cho chuyến runID đi (tiêu chí 3.4, 3.8, 3.9): mọi thẻ đã soạn xong và chuyến đủ người; mỗi thẻ ra một hóa đơn
// phần và sang Đang giao, cả chuyến cùng lúc (một lỗi thì không thẻ nào đi, FR-308).
func Go(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, runID int64, version int) error {
	if err := auth.Require(actor, auth.PermSell, "cho xe đi"); err != nil {
		return err
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		r, err := lockRun(ctx, tx, runID, version, false)
		if err != nil {
			return err
		}
		if r.Step != "prep" {
			return inputErr("Chuyến đã đi")
		}
		if len(r.Parts) == 0 {
			return inputErr("Chuyến chưa có thẻ nào")
		}
		var notReady int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM parts WHERE run_id = $1 AND col = 'prep' AND ready_at IS NULL`, runID).Scan(&notReady); err != nil {
			return err
		}
		if notReady > 0 {
			return inputErr("Xe đi: còn %d thẻ chưa soạn xong", notReady)
		}
		if !crewOK(r.Method, r.VehicleID, r.DriverID, r.Carrier) {
			return ErrNeedCrew
		}
		if _, err := lockBookings(ctx, tx, r.Parts); err != nil {
			return err
		}
		if err := lockStock(ctx, tx, r.Parts); err != nil {
			return err
		}
		for _, id := range r.Parts {
			p, err := GetPart(ctx, tx, id)
			if err != nil {
				return err
			}
			order, err := ids(ctx, tx, `SELECT id FROM booking_lines WHERE booking_id = $1 ORDER BY position`, p.BookingID)
			if err != nil {
				return err
			}
			var lines []sales.PartLine
			for _, l := range order {
				if q, ok := p.Qty[l]; ok {
					lines = append(lines, sales.PartLine{BookingLineID: l, Qty: q})
				}
			}
			o, err := sales.CreatePart(ctx, tx, actor, now, p.BookingID, lines)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE parts SET col = 'road', sale_order_id = $2, version = version + 1 WHERE id = $1`, id, o.ID); err != nil {
				return err
			}
			if err := partAudit(ctx, tx, actor.ID, id, "col", ColPrep, ColRoad+" "+o.Code); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE runs SET step = 'road', departed_at = $2, departed_by = $3, version = version + 1
			WHERE id = $1`, runID, now, actor.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Run, EntityID: runID,
			Field: "step", Old: audit.Text("prep"), New: audit.Text("road")})
	})
}
