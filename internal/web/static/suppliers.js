// Trang Nhà cung cấp (specs/006-nhap-hang câu chuyện 3): bấm dòng mở chi tiết, "Trả hết" điền số đang nợ, khung thêm
// nhà cung cấp gửi POST /suppliers (JSON) rồi sang trang NCC mới.
(function () {
  'use strict';
  document.addEventListener('click', function (e) {
    var full = e.target.closest('[data-sup-full]');
    if (full) { e.preventDefault(); document.getElementById('sup-amount').value = full.dataset.supFull; return; }
    if (e.target.closest('[data-sup-new]')) {
      var d = document.getElementById('sup-new');
      d.querySelector('form').reset();
      d.querySelector('[data-sup-err]').hidden = true;
      d.showModal();
      d.querySelector('input[name=name]').focus();
      return;
    }
    if (e.target.closest('[data-sup-close]')) { document.getElementById('sup-new').close(); return; }
    var row = e.target.closest('tr[data-href]');
    if (row && !e.target.closest('a')) location.href = row.dataset.href;
  });
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (!f.matches('[data-sup-new-form]')) return;
    e.preventDefault();
    var err = f.querySelector('[data-sup-err]');
    fetch('/suppliers', { method: 'POST', body: new URLSearchParams(new FormData(f)), credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(function (r) {
        if (!r.ok) return r.text().then(function (t) { throw new Error(t.trim() || 'Lỗi máy chủ'); });
        return r.json();
      })
      .then(function (s) { location.href = '/suppliers/' + s.id; })
      .catch(function (e2) { err.textContent = e2.message; err.hidden = false; });
  });
})();
