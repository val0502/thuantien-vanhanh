package web

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// reportBrowserData: hai đơn, hôm qua 500.000 và hôm nay 300.000.
func reportBrowserData(t *testing.T, b *browser) {
	t.Helper()
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		for _, x := range []struct {
			at  time.Time
			amt int64
		}{{time.Now().Add(-24 * time.Hour), 500000}, {time.Now(), 300000}} {
			p := x.amt
			if _, err := sales.Create(ctx, b.s.DB, u, x.at, sales.OrderInput{Cash: p,
				Lines: []sales.LineInput{{ProductID: productID(t, b.s, "NANO9-394"), Qty: units.MustDecimal("1"), Price: &p}}}); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// specs/010-bao-cao câu chuyện 2.6, 2.7, FR-1003, FR-1005 [QT-03]: đổi "Gộp theo" thì bảng, biểu đồ đổi ngay không bấm
// nút, đường dẫn mang lọc; biểu đồ hai cột mỗi kỳ; rê chuột hiện số của kỳ đó.
func TestTrinhDuyet_BaoCao_LoiNhuan(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	reportBrowserData(t, b)
	today := time.Now().In(vnZone)
	from := today.AddDate(0, 0, -6).Format("2006-01-02")
	b.open("/reports/profit?by=month&from=" + from + "&to=" + today.Format("2006-01-02"))
	bars := `document.querySelectorAll('.rp-svg rect.bar').length`
	b.waitJS("biểu đồ theo tháng: 1 hoặc 2 tháng, mỗi tháng 2 cột", bars+` >= 2 && `+bars+` <= 4 && `+bars+` % 2 === 0`)

	b.exec(`var s = document.querySelector('#rp-filter select[name=by]'); s.value = 'day'; s.dispatchEvent(new Event('change', {bubbles: true}))`)
	b.waitJS("đổi theo ngày: 7 ngày × 2 cột, đường dẫn có by=day",
		bars+` === 14 && location.search.indexOf('by=day') >= 0 && document.querySelectorAll('.rp-tbl tbody tr').length === 8`)

	// Rê chuột lên ngày hôm qua (vùng thứ 6 trong 7): hiện tên kỳ và doanh thu 500.000.
	b.exec(`var h = document.querySelectorAll('.rp-svg .hit')[5], r = h.getBoundingClientRect();
		h.dispatchEvent(new MouseEvent('mousemove', {bubbles: true, clientX: r.x + r.width / 2, clientY: r.y + 20}))`)
	b.waitJS("chú thích số khi rê chuột", `(function () { var t = document.querySelector('.rp-tip');
		return t && t.style.display !== 'none' && t.textContent.indexOf('Doanh thu 500.000') >= 0 &&
		t.textContent.indexOf('`+today.AddDate(0, 0, -1).Format("2/1")+`') === 0; })()`)
}

// Ảnh chụp các trang báo cáo, trang chính để so với bản vẽ 17 (specs/010-bao-cao T016). Chỉ chạy khi có biến
// SHOT_DIR; không kiểm gì, chỉ chụp.
func TestTrinhDuyet_BaoCao_AnhChup(t *testing.T) {
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		t.Skip("đặt SHOT_DIR để chụp ảnh")
	}
	b := newBrowser(t, 1366, 900, true, false)
	reportBrowserData(t, b)
	today := time.Now().In(vnZone)
	q := "?by=day&from=" + today.AddDate(0, 0, -13).Format("2006-01-02") + "&to=" + today.Format("2006-01-02")
	for _, p := range []struct{ path, name string }{
		{"/", "0-trang-chinh.png"},
		{"/reports/profit" + q, "1-loi-nhuan.png"},
		{"/reports/profit" + q + "&kh=le", "2-loi-nhuan-loc-khach.png"},
		{"/reports/by" + q + "&theo=product", "3-ban-hang-theo-mon.png"},
		{"/reports/by" + q + "&theo=product&sel=" + itoa(productID(t, b.s, "NANO9-394")) + ":0", "4-ban-hang-theo-mon-chon.png"},
		{"/reports/by" + q, "5-ban-hang-theo-thoi-gian.png"},
		{"/reports/expenses" + q, "6-chi-phi.png"},
		{"/reports/cash" + q, "7-so-quy.png"},
		{"/reports/debts", "8-cong-no.png"},
	} {
		b.open(p.path)
		b.waitJS("biểu đồ", `!!window.RPCharts`) // charts.js chạy sau khi trang tải xong: đã vẽ (trang có thể không có số)
		shotTo(t, b, dir)(p.name)
	}
}

// Ảnh trang chính bản rút gọn của thu ngân (chỉ khi có SHOT_DIR).
func TestTrinhDuyet_TrangChinh_AnhChupThuNgan(t *testing.T) {
	dir := os.Getenv("SHOT_DIR")
	if dir == "" {
		t.Skip("đặt SHOT_DIR để chụp ảnh")
	}
	b := newStaffBrowser(t)
	b.open("/")
	shotTo(t, b, dir)("0-trang-chinh-thu-ngan.png")
}

// shotTo chụp màn hình trình duyệt b vào dir/name.
func shotTo(t *testing.T, b *browser, dir string) func(string) {
	return func(name string) {
		buf, err := chromedp.Run(b.ctx, chromedp.CaptureScreenshot())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// specs/010-bao-cao câu chuyện 3.4–3.7, T8 [QT-03]: chưa chọn → thanh ngang; bấm 2 dòng → 2 đường, dòng sáng; bấm lại
// dòng đầu → còn 1 đường, giữ màu; chọn đủ 8, bấm dòng 9 → "Chọn tối đa 8"; đổi xem theo → bỏ chọn.
func TestTrinhDuyet_BaoCao_ChonDong(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.locked(func() {
		ctx, u := context.Background(), chuUser(t, b.s)
		rows, err := b.s.DB.Query(ctx, `SELECT id FROM products WHERE status = 'active' ORDER BY id LIMIT 9`)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		rows.Close()
		for i, id := range ids {
			p := int64(100000 + 10000*i)
			if _, err := sales.Create(ctx, b.s.DB, u, time.Now().Add(-time.Duration(i)*time.Hour), sales.OrderInput{Cash: p,
				Lines: []sales.LineInput{{ProductID: id, Qty: units.MustDecimal("1"), Price: &p}}}); err != nil {
				t.Fatal(err)
			}
		}
	})
	today := time.Now().In(vnZone)
	b.open("/reports/by?theo=product&by=day&from=" + today.AddDate(0, 0, -6).Format("2006-01-02") + "&to=" + today.Format("2006-01-02"))
	b.waitJS("thanh ngang 9 món", `document.querySelectorAll('.rp-svg rect.hbar').length === 9`)
	pick := func(i int) {
		b.exec(`window.K = window.K || []; var r = document.querySelectorAll('tr.pick')[` + itoa(int64(i)) + `]; K.push(r.dataset.key); r.click()`)
	}
	lines := `document.querySelectorAll('.rp-svg path.line').length`
	pick(0)
	b.waitJS("1 đường, dòng sáng", lines+` === 1 && document.querySelectorAll('tr.pick.on').length === 1 && location.search.indexOf('sel=') >= 0`)
	pick(1)
	b.waitJS("2 đường", lines+` === 2 && document.querySelectorAll('tr.pick.on').length === 2`)
	b.exec(`document.querySelector('tr.pick[data-key="' + K[0] + '"]').click()`)
	b.waitJS("bỏ dòng đầu: 1 đường, dòng còn lại giữ màu 2", lines+` === 1 && document.querySelector('tr.pick[data-key="' + K[1] + '"] .sw-1') && document.querySelectorAll('tr.pick.on').length === 1`)
	for want := 2; want <= 8; want++ {
		b.exec(`var r = [].filter.call(document.querySelectorAll('tr.pick'), function (x) { return !x.classList.contains('on'); })[0]; r.click()`)
		b.waitJS("chọn thêm", `document.querySelectorAll('tr.pick.on').length === `+itoa(int64(want)))
	}
	b.exec(`[].filter.call(document.querySelectorAll('tr.pick'), function (x) { return !x.classList.contains('on'); })[0].click()`)
	b.waitJS("dòng 9: báo, vẫn 8", `(function () { var a = document.querySelector('#rp-body [role=alert]');
		return a && a.textContent.indexOf('Chọn tối đa 8') >= 0 && document.querySelectorAll('tr.pick.on').length === 8 && `+lines+` === 8; })()`)
	b.exec(`[].filter.call(document.querySelectorAll('.seg2 a'), function (a) { return a.textContent === 'Khách'; })[0].click()`)
	b.waitJS("đổi xem theo: bỏ chọn", `location.search.indexOf('theo=customer') >= 0 && location.search.indexOf('sel=') < 0 &&
		document.querySelectorAll('tr.pick.on').length === 0 && document.querySelectorAll('.rp-svg rect.hbar').length >= 1`)
}

// specs/010-bao-cao câu chuyện 1.1, 1.3 [QT-03]: trang chính có biểu đồ 14 ngày (2 cột mỗi ngày); bấm "Tháng này" thì
// số đổi sang tháng, có lợi nhuận tạm tính.
func TestTrinhDuyet_TrangChinh(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	reportBrowserData(t, b)
	b.open("/")
	b.waitJS("biểu đồ 14 ngày", `document.querySelectorAll('.rp-svg rect.bar').length === 28`)
	if b.truthy(`document.body.textContent.indexOf('Lợi nhuận tạm tính') >= 0`) {
		t.Error("hôm nay không có lợi nhuận tạm tính")
	}
	b.load(chromedp.Click(chromedp.CSS(`.seg2 a[href="/?k=month"]`)))
	b.waitJS("tháng này", `location.search === '?k=month' && document.querySelector('[data-kpi="profit"]') &&
		document.querySelector('.seg2 a.on').textContent === 'Tháng này'`)
}

// Biểu đồ nhận dữ liệu rỗng (Go gửi slice rỗng là null) không làm hỏng script: các biểu đồ khác trên trang vẫn vẽ.
func TestTrinhDuyet_BieuDo_DuLieuRong(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	b.open("/reports/expenses")
	b.waitJS("charts.js", `!!window.RPCharts`)
	b.waitJS("vẽ dữ liệu null", `(function () {
		var box = document.createElement('div');
		box.className = 'rp-chart';
		box.innerHTML = '<svg class="rp-svg" viewBox="0 0 1000 200"></svg><script type="application/json" data-chart>' +
			'{"kind":"hbars","labels":null,"series":[{"name":"x","values":null}]}</' + 'script>';
		var box2 = box.cloneNode(true);
		box2.querySelector('script').textContent = '{"kind":"cols","labels":["a"],"series":null}';
		var box3 = box.cloneNode(true);
		box3.querySelector('script').textContent = '{"kind":"lines","labels":["a","b"],"series":[{"name":"y","values":[1,2]}]}';
		document.body.append(box, box2, box3);
		try { window.RPCharts.draw(document.body); } catch (e) { return false; }
		return box3.querySelectorAll('path.line').length === 1;
	})()`)
}

// Review 010 [QT-03]: swap htmx ở chỗ khác không vẽ lại biểu đồ đang có; biểu đồ có dữ liệu mới thì vẽ lại.
func TestTrinhDuyet_BieuDo_KhongVeLaiKhiSwapKhac(t *testing.T) {
	b := newBrowser(t, 1366, 900, true, false)
	reportBrowserData(t, b)
	b.open("/")
	b.waitJS("biểu đồ 14 ngày", `document.querySelectorAll('.rp-svg rect.bar').length === 28`)
	b.waitJS("swap chỗ khác giữ nguyên hình", `(function () {
		document.querySelector('.rp-svg rect.bar').setAttribute('data-giu', '1');
		document.body.dispatchEvent(new CustomEvent('htmx:afterSettle', { bubbles: true }));
		return !!document.querySelector('.rp-svg rect.bar[data-giu]');
	})()`)
	b.waitJS("dữ liệu mới thì vẽ lại", `(function () {
		var el = document.querySelector('script[data-chart]'), d = JSON.parse(el.textContent);
		d.labels = d.labels.slice(0, 1);
		d.series.forEach(function (s) { s.values = s.values.slice(0, 1); });
		el.textContent = JSON.stringify(d);
		document.body.dispatchEvent(new CustomEvent('htmx:afterSettle', { bubbles: true }));
		return !document.querySelector('.rp-svg rect.bar[data-giu]') && el.closest('.rp-chart').querySelectorAll('rect.bar').length === 2;
	})()`)
}
