package reports_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"thuantien/internal/reports"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, vn) }

// specs/010-bao-cao T2, T9, FR-1003 [QT-03]: ô lọc đọc từ đường dẫn; mặc định tháng này (ngày 1 tới hôm nay, giờ
// Việt Nam), gộp theo tháng; tuần bắt đầu thứ hai; đến trước từ thì báo; lọc khách lẻ, không thầu.
func TestQT10_3_BoLoc(t *testing.T) {
	now := time.Date(2026, 12, 28, 23, 30, 0, 0, vn) // 16:30 UTC vẫn là ngày 28 giờ Việt Nam
	f, err := reports.ParseFilter(url.Values{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !f.From.Equal(date(2026, 12, 1)) || !f.To.Equal(date(2026, 12, 28)) || f.Grain != reports.Month || f.Narrowed() {
		t.Errorf("mặc định: %+v; muốn 1/12–28/12, tháng, không lọc hẹp", f)
	}
	if f, _ := reports.ParseFilter(url.Values{}, time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC)); !f.To.Equal(date(2027, 1, 1)) || !f.From.Equal(date(2027, 1, 1)) {
		t.Errorf("18:00 UTC 31/12 là 1/1 giờ Việt Nam: %v–%v", f.From, f.To)
	}

	q := url.Values{"from": {"2026-11-30"}, "to": {"2026-12-02"}, "by": {"day"}, "kh": {"le"}, "thau": {"0"}, "nhom": {"7"}, "mon": {"12"}, "nb": {"3"}}
	f, err = reports.ParseFilter(q, now)
	if err != nil {
		t.Fatal(err)
	}
	if f.Customer != reports.Walkin || f.Contractor != 0 || f.Category != 7 || f.Product != 12 || f.Seller != 3 || !f.Narrowed() {
		t.Errorf("ô lọc: %+v", f)
	}
	if got := labels(f.Periods()); got != "30/11 1/12 2/12" {
		t.Errorf("kỳ theo ngày: %q", got)
	}
	f.Grain = reports.Month
	if got := labels(f.Periods()); got != "Tháng 11/2026 Tháng 12/2026" {
		t.Errorf("kỳ theo tháng: %q", got)
	}
	back, err := reports.ParseFilter(f.Values(), now)
	if err != nil || back != f {
		t.Errorf("Values đọc lại khác: %+v %v; muốn %+v", back, err, f)
	}
	if v := f.Values(); v.Has("thau") {
		t.Errorf("ô trống không ghi lên đường dẫn: %v", v)
	}

	w, _ := reports.ParseFilter(url.Values{"from": {"2027-01-03"}, "to": {"2027-01-05"}, "by": {"week"}}, now)
	ps := w.Periods()
	if len(ps) != 2 || !ps[0].Start.Equal(date(2026, 12, 28)) || ps[0].Label != "Tuần 28/12" || !ps[1].Start.Equal(date(2027, 1, 4)) {
		t.Errorf("tuần chứa 3/1/2027 bắt đầu thứ hai 28/12/2026: %+v", ps)
	}
	if k := w.PeriodOf(date(2027, 1, 3)); !k.Equal(date(2026, 12, 28)) {
		t.Errorf("PeriodOf(3/1) = %v", k)
	}

	for _, bad := range []url.Values{
		{"from": {"2026-12-10"}, "to": {"2026-12-09"}},
		{"from": {"10/12/2026"}},
		{"by": {"year"}},
		{"kh": {"abc"}},
	} {
		if _, err := reports.ParseFilter(bad, now); err == nil {
			t.Errorf("%v: phải báo lỗi", bad)
		}
	}
	if _, err := reports.ParseFilter(url.Values{"from": {"2026-12-10"}, "to": {"2026-12-09"}}, now); err == nil || !strings.Contains(err.Error(), "Đến ngày") {
		t.Errorf("lời báo đến trước từ: %v", err)
	}
}

func labels(ps []reports.Period) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Label)
	}
	return strings.Join(out, " ")
}
