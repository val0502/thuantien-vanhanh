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
  // Bảng quyền (câu chuyện 2.1, 2.4): đổi một ô là lưu ngay, máy chủ vẽ lại bảng (lỗi hiện trong bảng).
  document.addEventListener('change', function (e) {
    var grid = e.target.closest('[data-perm-url]');
    if (!grid || !e.target.matches('input')) return;
    var v = e.target.type === 'radio' ? { perm: e.target.dataset.perm, state: e.target.value } : { perm: e.target.value, on: e.target.checked ? '1' : '' };
    htmx.ajax('POST', grid.dataset.permUrl, { target: '#perm-grid', select: '#perm-grid', swap: 'outerHTML', values: v });
  });
  // Đổi vai trò (câu chuyện 2.6): có quyền riêng thì hỏi trước, ghi số quyền riêng sẽ bỏ.
  document.addEventListener('change', function (e) {
    var sel = e.target.closest('[data-role-form] select');
    if (!sel) return;
    var n = +sel.dataset.overrides;
    if (n && !confirm(sel.dataset.user + ' đang có ' + n + ' quyền riêng. Đổi vai trò sẽ bỏ các quyền riêng này và lấy quyền của vai trò mới. Đổi?')) {
      sel.value = sel.querySelector('option[selected]').value;
      return;
    }
    sel.form.submit();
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
