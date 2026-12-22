package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Trang Đơn hàng, phần máy chủ (tiêu chí 9.1, 9.4, 9.7; review T104).

// markWords tô phần khớp, so không dấu, và không để chữ trong tên hàng thành mã HTML.
func TestMarkWords(t *testing.T) {
	cases := []struct{ text, q, want string }{
		{"Tôn 4 dem 5", "", "Tôn 4 dem 5"},
		{"Tôn 4 dem 5", "ton", "<mark>Tôn</mark> 4 dem 5"},
		{"Tôn 4 dem 5", "TON DEM", "<mark>Tôn</mark> 4 <mark>dem</mark> 5"},
		{"Cát chấm 4", "cham", "Cát <mark>chấm</mark> 4"},
		{"Sơn A&B <script>x</script>", "son", "<mark>Sơn</mark> A&amp;B &lt;script&gt;x&lt;/script&gt;"},
		{"<b>&</b>", "b", "&lt;<mark>b</mark>&gt;&amp;&lt;/<mark>b</mark>&gt;"},
		{"Đá 1x2", "da", "<mark>Đá</mark> 1x2"},
		{"aaa", "aa", "<mark>aaa</mark>"}, // hai chỗ khớp chồng nhau: một khối tô
	}
	for _, c := range cases {
		if got := string(markWords(c.text, c.q)); got != c.want {
			t.Errorf("markWords(%q, %q) = %q, cần %q", c.text, c.q, got, c.want)
		}
	}
}

// 9.1: địa chỉ cũ của trang tạm (from, to, status, product không kèm tham số mới) ra trang tạm; còn lại ra
// trang Đơn hàng. Mốc thời gian sai: báo lỗi, ô mốc về Tháng này.
func TestDonHang_TrangCuTrangMoi(t *testing.T) {
	s, _, staff := newTestServer(t)
	loadSmall(t, s)
	s.Now = func() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 0, vnZone) }
	debtOrder(t, s, time.Date(2026, 12, 16, 9, 0, 0, 0, vnZone), 500000, 100000)
	isNew := func(body string) bool { return strings.Contains(body, `class="catalog orders"`) }
	for _, c := range []struct {
		q    url.Values
		new  bool
		code int
	}{
		{nil, true, 200},
		{url.Values{"status": {"debt"}}, false, 200},
		{url.Values{"product": {"SH"}}, false, 200},
		{url.Values{"from": {"2026-12-01"}, "to": {"2026-12-31"}}, false, 200},
		{url.Values{"f": {"1"}, "status": {"completed"}}, true, 200},
		{url.Values{"tmode": {"range"}, "from": {"2026-12-01"}, "to": {"2026-12-31"}}, true, 200},
		{url.Values{"code": {"12"}}, true, 200},
		{url.Values{"kind": {"draft"}}, true, 200},
		{url.Values{"time": {"zz"}}, true, http.StatusUnprocessableEntity},
		{url.Values{"tmode": {"range"}, "from": {"2026-12-01"}}, true, http.StatusUnprocessableEntity},
		{url.Values{"code": {"abc"}}, true, http.StatusUnprocessableEntity},
	} {
		code, body := get(staff, "/sales", c.q)
		if code != c.code || isNew(body) != c.new {
			t.Errorf("GET /sales?%s: %d, trang mới %v; cần %d, %v", c.q.Encode(), code, isNew(body), c.code, c.new)
		}
	}
	_, body := get(staff, "/sales", url.Values{"time": {"zz"}})
	if !strings.Contains(body, `name="time" value="month"`) || !strings.Contains(body, "<span>Tháng này</span>") {
		t.Error("mốc sai: ô mốc phải về Tháng này")
	}
}
