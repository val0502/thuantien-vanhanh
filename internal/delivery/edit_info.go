package delivery

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
)

// MsgInfoMissing: đơn giao thiếu địa chỉ hoặc số người nhận (cùng câu với ô Giao hàng lúc bán, FR-202).
const MsgInfoMissing = "Đơn giao cần địa chỉ và số điện thoại người nhận"

// EditInput là khung Sửa thông tin giao trên thẻ Chờ giao (specs/004-giao-hang câu chuyện 6, quyết định 20).
// Method: "own", "outside", "pickup" (Khách tự lấy, câu chuyện 9); trống = giữ cách giao.
type EditInput struct {
	Method         string
	Address, Phone string
	Date           time.Time // ngày giao (giờ Việt Nam); bắt buộc
	Note           string
}

func (in *EditInput) clean() error {
	for _, f := range []struct {
		what string
		v    *string
		max  int
	}{{"Địa chỉ giao", &in.Address, 300}, {"Số điện thoại", &in.Phone, 30}, {"Ghi chú giao", &in.Note, 300}} {
		*f.v = strings.TrimSpace(*f.v)
		if n := utf8.RuneCountInString(*f.v); n > f.max {
			return &InputError{f.what + " dài " + strconv.Itoa(n) + " ký tự, tối đa " + strconv.Itoa(f.max)}
		}
	}
	switch in.Method {
	case "", "own", "outside", "pickup":
	default:
		return &InputError{"Cách giao không đúng"}
	}
	if in.Date.IsZero() {
		return &InputError{"Chọn ngày giao"}
	}
	in.Date = dateOnly(in.Date)
	return nil
}

// EditInfo sửa thông tin giao của chuyến id (tiêu chí 6.1–6.4, FR-212): giữ mã đơn, mỗi ô đổi một dòng nhật ký.
// Trước Đã giao: tài khoản bán hàng sửa mọi ô; ngày giao không trước ngày bán. Đã giao: chỉ chủ, chỉ ghi chú
// (quyết định 18). Đổi cách giao (câu chuyện 9 tiêu chí 4–6): Xe nhà ↔ Xe ngoài trước Đã giao, bỏ người không
// hợp, giữ phụ; sang Khách tự lấy chỉ ở Chờ soạn, Đã soạn, bỏ người đi; giao (không phải hẹn lấy) cần địa chỉ, số.
func EditInfo(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, in EditInput) error {
	if err := in.clean(); err != nil {
		return err
	}
	return editTrip(ctx, c, actor, now, id, func(tx pgx.Tx, t *Trip) error {
		old := t.Info
		if in.Method == "" {
			in.Method = old.Method
		}
		if in.Method != "pickup" && (in.Address == "" || in.Phone == "") {
			return &InputError{MsgInfoMissing}
		}
		if t.Step == "delivered" && in.Method != old.Method {
			return &InputError{"Chuyến đã xong: không đổi cách giao"}
		}
		if t.Step == "on_road" && in.Method == "pickup" && old.Method != "pickup" {
			return &InputError{"Xe đã đi: Lùi về Đã soạn rồi đổi"}
		}
		if t.Step == "delivered" {
			if err := auth.Require(actor, auth.PermCancelSale, "sửa thông tin giao của chuyến đã giao"); err != nil {
				return err
			}
			if in.Address != old.Address || in.Phone != old.Phone || !in.Date.Equal(old.Date) {
				return &InputError{"Chuyến đã giao xong: chỉ sửa ghi chú giao"}
			}
		}
		var sold time.Time
		if err := tx.QueryRow(ctx, `SELECT created_at FROM sale_orders WHERE id = $1`, t.OrderID).Scan(&sold); err != nil {
			return err
		}
		if in.Date.Before(dateOnly(sold)) {
			return &InputError{"Ngày giao không được trước ngày bán"}
		}
		changed, err := recordChanges(ctx, tx, actor.ID, audit.Trip, id, []change{
			{"address", old.Address, in.Address}, {"phone", old.Phone, in.Phone},
			{"ship_date", old.Date.Format("02/01/2006"), in.Date.Format("02/01/2006")}, {"note", old.Note, in.Note}})
		if err != nil {
			return err
		}
		if changed {
			if _, err := tx.Exec(ctx, `UPDATE deliveries SET address = $2, phone = $3, ship_date = $4, note = $5,
				updated_at = $6 WHERE order_id = $1`, t.OrderID, in.Address, in.Phone, in.Date.Format("2006-01-02"), in.Note, now); err != nil {
				return err
			}
			// Sổ địa chỉ giao (specs/008-so-dia-chi-giao câu chuyện 3 tiêu chí 2): chỉ khi địa chỉ, số đổi; lần dùng là
			// ngày bán của đơn, để sửa đơn cũ không thành "dùng gần nhất" (FR-804).
			if in.Method != "pickup" && (in.Address != old.Address || in.Phone != old.Phone) {
				var cust *int64
				if err := tx.QueryRow(ctx, `SELECT customer_id FROM sale_orders WHERE id = $1`, t.OrderID).Scan(&cust); err != nil {
					return err
				}
				if cust != nil {
					if err := Remember(ctx, tx, actor.ID, *cust, in.Address, in.Phone, sold, t.OrderCode); err != nil {
						return err
					}
				}
			}
		}
		if in.Method == old.Method {
			return nil
		}
		crew := AssignInput{Method: in.Method, VehicleID: t.VehicleID, DriverID: t.DriverID, Carrier: t.Carrier, CarrierFee: t.CarrierFee}
		for _, h := range t.Helpers {
			crew.Helpers = append(crew.Helpers, h.ID)
		}
		return assignCrew(ctx, tx, actor.ID, now, t, crew)
	})
}
