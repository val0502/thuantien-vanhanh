// Phiếu kiểm (specs/006-nhap-hang câu chuyện 5) [KH-04]. Đổi ô của một dòng: gửi các ô của dòng tới
// POST /counts/{id}/lines/{lid}, thay dòng bằng mảnh máy chủ vẽ, giữ ô đang gõ. Dòng chờ lý do (data-pending) làm mờ
// Gửi chủ duyệt. Thêm hàng lẻ: tìm qua GET /sales/products (JSON), bấm một hàng thì gửi biểu mẫu thêm.
(function () {
  'use strict';
  var seq = {}, inflight = 0; // inflight: số dòng đang lưu

  function esc(s) { return String(s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); }
  function money(n) { return (n < 0 ? '-' : '') + String(Math.abs(n)).replace(/\B(?=(\d{3})+(?!\d))/g, '.'); }

  function sum() {
    var rows = document.querySelectorAll('tr[data-kk-line]'), diffs = 0, total = 0, pending = 0;
    rows.forEach(function (tr) {
      if (tr.dataset.diff !== '0') { diffs++; total += +tr.dataset.val || 0; }
      if (tr.dataset.pending === '1') pending++;
    });
    var d = document.querySelector('[data-kk-diffs]'); if (d) d.textContent = diffs;
    var t = document.querySelector('[data-kk-total]'); if (t) t.textContent = money(total);
    var send = document.querySelector('[data-kk-send]'); if (send) send.disabled = pending > 0 || inflight > 0;
    var hint = document.querySelector('[data-kk-hint]');
    if (hint) hint.textContent = pending ? 'Dòng lệch phải có lý do trước khi gửi' : 'Dòng để trống = không đếm, không đổi tồn';
  }

  function post(tr, focusName) {
    var lid = tr.dataset.kkLine, my = (seq[lid] = (seq[lid] || 0) + 1);
    var body = new URLSearchParams();
    tr.querySelectorAll('input[name], select[name]').forEach(function (el) {
      if (el.type === 'checkbox') { if (el.checked) body.append(el.name, el.value); } else body.append(el.name, el.value);
    });
    inflight++;
    sum(); // Gửi mờ ngay, trước khi bấm Gửi kịp tới nút
    fetch('/counts/' + tr.dataset.count + '/lines/' + lid, { method: 'POST', body: body, credentials: 'same-origin' })
      .then(function (r) { inflight--; if (r.status >= 500 || r.status === 404) throw new Error(); return r.text(); }, function (e) { inflight--; throw e; })
      .then(function (html) {
        if (my !== seq[lid]) return;
        var cur = document.querySelector('tr[data-kk-line="' + lid + '"]');
        if (!cur) return;
        cur.outerHTML = html;
        sum();
        var now = document.querySelector('tr[data-kk-line="' + lid + '"]');
        var el = focusName && now && now.querySelector('[name="' + focusName + '"]');
        if (el) el.focus();
      })
      .catch(function () { sum(); alert('Không ghi được số đếm (mất mạng?)'); });
  }

  document.addEventListener('change', function (e) {
    var tr = e.target.closest && e.target.closest('tr[data-kk-line]');
    if (!tr || !e.target.name) return;
    var next = document.activeElement && document.activeElement !== e.target && tr.contains(document.activeElement) ? document.activeElement.name : '';
    post(tr, next || (e.target.name === 'qty' ? '' : e.target.name));
  });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Enter' && e.target.closest && e.target.closest('tr[data-kk-line]')) { e.preventDefault(); e.target.blur(); }
  });
  document.addEventListener('submit', function (e) {
    var msg = e.target.dataset && e.target.dataset.confirm;
    if (msg && !confirm(msg)) e.preventDefault();
  });

  // Thêm hàng lẻ.
  var findSeq = 0, timer;
  document.addEventListener('input', function (e) {
    if (!e.target.matches || !e.target.matches('[data-kk-find]')) return;
    clearTimeout(timer);
    var q = e.target.value.trim();
    timer = setTimeout(function () { find(q); }, 200);
  });
  function find(q) {
    var box = document.querySelector('[data-kk-hits]'), my = ++findSeq;
    if (!box) return;
    if (!q) { box.hidden = true; box.innerHTML = ''; return; }
    fetch('/sales/products?q=' + encodeURIComponent(q), { headers: { Accept: 'application/json' }, credentials: 'same-origin' })
      .then(function (r) { if (!r.ok) throw new Error(); return r.json(); })
      .then(function (list) {
        if (my !== findSeq) return;
        list = list || [];
        box.innerHTML = list.length ? list.map(function (h) {
          return '<div class="hit" data-kk-hit="' + h.id + '"><code>' + esc(h.code) + '</code> <b>' + esc(h.name) + '</b> <span class="muted">· ' + esc(h.base_unit) + '</span></div>';
        }).join('') : '<p class="muted hit-none">Không có hàng khớp</p>';
        box.hidden = false;
      })
      .catch(function () { if (my === findSeq) alert('Không tìm được hàng (mất mạng?)'); });
  }
  document.addEventListener('click', function (e) {
    var hit = e.target.closest && e.target.closest('[data-kk-hit]');
    if (!hit) return;
    if (inflight > 0 || document.querySelector('tr[data-kk-line][data-pending="1"]')) {
      alert('Chọn lý do cho dòng lệch (hoặc chờ lưu xong) trước khi thêm hàng: thêm hàng tải lại trang.');
      return;
    }
    var f = document.querySelector('[data-kk-addform]');
    f.querySelector('[name=product]').value = hit.dataset.kkHit;
    f.submit();
  });

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', sum); else sum();
})();
