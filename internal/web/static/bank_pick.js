// Ô chọn ngân hàng có tìm (specs/009-so-quy FR-902, câu chuyện 7; bản vẽ 16 tab 1) [TC-01]. Mỗi
// [data-bank-pick] có input ẩn name=bank (mã ngân hàng: VCB, VBA…) và ô gõ [data-bank-q]. Danh sách lấy từ
// <script type="application/json" id="bank-list">. Tên cũ gõ tay (data-legacy) hiện kèm nhãn "chọn lại ngân hàng".
(function () {
  "use strict";
  var list = null;
  function banks() {
    if (!list) {
      var el = document.getElementById("bank-list");
      try { list = el ? JSON.parse(el.textContent) : []; } catch (e) { list = []; }
      list.forEach(function (b) { b.k = [fold(b.code), fold(b.short), fold(b.name)]; });
    }
    return list;
  }
  function fold(s) {
    return (s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[đĐ]/g, "d").toLowerCase().replace(/\s+/g, "");
  }
  function byCode(c) { return banks().filter(function (b) { return b.code === c; })[0]; }
  function search(q) {
    var k = fold(q), out = [], rest = [];
    banks().forEach(function (b) {
      if (!k) { out.push(b); return; }
      if (b.k[0].indexOf(k) === 0 || b.k[1].indexOf(k) === 0) out.push(b);
      else if (b.k[2].indexOf(k) >= 0 || b.k[1].indexOf(k) >= 0) rest.push(b);
    });
    return out.concat(rest).slice(0, 40);
  }
  function label(b) { return b.short + " · " + b.bin; }

  function setup(box) {
    if (box.dataset.ready) return;
    box.dataset.ready = "1";
    var hid = box.querySelector("input[type=hidden]"), q = box.querySelector("[data-bank-q]");
    var drop = document.createElement("div"), note = document.createElement("small"), cur = -1, shown = [], swallow = false;
    drop.className = "bank-drop"; drop.hidden = true; drop.setAttribute("role", "listbox");
    note.className = "bank-note"; box.appendChild(drop); box.appendChild(note);
    function show(b) {
      if (b) {
        q.value = label(b);
        note.textContent = b.qr ? "" : "Ngân hàng này không tạo được mã QR";
        note.classList.remove("legacy");
      } else if (box.dataset.legacy && !hid.value) {
        q.value = box.dataset.legacy;
        note.textContent = "chọn lại ngân hàng";
        note.classList.add("legacy");
      }
    }
    function pick(b) {
      hid.value = b.code; show(b); close();
      hid.dispatchEvent(new Event("change", { bubbles: true }));
    }
    function close() { drop.hidden = true; cur = -1; }
    function render() {
      var sel = hid.value && byCode(hid.value);
      shown = search(sel && q.value === label(sel) ? "" : q.value); // ô đang hiện ngân hàng đã chọn: cả danh sách
      drop.innerHTML = "";
      if (!shown.length) {
        var e = document.createElement("div"); e.className = "empty"; e.textContent = "Không có ngân hàng khớp";
        drop.appendChild(e);
      }
      shown.forEach(function (b, i) {
        var o = document.createElement("div");
        o.className = "o" + (i === cur ? " cur" : "") + (b.code === hid.value ? " on" : "");
        o.setAttribute("role", "option"); o.dataset.code = b.code;
        var t = document.createElement("b"); t.textContent = b.short;
        var m = document.createElement("small"); m.textContent = " " + b.code + " · " + b.name + (b.qr ? "" : " · không tạo được QR");
        o.appendChild(t); o.appendChild(m);
        o.addEventListener("mousedown", function (ev) { ev.preventDefault(); pick(b); });
        drop.appendChild(o);
      });
      drop.hidden = false;
    }
    q.addEventListener("focus", function () { q.select(); render(); });
    q.addEventListener("click", function () { if (drop.hidden) { q.select(); render(); } }); // bấm lại sau khi đã chọn
    q.addEventListener("input", function () { cur = shown.length ? 0 : -1; render(); });
    q.addEventListener("keydown", function (e) {
      if (drop.hidden && (e.key === "ArrowDown" || e.key === "ArrowUp")) { render(); }
      if (e.key === "ArrowDown") { e.preventDefault(); cur = Math.min(cur + 1, shown.length - 1); render(); }
      else if (e.key === "ArrowUp") { e.preventDefault(); cur = Math.max(cur - 1, 0); render(); }
      else if (e.key === "Enter" && !drop.hidden) {
        e.preventDefault();
        var b = shown[cur >= 0 ? cur : 0];
        if (b) { pick(b); swallow = true; } // phím Enter này chỉ để chọn: không gửi biểu mẫu (keypress bên dưới)
      } else if (e.key === "Escape" && !drop.hidden) { e.preventDefault(); e.stopPropagation(); show(byCode(hid.value)); close(); }
    });
    q.addEventListener("keypress", function (e) { if (e.key === "Enter" && swallow) e.preventDefault(); });
    q.addEventListener("keyup", function (e) { if (e.key === "Enter") swallow = false; });
    q.addEventListener("blur", function () {
      // Gõ đúng mã hoặc tên viết tắt mà không chọn: tự lấy; còn lại trả về ngân hàng đã chọn.
      var k = fold(q.value), exact = banks().filter(function (b) { return b.k[0] === k || b.k[1] === k; })[0];
      if (exact) pick(exact); else { show(byCode(hid.value)); close(); }
    });
    show(byCode(hid.value));
  }
  function scan(root) { (root || document).querySelectorAll("[data-bank-pick]").forEach(setup); }
  window.BankPick = { scan: scan, byCode: byCode };
  document.addEventListener("DOMContentLoaded", function () { scan(); });
  document.addEventListener("htmx:afterSettle", function (e) { scan(e.target); });

  // Trang Thiết lập, tab Tài khoản ngân hàng: Sửa mở dòng sửa, Hủy đóng.
  document.addEventListener("click", function (e) {
    var ed = e.target.closest("[data-bank-edit]");
    if (ed) {
      var row = document.querySelector('[data-bank-editrow="' + ed.dataset.bankEdit + '"]');
      if (row) { row.hidden = false; var f = row.querySelector("[data-bank-q]"); if (f) f.focus(); }
      return;
    }
    var c = e.target.closest("[data-bank-cancel]");
    if (c) { var r = c.closest("[data-bank-editrow]"); if (r) r.hidden = true; }
  });
  document.addEventListener("submit", function (e) {
    var f = e.target.closest("form");
    if (f && /\/deactivate$/.test(f.getAttribute("action") || "") && !confirm("Thôi dùng tài khoản này? Không còn ở ô chọn lúc thu, chi; sổ cũ giữ.")) e.preventDefault();
  });
})();
