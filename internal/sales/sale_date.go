package sales

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/settings"
)

// Ngày bán (specs/003-khach-hang câu chuyện 9, FR-108): nháp chọn được ngày cũ; hóa đơn lùi ngày có
// created_at = 23:59 ngày đã chọn, entered_at = lúc nhập thật. Ngày tính theo giờ Việt Nam.

// vnDay là 0 giờ ngày của t theo giờ Việt Nam.
func vnDay(t time.Time) time.Time {
	t = t.In(vnZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, vnZone)
}

// checkSaleDate kiểm ngày bán day (0 giờ, giờ Việt Nam) lúc now theo số ngày được lùi của thiết lập.
func checkSaleDate(ctx context.Context, c db.Conn, now, day time.Time) error {
	cfg, err := settings.Sales(ctx, c)
	if err != nil {
		return err
	}
	today := vnDay(now)
	if cfg.BackdateDays == 0 {
		if !day.Equal(today) {
			return inputErr("Ngày bán phải là hôm nay")
		}
		return nil
	}
	first := today.AddDate(0, 0, -cfg.BackdateDays)
	if day.After(today) || day.Before(first) {
		return inputErr("Ngày bán phải từ %s tới hôm nay", first.Format("02/01/2006"))
	}
	return nil
}

// SetDraftSaleDate đặt ngày bán của nháp (tiêu chí 9.2–9.4). day zero hoặc hôm nay: bỏ ngày đã chọn (nháp
// để qua đêm vẫn bán hôm nay). Ngày ngoài giới hạn: lỗi nhập, nháp giữ ngày cũ.
func SetDraftSaleDate(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, draftID int64, day time.Time) error {
	var v *time.Time
	if !day.IsZero() {
		d := vnDay(day)
		if !d.Equal(vnDay(now)) {
			if err := checkSaleDate(ctx, c, now, d); err != nil {
				return err
			}
			v = &d
		}
	}
	return editDraft(ctx, c, actor, now, draftID, "sửa nháp", func(tx pgx.Tx, _ *lockedDraft) error {
		var s any
		if v != nil {
			s = v.Format(time.DateOnly)
		}
		_, err := tx.Exec(ctx, `UPDATE sale_drafts SET sale_date = $2::date WHERE id = $1`, draftID, s)
		return err
	})
}

// soldAt là lúc bán của nháp có ngày đã chọn day (zero = hôm nay) khi thanh toán lúc now; kiểm lại giới hạn.
// entered khác nil: đơn lùi ngày, nhập lúc now.
func soldAt(ctx context.Context, c db.Conn, now, day time.Time) (sold time.Time, entered *time.Time, err error) {
	if day.IsZero() || !day.Before(vnDay(now)) {
		if !day.IsZero() && day.After(vnDay(now)) {
			return now, nil, checkSaleDate(ctx, c, now, day)
		}
		return now, nil, nil
	}
	if err := checkSaleDate(ctx, c, now, day); err != nil {
		return now, nil, err
	}
	return day.Add(23*time.Hour + 59*time.Minute), &now, nil
}

// Backdated: đơn nhập sau ngày bán (lùi ngày).
func (o *Order) Backdated() bool { return o.EnteredAt != nil }
