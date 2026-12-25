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
type EditInput struct {
	Address, Receiver, Phone string
	Date                     time.Time // ngày giao (giờ Việt Nam); bắt buộc
	Note                     string
}

func (in *EditInput) clean() error {
	for _, f := range []struct {
		what string
		v    *string
		max  int
	}{{"Địa chỉ giao", &in.Address, 300}, {"Người nhận", &in.Receiver, 120}, {"Số điện thoại", &in.Phone, 30}, {"Ghi chú giao", &in.Note, 300}} {
		*f.v = strings.TrimSpace(*f.v)
		if n := utf8.RuneCountInString(*f.v); n > f.max {
			return &InputError{f.what + " dài " + strconv.Itoa(n) + " ký tự, tối đa " + strconv.Itoa(f.max)}
		}
	}
	if in.Address == "" || in.Phone == "" {
		return &InputError{MsgInfoMissing}
	}
	if in.Date.IsZero() {
		return &InputError{"Chọn ngày giao"}
	}
	in.Date = dateOnly(in.Date)
	return nil
}

// EditInfo sửa thông tin giao của chuyến id (tiêu chí 6.1–6.4, FR-212): giữ mã đơn, mỗi ô đổi một dòng nhật ký.
// Trước Đã giao: tài khoản bán hàng sửa mọi ô; ngày giao không trước ngày bán. Đã giao: chỉ chủ, chỉ ghi chú
// (quyết định 18).
func EditInfo(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, id int64, in EditInput) error {
	if err := in.clean(); err != nil {
		return err
	}
	return editTrip(ctx, c, actor, now, id, func(tx pgx.Tx, t *Trip) error {
		old := t.Info
		if t.Step == "delivered" {
			if err := auth.Require(actor, auth.PermManageDeliverySetup, "sửa thông tin giao của chuyến đã giao"); err != nil {
				return err
			}
			if in.Address != old.Address || in.Receiver != old.Receiver || in.Phone != old.Phone || !in.Date.Equal(old.Date) {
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
			{"address", old.Address, in.Address}, {"receiver", old.Receiver, in.Receiver}, {"phone", old.Phone, in.Phone},
			{"ship_date", old.Date.Format("02/01/2006"), in.Date.Format("02/01/2006")}, {"note", old.Note, in.Note}})
		if err != nil || !changed {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE deliveries SET address = $2, receiver = $3, phone = $4, ship_date = $5, note = $6,
			updated_at = $7 WHERE order_id = $1`, t.OrderID, in.Address, in.Receiver, in.Phone, in.Date.Format("2006-01-02"), in.Note, now)
		return err
	})
}
