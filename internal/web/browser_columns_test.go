package web

import (
	"math"
	"testing"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// Bảng danh sách hàng đợt B, phần trình duyệt (T092): nút "Cột ▾", kéo tên cột đổi chỗ, kéo mép đổi độ
// rộng (spec.md tiêu chí 4, 5, 6; giao-dien.md "Bảng danh sách" mục 4, 5, 6).

const colJS = `
window.C = {
  heads: function () { return [].slice.call(document.querySelectorAll('#rows thead th[data-col]')).map(function (th) { return th.dataset.col; }).join(' '); },
  th: function (k) { return document.querySelector('#rows thead th[data-col="' + k + '"]'); },
  menu: function () { return document.querySelector('[data-colmenu]'); },
  box: function (k) { return C.menu().querySelector('input[value="' + k + '"]'); },
  idle: function () { return !document.querySelector('.htmx-request, .htmx-swapping, .htmx-settling') && !document.documentElement.hasAttribute('data-cols-saving'); },
  rect: function (el) { var r = el.getBoundingClientRect(); return [r.left, r.top, r.width, r.height]; }
};`

// rect trả [left, top, width, height] của phần tử (biểu thức JS) trong khung nhìn.
func (b *browser) rect(expr string) [4]float64 {
	b.t.Helper()
	v := evalJS[[]float64](b, "C.rect("+expr+")")
	if len(v) != 4 {
		b.t.Fatalf("rect %s: %v", expr, v)
	}
	return [4]float64{v[0], v[1], v[2], v[3]}
}

// held: chuột trái đang giữ (cho sự kiện di chuột khi kéo).
func held(p *input.DispatchMouseEventParams) {
	p.Button = input.MouseButtonLeft
	p.Buttons = 1
}

// drag giữ chuột trái ở điểm đầu, đi qua các điểm sau (mỗi điểm vài bước nhỏ như tay người), bấm Esc
// trước khi thả nếu esc, rồi thả ở điểm cuối.
func (b *browser) drag(esc bool, pts ...[2]float64) {
	b.t.Helper()
	acts := []chromedp.Action[chromedp.Void]{chromedp.MouseEvent(chromedp.MousePressed, pts[0][0], pts[0][1], chromedp.ButtonLeft, chromedp.ClickCount(1))}
	for i := 1; i < len(pts); i++ {
		const steps = 4
		for s := 1; s <= steps; s++ {
			x := pts[i-1][0] + (pts[i][0]-pts[i-1][0])*float64(s)/steps
			y := pts[i-1][1] + (pts[i][1]-pts[i-1][1])*float64(s)/steps
			acts = append(acts, chromedp.MouseEvent(chromedp.MouseMoved, x, y, held))
		}
	}
	b.run(acts...)
	if esc {
		b.run(chromedp.KeyEvent(kb.Escape))
	}
	last := pts[len(pts)-1]
	b.run(chromedp.MouseEvent(chromedp.MouseReleased, last[0], last[1], chromedp.ButtonLeft, chromedp.ClickCount(1)))
}

// settle chờ htmx và lượt lưu cách bày xong, thêm một chút cho chắc không còn gì gửi đi.
func (b *browser) settle() {
	b.t.Helper()
	time.Sleep(250 * time.Millisecond)
	b.waitJS("bảng nạp xong", `C.idle()`)
}

// Tiêu chí 4: bật Thương hiệu, tắt Ảnh trong "Cột ▾" thì bảng đổi ngay, mở lại vẫn thế; "Về mặc định";
// không tắt được Mã hàng. Đổi cột không làm về trang 1 (không phải đổi lọc).
func TestTrinhDuyet_ChonCot(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products?page=2")
	// __loc: các lượt nạp bảng do đổi lọc (change, input); đổi cột không được gây lượt nào.
	b.exec(colJS + `;window.__same = 1; window.__loc = [];
		document.body.addEventListener('htmx:configRequest', function (e) { var ev = e.detail.triggeringEvent; if (ev && (ev.type === 'change' || ev.type === 'input')) { __loc.push(e.detail.path); } });`)
	const def = "code image name category unit tags"
	if got := evalJS[string](b, `C.heads()`); got != def {
		t.Fatalf("mặc định: %q", got)
	}
	if !b.truthy(`C.menu()`) {
		t.Fatal(`thiếu nút "Cột ▾"`)
	}
	if got := evalJS[string](b, `C.menu().querySelector('summary').textContent.trim()`); got != "Cột ▾" {
		t.Errorf("tên nút: %q", got)
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] > summary`)))
	b.waitJS("menu cột mở", `C.menu().open`)
	if got := evalJS[string](b, `[].slice.call(C.menu().querySelectorAll('h4')).map(function (h) { return h.textContent; }).join('|')`); got != "Cơ bản|Mã|Thuộc tính|Khác|Bán hàng|Kho" { // 005: nhóm Bán hàng (cột Đang đặt); 006: nhóm Kho (Tồn, Giá vốn, Kiểm lần cuối)
		t.Errorf("nhóm cột: %q", got)
	}
	if !b.truthy(`(function () { var x = C.box('code'); return x && x.checked && x.disabled && x.closest('label').textContent.indexOf('luôn hiện') >= 0; })()`) {
		t.Error("Mã hàng: ô tick mờ, ghi luôn hiện, không bỏ được")
	}
	if !b.truthy(`C.box('image').checked && !C.box('brand').checked && C.menu().querySelector('input[value^="attr:"]')`) {
		t.Error("ô tick phải theo cột đang hiện; có cột cho từng thuộc tính")
	}

	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="brand"]`)))
	b.waitJS("bật Thương hiệu", `C.heads() === 'code image name category unit tags brand'`)
	b.settle()
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="image"]`)))
	b.waitJS("tắt Ảnh", `C.heads() === 'code name category unit tags brand'`)
	b.settle()
	if !b.truthy(`window.__same === 1 && C.menu().open`) {
		t.Error("bảng phải đổi tại chỗ, menu vẫn mở để chọn tiếp")
	}
	if !b.truthy(`new URLSearchParams(location.search).get('page') === '2' && document.querySelector('.pg .cur').textContent === '2'`) {
		t.Error("đổi cột không làm về trang 1")
	}
	if got := evalJS[[]string](b, `__loc`); len(got) != 0 {
		t.Errorf("đổi cột không phải đổi lọc, không được nạp bảng như đổi lọc: %v", got)
	}
	// Tick liên tiếp thật nhanh (bảng chưa kịp nạp lại): không mất lần nào (review T092).
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="barcode"]`)), chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="old_code"]`)),
		chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="barcode"]`)), chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="weight"]`)))
	b.waitJS("tick nhanh 4 lần", `C.heads() === 'code name category unit tags brand old_code weight'`)
	b.settle()
	if got := evalJS[string](b, `C.heads()`); got != "code name category unit tags brand old_code weight" {
		t.Fatalf("tick nhanh: %q", got)
	}
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="old_code"]`)), chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="weight"]`)))
	b.waitJS("bỏ 2 cột vừa bật", `C.heads() === 'code name category unit tags brand'`)
	b.settle()
	// Bấm ra ngoài thì đóng; Esc cũng đóng.
	b.run(chromedp.Click(chromedp.CSS(`input[name=q]`)))
	b.waitJS("bấm ra ngoài đóng menu", `!C.menu().open`)
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] > summary`)))
	b.waitJS("mở lại", `C.menu().open`)
	b.run(chromedp.KeyEvent(kb.Escape))
	b.waitJS("Esc đóng menu", `!C.menu().open`)

	// Mở lại trang: vẫn thế.
	b.open("/products")
	b.exec(colJS)
	if got := evalJS[string](b, `C.heads()`); got != "code name category unit tags brand" {
		t.Fatalf("mở lại: %q", got)
	}
	if !b.truthy(`!C.box('image').checked && C.box('brand').checked`) {
		t.Error("mở lại: ô tick phải theo cách bày đã lưu")
	}

	// Về mặc định.
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] > summary`)))
	b.waitJS("menu cột mở", `C.menu().open`)
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] [data-cols-reset]`)))
	b.waitJS("về mặc định", `C.heads() === '`+def+`'`)
	b.settle()
	if !b.truthy(`C.box('image').checked && !C.box('brand').checked && location.pathname === '/products'`) {
		t.Error("về mặc định: ô tick phải về như ban đầu")
	}
	b.open("/products")
	b.exec(colJS)
	if got := evalJS[string](b, `C.heads()`); got != def {
		t.Fatalf("về mặc định rồi mở lại: %q", got)
	}
}

// Tiêu chí 5: kéo tên cột Ảnh qua quá nửa cột Tên hàng rồi thả trên các dòng thì Ảnh đứng sau Tên hàng;
// nhích 3px, chưa qua nửa cột kế bên, Esc khi đang kéo: không đổi.
func TestTrinhDuyet_KeoDoiChoCot(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(colJS)
	const def = "code image name category unit tags"
	img := b.rect(`C.th('image')`)
	name := b.rect(`C.th('name')`)
	start := [2]float64{img[0] + img[2]/2, img[1] + img[3]/2}
	y := start[1]

	// Nhích 3px: chưa bắt đầu kéo (không vạch xanh, không bản mờ); thả ra không đổi.
	b.run(chromedp.MouseEvent(chromedp.MousePressed, start[0], start[1], chromedp.ButtonLeft, chromedp.ClickCount(1)),
		chromedp.MouseEvent(chromedp.MouseMoved, start[0]+3, y, held))
	if b.truthy(`document.body.classList.contains('dragging') || document.querySelector('.col-ghost')`) {
		t.Error("nhích 3px không được bắt đầu kéo")
	}
	b.run(chromedp.MouseEvent(chromedp.MouseReleased, start[0]+3, y, chromedp.ButtonLeft, chromedp.ClickCount(1)))
	b.settle()
	if got := evalJS[string](b, `C.heads()`); got != def {
		t.Fatalf("nhích 3px: %q", got)
	}

	// Chưa qua nửa cột Tên hàng.
	b.drag(false, start, [2]float64{name[0] + name[2]*0.4, y})
	b.settle()
	if got := evalJS[string](b, `C.heads()`); got != def {
		t.Fatalf("chưa qua nửa cột kế bên: %q", got)
	}

	// Esc khi đang kéo: vạch xanh đang hiện thì tắt, không đổi.
	past := [2]float64{name[0] + name[2]*0.7, y}
	b.run(chromedp.MouseEvent(chromedp.MousePressed, start[0], start[1], chromedp.ButtonLeft, chromedp.ClickCount(1)),
		chromedp.MouseEvent(chromedp.MouseMoved, start[0]+10, y, held),
		chromedp.MouseEvent(chromedp.MouseMoved, past[0], past[1], held))
	if !b.truthy(`(function () { var l = document.querySelector('.dropline'); return l && getComputedStyle(l).display !== 'none' && C.th('image').classList.contains('lifted') && document.querySelector('.col-ghost'); })()`) {
		t.Error("đang kéo: phải có vạch xanh, bản mờ theo chuột, cột gốc mờ đi")
	}
	if got := evalJS[float64](b, `document.querySelector('.dropline').getBoundingClientRect().left`); got < name[0]+name[2]-3 || got > name[0]+name[2]+3 {
		t.Errorf("vạch xanh ở x=%v, muốn ngay sau cột Tên hàng (%v)", got, name[0]+name[2])
	}
	b.run(chromedp.KeyEvent(kb.Escape), chromedp.MouseEvent(chromedp.MouseReleased, past[0], past[1], chromedp.ButtonLeft, chromedp.ClickCount(1)))
	b.settle()
	if got := evalJS[string](b, `C.heads()`); got != def {
		t.Fatalf("Esc: %q", got)
	}
	if b.truthy(`(function () { var l = document.querySelector('.dropline'); return (l && getComputedStyle(l).display !== 'none') || document.querySelector('.col-ghost') || document.body.classList.contains('dragging'); })()`) {
		t.Error("Esc: phải dọn vạch xanh, bản mờ")
	}

	// Kéo qua quá nửa cột Tên hàng rồi thả trên các dòng (thấp hơn dòng tên cột).
	row := b.rect(`document.querySelectorAll('#rows tr[data-row]')[5]`)
	b.drag(false, start, past, [2]float64{past[0], row[1] + row[3]/2})
	b.waitJS("Ảnh đứng sau Tên hàng", `C.heads() === 'code name image category unit tags'`)
	b.settle()
	b.open("/products")
	b.exec(colJS)
	if got := evalJS[string](b, `C.heads()`); got != "code name image category unit tags" {
		t.Fatalf("mở lại: %q", got)
	}

	// Thả ở cuối bảng (quá nửa cột cuối): cột về cuối. Mã hàng không kéo được.
	name = b.rect(`C.th('name')`)
	tags := b.rect(`C.th('tags')`)
	b.drag(false, [2]float64{name[0] + name[2]/2, name[1] + name[3]/2}, [2]float64{tags[0] + tags[2]*0.8, tags[1] + tags[3]/2})
	b.waitJS("Tên hàng về cuối", `C.heads() === 'code image category unit tags name'`)
	b.settle()
	code := b.rect(`C.th('code')`)
	b.drag(false, [2]float64{code[0] + code[2]/2, code[1] + code[3]/2}, [2]float64{tags[0] + tags[2]*0.8, tags[1] + tags[3]/2})
	b.settle()
	if got := evalJS[string](b, `C.heads()`); got != "code image category unit tags name" {
		t.Fatalf("Mã hàng không được kéo: %q", got)
	}
}

// Tiêu chí 6: kéo mép phải tên cột Nhóm cho rộng 300px thì lần sau mở vẫn 300px; tối thiểu 50px.
func TestTrinhDuyet_KeoDoRongCot(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(colJS + `;window.W = function (k) { var th = C.th(k), cs = getComputedStyle(th); return th.getBoundingClientRect().width - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight); };
		window.TD = function (k) { var th = C.th(k), td = document.querySelector('#rows tr[data-row] > td:nth-child(' + (th.cellIndex + 1) + ')'), cs = getComputedStyle(td);
			return Math.round(td.getBoundingClientRect().width - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight)); };`)
	if b.truthy(`C.th('code').querySelector('.rz')`) {
		t.Error("Mã hàng không có chỗ kéo độ rộng (không lưu được)")
	}
	if !b.truthy(`C.th('category').querySelector('.rz')`) {
		t.Fatal("thiếu chỗ kéo độ rộng ở mép phải tên cột")
	}
	rz := b.rect(`C.th('category').querySelector('.rz')`)
	if rz[2] < 6 || rz[2] > 8 {
		t.Errorf("vùng kéo rộng %vpx, muốn 7px", rz[2])
	}
	w0 := evalJS[float64](b, `W('category')`)
	// Điểm nguyên: trình duyệt có thể làm tròn tọa độ chuột; w0 + dx lệch 300 dưới 0,5px.
	x, y := math.Round(rz[0]+rz[2]/2), math.Round(rz[1]+rz[3]/2)
	b.drag(false, [2]float64{x, y}, [2]float64{x + math.Round(300-w0), y + 40})
	b.waitJS("bảng nạp lại với độ rộng mới", `C.th('category').dataset.w === '300'`)
	b.settle()
	if got := evalJS[float64](b, `TD('category')`); got != 300 {
		t.Errorf("sau khi kéo: cột Nhóm rộng %v, muốn 300", got)
	}
	if got := evalJS[string](b, `C.heads()`); got != "code image name category unit tags" {
		t.Errorf("kéo độ rộng không đổi thứ tự cột: %q", got)
	}
	b.open("/products")
	b.exec(colJS + `;window.TD = function (k) { var th = C.th(k), td = document.querySelector('#rows tr[data-row] > td:nth-child(' + (th.cellIndex + 1) + ')'), cs = getComputedStyle(td);
			return Math.round(td.getBoundingClientRect().width - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight)); };`)
	if got := evalJS[float64](b, `TD('category')`); got != 300 {
		t.Errorf("mở lại: cột Nhóm rộng %v, muốn 300", got)
	}

	// Kéo hẹp quá mức: dừng ở 50px.
	rz = b.rect(`C.th('name').querySelector('.rz')`)
	x, y = rz[0]+rz[2]/2, rz[1]+rz[3]/2
	b.drag(false, [2]float64{x, y}, [2]float64{x - 600, y})
	b.waitJS("Tên hàng 50px", `C.th('name').dataset.w === '50'`)
	b.settle()
	if got := evalJS[float64](b, `TD('name')`); got != 50 {
		t.Errorf("tối thiểu: cột Tên hàng rộng %v, muốn 50", got)
	}
	if got := evalJS[float64](b, `TD('category')`); got != 300 {
		t.Errorf("đổi cột khác thì cột Nhóm vẫn 300: %v", got)
	}
}

// Review T090: bảng rộng hơn chỗ, kéo ngang thì phần chi tiết mở dưới dòng hàng và chữ dòng nhóm vẫn
// thấy (không trôi theo); ô chi tiết trải hết bảng dù bật bao nhiêu cột.
func TestTrinhDuyet_ChiTietKhiKeoNgang(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(`fetch('/prefs/products', {method: 'POST', headers: {'Content-Type': 'application/x-www-form-urlencoded'},
		body: 'cols=1&col=image&col=name&col=category&col=brand&col=unit&col=old_code&col=barcode&col=attrs&col=weight&col=created&col=status&col=tags'})
		.then(function (r) { window.__luu = r.status; })`)
	b.waitJS("lưu cách bày", `window.__luu === 204`)
	b.open("/products?size=100")
	b.exec(colJS + `;window.S = function () { return document.querySelector('#rows .table-scroll'); }`)
	if !b.truthy(`S().scrollWidth > S().clientWidth + 300`) {
		t.Fatal("bảng phải rộng hơn khung")
	}
	if !b.truthy(`document.querySelector('#rows tr.group')`) {
		t.Fatal("trang đầu phải có dòng nhóm cùng loại")
	}
	b.exec(`document.querySelector('#rows tr[data-row]').click()`)
	b.waitJS("mở chi tiết", `document.querySelector('#rows tr.detail .tabs')`)
	if !b.truthy(`(function () { var td = document.querySelector('#rows tr.detail > td'), tb = document.querySelector('#rows table'); return td.getBoundingClientRect().width >= tb.getBoundingClientRect().width - 1; })()`) {
		t.Error("ô chi tiết phải trải hết bề ngang bảng")
	}
	b.exec(`S().scrollLeft = 900`)
	b.waitJS("đã kéo ngang", `S().scrollLeft >= 900`)
	time.Sleep(100 * time.Millisecond)
	// Hai thứ phải nằm trong khung đang thấy: dải tab của phần chi tiết, chữ tên nhóm (đầu dòng nhóm).
	got := evalJS[string](b, `(function () {
		var s = S().getBoundingClientRect(), out = [];
		var tabs = document.querySelector('#rows tr.detail .tabs').getBoundingClientRect();
		if (tabs.left < s.left - 1 || tabs.left > s.left + 80 || tabs.right > s.right + 1) out.push('tab ' + Math.round(tabs.left) + '..' + Math.round(tabs.right));
		var td = document.querySelector('#rows tr.group > td'), w = document.createTreeWalker(td, NodeFilter.SHOW_TEXT), n;
		while ((n = w.nextNode()) && !n.textContent.trim()) {}
		var r = document.createRange(); r.selectNodeContents(n); var g = r.getBoundingClientRect();
		if (g.left < s.left - 1 || g.left > s.left + 80) out.push('nhóm ' + Math.round(g.left));
		return out.join(', ') + (out.length ? ' (khung ' + Math.round(s.left) + '..' + Math.round(s.right) + ')' : '');
	})()`)
	if got != "" {
		t.Errorf("kéo ngang: phần chi tiết, dòng nhóm phải còn thấy: %s", got)
	}
}

// Review T092 (lỗi thấy khi chạy cả bộ test, 17/12/2026): tick cột tiếp theo đúng lúc bảng đang nạp lại sau
// lượt lưu trước (lượt lưu đã xong, bảng chưa thay) không được mất cột vừa bật.
func TestTrinhDuyet_ChonCotKhiDangNap(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products")
	b.exec(colJS + `;window.__next = ['old_code', 'weight'];
		document.body.addEventListener('htmx:beforeRequest', function (e) {
			var ev = e.detail.requestConfig && e.detail.requestConfig.triggeringEvent;
			if (ev && ev.type === 'cols-changed' && __next.length) { C.box(__next.shift()).click(); }
		});`)
	b.run(chromedp.Click(chromedp.CSS(`[data-colmenu] > summary`)), chromedp.Click(chromedp.CSS(`[data-colmenu] input[value="barcode"]`)))
	b.waitJS("bật 3 cột", `!__next.length && C.heads() === 'code image name category unit tags barcode old_code weight'`)
	b.settle()
	if got := evalJS[string](b, `C.heads()`); got != "code image name category unit tags barcode old_code weight" {
		t.Fatalf("tick khi bảng đang nạp: %q", got)
	}
}
