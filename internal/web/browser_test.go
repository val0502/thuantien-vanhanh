package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	cdpage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/jackc/pgx/v5"
	"github.com/chromedp/chromedp/kb"

	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

// Test JS trên trình duyệt thật (research.md R10, thêm 17/12/2026): máy chủ thử chạy trên cơ sở dữ liệu
// test, Chromium chạy ngầm bấm, gõ như người dùng. Không có trình duyệt thì bỏ qua.

// findBrowser: TEST_BROWSER (.env), rồi Brave, Chrome, Edge ở chỗ cài mặc định.
func findBrowser() string {
	if p := os.Getenv("TEST_BROWSER"); p != "" {
		return p
	}
	var cands []string
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
		if root == "" {
			continue
		}
		cands = append(cands,
			filepath.Join(root, `BraveSoftware\Brave-Browser\Application\brave.exe`),
			filepath.Join(root, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`))
	}
	cands = append(cands, "/usr/bin/brave-browser", "/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")
	for _, p := range cands {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, name := range []string{"brave-browser", "google-chrome", "chromium", "chromium-browser", "msedge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

type browser struct {
	t    *testing.T
	ctx  context.Context
	base string
	s    *Server // máy chủ thử, để test tạo dữ liệu trực tiếp
	mu   *sync.Mutex
}

// locked chạy fn khi máy chủ thử không xử lý yêu cầu nào: máy chủ và test dùng chung một giao dịch, trang
// có thể đang gửi yêu cầu nền (tự lưu, Nháp chờ) lúc test đọc, ghi cơ sở dữ liệu.
func (b *browser) locked(fn func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	fn()
}

// newBrowser mở máy chủ thử (danh mục mẫu thật nếu sample) và một trình duyệt chạy ngầm cỡ w×h, đã đăng
// nhập bằng tài khoản chủ.
func newBrowser(t *testing.T, w, h int, sample bool, demo bool) *browser {
	t.Helper()
	return newBrowserAs(t, w, h, sample, demo, "chu", "mat-khau-chu-1")
}

// newStaffBrowser như newBrowser (1280×900, danh mục mẫu) nhưng đăng nhập bằng tài khoản nhân viên (chỉ
// xem danh mục).
func newStaffBrowser(t *testing.T) *browser {
	t.Helper()
	return newBrowserAs(t, 1280, 900, true, false, "thungan", "mat-khau-tn-1")
}

func newBrowserAs(t *testing.T, w, h int, sample bool, demo bool, user, pass string) *browser {
	t.Helper()
	if testing.Short() {
		t.Skip("bỏ test trình duyệt khi chạy -short")
	}
	s, _, _ := newTestServer(t) // nạp .env (TEST_BROWSER) trước khi tìm trình duyệt
	exe := findBrowser()
	if exe == "" {
		msg := "không tìm thấy Brave, Chrome, Edge; đặt TEST_BROWSER trong .env để chạy test trình duyệt"
		if os.Getenv("REQUIRE_BROWSER") != "" {
			t.Fatal(msg + " (REQUIRE_BROWSER bật: không được bỏ qua)")
		}
		t.Skip(msg)
	}
	if sample {
		var owner int64
		if err := s.DB.QueryRow(context.Background(), `SELECT id FROM users WHERE username = 'chu'`).Scan(&owner); err != nil {
			t.Fatal(err)
		}
		testkit.LoadSample(t, s.DB, catalog.Op{ActorID: owner})
	}
	if demo {
		s.EnableDemoMenu()
	}
	// Máy chủ thử chạy trên một giao dịch (testkit.Tx): cho các yêu cầu đi lần lượt.
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		done := make(chan struct{})
		defer close(done)
		go watchSlow(t, r, done)
		mu.Lock()
		defer mu.Unlock()
		// Trình duyệt hủy yêu cầu (htmx hx-sync replace) thì truy vấn bị hủy giữa chừng làm hỏng cả giao
		// dịch test dùng chung; máy thật mỗi yêu cầu một kết nối nên không bị. Không truyền việc hủy vào.
		s.ServeHTTP(w, r.WithContext(context.WithoutCancel(r.Context())))
		if os.Getenv("TEST_BROWSER_LOG") != "" { // ghi từng yêu cầu khi cần dò test treo (.env.example)
			t.Logf("%s %s %v", r.Method, r.URL, time.Since(start))
		}
	}))
	t.Cleanup(srv.Close)

	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(exe), chromedp.WindowSize(w, h))
	actx, cancelA := chromedp.NewExecAllocator(context.Background(), opts...)
	bctx, cancelC := chromedp.NewContext(actx)
	t.Cleanup(func() { cancelC(); cancelA() })
	if err := chromedp.Do(bctx); err != nil { // bật trình duyệt, không giới hạn giờ (chromedp docs/API.md #21)
		t.Fatal(err)
	}
	ctx, cancelT := context.WithTimeout(bctx, 90*time.Second)
	t.Cleanup(cancelT)
	b := &browser{t: t, ctx: ctx, base: srv.URL, s: s, mu: &mu}
	b.run(chromedp.EmulateViewport(int64(w), int64(h)),
		chromedp.Navigate(srv.URL+"/login"),
		chromedp.SendKeys(chromedp.CSS(`input[name=username]`), user),
		chromedp.SendKeys(chromedp.CSS(`input[name=password]`), pass))
	b.load(chromedp.Submit(chromedp.CSS(`input[name=password]`)))
	return b
}

// load chạy thao tác làm chuyển trang (gửi form, bấm link) và chờ trang mới tải xong.
func (b *browser) load(trigger chromedp.Action[chromedp.Void]) {
	b.t.Helper()
	if _, err := chromedp.Run(b.ctx, chromedp.WaitEvent(cdpage.LoadEventFired, nil, trigger)); err != nil {
		b.t.Fatal(err)
	}
}

// open mở trang path và chờ tải xong.
func (b *browser) open(path string) {
	b.t.Helper()
	b.load(chromedp.Navigate(b.base + path))
}

func (b *browser) run(actions ...chromedp.Action[chromedp.Void]) {
	b.t.Helper()
	if err := chromedp.Do(b.ctx, actions...); err != nil {
		b.t.Fatal(err)
	}
}

// evalJS chạy biểu thức trong trang và trả kết quả.
func evalJS[T any](b *browser, expr string) T {
	b.t.Helper()
	v, err := chromedp.Run(b.ctx, chromedp.Evaluate[T](expr))
	if err != nil {
		b.t.Fatalf("%s: %v", expr, err)
	}
	return v
}

// exec chạy đoạn JS không cần kết quả.
func (b *browser) exec(code string) {
	b.t.Helper()
	evalJS[any](b, "(function () {\n"+code+";\nreturn null;\n})()")
}

// waitJS chờ tới khi biểu thức đúng (tối đa 10 giây); hết giờ thì báo kèm mô tả. Tự hỏi lại bằng
// Evaluate: chromedp.Poll chạy trong vùng riêng, không thấy biến của trang (window.T, htmx).
func (b *browser) waitJS(what, expr string) {
	b.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ok, err := chromedp.Run(b.ctx, chromedp.Evaluate[bool]("!!("+expr+")"))
		if err == nil && ok {
			return
		}
		if time.Now().After(deadline) {
			state, _ := chromedp.Run(b.ctx, chromedp.Evaluate[string](`location.pathname + location.search`))
			b.t.Fatalf("chờ %s: hết 10 giây (lỗi cuối: %v; trang %s)", what, err, state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (b *browser) truthy(expr string) bool {
	b.t.Helper()
	return evalJS[bool](b, "!!("+expr+")")
}

// Đoạn JS dùng chung cho test thanh lọc.
const filterJS = `
window.T = {
  sec: function (n) { return document.querySelector('.filters [data-fsec="' + n + '"]'); },
  label: function (path) { return [].slice.call(document.querySelectorAll('.filters .combo-pop label')).filter(function (l) { return l.dataset.path === path; })[0]; },
  box: function (path) { return T.label(path).querySelector('input'); },
  open: function (n) { var p = T.sec(n).querySelector('.combo-pop'); return getComputedStyle(p).display !== 'none'; },
  chips: function (n) { return [].slice.call(T.sec(n).querySelectorAll('.chip > span')).map(function (s) { return s.textContent; }).join('|'); },
  cats: function () { return new URLSearchParams(location.search).getAll('category').length; }
};`

// mark đánh dấu tạm ô tick của dòng có đường dẫn path (data-t) và trả bộ chọn CSS để bấm. Thanh lọc nạp
// lại thì mất dấu: gọi lại mark.
func (b *browser) mark(path, name string) string {
	b.t.Helper()
	if !evalJS[bool](b, fmt.Sprintf(`(function(){ var l = T.label(%q); if (!l) return false; l.querySelector('input').setAttribute('data-t', %q); return true; })()`, path, name)) {
		b.t.Fatalf("không có dòng %q trong thanh lọc", path)
	}
	return fmt.Sprintf(`input[data-t=%q]`, name)
}

// Thanh lọc bên trái (quickstart.md "Thanh lọc bên trái" bước 1–7; spec.md "Thanh lọc bên trái").
func TestTrinhDuyet_ThanhLoc(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(filterJS + `window.__khongTaiLai = 1`)

	// Bước 1: bấm ô Nhóm hàng thì danh sách bật ra; bấm thẳng ô vuông SẮT THÉP: tick, ô vẫn mở.
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .combo-q`)))
	b.waitJS("danh sách nhóm bật ra", `T.open('category')`)
	sat := b.mark("SẮT THÉP", "sat")
	b.run(chromedp.ScrollIntoView(chromedp.CSS(sat)), chromedp.Click(chromedp.CSS(sat)))
	// Bước 2: mọi nhóm sắt tick; địa chỉ chỉ có một category; danh sách lọc lại mà ô vẫn mở (bước 6).
	b.waitJS("địa chỉ có một nhóm", `T.cats() === 1`)
	kids := evalJS[int](b, `document.querySelectorAll('.filters label[data-path^="SẮT THÉP › "]').length`)
	on := evalJS[int](b, `document.querySelectorAll('.filters label[data-path^="SẮT THÉP › "] input:checked').length`)
	if kids < 2 || on != kids {
		t.Fatalf("tick SẮT THÉP: %d/%d nhóm con tick", on, kids)
	}
	if !b.truthy(`T.open('category')`) {
		t.Error("danh sách nhóm phải còn mở sau khi lọc lại")
	}
	if got := evalJS[string](b, `T.chips('category')`); got != "SẮT THÉP" {
		t.Errorf("nhãn: %q", got)
	}
	// Có dòng hàng, và mọi ô nhóm của dòng hàng đều thuộc SẮT THÉP (dòng nhóm cùng loại không có ô nhóm).
	b.waitJS("danh sách chỉ còn sắt thép", `(function () { var td = [].slice.call(document.querySelectorAll('#rows td.attrs')).filter(function (c) { return c.textContent.trim() !== ''; }); return td.length > 0 && td.every(function (c) { return c.textContent.trim().indexOf('SẮT THÉP') === 0; }); })()`)

	// Bước 3: bỏ SẮT VẰN: SẮT THÉP thành (–), địa chỉ có các nhóm con còn lại; tick lại thì như cũ.
	van := b.mark("SẮT THÉP › SẮT VẰN", "van")
	b.run(chromedp.ScrollIntoView(chromedp.CSS(van)), chromedp.Click(chromedp.CSS(van)))
	b.waitJS("địa chỉ có các nhóm con còn lại", fmt.Sprintf(`T.cats() === %d`, kids-1))
	if !b.truthy(`T.box('SẮT THÉP').indeterminate && !T.box('SẮT THÉP').checked`) {
		t.Error("SẮT THÉP phải thành (–)")
	}
	// Bước 7: thanh lọc nạp lại (vd sau khi nhập file) vẫn giữ (–).
	b.exec(`window.__cu = document.getElementById('filters'), htmx.trigger(document.body, 'catalog-changed')`)
	b.waitJS("thanh lọc nạp lại", `document.getElementById('filters') !== window.__cu && T.box('SẮT THÉP')`)
	b.waitJS("(–) sau khi nạp lại", `T.box('SẮT THÉP').indeterminate`)
	van = b.mark("SẮT THÉP › SẮT VẰN", "van")
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .combo-q`)), chromedp.ScrollIntoView(chromedp.CSS(van)), chromedp.Click(chromedp.CSS(van)))
	b.waitJS("tick lại SẮT VẰN: một nhóm", `T.cats() === 1 && T.box('SẮT THÉP').checked`)

	// Bước 4: × trên nhãn bỏ đúng nhãn đó, lọc tại chỗ (không tải lại trang). Đóng danh sách trước: nó
	// đang che nhãn.
	b.run(chromedp.KeyEvent(kb.Escape))
	b.waitJS("đóng danh sách nhóm", `!T.open('category')`)
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .chip a`)))
	b.waitJS("bỏ nhãn SẮT THÉP", `T.cats() === 0 && T.chips('category') === ''`)
	if !b.truthy(`window.__khongTaiLai === 1`) {
		t.Fatal("bỏ nhãn không được tải lại cả trang")
	}
	// "Bỏ chọn" của Nhóm hàng giữ thương hiệu.
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=brand] .combo-q`)))
	hs := b.mark("Hoa Sen", "hs")
	b.run(chromedp.ScrollIntoView(chromedp.CSS(hs)), chromedp.Click(chromedp.CSS(hs)))
	b.waitJS("lọc Hoa Sen", `new URLSearchParams(location.search).getAll('brand').length === 1`)
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .combo-q`)))
	lanh := b.mark("TÔN - MÁI › TÔN LẠNH", "lanh")
	b.run(chromedp.ScrollIntoView(chromedp.CSS(lanh)), chromedp.Click(chromedp.CSS(lanh)))
	b.waitJS("lọc TÔN LẠNH", `T.cats() === 1 && T.chips('category') === 'TÔN LẠNH'`)
	b.run(chromedp.KeyEvent(kb.Escape))
	b.waitJS("đóng danh sách nhóm", `!T.open('category')`)
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .fsec-reset`)))
	b.waitJS("Bỏ chọn nhóm, giữ thương hiệu", `T.cats() === 0 && new URLSearchParams(location.search).getAll('brand').length === 1 && T.chips('brand') === 'Hoa Sen'`)
	if !b.truthy(`window.__khongTaiLai === 1 && !T.sec('category').querySelector('.fsec-reset')`) {
		t.Error("Bỏ chọn: lọc tại chỗ, link Bỏ chọn mất khi mục không còn chọn gì")
	}

	// Bước 5: gõ để lọc danh sách (không dấu); Esc đóng; bấm ra ngoài đóng và xóa chữ đã gõ.
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .combo-q`)), chromedp.SendKeys(chromedp.CSS(`[data-fsec=category] .combo-q`), "noi that"))
	b.waitJS("gõ noi that", `[].slice.call(T.sec('category').querySelectorAll('.combo-pop label')).filter(function (l) { return !l.hidden; }).every(function (l) { return l.dataset.path.indexOf('NỘI THẤT') >= 0; })`)
	if !b.truthy(`T.label('SƠN - CHỐNG THẤM › SƠN DULUX › SƠN NỘI THẤT').textContent.indexOf('SƠN DULUX') >= 0`) {
		t.Error("đang tìm thì dòng nhóm ghi cả đường dẫn")
	}
	if b.truthy(`location.search.indexOf('noi') >= 0`) {
		t.Error("chữ gõ trong ô chọn không được vào địa chỉ trang")
	}
	b.run(chromedp.KeyEvent(kb.Escape))
	b.waitJS("Esc đóng", `!T.open('category')`)
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .combo-q`)))
	b.waitJS("mở lại", `T.open('category')`)
	b.run(chromedp.Click(chromedp.CSS(`.list-pane .search`)))
	b.waitJS("bấm ra ngoài thì đóng", `!T.open('category')`)
	if !b.truthy(`T.sec('category').querySelector('.combo-q').value === '' && !T.label('SẮT THÉP').hidden`) {
		t.Error("đóng ô thì xóa chữ đã gõ, lần sau mở ra đủ danh sách")
	}
	// Tab từ "Bỏ lọc" vào ô Nhóm hàng thì danh sách bật ra.
	b.run(chromedp.Focus(chromedp.CSS(`.filters .f-head a`)), chromedp.KeyEvent(kb.Tab))
	b.waitJS("Tab vào ô chọn", `T.open('category') && document.activeElement === T.sec('category').querySelector('.combo-q')`)
}

// Điện thoại (bước 8): nút Bộ lọc mở thanh lọc; danh sách bật ra không cao quá màn hình.
func TestTrinhDuyet_ThanhLocDienThoai(t *testing.T) {
	b := newBrowser(t, 360, 780, true, false)
	b.open("/products")
	b.exec(filterJS + `0`)
	if b.truthy(`getComputedStyle(document.getElementById('filters')).display !== 'none'`) {
		t.Fatal("điện thoại: thanh lọc ẩn tới khi bấm Bộ lọc")
	}
	b.run(chromedp.Click(chromedp.CSS(`.filters-toggle`)), chromedp.WaitVisible(chromedp.CSS(`.filters`)))
	b.run(chromedp.Click(chromedp.CSS(`[data-fsec=category] .combo-q`)))
	b.waitJS("danh sách bật ra", `T.open('category')`)
	h := evalJS[float64](b, `T.sec('category').querySelector('.combo-pop').getBoundingClientRect().height`)
	vh := evalJS[float64](b, `innerHeight`)
	if h <= 0 || h > 0.6*vh+1 { // giao-dien.md "Thanh lọc bên trái" mục 3: tối đa 60% chiều cao màn hình
		t.Errorf("danh sách cao %.0fpx, màn hình %.0fpx", h, vh)
	}
	w := evalJS[float64](b, `document.getElementById('filters').getBoundingClientRect().width`)
	if w > 361 {
		t.Errorf("thanh lọc rộng %.0fpx, tràn màn hình 360px", w)
	}
}

// Đoạn JS dùng chung cho test thanh menu.
const navJS = `
window.N = {
  items: function () { return [].slice.call(document.querySelectorAll('[data-nav-items] > .nav-item:not(.nav-more)')); },
  shown: function () { return N.items().filter(function (i) { return !i.hidden; }).length; },
  more: function () { return document.querySelector('[data-nav-items] .nav-more'); },
  // Mục cuối còn trên thanh không lấn sang phần bên phải (⚙, tài khoản).
  fits: function () {
    var last = [].slice.call(document.querySelectorAll('[data-nav-items] > .nav-item')).filter(function (i) { return !i.hidden; }).pop();
    return !last || last.getBoundingClientRect().right <= document.querySelector('.nav-right').getBoundingClientRect().left + 1;
  },
  visible: function (sel) { var e = document.querySelector(sel); return !!e && getComputedStyle(e).display !== 'none' && e.getBoundingClientRect().width > 0; },
  menuOpen: function (item) { return getComputedStyle(item.querySelector('.nav-menu')).display !== 'none'; }
};`

// Thanh menu khi hẹp, rộng (spec.md "Giao diện chung" tiêu chí 3; UI_DEMO_MENU cho đủ mục).
func TestTrinhDuyet_MenuDonMuc(t *testing.T) {
	b := newBrowser(t, 1600, 900, false, true)
	b.open("/reports/profit") // trang thật thay trang ảo /demo/bao-cao (010 T002)
	b.exec(navJS)
	total := evalJS[int](b, `N.items().length`)
	b.waitJS("rộng 1600: đủ mục, không có Thêm", fmt.Sprintf(`N.shown() === %d && !N.more() && N.fits()`, total))

	b.run(chromedp.EmulateViewport(820, 900))
	b.waitJS("hẹp 820: dồn mục cuối vào Thêm", fmt.Sprintf(`N.more() && N.shown() < %d && N.shown() > 0 && N.fits()`, total))
	// Các mục bị dồn là các mục cuối dãy, theo đúng thứ tự.
	if !b.truthy(`(function () { var it = N.items(), seen = false; for (var i = 0; i < it.length; i++) { if (it[i].hidden) seen = true; else if (seen) return false; } return true; })()`) {
		t.Error("chỉ dồn các mục cuối dãy")
	}
	// Trang đang mở (Báo cáo) bị dồn thì Thêm được đánh dấu; trong Thêm có link Báo cáo.
	if !b.truthy(`N.more().classList.contains('on') && !!N.more().querySelector('.nav-menu a[href="/reports/profit"]')`) {
		t.Error("trang đang mở nằm trong Thêm thì Thêm phải được đánh dấu")
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-nav-items] .nav-more > button`)))
	b.waitJS("bấm Thêm thì mở", `N.menuOpen(N.more())`)

	b.run(chromedp.EmulateViewport(1600, 900))
	b.waitJS("rộng lại: mục trở về thanh", fmt.Sprintf(`N.shown() === %d && !N.more()`, total))
}

// Bàn phím (tiêu chí 5): Tab tới "Hàng hóa", Enter mở, Esc đóng và trả focus về nút.
func TestTrinhDuyet_MenuBanPhim(t *testing.T) {
	b := newBrowser(t, 1280, 900, false, false)
	b.open("/products")
	b.exec(navJS + `;window.HH = N.items().filter(function (i) { return i.querySelector('button') && i.textContent.indexOf('Hàng hóa') >= 0; })[0]`)
	if !b.truthy(`window.HH`) {
		t.Fatal("thiếu nhóm Hàng hóa ▾")
	}
	// Tab đi lần lượt các mục: logo → Bán hàng (trang /sell) → Đơn hàng (/sales, FR-088 22/12/2026) → Chờ giao
	// (/deliveries, đặc tả 004, giao-dien.md mục menu; anh Dũng duyệt sửa test 25/12/2026) → Khách
	// hàng (/customers) → Thầu (/contractors) (003 KH-01, anh Dũng duyệt sửa 24/12/2026) → Hàng hóa ▾ (anh
	// Dũng duyệt 21/12/2026 khi thêm mục Bán hàng đứng đầu).
	b.run(chromedp.Focus(chromedp.CSS(`.nav-logo`)), chromedp.KeyEvent(kb.Tab))
	b.waitJS("Tab tới Bán hàng", `document.activeElement && document.activeElement.getAttribute('href') === '/sell'`)
	b.run(chromedp.KeyEvent(kb.Tab))
	b.waitJS("Tab tới Đơn hàng", `document.activeElement && document.activeElement.getAttribute('href') === '/sales'`)
	b.run(chromedp.KeyEvent(kb.Tab))
	b.waitJS("Tab tới Chờ giao", `document.activeElement && document.activeElement.getAttribute('href') === '/deliveries'`)
	b.run(chromedp.KeyEvent(kb.Tab))
	b.waitJS("Tab tới Khách hàng", `document.activeElement && document.activeElement.getAttribute('href') === '/customers'`)
	b.run(chromedp.KeyEvent(kb.Tab))
	b.waitJS("Tab tới Thầu", `document.activeElement && document.activeElement.getAttribute('href') === '/contractors'`)
	b.run(chromedp.KeyEvent(kb.Tab))
	b.waitJS("Tab tới Hàng hóa", `document.activeElement === HH.querySelector('button')`)
	b.run(chromedp.KeyEvent(kb.Enter))
	b.waitJS("Enter mở danh sách", `HH.classList.contains('open') && HH.querySelector('button').getAttribute('aria-expanded') === 'true'`)
	b.run(chromedp.KeyEvent(kb.Escape))
	b.waitJS("Esc đóng, focus về nút", `!HH.classList.contains('open') && document.activeElement === HH.querySelector('button')`)
	// Bấm ra ngoài thì đóng.
	b.run(chromedp.Click(chromedp.CSS(`[data-nav-account] > button`)))
	b.waitJS("mở tài khoản", `document.querySelector('[data-nav-account]').classList.contains('open')`)
	b.run(chromedp.Click(chromedp.CSS(`main`)))
	b.waitJS("bấm ra ngoài thì đóng", `!document.querySelector('[data-nav-account]').classList.contains('open')`)
}

// Điện thoại (tiêu chí 4, review T082): còn ô logo, ảnh đại diện, ☰; ☰ mở danh sách đủ trang; Esc, bấm ra
// ngoài đóng; mở rồi rộng quá 600px thì danh sách ẩn.
func TestTrinhDuyet_MenuDienThoai(t *testing.T) {
	b := newBrowser(t, 360, 780, false, false)
	b.open("/products")
	b.exec(navJS)
	if !b.truthy(`N.visible('.nav-logo') && N.visible('.avatar') && N.visible('.nav-ham') && !N.visible('[data-nav-items]') && !N.visible('[data-nav-settings]')`) {
		t.Fatal("điện thoại: chỉ còn logo, ảnh đại diện, ☰")
	}
	b.run(chromedp.Click(chromedp.CSS(`.nav-ham`)))
	b.waitJS("☰ mở danh sách", `N.visible('#nav-drawer')`)
	for _, href := range []string{"/products", "/lists/categories", "/products/deleted", "/admin/login-log"} {
		if !b.truthy(fmt.Sprintf(`!!document.querySelector('#nav-drawer a[href=%q]')`, href)) {
			t.Errorf("danh sách ☰ thiếu %s", href)
		}
	}
	b.run(chromedp.KeyEvent(kb.Escape))
	b.waitJS("Esc đóng, focus về ☰", `!N.visible('#nav-drawer') && document.activeElement === document.querySelector('.nav-ham')`)
	b.run(chromedp.Click(chromedp.CSS(`.nav-ham`)))
	b.waitJS("mở lại", `N.visible('#nav-drawer')`)
	b.run(chromedp.Click(chromedp.CSS(`.list-pane`)))
	b.waitJS("bấm ra ngoài thì đóng", `!N.visible('#nav-drawer')`)
	b.run(chromedp.Click(chromedp.CSS(`.nav-ham`)))
	b.waitJS("mở lại lần nữa", `N.visible('#nav-drawer')`)
	b.run(chromedp.EmulateViewport(900, 780))
	b.waitJS("rộng quá 600px: danh sách ☰ ẩn, thanh menu hiện", `!N.visible('#nav-drawer') && N.visible('[data-nav-items]')`)
}

// watchSlow: yêu cầu chạy quá 20 giây thì ghi các phiên PostgreSQL đang chạy (chờ khóa gì, câu lệnh nào), để dò
// lỗi tìm hàng chờ ~150 giây chỉ gặp khi chạy cả bộ test (ghi 23/12/2026). Nối riêng, ngoài giao dịch test.
func watchSlow(t *testing.T, r *http.Request, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-time.After(20 * time.Second):
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Logf("CHẬM %s: không nối được để dò: %v", r.URL, err)
		return
	}
	defer c.Close(ctx)
	rows, err := c.Query(ctx, `SELECT pid, state, coalesce(wait_event_type,'')||':'||coalesce(wait_event,''),
		now()-xact_start, now()-query_start, pg_blocking_pids(pid)::text, left(regexp_replace(query, '\s+', ' ', 'g'), 300)
		FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND state <> 'idle'`)
	if err != nil {
		t.Logf("CHẬM %s: %v", r.URL, err)
		return
	}
	defer rows.Close()
	t.Logf("CHẬM %s quá 20 giây; các phiên đang chạy:", r.URL)
	for rows.Next() {
		var pid int
		var state, wait, block, q string
		var xa, qa time.Duration
		if err := rows.Scan(&pid, &state, &wait, &xa, &qa, &block, &q); err != nil {
			t.Logf("  lỗi đọc: %v", err)
			return
		}
		t.Logf("  pid=%d %s chờ=%s giao dịch=%v câu=%v bị chặn bởi=%s | %s", pid, state, wait, xa.Round(time.Second), qa.Round(time.Second), block, q)
	}
}
