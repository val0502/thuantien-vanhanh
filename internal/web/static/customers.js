// Trang Khách hàng, Thầu (specs/003-khach-hang câu chuyện 4, 5, 8; bản vẽ 8 tab B, C): bấm một dòng mở khung chi
// tiết; khung thu nợ ghi "Sẽ trừ…" theo số đang gõ; Sửa thông tin, Khách mới dùng khung khách của màn hình bán
// hàng (cust_form). Mọi việc gửi máy chủ bằng fetch, trả mảnh HTML vẽ lại khung.
(function () {
  'use strict';
  var sheet = document.querySelector('[data-cust-sheet]');
  if (!sheet) return;
  var box = sheet.querySelector('[data-cust-detail]');
  var detailURL = '';

  function req(method, url, body) {
    return fetch(url, { method: method, body: body, headers: { 'HX-Request': 'true' }, credentials: 'same-origin' });
  }
  function toLogin(r) { location.href = r.headers.get('HX-Redirect') || '/login'; }

  function put(html) {
    box.innerHTML = html;
    sheet.hidden = false;
    var f = box.querySelector('.addr-edit:not([hidden]) textarea') || box.querySelector('[data-cust-form] [name=name]') || box.querySelector('[name=amount]') || box.querySelector('[data-close]');
    if (f) f.focus();
  }
  function reloadRows() {
    var form = document.querySelector('form.custs');
    if (form && window.htmx) htmx.trigger(form, 'change');
  }
  function open(url) {
    detailURL = url;
    return req('GET', url).then(function (r) {
      return r.text().then(function (html) {
        if (r.status === 401) { toLogin(r); return; }
        if (!r.ok) { alert('Chưa mở được (mã lỗi ' + r.status + ')'); return; }
        put(html);
      });
    });
  }
  function close() {
    sheet.hidden = true;
    box.innerHTML = '';
    detailURL = '';
  }

  // send gửi form trong khung; kết quả là khung chi tiết mới, khung sửa (lỗi), hoặc khách vừa tạo.
  var busy = false;
  function send(form) {
    if (busy) return;
    busy = true;
    req('POST', form.getAttribute('action'), new URLSearchParams(new FormData(form))).then(function (r) {
      return r.text().then(function (html) {
        busy = false;
        if (r.status === 401) { toLogin(r); return; }
        var go = r.headers.get('HX-Redirect');
        if (go) { location.href = go; return; }
        if (!r.ok && r.status !== 422 && r.status !== 409) { alert('Chưa lưu được (mã lỗi ' + r.status + ')'); return; }
        var tmp = document.createElement('div');
        tmp.innerHTML = html;
        var made = tmp.querySelector('[data-created]');
        if (made) { open('/customers/' + made.dataset.created); reloadRows(); return; }
        put(html);
        if (r.ok) reloadRows();
      });
    }).catch(function () { busy = false; alert('Chưa lưu được (mất mạng?), thử lại'); });
  }

  // plan: dòng "Sẽ trừ…" theo số tiền, các đơn đã tick (tiêu chí 4.3).
  var planTimer = null, planSeq = 0;
  function plan(form) {
    clearTimeout(planTimer);
    planTimer = setTimeout(function () {
      var seq = ++planSeq;
      req('POST', form.getAttribute('action') + '/plan', new URLSearchParams(new FormData(form))).then(function (r) {
        return r.text().then(function (html) {
          var pb = form.querySelector('[data-plan-box]');
          if (r.ok && seq === planSeq && pb) pb.innerHTML = html;
        });
      });
    }, 150);
  }

  document.addEventListener('click', function (e) {
    var row = e.target.closest('[data-detail]');
    if (row && !e.target.closest('a')) { open(row.dataset.detail); return; }
    var nw = e.target.closest('[data-cust-new]');
    if (nw) { open('/customers/new' + (nw.dataset.custNew === 'thau' ? '?thau=1' : '')); return; }
    if (e.target === sheet || e.target.closest('[data-cust-sheet] [data-close]')) {
      // Hủy ở khung sửa: về khung chi tiết; còn lại đóng.
      if (box.querySelector('[data-cust-form]') && /^\/customers\/\d+$/.test(detailURL)) { open(detailURL); return; }
      close();
      return;
    }
    // Mục Địa chỉ giao (008 câu chuyện 2): Sửa hiện dòng sửa tại chỗ, + Thêm hiện dòng thêm ở đầu bảng, Hủy về như cũ.
    var ae = e.target.closest('[data-addr-edit]');
    if (ae) { addrRow(box.querySelector('[data-addr-editrow="' + ae.dataset.addrEdit + '"]'), box.querySelector('[data-addr-row="' + ae.dataset.addrEdit + '"]')); return; }
    if (e.target.closest('[data-addr-add]')) { addrRow(box.querySelector('[data-addr-new]'), null); return; }
    if (e.target.closest('[data-addr-cancel]')) { addrCancel(); return; }
    var ed = e.target.closest('[data-cust-edit]');
    if (ed) { open(ed.dataset.custEdit); detailURL = ed.dataset.custEdit.replace(/\?.*$/, ''); }
  });
  function addrCancel() {
    [].forEach.call(box.querySelectorAll('.addr-edit'), function (r) { r.hidden = true; });
    [].forEach.call(box.querySelectorAll('[data-addr-row]'), function (r) { r.hidden = false; });
  }
  function addrRow(edit, row) {
    addrCancel();
    if (!edit) return;
    edit.hidden = false;
    if (row) row.hidden = true;
    var t = edit.querySelector('textarea');
    t.focus();
    t.setSelectionRange(t.value.length, t.value.length);
  }
  document.addEventListener('keydown', function (e) {
    if (sheet.hidden) return;
    // Esc trong dòng sửa địa chỉ: chỉ bỏ dòng sửa. Ctrl+Enter trong dòng sửa: Lưu.
    var af = e.target.closest && e.target.closest('[data-addr-form]');
    if (af && e.key === 'Escape') { e.preventDefault(); addrCancel(); return; }
    if (af && e.key === 'Enter' && (e.ctrlKey || e.target.name === 'phone')) { e.preventDefault(); send(af); return; }
    if (e.key === 'Escape') { e.preventDefault(); close(); return; }
    var row = e.target.closest && e.target.closest('[data-detail]');
    if (row && e.key === 'Enter') open(row.dataset.detail);
  });
  document.addEventListener('keydown', function (e) {
    var row = sheet.hidden && e.key === 'Enter' && e.target.closest && e.target.closest('[data-detail]');
    if (row) { e.preventDefault(); open(row.dataset.detail); }
  });
  sheet.addEventListener('submit', function (e) {
    e.preventDefault();
    var f = e.target;
    if (f.matches('[data-delete-form]') && !confirm('Xóa khách này?')) return;
    if (f.matches('[data-addr-del]') && !confirm('Xóa "' + f.dataset.a + '" khỏi sổ địa chỉ? Đơn đã bán không đổi.')) return;
    send(f);
  });
  sheet.addEventListener('input', function (e) {
    var f = e.target.closest('[data-receipt-form]');
    if (f && e.target.name === 'amount') plan(f);
  });
  sheet.addEventListener('change', function (e) {
    var f = e.target.closest('[data-receipt-form]');
    if (f && e.target.name === 'order') plan(f);
  });

  var pre = document.querySelector('[data-open-detail]');
  if (pre) open(pre.dataset.openDetail);
})();
