// Khung chọn địa chỉ giao (specs/008-so-dia-chi-giao câu chuyện 1, 3; bản vẽ 15): dùng chung ở màn bán hàng và
// khung Sửa trên trang Chờ giao. AddrPick.open({cust, code, current, back, byKey, onPick(address, phone, message)}).
// Danh sách: GET /customers/{id}/addresses?q= (mảnh HTML); thêm: POST cùng đường dẫn (JSON, 422 là lời báo chữ).
(function () {
  'use strict';
  var box, opts, seq = 0, timer = 0, kb = -1, enterAt = 0, shownQ = null, enterWait = false, saving = false;

  function key(s) { return (s || '').toLowerCase().split(/\s+/).filter(Boolean).join(' '); }
  function q(sel) { return box.querySelector(sel); }

  function build() {
    box = document.createElement('div');
    box.className = 'modal-bg addr-pick';
    box.hidden = true;
    box.setAttribute('data-addr-pick', '');
    box.innerHTML =
      '<div class="modal" role="dialog" aria-modal="true" aria-labelledby="addr-pick-h">' +
      '<div class="pick-head"><b id="addr-pick-h" data-addr-title>Địa chỉ giao</b><button type="button" class="tab-x" data-addr-x aria-label="Đóng">✕</button></div>' +
      '<input data-addr-q placeholder="gõ để tìm trong sổ địa chỉ (↑ ↓ chọn, Enter lấy)" aria-label="Tìm địa chỉ" autocomplete="off">' +
      '<div class="addr-res" data-addr-res></div>' +
      '<div class="addr-foot">' +
      '<button type="button" class="link addr-add" data-addr-add>+ Thêm địa chỉ mới</button>' +
      '<div class="addr-new" data-addr-new hidden>' +
      '<label><span>Địa chỉ <b class="req">*</b></span><textarea name="address" rows="2" maxlength="300" placeholder="số nhà, đường, tổ, ấp, xã; dặn thêm nếu cần" aria-label="Địa chỉ mới"></textarea></label>' +
      '<label><span>SĐT nhận <b class="req">*</b></span><input name="phone" maxlength="30" inputmode="tel" placeholder="số người nhận hàng" aria-label="SĐT nhận"></label>' +
      '<p class="error" data-addr-err role="alert" hidden></p>' +
      '<p class="hint">Lưu là vào sổ địa chỉ của khách ngay, và chọn cho đơn này.</p>' +
      '<div class="addr-acts"><button type="button" class="btn" data-addr-cancel>Hủy</button><button type="button" class="btn primary" data-addr-save>Lưu và chọn <kbd>Ctrl+Enter</kbd></button></div>' +
      '</div></div></div>';
    document.body.appendChild(box);

    box.addEventListener('mousedown', function (e) { if (e.target === box) close(); });
    q('[data-addr-x]').addEventListener('click', close);
    q('[data-addr-q]').addEventListener('input', function () { clearTimeout(timer); timer = setTimeout(load, 150); });
    q('[data-addr-add]').addEventListener('click', openNew);
    q('[data-addr-cancel]').addEventListener('click', closeNew);
    q('[data-addr-save]').addEventListener('click', save);
    q('[data-addr-res]').addEventListener('click', function (e) {
      var o = e.target.closest('.o');
      if (o) pick(o.dataset.a, o.dataset.p, '');
    });
    box.addEventListener('keydown', function (e) {
      var isNew = !q('[data-addr-new]').hidden;
      if (isNew) {
        if (e.key === 'Enter' && (e.ctrlKey || e.target.name === 'phone')) { e.preventDefault(); e.stopPropagation(); enterAt = Date.now(); save(); }
        return;
      }
      if (e.target !== q('[data-addr-q]')) return;
      var rows = [].slice.call(box.querySelectorAll('[data-addr-res] .o'));
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        if (!rows.length) return;
        kb = e.key === 'ArrowDown' ? Math.min(kb + 1, rows.length - 1) : Math.max(kb - 1, 0);
        mark(rows);
      } else if (e.key === 'Enter') {
        e.preventDefault(); e.stopPropagation();
        // Danh sách chưa lọc theo chữ vừa gõ: tải lại rồi mới xử lý Enter (không chọn theo danh sách cũ).
        if (q('[data-addr-q]').value !== shownQ) { clearTimeout(timer); enterWait = true; load(); return; }
        enter();
      }
    });
    // Khung chọn đang mở: Esc đóng khung chọn (hoặc phần thêm) trước mọi khung khác; phím tắt của trang (F…, Alt+số)
    // không chạy, để không đổi nháp, mở thanh toán sau lưng khung.
    window.addEventListener('keydown', function (e) {
      if (box.hidden) return;
      if (e.key === 'Escape') {
        e.preventDefault(); e.stopImmediatePropagation();
        if (!q('[data-addr-new]').hidden) closeNew(); else close();
      } else if ((/^F\d+$/.test(e.key) && e.key !== "F5") || (e.altKey && /^\d$/.test(e.key))) {
        e.preventDefault(); e.stopImmediatePropagation();
      }
    }, true);
    // Tab không ra ngoài khung đang mở.
    box.addEventListener('focusout', function (e) {
      if (!box.hidden && e.relatedTarget && !box.contains(e.relatedTarget)) q('[data-addr-q]').focus();
    });
  }

  function enter() {
    var rows = [].slice.call(box.querySelectorAll('[data-addr-res] .o'));
    if (rows.length && kb >= 0) { enterAt = Date.now(); pick(rows[kb].dataset.a, rows[kb].dataset.p, ''); }
    else if (!rows.length) openNew();
  }

  function mark(rows) {
    rows.forEach(function (o, i) { o.classList.toggle('on', i === kb); });
    if (rows[kb]) rows[kb].scrollIntoView({ block: 'nearest' });
  }

  function load() {
    var my = ++seq, text = q('[data-addr-q]').value;
    fetch('/customers/' + opts.cust + '/addresses?q=' + encodeURIComponent(text), { headers: { 'HX-Request': 'true' }, credentials: 'same-origin' })
      .then(function (r) { return r.text().then(function (t) { return { ok: r.ok, t: t }; }); })
      .then(function (r) {
        if (my !== seq || box.hidden) return;
        var res = q('[data-addr-res]');
        if (!r.ok) { enterWait = false; res.innerHTML = '<div class="addr-empty error">Không đọc được sổ địa chỉ.</div>'; return; }
        res.innerHTML = r.t;
        shownQ = text;
        var cur = key(opts.current), rows = [].slice.call(res.querySelectorAll('.o'));
        kb = text ? (rows.length ? 0 : -1) : -1;
        rows.forEach(function (o, i) {
          if (key(o.dataset.a) !== cur) return;
          o.classList.add('cur');
          var s = document.createElement('span'); s.className = 'mark'; s.textContent = ' ✓ đang chọn';
          o.insertBefore(s, o.querySelector('small'));
          if (!text) kb = i;
        });
        mark(rows);
        if (enterWait && q('[data-addr-q]').value === text) { enterWait = false; enter(); }
      });
  }

  function pick(address, phone, message) {
    var o = opts;
    close();
    if (o.onPick) o.onPick(address, phone, message);
  }

  function openNew() {
    var n = q('[data-addr-new]');
    n.querySelector('textarea').value = q('[data-addr-q]').value.trim();
    n.querySelector('[name=phone]').value = '';
    q('[data-addr-err]').hidden = true;
    q('[data-addr-add]').hidden = true;
    n.hidden = false;
    n.querySelector('textarea').focus();
  }
  function closeNew() {
    q('[data-addr-new]').hidden = true;
    q('[data-addr-add]').hidden = false;
    q('[data-addr-q]').focus();
  }

  // save: một lần gửi một lúc; kết quả về sau khi khung đã đóng (Esc) thì vẫn báo, không chọn.
  function save() {
    if (saving) return;
    saving = true;
    var o = opts, n = q('[data-addr-new]'), err = q('[data-addr-err]');
    var body = new URLSearchParams({ address: n.querySelector('textarea').value, phone: n.querySelector('[name=phone]').value });
    fetch('/customers/' + o.cust + '/addresses', { method: 'POST', body: body, headers: { 'HX-Request': 'true' }, credentials: 'same-origin' })
      .then(function (r) {
        saving = false;
        if (r.ok) return r.json().then(function (j) { if (opts === o) pick(j.address, j.phone, j.message); });
        return r.text().then(function (t) {
          if (opts !== o) return;
          err.textContent = /^text\/plain/.test(r.headers.get('Content-Type') || '') ? t : 'Không lưu được (lỗi ' + r.status + ')';
          err.hidden = false;
        });
      }, function () { saving = false; if (opts === o) { err.textContent = 'Mất kết nối, thử lại'; err.hidden = false; } });
  }

  function close() {
    if (!box || box.hidden) return;
    box.hidden = true;
    var back = opts && opts.back;
    opts = null;
    if (back && back.focus) back.focus();
  }

  window.AddrPick = {
    open: function (o) {
      // Enter chọn dòng rồi trả con trỏ về ô địa chỉ: cùng phím Enter đó có thể "bấm" ô (o.byKey), không mở lại.
      if (o.byKey && Date.now() - enterAt < 400) return;
      if (!box) build();
      opts = o;
      q('[data-addr-title]').textContent = 'Địa chỉ giao · ' + (o.code || '');
      q('[data-addr-q]').value = '';
      shownQ = null; enterWait = false;
      q('[data-addr-res]').innerHTML = '';
      q('[data-addr-new]').hidden = true;
      q('[data-addr-add]').hidden = false;
      box.hidden = false;
      q('[data-addr-q]').focus();
      load();
    },
    close: close,
    isOpen: function () { return !!box && !box.hidden; }
  };
})();
