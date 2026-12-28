// Biểu đồ báo cáo (specs/010-bao-cao, bản vẽ 17) [QT-03]: tự vẽ SVG, không dùng thư viện.
// Dữ liệu do máy chủ tính, nằm trong <script type="application/json" data-chart> cạnh <svg class="rp-svg">.
// Vẽ khi tải trang và mỗi khi htmx thay phần thân báo cáo (đổi lọc). Rê chuột lên một kỳ: hiện số của kỳ đó.
(function () {
  "use strict";

  // Màu loạt số lấy từ biến CSS --s1…--s8 (style.css), theo ô màu 0–7.
  function color(i) { return "var(--s" + ((i % 8) + 1) + ")"; }
  var NS = "http://www.w3.org/2000/svg";

  function vnd(x) { return (x < 0 ? "−" : "") + Math.abs(Math.round(x)).toString().replace(/\B(?=(\d{3})+(?!\d))/g, "."); }
  function short(x) {
    var a = Math.abs(x), s = x < 0 ? "−" : "";
    if (a >= 1e9) return s + (a / 1e9).toFixed(1).replace(".", ",") + " tỷ";
    if (a >= 1e6) return s + Math.round(a / 1e6) + " tr";
    if (a >= 1e3) return s + Math.round(a / 1e3) + " k";
    return s + Math.round(a);
  }
  function esc(s) { return String(s).replace(/[&<>"]/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]; }); }

  var tip;
  function tipEl() {
    if (!tip || !document.body.contains(tip)) {
      tip = document.createElement("div");
      tip.className = "rp-tip";
      tip.style.display = "none";
      document.body.appendChild(tip);
    }
    return tip;
  }

  // hover gắn chú thích số cho các vùng .hit của svg; text(i) là nội dung (HTML đã thoát) cho kỳ i.
  function hover(svg, text) {
    [].forEach.call(svg.querySelectorAll(".hit"), function (r) {
      r.addEventListener("mousemove", function (e) {
        var t = tipEl();
        t.innerHTML = text(+r.getAttribute("data-i"));
        t.style.display = "";
        t.style.left = (e.pageX + 12) + "px";
        t.style.top = (e.pageY - 30) + "px";
        r.setAttribute("fill", "rgba(34,96,94,.07)");
      });
      r.addEventListener("mouseleave", function () {
        tipEl().style.display = "none";
        r.setAttribute("fill", "transparent");
      });
    });
  }

  // cols: cột dọc theo kỳ, một trục, mỗi loại số một cột cạnh nhau; số âm vẽ xuống dưới trục 0.
  function cols(svg, d) {
    var vb = svg.viewBox.baseVal, W = vb.width || 1000, H = vb.height || 230, L = 56, B = 24, T = 8;
    var vals = [0];
    d.series.forEach(function (s) { (s.values || []).forEach(function (v) { vals.push(v); }); });
    var max = Math.max.apply(null, vals), min = Math.min.apply(null, vals);
    if (max === min) max = min + 1;
    var y = function (v) { return T + (max - v) / (max - min) * (H - T - B); };
    var s = "";
    for (var k = 0; k <= 4; k++) {
      var v = min + (max - min) * k / 4, yy = y(v);
      s += '<line x1="' + L + '" x2="' + W + '" y1="' + yy + '" y2="' + yy + '" stroke="#f0f1f4"/>' +
        '<text x="' + (L - 6) + '" y="' + (yy + 4) + '" text-anchor="end" font-size="11" fill="#667">' + short(v) + '</text>';
    }
    s += '<line x1="' + L + '" x2="' + W + '" y1="' + y(0) + '" y2="' + y(0) + '" stroke="#b8bfca"/>';
    var n = d.labels.length, per = d.series.length, slot = (W - L) / Math.max(n, 1);
    var bw = Math.max(3, Math.min(46, slot * 0.7 / per)), every = Math.ceil(n / 14);
    d.labels.forEach(function (label, i) {
      d.series.forEach(function (ser, j) {
        var v = ser.values[i] || 0, x = L + slot * i + (slot - bw * per - 2 * (per - 1)) / 2 + j * (bw + 2);
        var top = Math.min(y(0), y(v)), h = Math.max(1, Math.abs(y(v) - y(0)));
        s += '<rect class="bar" x="' + x + '" y="' + top + '" width="' + bw + '" height="' + h + '" rx="3" style="fill:' + color(j) + '"/>';
      });
      s += '<rect class="hit" data-i="' + i + '" x="' + (L + slot * i) + '" y="0" width="' + slot + '" height="' + H + '" fill="transparent"/>';
      if (i % every === 0) {
        s += '<text x="' + (L + slot * i + slot / 2) + '" y="' + (H - 7) + '" text-anchor="middle" font-size="11" fill="#667">' + esc(label) + '</text>';
      }
    });
    svg.innerHTML = s;
    hover(svg, function (i) {
      return "<b>" + esc(d.labels[i]) + "</b>" + d.series.map(function (ser) { return "<br>" + esc(ser.name) + " " + vnd(ser.values[i] || 0); }).join("");
    });
  }

  var KINDS = { cols: cols };

  function drawAll(root) {
    [].forEach.call((root || document).querySelectorAll("script[data-chart]"), function (el) {
      var box = el.closest(".rp-chart"), svg = box && box.querySelector("svg.rp-svg");
      if (!svg) return;
      var d;
      try { d = JSON.parse(el.textContent); } catch (e) { return; }
      var draw = KINDS[d.kind];
      if (draw) draw(svg, d);
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", function () { drawAll(); });
  } else {
    drawAll();
  }
  document.addEventListener("htmx:historyRestore", function () { drawAll(); });
  document.addEventListener("htmx:afterSettle", function () {
    if (tip) tip.style.display = "none";
    drawAll();
  });
  window.RPCharts = { draw: drawAll };
})();
