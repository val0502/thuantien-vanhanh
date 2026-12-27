// Trang Tài khoản (specs/007-tai-khoan-phan-quyen câu chuyện 1): mở, đóng khung tạo tài khoản, đặt lại mật khẩu;
// chọn nhân viên thì chọn sẵn vai trò gợi ý theo chức vụ; bấm dòng mở tài khoản. Lưu đi qua biểu mẫu thường.
(function () {
  'use strict';
  function open(id) { var d = document.getElementById(id); if (d && !d.open) d.showModal(); }
  document.querySelectorAll('dialog[data-acc-open]').forEach(function (d) { d.showModal(); });
  document.addEventListener('click', function (e) {
    if (e.target.closest('[data-acc-new]')) { open('acc-new'); return; }
    if (e.target.closest('[data-acc-reset]')) { open('acc-reset'); return; }
    var c = e.target.closest('[data-acc-close]');
    if (c) { c.closest('dialog').close(); return; }
    var row = e.target.closest('tr[data-href]');
    if (row && !e.target.closest('a, button, input, select, label')) location.href = row.dataset.href;
  });
  document.addEventListener('submit', function (e) {
    var msg = e.target.dataset && e.target.dataset.confirm;
    if (msg && !confirm(msg)) e.preventDefault();
  });
  document.addEventListener('change', function (e) {
    var emp = e.target.closest('[data-acc-emp]');
    if (!emp) return;
    var opt = emp.options[emp.selectedIndex], role = document.querySelector('[data-acc-role]');
    var hint = document.querySelector('[data-acc-hint]');
    var sug = opt && opt.dataset.role;
    if (sug && sug !== '0' && role) { role.value = sug; }
    if (hint) hint.hidden = !(sug && sug !== '0');
  });
})();
