// Trang Đơn hàng (bản vẽ 7, tiêu chí 9.3–9.11): khung ☰ (ô Hàng, Ghi chú), khung mốc thời gian, khung khoảng
// ngày, nhãn × dưới ô tìm, bấm dòng mở đơn. Lọc: htmx gửi form khi "change" hoặc sự kiện "orders-search".
(function () {
  'use strict';
  var form = document.querySelector('form.orders');
  if (!form) return;
  // Địa chỉ giữ lựa chọn (9.9): lọc xong thì ghi địa chỉ mới vào lịch sử; Quay lại thì tải lại trang từ máy chủ
  // (máy chủ trả no-store, form autocomplete=off: thanh lọc đúng như lúc đó). Không dùng lịch sử của htmx:
  // nó chỉ tải lại khi có ảnh chụp, lần Quay lại thứ hai có khi bỏ qua.
  form.addEventListener('htmx:afterRequest', function (e) {
    if (!e.detail.successful || !e.detail.xhr.responseURL || e.detail.xhr.getResponseHeader('X-Orders-Error')) return;
    var u = new URL(e.detail.xhr.responseURL), now = location.pathname + location.search;
    u.searchParams.delete('page');
    // Khung chi tiết đang mở (xem= không phải ô của form): giữ xem= trên địa chỉ mới (review T110).
    var open = new URLSearchParams(location.search).get('xem');
    if (open) u.searchParams.set('xem', open);
    var next = u.pathname + (u.search || '');
    if (next !== now) history.pushState({ orders: 1 }, '', next);
  });
  // Quay lại: hỏi máy chủ cả trang theo địa chỉ đó, chép trạng thái thanh lọc, ô tìm và phần bảng vào trang
  // đang mở (không tải lại: Chrome điền lại ô tick cũ khi tải lại, có lần bỏ qua lệnh tải lại).
  window.addEventListener('popstate', function () {
    var at = location.href;
    fetch(at, { credentials: 'same-origin' }).then(function (r) { return r.text(); }).then(function (html) {
      if (location.href !== at) return; // đã Quay lại tiếp
      var nf = new DOMParser().parseFromString(html, 'text/html').querySelector('form.orders');
      if (!nf || nf.elements.length !== form.elements.length) { location.reload(); return; }
      for (var k = 0; k < form.elements.length; k++) {
        var el = form.elements[k], n = nf.elements[k];
        if (el.type === 'checkbox' || el.type === 'radio') { el.checked = n.hasAttribute('checked'); }
        else if (el.tagName === 'SELECT') { var o = n.querySelector('option[selected]') || n.options[0]; el.value = o ? o.value : ''; }
        else if (el.tagName === 'INPUT') { el.value = n.getAttribute('value') || ''; }
      }
      ['[data-time-box]', '[data-range-box]', '[data-time-pop]', '[data-adv-toggle]'].forEach(function (s) {
        var a = form.querySelector(s), b = nf.querySelector(s);
        if (s === '[data-adv-toggle]') { a.className = b.className; } else { a.innerHTML = b.innerHTML; }
      });
      form.querySelectorAll('.trow').forEach(function (r) { r.classList.toggle('on', !!r.querySelector('input[name=tmode]:checked')); });
      var rows = document.importNode(nf.querySelector('#order-rows'), true);
      form.querySelector('#order-rows').replaceWith(rows);
      htmx.process(rows);
    }).catch(function () { location.reload(); });
  });

  var $ = function (s) { return form.querySelector(s); };
  var adv = $('[data-adv]'), advToggle = $('[data-adv-toggle]'), code = $('input[name=code]');
  var timePop = $('[data-time-pop]'), rangePop = $('[data-range-pop]');

  function search() { htmx.trigger(form, 'orders-search'); }

  // Đổi ô trong các khung nổi không lọc ngay: chỉ khi bấm Tìm, chọn mốc, Áp dụng.
  [adv, timePop, rangePop].forEach(function (el) {
    el.addEventListener('change', function (e) { e.stopPropagation(); });
    el.addEventListener('input', function (e) { e.stopPropagation(); });
  });

  // Khung nổi ra ngoài thanh lọc (thanh lọc cuộn được, cắt phần tràn): đặt theo vị trí ô trên màn hình.
  function place(pop, box) {
    var r = box.getBoundingClientRect();
    pop.style.position = 'fixed';
    pop.style.left = r.left + 'px';
    pop.style.top = (r.bottom + 4) + 'px';
  }
  var rangeSaved = null;
  function closePops() {
    if (!rangePop.hidden && rangeSaved) { // đóng mà không Áp dụng: trả lại ngày cũ
      rangePop.querySelector('input[name=from]').value = rangeSaved[0];
      rangePop.querySelector('input[name=to]').value = rangeSaved[1];
    }
    timePop.hidden = true;
    rangePop.hidden = true;
  }
  function openPop(pop, box) {
    var was = !pop.hidden;
    closePops();
    if (was) return;
    if (pop === rangePop) {
      rangeSaved = [pop.querySelector('input[name=from]').value, pop.querySelector('input[name=to]').value];
    }
    pop.hidden = false;
    place(pop, box);
  }
  function setMode(mode) {
    form.querySelector('input[name=tmode][value=' + mode + ']').checked = true;
    form.querySelectorAll('.trow').forEach(function (r) { r.classList.toggle('on', !!r.querySelector('input[name=tmode]:checked')); });
  }

  $('[data-time-box]').addEventListener('click', function (e) { e.stopPropagation(); openPop(timePop, this); });
  $('[data-range-box]').addEventListener('click', function (e) { e.stopPropagation(); openPop(rangePop, this); });
  timePop.addEventListener('click', function (e) {
    e.stopPropagation();
    var b = e.target.closest('[data-t]');
    if (!b) return;
    $('input[name=time]').value = b.dataset.t;
    $('[data-time-box] span').textContent = b.textContent;
    timePop.querySelectorAll('[data-t]').forEach(function (x) { x.classList.toggle('on', x === b); });
    setMode('preset');
    closePops();
    search();
  });
  rangePop.addEventListener('click', function (e) { e.stopPropagation(); });
  rangePop.querySelector('[data-range-cancel]').addEventListener('click', closePops);
  rangePop.querySelector('[data-range-ok]').addEventListener('click', function () {
    var f = rangePop.querySelector('input[name=from]').value, t = rangePop.querySelector('input[name=to]').value;
    if (!f || !t) { rangePop.querySelector(f ? 'input[name=to]' : 'input[name=from]').focus(); return; }
    var d = function (s) { var p = s.split('-'); return p[2] + '/' + p[1] + '/' + p[0]; };
    $('[data-range-box] span').textContent = d(f) + ' – ' + d(t);
    rangeSaved = null;
    rangePop.hidden = true;
    setMode('range');
    search();
  });
  // Chấm tròn dưới khi chưa có khoảng ngày: mở khung chọn thay vì lọc với ngày trống.
  form.querySelectorAll('input[name=tmode]').forEach(function (r) {
    r.addEventListener('change', function (e) {
      if (r.value === 'range' && (!rangePop.querySelector('input[name=from]').value || !rangePop.querySelector('input[name=to]').value)) {
        e.stopPropagation();
        setMode('preset');
        openPop(rangePop, $('[data-range-box]'));
        return;
      }
      setMode(r.value);
    });
  });

  // Khung ☰: ô Mã đơn trong khung là cùng ô với ô chính.
  var advCode = adv.querySelector('[data-adv-code]');
  function markToggle() {
    advToggle.classList.toggle('has', !!(adv.querySelector('input[name=cust]').value.trim() || adv.querySelector('input[name=item]').value.trim() || adv.querySelector('input[name=note]').value.trim() || adv.querySelector('input[name=lui]').checked));
  }
  function closeAdv() { adv.hidden = true; }
  function goAdv() {
    if (code.value !== advCode.value) code.value = advCode.value;
    closeAdv();
    markToggle();
    search();
  }
  advToggle.addEventListener('click', function (e) {
    e.stopPropagation();
    if (!adv.hidden) { closeAdv(); return; }
    closePops();
    advCode.value = code.value;
    adv.hidden = false;
    adv.querySelector('input[name=item]').focus();
  });
  adv.addEventListener('click', function (e) { e.stopPropagation(); });
  adv.addEventListener('keydown', function (e) {
    if (e.key === 'Enter') { e.preventDefault(); goAdv(); }
    if (e.key === 'Escape') { e.preventDefault(); closeAdv(); code.focus(); }
  });
  adv.querySelector('[data-adv-go]').addEventListener('click', goAdv);
  // clearInput: ô chữ về trống, ô tick (Đơn lùi ngày) bỏ tick.
  function clearInput(i) { if (i.type === 'checkbox') i.checked = false; else i.value = ''; }
  adv.querySelector('[data-adv-clear]').addEventListener('click', function () {
    adv.querySelectorAll('input').forEach(clearInput);
  });
  code.addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); search(); } });

  // Nhãn ×: bỏ đúng ô đó rồi tìm lại.
  form.addEventListener('click', function (e) {
    var x = e.target.closest('[data-chip-x]');
    if (x) {
      clearInput(adv.querySelector('input[name=' + x.dataset.chipX + ']'));
      markToggle();
      search();
      return;
    }
    // Bấm dòng hóa đơn, phiếu đổi trả: khung chi tiết (9.13); dòng nháp: sang màn hình bán hàng.
    var tr = e.target.closest('#order-rows tr[data-href]');
    if (tr && tr.dataset.xem && !e.ctrlKey && !e.metaKey && !e.shiftKey) { e.preventDefault(); openDetail(tr.dataset.xem); return; }
    if (tr && !e.target.closest('a')) { location.href = tr.dataset.href; }
  });

  // ---------- khung chi tiết (9.13, 9.14) ----------
  var box = document.querySelector('[data-detail-box]');
  var toastEl = document.querySelector('[data-toast]');
  var detailSeq = 0;
  function toast(msg) {
    toastEl.textContent = msg;
    toastEl.hidden = false;
    clearTimeout(toast.t);
    toast.t = setTimeout(function () { toastEl.hidden = true; }, 4000);
  }
  function hx(method, url, body) {
    return fetch(url, { method: method, body: body, headers: { 'HX-Request': 'true' }, credentials: 'same-origin' });
  }
  function current() { var d = box.querySelector('[data-detail]'); return d ? d.dataset.detail : ''; }
  function setXem(xem) {
    var u = new URL(location.href);
    if (xem) u.searchParams.set('xem', xem); else u.searchParams.delete('xem');
    history.replaceState(history.state, '', u.pathname + u.search);
  }
  function markRow() {
    var x = current();
    form.querySelectorAll('#order-rows tr[data-xem]').forEach(function (r) { r.classList.toggle('on', r.dataset.xem === x); });
  }
  function put(html) {
    box.innerHTML = html;
    box.hidden = false;
    setXem(current());
    markRow();
  }
  function openDetail(xem) {
    var m = /^(sale|return)-(\d+)$/.exec(xem);
    if (!m) return;
    var seq = ++detailSeq;
    hx('GET', (m[1] === 'sale' ? '/sales/' : '/returns/') + m[2]).then(function (r) {
      if (r.status === 401) { location.href = '/login'; return; }
      return r.text().then(function (html) {
        if (seq !== detailSeq) return;
        if (!r.ok) { toast(r.status === 404 ? 'Không còn chứng từ này' : 'Không mở được (mã lỗi ' + r.status + ')'); return; }
        put(html);
      });
    }).catch(function () { toast('Không mở được (mất mạng?)'); });
  }
  function closeDetail() {
    detailSeq++;
    box.hidden = true;
    box.innerHTML = '';
    setXem('');
    markRow();
  }
  // refreshRows: Thu nợ, Hủy xong thì bảng cập nhật (còn nợ, nhãn Đã hủy).
  function refreshRows() { htmx.trigger(form, 'orders-search'); }
  form.addEventListener('htmx:afterSwap', markRow);

  box.addEventListener('click', function (e) {
    if (e.target === box || e.target.closest('[data-detail-x]')) { closeDetail(); return; }
    var x = e.target.closest('[data-xem]');
    if (x) { openDetail(x.dataset.xem); return; }
    var act = e.target.closest('[data-detail-act]');
    if (act) {
      box.querySelectorAll('[data-detail-form]').forEach(function (f) { f.hidden = f.dataset.detailForm !== act.dataset.detailAct; });
      var f = box.querySelector('[data-detail-form="' + act.dataset.detailAct + '"]');
      var first = f && f.querySelector('input:not([type=hidden]), select');
      if (first) first.focus();
    }
  });
  box.addEventListener('submit', function (e) {
    var f = e.target.closest('[data-detail-form]');
    if (!f) return;
    e.preventDefault();
    var kind = f.dataset.detailForm;
    var typed = {};
    [].forEach.call(f.elements, function (el) { if (el.name) typed[el.name] = el.value; });
    var btn = f.querySelector('[type=submit]');
    btn.disabled = true;
    var seq = ++detailSeq; // đã sang đơn khác trong lúc chờ: không vẽ đè khung mới (review T110)
    hx('POST', f.getAttribute('action'), new URLSearchParams(new FormData(f))).then(function (r) {
      if (r.status === 401) { location.href = '/login'; return; }
      return r.text().then(function (html) {
        if (r.ok) refreshRows();
        if (seq !== detailSeq) return;
        if (r.ok || r.status === 422) {
          put(html);
          if (r.ok) return;
          // Lỗi nhập: khung nhỏ còn mở, giữ số đã gõ.
          var nf = box.querySelector('[data-detail-form="' + kind + '"]');
          if (nf) {
            nf.hidden = false;
            [].forEach.call(nf.elements, function (el) { if (el.name && el.type !== 'hidden' && typed[el.name] != null) el.value = typed[el.name]; });
          }
          return;
        }
        btn.disabled = false;
        toast(r.status === 403 ? 'Không có quyền làm việc này' : 'Chưa lưu được (mã lỗi ' + r.status + ')');
      });
    }).catch(function () { btn.disabled = false; toast('Chưa lưu được (mất mạng?), thử lại'); });
  });
  document.addEventListener('keydown', function (e) {
    if (box.hidden) return;
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeDetail(); return; }
    var t = e.target;
    if (t && box.contains(t) && /^(INPUT|SELECT|TEXTAREA)$/.test(t.tagName)) return; // đang gõ trong khung nhỏ
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      var rows = [].slice.call(form.querySelectorAll('#order-rows tr[data-xem]'));
      var i = rows.map(function (r) { return r.dataset.xem; }).indexOf(current());
      var j = i + (e.key === 'ArrowDown' ? 1 : -1);
      if (i >= 0 && j >= 0 && j < rows.length) { e.preventDefault(); openDetail(rows[j].dataset.xem); }
    }
  }, true);
  if (!box.hidden) markRow();

  document.addEventListener('click', function () { closePops(); closeAdv(); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') closePops(); });
  form.querySelector('.filters').addEventListener('scroll', closePops);
  // Mỗi lượt lọc về trang 1 (nút trang là link riêng).
  form.addEventListener('htmx:configRequest', function (e) {
    if (e.detail.parameters instanceof FormData) { e.detail.parameters.delete('page'); } else { delete e.detail.parameters.page; }
    if (!form.querySelector('input[name=tmode][value=range]').checked) {
      if (e.detail.parameters instanceof FormData) { e.detail.parameters.delete('from'); e.detail.parameters.delete('to'); }
    }
  });
})();
