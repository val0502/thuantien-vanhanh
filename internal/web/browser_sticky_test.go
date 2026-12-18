package web

import (
	"strings"
	"testing"
)

// Bảng danh sách hàng, tiêu chí 1, 2 (đợt A, T090): kéo xuống thì thanh tìm, nút và dòng tên cột vẫn ở
// trên; bảng rộng hơn chỗ thì kéo ngang được, cột Mã hàng đứng yên bên trái và không bị cột khác che.
func TestTrinhDuyet_DungYenKeoNgang(t *testing.T) {
	b := newBrowser(t, 1280, 900, true, false)
	b.open("/products?size=100")
	b.exec(`window.S = function () { return document.querySelector('#rows .table-scroll'); };
		// trên cùng: phần tử thấy được ở giữa ô el (không bị thứ khác che) có nằm trong el không.
		window.top_ = function (el) { var r = el.getBoundingClientRect(); var x = document.elementFromPoint(r.left + Math.min(r.width / 2, 30), r.top + r.height / 2); return !!x && (x === el || el.contains(x)); };`)
	if !b.truthy(`S()`) {
		t.Fatal("thiếu khung cuộn .table-scroll quanh bảng")
	}

	// Tiêu chí 1: kéo xuống cuối danh sách.
	b.exec(`S().scrollTop = S().scrollHeight`)
	b.waitJS("đã kéo xuống", `S().scrollTop > 1000`)
	if !b.truthy(`top_(document.querySelector('input[name=q]'))`) {
		t.Error("kéo xuống: ô tìm phải còn thấy ở trên")
	}
	if !b.truthy(`top_(document.querySelector('.list-pane .bar a[href="/catalog/export"]'))`) {
		t.Error("kéo xuống: nút Xuất Excel phải còn thấy")
	}
	if !b.truthy(`(function () { var th = document.querySelector('#rows thead th'), bar = document.querySelector('.list-pane .bar');
		var t = th.getBoundingClientRect().top, bb = bar.getBoundingClientRect().bottom; return t >= bb - 1 && t <= bb + 2 && top_(th); })()`) {
		t.Error("kéo xuống: dòng tên cột phải đứng ngay dưới thanh nút")
	}
	// Thanh trang vẫn thấy dưới bảng.
	if !b.truthy(`(function () { var p = document.querySelector('#rows .pager').getBoundingClientRect(); return p.bottom <= innerHeight + 1 && p.top > 0; })()`) {
		t.Error("thanh trang phải nằm trong màn hình")
	}

	// Tiêu chí 2: bảng rộng hơn chỗ (giả như bật nhiều cột) thì có thanh kéo ngang.
	b.exec(`S().scrollTop = 0; document.querySelector('#rows table').style.minWidth = '2600px'`)
	if !b.truthy(`S().scrollWidth > S().clientWidth`) {
		t.Fatal("bảng rộng phải kéo ngang được trong khung")
	}
	if !b.truthy(`document.documentElement.scrollWidth <= innerWidth`) {
		t.Error("kéo ngang trong khung bảng, không làm cả trang rộng ra")
	}
	b.exec(`S().scrollLeft = 900`)
	b.waitJS("đã kéo ngang", `S().scrollLeft >= 900`)
	ok := b.truthy(`(function () {
		var left = S().getBoundingClientRect().left;
		var th = document.querySelector('#rows thead th');
		var td = document.querySelector('#rows tr[data-row] > td');
		return Math.abs(th.getBoundingClientRect().left - left) <= 1 && Math.abs(td.getBoundingClientRect().left - left) <= 1 && top_(th) && top_(td);
	})()`)
	if !ok {
		t.Error("kéo ngang: cột Mã hàng (tên cột và ô) phải đứng yên bên trái, không bị che")
	}

	// Dòng đang mở (bấm dòng hàng): ô Mã hàng cùng màu nền với các ô khác của dòng.
	b.exec(`S().scrollLeft = 0; document.querySelector('#rows tr[data-row]').click()`)
	b.waitJS("dòng mở", `document.querySelector('#rows tr[data-row].open')`)
	if got := evalJS[string](b, `(function () { var c = document.querySelectorAll('#rows tr[data-row].open > td'); return getComputedStyle(c[0]).backgroundColor + ' | ' + getComputedStyle(c[1]).backgroundColor; })()`); !sameBg(got) {
		t.Errorf("dòng mở: nền ô mã khác ô bên cạnh: %s", got)
	}

	// Bật thật nhiều cột (T091): chữ trong ô không xuống dòng, mã hàng không gãy; bảng rộng ra và kéo
	// ngang được.
	b.exec(`fetch('/prefs/products', {method: 'POST', headers: {'Content-Type': 'application/x-www-form-urlencoded'},
		body: 'cols=1&col=image&col=name&col=category&col=brand&col=unit&col=old_code&col=barcode&col=attrs&col=weight&col=created&col=status&col=tags'})
		.then(function (r) { window.__luu = r.status; })`)
	b.waitJS("lưu cách bày", `window.__luu === 204`)
	b.open("/products?size=100")
	b.exec(`window.S = function () { return document.querySelector('#rows .table-scroll'); }`)
	if got := evalJS[string](b, `(function () { var bad = [].slice.call(document.querySelectorAll('#rows tr[data-row] .code')).filter(function (c) { return c.getClientRects().length > 1 || c.getBoundingClientRect().height > 24; }); return bad.length ? bad[0].textContent : ''; })()`); got != "" {
		t.Errorf("mã hàng bị xuống dòng: %s", got)
	}
	if !b.truthy(`S().scrollWidth > S().clientWidth`) {
		t.Error("nhiều cột: bảng phải rộng hơn khung và kéo ngang được")
	}

	// Độ rộng đã lưu được giữ đúng (tiêu chí 6), cả khi hẹp hơn chữ trong cột (chữ dài thì cắt "…").
	b.exec(`window.__luu = 0; fetch('/prefs/products', {method: 'POST', headers: {'Content-Type': 'application/x-www-form-urlencoded'},
		body: 'cols=1&col=name:120&col=category:300&col=unit'}).then(function (r) { window.__luu = r.status; })`)
	b.waitJS("lưu độ rộng", `window.__luu === 204`)
	b.open("/products?size=100")
	got := evalJS[string](b, `['name', 'category'].map(function (k) {
		var th = document.querySelector('#rows th[data-col="' + k + '"]'), td = document.querySelector('#rows tr[data-row] > td:nth-child(' + (th.cellIndex + 1) + ')');
		var pad = parseFloat(getComputedStyle(td).paddingLeft) + parseFloat(getComputedStyle(td).paddingRight);
		return Math.round(td.getBoundingClientRect().width - pad);
	}).join(' ')`)
	if got != "120 300" {
		t.Errorf("độ rộng cột Tên hàng, Nhóm (trừ lề): %s, muốn 120 300", got)
	}
}

func sameBg(pair string) bool {
	a, b, _ := strings.Cut(pair, " | ")
	return a == b
}
