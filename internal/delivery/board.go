package delivery

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/db"
)

// Trang Chờ giao: bảng 4 cột (specs/004-giao-hang câu chuyện 2; tiêu chí 2.1, 2.2, 2.8, 2.9; R3, R8) [GH-02].

// Card là một thẻ trên bảng.
type Card struct {
	TripID, OrderID int64
	OrderCode       string
	Step            string
	Method          string
	Date            time.Time
	ShowDate        bool // ngày giao khác hôm nay
	Late            bool // qua ngày giao mà chưa giao
	Address         string
	Receiver        string
	Phone           string
	Customer        string // mã và tên, hoặc "Khách lẻ"
	Goods           []string
	More            int // số dòng hàng chưa hiện
	Vehicle         string
	Driver          string
	Helpers         string
	Carrier         string
	PhuXe           int64 // thu khác tên "Phụ xe" của đơn (thu khách)
	Debt            int64
	Arrived         bool
	HasReturn       bool     // đơn có phiếu đổi trả (hàng phải giao khác hàng trên hóa đơn)
	NeedFee         bool     // Xe ngoài đã giao chưa ghi Xe thu
	NotSigned       bool     // đã giao, chưa nhận liên ký
	SameCar         []string // mã đơn của chuyến Đang giao khác cùng xe
}

// Column là một cột của bảng.
type Column struct {
	Step  string
	Label string
	Cards []Card
}

// Board là bảng Chờ giao.
type Board struct {
	Cols []Column
}

// BoardGoods là số dòng hàng hiện trên thẻ.
const BoardGoods = 3

// GetBoard dựng bảng lúc now: Chờ soạn, Đã soạn, Đang giao, Đã giao hôm nay (theo giờ Việt Nam); đơn hủy không
// hiện. Trong cột: ngày giao sớm trước, cùng ngày thì đơn lập trước.
func GetBoard(ctx context.Context, c db.Conn, now time.Time) (*Board, error) {
	today := dateOnly(now)
	rows, err := c.Query(ctx, `SELECT t.id, t.order_id, o.code, t.step, g.method, g.ship_date, g.address, g.receiver, g.phone,
		COALESCE(o.customer_code || ' ' || o.customer_name, ''), COALESCE(v.plate || ' ' || v.name, ''), COALESCE(d.name, ''),
		COALESCE((SELECT string_agg(c.name, ', ' ORDER BY c.name) FROM trip_helpers h JOIN couriers c ON c.id = h.courier_id WHERE h.trip_id = t.id), ''),
		t.carrier, t.carrier_fee IS NULL, t.signed_at IS NULL, t.arrived_at IS NOT NULL, t.vehicle_id,
		COALESCE((SELECT sum(amount) FROM sale_charges ch WHERE ch.order_id = o.id AND lower(ch.name) LIKE 'phụ xe%'), 0)::bigint,
		b.debt, EXISTS (SELECT 1 FROM sale_returns r WHERE r.order_id = o.id)
		FROM delivery_trips t JOIN sale_orders o ON o.id = t.order_id JOIN deliveries g ON g.order_id = t.order_id
		JOIN sale_order_balances b ON b.order_id = o.id
		LEFT JOIN vehicles v ON v.id = t.vehicle_id LEFT JOIN couriers d ON d.id = t.driver_id
		WHERE o.status <> 'cancelled' AND (t.step <> 'delivered' OR t.delivered_at >= $1 AND t.delivered_at < $2)
		ORDER BY g.ship_date, o.created_at, o.id`, today, today.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	type row struct {
		Card
		feeNull, signNull bool
		vehicle           *int64
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.TripID, &x.OrderID, &x.OrderCode, &x.Step, &x.Method, &x.Date, &x.Address, &x.Receiver, &x.Phone,
			&x.Customer, &x.Vehicle, &x.Driver, &x.Helpers, &x.Carrier, &x.feeNull, &x.signNull, &x.Arrived, &x.vehicle,
			&x.PhuXe, &x.Debt, &x.HasReturn)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	b := &Board{}
	idx := map[string]int{}
	for i, s := range []string{"waiting", "prepared", "on_road", "delivered"} {
		label := StepLabel(s)
		if s == "delivered" {
			label = "Đã giao hôm nay"
		}
		b.Cols = append(b.Cols, Column{Step: s, Label: label})
		idx[s] = i
	}
	byCar := map[int64][]string{}
	for _, x := range list {
		if x.Step == "on_road" && x.vehicle != nil {
			byCar[*x.vehicle] = append(byCar[*x.vehicle], x.OrderCode)
		}
	}
	for _, x := range list {
		cd := x.Card
		cd.Date = time.Date(cd.Date.Year(), cd.Date.Month(), cd.Date.Day(), 0, 0, 0, 0, vnZone)
		cd.ShowDate = !cd.Date.Equal(today)
		cd.Late = cd.Date.Before(today) && cd.Step != "delivered"
		cd.Vehicle = strings.TrimSpace(cd.Vehicle)
		if cd.Customer == "" {
			cd.Customer = "Khách lẻ"
		}
		cd.NeedFee = cd.Method == "outside" && cd.Step == "delivered" && x.feeNull
		cd.NotSigned = cd.Step == "delivered" && x.signNull
		if cd.Step == "on_road" && x.vehicle != nil {
			for _, code := range byCar[*x.vehicle] {
				if code != cd.OrderCode {
					cd.SameCar = append(cd.SameCar, code)
				}
			}
		}
		if cd.Goods, cd.More, err = goods(ctx, c, cd.OrderID); err != nil {
			return nil, err
		}
		col := &b.Cols[idx[cd.Step]]
		col.Cards = append(col.Cards, cd)
	}
	return b, nil
}

// goods là tóm tắt hàng của đơn: BoardGoods dòng đầu ("Tôn 4 dem 5 · 12 m") và số dòng còn lại.
func goods(ctx context.Context, c db.Conn, orderID int64) ([]string, int, error) {
	rows, err := c.Query(ctx, `SELECT product_name || ' · ' || replace(trim_scale(qty)::text, '.', ',') || ' ' || unit_name
		FROM sale_lines WHERE order_id = $1 AND return_id IS NULL ORDER BY position`, orderID)
	if err != nil {
		return nil, 0, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(all) <= BoardGoods {
		return all, 0, err
	}
	return all[:BoardGoods], len(all) - BoardGoods, nil
}

// Version là phiên bản bảng (R3): đổi khi chuyến, thông tin giao, đơn (hủy), phiếu thu, phiếu đổi trả đổi.
func Version(ctx context.Context, c db.Conn) (string, error) {
	var trips, n, rc, rt int64
	var gd, cancel *time.Time
	err := c.QueryRow(ctx, `SELECT COALESCE((SELECT extract(epoch FROM max(updated_at)) * 1000000 FROM delivery_trips), 0)::bigint,
		(SELECT count(*) FROM delivery_trips), (SELECT max(updated_at) FROM deliveries),
		(SELECT max(cancelled_at) FROM sale_orders), COALESCE((SELECT max(id) FROM receipts), 0),
		COALESCE((SELECT max(id) FROM sale_returns), 0)`).Scan(&trips, &n, &gd, &cancel, &rc, &rt)
	if err != nil {
		return "", err
	}
	us := func(t *time.Time) int64 {
		if t == nil {
			return 0
		}
		return t.UnixMicro()
	}
	return fmt.Sprintf("%d.%d.%d.%d.%d.%d", trips, n, us(gd), us(cancel), rc, rt), nil
}
