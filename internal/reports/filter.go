package reports

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// VN là giờ Việt Nam: ngày của báo cáo tính theo giờ này (T2).
var VN = time.FixedZone("ICT", 7*3600)

// Grain là cách gộp kỳ (T2): tháng, tuần (từ thứ hai), ngày.
type Grain string

const (
	Month Grain = "month"
	Week  Grain = "week"
	Day   Grain = "day"
)

// Walkin trong Filter.Customer là "Khách lẻ"; NoContractor trong Filter.Contractor là "(không thầu)" (T6).
const (
	Walkin       int64 = -1
	NoContractor int64 = -1
)

// Filter là ô lọc chung của báo cáo (FR-1003). From, To là ngày (0 giờ giờ Việt Nam), tính cả hai đầu. Mã 0 = tất cả.
type Filter struct {
	From, To   time.Time
	Grain      Grain
	Customer   int64
	Contractor int64
	Category   int64
	Product    int64
	Seller     int64
}

// FilterError là lỗi ô lọc; Msg là lời báo cho người dùng.
type FilterError struct{ Msg string }

func (e *FilterError) Error() string { return e.Msg }

// Today là ngày (0 giờ giờ Việt Nam) của lúc t.
func Today(t time.Time) time.Time {
	t = t.In(VN)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, VN)
}

// DefaultFilter: tháng này, từ ngày 1 tới hôm nay, gộp theo tháng (T2).
func DefaultFilter(now time.Time) Filter {
	d := Today(now)
	return Filter{From: d.AddDate(0, 0, 1-d.Day()), To: d, Grain: Month}
}

// ParseFilter đọc ô lọc từ đường dẫn (T9): from, to (yyyy-mm-dd), by, kh ("le" = khách lẻ), thau ("khong" = không
// thầu), nhom, mon, nb. Ô trống lấy mặc định. Lỗi thì trả kèm bộ lọc mặc định.
func ParseFilter(q url.Values, now time.Time) (Filter, error) {
	f := DefaultFilter(now)
	def := f
	fail := func(format string, a ...any) (Filter, error) { return def, &FilterError{fmt.Sprintf(format, a...)} }
	for _, d := range []struct {
		key string
		dst *time.Time
	}{{"from", &f.From}, {"to", &f.To}} {
		if v := q.Get(d.key); v != "" {
			t, err := time.ParseInLocation("2006-01-02", v, VN)
			if err != nil {
				return fail("Ngày %q không đúng", v)
			}
			*d.dst = t
		}
	}
	if f.To.Before(f.From) {
		return fail("Đến ngày trước từ ngày")
	}
	switch g := Grain(q.Get("by")); g {
	case "":
	case Month, Week, Day:
		f.Grain = g
	default:
		return fail("Cách gộp %q không có", g)
	}
	for _, id := range []struct {
		key, special string
		dst          *int64
	}{{"kh", "le", &f.Customer}, {"thau", "khong", &f.Contractor}, {"nhom", "", &f.Category}, {"mon", "", &f.Product}, {"nb", "", &f.Seller}} {
		v := q.Get(id.key)
		switch {
		case v == "":
		case id.special != "" && v == id.special:
			*id.dst = -1
		default:
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				return fail("Ô lọc %s %q không đúng", id.key, v)
			}
			*id.dst = n
		}
	}
	return f, nil
}

// Values là ô lọc dạng đường dẫn; ô tất cả không ghi.
func (f Filter) Values() url.Values {
	v := url.Values{"from": {f.From.Format("2006-01-02")}, "to": {f.To.Format("2006-01-02")}, "by": {string(f.Grain)}}
	for _, id := range []struct {
		key, special string
		val          int64
	}{{"kh", "le", f.Customer}, {"thau", "khong", f.Contractor}, {"nhom", "", f.Category}, {"mon", "", f.Product}, {"nb", "", f.Seller}} {
		switch {
		case id.val == -1:
			v.Set(id.key, id.special)
		case id.val > 0:
			v.Set(id.key, strconv.FormatInt(id.val, 10))
		}
	}
	return v
}

// Narrowed: đang lọc theo khách, thầu, nhóm, món hoặc người bán; khi đó báo cáo chỉ tới lãi gộp (T7).
func (f Filter) Narrowed() bool {
	return f.Customer != 0 || f.Contractor != 0 || f.Category != 0 || f.Product != 0 || f.Seller != 0
}

// Period là một kỳ của báo cáo: ngày đầu kỳ và nhãn.
type Period struct {
	Start time.Time
	Label string
}

// PeriodOf là ngày đầu kỳ chứa ngày d.
func (f Filter) PeriodOf(d time.Time) time.Time {
	d = Today(d)
	switch f.Grain {
	case Month:
		return d.AddDate(0, 0, 1-d.Day())
	case Week:
		return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
	}
	return d
}

func (f Filter) label(start time.Time) string {
	switch f.Grain {
	case Month:
		return fmt.Sprintf("Tháng %d/%d", start.Month(), start.Year())
	case Week:
		return fmt.Sprintf("Tuần %d/%d", start.Day(), start.Month())
	}
	return fmt.Sprintf("%d/%d", start.Day(), start.Month())
}

// Periods là các kỳ phủ từ From tới To, theo thứ tự.
func (f Filter) Periods() []Period {
	var out []Period
	for p := f.PeriodOf(f.From); !p.After(f.To); {
		out = append(out, Period{Start: p, Label: f.label(p)})
		switch f.Grain {
		case Month:
			p = p.AddDate(0, 1, 0)
		case Week:
			p = p.AddDate(0, 0, 7)
		default:
			p = p.AddDate(0, 0, 1)
		}
	}
	return out
}
