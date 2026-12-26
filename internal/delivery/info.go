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

// Address là một địa chỉ giao cũ của khách (tiêu chí 1.3). FromCustomer: địa chỉ trong danh bạ, chưa giao lần nào.
type Address struct {
	Address      string
	Receiver     string
	Phone        string
	OrderCode    string
	At           time.Time
	FromCustomer bool
}

// MaxAddresses là số địa chỉ gợi ý tối đa.
const MaxAddresses = 8

func addrKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// PastAddresses là các địa chỉ giao trước của khách custID (đơn chưa hủy), mới trước, không trùng (bỏ khoảng
// trắng thừa, không phân biệt hoa thường), rồi địa chỉ danh bạ nếu chưa có; tối đa MaxAddresses (FR-204, R5).
func PastAddresses(ctx context.Context, c db.Conn, custID int64) ([]Address, error) {
	// Từ 0.6.0 đơn giao là đơn đặt (specs/005-don-dat): lấy cả địa chỉ của đơn đặt (trừ Khách không lấy, hẹn lấy).
	rows, err := c.Query(ctx, `SELECT address, receiver, phone, code, at FROM (
			SELECT g.address, g.receiver, g.phone, o.code, o.created_at AS at, o.id
			FROM deliveries g JOIN sale_orders o ON o.id = g.order_id
			WHERE o.customer_id = $1 AND o.status = 'completed' AND btrim(g.address) <> ''
			UNION ALL
			SELECT b.ship_address, '', b.ship_phone, b.code, b.created_at, b.id FROM bookings b
			WHERE b.customer_id = $1 AND b.status <> 'no_take' AND btrim(b.ship_address) <> '') x
		ORDER BY at DESC, id DESC LIMIT 200`, custID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Address, error) {
		var a Address
		return a, r.Scan(&a.Address, &a.Receiver, &a.Phone, &a.OrderCode, &a.At)
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Address
	for _, a := range list {
		if k := addrKey(a.Address); !seen[k] && len(out) < MaxAddresses {
			seen[k] = true
			out = append(out, a)
		}
	}
	var own Address
	err = c.QueryRow(ctx, `SELECT address, name, phone FROM customers WHERE id = $1`, custID).Scan(&own.Address, &own.Receiver, &own.Phone)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if k := addrKey(own.Address); k != "" && !seen[k] && len(out) < MaxAddresses {
		own.FromCustomer = true
		out = append(out, own)
	}
	return out, nil
}
