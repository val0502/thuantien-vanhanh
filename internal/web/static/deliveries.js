// Trang Chờ giao (specs/004-giao-hang câu chuyện 2, 3, 8; research R3, R4). Hỏi /deliveries/board?v= mỗi 5 giây,
// thay bảng khi có đổi (khung đang mở thì giữ). Bấm bước, lùi, Xe thu, liên ký, thu tiền gửi bằng fetch; máy chủ
// trả bảng mới (hoặc khung) để vẽ lại. Khung chi tiết: nút ở đáy, khối Người đi giao lưu ngay khi đổi. Kéo thả thẻ
// giữa các cột bằng chuột (quyết định 33).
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
  // setLayer vẽ khung; keep: tên ô đang gõ trong khối Người đi giao (giữ con trỏ khi lưu xong vẽ lại).
  // Đang nhấn chuột trong khung: chưa vẽ lại (vẽ lại giữa lúc nhấn và nhả thì mất cú bấm); nhả chuột thì vẽ.
  var mouseDown = false, heldLayer = null;
  layer.addEventListener('mousedown', function () { mouseDown = true; });
  document.addEventListener('mouseup', function () {
    mouseDown = false;
    setTimeout(function () { if (heldLayer && !mouseDown) { var h = heldLayer; heldLayer = null; setLayer(h[0], h[1]); } }, 0);
  });
  function setLayer(html, keep) {
    if (mouseDown) { heldLayer = [html, keep]; return; }
    heldLayer = null;
    var was = layer.querySelector('[data-trip-detail]');
    var scroll = was && was.querySelector('.sh-body').scrollTop;
    layer.innerHTML = html;
    var sh = layer.querySelector('[data-trip-detail]');
    if (was && sh) { sh.classList.add('still'); sh.querySelector('.sh-body').scrollTop = scroll; } // vẽ lại: không trượt lại, giữ chỗ cuộn
    var f = (keep && layer.querySelector('[data-crew-form] [name="' + keep + '"]')) || layer.querySelector('[autofocus]') ||
      layer.querySelector('[data-close], input, select, button');
    if (f) f.focus();
    var sv = layer.querySelector('[data-saved]');
    if (sv) setTimeout(function () { sv.classList.remove('show'); }, 1500);
  }
  function closeLayer() { layer.innerHTML = ''; openTrip = 0; }

  // poll: R3. 204 = chưa đổi.
  function poll() {
    if (busy || drag || document.hidden) return; // đang gửi, đang kéo: thôi thay bảng lần này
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

  // act gửi một thao tác của chuyến trip. Trả lời: bảng (200, 409), khung chi tiết (200, 422), khung Sửa (422),
  // câu báo (422).
  // stale(): kết quả này đã cũ (có lần lưu mới hơn đang chờ gửi), bỏ, không vẽ.
  function act(trip, url, body, after, keep, stale) {
    busy = true;
    return req('POST', url, body).then(function (r) {
      return r.text().then(function (html) {
        busy = false;
        if (stale && stale()) return;
        online(true);
        if (r.status === 401) { location.href = '/login'; return; }
        if (r.status === 409) { setBoard(html); toast('Chuyến vừa đổi ở máy khác; bảng đã cập nhật'); if (openTrip) showDetail(openTrip); return; }
        if (r.status === 422 && /data-(edit|notake)-form/.test(html)) { setLayer(html); return; }
        if (r.status === 422 && html.indexOf('data-trip-detail') >= 0) { openTrip = trip; setLayer(html, keep); return; }
        if (!r.ok) {
          var tmp = document.createElement('div'); tmp.innerHTML = html;
          var m = tmp.querySelector('[data-deliv-msg]');
          toast(m ? m.textContent : 'Chưa lưu được (mã lỗi ' + r.status + ')');
          return;
        }
        if (html.indexOf('data-trip-detail') >= 0 && html.indexOf('data-board') < 0) { setLayer(html, keep); poll(); return; }
        setBoard(html);
        if (after) after();
      });
    }).catch(function () { busy = false; online(false); toast('Mất mạng, chưa lưu được; thử lại khi có mạng'); });
  }

  function cardOf(el) { return el.closest('[data-trip]'); }

  root.addEventListener('click', function (e) {
    var b = e.target.closest('button, a');
    var card = cardOf(e.target);
    var sheet = e.target.closest('[data-trip-detail]');
    // Nút bước, Lùi ở thẻ hay ở đáy khung chi tiết (khung vẫn mở, vẽ lại theo bước mới: tiêu chí 8.3).
    var host = card || sheet;
    if (host && b && (b.matches('[data-next]') || b.matches('[data-undo]'))) {
      e.stopPropagation();
      if (sheet && crewBusy) { // khối Người đi giao đang lưu: lưu xong mới bấm (không thì Xe đi báo thiếu người)
        var sel = b.matches('[data-next]') ? '[data-next="' + b.dataset.next + '"]' : '[data-undo]';
        crewThen = function () { var nb = layer.querySelector('[data-sheet-foot] ' + sel); if (nb) nb.click(); };
        return;
      }
      var hid = +(card ? card.dataset.trip : sheet.dataset.tripDetail);
      var next = b.matches('[data-next]');
      var body = new URLSearchParams(next ? { from: host.dataset.seen, to: b.dataset.next } : { from: host.dataset.seen });
      act(hid, '/deliveries/' + hid + (next ? '/step' : '/undo'), body, sheet ? function () { showDetail(hid); } : null);
      return;
    }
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
    if (sheet && b && b.matches('[data-sign]')) {
      var id = +sheet.dataset.tripDetail;
      act(id, '/deliveries/' + id + '/signed', new URLSearchParams(), function () { showDetail(id); });
    }
  });
  document.addEventListener('keydown', function (e) { // cả trang: Enter, Esc khi con trỏ không ở trong khung
    if (e.key === 'Escape' && layer.innerHTML) {
      e.preventDefault();
      if (layer.querySelector('[data-dlg]') && openTrip) showDetail(openTrip); else closeLayer();
      return;
    }
    var card = e.target.matches && e.target.matches('[data-trip]') ? e.target : null;
    if (card && e.key === 'Enter') { e.preventDefault(); showDetail(+card.dataset.trip); return; }
    // Enter trong khung chi tiết (không ở ô nhập, nút): bấm nút bước kế tiếp ở đáy khung.
    var sh = layer.querySelector('[data-trip-detail]');
    if (e.key === 'Enter' && sh && !layer.querySelector('[data-dlg]') && !e.target.closest('input, select, textarea, button, a, label')) {
      var nb = sh.querySelector('[data-sheet-foot] .primary[data-next]');
      if (nb) { e.preventDefault(); nb.click(); }
    }
  });
  // Khối Người đi giao: đổi là lưu (tiêu chí 8.4), máy chủ vẽ lại khối theo cách giao; người chở, Xe thu lưu khi rời ô.
  root.addEventListener('change', function (e) {
    var f = e.target.closest('[data-crew-form]');
    if (!f) return;
    var id = +f.getAttribute('action').match(/deliveries\/(\d+)\/assign/)[1];
    saveCrew(id, f.getAttribute('action'), new URLSearchParams(new FormData(f)), e.target.name);
  });
  // saveCrew: mỗi lúc một lần lưu; đổi tiếp khi đang lưu thì chỉ gửi bản mới nhất sau đó, bỏ kết quả cũ (kết quả
  // cũ vẽ lại khung thì mất chữ vừa chọn). Lưu xong mới chạy nút đáy khung đã bấm lúc đang lưu (crewThen).
  var crewBusy = false, crewNext = null, crewThen = null;
  function saveCrew(id, url, body, keep) {
    if (crewBusy) { crewNext = [id, url, body, keep]; return; }
    crewBusy = true;
    act(id, url, body, null, keep, function () { return !!crewNext; }).then(function () {
      crewBusy = false;
      if (crewNext) { var q = crewNext; crewNext = null; saveCrew(q[0], q[1], q[2], q[3]); return; }
      if (crewThen) { var fn = crewThen; crewThen = null; setTimeout(fn, 0); }
    });
  }

  // ---------- kéo thả thẻ (câu chuyện 8 tiêu chí 7, quyết định 33) ----------
  var COLS = ['waiting', 'prepared', 'on_road', 'delivered'];
  var drag = null; // { trip, seen, method, from }
  function colIdx(step) { return step === 'arrived' ? 2 : COLS.indexOf(step); }
  // canDrop: theo luật của nút: tới trước bao nhiêu cột cũng được, lùi một cột; hẹn lấy không vào Đang giao.
  function canDrop(to) {
    var a = colIdx(drag.seen), b = colIdx(to), pk = drag.method === 'pickup';
    if (b === a || (pk && b === 2)) return false;
    return b > a || a - b === 1 || (pk && a === 3 && b === 1);
  }
  root.addEventListener('dragstart', function (e) {
    var card = e.target.closest && e.target.closest('[data-trip]');
    if (!card) return;
    drag = { trip: +card.dataset.trip, seen: card.dataset.seen, method: card.dataset.method };
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', card.dataset.trip);
    setTimeout(function () {
      card.classList.add('dragging');
      board().classList.add('dragmode');
      [].forEach.call(board().querySelectorAll('[data-col]'), function (c) { c.classList.add(canDrop(c.dataset.col) ? 'drop-ok' : 'drop-no'); });
    }, 0);
  });
  function endDrag() {
    if (!drag) return;
    drag = null;
    [].forEach.call(root.querySelectorAll('.dragging'), function (x) { x.classList.remove('dragging'); });
    [].forEach.call(root.querySelectorAll('[data-col]'), function (c) { c.classList.remove('drop-ok', 'drop-no', 'drop-on'); });
    board().classList.remove('dragmode');
  }
  root.addEventListener('dragend', endDrag);
  root.addEventListener('dragover', function (e) {
    var col = drag && e.target.closest && e.target.closest('[data-col]');
    if (col && canDrop(col.dataset.col)) { e.preventDefault(); e.dataTransfer.dropEffect = 'move'; col.classList.add('drop-on'); }
  });
  root.addEventListener('dragleave', function (e) {
    var col = e.target.closest && e.target.closest('[data-col]');
    if (col && !col.contains(e.relatedTarget)) col.classList.remove('drop-on');
  });
  root.addEventListener('drop', function (e) {
    var col = drag && e.target.closest && e.target.closest('[data-col]');
    if (!col) return;
    e.preventDefault();
    var d = drag, ok = canDrop(col.dataset.col);
    endDrag();
    if (!ok) return;
    act(d.trip, '/deliveries/' + d.trip + '/move', new URLSearchParams({ from: d.seen, to: col.dataset.col }));
  });
  root.addEventListener('submit', function (e) {
    var f = e.target;
    var body = new URLSearchParams(new FormData(f));
    if (f.matches('[data-crew-form]')) { e.preventDefault(); return; } // lưu khi đổi (change)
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
