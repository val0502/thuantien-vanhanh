// Trang Phiếu nhập mới (specs/006-nhap-hang câu chuyện 1). Mỗi lần đổi ô: gửi cả biểu mẫu tới POST /purchases/preview,
// thay #pn bằng mảnh máy chủ vẽ (máy chủ tính kg, tiền xe, giá vốn). Thêm hàng: tìm qua GET /sales/products (JSON),
// bấm một hàng thì thêm dòng ẩn rồi tính lại. Ô chọn NCC dòng cuối "+ Thêm nhà cung cấp mới…" mở khung thêm.
(function () {
  'use strict';
  var seq = 0;

  function form() { return document.getElementById('pn'); }
  function esc(s) { return String(s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; }); }

  // typed: giá trị các ô gõ chữ (theo id) để biết ô nào người nhập gõ thêm trong lúc chờ máy chủ.
  function typed(f) {
    var m = {};
    [].forEach.call(f.querySelectorAll('input[id]'), function (i) { if (i.type !== 'hidden' && i.type !== 'checkbox' && i.type !== 'radio' && !i.matches('[data-pn-find]')) m[i.id] = i.value; });
    return m;
  }

  // refresh gửi biểu mẫu để máy chủ tính lại; kết quả của lần gửi cũ về muộn thì bỏ. Giữ ô đang gõ sau khi thay; ô gõ
  // thêm trong lúc chờ (máy chủ chậm) được chép sang biểu mẫu mới rồi tính lại lần nữa.
  function refresh(focusId) {
    var f = form();
    if (!f) return;
    var my = ++seq;
    var active = focusId || (document.activeElement && document.activeElement.id);
    var sent = typed(f), atSend = document.activeElement && document.activeElement.id;
    fetch('/purchases/preview', { method: 'POST', body: new URLSearchParams(new FormData(f)), credentials: 'same-origin' })
      .then(function (r) { if (!r.ok) throw new Error('Lỗi máy chủ'); return r.text(); })
      .then(function (html) {
        if (my !== seq) return;
        var cur = form();
        var now = typed(cur), changed = false;
        var focused = document.activeElement && cur.contains(document.activeElement) && document.activeElement.id;
        if (focused && focused !== atSend && document.activeElement.tagName === 'INPUT') active = focused; // người nhập đã sang ô khác trong lúc chờ
        cur.outerHTML = html;
        Object.keys(now).forEach(function (id) {
          if (now[id] === sent[id]) return;
          var n = document.getElementById(id);
          if (n) { n.value = now[id]; changed = true; }
        });
        var el = active && document.getElementById(active);
        if (el) {
          el.focus();
          if (!changed && el.select && el.tagName === 'INPUT' && el.type !== 'checkbox' && el.type !== 'radio') el.select();
        }
        if (changed) refresh(active);
      })
      .catch(function () { if (my === seq) alert('Không tính lại được (mất mạng?)'); });
  }

  document.addEventListener('change', function (e) {
    var f = form();
    if (!f || !f.contains(e.target) || e.target.matches('[data-pn-find]')) return;
    if (e.target.matches('[data-pn-supplier]')) {
      if (e.target.value === 'new') { e.target.value = e.target.dataset.prev || ''; openSup(); return; }
      e.target.dataset.prev = e.target.value;
      return;
    }
    if (e.target.matches('[data-pn-kg]')) {
      var set = e.target.closest('td').querySelector('[data-pn-kgset]');
      set.value = e.target.value.trim() === '' ? '' : '1'; // xóa trống: lấy lại theo barem
    }
    if (e.target.matches('input[type=text], input:not([type])')) refresh(nextId(e.target));
    else refresh();
  });

  // nextId: sau khi gõ xong một ô (Tab), giữ con trỏ ở ô kế; đổi bằng chuột thì giữ ô cũ.
  var tabbed = false;
  document.addEventListener('keydown', function (e) {
    tabbed = e.key === 'Tab' || e.key === 'Enter';
    if (e.key === 'Enter' && e.target.matches('#pn input:not([data-pn-find])')) { e.preventDefault(); e.target.blur(); }
  });
  // Enter trong ô của phiếu không gửi biểu mẫu (chỉ nút Lưu gửi); keypress là chỗ trình duyệt tự gửi biểu mẫu.
  document.addEventListener('keypress', function (e) {
    if (e.key === 'Enter' && e.target.matches('#pn input')) e.preventDefault();
  });
  function nextId(el) {
    if (!tabbed) return el.id;
    var all = [].filter.call(form().querySelectorAll('input[id], select[id]'), function (x) { return x.type !== 'hidden'; });
    var i = all.indexOf(el);
    return i >= 0 && all[i + 1] ? all[i + 1].id : el.id;
  }

  document.addEventListener('click', function (e) {
    var del = e.target.closest('#pn [data-pn-del]');
    if (del) { del.closest('tr').remove(); refresh(); return; }
    var full = e.target.closest('#pn [data-pn-full]');
    if (full) { e.preventDefault(); document.getElementById('pn-paynow').value = full.dataset.pnFull; refresh(); return; }
    var hit = e.target.closest('#pn [data-pn-hit]');
    if (hit) { addLine(hit.dataset.pnHit); return; }
    if (!e.target.closest('.pn-find')) hideHits();
  });

  // Gửi Lưu bằng fetch để lỗi hiện ngay trên phiếu (máy chủ trả mảnh, 422), lưu được thì sang trang máy chủ chỉ.
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (f.id === 'pn') {
      e.preventDefault();
      var btn = f.querySelector('[data-pn-save]');
      if (btn.disabled) return;
      btn.disabled = true;
      ++seq;
      fetch('/purchases', { method: 'POST', body: new URLSearchParams(new FormData(f)), credentials: 'same-origin', headers: { 'X-Pn': '1' } })
        .then(function (r) {
          var to = r.headers.get('HX-Redirect');
          if (r.ok && to) { location.href = to; return; }
          return r.text().then(function (html) {
            if (r.status !== 422) throw new Error(html);
            form().outerHTML = html;
            var err = document.querySelector('#pn .save-err');
            if (err) err.scrollIntoView({ block: 'nearest' });
          });
        })
        .catch(function () { btn.disabled = false; alert('Chưa lưu được (mất mạng?). Bấm Lưu lại.'); });
      return;
    }
    if (f.matches('[data-pn-sup-form]')) { e.preventDefault(); saveSup(f); }
  });

  // ---- Thêm hàng ----
  var findSeq = 0, findTimer = 0, hits = [], hitOn = 0;
  document.addEventListener('input', function (e) {
    if (!e.target.matches('#pn [data-pn-find]')) return;
    clearTimeout(findTimer);
    var q = e.target.value;
    findTimer = setTimeout(function () { search(q); }, 200);
  });
  document.addEventListener('keydown', function (e) {
    if (!e.target.matches('#pn [data-pn-find]')) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); if (hits.length) { hitOn = (hitOn + (e.key === 'ArrowDown' ? 1 : -1) + hits.length) % hits.length; render(); } }
    else if (e.key === 'Enter') { e.preventDefault(); if (hits[hitOn]) addLine(hits[hitOn].id); }
    else if (e.key === 'Escape') hideHits();
  });
  function search(q) {
    var my = ++findSeq;
    q = q.trim();
    if (!q) { hits = []; hideHits(); return; }
    fetch('/sales/products?q=' + encodeURIComponent(q), { headers: { Accept: 'application/json' }, credentials: 'same-origin' })
      .then(function (r) { if (!r.ok) throw new Error(); return r.json(); })
      .then(function (list) { if (my !== findSeq) return; hits = list || []; hitOn = 0; render(); })
      .catch(function () { if (my === findSeq) alert('Không tìm được hàng (mất mạng?)'); });
  }
  function render() {
    var box = document.querySelector('#pn [data-pn-hits]');
    if (!box) return;
    box.innerHTML = hits.length ? hits.map(function (h, i) {
      return '<div class="hit' + (i === hitOn ? ' on' : '') + '" data-pn-hit="' + h.id + '"><code>' + esc(h.code) + '</code> <b>' + esc(h.name) + '</b>' +
        (h.attrs ? ' <span class="muted">' + esc(h.attrs) + '</span>' : '') + ' <span class="muted">· ' + esc(h.base_unit) + '</span></div>';
    }).join('') : '<p class="muted hit-none">Không có hàng khớp</p>';
    box.hidden = false;
  }
  function hideHits() { var box = document.querySelector('#pn [data-pn-hits]'); if (box) { box.hidden = true; box.innerHTML = ''; } }
  function addLine(pid) {
    var f = form();
    var add = f.querySelector('.pn-add');
    var tr = document.createElement('tr');
    tr.hidden = true;
    [['product', pid], ['unit', '0'], ['qty', '1'], ['kgset', ''], ['kg', ''], ['amount', '']].forEach(function (kv) {
      var i = document.createElement('input');
      i.type = 'hidden'; i.name = kv[0]; i.value = kv[1];
      tr.appendChild(i);
    });
    add.parentNode.insertBefore(tr, add);
    var n = f.querySelectorAll('tr.pn-line').length;
    hits = [];
    refresh('pn-qty-' + n);
  }

  // ---- Khung thêm nhà cung cấp ----
  function openSup() {
    var d = document.getElementById('pn-sup');
    d.querySelector('form').reset();
    d.querySelector('[data-pn-sup-err]').hidden = true;
    d.showModal();
    d.querySelector('input[name=name]').focus();
  }
  document.addEventListener('click', function (e) {
    if (e.target.closest('[data-pn-sup-close]')) document.getElementById('pn-sup').close();
  });
  function saveSup(f) {
    var err = f.querySelector('[data-pn-sup-err]');
    fetch('/suppliers', { method: 'POST', body: new URLSearchParams(new FormData(f)), credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(function (r) {
        if (!r.ok) return r.text().then(function (t) { throw new Error(t.trim() || 'Lỗi máy chủ'); });
        return r.json();
      })
      .then(function (s) {
        var sel = document.querySelector('#pn [data-pn-supplier]');
        var opt = document.createElement('option');
        opt.value = s.id; opt.textContent = s.code + ' · ' + s.name;
        sel.insertBefore(opt, sel.querySelector('option[value=new]'));
        sel.value = String(s.id);
        sel.dataset.prev = sel.value;
        document.getElementById('pn-sup').close();
      })
      .catch(function (e2) { err.textContent = e2.message; err.hidden = false; });
  }
})();
