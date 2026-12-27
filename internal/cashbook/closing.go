package cashbook

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/db"
	"thuantien/internal/money"
)

// Closing là một lần chốt quỹ tiền mặt (câu chuyện 5; mỗi ngày một dòng, chốt lại thì thay, lần cũ còn trong nhật ký).
type Closing struct {
	Day      time.Time
	Book     int64 // tồn trên sổ lúc chốt
	Counted  int64
	Diff     int64 // đếm được − sổ: thừa dương, thiếu âm
	Reason   string
	ClosedAt time.Time
	ClosedBy string
}

// Sheet là khung chốt quỹ hôm nay (5.1).
type Sheet struct {
	Day                    time.Time
	Opening, In, Out, Book int64
	NoOpening              bool
	Closed                 *Closing
	CanClose               bool // chưa chốt, hoặc người có Quản lý quỹ chốt lại (T3)
}

// HistoryDay là một ngày trong lịch sử chốt; Closing nil là chưa chốt.
type HistoryDay struct {
	Day     time.Time
	Closing *Closing
}

func canClose(u *auth.User) error {
	if auth.Can(u, auth.PermCashSlip) || auth.Can(u, auth.PermManageCash) {
		return nil
	}
	return &auth.ForbiddenError{Perm: auth.PermCashSlip, Action: "chốt quỹ tiền mặt"}
}

// dayKey là mã nhật ký của ngày chốt: yyyymmdd.
func dayKey(d time.Time) int64 {
	d = d.In(vnZone)
	return int64(d.Year()*10000 + int(d.Month())*100 + d.Day())
}

func scanClosing(row pgx.Row) (*Closing, error) {
	c := &Closing{}
	var d time.Time
	err := row.Scan(&d, &c.Book, &c.Counted, &c.Diff, &c.Reason, &c.ClosedAt, &c.ClosedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.Day = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, vnZone)
	return c, nil
}

const closingCols = `c.day, c.book_amount, c.counted, c.diff, c.reason, c.closed_at, u.username FROM cash_closings c JOIN users u ON u.id = c.closed_by`

// TodayClosing là lần chốt của hôm nay lúc now (nil nếu chưa chốt); thẻ quỹ tiền mặt ghi "đã chốt lúc …" (5.3).
func TodayClosing(ctx context.Context, c db.Conn, now time.Time) (*Closing, error) {
	return scanClosing(c.QueryRow(ctx, `SELECT `+closingCols+` WHERE c.day = $1::date`, dayStart(now).Format("2006-01-02")))
}

// CloseSheet đọc khung chốt quỹ tiền mặt hôm nay (5.1).
func CloseSheet(ctx context.Context, c db.Conn, actor *auth.User, now time.Time) (*Sheet, error) {
	if err := canClose(actor); err != nil {
		return nil, err
	}
	today := dayStart(now)
	b, err := Load(ctx, c, actor, now, Filter{Fund: Cash, From: today, To: today})
	if err != nil {
		return nil, err
	}
	sh := &Sheet{Day: today, Opening: b.Opening, In: b.In, Out: b.Out, Book: b.Closing, NoOpening: b.NoOpening}
	if sh.Closed, err = TodayClosing(ctx, c, now); err != nil {
		return nil, err
	}
	sh.CanClose = sh.Closed == nil || auth.Can(actor, auth.PermManageCash)
	return sh, nil
}

// Close chốt quỹ tiền mặt hôm nay lúc now với số đếm được (5.2, 5.3; T3): lệch khác 0 bắt lý do; đã chốt thì chỉ người
// có Quản lý quỹ chốt lại.
func Close(ctx context.Context, c db.Conn, actor *auth.User, now time.Time, counted int64, reason string) (*Closing, error) {
	if err := canClose(actor); err != nil {
		return nil, err
	}
	if counted < 0 {
		return nil, inputErr("Số đếm được không được âm")
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 300 {
		return nil, inputErr("Lý do dài quá 300 chữ")
	}
	err := db.WithTx(ctx, c, func(tx pgx.Tx) error {
		// Khóa ngày: hai người chốt cùng lúc thì người sau thấy lần chốt của người trước.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('cash_closing'), $1)`, int32(dayKey(now))); err != nil {
			return err
		}
		sh, err := CloseSheet(ctx, tx, actor, now)
		if err != nil {
			return err
		}
		if !sh.CanClose {
			return inputErr("Quỹ tiền mặt hôm nay đã chốt lúc %s (chủ, quản lý chốt lại được)", sh.Closed.ClosedAt.In(vnZone).Format("15:04"))
		}
		if counted != sh.Book && reason == "" {
			return inputErr("Lệch %s: ghi lý do lệch", money.Format(counted-sh.Book))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO cash_closings (day, book_amount, counted, reason, closed_at, closed_by)
			VALUES ($1::date, $2, $3, $4, $5, $6)
			ON CONFLICT (day) DO UPDATE SET book_amount = EXCLUDED.book_amount, counted = EXCLUDED.counted, reason = EXCLUDED.reason,
				closed_at = EXCLUDED.closed_at, closed_by = EXCLUDED.closed_by`,
			sh.Day.Format("2006-01-02"), sh.Book, counted, reason, now, actor.ID); err != nil {
			return err
		}
		text := func(book, cnt int64, why string) string {
			s := fmt.Sprintf("Chốt quỹ tiền mặt %s: sổ %s, đếm %s, lệch %s", sh.Day.Format("02/01/2006"), money.Format(book), money.Format(cnt), money.Format(cnt-book))
			if why != "" {
				s += " (" + why + ")"
			}
			return s
		}
		e := audit.Entry{ActorID: actor.ID, Action: audit.Create, EntityType: audit.CashClosing, EntityID: dayKey(now),
			New: audit.Snapshot(text(sh.Book, counted, reason), map[string]any{"day": sh.Day.Format("2006-01-02"), "book": sh.Book, "counted": counted, "reason": reason})}
		if old := sh.Closed; old != nil {
			e.Action = audit.Update
			e.Old = audit.Snapshot(text(old.Book, old.Counted, old.Reason)+" lúc "+old.ClosedAt.In(vnZone).Format("15:04")+" · "+old.ClosedBy,
				map[string]any{"book": old.Book, "counted": old.Counted, "reason": old.Reason, "closed_by": old.ClosedBy})
		}
		return audit.Record(ctx, tx, e)
	})
	if err != nil {
		return nil, err
	}
	return TodayClosing(ctx, c, now)
}

// History là lịch sử chốt từ from tới to (mới trước, mỗi ngày một dòng; 5.4): quyền Quản lý quỹ; tối đa MaxDays ngày.
func History(ctx context.Context, c db.Conn, actor *auth.User, from, to time.Time) ([]HistoryDay, error) {
	if err := auth.Require(actor, auth.PermManageCash, "xem lịch sử chốt quỹ"); err != nil {
		return nil, err
	}
	from, to = dayStart(from), dayStart(to)
	if to.Before(from) {
		return nil, inputErr("Từ ngày phải trước đến ngày")
	}
	if to.Sub(from) > (MaxDays-1)*24*time.Hour {
		return nil, inputErr("Xem tối đa %d ngày một lần", MaxDays)
	}
	rows, err := c.Query(ctx, `SELECT `+closingCols+` WHERE c.day BETWEEN $1::date AND $2::date`, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	byDay := map[string]*Closing{}
	for rows.Next() {
		cl, err := scanClosing(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		byDay[cl.Day.Format("2006-01-02")] = cl
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []HistoryDay
	for d := to; !d.Before(from); d = d.AddDate(0, 0, -1) {
		out = append(out, HistoryDay{Day: d, Closing: byDay[d.Format("2006-01-02")]})
	}
	return out, nil
}
