// Trang Chờ giao (specs/004-giao-hang câu chuyện 2, 3; research R3, R4). Hỏi /deliveries/board?v= mỗi 5 giây,
// thay bảng khi có đổi (khung chi tiết, khung Gán người đang mở thì giữ). Bấm bước, lùi, gán người, Xe thu,
// liên ký, thu tiền gửi bằng fetch; máy chủ trả bảng mới (hoặc khung) để vẽ lại.
(function () {
  'use strict';
  var root = document.querySelector('[data-deliv]');
  if (!root) return;
  var layer = root.querySelector('[data-deliv-layer]');
  var status = root.querySelector('[data-deliv-status]');
  var openTrip = 0;   // chuyến đang mở khung chi tiết (0 = không)
  var busy = false;   // đang gửi một thao tác: thôi hỏi bảng lần này
  var POLL = 5000;

  function board() { return root.querySelector('[data-board]'); }
  function hhmm() { var d = new Date(); return ('0' + d.getHours()).slice(-2) + ':' + ('0' + d.getMinutes()).slice(-2); }
  function req(method, url, body) {
    return fetch(url, { method: method, body: body, headers: { 'HX-Request': 'true' }, credentials: 'same-origin' });
  }
  function toast(msg) {
    var t = document.createElement('div');
    t.className = 'deliv-toast';
    t.setAttribute('role', 'status');
    t.textContent = msg;
    document.body.appendChild(t);
    setTimeout(function () { t.remove(); }, 3500);
  }
  function online(ok) {
    status.classList.toggle('off', !ok);
    status.textContent = ok ? 'Tự làm mới khi máy khác đổi · ' + hhmm() : 'Mất mạng, đang thử lại…';
  }
  function setBoard(html) {
    var tmp = document.createElement('div');
    tmp.innerHTML = html;
    var nb = tmp.querySelector('[data-board]');
    if (!nb) return false;
    var y = window.scrollY;
    board().replaceWith(nb);
    window.scrollTo(0, y);
    return true;
  }
  function setLayer(html) { layer.innerHTML = html; var f = layer.querySelector('[data-close], input, select, button'); if (f) f.focus(); }
  function closeLayer() { layer.innerHTML = ''; openTrip = 0; }

  // poll: R3. 204 = chưa đổi.
  function poll() {
    if (busy || document.hidden) return;
    req('GET', '/deliveries/board?v=' + encodeURIComponent(board().dataset.v)).then(function (r) {
      if (r.status === 401) { location.href = '/login'; return; }
      online(r.ok);
      if (r.status === 200) return r.text().then(setBoard);
    }).catch(function () { online(false); });
  }
  setInterval(poll, POLL);
  document.addEventListener('visibilitychange', function () { if (!document.hidden) poll(); });

  function showDetail(trip, html) {
    openTrip = trip;
    if (html) { setLayer(html); return; }
    req('GET', '/deliveries/' + trip).then(function (r) { return r.text().then(function (t) { if (r.ok && openTrip === trip) setLayer(t); }); })
      .catch(function () { toast('Mất mạng, chưa mở được chuyến'); });
  }

  // act gửi một thao tác của chuyến trip. Trả lời: bảng (200, 409), khung Gán người (422), câu báo (422).
  function act(trip, url, body, after) {
    busy = true;
    return req('POST', url, body).then(function (r) {
      return r.text().then(function (html) {
        busy = false;
        online(true);
        if (r.status === 401) { location.href = '/login'; return; }
        if (r.status === 409) { setBoard(html); toast('Chuyến vừa đổi ở máy khác; bảng đã cập nhật'); if (openTrip) showDetail(openTrip); return; }
        if (r.status === 422 && /data-(assign|edit|notake)-form/.test(html)) { setLayer(html); return; }
        if (r.status === 422 && html.indexOf('data-trip-detail') >= 0) { setLayer(html); return; }
        if (!r.ok) {
          var tmp = document.createElement('div'); tmp.innerHTML = html;
          var m = tmp.querySelector('[data-deliv-msg]');
          toast(m ? m.textContent : 'Chưa lưu được (mã lỗi ' + r.status + ')');
          return;
        }
        if (html.indexOf('data-trip-detail') >= 0 && html.indexOf('data-board') < 0) { setLayer(html); poll(); return; }
        setBoard(html);
        if (after) after();
      });
    }).catch(function () { busy = false; online(false); toast('Mất mạng, chưa lưu được; thử lại khi có mạng'); });
  }

  function cardOf(el) { return el.closest('[data-trip]'); }

  root.addEventListener('click', function (e) {
    var b = e.target.closest('button, a');
    var card = cardOf(e.target);
    if (card && b && b.matches('[data-next]')) {
      e.stopPropagation();
      var f = new URLSearchParams({ from: card.dataset.seen, to: b.dataset.next });
      act(+card.dataset.trip, '/deliveries/' + card.dataset.trip + '/step', f);
      return;
    }
    if (card && b && b.matches('[data-undo]')) {
      act(+card.dataset.trip, '/deliveries/' + card.dataset.trip + '/undo', new URLSearchParams({ from: card.dataset.seen }));
      return;
    }
    var sheet = e.target.closest('[data-trip-detail]');
    var tid = card ? +card.dataset.trip : sheet ? +sheet.dataset.tripDetail : 0;
    // Sửa thông tin giao, Khách không lấy (câu chuyện 6): mở khung; không mở được (xe đã đi…) thì báo.
    if (tid && b && (b.matches('[data-edit]') || b.matches('[data-notake]'))) {
      e.stopPropagation();
      req('GET', '/deliveries/' + tid + (b.matches('[data-edit]') ? '/edit' : '/notake')).then(function (r) {
        return r.text().then(function (html) {
          if (r.ok) { setLayer(html); return; }
          var tmp = document.createElement('div'); tmp.innerHTML = html;
          var m = tmp.querySelector('[data-deliv-msg]');
          toast(m ? m.textContent : 'Chưa mở được (mã lỗi ' + r.status + ')');
          poll();
        });
      }).catch(function () { toast('Mất mạng, chưa mở được'); });
      return;
    }
    var pick = e.target.closest('[data-addr-picks] [data-a]');
    if (pick) {
      var ef = pick.closest('[data-edit-form]');
      ef.elements.address.value = pick.dataset.a;
      ef.elements.receiver.value = pick.dataset.r;
      ef.elements.phone.value = pick.dataset.p;
      return;
    }
    if (card && !b) { showDetail(+card.dataset.trip); return; }
    if (b && b.matches('[data-close]')) {
      if (e.target.closest('[data-dlg]') && openTrip) { showDetail(openTrip); return; } // Thôi ở Gán người: về chi tiết
      closeLayer();
      return;
    }
    if (e.target.matches('[data-back], [data-dlg]')) { if (e.target.matches('[data-dlg]') && openTrip) showDetail(openTrip); else closeLayer(); return; }
    if (sheet && b && b.matches('[data-assign]')) {
      req('GET', '/deliveries/' + sheet.dataset.tripDetail + '/assign').then(function (r) { return r.text().then(setLayer); });
      return;
    }
    if (sheet && b && b.matches('[data-sign]')) {
      var id = +sheet.dataset.tripDetail;
      act(id, '/deliveries/' + id + '/signed', new URLSearchParams(), function () { showDetail(id); });
    }
  });
  root.addEventListener('keydown', function (e) {
    if (e.key === 'Escape' && layer.innerHTML) {
      e.preventDefault();
      if (layer.querySelector('[data-dlg]') && openTrip) showDetail(openTrip); else closeLayer();
      return;
    }
    var card = e.target.matches && e.target.matches('[data-trip]') ? e.target : null;
    if (card && e.key === 'Enter') { e.preventDefault(); showDetail(+card.dataset.trip); }
  });
  root.addEventListener('change', function (e) {
    var f = e.target.closest('[data-assign-form]');
    if (f && e.target.name === 'method') {
      f.querySelector('[data-own]').hidden = e.target.value !== 'own';
      f.querySelector('[data-outside]').hidden = e.target.value !== 'outside';
    }
  });
  root.addEventListener('submit', function (e) {
    var f = e.target;
    var body = new URLSearchParams(new FormData(f));
    if (f.matches('[data-assign-form]')) {
      e.preventDefault();
      var id = +f.action.match(/deliveries\/(\d+)\/assign/)[1];
      act(id, f.getAttribute('action'), body, function () { if (openTrip) showDetail(openTrip); else closeLayer(); });
      return;
    }
    if (f.matches('[data-edit-form]') || f.matches('[data-notake-form]')) {
      e.preventDefault();
      var eid = +f.getAttribute('action').match(/deliveries\/(\d+)\//)[1];
      var gone = f.matches('[data-notake-form]');
      act(eid, f.getAttribute('action'), body, function () {
        if (gone) { closeLayer(); toast('Đã lập phiếu đổi trả, thẻ rời bảng'); } else if (openTrip) showDetail(openTrip); else closeLayer();
      });
      return;
    }
    var sheet = f.closest('[data-trip-detail]');
    if (sheet && (f.matches('[data-fee-form]') || f.matches('[data-pay-form]'))) {
      e.preventDefault();
      var tid = +sheet.dataset.tripDetail;
      act(tid, f.getAttribute('action'), body, function () { showDetail(tid); });
    }
  });
})();
