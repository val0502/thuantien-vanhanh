// Trang in (phiếu tạm tính, hóa đơn, phiếu đổi trả): chia trang rồi tự mở hộp thoại in (research R10).
//
// Hóa đơn, phiếu đổi trả có nhiều liên (section.copy, FR-053). Mỗi liên được chia thành các trang cao đúng
// khổ giấy (.page, chiều cao đặt trong CSS theo thiết lập khổ), FR-055:
// - mọi bảng có đầu bảng chia theo từng dòng, trang sau lặp dòng tên cột, dòng không bị cắt;
// - tiêu đề (h2) đi liền bảng sau nó, không nằm một mình cuối trang;
// - khối cuối (.end) đi nguyên; không vừa trang trống thì tách thành các phần của nó, phần ký (.sign-block:
//   câu xác nhận + ô ký) luôn đi liền;
// - một phần cao hơn cả trang (hiếm: ghi chú rất dài) thì trang đó giãn ra (.page.tall), không cắt chữ;
// - chân mỗi trang "<mã> · Trang i/n · <liên>", số trang đếm trong từng liên. CSS counter(pages) đếm chung
//   cả bản in nên không dùng được.
(function () {
  'use strict';

  function h(el) { return el.getBoundingClientRect().height; }

  function outer(el) {
    var cs = getComputedStyle(el);
    return h(el) + parseFloat(cs.marginTop) + parseFloat(cs.marginBottom);
  }

  function isTable(e) { return e.tagName === 'TABLE' && e.tHead && e.tBodies.length > 0 && e.tBodies[0].rows.length > 0; }

  // pieces trả các mảnh xếp trang của danh sách phần tử: dòng bảng (cần đầu bảng của bảng đó), khối thường.
  function pieces(els, out) {
    els.forEach(function (e, i) {
      if (isTable(e)) {
        Array.prototype.forEach.call(e.tBodies[0].rows, function (tr, k) {
          out.push({ row: tr, table: e, h: h(tr), first: k === 0 });
        });
      } else {
        var next = els[i + 1];
        // Tiêu đề đi liền bảng sau: cần chỗ cho tiêu đề + đầu bảng + dòng đầu.
        var keep = /^H[1-6]$/.test(e.tagName) && next && isTable(next) ? h(next.tHead) + h(next.tBodies[0].rows[0]) : 0;
        out.push({ block: e, h: outer(e), keep: keep });
      }
    });
    return out;
  }

  function paginate(copy) {
    var lien = copy.getAttribute('data-lien');
    var code = copy.getAttribute('data-code');
    var probe = document.createElement('div');
    probe.className = 'page';
    probe.innerHTML = '<div class="foot">x</div>';
    copy.parentNode.insertBefore(probe, copy);
    var avail = h(probe) - outer(probe.firstChild) - 6;
    probe.remove();

    var label = copy.querySelector(':scope > .lien');
    var labelH = label ? outer(label) : 0;
    var kids = Array.prototype.slice.call(copy.children).filter(function (e) { return e !== label; });
    var list = [];
    kids.forEach(function (e) {
      if (e.classList.contains('end')) {
        // Khối cuối: một mảnh nếu vừa trang trống; không thì tách theo phần con.
        if (outer(e) <= avail - labelH) list.push({ block: e, h: outer(e) });
        else pieces(Array.prototype.slice.call(e.children), list);
      } else {
        pieces([e], list);
      }
    });
    // Gộp tiêu đề với bảng sau nó đã tính ở keep; dòng bảng cần đầu bảng khi bắt đầu trang hoặc bảng mới.

    var pages = [], cur, used, curTable, curSrc;
    function newPage() {
      cur = { nodes: [], tall: false };
      pages.push(cur);
      used = labelH;
      curTable = null;
      curSrc = null;
    }
    newPage();
    list.forEach(function (p) {
      var head = p.row && curSrc !== p.table ? h(p.table.tHead) : 0;
      var need = p.h + head + (p.keep || 0);
      if (used + need > avail && used > labelH) newPage();
      if (used + p.h + (p.row && curSrc !== p.table ? h(p.table.tHead) : 0) > avail) cur.tall = true; // cao hơn cả trang
      if (p.row) {
        if (curSrc !== p.table) {
          curTable = p.table.cloneNode(false);
          var cg = p.table.querySelector(':scope > colgroup');
          if (cg) curTable.appendChild(cg.cloneNode(true));
          curTable.appendChild(p.table.tHead.cloneNode(true));
          curTable.appendChild(document.createElement('tbody'));
          cur.nodes.push(curTable);
          curSrc = p.table;
          used += h(p.table.tHead);
        }
        curTable.tBodies[0].appendChild(p.row);
      } else {
        cur.nodes.push(p.block);
        curTable = null;
        curSrc = null;
      }
      used += p.h;
    });

    var frag = document.createDocumentFragment();
    pages.forEach(function (pg, i) {
      var div = document.createElement('div');
      div.className = pg.tall ? 'page tall' : 'page';
      div.setAttribute('data-lien', lien);
      if (label) div.appendChild(label.cloneNode(true));
      pg.nodes.forEach(function (n) { div.appendChild(n); });
      var foot = document.createElement('div');
      foot.className = 'foot';
      foot.textContent = code + ' · Trang ' + (i + 1) + '/' + pages.length + ' · ' + lien;
      div.appendChild(foot);
      frag.appendChild(div);
    });
    copy.parentNode.replaceChild(frag, copy);
  }

  window.addEventListener('load', function () {
    Array.prototype.forEach.call(document.querySelectorAll('section.copy'), paginate);
    window.print();
  });
})();
