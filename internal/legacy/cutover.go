package legacy

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/settings"
)

// KeyCutover: ngày chốt chuyển (data-model.md settings), dạng YYYY-MM-DD.
const KeyCutover = "cutover.date"

// InputError: chữ người nhập sai hoặc việc không làm được; Msg báo thẳng cho người dùng.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

// Cutover trả ngày chốt chuyển (0 giờ, giờ Việt Nam); chưa đặt thì zero.
func Cutover(ctx context.Context, c db.Conn) (time.Time, error) {
	var raw []byte
	err := c.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, KeyCutover).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return time.Time{}, err
	}
	return time.ParseInLocation("2006-01-02", s, VN)
}

// parseDay đọc ngày "YYYY-MM-DD" (ô ngày của trình duyệt) hoặc "dd/mm/yyyy".
func parseDay(s string) (time.Time, bool) {
	for _, l := range []string{"2006-01-02", "02/01/2006", "2/1/2006"} {
		if t, err := time.ParseInLocation(l, s, VN); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func dayText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("02/01/2006")
}

// SetCutover đặt ngày chốt chuyển (câu chuyện 4.1, FR-1112). Chỉ chủ (quyền Sửa thiết lập). Không đổi được khi
// đã có đơn app từ ngày chốt đang đặt; không đặt được từ ngày của một hóa đơn cũ đã nhập trở về trước.
func SetCutover(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, value string) error {
	if err := auth.Require(actor, auth.PermAdmin, "đặt ngày chốt chuyển"); err != nil {
		return err
	}
	day, ok := parseDay(value)
	if !ok {
		return &InputError{Msg: "Ngày chốt chuyển phải là ngày, vd 05/01/2027"}
	}
	return db.WithTx(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('settings:' || $1))`, KeyCutover); err != nil {
			return err
		}
		old, err := Cutover(ctx, tx)
		if err != nil {
			return err
		}
		if old.Equal(day) {
			return nil
		}
		if !old.IsZero() {
			var sold bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sale_orders WHERE source = 'app' AND created_at >= $1)`, old).Scan(&sold); err != nil {
				return err
			}
			if sold {
				return &InputError{Msg: "Đã bán trên hệ thống mới từ ngày chốt " + dayText(old) + ": không đổi ngày chốt được nữa"}
			}
		}
		var last *time.Time
		if err := tx.QueryRow(ctx, `SELECT max(created_at) FROM sale_orders WHERE source = 'kiotviet'`).Scan(&last); err != nil {
			return err
		}
		if last != nil && !last.Before(day) {
			return &InputError{Msg: "Đã nhập hóa đơn cũ tới ngày " + dayText(last.In(VN)) + ": ngày chốt phải sau ngày đó"}
		}
		js, _ := json.Marshal(day.Format("2006-01-02"))
		if _, err := tx.Exec(ctx, `INSERT INTO settings (key, value, updated_by, updated_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
			KeyCutover, js, actor.ID, now); err != nil {
			return err
		}
		var oldV *audit.Value
		if !old.IsZero() {
			oldV = &audit.Value{Value: old.Format("2006-01-02"), Text: dayText(old)}
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor.ID, Action: audit.Update, EntityType: audit.Setting,
			EntityID: settings.AuditEntityID, Field: KeyCutover, Old: oldV,
			New: &audit.Value{Value: day.Format("2006-01-02"), Text: dayText(day)}})
	})
}
