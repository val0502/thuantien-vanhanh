// Phần JS tự viết của giao diện (plan.md, sửa 14/12/2026): popup, dòng mở chi tiết, đổi tab, ảnh lỗi.
// Mọi dữ liệu vẫn do máy chủ dựng thành HTML; file này chỉ mở, đóng, ẩn, hiện.
(function () {
  "use strict";

  // Form lỗi trả 422 kèm mảnh form có lỗi từng ô: cho htmx thay mảnh như khi thành công.
  document.addEventListener("htmx:beforeSwap", function (e) {
    if (e.detail.xhr && e.detail.xhr.status === 422) {
      e.detail.shouldSwap = true;
      e.detail.isError = false;
    }
  });

  function popup() { return document.getElementById("popup"); }

  // Mảnh vừa nạp vào popup thì mở popup.
  document.addEventListener("htmx:afterSwap", function (e) {
    var p = popup();
    if (p && e.detail.target && e.detail.target.id === "popup-body" && !p.open) {
      p.showModal();
    }
  });

  // Đóng popup: nút ✕, nút có data-close; đóng xong dọn nội dung.
  document.addEventListener("click", function (e) {
    var c = e.target.closest("[data-close]");
    if (c && c.closest("#popup")) {
      e.preventDefault();
      popup().close();
    }
  });
  document.addEventListener("close", function (e) {
    if (e.target.id === "popup") {
      document.getElementById("popup-body").innerHTML = "";
    }
  }, true);

  // Lưu, xác nhận xong (máy chủ gửi HX-Trigger: catalog-changed): đóng popup; bảng tự tải lại.
  document.addEventListener("catalog-changed", function () {
    var p = popup();
    if (p && p.open) { p.close(); }
  });

  // Bấm dòng hàng: mở phần chi tiết ngay dưới; bấm lại thì đóng (tiêu chí 3.11).
  // Bấm dòng nhóm: xổ, gập các hàng của nhóm (tiêu chí 3.8).
  document.addEventListener("click", function (e) {
    if (e.target.closest("a, button, input, select, textarea, label, dialog")) { return; }
    var tab = e.target.closest("[data-tab]");
    if (tab) {
      var box = tab.closest(".detail");
      box.querySelectorAll("[data-tab]").forEach(function (t) { t.classList.toggle("on", t === tab); });
      box.querySelectorAll("[data-panel]").forEach(function (p) { p.hidden = p.dataset.panel !== tab.dataset.tab; });
      return;
    }
    var row = e.target.closest("tr[data-row]");
    if (row) {
      var next = row.nextElementSibling;
      if (next && next.classList.contains("detail")) {
        next.remove();
        row.classList.remove("open");
        return;
      }
      row.classList.add("open");
      htmx.ajax("GET", row.dataset.row, { target: row, swap: "afterend" });
      return;
    }
    var group = e.target.closest("tr[data-family]");
    if (group) {
      var id = group.dataset.family;
      var kids = document.querySelectorAll('tr[data-member-of="' + id + '"]');
      if (kids.length && !group.classList.contains("partial")) {
        var open = group.classList.toggle("open");
        kids.forEach(function (k) {
          k.hidden = !open;
          var d = k.nextElementSibling;
          if (!open && d && d.classList.contains("detail")) { d.remove(); k.classList.remove("open"); }
        });
        return;
      }
      group.classList.remove("partial");
      kids.forEach(function (k) {
        var d = k.nextElementSibling;
        if (d && d.classList.contains("detail")) { d.remove(); }
        k.remove();
      });
      group.classList.add("open");
      htmx.ajax("GET", group.dataset.rows, { target: group, swap: "afterend" });
    }
  });

  // Ảnh không tải được: gỡ thẻ ảnh để lộ hình giữ chỗ cùng kích thước (tiêu chí 4.11).
  document.addEventListener("error", function (e) {
    var img = e.target;
    if (img && img.tagName === "IMG" && img.closest(".img-box")) { img.remove(); }
  }, true);
})();
