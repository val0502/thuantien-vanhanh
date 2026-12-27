// Trang Chờ giao (specs/005-don-dat câu chuyện 2–6, bản vẽ 12; specs/004-giao-hang câu chuyện 2, 3, 8; research R3,
// R4). Hỏi /deliveries/board?v= mỗi 5 giây, thay bảng khi có đổi (khung đang mở thì giữ). Thẻ data-part là một phần
// giao của đơn đặt; khung data-run là một chuyến; thẻ data-trip là chuyến một đơn của bản 0.5.0 (nút cũ giữ nguyên).
// Mọi thao tác gửi v (version thẻ, chuyến, đơn đặt): máy chủ trả bảng mới (X-Part, X-Run: thẻ, chuyến để mở lại
// khung), 409 kèm bảng khi máy khác vừa đổi, 422 kèm khung có câu báo.
(function () {
  'use strict';
  var root = document.querySelector('[data-deliv]');
  if (!root) return;
  var layer = root.querySelector('[data-deliv-layer]');
  var status = root.querySelector('[data-deliv-status]');
  var selbar = root.querySelector('[data-selbar]');
  var open = null;    // khung đang mở: { kind: 'part' | 'run' | 'trip', id }
  var busy = false;   // đang gửi một thao tác: thôi hỏi bảng lần này
  var picked = {};    // thẻ Soạn hàng đã tích "chọn" (id → true), giữ qua lần thay bảng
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
  function msgOf(html, code) {
    var tmp = document.createElement('div'); tmp.innerHTML = html;
    var m = tmp.querySelector('[data-deliv-msg]');
    return m ? m.textContent : 'Chưa lưu được (mã lỗi ' + code + ')';
  }

  // ---------- bảng ----------
  function setBoard(html) {
    var tmp = document.createElement('div');
    tmp.innerHTML = html;
    var nb = tmp.querySelector('[data-board]');
    if (!nb) return false;
    var scroll = {};
    [].forEach.call(board().querySelectorAll('section[data-col]'), function (c) { scroll[c.dataset.col] = c.scrollTop; });
    board().replaceWith(nb);
    [].forEach.call(nb.querySelectorAll('section[data-col]'), function (c) { if (scroll[c.dataset.col]) c.scrollTop = scroll[c.dataset.col]; });
    applyPicks();
    return true;
  }
  function flash(id) {
    var c = board().querySelector('[data-part="' + id + '"]');
    if (!c) return;
    c.classList.add('flash');
    c.scrollIntoView({ block: 'nearest' });
  }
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

  // ---------- chọn thẻ, thanh xếp xe ----------
  function pickIds() { return Object.keys(picked).filter(function (k) { return picked[k]; }); }
  function applyPicks() {
    var alive = {};
    [].forEach.call(board().querySelectorAll('[data-pick]'), function (cb) {
      var c = cb.closest('[data-part]');
      alive[c.dataset.part] = true;
      cb.checked = !!picked[c.dataset.part];
      c.classList.toggle('sel', cb.checked);
    });
    Object.keys(picked).forEach(function (k) { if (!alive[k]) delete picked[k]; });
    drawSelbar();
  }
  function drawSelbar() {
    var ids = pickIds();
    selbar.hidden = !ids.length;
    selbar.innerHTML = '';
    if (!ids.length) return;
    var lead = document.createElement('span');
    lead.innerHTML = 'Đã chọn <b>' + ids.length + '</b> thẻ:';
    selbar.appendChild(lead);
    function btn(text, attr, val, cls) {
      var x = document.createElement('button');
      x.type = 'button'; x.className = 'btn ' + (cls || ''); x.textContent = text;
      x.setAttribute(attr, val);
      selbar.appendChild(x);
    }
    btn('Xếp lên xe mới', 'data-sel-new', '', 'primary');
    [].forEach.call(board().querySelectorAll('[data-run][data-run-step="prep"]'), function (f) {
      var name = f.querySelector('.th > span').textContent.replace(/\s+/g, ' ').trim().split(' · ').slice(0, 2).join(' · ');
      var cls = [].filter.call(f.classList, function (c) { return /^trip-\d$/.test(c); })[0] || '';
      btn('Thêm vào ' + name.charAt(0).toLowerCase() + name.slice(1), 'data-sel-add', f.dataset.run, 'tinted ' + cls);
    });
    btn('Bỏ chọn', 'data-sel-clear', '');
  }
  function refsOf(ids) {
    var body = new URLSearchParams();
    ids.forEach(function (id) {
      var c = board().querySelector('[data-part="' + id + '"]');
      if (c) body.append('parts', id + ':' + c.dataset.v);
    });
    return body;
  }

  // ---------- khung ----------
  // setLayer vẽ khung; keep: tên ô đang gõ trong khối Người đi giao (giữ con trỏ khi lưu xong vẽ lại). Đang nhấn
  // chuột trong khung: chưa vẽ lại (vẽ lại giữa lúc nhấn và nhả thì mất cú bấm); nhả chuột thì vẽ.
  var mouseDown = false, heldLayer = null;
  layer.addEventListener('mousedown', function () { mouseDown = true; });
  document.addEventListener('mouseup', function () {
    mouseDown = false;
    setTimeout(function () { if (heldLayer && !mouseDown) { var h = heldLayer; heldLayer = null; setLayer(h[0], h[1]); } }, 0);
  });
  function setLayer(html, keep) {
    if (mouseDown) { heldLayer = [html, keep]; return; }
    heldLayer = null;
    var was = layer.querySelector('.sheet');
    var wb = was && was.querySelector('.sh-body');
    var scroll = wb ? wb.scrollTop : 0;
    layer.innerHTML = html;
    var sh = layer.querySelector('.sheet');
    if (sh) {
      open = sh.dataset.partDetail ? { kind: 'part', id: +sh.dataset.partDetail } :
        sh.dataset.runDetail ? { kind: 'run', id: +sh.dataset.runDetail } :
        sh.dataset.tripDetail ? { kind: 'trip', id: +sh.dataset.tripDetail } : open;
    }
    if (was && sh) { sh.classList.add('still'); sh.querySelector('.sh-body').scrollTop = scroll; } // vẽ lại: không trượt lại, giữ chỗ cuộn
    var f = (keep && layer.querySelector('[data-crew-form] [name="' + keep + '"]')) || layer.querySelector('[autofocus]') ||
      layer.querySelector('[data-close], input, select, button');
    if (f) f.focus();
    var sv = layer.querySelector('[data-saved]');
    if (sv) setTimeout(function () { sv.classList.remove('show'); }, 1500);
  }
  function closeLayer() { layer.innerHTML = ''; open = null; }
  function urlOf(kind, id) { return kind === 'part' ? '/deliveries/part/' + id : kind === 'run' ? '/deliveries/run/' + id : '/deliveries/' + id; }
  function show(kind, id) {
    open = { kind: kind, id: id };
    return req('GET', urlOf(kind, id)).then(function (r) {
      return r.text().then(function (t) {
        if (!open || open.kind !== kind || open.id !== id) return;
        if (r.ok) setLayer(t); else closeLayer();
      });
    }).catch(function () { toast('Mất mạng, chưa mở được'); });
  }
  function reopen(r) { // sau một thao tác: mở lại khung đang mở theo thẻ, chuyến máy chủ báo
    if (!open) return;
    var p = r && r.headers.get('X-Part'), run = r && r.headers.get('X-Run');
    if (open.kind === 'part') show('part', p ? +p : open.id);
    else if (open.kind === 'run') show('run', run ? +run : open.id);
    else show(open.kind, open.id);
  }

  // act gửi một thao tác. Trả lời: bảng (200, 409), khung (200, 422), câu báo (422). after(r): khi thành công và
  // trả bảng. stale(): kết quả này đã cũ (có lần lưu mới hơn đang chờ gửi), bỏ, không vẽ.
  function act(url, body, after, keep, stale) {
    busy = true;
    return req('POST', url, body).then(function (r) {
      return r.text().then(function (html) {
        busy = false;
        if (stale && stale()) return;
        online(true);
        if (r.status === 401) { location.href = '/login'; return; }
        if (r.status === 409) { setBoard(html); toast('Thẻ vừa đổi ở máy khác; bảng đã cập nhật'); reopen(); return; }
        var sheet = html.indexOf('data-board') < 0 && /data-(part|run|trip)-detail|data-(edit|notake)-form/.test(html);
        if (r.status === 422 && sheet) { setLayer(html, keep); return; }
        if (!r.ok) { toast(msgOf(html, r.status)); return; }
        if (sheet) { setLayer(html, keep); poll(); return; }
        setBoard(html);
        if (after) after(r);
      });
    }).catch(function () { busy = false; online(false); toast('Mất mạng, chưa lưu được; thử lại khi có mạng'); });
  }
  function partAct(id, v, name, extra, after) {
    var body = new URLSearchParams(extra || {});
    body.set('v', v);
    return act('/deliveries/part/' + id + '/' + name, body, after || function (r) {
      var p = r.headers.get('X-Part');
      if (open) reopen(r); else if (p) flash(+p);
    });
  }

  // chosen đọc bảng hàng của khung thẻ: số từng dòng (dòng bỏ tích = 0).
  function chosen(sheet) {
    var out = [];
    [].forEach.call(sheet.querySelectorAll('[data-q-form] input[type=number]'), function (inp) {
      var row = inp.closest('tr').querySelector('[data-row]');
      var n = +String(inp.value).replace(',', '.') || 0;
      var v = row && !row.checked ? 0 : Math.max(0, Math.min(+inp.dataset.max, n));
      out.push({ name: inp.name, max: +inp.dataset.max, v: v, raw: inp.value });
    });
    return out;
  }
  function fmtQ(n) { return String(Math.round(n * 1000) / 1000); }
  function subAct(sheet, b) {
    var id = +sheet.dataset.partDetail, v = sheet.dataset.v, kind = b.dataset.sub, c = chosen(sheet), extra = {};
    if (kind === 'short') { // giao thiếu: gửi mọi ô, số 0 cũng gửi
      c.forEach(function (x) { extra[x.name] = x.raw; });
      partAct(id, v, 'short', extra);
      return;
    }
    if (kind === 'moveback') { // món bỏ chọn (hay giảm số) về Đơn đặt
      var any = false, none = true;
      c.forEach(function (x) { var back = x.max - x.v; if (back > 0) { extra[x.name] = fmtQ(back); any = true; } if (x.v > 0) none = false; });
      if (!any) { toast('Bỏ chọn hoặc giảm số những món để lại Đơn đặt'); return; }
      if (none) extra = {}; // bỏ hết: cả thẻ về Đơn đặt
      extra.to = 'order';
      partAct(id, v, 'move', extra);
      return;
    }
    c.forEach(function (x) { if (x.v > 0) extra[x.name] = fmtQ(x.v); });
    if (!Object.keys(extra).length) { toast('Chưa chọn món nào'); return; }
    if (kind === 'move') extra.to = b.dataset.to;
    if (kind === 'run') extra.run = b.dataset.run;
    partAct(id, v, kind, extra, function (r) {
      var run = r.headers.get('X-Run'), p = r.headers.get('X-Part');
      if (kind === 'run' && b.dataset.run === 'new' && run) { show('run', +run); toast('Chuyến mới: chọn xe, tài xế, phụ'); return; }
      if (kind === 'run') { closeLayer(); if (p) flash(+p); toast('Đã lên chuyến'); return; }
      reopen(r);
    });
  }

  root.addEventListener('click', function (e) {
    var b = e.target.closest('button, a, summary');
    var sheet = e.target.closest('.sheet');
    var card = !sheet && e.target.closest('[data-part]');
    var frame = !sheet && !card && e.target.closest('[data-run]');
    var legacy = !sheet && e.target.closest('[data-trip]');
    var legacySheet = e.target.closest('[data-trip-detail]');
    // ----- thanh xếp xe -----
    if (b && b.matches('[data-sel-new]')) {
      act('/deliveries/runs', refsOf(pickIds()), function (r) {
        picked = {}; applyPicks();
        var run = r.headers.get('X-Run');
        if (run) { show('run', +run); toast('Chuyến mới: chọn xe, tài xế, phụ'); }
      });
      return;
    }
    if (b && b.matches('[data-sel-add]')) {
      var fr = board().querySelector('[data-run="' + b.dataset.selAdd + '"]');
      var body = refsOf(pickIds());
      body.set('v', fr ? fr.dataset.runV : '0');
      act('/deliveries/run/' + b.dataset.selAdd + '/add', body, function () { picked = {}; applyPicks(); toast('Đã thêm vào chuyến'); });
      return;
    }
    if (b && b.matches('[data-sel-clear]')) { picked = {}; applyPicks(); return; }
    // ----- thẻ, khung chuyến trên bảng -----
    if (card) {
      if (e.target.closest('label.pick')) return; // ô chọn: xử lý ở change
      if (b && b.matches('[data-act]')) {
        e.stopPropagation();
        partAct(+card.dataset.part, card.dataset.v, b.dataset.act, b.dataset.to ? { to: b.dataset.to } : {});
        return;
      }
      if (!b) show('part', +card.dataset.part);
      return;
    }
    if (frame) {
      if (b && b.matches('[data-run-go]')) {
        act('/deliveries/run/' + frame.dataset.run + '/go', new URLSearchParams({ v: frame.dataset.runV }), function () { toast('Xe đi: in hóa đơn từng phần'); });
        return;
      }
      if (!b) show('run', +frame.dataset.run);
      return;
    }
    // ----- khung thẻ -----
    if (sheet && sheet.dataset.partDetail) {
      var pid = +sheet.dataset.partDetail;
      if (e.target.matches('[data-row]')) {
        var inp = e.target.closest('tr').querySelector('input[type=number]');
        inp.value = e.target.checked ? inp.dataset.max : 0;
        return;
      }
      if (b && b.matches('[data-sub]')) { subAct(sheet, b); return; }
      if (b && b.matches('[data-act]')) {
        var d = b.closest('details'); if (d) d.open = false;
        partAct(pid, sheet.dataset.v, b.dataset.act, b.dataset.to ? { to: b.dataset.to } : {}, function (r) {
          if (b.dataset.act === 'unrun') toast('Rút khỏi xe');
          reopen(r);
        });
        return;
      }
      if (b && b.matches('[data-toggle]')) {
        var box = sheet.querySelector('[data-box="' + b.dataset.toggle + '"]');
        if (box) {
          box.hidden = !box.hidden;
          if (!box.hidden) { var fi = box.querySelector('input:not([type=hidden])'); if (fi) fi.focus(); box.scrollIntoView({ block: 'nearest' }); }
        }
        return;
      }
    }
    // ----- khung chuyến -----
    if (sheet && sheet.dataset.runDetail && b && b.matches('[data-run-act]')) {
      var ra = b.dataset.runAct;
      var dd = b.closest('details'); if (dd) dd.open = false;
      if (crewBusy) { crewThen = function () { var nb = layer.querySelector('[data-run-act="' + ra + '"]'); if (nb) nb.click(); }; return; }
      act('/deliveries/run/' + sheet.dataset.runDetail + '/' + ra, new URLSearchParams({ v: sheet.dataset.v }), function (r) {
        if (ra === 'break') { closeLayer(); toast('Bỏ xếp: các thẻ về lại Soạn hàng'); return; }
        if (ra === 'go') toast('Xe đi: in hóa đơn từng phần');
        reopen(r);
      });
      return;
    }
    if (b && b.matches('[data-open-part]')) { show('part', +b.dataset.openPart); return; }
    if (b && b.matches('[data-open-run]')) { show('run', +b.dataset.openRun); return; }
    // ----- chuyến cũ 0.5.0 -----
    var host = legacy || legacySheet;
    if (host && b && (b.matches('[data-next]') || b.matches('[data-undo]'))) {
      e.stopPropagation();
      if (legacySheet && crewBusy) {
        var sel = b.matches('[data-next]') ? '[data-next="' + b.dataset.next + '"]' : '[data-undo]';
        crewThen = function () { var nb = layer.querySelector('[data-sheet-foot] ' + sel); if (nb) nb.click(); };
        return;
      }
      var hid = +(legacy ? legacy.dataset.trip : legacySheet.dataset.tripDetail);
      var next = b.matches('[data-next]');
      var lb = new URLSearchParams(next ? { from: host.dataset.seen, to: b.dataset.next } : { from: host.dataset.seen });
      act('/deliveries/' + hid + (next ? '/step' : '/undo'), lb, legacySheet ? function () { show('trip', hid); } : null);
      return;
    }
    var tid = legacy ? +legacy.dataset.trip : legacySheet ? +legacySheet.dataset.tripDetail : 0;
    if (tid && b && (b.matches('[data-edit]') || b.matches('[data-notake]'))) {
      e.stopPropagation();
      open = { kind: 'trip', id: tid };
      req('GET', '/deliveries/trip/' + tid + (b.matches('[data-edit]') ? '/edit' : '/notake')).then(function (r) {
        return r.text().then(function (html) { if (r.ok) setLayer(html); else { toast(msgOf(html, r.status)); poll(); } });
      }).catch(function () { toast('Mất mạng, chưa mở được'); });
      return;
    }
    // Ô địa chỉ trong khung Sửa: mở khung chọn địa chỉ (specs/008-so-dia-chi-giao câu chuyện 3); chọn, thêm xong
    // thì điền địa chỉ, SĐT nhận; Lưu khung Sửa mới ghi vào chuyến.
    var ab = e.target.closest('[data-edit-form] [data-addr-box]');
    if (ab && window.AddrPick) {
      var ef = ab.closest('[data-edit-form]');
      window.AddrPick.open({ cust: ab.dataset.cust, code: ab.dataset.code, current: ef.elements.address.value, back: ab, byKey: e.detail === 0,
        onPick: function (address, phone, message) {
          ef.elements.address.value = address;
          ef.elements.phone.value = phone;
          ab.querySelector('[data-addr-text]').textContent = address;
          if (message) toast(message);
        } });
      return;
    }
    if (legacy && !b) { show('trip', tid); return; }
    if (legacySheet && b && b.matches('[data-sign]')) { act('/deliveries/' + tid + '/signed', new URLSearchParams(), function () { show('trip', tid); }); return; }
    // ----- đóng -----
    if (b && b.matches('[data-close]')) {
      if (e.target.closest('[data-dlg]') && open) { show(open.kind, open.id); return; } // Thôi ở khung Sửa: về chi tiết
      closeLayer();
      return;
    }
    if (e.target.matches('[data-back]')) { closeLayer(); return; }
    if (e.target.matches('[data-dlg]')) { if (open) show(open.kind, open.id); else closeLayer(); }
  });

  root.addEventListener('change', function (e) {
    if (e.target.matches('[data-pick]')) {
      var c = e.target.closest('[data-part]');
      picked[c.dataset.part] = e.target.checked;
      c.classList.toggle('sel', e.target.checked);
      drawSelbar();
      return;
    }
    // Khối Người đi giao: đổi là lưu (004 tiêu chí 8.4), máy chủ vẽ lại khối; người chở, Xe thu lưu khi rời ô.
    var f = e.target.closest('[data-crew-form]');
    if (!f) return;
    saveCrew(f.getAttribute('action'), new URLSearchParams(new FormData(f)), e.target.name);
  });
  // saveCrew: mỗi lúc một lần lưu; đổi tiếp khi đang lưu thì chỉ gửi bản mới nhất sau đó, bỏ kết quả cũ. Lưu xong
  // mới chạy nút đáy khung đã bấm lúc đang lưu (crewThen). Mỗi lần lưu chuyến đổi version: lần sau lấy v mới.
  var crewBusy = false, crewNext = null, crewThen = null;
  function saveCrew(url, body, keep) {
    if (crewBusy) { crewNext = [url, body, keep]; return; }
    crewBusy = true;
    act(url, body, null, keep, function () { return !!crewNext; }).then(function () {
      crewBusy = false;
      if (crewNext) {
        var q = crewNext; crewNext = null;
        var nv = layer.querySelector('[data-crew-form] [name="v"]');
        if (nv) q[1].set('v', nv.value);
        saveCrew(q[0], q[1], q[2]);
        return;
      }
      if (crewThen) { var fn = crewThen; crewThen = null; setTimeout(fn, 0); }
    });
  }

  root.addEventListener('submit', function (e) {
    var f = e.target;
    var body = new URLSearchParams(new FormData(f));
    if (f.matches('[data-crew-form]') || f.matches('[data-q-form]')) { e.preventDefault(); return; } // lưu khi đổi; nút riêng
    if (f.matches('[data-sub-form]')) {
      e.preventDefault();
      var notake = /\/notake$/.test(f.getAttribute('action'));
      act(f.getAttribute('action'), body, function (r) {
        if (notake) { closeLayer(); toast('Khách không lấy: đã bớt hết hàng chưa giao'); return; }
        toast('Đã lưu');
        reopen(r);
      });
      return;
    }
    if (f.matches('[data-edit-form]') || f.matches('[data-notake-form]')) { // chuyến cũ 0.5.0
      e.preventDefault();
      var tid = open && open.id;
      var gone = f.matches('[data-notake-form]');
      act(f.getAttribute('action'), body, function () {
        if (gone) { closeLayer(); toast('Đã lập phiếu đổi trả, thẻ rời bảng'); } else if (tid) show('trip', tid); else closeLayer();
      });
      return;
    }
    var ls = f.closest('[data-trip-detail]');
    if (ls && (f.matches('[data-fee-form]') || f.matches('[data-pay-form]'))) {
      e.preventDefault();
      var id = +ls.dataset.tripDetail;
      act(f.getAttribute('action'), body, function () { show('trip', id); });
    }
  });

  document.addEventListener('keydown', function (e) { // cả trang: Enter, Esc khi con trỏ không ở trong khung
    if (e.key === 'Escape' && layer.innerHTML) {
      e.preventDefault();
      var dm = layer.querySelector('details.more[open]');
      if (dm) { dm.open = false; return; }
      if (layer.querySelector('[data-dlg]') && open) show(open.kind, open.id); else closeLayer();
      return;
    }
    if (e.key !== 'Enter') return;
    var t = e.target;
    if (t.matches && t.matches('[data-part]')) { e.preventDefault(); show('part', +t.dataset.part); return; }
    if (t.matches && t.matches('[data-trip]')) { e.preventDefault(); show('trip', +t.dataset.trip); return; }
    // Enter trong khung (không ở ô nhập, nút): bấm nút chính ở đáy khung.
    var sh = layer.querySelector('.sheet');
    if (sh && !layer.querySelector('[data-dlg]') && !(t.closest && t.closest('input, select, textarea, button, a, label, summary'))) {
      var nb = sh.querySelector('[data-sheet-foot] .primary:not([disabled])');
      if (nb) { e.preventDefault(); nb.click(); }
    }
  });

  // ---------- kéo thả: Đơn đặt ↔ Soạn hàng; thả vào khung chuyến để xếp lên xe; kéo ra khỏi khung để rút ----------
  var drag = null; // { id, v, col, run, pickup }
  function dropTarget(e) {
    var fr = e.target.closest && e.target.closest('[data-run]');
    var col = e.target.closest && e.target.closest('section[data-col]');
    if (fr && drag.pickup && fr.dataset.runStep === 'prep') return { run: fr, refuse: 'Khách hẹn lấy: thẻ không lên xe được' };
    if (fr) return fr.dataset.runStep === 'prep' && drag.col === 'prep' && drag.run !== fr.dataset.run ? { run: fr } : null;
    if (!col) return null;
    var to = col.dataset.col;
    if ((drag.col === 'order' && to === 'prep') || (drag.col === 'prep' && to === 'order' && !drag.run)) return { col: col, move: to };
    if (drag.col === 'prep' && to === 'prep' && drag.run) return { col: col, unrun: true };
    return null;
  }
  root.addEventListener('dragstart', function (e) {
    var card = e.target.closest && e.target.closest('[data-part]');
    if (!card) return;
    drag = { id: +card.dataset.part, v: card.dataset.v, col: card.dataset.col, run: card.dataset.onRun || '', pickup: card.dataset.method === 'pickup' };
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', card.dataset.part);
    setTimeout(function () {
      if (!drag) return;
      card.classList.add('dragging');
      board().classList.add('dragmode');
      [].forEach.call(board().querySelectorAll('section[data-col]'), function (c) {
        var k = c.dataset.col, ok = (drag.col === 'order' && k === 'prep') || (drag.col === 'prep' && (k === 'order' || k === 'prep'));
        c.classList.add(ok ? 'drop-ok' : 'drop-no');
      });
    }, 0);
  });
  function endDrag() {
    if (!drag) return;
    drag = null;
    [].forEach.call(root.querySelectorAll('.dragging, .drop-ok, .drop-no, .drop-on'), function (x) { x.classList.remove('dragging', 'drop-ok', 'drop-no', 'drop-on'); });
    board().classList.remove('dragmode');
  }
  root.addEventListener('dragend', endDrag);
  root.addEventListener('dragover', function (e) {
    if (!drag) return;
    var t = dropTarget(e);
    [].forEach.call(root.querySelectorAll('.drop-on'), function (x) { x.classList.remove('drop-on'); });
    if (!t) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    if (!t.refuse) (t.run || t.col).classList.add('drop-on');
  });
  root.addEventListener('drop', function (e) {
    if (!drag) return;
    e.preventDefault();
    var d = drag, t = dropTarget(e);
    endDrag();
    if (!t) return;
    if (t.refuse) { toast(t.refuse); return; }
    if (t.run) {
      act('/deliveries/run/' + t.run.dataset.run + '/add', new URLSearchParams({ parts: d.id + ':' + d.v, v: t.run.dataset.runV }), function () { toast('Đã thêm vào chuyến'); });
      return;
    }
    if (t.unrun) { partAct(d.id, d.v, 'unrun', {}, function () { toast('Rút khỏi xe'); }); return; }
    partAct(d.id, d.v, 'move', { to: t.move });
  });
})();
