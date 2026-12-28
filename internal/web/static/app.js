// Phần JS tự viết của giao diện (plan.md, sửa 14/12/2026): popup, dòng mở chi tiết, đổi tab, ảnh lỗi.
// Mọi dữ liệu vẫn do máy chủ dựng thành HTML; file này chỉ mở, đóng, ẩn, hiện.
(function () {
  "use strict";

  // Trong popup, máy chủ trả lỗi (400 file sai, 409 còn dòng lỗi, 422 form sai) kèm mảnh có lời báo:
  // cho htmx thay mảnh như khi thành công để người dùng thấy lỗi ngay trong popup.
  document.addEventListener("htmx:beforeSwap", function (e) {
    var st = e.detail.xhr && e.detail.xhr.status;
    var t = e.detail.target;
    if ((st === 400 || st === 409 || st === 422) && t && t.closest && (t.closest("#popup-body") || t.closest("[data-swap-errors]"))) {
      e.detail.shouldSwap = true;
      e.detail.isError = false;
    }
  });

  function popup() { return document.getElementById("popup"); }

  // Danh sách hàng: bỏ tham số rỗng để địa chỉ trang gọn (vd /products?brand=3 thay vì
  // /products?category=&status=active&added=&from=&to=&q=&brand=3).
  document.addEventListener("htmx:configRequest", function (e) {
    var el = e.detail.elt;
    // Nút trang (link) mang sẵn đủ bộ lọc trong địa chỉ: không thêm gì.
    if (!el || !el.closest || !el.closest("form.catalog") || el.tagName === "A") {
      return;
    }
    var p = e.detail.parameters;
    // Chia trang (giao-dien.md "Bảng danh sách" mục 3): đổi lọc, gõ tìm, đổi "Mỗi trang" thì về trang 1;
    // bảng nạp lại vì danh mục đổi (catalog-changed) thì giữ trang đang xem (ô page ẩn trong bảng).
    var ev = e.detail.triggeringEvent;
    if (ev && (ev.type === "change" || ev.type === "input")) {
      if (p instanceof FormData) { p.delete("page"); } else { delete p.page; }
      // Đổi lọc, gõ tìm thì bỏ chọn (T093); đổi "Mỗi trang" thì giữ.
      if (!(ev.target && ev.target.name === "size")) { clearSel(); }
    }
    // Nhóm hàng: đã chọn nhóm trên thì không ghi nhóm con (máy chủ tự tick nhóm con), địa chỉ gọn.
    var tree = el.closest("form.catalog").querySelector(".filters [data-tree]");
    if (tree) {
      var keep = labelsOf(tree).filter(function (l) {
        var up = treeLabel(tree, l.dataset.parent);
        return boxOf(l).checked && !(up && boxOf(up).checked);
      }).map(function (l) { return boxOf(l).value; });
      if (p instanceof FormData) {
        p.delete("category");
        keep.forEach(function (v) { p.append("category", v); });
      } else {
        p.category = keep;
      }
    }
    var keys = p instanceof FormData ? Array.from(new Set(p.keys())) : Object.keys(p);
    keys.forEach(function (k) {
      var all = p instanceof FormData ? p.getAll(k) : [].concat(p[k]);
      if (all.every(function (v) { return v === ""; }) || (k === "status" && all.length === 1 && all[0] === "active")) {
        if (p instanceof FormData) { p.delete(k); } else { delete p[k]; }
      }
    });
  });

  // ---- Thanh menu (docs/tai-lieu-chot/giao-dien.md) ----
  // Danh sách thả xuống: rê chuột mở (CSS); bấm nút cũng mở, đóng (lớp .open); bấm ra ngoài hoặc Esc thì
  // đóng. Mục không đủ chỗ dồn vào "Thêm ▾" cuối dãy; nút ☰ (điện thoại) hiện, ẩn danh sách đầy đủ.
  function closeNavMenus(except) {
    document.querySelectorAll(".nav-item.open").forEach(function (it) {
      if (it !== except) {
        it.classList.remove("open");
        var b = it.querySelector(":scope > button");
        if (b) { b.setAttribute("aria-expanded", "false"); }
      }
    });
  }
  document.addEventListener("click", function (e) {
    var btn = e.target.closest && e.target.closest(".nav-item.has-menu > button");
    var ham = e.target.closest && e.target.closest("[data-nav-drawer-toggle]");
    if (!e.target.closest || !e.target.closest(".nav-menu")) { closeNavMenus(btn ? btn.parentElement : null); }
    if (btn) {
      var open = btn.parentElement.classList.toggle("open");
      btn.setAttribute("aria-expanded", open ? "true" : "false");
    }
    if (ham) {
      setDrawer(document.getElementById("nav-drawer").hidden);
    } else if (!e.target.closest || !e.target.closest("#nav-drawer")) {
      setDrawer(false);
    }
  });
  // setDrawer mở, đóng danh sách ☰ (điện thoại).
  function setDrawer(open) {
    var d = document.getElementById("nav-drawer");
    var ham = document.querySelector("[data-nav-drawer-toggle]");
    if (!d || !ham) { return; }
    d.hidden = !open;
    ham.setAttribute("aria-expanded", open ? "true" : "false");
  }
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape") { return; }
    var d = document.getElementById("nav-drawer");
    if (d && !d.hidden) {
      setDrawer(false);
      document.querySelector("[data-nav-drawer-toggle]").focus();
      return;
    }
    var open = document.querySelector(".nav-item.open");
    if (open) {
      closeNavMenus(null);
      var b = open.querySelector(":scope > button");
      if (b) { b.focus(); }
    }
  });

  // fitNav dồn mục cuối dãy vào "Thêm ▾" cho tới khi dãy vừa chỗ; dãy không lấn qua phần bên phải.
  function fitNav() {
    var items = document.querySelector("[data-nav-items]");
    if (!items) { return; }
    var old = items.querySelector(".nav-more");
    var wasOpen = !!(old && old.classList.contains("open"));
    if (old) { old.remove(); }
    var kids = Array.prototype.slice.call(items.children);
    kids.forEach(function (k) { k.hidden = false; });
    if (items.clientWidth === 0) { return; } // điện thoại: dãy mục ẩn, dùng nút ☰
    function width() {
      var w = 0;
      Array.prototype.forEach.call(items.children, function (k) { if (!k.hidden) { w += k.offsetWidth; } });
      return w;
    }
    if (width() <= items.clientWidth) { return; }
    var more = document.createElement("div");
    more.className = "nav-item has-menu nav-more";
    more.innerHTML = '<button type="button" aria-haspopup="true" aria-expanded="false">Thêm <span class="caret">▾</span></button><div class="nav-menu"></div>';
    items.appendChild(more);
    var moved = [];
    for (var i = kids.length - 1; i >= 0 && width() > items.clientWidth; i--) {
      kids[i].hidden = true;
      moved.unshift(kids[i]);
    }
    var menu = more.querySelector(".nav-menu");
    moved.forEach(function (k) {
      var link = k.querySelector(":scope > a");
      if (link) {
        var a = link.cloneNode(true);
        if (k.classList.contains("on")) { a.classList.add("on"); }
        menu.appendChild(a);
        return;
      }
      var grp = document.createElement("div");
      grp.className = "nav-grp";
      grp.textContent = k.querySelector(":scope > button").textContent.replace("▾", "").trim();
      menu.appendChild(grp);
      k.querySelectorAll(".nav-menu a").forEach(function (sub) {
        var a = sub.cloneNode(true);
        a.classList.add("nav-more-sub");
        menu.appendChild(a);
      });
    });
    if (moved.some(function (k) { return k.classList.contains("on"); })) { more.classList.add("on"); }
    if (wasOpen) {
      more.classList.add("open");
      more.querySelector(":scope > button").setAttribute("aria-expanded", "true");
    }
  }
  var fitTimer;
  window.addEventListener("resize", function () {
    clearTimeout(fitTimer);
    fitTimer = setTimeout(fitNav, 60);
  });
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", fitNav);
  } else {
    fitNav();
  }
  // Font, ảnh tải xong có thể đổi bề rộng chữ: tính lại một lần nữa.
  window.addEventListener("load", fitNav);
  if (document.fonts && document.fonts.ready) { document.fonts.ready.then(fitNav); }

  // Điện thoại: nút "Bộ lọc" hiện, ẩn thanh lọc.
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-toggle-filters]");
    var f = document.getElementById("filters");
    if (b && f) {
      f.classList.toggle("open");
    }
  });

  // ---- Thanh lọc bên trái (docs/tai-lieu-chot/giao-dien.md "Thanh lọc bên trái") ----
  // Ô chọn (.combo): danh sách bật ra khi ô có focus (CSS :focus-within); gõ để lọc danh sách, gõ không
  // dấu được; Esc đóng. Nhóm hàng (data-tree): tick nhóm lớn kéo nhóm con, nhóm con thiếu thì nhóm lớn
  // thành (–). Nhãn × và "Bỏ chọn" bỏ tick rồi lọc lại tại chỗ (link chỉ dùng khi không có JS).
  function fold(s) {
    return s.toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "").replace(/đ/g, "d");
  }
  function labelsOf(combo) { return Array.prototype.slice.call(combo.querySelectorAll(".combo-pop label")); }
  function boxOf(l) { return l.querySelector("input"); }

  // searchCombo lọc danh sách theo chữ gõ; khi tìm, nhóm hàng ghi cả đường dẫn.
  function searchCombo(combo) {
    var q = fold(combo.querySelector(".combo-q").value.trim()), any = false;
    var pop = combo.querySelector(".combo-pop");
    pop.classList.toggle("searching", q !== "");
    labelsOf(combo).forEach(function (l) {
      var span = l.querySelector("span");
      if (!l.dataset.label) { l.dataset.label = span.textContent; }
      var hit = !q || fold(l.dataset.path).indexOf(q) >= 0;
      l.hidden = !hit;
      any = any || hit;
      span.textContent = q && combo.hasAttribute("data-tree") ? l.dataset.path : l.dataset.label;
    });
    pop.querySelector(".combo-none").hidden = any;
  }

  // Cây nhóm: con của một nhóm (mọi cấp), nhóm trên của một nhóm.
  function kidsOf(combo, id) {
    var out = [];
    labelsOf(combo).forEach(function (l) {
      if (l.dataset.parent === id) { out.push(l); out = out.concat(kidsOf(combo, l.dataset.id)); }
    });
    return out;
  }
  function treeLabel(combo, id) { return combo.querySelector('.combo-pop label[data-id="' + id + '"]'); }

  // markTree đặt dấu (–) cho nhóm có con tick một phần, tick cho nhóm có đủ con tick (đi từ dưới lên).
  function markTree(combo) {
    labelsOf(combo).reverse().forEach(function (l) {
      var kids = labelsOf(combo).filter(function (k) { return k.dataset.parent === l.dataset.id; });
      if (!kids.length) { return; }
      var on = kids.filter(function (k) { return boxOf(k).checked; }).length;
      var part = kids.some(function (k) { return boxOf(k).indeterminate; });
      boxOf(l).checked = on === kids.length;
      boxOf(l).indeterminate = !boxOf(l).checked && (on > 0 || part);
    });
  }

  // chipsOf dựng lại nhãn đã chọn của một dòng (mục hoặc thuộc tính) từ các ô đang tick.
  function drawChips(holder) {
    var combo = holder.querySelector(".combo");
    var box = holder.querySelector(".chips");
    if (!combo || !box) { return; }
    box.textContent = "";
    var tree = combo.hasAttribute("data-tree");
    labelsOf(combo).forEach(function (l) {
      if (!boxOf(l).checked) { return; }
      if (tree) {
        var p = treeLabel(combo, l.dataset.parent);
        if (p && boxOf(p).checked) { return; } // gộp vào nhãn nhóm trên
      }
      var chip = document.createElement("span");
      chip.className = "chip";
      chip.title = tree ? l.dataset.path : (holder.querySelector(".attr-name") ? holder.querySelector(".attr-name").textContent + ": " : "") + l.dataset.path;
      var t = document.createElement("span");
      t.textContent = l.dataset.label || l.querySelector("span").textContent;
      var a = document.createElement("a");
      a.href = location.pathname + location.search; // chỉ để là link; bấm thì JS chặn ở dưới
      a.dataset.chip = boxOf(l).value;
      a.setAttribute("aria-label", "Bỏ " + chip.title);
      a.textContent = "×";
      chip.appendChild(t);
      chip.appendChild(a);
      box.appendChild(chip);
    });
  }

  // drawSection dựng lại nhãn và "Bỏ chọn" của một mục.
  function drawSection(sec) {
    var holders = sec.querySelectorAll(".attr-row");
    if (holders.length) { holders.forEach(drawChips); } else { drawChips(sec); }
    var on = sec.querySelector(".combo-pop input:checked");
    var head = sec.querySelector(".fsec-head");
    var reset = head.querySelector(".fsec-reset");
    if (on && !reset) {
      reset = document.createElement("a");
      reset.className = "fsec-reset";
      reset.href = location.pathname + location.search;
      reset.textContent = "Bỏ chọn";
      head.appendChild(reset);
    } else if (!on && reset) {
      reset.remove();
    }
  }

  // Cập nhật trước khi htmx đọc form (pha bắt, chạy trước htmx ở form): kéo nhóm con, dấu (–), nhãn.
  document.addEventListener("change", function (e) {
    var t = e.target;
    if (t.classList && t.classList.contains("combo-q")) {
      e.stopPropagation(); // ô tìm trong ô chọn không lọc danh sách hàng
      return;
    }
    var combo = t.closest && t.closest(".filters .combo");
    if (!combo) { return; }
    if (combo.hasAttribute("data-tree")) {
      var l = t.closest("label");
      kidsOf(combo, l.dataset.id).forEach(function (k) { boxOf(k).checked = t.checked; boxOf(k).indeterminate = false; });
      t.indeterminate = false;
      markTree(combo);
    }
    drawSection(combo.closest(".fsec"));
  }, true);

  document.addEventListener("input", function (e) {
    var combo = e.target.classList && e.target.classList.contains("combo-q") && e.target.closest(".combo");
    if (combo) { searchCombo(combo); }
  });

  // Bấm trong danh sách bật ra không lấy focus khỏi ô tìm: danh sách không đóng giữa chừng (Safari không
  // cho ô tick nhận focus khi bấm), gõ tiếp được ngay.
  document.addEventListener("mousedown", function (e) {
    // Cả khi bấm đúng ô vuông: chặn mousedown không làm mất tick, chỉ giữ focus ở ô tìm.
    if (e.target.closest && e.target.closest(".combo-pop")) { e.preventDefault(); }
  });

  // Rời ô chọn: xóa chữ đang tìm để lần sau mở ra đủ danh sách.
  document.addEventListener("focusout", function (e) {
    var combo = e.target.closest && e.target.closest(".filters .combo");
    if (!combo || combo.contains(e.relatedTarget)) { return; }
    var q = combo.querySelector(".combo-q");
    if (q.value) { q.value = ""; searchCombo(combo); }
  });

  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape") { return; }
    var combo = document.activeElement && document.activeElement.closest && document.activeElement.closest(".filters .combo");
    if (combo) { document.activeElement.blur(); }
  });

  // uncheck bỏ tick các ô rồi báo change một lần (htmx lọc lại, nhãn vẽ lại).
  function uncheck(boxes) {
    if (!boxes.length) { return; }
    boxes.forEach(function (b) { b.checked = false; b.indeterminate = false; });
    boxes[0].dispatchEvent(new Event("change", { bubbles: true }));
  }
  document.addEventListener("click", function (e) {
    var a = e.target.closest && e.target.closest(".filters [data-chip], .filters .fsec-reset");
    if (!a) { return; }
    e.preventDefault();
    var sec = a.closest(".fsec");
    if (a.classList.contains("fsec-reset")) {
      uncheck(Array.prototype.slice.call(sec.querySelectorAll(".combo-pop input:checked, .combo-pop input:indeterminate")));
      return;
    }
    var holder = a.closest(".attr-row") || sec;
    var box = Array.prototype.slice.call(holder.querySelectorAll(".combo-pop input")).filter(function (b) { return b.value === a.dataset.chip; })[0];
    if (box) { uncheck([box]); } else { location.href = a.href; } // không có ô (nhóm không còn): theo link của máy chủ
  });

  // Nạp trang hoặc nạp lại thanh lọc: dấu (–) của cây nhóm (HTML không ghi được trạng thái này).
  function initFilters() { document.querySelectorAll(".filters [data-tree]").forEach(markTree); }
  if (document.readyState === "loading") { document.addEventListener("DOMContentLoaded", initFilters); } else { initFilters(); }
  document.addEventListener("htmx:afterSettle", function (e) {
    var t = e.detail && e.detail.target;
    if (t && t.querySelector && (t.matches(".filters") || t.querySelector(".filters"))) { initFilters(); }
  });

  // Mảnh vừa nạp vào popup (có nội dung) thì mở popup. Máy chủ trả HX-Reswap: none (lưu xong, popup vừa
  // đóng) thì không thay gì: không mở lại với nội dung cũ (T095).
  // Mở ở afterSettle, không ở afterSwap: lúc afterSwap htmx chưa gắn hx-post vào biểu mẫu mới, bấm ngay
  // thì biểu mẫu gửi thường, tải lại cả trang (Brave 159 chậm ~20 ms, test bấm lọt vào đó; 19/12/2026).
  document.addEventListener("htmx:afterSettle", function (e) {
    var p = popup();
    var t = e.detail.target;
    var xhr = e.detail.xhr;
    if (xhr && xhr.getResponseHeader("HX-Reswap") === "none") { return; }
    if (p && t && t.id === "popup-body" && t.firstElementChild && !p.open) {
      p.showModal();
    }
  });

  // Popup đang gửi (vd đang ghi lần nhập) thì chưa cho đóng: đóng lúc đó sẽ gửi hủy chạy đua với ghi.
  function busy() {
    return !!document.querySelector("#popup-body .htmx-request, #popup-body.htmx-request");
  }

  // Đóng popup: nút ✕, nút có data-close, phím Esc; đóng xong dọn nội dung.
  document.addEventListener("click", function (e) {
    var c = e.target.closest("[data-close]");
    if (c && c.closest("#popup")) {
      e.preventDefault();
      if (!busy()) { popup().close(); }
    }
  });
  document.addEventListener("cancel", function (e) {
    if (e.target.id === "popup" && busy()) { e.preventDefault(); }
  }, true);
  // Đóng popup (✕, Hủy, Esc): việc đang dở có địa chỉ hủy (data-cancel-url, vd lần nhập đang xem trước)
  // thì báo máy chủ hủy (tiêu chí 2.13); rồi dọn nội dung.
  document.addEventListener("close", function (e) {
    if (e.target.id !== "popup") { return; }
    var body = document.getElementById("popup-body");
    var pending = body.querySelector("[data-cancel-url]");
    if (pending) {
      htmx.ajax("POST", pending.getAttribute("data-cancel-url"), { swap: "none" });
    }
    body.innerHTML = "";
  }, true);

  // Lưu, xác nhận xong (máy chủ gửi HX-Trigger: catalog-changed): việc đã xong nên bỏ địa chỉ hủy, đóng
  // popup, hiện lời báo; bảng hàng tự tải lại (nghe catalog-changed).
  document.addEventListener("catalog-changed", function (e) {
    // Danh mục đổi (lưu, ngừng, xóa, nhập file): hàng đã chọn có thể không còn khớp, bỏ chọn (review T093).
    clearSel();
    document.querySelectorAll("#popup-body [data-cancel-url]").forEach(function (el) {
      el.removeAttribute("data-cancel-url");
    });
    var p = popup();
    if (p && p.open) { p.close(); }
    if (e.detail && e.detail.message) { toast(e.detail.message); }
  });

  // notice: lời báo nhanh không đóng popup (vd tải ảnh quá lớn).
  document.addEventListener("notice", function (e) {
    if (e.detail && e.detail.message) { toast(e.detail.message); }
  });

  // toast hiện lời báo ngắn ở góc màn hình vài giây.
  var toastTimer;
  function toast(msg) {
    var t = document.getElementById("toast");
    if (!t) { return; }
    t.textContent = msg;
    t.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { t.hidden = true; }, 6000);
  }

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
      if (row.dataset.loading) { return; }
      var next = row.nextElementSibling;
      if (next && next.classList.contains("detail")) {
        next.remove();
        row.classList.remove("open");
        return;
      }
      load(row, row.dataset.row);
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
      if (group.dataset.loading) { return; }
      group.classList.remove("partial");
      kids.forEach(function (k) {
        var d = k.nextElementSibling;
        if (d && d.classList.contains("detail")) { d.remove(); }
        k.remove();
      });
      load(group, group.dataset.rows);
    }
  });

  // load nạp mảnh ngay dưới dòng tr. Đang nạp thì bấm thêm không gửi lại (tránh dòng chi tiết đôi); nạp
  // lỗi thì bỏ trạng thái mở để bấm lại được.
  function load(tr, url) {
    if (tr.dataset.loading) { return; }
    tr.dataset.loading = "1";
    tr.classList.add("open");
    htmx.ajax("GET", url, { target: tr, swap: "afterend" }).then(function () {
      delete tr.dataset.loading;
    }, function () {
      delete tr.dataset.loading;
      tr.classList.remove("open");
    });
  }
  // Phần chi tiết vừa chèn dưới dòng hàng trải hết các cột đang hiện (cách bày mỗi người một khác).
  document.addEventListener("htmx:afterSwap", function (e) {
    var tr = e.detail.target, d = tr && tr.nextElementSibling, table = tr && tr.closest && tr.closest("table");
    if (tr && tr.matches && tr.matches("tr[data-row]") && d && d.classList.contains("detail") && table) {
      d.cells[0].colSpan = table.querySelectorAll("thead th").length;
    }
  });
  // Thiếu quyền (403) khi bấm qua htmx: máy chủ trả lời báo chữ; hiện lời báo, không thay phần trang
  // (specs/007-tai-khoan-phan-quyen câu chuyện 3.2).
  document.addEventListener("htmx:responseError", function (e) {
    var x = e.detail.xhr;
    if (x && x.status === 403 && /^text\/plain/.test(x.getResponseHeader("Content-Type") || "")) {
      window.alert(x.responseText);
    }
  });
  document.addEventListener("htmx:responseError", function (e) {
    var tr = e.detail.target;
    if (tr && tr.dataset && tr.dataset.loading) {
      delete tr.dataset.loading;
      tr.classList.remove("open");
    }
  });

  // Ảnh không tải được: gỡ thẻ ảnh để lộ hình giữ chỗ cùng kích thước (tiêu chí 4.11).
  document.addEventListener("error", function (e) {
    var img = e.target;
    if (img && img.tagName === "IMG" && img.closest(".img-box")) { img.remove(); }
  }, true);

  // Dòng thuộc tính, đơn vị ở form hàng (tiêu chí 4.15): "+ Thêm …" chép dòng cuối thành dòng trống; ✕
  // xóa dòng; bảng còn 1 dòng thì ✕ xám.
  function syncRowButtons(tbody) {
    var one = tbody.rows.length <= 1;
    tbody.querySelectorAll("[data-del-row]").forEach(function (b) { b.disabled = one; });
  }
  document.addEventListener("click", function (e) {
    var add = e.target.closest("[data-add-row]");
    if (add) {
      var tbody = document.getElementById(add.dataset.addRow);
      if (!tbody || !tbody.rows.length) { return; }
      var row = tbody.rows[tbody.rows.length - 1].cloneNode(true);
      row.querySelectorAll("input").forEach(function (i) { i.value = i.name === "material_qty" ? "1" : ""; }); // hệ số mặc định 1
      row.querySelectorAll("select").forEach(function (s) { s.selectedIndex = 0; });
      row.querySelectorAll("td.note, .mat-name, .pick-list").forEach(function (el) { el.textContent = ""; });
      row.querySelectorAll("[data-picked]").forEach(function (el) { delete el.dataset.picked; });
      row.querySelectorAll(".picker").forEach(function (el) { el.dataset.unit = ""; });
      tbody.appendChild(row);
      if (window.htmx) { htmx.process(row); } // ô tìm nguyên liệu của dòng mới
      syncRowButtons(tbody);
      var first = row.querySelector("input");
      if (first) { first.focus(); }
      return;
    }
    var del = e.target.closest("[data-del-row]");
    if (del && !del.disabled) {
      var tb = del.closest("tbody");
      if (tb && tb.rows.length > 1) {
        del.closest("tr").remove();
        syncRowButtons(tb);
      }
    }
  });

  // Ô tìm nguyên liệu (tiêu chí 4.17): bấm gợi ý thì điền mã, hiện tên, đóng danh sách.
  document.addEventListener("htmx:beforeRequest", function (e) {
    var el = e.detail.elt;
    var p = el && el.name === "material" && el.closest(".picker");
    if (p && p.dataset.picked && el.value === p.dataset.picked) { e.preventDefault(); }
  });

  // Enter ở ô nguyên liệu: chọn gợi ý đầu tiên thay vì gửi cả form; Esc đóng danh sách.
  document.addEventListener("keydown", function (e) {
    var p = e.target.name === "material" && e.target.closest(".picker");
    if (!p) { return; }
    var list = p.querySelector(".pick-list");
    if (e.key === "Escape" && list.innerHTML) { list.innerHTML = ""; e.preventDefault(); e.stopPropagation(); }
    if (e.key === "Enter") {
      var first = list.querySelector("[data-pick]");
      if (first) { first.click(); }
      e.preventDefault();
    }
  });
  document.addEventListener("input", function (e) {
    var p = e.target.name === "material" && e.target.closest(".picker");
    if (!p) { return; }
    p.querySelector(".mat-name").textContent = ""; // gõ lại: tên cũ không còn đúng
    p.dataset.unit = "";
    matMean(p.closest("tr"));
  });
  // Dòng "Nghĩa là" của nguyên liệu (specs/006-nhap-hang câu chuyện 6): làm 1 [đơn vị] hàng này cần [hệ số] [đơn vị] [nguyên liệu].
  function matMean(tr) {
    var cell = tr && tr.querySelector(".mat-mean");
    if (!cell) { return; }
    var p = tr.querySelector(".picker"), name = p.querySelector(".mat-name").textContent.trim();
    var q = tr.querySelector("input[name=material_qty]").value.trim();
    var bu = document.querySelector("[name=base_unit]"), base = (bu && bu.value.trim()) || "đơn vị";
    cell.textContent = name && q ? "làm 1 " + base + " hàng này cần " + q + " " + (p.dataset.unit || "") + " " + name : "";
  }
  document.addEventListener("input", function (e) {
    if (e.target.name === "material_qty" || e.target.name === "base_unit") {
      if (e.target.name === "base_unit") { document.querySelectorAll("#mat-rows tr").forEach(matMean); } else { matMean(e.target.closest("tr")); }
    }
  });
  document.addEventListener("click", function (e) {
    document.querySelectorAll(".picker .pick-list").forEach(function (l) {
      if (!l.closest(".picker").contains(e.target)) { l.innerHTML = ""; }
    });
    var b = e.target.closest("[data-pick]");
    if (!b) { return; }
    var p = b.closest(".picker");
    if (!p) { return; }
    p.querySelector("input[name=material]").value = b.dataset.pick;
    p.dataset.picked = b.dataset.pick; // lượt tìm còn chờ (gõ ngay trước khi bấm) không mở lại danh sách
    p.querySelector(".mat-name").textContent = b.dataset.name;
    p.dataset.unit = b.dataset.unit || "";
    p.querySelector(".pick-list").innerHTML = "";
    matMean(p.closest("tr"));
  });

  // Menu "+ Thêm hàng ▾": chọn một loại hoặc bấm ra ngoài thì đóng menu. "Cột ▾": bấm ra ngoài đóng.
  document.addEventListener("click", function (e) {
    document.querySelectorAll("details.addmenu[open]").forEach(function (d) {
      if (!d.contains(e.target) || e.target.closest(".addmenu-items a")) { d.removeAttribute("open"); }
    });
    document.querySelectorAll("details.colmenu[open]").forEach(function (d) {
      if (!d.contains(e.target)) { d.removeAttribute("open"); }
    });
  });

  // ---- Bảng danh sách: chọn nhiều dòng (giao-dien.md "Bảng danh sách" mục 8, T093) ----
  // Hàng đã chọn giữ trong trang (selIds, mã số hàng): chuyển trang, đổi số dòng, đổi cột vẫn giữ; đổi lọc,
  // gõ tìm thì bỏ. Ô chọn không có name nên không đi vào bộ lọc.
  var selIds = new Set(), selGen = 0;
  function clearSel() {
    selGen++; // lượt "Chọn cả" đang chờ (theo bộ lọc cũ) về muộn thì bỏ
    selIds.clear();
    drawSel();
  }
  // shownBoxes: ô chọn của các dòng hàng đang thấy (hàng con của nhóm đang gập thì không).
  function shownBoxes() {
    return Array.prototype.filter.call(document.querySelectorAll("#rows tr[data-row] input[data-sel]"), function (b) {
      return !b.closest("tr").hidden;
    });
  }
  function fmtNum(n) { return n.toLocaleString("vi-VN"); }
  function drawSel() {
    document.querySelectorAll("#rows tr[data-row] input[data-sel]").forEach(function (b) {
      b.checked = selIds.has(b.value);
      b.closest("tr").classList.toggle("sel", b.checked);
    });
    var boxes = shownBoxes();
    var on = boxes.filter(function (b) { return b.checked; }).length;
    var all = document.querySelector("#rows input[data-sel-page]");
    if (all) {
      all.checked = boxes.length > 0 && on === boxes.length;
      all.indeterminate = on > 0 && on < boxes.length;
    }
    var bar = document.querySelector("[data-selbar]");
    if (!bar) { return; }
    // Cụm "Đã chọn" hiện thay chỗ các nút Thêm hàng, Nhập file, Xuất Excel (cùng một ô, CSS .bar-swap;
    // giao-dien.md mục 8). Cụm nào ẩn đi mà đang giữ con trỏ bàn phím thì chuyển con trỏ đi; menu đang mở
    // trong cụm nút thì đóng.
    var acts = document.querySelector("[data-bar-acts]");
    var picking = selIds.size > 0;
    if (acts && acts.hidden !== picking) {
      var moveFocus = (picking ? acts : bar).contains(document.activeElement);
      acts.hidden = picking;
      if (picking) { acts.querySelectorAll("details[open]").forEach(function (d) { d.open = false; }); }
      bar.hidden = !picking;
      // Màn cảm ứng: không đưa con trỏ vào ô tìm (bật bàn phím ảo).
      if (moveFocus && (picking || !window.matchMedia("(pointer: coarse)").matches)) {
        var to = picking ? bar.querySelector("[data-sel-none]") : document.querySelector(".list-pane input[name=q]");
        if (to) { to.focus(); }
      }
    }
    bar.hidden = !picking;
    var pager = document.querySelector("#rows [data-total]");
    var total = pager ? parseInt(pager.dataset.total, 10) : 0;
    // Giữ sẵn chỗ cho chữ dài nhất ("Đã chọn <tổng đang lọc> hàng", CSS ::after) để chọn thêm không làm
    // cụm rộng ra, đẩy Cột ▾ xuống dòng và bảng nhích (mục 8; lỗi thấy khi chữ rộng, 22/12/2026).
    var count = bar.querySelector("[data-sel-count]");
    count.textContent = "Đã chọn " + fmtNum(selIds.size) + " hàng";
    count.dataset.max = "Đã chọn " + fmtNum(Math.max(total, selIds.size)) + " hàng";
    var more = bar.querySelector("[data-sel-all]");
    more.textContent = "Chọn cả " + fmtNum(total) + " hàng đang lọc";
    more.hidden = selIds.size >= total;
    drawExport();
  }
  document.addEventListener("change", function (e) {
    var b = e.target;
    if (!b.matches || !b.matches("#rows input[data-sel], #rows input[data-sel-page]")) { return; }
    e.stopPropagation(); // không phải đổi lọc
    if (b.hasAttribute("data-sel-page")) {
      shownBoxes().forEach(function (x) {
        if (b.checked) { selIds.add(x.value); } else { selIds.delete(x.value); }
      });
    } else if (b.checked) {
      selIds.add(b.value);
    } else {
      selIds.delete(b.value);
    }
    drawSel();
  }, true);
  document.addEventListener("click", function (e) {
    var none = e.target.closest && e.target.closest("[data-sel-none]");
    var all = e.target.closest && e.target.closest("[data-sel-all]");
    if (!none && !all) { return; }
    e.preventDefault();
    if (none) {
      clearSel();
      return;
    }
    var root = document.documentElement;
    if (root.hasAttribute("data-sel-loading")) { return; }
    var q = new URLSearchParams(location.search), gen = selGen;
    q.delete("page");
    q.set("part", "ids");
    root.setAttribute("data-sel-loading", "");
    fetch("/products?" + q.toString(), { credentials: "same-origin" }).then(function (r) {
      if (!r.ok) { throw new Error(r.statusText); }
      return r.json();
    }).then(function (ids) {
      if (gen !== selGen) { return; }
      ids.forEach(function (id) { selIds.add(String(id)); });
      drawSel();
    }).catch(function (err) {
      toast("Không lấy được danh sách hàng đang lọc: " + err.message);
    }).then(function () { root.removeAttribute("data-sel-loading"); });
  });
  // Xuất Excel (T094): có hàng đã chọn thì chỉ các hàng đó; không thì mọi hàng khớp bộ lọc và ô tìm đang
  // dùng (bộ lọc lấy từ địa chỉ trang, bỏ trang và số dòng). Không lọc gì thì cả danh mục như cũ. Địa chỉ
  // của link luôn theo lúc này (mở tab mới, bấm chuột giữa cũng đúng; review T094). Chọn nhiều quá thì
  // địa chỉ quá dài: gửi bằng POST.
  var exportPostOver = 200;
  function exportQuery() {
    var q = new URLSearchParams();
    if (selIds.size) {
      selIds.forEach(function (id) { q.append("id", id); });
    } else {
      new URLSearchParams(location.search).forEach(function (v, k) {
        if (k !== "page" && k !== "size" && k !== "part") { q.append(k, v); }
      });
    }
    return q;
  }
  function drawExport() {
    var qs = selIds.size > exportPostOver ? "" : exportQuery().toString();
    document.querySelectorAll("a[data-export]").forEach(function (a) {
      a.setAttribute("href", "/catalog/export" + (qs ? "?" + qs : ""));
    });
  }
  // Xuất bảng đang xem (010 câu chuyện 6.2, T12): cột đang hiện, mọi hàng khớp bộ lọc và ô tìm lấy từ địa chỉ trang
  // lúc bấm (thanh nút không vẽ lại khi đổi lọc). Không theo hàng đã chọn.
  function exportViewHref() {
    var q = new URLSearchParams();
    new URLSearchParams(location.search).forEach(function (v, k) {
      if (k !== "page" && k !== "size" && k !== "part" && k !== "format") { q.append(k, v); }
    });
    q.set("format", "xlsx");
    return "/products?" + q.toString();
  }
  ["mousedown", "focusin", "click"].forEach(function (ev) {
    document.addEventListener(ev, function (e) {
      var a = e.target.closest && e.target.closest("a[data-export-view]");
      if (a) { a.setAttribute("href", exportViewHref()); }
    });
  });
  document.addEventListener("click", function (e) {
    var a = e.target.closest && e.target.closest("a[data-export]");
    if (!a) { return; }
    drawExport();
    if (selIds.size <= exportPostOver) { return; }
    e.preventDefault();
    var f = document.createElement("form");
    f.method = "post";
    f.action = "/catalog/export";
    f.hidden = true;
    exportQuery().forEach(function (v, k) {
      var i = document.createElement("input");
      i.type = "hidden";
      i.name = k;
      i.value = v;
      f.appendChild(i);
    });
    document.body.appendChild(f);
    f.requestSubmit();
    setTimeout(function () { f.remove(); }, 1000);
  });

  // Ngừng, xóa nhiều hàng (T095): gửi các hàng đã chọn, máy chủ trả bước hỏi lại vào popup; đồng ý xong máy
  // chủ báo catalog-changed (bảng nạp lại, bỏ chọn, lời báo kết quả).
  document.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-bulk]");
    if (!b || !selIds.size) { return; }
    htmx.ajax("POST", "/products/bulk/" + b.dataset.bulk, {
      target: "#popup-body",
      swap: "innerHTML",
      values: { id: Array.from(selIds) }
    });
  });

  // Bảng, hàng con của nhóm vừa nạp: tick lại theo hàng đã chọn. Mở trang: link xuất theo bộ lọc.
  document.addEventListener("htmx:afterSettle", drawSel);
  if (document.readyState === "loading") { document.addEventListener("DOMContentLoaded", drawSel); } else { drawSel(); }

  // ---- Bảng danh sách: "Cột ▾", kéo đổi chỗ, kéo đổi độ rộng (giao-dien.md "Bảng danh sách" mục 4–6) ----
  // Cách bày lưu ở máy chủ theo tài khoản (POST /prefs/products); lưu xong báo cols-changed để form danh
  // sách nạp lại bảng (giữ trang đang xem: không phải đổi lọc).
  function headCols() {
    return Array.prototype.slice.call(document.querySelectorAll("#rows thead th[data-col]")).filter(function (th) {
      return th.dataset.col !== "code";
    });
  }
  // Cách bày đang chờ lưu, nạp ([{k, w}]): các thao tác liền nhau tính tiếp trên đây chứ không trên bảng
  // cũ chưa kịp nạp lại; các lượt lưu gửi lần lượt; gửi hết mới nạp lại bảng (review T092).
  var colPending = null, colChain = Promise.resolve(), colSaves = 0;
  function colList() {
    if (colPending) { return colPending.map(function (c) { return { k: c.k, w: c.w }; }); }
    return headCols().map(function (th) { return { k: th.dataset.col, w: th.dataset.w || "" }; });
  }
  function colParams(list) {
    var p = new URLSearchParams();
    p.append("cols", "1");
    list.forEach(function (c) { p.append("col", c.k + (c.w ? ":" + c.w : "")); });
    return p;
  }
  function saveCols(params, next) {
    var root = document.documentElement;
    colPending = next;
    colSaves++;
    root.setAttribute("data-cols-saving", "");
    colChain = colChain.then(function () {
      return fetch("/prefs/products", {
        method: "POST",
        headers: { "Content-Type": "application/x-www-form-urlencoded" },
        body: params.toString(),
        credentials: "same-origin"
      }).then(function (r) {
        if (!r.ok) { return r.text().then(function (t) { throw new Error(t || r.statusText); }); }
      }).catch(function (err) {
        toast("Không lưu được cách bày bảng: " + err.message);
      }).then(function () {
        if (--colSaves > 0) { return; }
        // Lỗi hay không cũng nạp lại: bảng và ô tick theo đúng cách bày máy chủ đang giữ. colPending giữ
        // tới khi bảng nạp xong (bảng cũ còn đó thì thao tác kế tiếp vẫn tính trên colPending).
        htmx.trigger(document.body, "cols-changed");
      });
    });
  }
  function saveColList(list) { saveCols(colParams(list), list); }

  // Bảng nạp lại: hết lượt lưu nào đang chờ thì bảng đã theo cách bày mới; ô tick của "Cột ▾" theo các
  // cột đang hiện.
  document.addEventListener("htmx:afterSettle", function (e) {
    var t = e.detail && e.detail.target;
    if (!t || t.id !== "rows" || colSaves > 0) { return; }
    if (colPending) {
      colPending = null;
      document.documentElement.removeAttribute("data-cols-saving");
    }
    var menu = document.querySelector("[data-colmenu]");
    if (!menu) { return; }
    var on = {};
    headCols().forEach(function (th) { on[th.dataset.col] = true; });
    menu.querySelectorAll("input[type=checkbox]:not([disabled])").forEach(function (b) { b.checked = !!on[b.value]; });
  });

  // "Cột ▾": tick, bỏ tick một cột. Cột mới bật đứng cuối bảng. Pha bắt: chặn trước khi form danh sách
  // thấy change (ô tick không phải bộ lọc).
  document.addEventListener("change", function (e) {
    var box = e.target;
    if (!box.closest || !box.closest("[data-colmenu]")) { return; }
    e.stopPropagation();
    var list = colList().filter(function (c) { return c.k !== box.value; });
    if (box.checked) { list.push({ k: box.value, w: "" }); }
    saveColList(list);
  }, true);
  document.addEventListener("click", function (e) {
    var reset = e.target.closest && e.target.closest("[data-cols-reset]");
    if (!reset) { return; }
    e.preventDefault();
    var def = [];
    reset.closest("[data-colmenu]").querySelectorAll("input[type=checkbox]:not([disabled])").forEach(function (b) {
      b.checked = b.hasAttribute("data-default");
      if (b.checked) { def.push({ k: b.value, w: "" }); }
    });
    saveCols(new URLSearchParams("reset=1"), def);
  });
  document.addEventListener("keydown", function (e) {
    if (e.key !== "Escape") { return; }
    var m = document.querySelector("details.colmenu[open]");
    if (m) {
      m.removeAttribute("open");
      m.querySelector("summary").focus();
    }
  });

  // Kéo bằng chuột (spec "Kéo tên cột", "Kéo mép phải"); chạm tay trên bảng là cuộn bảng như thường.
  document.addEventListener("pointerdown", function (e) {
    if (e.button !== 0 || e.pointerType === "touch" || !e.target.closest) { return; }
    var rz = e.target.closest("#rows thead th .rz");
    if (rz) {
      resizeCol(e, rz.parentElement);
      return;
    }
    var th = e.target.closest("#rows thead th[data-col]");
    if (th && th.dataset.col !== "code") { moveCol(e, th); }
  });

  // moveCol: kéo tên cột đổi chỗ. Chỗ thả tính theo chuột, không cần thả trúng ô: trước cột đầu tiên có
  // điểm giữa nằm bên phải chuột (qua nửa cột nào thì sang bên kia cột đó). Nhích dưới 5px không tính;
  // Esc hủy; sát mép khung (60px) thì tự cuộn ngang.
  function moveCol(e, th) {
    var scroller = th.closest(".table-scroll");
    if (!scroller) { return; }
    var x0 = e.clientX, y0 = e.clientY, lastX = x0, started = false, ghost = null, slot = -1, raf = 0;
    var line = scroller.querySelector(".dropline");
    if (!line) {
      line = document.createElement("div");
      line.className = "dropline";
      scroller.appendChild(line);
    }
    function heads() { return headCols().filter(function (h) { return h.offsetWidth > 0; }); }
    function slotAt(x) {
      var hs = heads();
      for (var i = 0; i < hs.length; i++) {
        var r = hs[i].getBoundingClientRect();
        if (x < r.left + r.width / 2) { return i; }
      }
      return hs.length;
    }
    function showLine() {
      var hs = heads(), sr = scroller.getBoundingClientRect();
      var x = slot < hs.length ? hs[slot].getBoundingClientRect().left : hs[hs.length - 1].getBoundingClientRect().right;
      line.style.left = (x - sr.left - scroller.clientLeft + scroller.scrollLeft) + "px";
      line.style.top = scroller.scrollTop + "px";
      line.style.height = scroller.clientHeight + "px";
      line.style.display = "block";
    }
    function edge() {
      var sr = scroller.getBoundingClientRect(), d = 0;
      if (lastX < sr.left + 60) { d = -12; } else if (lastX > sr.right - 60) { d = 12; }
      if (d) {
        var before = scroller.scrollLeft;
        scroller.scrollLeft += d;
        if (scroller.scrollLeft !== before) { slot = slotAt(lastX); showLine(); }
      }
      raf = requestAnimationFrame(edge);
    }
    function move(ev) {
      lastX = ev.clientX;
      if (!started) {
        if (Math.abs(ev.clientX - x0) < 5 && Math.abs(ev.clientY - y0) < 5) { return; }
        started = true;
        document.body.classList.add("dragging");
        th.classList.add("lifted");
        ghost = document.createElement("div");
        ghost.className = "col-ghost";
        ghost.textContent = th.textContent.trim();
        document.body.appendChild(ghost);
        raf = requestAnimationFrame(edge);
      }
      ghost.style.left = (ev.clientX + 12) + "px";
      ghost.style.top = (ev.clientY + 10) + "px";
      slot = slotAt(ev.clientX);
      showLine();
    }
    function end(drop) {
      document.removeEventListener("pointermove", move);
      document.removeEventListener("pointerup", up);
      document.removeEventListener("pointercancel", cancel);
      document.removeEventListener("keydown", key, true);
      cancelAnimationFrame(raf);
      line.style.display = "none";
      if (ghost) { ghost.remove(); }
      document.body.classList.remove("dragging");
      th.classList.remove("lifted");
      if (!started || !drop) { return; }
      var vis = heads(), from = vis.indexOf(th);
      if (slot < 0 || slot === from || slot === from + 1) { return; } // thả về đúng chỗ cũ
      var list = colList(), key = th.dataset.col;
      var me = list.filter(function (c) { return c.k === key; })[0];
      if (!me) { return; }
      list = list.filter(function (c) { return c !== me; });
      var keys = list.map(function (c) { return c.k; });
      var at = slot < vis.length ? keys.indexOf(vis[slot].dataset.col) : keys.indexOf(vis[vis.length - 1].dataset.col) + 1;
      list.splice(at < 0 ? list.length : at, 0, me);
      saveColList(list);
    }
    function up() { end(true); }
    function cancel() { end(false); }
    function key(ev) {
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        end(false);
      }
    }
    document.addEventListener("pointermove", move);
    document.addEventListener("pointerup", up);
    document.addEventListener("pointercancel", cancel);
    document.addEventListener("keydown", key, true);
  }

  // resizeCol: kéo mép phải tên cột đổi độ rộng (50–800px). Khi kéo, tên cột và mọi ô của cột nằm trong
  // khung .cw như lúc bảng dựng lại theo độ rộng đã lưu, nên thấy trước đúng như sau khi thả.
  function resizeCol(e, th) {
    e.preventDefault();
    e.stopPropagation();
    var rz = e.target.closest(".rz");
    var cs = getComputedStyle(th);
    var w0 = th.getBoundingClientRect().width - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
    var x0 = e.clientX, w = null, idx = th.cellIndex;
    function frame(cell, before) {
      var b = cell.querySelector(":scope > .cw");
      if (b) { return b; }
      b = document.createElement("div");
      b.className = "cw";
      Array.prototype.slice.call(cell.childNodes).forEach(function (n) { if (n !== before) { b.appendChild(n); } });
      cell.insertBefore(b, before || null);
      return b;
    }
    var boxes = [frame(th, rz)];
    th.closest("table").querySelectorAll("tr[data-row]").forEach(function (tr) {
      if (tr.cells[idx]) { boxes.push(frame(tr.cells[idx], null)); }
    });
    rz.classList.add("act");
    document.body.classList.add("resizing");
    function move(ev) {
      w = Math.max(50, Math.min(800, Math.round(w0 + ev.clientX - x0)));
      th.style.width = w + "px";
      boxes.forEach(function (b) { b.style.width = w + "px"; });
    }
    function up(ev) {
      document.removeEventListener("pointermove", move);
      document.removeEventListener("pointerup", up);
      document.removeEventListener("pointercancel", up);
      rz.classList.remove("act");
      document.body.classList.remove("resizing");
      if (w === null) { return; }
      if (ev.type === "pointercancel") { htmx.trigger(document.body, "cols-changed"); return; } // bỏ xem trước
      var list = colList();
      list.forEach(function (c) { if (c.k === th.dataset.col) { c.w = String(w); } });
      saveColList(list);
    }
    document.addEventListener("pointermove", move);
    document.addEventListener("pointerup", up);
    document.addEventListener("pointercancel", up);
  }
})();

// Tab Giá (product_row.html): ô giá nằm trong form danh sách; Enter bấm "Lưu giá" thay vì gửi form danh sách.
document.addEventListener("keydown", function (e) {
  if (e.key !== "Enter" || !e.target.closest) return;
  var box = e.target.closest(".price-edit");
  if (!box || e.target.tagName !== "INPUT") return;
  e.preventDefault();
  var btn = box.querySelector("button[hx-post]");
  if (btn) btn.click();
});

// Ô chọn tài khoản ngân hàng (mảnh acct_pick, specs/009-so-quy câu chuyện 1.8): chỉ hiện khi biểu mẫu trả bằng
// chuyển khoản: data-acct-for là tên các ô cách trả (ô chọn, ô tròn: "transfer"; ô số: có số khác 0).
(function () {
  function wants(form, name) {
    var els = form.querySelectorAll('[name="' + name + '"]');
    for (var i = 0; i < els.length; i++) {
      var el = els[i];
      if (el.type === "radio" || el.type === "checkbox") {
        if (el.checked && el.value === "transfer") return true;
      } else if (el.tagName === "SELECT") {
        if (el.value === "transfer") return true;
      } else {
        var v = (el.value || "").replace(/[.\s]/g, "");
        if (v && v !== "0") return true;
      }
    }
    return false;
  }
  function apply(root) {
    [].forEach.call((root || document).querySelectorAll("[data-acct-for]"), function (box) {
      var form = box.closest("form") || document;
      box.hidden = !box.dataset.acctFor.split(",").some(function (n) { return wants(form, n.trim()); });
    });
  }
  function near(e) { return (e.target && e.target.form) || document; }
  document.addEventListener("change", function (e) { apply(near(e)); });
  document.addEventListener("input", function (e) { apply(near(e)); });
  document.addEventListener("htmx:afterSwap", function () { apply(); });
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", function () { apply(); });
  } else {
    apply();
  }
  window.AcctPick = { apply: apply };
})();

// Khung phiếu chi (specs/009-so-quy 3.1): ô xe, nhân viên, thầu chỉ hiện khi loại đang chọn cần nó.
(function () {
  function apply(form) {
    var cat = form.querySelector('[data-slip-cat]');
    var opt = cat && cat.options[cat.selectedIndex];
    var need = opt ? opt.getAttribute('data-needs') || '' : '';
    form.querySelectorAll('[data-need]').forEach(function (el) {
      var on = el.getAttribute('data-need') === need;
      el.hidden = !on;
      var sel = el.querySelector('select');
      if (sel) sel.required = on;
    });
  }
  function init() {
    document.querySelectorAll('[data-slip-form]').forEach(function (form) {
      apply(form);
      form.addEventListener('change', function (e) {
        if (e.target.matches('[data-slip-cat]')) apply(form);
      });
    });
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();

// Khung chốt quỹ (specs/009-so-quy 5.1): gõ số đếm được thì hiện lệch (thừa +, thiếu −).
(function () {
  function fmt(n) {
    var s = Math.abs(n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, '.');
    return (n > 0 ? '+' : n < 0 ? '-' : '') + s;
  }
  document.addEventListener('input', function (e) {
    if (!e.target.matches('[data-close-count]')) return;
    var sheet = e.target.closest('[data-close-book]');
    var out = sheet && sheet.querySelector('[data-close-diff]');
    if (!out) return;
    var digits = e.target.value.replace(/\D/g, '');
    out.textContent = digits === '' ? '' : fmt(parseInt(digits, 10) - parseInt(sheet.getAttribute('data-close-book'), 10));
  });
})();
