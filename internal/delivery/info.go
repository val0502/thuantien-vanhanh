package delivery

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// Info là thông tin giao của một đơn (data-model.md deliveries). Method: "own" (Xe nhà) hoặc "outside" (Xe ngoài).
type Info struct {
	Method   string
	Address  string
	Receiver string
	Phone    string
	Date     time.Time // ngày giao, 0 giờ giờ Việt Nam
	Note     string
}

// MethodLabel là chữ hiển thị của cách giao.
func MethodLabel(m string) string {
	switch m {
	case "own":
		return "Xe nhà"
	case "outside":
		return "Xe ngoài"
	}
	return "Khách lấy"
}

// Label là chữ hiển thị của cách giao của đơn.
func (i *Info) Label() string { return MethodLabel(i.Method) }

var vnZone = time.FixedZone("ICT", 7*3600)

func dateOnly(t time.Time) time.Time {
	t = t.In(vnZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, vnZone)
}

// CreateForOrder ghi thông tin giao của hóa đơn orderID và một chuyến Chờ soạn (tiêu chí 1.6), trong giao dịch
// thanh toán tx. carrier, fee: người chở, Xe thu của chuyến Xe ngoài (nhập lúc bán, có thể trống).
//
// crew là người chọn lúc bán (câu chuyện 7 tiêu chí 5): ghi vào chuyến như Gán người, nhật ký chuyến ghi người
// gán lúc lập; xe, người đã thôi dùng thì *InputError. Chuyến hẹn lấy (method pickup) không có người đi.
func CreateForOrder(ctx context.Context, tx pgx.Tx, actor int64, now time.Time, orderID int64, in Info, crew AssignInput) error {
	if _, err := tx.Exec(ctx, `INSERT INTO deliveries (order_id, method, address, receiver, phone, ship_date, note)
		VALUES ($1, $2, $3, $4, $5, $6::date, $7)`, orderID, in.Method, strings.TrimSpace(in.Address), strings.TrimSpace(in.Receiver),
		strings.TrimSpace(in.Phone), dateOnly(in.Date).Format(time.DateOnly), strings.TrimSpace(in.Note)); err != nil {
		return err
	}
	if in.Method != "pickup" { // sổ địa chỉ giao (specs/008-so-dia-chi-giao FR-803)
		var cust *int64
		var code string
		var sold time.Time
		if err := tx.QueryRow(ctx, `SELECT customer_id, code, created_at FROM sale_orders WHERE id = $1`, orderID).Scan(&cust, &code, &sold); err != nil {
			return err
		}
		if cust != nil {
			if err := Remember(ctx, tx, actor, *cust, in.Address, in.Phone, sold, code); err != nil {
				return err
			}
		}
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO delivery_trips (order_id) VALUES ($1) RETURNING id`, orderID).Scan(&id); err != nil {
		return err
	}
	if in.Method == "pickup" || crew.VehicleID == nil && crew.DriverID == nil && len(crew.Helpers) == 0 && crew.Carrier == "" && crew.CarrierFee == nil {
		return nil
	}
	if err := crew.Clean(); err != nil {
		return err
	}
	t, err := Get(ctx, tx, id)
	if err != nil {
		return err
	}
	crew.Method = ""
	return assignCrew(ctx, tx, actor, now, t, crew)
}

// InfoFor đọc thông tin giao của hóa đơn orderID; nil nếu đơn không có giao (Khách lấy).
func InfoFor(ctx context.Context, c db.Conn, orderID int64) (*Info, error) {
	var i Info
	err := c.QueryRow(ctx, `SELECT method, address, receiver, phone, ship_date, note FROM deliveries WHERE order_id = $1`, orderID).
		Scan(&i.Method, &i.Address, &i.Receiver, &i.Phone, &i.Date, &i.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	i.Date = time.Date(i.Date.Year(), i.Date.Month(), i.Date.Day(), 0, 0, 0, 0, vnZone)
	return &i, nil
}
