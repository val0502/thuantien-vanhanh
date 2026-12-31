// Màn hình bán hàng (specs/002-ban-hang-tai-quay câu chuyện 11; contracts/man-hinh.md "Màn hình bán hàng").
//
// Máy chủ dựng mọi mảnh chứng từ (<section class="doc" data-doc data-id>) và tính tiền; tệp này chỉ: giữ
// danh sách tab ở localStorage theo tài khoản (11.2), tải mảnh vào #work, gửi sửa nháp ngay khi đổi ô (tự
// lưu, 11.6), báo khi lưu không được và lưu lại khi có mạng, phím tắt (11.30).
(function () {
  'use strict';

  var root = document.getElementById('sell');
  if (!root) return;
  var work = document.getElementById('work');
  var list = root.querySelector('[data-tab-list]');
  var stepsBox = root.querySelector('[data-steps]');
  var toastBox = root.querySelector('[data-toast]');
  var KEY = 'sell.tabs.' + root.dataset.user;
  var KIND = { draft: 'Nháp', sale: 'Hóa đơn', booking: 'Đơn đặt', 'return': 'Đổi trả', 'return-new': 'Đổi trả' };

  // state.tabs: [{t: loại, id: mã, name: tên}]; state.on: tab đang mở.
  var state = load();
  // Lưu nháp: hàng chờ các lần sửa (mỗi form một việc, lần sửa mới thay lần cũ chưa gửi), một việc đang đi
  // (inflight); failed = lần gửi cuối hỏng mạng (còn việc trong hàng là chưa lưu). savedAt: giờ lưu theo tab.
  var queue = [];
  var inflight = null;
  var failed = false;
  var retryTimer = 0;
  var savedAt = {};

  // load đọc danh sách tab đã nhớ; bỏ tab hỏng (loại lạ, mã không phải số), giữ chỉ số tab đang mở trong
  // khoảng.
  function load() {
    var s = null;
    try { s = JSON.parse(localStorage.getItem(KEY) || 'null'); } catch (e) { /* hỏng */ }
    if (!s || !Array.isArray(s.tabs)) return { tabs: [], on: 0 };
    var tabs = s.tabs.filter(function (t) {
      return t && Object.prototype.hasOwnProperty.call(KIND, t.t) && /^\d{1,18}$/.test(String(t.id));
    }).map(function (t) {
      return { t: t.t, id: String(t.id), name: typeof t.name === 'string' ? t.name : '', code: typeof t.code === 'string' ? t.code : '' };
    });
    var on = +s.on;
    if (!(on >= 0 && on < tabs.length)) on = 0;
    return { tabs: tabs, on: Math.floor(on) };
  }
  function store() { localStorage.setItem(KEY, JSON.stringify(state)); }

  function tabKey(tab) { return tab.t + ':' + tab.id; }
  function cur() { return state.tabs[state.on]; }
  function curDoc() { return work.querySelector('.doc'); }

  function toast(msg) {
    toastBox.textContent = msg;
    toastBox.hidden = false;
    clearTimeout(toast.timer);
    toast.timer = setTimeout(function () { toastBox.hidden = true; }, 4000);
  }

  function esc(s) {
    return String(s).replace(/[&<>"]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; });
  }

  function defaultName(tab) {
    if (tab.t === 'draft') return 'Nháp ' + tab.id;
    if (tab.t === 'return-new') return 'cho ' + (tab.code || '');
    return tab.code || '';
  }

  function renderTabs() {
    list.innerHTML = state.tabs.map(function (tab, i) {
      return '<div class="tab' + (i === state.on ? ' on' : '') + (unsaved(tabKey(tab)) ? ' unsaved' : '') + '" role="tab" data-tab="' + esc(tabKey(tab)) + '" tabindex="0">' +
        '<span class="tab-kind k-' + tab.t + '">' + KIND[tab.t] + '</span>' +
        '<span class="tab-name">' + esc(tab.name || defaultName(tab)) + '</span>' +
        '<button type="button" class="tab-x" data-close aria-label="Đóng tab">✕</button></div>';
    }).join('');
  }

  function renderSteps() {
    var tab = cur();
    var doc = curDoc();
    if (!tab || !doc) { stepsBox.innerHTML = ''; return; }
    var html = '';
    if (tab.t === 'draft') {
      html = '<b>Nháp ' + esc(tab.id) + ' (đang lập)</b> → <span class="muted">Hóa đơn khi thanh toán · Đơn đặt khi có giao</span>';
      if (unsaved(tabKey(tab))) html += ' <span class="save-err">Chưa lưu được (mất mạng?): giữ nguyên, sẽ lưu lại</span>';
      else if (savedAt[tabKey(tab)]) html += ' <span class="save-ok">✓ Nháp tự lưu lúc ' + esc(savedAt[tabKey(tab)]) + '</span>';
    } else if (tab.t === 'booking') {
      html = (doc.dataset.draft ? 'Nháp ' + esc(doc.dataset.draft) + ' ✓ → ' : '') + '<b>Đơn đặt ' + esc(doc.dataset.code) + '</b> <span class="muted">→ hóa đơn khi giao</span>';
    } else if (tab.t === 'sale') {
      var d = doc.dataset.draft;
      html = (d ? 'Nháp ' + esc(d) + ' ✓ → ' : '') + '<b>Hóa đơn ' + esc(doc.dataset.code) + '</b>';
      [].forEach.call(doc.querySelectorAll('[data-open-return]'), function (b) { html += ' → <button type="button" class="link" data-open-return="' + b.dataset.openReturn + '">Đổi trả ' + esc(b.textContent) + '</button>'; });
    } else {
      html = '<button type="button" class="link" data-open-sale="' + esc(doc.dataset.order) + '">Hóa đơn ' + esc(doc.dataset.orderCode || doc.dataset.code || '') + '</button> → <b>Đổi trả ' + esc(tab.t === 'return' ? doc.dataset.code : '(đang lập)') + '</b>';
    }
    stepsBox.innerHTML = html;
  }

  function fragURL(tab) {
    switch (tab.t) {
      case 'draft': return '/sell/draft/' + tab.id;
      case 'sale': return '/sell/sale/' + tab.id;
      case 'booking': return '/sell/booking/' + tab.id;
      case 'return': return '/sell/returns/' + tab.id;
      default: return '/sell/return?order=' + tab.id;
    }
  }

  // show đặt mảnh html (đã tải) vào vùng làm việc cho tab đang mở; mảnh nói loại thật (nháp đã thanh toán
  // trả hóa đơn: tab đổi loại tại chỗ, 11.8).
  function show(html) {
    var note = work.querySelector('[data-note-in]');
    var noteKeep = note && { line: note.closest('[data-line]').dataset.line, value: note.value, focus: document.activeElement === note,
      a: note.selectionStart, b: note.selectionEnd, key: work.dataset.key };
    if (note) { note.dataset.dropping = '1'; note.remove(); } // gỡ để vẽ lại: focusout không được lưu ghi chú dở
    work.innerHTML = html;
    var doc = curDoc();
    var tab = cur();
    if (doc && tab) retype(tab, doc);
    work.dataset.key = tab ? tabKey(tab) : '';
    applyPay();
    if (window.AcctPick) window.AcctPick.apply(work);
    if (shipOpen[work.dataset.key]) shipUnfold(false);
    renderTabs();
    renderSteps();
    attachBrowse();
    if (noteKeep && noteKeep.key === work.dataset.key) {
      var row = work.querySelector('[data-line="' + noteKeep.line + '"]');
      if (row && row.querySelector('.ln-acts')) {
        openNote(row);
        var inp = row.querySelector('[data-note-in]');
        inp.value = noteKeep.value;
        if (noteKeep.focus) inp.setSelectionRange(noteKeep.a, noteKeep.b); else inp.blur();
      }
    }
    if (det) loadDetail();
  }

  // retype cho tab theo mảnh máy chủ trả (nháp đã thanh toán thành hóa đơn).
  function retype(tab, doc) {
    var kind = doc.dataset.doc;
    if (kind !== tab.t) {
      tab.t = kind;
      tab.id = doc.dataset.id;
    }
    var card = kind === 'draft' && doc.querySelector('[data-cust-card]');
    tab.name = kind === 'draft' ? (card ? card.dataset.name : '') : kind === 'return-new' ? 'cho ' + doc.dataset.code : doc.dataset.code;
    store();
  }

  function indexOfKey(key) { return state.tabs.map(tabKey).indexOf(key); }

  function textOf(html) { return (new DOMParser().parseFromString(html, 'text/html').body.textContent || '').trim(); }

  // gone: chứng từ của tab key không còn (410): báo, bỏ tab.
  function gone(key, html) {
    toast(textOf(html));
    dropKey(key);
  }

  function dropKey(key) {
    var i = indexOfKey(key);
    if (i < 0) return;
    if (i === state.on) { drop(i); return; }
    state.tabs.splice(i, 1);
    if (i < state.on) state.on--;
    store();
    renderTabs();
  }

  function req(method, url, body) {
    return fetch(url, { method: method, body: body, headers: { 'HX-Request': 'true' }, credentials: 'same-origin' });
  }

  // keepReturnForm: rời tab phiếu đổi trả chưa lưu thì nhớ các ô đã chọn vào tab (giữ qua tải lại trang).
  function keepReturnForm() {
    var f = work.querySelector('[data-return-form]');
    var i = indexOfKey(work.dataset.key || '');
    if (!f || i < 0 || state.tabs[i].t !== 'return-new') return;
    state.tabs[i].form = new URLSearchParams(new FormData(f)).toString();
    store();
  }

  // open mở tab i: tải mảnh mới từ máy chủ. Chứng từ không còn (410) hoặc không có (404): bỏ tab, báo.
  // Tải hỏng (mạng, máy chủ): quay về tab đang hiện nếu còn, không thì báo trong vùng làm việc. Bấm nhanh
  // nhiều tab thì chỉ lần bấm cuối được hiện (openSeq).
  var openSeq = 0;
  function open(i, focusFind) {
    if (i < 0 || i >= state.tabs.length) return Promise.resolve();
    var seq = ++openSeq;
    keepReturnForm();
    closeBrowse();
    state.on = i;
    store();
    renderTabs();
    var tab = cur();
    var key = tabKey(tab);
    var fail = function (msg) {
      if (seq !== openSeq) return;
      var back = indexOfKey(work.dataset.key || '');
      if (back >= 0) state.on = back;
      else work.innerHTML = '<p class="doc-gone">' + esc(msg) + '. Bấm tab để thử lại.</p>';
      store();
      renderTabs();
      renderSteps();
      toast(msg);
    };
    var kept = tab.t === 'return-new' && tab.form; // phiếu đổi trả đang lập dở: tính lại với số đã chọn
    return req(kept ? 'POST' : 'GET', fragURL(tab), kept ? new URLSearchParams(tab.form) : undefined).then(function (r) {
      return r.text().then(function (html) {
        if (seq !== openSeq) return;
        if (r.status === 410 || r.status === 404 || r.status === 422) {
          toast(r.status === 404 ? 'Không còn chứng từ này' : textOf(html));
          dropKey(key);
          return;
        }
        if (!r.ok) { fail('Lỗi máy chủ'); return; }
        show(html);
        if (focusFind) focusSearch();
        refreshWaiting();
      });
    }).catch(function () { fail('Không tải được (mất mạng?)'); });
  }

  // drop bỏ tab i khỏi danh sách (chứng từ không mất); không còn tab nào thì mở nháp mới (11.1).
  function drop(i) {
    if (i < 0) return;
    state.tabs.splice(i, 1);
    if (state.on >= state.tabs.length) state.on = state.tabs.length - 1;
    if (state.on < 0) state.on = 0;
    store();
    if (!state.tabs.length) { newDraft(); return; }
    open(state.on);
  }

  function addTab(tab, focusFind) {
    var k = tabKey(tab);
    for (var i = 0; i < state.tabs.length; i++) {
      if (tabKey(state.tabs[i]) === k) return open(i, focusFind);
    }
    state.tabs.push(tab);
    return open(state.tabs.length - 1, focusFind);
  }

  var creating = null;
  function newDraft() {
    if (creating) return creating; // F2 bấm liền: một nháp
    creating = req('POST', '/drafts', new URLSearchParams()).then(function (r) {
      if (!r.ok) { toast('Không tạo được nháp'); return; }
      return r.text().then(function (html) {
        var tmp = document.createElement('div');
        tmp.innerHTML = html;
        var doc = tmp.querySelector('.doc');
        state.tabs.push({ t: 'draft', id: doc.dataset.id, name: '' });
        state.on = state.tabs.length - 1;
        openSeq++; // lần mở tab đang chờ (nếu có) không được đè nháp mới
        store();
        show(html);
        focusSearch();
        refreshWaiting();
      });
    }).catch(function () { toast('Không tạo được nháp (mất mạng?)'); }).then(function () { creating = null; });
    return creating;
  }

  function focusSearch() {
    var q = work.querySelector('[data-find]');
    if (q && !q.disabled) q.focus();
  }

  // ---------- tự lưu nháp (11.6) ----------

  // focusPath nhớ ô đang gõ (tên, dòng, chữ chưa gửi, vị trí con trỏ) để đặt lại sau khi mảnh mới thay vào:
  // kết quả lần lưu trước về giữa lúc đang gõ ô khác thì chữ đang gõ không mất.
  function focusPath() {
    var a = document.activeElement;
    if (!a || !work.contains(a) || !a.name) return null;
    var line = a.closest('[data-line]');
    var typed = (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA') && a.value !== a.defaultValue;
    return { name: a.name, line: line ? line.dataset.line : '', typed: typed, value: a.value, start: a.selectionStart, end: a.selectionEnd };
  }
  function restoreFocus(p) {
    if (!p) return;
    var scope = p.line ? work.querySelector('[data-line="' + p.line + '"]') : work;
    var el = scope && scope.querySelector('[name="' + p.name + '"]');
    if (!el || el.disabled) return;
    el.focus();
    if (p.typed) {
      el.value = p.value;
      if (p.start != null && el.setSelectionRange) try { el.setSelectionRange(p.start, p.end); } catch (e) { /* ô không có con trỏ */ }
    }
  }

  // send xếp lần sửa (form của nháp đang mở) vào hàng chờ lưu. Mỗi lúc chỉ một lần lưu đang đi, theo thứ
  // tự; lần sửa mới của cùng form thay lần cũ chưa gửi. Kết quả về chỉ thay mảnh khi tab của nó đang mở và
  // không còn lần sửa nào của tab đó chờ sau (để khỏi mất chữ vừa gõ); chuyển tab không bỏ lần sửa nào.
  // Hỏng mạng: giữ việc ở đầu hàng, báo, 5 giây thử lại.
  function send(form, after) {
    var job = { key: tabKey(cur()), action: form.getAttribute('action'), body: new URLSearchParams(new FormData(form)), after: after };
    enqueue(job);
  }

  // enqueue: lần sửa mới của cùng form thay lần cũ chưa gửi; thêm dòng (multi) thì lần nào cũng gửi.
  function enqueue(job) {
    var k = -1;
    if (!job.multi) queue.forEach(function (j, n) { if (j.action === job.action) k = n; });
    if (k >= 0) queue[k] = job; else queue.push(job);
    pump();
  }

  // rejected[key]: có lần lưu của tab key bị máy chủ từ chối từ lúc F9 được nhấn.
  var rejected = {};
  // toLogin: hết phiên đăng nhập (401): về trang đăng nhập (máy chủ gửi HX-Redirect).
  function toLogin(r) { location.href = r.headers.get('HX-Redirect') || '/login'; }

  function pending(key) {
    return (inflight && inflight.key === key) || queue.some(function (j) { return j.key === key; });
  }
  function unsaved(key) {
    return failed && queue.some(function (j) { return j.key === key; });
  }

  function pump() {
    if (inflight || !queue.length) return;
    clearTimeout(retryTimer);
    var job = inflight = queue.shift();
    if (job.verify) { verifyAdd(job); return; }
    req('POST', job.action, job.body).then(function (r) {
      return r.text().then(function (html) {
        inflight = null;
        failed = false;
        if (r.status === 401) { toLogin(r); return; }
        if (r.status === 410) { gone(job.key, html); pump(); return; }
        if (!r.ok) rejected[job.key] = true; // F9 đang chờ lần lưu này thì thôi (review phase)
        if (!r.ok && r.status !== 422) {
          // 403, 404, 500…: không nhét trang lỗi vào vùng làm việc; báo, giữ chữ đã gõ trên màn hình.
          toast('Chưa lưu được (mã lỗi ' + r.status + '). Thử lại, hoặc tải lại trang');
          renderTabs();
          pump();
          return;
        }
        var later = queue.some(function (j) { return j.key === job.key; });
        if (!later && cur() && tabKey(cur()) === job.key && work.dataset.key === job.key) {
          // nofocus: không đưa con trỏ về ô của dòng; người dùng đã sang ô ngoài dòng (ghi chú đơn, tiền khách
          // đưa…) thì vẫn giữ ở đó, kẻo phím gõ tiếp bị mất (lỗi tìm ra khi làm 11.33).
          var fp = focusPath();
          var keep = job.after === 'nofocus' ? (fp && !fp.line ? fp : null) : fp;
          var typed = typedFields(job.action);
          if (r.ok) savedAt[job.key] = clock();
          show(html);
          putTyped(typed);
          restoreFocus(keep);
          var f = work.querySelector('[data-find]');
          if (f && f.value.trim()) search(f.value);
          refreshWaiting();
        } else {
          if (r.ok) savedAt[job.key] = clock();
          renderTabs();
          renderSteps();
        }
        pump();
      });
    }).catch(function () {
      inflight = null;
      if (job.multi) job.verify = true; // có thể đã tới máy chủ: trước khi gửi lại phải xem nháp
      if (job.multi || !queue.some(function (j) { return j.action === job.action; })) queue.unshift(job);
      failed = true;
      renderTabs();
      renderSteps();
      clearTimeout(retryTimer);
      retryTimer = setTimeout(pump, 5000);
    });
  }

  // verifyAdd: lần thêm dòng hỏng mạng có thể đã tới máy chủ (mất kết quả). Đọc lại nháp: đã đủ dòng thì
  // coi như xong (hiện mảnh mới), chưa thì gửi lại.
  function verifyAdd(job) {
    req('GET', '/sell/draft/' + job.draft).then(function (r) {
      return r.text().then(function (html) {
        inflight = null;
        if (r.status === 410 || r.status === 404) { failed = false; gone(job.key, html); pump(); return; }
        if (!r.ok) throw new Error('máy chủ');
        var tmp = document.createElement('div');
        tmp.innerHTML = html;
        var n = tmp.querySelectorAll('[data-line][data-product="' + job.product + '"]').length;
        if (n > job.before) {
          failed = false;
          savedAt[job.key] = clock();
          var later = queue.some(function (j) { return j.key === job.key; });
          if (!later && cur() && tabKey(cur()) === job.key && work.dataset.key === job.key) {
            var keep = focusPath();
            var typed = typedFields('');
            show(html);
            putTyped(typed);
            restoreFocus(keep);
          } else {
            renderTabs();
            renderSteps();
          }
          pump();
          return;
        }
        job.verify = false;
        queue.unshift(job);
        pump();
      });
    }).catch(function () {
      inflight = null;
      queue.unshift(job);
      failed = true;
      renderTabs();
      renderSteps();
      clearTimeout(retryTimer);
      retryTimer = setTimeout(pump, 5000);
    });
  }

  // typedFields nhớ chữ đã gõ chưa lưu ở các form khác form vừa lưu (vd. tiền khách đưa khi giảm đơn vừa lưu
  // xong); putTyped đặt lại vào mảnh mới.
  function typedFields(savedAction) {
    var out = [];
    [].forEach.call(work.querySelectorAll('input, textarea'), function (el) {
      if (!el.name || !el.form || el.form.getAttribute('action') === savedAction || el.value === el.defaultValue) return;
      var same = [].filter.call(el.form.elements, function (x) { return x.name === el.name; });
      out.push({ action: el.form.getAttribute('action'), name: el.name, i: same.indexOf(el), value: el.value });
    });
    return out;
  }
  function putTyped(list) {
    list.forEach(function (f) {
      var form = [].filter.call(work.querySelectorAll('form'), function (x) { return x.getAttribute('action') === f.action; })[0];
      var el = form && [].filter.call(form.elements, function (x) { return x.name === f.name; })[f.i];
      if (el && !el.disabled) el.value = f.value;
    });
    applyPay();
  }

  function clock() {
    var d = new Date();
    return ('0' + d.getHours()).slice(-2) + ':' + ('0' + d.getMinutes()).slice(-2);
  }

  work.addEventListener('change', function (e) {
    if (e.target.closest('[data-browse-form]')) { if (e.target.type === 'checkbox') reloadBrowse(); return; }
    var form = e.target.closest('form');
    if (!form || !curDoc() || curDoc().dataset.doc !== 'draft') return;
    if (form.matches('[data-order-form], [data-line-form], .ln-unit')) send(form);
    if (form.matches('[data-sale-date]')) send(form, 'nofocus'); // ô Ngày bán (003 câu chuyện 9)
    if (form.matches('[data-ship-form]')) { shipOpen[work.dataset.key] = true; shipToggle(form); send(form, 'nofocus'); } // ô Giao hàng (004)
  });

  // ---------- ô Giao hàng (specs/004-giao-hang câu chuyện 1) ----------

  // shipToggle ẩn, hiện các ô theo cách giao ngay khi chọn, không đợi máy chủ: Khách lấy ẩn hết (vẫn giữ chữ,
  // tiêu chí 1.8); Người chở, Xe thu chỉ khi Xe ngoài.
  // Phần thêm 2 (câu chuyện 7, 9): Khách lấy có Lấy ngay / Hẹn lấy (Hẹn lấy chỉ có ô Ngày hẹn, ghi chú); nhóm
  // Người đi giao chỉ khi giao, Xe, Tài xế khi Xe nhà, Người chở, Xe thu khi Xe ngoài.
  function shipToggle(form) {
    var m = form.querySelector('input[name=method]:checked');
    m = m ? m.value : 'pickup';
    var later = m === 'pickup' && !!form.querySelector('input[name=later][value="1"]:checked');
    form.dataset.method = later ? 'later' : m;
    var show = function (sel, on) { var el = form.querySelector(sel); if (el) el.hidden = !on; };
    show('[data-ship-take]', m === 'pickup');
    show('[data-ship-fields]', !form.classList.contains('folded') && (m !== 'pickup' || later));
    show('[data-ship-where]', !later);
    show('[data-ship-crew]', m !== 'pickup');
    show('[data-ship-own]', m === 'own');
    show('[data-ship-out]', m === 'outside');
    var lbl = form.querySelector('[data-ship-datelbl]');
    if (lbl) lbl.firstChild.nodeValue = (later ? 'Ngày hẹn' : 'Ngày giao') + ' ';
  }
  // shipOpen: tab đang sửa ô Giao hàng (bấm Sửa, F10, đổi một ô): giữ mở khi mảnh vẽ lại sau mỗi lần lưu.
  var shipOpen = {};
  function shipUnfold(focus) {
    var form = work.querySelector('.doc:not([hidden]) [data-ship-form]');
    if (!form) return;
    if (form.classList.contains('folded')) {
      form.classList.remove('folded');
      var sum = form.querySelector('[data-ship-sum]'), btn = form.querySelector('[data-ship-open]');
      if (sum) sum.hidden = true;
      if (btn) btn.hidden = true;
      form.querySelector('[data-ship-edit]').hidden = false;
      shipToggle(form);
    }
    shipOpen[work.dataset.key] = true;
    var sm = focus && form.querySelector('input[name=method]:checked:not([disabled])');
    if (sm) sm.focus();
  }
  // Ô địa chỉ giao của khách có mã: bấm (hoặc Enter, Space khi ô đang chọn) mở khung chọn địa chỉ (addr_pick.js,
  // specs/008-so-dia-chi-giao câu chuyện 1); chọn, thêm xong thì điền địa chỉ, SĐT nhận rồi lưu nháp.
  work.addEventListener('click', function (e) {
    var b = e.target.closest('[data-addr-box]');
    if (!b || b.disabled || !window.AddrPick) return;
    var form = b.closest('[data-ship-form]');
    window.AddrPick.open({ cust: b.dataset.cust, code: b.dataset.code, current: form.elements.address.value, back: b, byKey: e.detail === 0,
      onPick: function (address, phone, message) {
        form.elements.address.value = address;
        form.elements.phone.value = phone;
        b.querySelector('[data-addr-text]').textContent = address;
        send(form, 'nofocus');
        if (message) toast(message);
      } });
  });

  // ---------- thanh toán (11.8) ----------

  // pay thanh toán nháp đang mở. Ô sửa nháp đang gõ dở (chưa rời ô) thì gửi trước; còn lần lưu của nháp đang
  // đi hoặc chờ thì đợi xong, để hóa đơn đúng số vừa gõ. Lưu không được thì không thanh toán. Trong lúc đợi
  // mà sang tab khác thì thôi. Kết quả về khi đã sang tab khác: tab nháp thành tab hóa đơn tại chỗ, không
  // đè tab đang xem.
  function pay() {
    var key = cur() && tabKey(cur());
    if (!key || cur().t !== 'draft' || !settle()) return;
    var a = document.activeElement;
    if (a && a.form && a.form.matches('[data-order-form], [data-line-form]') && a.value !== a.defaultValue) {
      a.defaultValue = a.value;
      send(a.form);
    }
    var cash = work.querySelector('[data-pay-form]');
    var body = cash && payBody(cash);
    var due0 = curDoc() && curDoc().dataset.due;
    var waited = false;
    rejected[key] = false;
    var attempt = function () {
      if (!cur() || tabKey(cur()) !== key) { toast('Chưa thanh toán: đã sang tab khác'); return; }
      if (unsaved(key)) { toast('Nháp chưa lưu được (mất mạng?): chưa thanh toán'); return; }
      if (pending(key)) { waited = true; setTimeout(attempt, 100); return; }
      if (rejected[key]) { toast('Chưa thanh toán: phần vừa sửa không lưu được, xem lời báo'); return; }
      var doc = curDoc();
      if (waited && doc && doc.dataset.due !== due0 && body) {
        // Tổng đổi trong lúc chờ lưu (vd bấm "Khách trả đủ" rồi +1): tiền đã nhập không còn khớp thì dừng.
        var num = function (v) { return parseInt(String(v || '').replace(/\D/g, ''), 10) || 0; };
        var given = num(body.get('cash')) + num(body.get('transfer'));
        if (given && given !== +doc.dataset.due) {
          toast('Tổng tiền vừa đổi thành ' + vnd(+doc.dataset.due) + ': kiểm tiền khách đưa rồi nhấn F9 lần nữa');
          return;
        }
      }
      var form = work.querySelector('[data-pay-form]');
      var btn = form && work.querySelector('.doc:not([hidden]) [data-pay-btn]');
      if (!btn || btn.disabled) return;
      // Tiền khách đưa lấy từ lúc bấm (mảnh có thể đã thay khi lưu xong).
      [].forEach.call(form.querySelectorAll('input[name=cash], input[name=transfer]'), function (el) {
        if (body && body.get(el.name) && !el.value) el.value = body.get(el.name);
      });
      var send2 = payBody(form);
      btn.disabled = true;
      var enable = function () { var b3 = work.querySelector('[data-pay-btn]'); if (b3 && work.dataset.key === key) b3.disabled = false; };
      // 003 câu chuyện 3: F9 mở khung hóa đơn xem trước; Hoàn thành trong khung mới lưu.
      req('POST', form.getAttribute('action').replace(/\/pay$/, '/preview'), send2).then(function (r) {
        return r.text().then(function (html) {
          enable();
          if (r.status === 401) { toLogin(r); return; }
          if (r.status === 410) { gone(key, html); return; }
          if (!r.ok && r.status !== 422) { toast('Chưa mở được hóa đơn xem trước (mã lỗi ' + r.status + ')'); return; }
          if (!cur() || tabKey(cur()) !== key || work.dataset.key !== key) return; // đã sang tab khác
          if (r.ok && /data-preview/.test(html)) { openSheet(html, key); return; }
          show(html); // nháp đã thanh toán (mảnh hóa đơn), hoặc lời báo lỗi trên nháp
        });
      }).catch(function () {
        enable();
        toast('Chưa mở được hóa đơn xem trước (mất mạng?), thử lại');
      });
    };
    attempt();
  }

  // ---------- in, phím tắt (11.29, 11.30) ----------

  // Công tắc tự in nhớ theo máy (không theo tài khoản), mặc định tắt.
  var AUTOPRINT = 'sell.autoprint';
  var autoBox = root.querySelector('[data-autoprint]');
  autoBox.checked = localStorage.getItem(AUTOPRINT) === '1';
  autoBox.addEventListener('change', function () { localStorage.setItem(AUTOPRINT, autoBox.checked ? '1' : '0'); });

  // autoPrint: thanh toán xong (mảnh trả về là hóa đơn) mà công tắc bật thì mở trang in; trang in tự mở hộp in.
  function autoPrint(r, html) {
    if (!r.ok || !autoBox.checked) return;
    var tmp = document.createElement('div');
    tmp.innerHTML = html;
    var doc = tmp.querySelector('.doc[data-doc="sale"], .doc[data-doc="booking"]');
    if (!doc || !doc.dataset.id) return;
    window.open(doc.dataset.doc === 'booking' ? '/print/booking/' + doc.dataset.id : '/sales/' + doc.dataset.id + '/print', '_blank');
  }

  var keysBox = root.querySelector('[data-keys-box]');
  function typing(el) {
    return !!el && (/^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName) || el.isContentEditable);
  }

  work.addEventListener('submit', function (e) {
    var form = e.target;
    if (form.matches('[data-pay-form]')) { e.preventDefault(); pay(); return; }
    if (form.matches('[data-sale-form]')) { e.preventDefault(); saleSubmit(form); return; }
    if (form.matches('[data-return-form]')) { e.preventDefault(); return; } // chỉ nút Lưu mới lưu (Enter không lưu)
    if (form.matches('[data-browse-form]')) { e.preventDefault(); reloadBrowse(); return; }
    if (form.matches('[data-order-form], [data-line-form], .ln-unit')) { e.preventDefault(); send(form); return; }
    if (form.matches('.ln form[action$="/delete"]')) { e.preventDefault(); send(form, 'nofocus'); return; }
    if (form.closest('[data-cust-box]') || form.matches('[data-sale-date], [data-ship-form]')) { e.preventDefault(); send(form, 'nofocus'); } // ✕ bỏ khách, bỏ thầu; Enter ở ô Ngày bán
  });

  // ---------- thêm hàng: ô tìm (11.13, 11.14), khung lọc (11.15) ----------

  // addLine thêm một dòng số lượng 1 đơn vị cơ bản vào nháp đang mở; hàng đã có thì vẫn thêm dòng mới, báo.
  function addLine(pid) {
    var tab = cur();
    if (!tab || tab.t !== 'draft' || !curDoc() || curDoc().dataset.doc !== 'draft') return;
    var key = tabKey(tab);
    var had = work.querySelector('[data-line][data-product="' + pid + '"] .ln-n');
    var before = work.querySelectorAll('[data-line][data-product="' + pid + '"]').length + addsPending(key, String(pid));
    if (had) toast('Hàng này đã có ở dòng ' + had.textContent.trim() + ': thêm dòng mới');
    else if (before > 0) toast('Hàng này đã có (vừa thêm, đang lưu): thêm dòng mới');
    var body = new URLSearchParams();
    body.set('product', pid);
    body.set('unit', '0');
    body.set('qty', '1');
    // before: số dòng hàng này nháp sẽ có trước lần thêm này; thử lại sau khi mất kết quả thì so để khỏi trùng.
    enqueue({ key: key, draft: tab.id, action: '/drafts/' + tab.id + '/lines', body: body, multi: true, product: String(pid), before: before });
    browseCounts();
  }

  function addsPending(key, pid) {
    return queue.concat(inflight ? [inflight] : []).filter(function (j) { return j.key === key && j.product === pid; }).length;
  }

  function vnd(n) { return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, '.'); }

  // Ô tìm: hỏi máy chủ sau khi ngừng gõ một chút; kết quả của chữ cũ về muộn thì bỏ (findSeq).
  var findSeq = 0;
  var findTimer = 0;
  var hits = [];
  var hitsQ = ''; // chữ của danh sách đang hiện
  var hitOn = 0;
  // search hỏi máy chủ; pick: thêm ngay hàng đầu danh sách mới (Enter khi danh sách đang hiện là của chữ cũ).
  function search(q, pick) {
    var seq = ++findSeq;
    q = q.trim();
    if (!q) { hits = []; hitsQ = ''; renderHits(false); return; }
    fetch('/sales/products?q=' + encodeURIComponent(q), { headers: { Accept: 'application/json' }, credentials: 'same-origin' })
      .then(function (r) {
        if (!r.ok) return r.text().then(function (t) { throw new Error(t.trim() || 'Lỗi máy chủ'); });
        return r.json();
      })
      .then(function (list) {
        if (seq !== findSeq) return;
        hits = list || [];
        hitsQ = q;
        hitOn = 0;
        if (pick) { if (hits[0]) pickHit(hits[0].id); else renderHits(true); return; }
        renderHits(true);
      }).catch(function (e) {
        if (seq === findSeq) toast(e instanceof TypeError ? 'Không tìm được (mất mạng?)' : 'Không tìm được: ' + e.message);
      });
  }
  function renderHits(show) {
    var box = work.querySelector('[data-hits]');
    if (!box) return;
    if (!show) { box.hidden = true; box.innerHTML = ''; return; }
    if (!hits.length) {
      box.innerHTML = '<p class="muted hit-none">Không có hàng khớp: gõ ít chữ hơn, hoặc bấm ☰ Lọc để chọn theo nhóm.</p>';
    } else {
      box.innerHTML = hits.map(function (h, i) {
        var units = (h.units || []).map(function (u) { return (u.price == null ? 'chưa có giá' : vnd(u.price)) + '/' + esc(u.name); }).join(' · ');
        return '<div class="hit' + (i === hitOn ? ' on' : '') + '" data-hit="' + h.id + '"><code>' + esc(h.code) + '</code> <b>' + esc(h.name) + '</b>' +
          (h.attrs ? ' <span class="muted">' + esc(h.attrs) + '</span>' : '') + '<span class="hit-price">' + units + '</span></div>';
      }).join('');
    }
    box.hidden = false;
  }
  function moveHit(d) {
    if (!hits.length) return;
    hitOn = (hitOn + d + hits.length) % hits.length;
    var box = work.querySelector('[data-hits]');
    [].forEach.call(box.querySelectorAll('[data-hit]'), function (el, i) { el.classList.toggle('on', i === hitOn); });
    var on = box.querySelector('[data-hit].on');
    if (on && on.scrollIntoView) on.scrollIntoView({ block: 'nearest' });
  }
  function pickHit(pid) {
    var hit = hits.filter(function (h) { return String(h.id) === String(pid); })[0];
    var q = work.querySelector('[data-find]');
    findSeq++;
    clearTimeout(findTimer);
    hitsQ = '';
    hits = [];
    renderHits(false);
    if (q) { q.value = ''; q.focus(); }
    if (retForm()) { if (hit) addRetNew(hit.code); return; }
    addLine(pid);
  }

  work.addEventListener('input', function (e) {
    var t = e.target;
    if (t.matches('[data-find]')) {
      clearTimeout(findTimer);
      var v = t.value;
      findTimer = setTimeout(function () { search(v); }, 150);
    } else if (t.closest('[data-browse-form]') && t.name === 'q') {
      clearTimeout(browse.timer);
      browse.timer = setTimeout(function () { reloadBrowse(); }, 200);
    }
  });
  work.addEventListener('keydown', function (e) {
    if (!e.target.matches('[data-find]')) return;
    var box = work.querySelector('[data-hits]');
    var open = box && !box.hidden;
    if (e.key === 'ArrowDown' && open) { e.preventDefault(); moveHit(1); }
    else if (e.key === 'ArrowUp' && open) { e.preventDefault(); moveHit(-1); }
    else if (e.key === 'Enter') {
      e.preventDefault();
      var v = e.target.value.trim();
      if (v && v !== hitsQ) { clearTimeout(findTimer); search(v, true); } // danh sách đang hiện là của chữ cũ
      else if (open && hits[hitOn]) pickHit(hits[hitOn].id);
    }
    else if (e.key === 'Escape' && open) { e.stopPropagation(); findSeq++; renderHits(false); }
    else if (e.key === 'Tab' && !e.shiftKey && !e.target.value.trim()) {
      // 11.31: thêm hàng xong (ô tìm trống), Tab tới ô số lượng của dòng vừa thêm (dòng cuối). Dòng còn đang
      // lưu thì chờ lưu xong; phím gõ trong lúc chờ để dành, đặt vào ô số lượng đó (review phase).
      var k4 = cur() && tabKey(cur());
      if (k4 && pending(k4)) { e.preventDefault(); waitQty = { key: k4, buf: '', at: Date.now() }; waitLastQty(); return; }
      var ls = work.querySelectorAll('.doc:not([hidden]) [data-line] input[name=qty]');
      if (ls.length) { e.preventDefault(); ls[ls.length - 1].focus(); ls[ls.length - 1].select(); }
    }
  });

  var waitQty = null;
  function waitLastQty() {
    if (!waitQty) return;
    if (!cur() || tabKey(cur()) !== waitQty.key) { waitQty = null; return; }
    // Chờ tối đa 2 giây: mất mạng thì việc lưu cứ chờ gửi lại, không giữ bàn phím mãi (review T110).
    if (pending(waitQty.key) && Date.now() - waitQty.at > 2000) {
      waitQty = null;
      toast('Dòng mới chưa lưu xong (mạng chậm hoặc mất mạng): phím vừa gõ chưa vào ô số lượng');
      return;
    }
    if (pending(waitQty.key)) { setTimeout(waitLastQty, 50); return; }
    var ls = work.querySelectorAll('.doc:not([hidden]) [data-line] input[name=qty]');
    var w = waitQty;
    waitQty = null;
    if (!ls.length) return;
    var el = ls[ls.length - 1];
    el.focus();
    if (w.buf) {
      el.value = w.buf; // đặt bằng code thì không có sự kiện change: gửi lưu ngay; gõ tiếp thì lưu như thường
      if (el.form) send(el.form);
    } else el.select();
  }
  document.addEventListener('keydown', function (e) {
    if (!waitQty || e.ctrlKey || e.altKey || e.metaKey) return;
    if (e.key === 'Escape') { waitQty = null; return; }
    if (e.key.length === 1) { e.preventDefault(); e.stopPropagation(); waitQty.buf += e.key; }
    else if (e.key === 'Backspace') { e.preventDefault(); e.stopPropagation(); waitQty.buf = waitQty.buf.slice(0, -1); }
  }, true);
  document.addEventListener('mousedown', function () { waitQty = null; }, true); // bấm chuột: bỏ chờ

  // Khung lọc: một khối giữ qua các lần nháp tải lại (đặt lại vào cột trái mảnh mới).
  var browse = { el: null, open: false, seq: 0, timer: 0 };
  function openBrowse() {
    browse.open = true;
    browse.el = browse.el || document.createElement('div');
    browse.el.className = 'browse-wrap';
    attachBrowse();
    reloadBrowse();
  }
  function closeBrowse() {
    browse.open = false;
    if (browse.el && browse.el.parentNode) browse.el.parentNode.removeChild(browse.el);
    if (browse.el) browse.el.innerHTML = '';
  }
  function attachBrowse() {
    if (!browse.open || !browse.el) return;
    var left = work.querySelector('.doc[data-doc="draft"] .doc-left');
    if (!left) { closeBrowse(); return; }
    if (browse.el.parentNode !== left) left.appendChild(browse.el);
    browseCounts();
  }
  function reloadBrowse(page) {
    clearTimeout(browse.timer); // lần này đã đọc chữ lọc mới nhất: lần chờ gõ (nếu có) không cần, không được đè trang
    var form = browse.el.querySelector('[data-browse-form]');
    var params = form ? new URLSearchParams(new FormData(form)) : new URLSearchParams();
    if (page) params.set('page', page);
    var seq = ++browse.seq;
    req('GET', '/sell/browse?' + params.toString()).then(function (r) { return r.text().then(function (html) { return { ok: r.ok, html: html }; }); }).then(function (res) {
      if (seq !== browse.seq || !browse.open) return;
      if (!res.ok) { toast(textOf(res.html) || 'Lọc không được'); return; }
      var a = document.activeElement;
      var typing = a && a.name === 'q' && browse.el.contains(a) ? { v: a.value, s: a.selectionStart } : null;
      browse.el.innerHTML = res.html;
      if (typing) {
        var q = browse.el.querySelector('input[name=q]');
        q.value = typing.v;
        q.focus();
        try { q.setSelectionRange(typing.s, typing.s); } catch (e) { /* bỏ qua */ }
      }
      browseCounts();
    }).catch(function () { toast('Không tải được khung lọc (mất mạng?)'); });
  }
  // browseCounts: góc mỗi ô ghi số dòng của hàng đó trên nháp (kể cả lần thêm đang chờ lưu).
  function browseCounts() {
    if (!browse.open || !browse.el) return;
    var key = cur() && tabKey(cur());
    var jobs = queue.concat(inflight ? [inflight] : []).filter(function (j) { return j.key === key && j.product; });
    [].forEach.call(browse.el.querySelectorAll('[data-add]'), function (c) {
      var id = c.dataset.add;
      var n = work.querySelectorAll('[data-line][data-product="' + id + '"]').length +
        jobs.filter(function (j) { return j.product === id; }).length;
      var badge = c.querySelector('[data-added]');
      if (badge) { badge.textContent = n; badge.hidden = n === 0; }
    });
  }

  // ---------- khung giá dòng (11.19) ----------
  // Đơn giá (giá lẻ, chỉ xem), Giảm (VND hoặc %), Giá bán. Tính lại tại chỗ; đóng (Enter, Esc, bấm ra ngoài)
  // thì gửi theo ô sửa sau cùng: sửa giá bán → price; sửa giảm → disc hoặc disc_pct; không sửa gì → không gửi.

  var pp = null; // {el, line, list, mode, last}
  function money(s) { var d = String(s).replace(/[^\d]/g, ''); return d === '' ? null : +d; }
  function pctNum(s) { var v = parseFloat(String(s).replace(',', '.')); return isNaN(v) ? null : v; }
  function pctText(v) { return String(Math.round(v * 100) / 100).replace('.', ','); }

  function openPrice(btn) {
    if (!closePrice(true)) return;
    var row = btn.closest('[data-line]');
    var list = btn.dataset.list === '' ? null : +btn.dataset.list;
    var price = +btn.dataset.unitPrice;
    var mode = btn.dataset.pct ? 'pct' : 'vnd';
    var el = document.createElement('div');
    el.className = 'price-pop';
    el.setAttribute('data-price-pop', '');
    el.innerHTML = '<div class="pr"><span>Đơn giá</span><span class="v" data-list-text>' + (list == null ? 'chưa có giá lẻ' : vnd(list)) + '</span></div>' +
      '<div class="pr"><span>Giảm giá</span><span class="v"><input name="disc" inputmode="decimal" autocomplete="off"' + (list == null ? ' disabled' : '') + '>' +
      '<span class="seg"><button type="button" data-mode="vnd">VND</button><button type="button" data-mode="pct">%</button></span></span></div>' +
      '<div class="pr"><span>Giá bán</span><span class="v"><input name="sale" inputmode="numeric" autocomplete="off"></span></div>';
    document.body.appendChild(el);
    var r = btn.getBoundingClientRect();
    el.style.top = Math.min(r.bottom + 4, innerHeight - el.offsetHeight - 8) + 'px';
    el.style.left = Math.max(8, r.right - el.offsetWidth) + 'px';
    pp = { el: el, line: row.dataset.line, key: tabKey(cur()), list: list, mode: mode, last: '' };
    el.querySelector('[name=sale]').value = vnd(price);
    if (btn.dataset.pct) el.querySelector('[name=disc]').value = btn.dataset.pct;
    else if (list != null && price < list) el.querySelector('[name=disc]').value = vnd(list - price);
    setMode(mode);
    var first = el.querySelector(list == null ? '[name=sale]' : '[name=disc]');
    first.focus();
    first.select();
  }

  function setMode(m) {
    if (pp.mode !== m && pp.last === 'disc') pp.last = 'sale';
    pp.mode = m;
    [].forEach.call(pp.el.querySelectorAll('[data-mode]'), function (b) { b.classList.toggle('on', b.dataset.mode === m); });
    fromSale(); // ô giảm theo kiểu mới, giá bán giữ nguyên
  }
  function fromSale() {
    var sale = money(pp.el.querySelector('[name=sale]').value);
    var d = pp.el.querySelector('[name=disc]');
    if (pp.list == null || sale == null || sale >= pp.list) { d.value = ''; return; }
    d.value = pp.mode === 'pct' ? pctText((pp.list - sale) / pp.list * 100) : vnd(pp.list - sale);
  }
  function fromDisc() {
    var v = pp.el.querySelector('[name=disc]').value;
    var sale = pp.el.querySelector('[name=sale]');
    if (v.trim() === '') { sale.value = vnd(pp.list); return; }
    if (pp.mode === 'pct') {
      var p = Math.min(Math.max(pctNum(v) || 0, 0), 100);
      sale.value = vnd(pp.list - Math.round(pp.list * p / 100));
    } else {
      sale.value = vnd(pp.list - Math.min(money(v) || 0, pp.list));
    }
  }

  var MONEY_RE = /^(\d{1,3}(\.\d{3})+|\d+)$/;
  var PCT_RE = /^\d{1,3}([.,]\d{1,2})?$/;

  // priceError: lời báo nếu ô vừa sửa gõ sai (khung giữ mở), rỗng nếu được.
  function priceError(p) {
    var sale = p.el.querySelector('[name=sale]').value.trim();
    var disc = p.el.querySelector('[name=disc]').value.trim();
    if (p.last === 'disc' && disc !== '') {
      if (p.mode === 'pct') {
        if (!PCT_RE.test(disc) || pctNum(disc) > 100) return ['disc', 'Giảm % không hợp lệ: số từ 0 tới 100, tối đa 2 chữ số lẻ'];
      } else {
        if (!MONEY_RE.test(disc)) return ['disc', 'Giảm giá không hợp lệ: chỉ gõ số đồng'];
        if (money(disc) > p.list) return ['disc', 'Giảm ' + vnd(money(disc)) + ' lớn hơn giá lẻ ' + vnd(p.list)];
      }
    }
    if (p.last === 'sale' && sale !== '' && !MONEY_RE.test(sale)) return ['sale', 'Giá bán không hợp lệ: chỉ gõ số đồng'];
    return null;
  }

  // closePrice đóng khung; apply: gửi nếu có sửa. Gõ sai thì báo, giữ khung, trả false.
  function closePrice(apply) {
    if (!pp) return true;
    var p = pp;
    var bad = apply && p.last && priceError(p);
    if (bad) {
      toast(bad[1]);
      var f = p.el.querySelector('[name=' + bad[0] + ']');
      f.focus();
      f.select();
      return false;
    }
    pp = null;
    p.el.remove();
    if (!apply || !p.last || !cur() || tabKey(cur()) !== p.key) return true;
    var row = work.querySelector('[data-line="' + p.line + '"]');
    var form = row && row.querySelector('[data-line-form]');
    if (!form) return true;
    var sale = p.el.querySelector('[name=sale]').value.trim();
    var disc = p.el.querySelector('[name=disc]').value.trim();
    var vals = { price: '', disc: '', disc_pct: '' };
    if (p.last === 'disc' && disc !== '') {
      if (p.mode === 'pct') vals.disc_pct = disc; else vals.disc = String(money(disc));
    } else if (p.last === 'sale' && sale !== '') {
      if (money(sale) !== p.list) vals.price = String(money(sale));
    } else if (p.last === 'sale') {
      return true; // xóa trống ô giá bán: không đổi gì (xóa trống ô giảm: về giá lẻ)
    }
    Object.keys(vals).forEach(function (n) { form.querySelector('[name=' + n + ']').value = vals[n]; });
    send(form, 'nofocus');
    return true;
  }

  document.addEventListener('input', function (e) {
    if (!pp || !pp.el.contains(e.target)) return;
    if (e.target.name === 'sale') { pp.last = 'sale'; fromSale(); }
    else if (e.target.name === 'disc') { pp.last = 'disc'; fromDisc(); }
  });
  document.addEventListener('keydown', function (e) {
    if (!pp || qc) return;
    if (e.key === 'Escape' || (e.key === 'Enter' && pp.el.contains(e.target))) { e.preventDefault(); e.stopPropagation(); closePrice(true); }
  }, true);
  document.addEventListener('click', function (e) {
    var m = pp && pp.el.contains(e.target) && e.target.closest('[data-mode]');
    if (m) { setMode(m.dataset.mode); pp.el.querySelector('[name=disc]').focus(); }
  });
  document.addEventListener('mousedown', function (e) {
    if (!pp) return;
    if (pp.el.contains(e.target)) {
      if (e.target.closest('[data-mode]')) e.preventDefault(); // giữ con trỏ ở ô đang gõ
      return;
    }
    if (e.target.closest('[data-price]')) return;
    closePrice(true);
  });

  // ---------- ghi chú dòng (11.25) ----------
  function openNote(row) {
    if (row.querySelector('[data-note-in]')) { row.querySelector('[data-note-in]').focus(); return; }
    var form = row.querySelector('[data-line-form]');
    var shown = row.querySelector('.ln-note');
    if (shown) shown.hidden = true;
    var inp = document.createElement('input');
    inp.setAttribute('data-note-in', '');
    inp.className = 'ln-note-in';
    inp.maxLength = 250;
    inp.placeholder = 'Ghi chú dòng (in dưới tên hàng)';
    inp.value = form.querySelector('[name=line_note]').value;
    row.querySelector('.ln-acts').before(inp);
    inp.focus();
  }
  function closeNote(inp, save) {
    var row = inp.closest('[data-line]');
    var form = row.querySelector('[data-line-form]');
    var old = form.querySelector('[name=line_note]').value;
    var v = inp.value.trim();
    inp.dataset.dropping = '1';
    inp.remove();
    var shown = row.querySelector('.ln-note');
    if (shown) shown.hidden = false;
    if (save && v !== old) {
      form.querySelector('[name=line_note]').value = v;
      send(form, 'nofocus');
    }
  }
  work.addEventListener('keydown', function (e) {
    if (!e.target.matches('[data-note-in]')) return;
    if (e.key === 'Enter') { e.preventDefault(); closeNote(e.target, true); }
    else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeNote(e.target, false); }
  });
  work.addEventListener('focusout', function (e) {
    if (e.target.matches && e.target.matches('[data-note-in]') && e.target.isConnected && !e.target.dataset.dropping) closeNote(e.target, true);
  });

  // ---------- khung quy cách (11.20, 11.21) ----------
  // Cột theo kiểu: mét Dài × Số tấm; m2 Dài × Rộng × Số tấm; khối Dài × Rộng × Cao × Số; đơn vị khác chữ ×
  // Số lượng (không gõ nhanh). Xong gửi các đoạn đủ; máy chủ tính số lượng dòng và kiểm giới hạn.

  var QC_COLS = {
    len: [['len', 'Dài m'], ['count', 'Số tấm']],
    area: [['len', 'Dài m'], ['wid', 'Rộng m'], ['count', 'Số tấm']],
    vol: [['len', 'Dài m'], ['wid', 'Rộng m'], ['hei', 'Cao m'], ['count', 'Số']],
    text: [['label', 'Quy cách'], ['count', 'Số lượng']]
  };
  var qc = null; // {el, kind, cols, unit, line, key, action, had}
  function num(s) {
    s = String(s).trim().replace(',', '.');
    return /^\d+(\.\d+)?$/.test(s) ? +s : NaN;
  }
  function fq(n) { return qtyText(n); }
  function esc(s) { return String(s).replace(/[&<>"]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; }); }

  function openQC(row) {
    closeQC();
    var kind = QC_COLS[row.dataset.kind] ? row.dataset.kind : 'text';
    var pieces = [];
    try { pieces = JSON.parse(row.dataset.pieces || '[]') || []; } catch (e) { pieces = []; }
    qc = { kind: kind, cols: QC_COLS[kind], unit: row.dataset.unitName, line: row.dataset.line, key: tabKey(cur()),
      action: row.dataset.piecesAction, had: pieces.length > 0 };
    var el = document.createElement('div');
    el.className = 'modal-bg';
    el.setAttribute('data-qc-box', '');
    var name = row.querySelector('.nm').textContent;
    el.innerHTML = '<div class="modal wide" role="dialog" aria-label="Quy cách"><h3>Quy cách - ' + esc(name) + '</h3>' +
      (kind === 'text' ? '' : '<div class="qc-quick">Gõ nhanh <input data-qc-quick autocomplete="off" placeholder="' +
        { len: 'vd 3.3x8 1.5x4', area: 'vd 2x1.2x5 (dài x rộng x số tấm)', vol: 'vd 2x1x0.5x1' }[kind] + '"></div>' +
        '<div class="qc-help">Mỗi đoạn cách nhau dấu cách; số lẻ dùng dấu chấm hoặc phẩy. Enter để thêm; ô trống Enter là Xong.</div>') +
      '<table class="qct"><thead><tr><th></th>' + qc.cols.map(function (c) { return '<th>' + c[1] + '</th>'; }).join('') +
      '<th>= ' + esc(qc.unit) + '</th></tr></thead><tbody data-qc-body></tbody></table>' +
      '<button type="button" class="link" data-qc-add>+ Thêm đoạn</button>' +
      '<div class="qc-total" data-qc-sum></div>' +
      '<div class="row"><button type="button" class="btn btn-danger-line" data-qc-clear>Bỏ quy cách</button>' +
      '<button type="button" class="btn" data-qc-cancel>Hủy</button><button type="button" class="btn btn-primary" data-qc-ok>Xong (Enter)</button></div></div>';
    document.body.appendChild(el);
    qc.el = el;
    (pieces.length ? pieces : [{}]).forEach(addRow);
    qcTotals();
    (el.querySelector('[data-qc-quick]') || el.querySelector('[data-qc-row] input')).focus();
  }

  function addRow(p) {
    var tr = document.createElement('tr');
    tr.setAttribute('data-qc-row', '');
    tr.innerHTML = '<td><button type="button" data-qc-del title="Bỏ đoạn">✕</button></td>' + qc.cols.map(function (c) {
      return '<td><input name="' + c[0] + '" value="' + esc(p[c[0]] || '') + '"' + (c[0] === 'label' ? ' maxlength="100" class="qc-label"' : ' inputmode="decimal"') + ' autocomplete="off"></td>';
    }).join('') + '<td class="sub" data-qc-sub></td>';
    qc.el.querySelector('[data-qc-body]').appendChild(tr);
    return tr;
  }

  // rowPiece: đoạn của hàng, hoặc null nếu trống hết, hoặc false nếu gõ dở / sai.
  function rowPiece(tr) {
    var p = {}, empty = true, ok = true;
    qc.cols.forEach(function (c) {
      var v = tr.querySelector('[name=' + c[0] + ']').value.trim();
      if (v !== '') empty = false;
      if (c[0] === 'label') { if (v === '') ok = false; p.label = v; }
      else { var n = num(v); if (!(n > 0)) ok = false; p[c[0]] = n; }
    });
    return empty ? null : ok ? p : false;
  }
  function pieceQty(p) {
    return qc.cols.reduce(function (q, c) { return c[0] === 'label' ? q : q * p[c[0]]; }, 1);
  }

  function qcTotals() {
    var sum = 0, n = 0, count = 0;
    [].forEach.call(qc.el.querySelectorAll('[data-qc-row]'), function (tr) {
      var p = rowPiece(tr);
      tr.querySelector('[data-qc-sub]').textContent = p ? fq(pieceQty(p)) : '';
      if (p) { sum += pieceQty(p); n++; count += p.count; }
    });
    var more = !n ? '' : qc.kind === 'text' ? ' (' + n + ' dòng quy cách)' : ' (' + fq(count) + ' tấm, ' + n + ' đoạn)';
    qc.el.querySelector('[data-qc-sum]').textContent = 'Số lượng điền vào dòng: ' + fq(sum) + ' ' + qc.unit + more;
  }

  function parseQuick() {
    var inp = qc.el.querySelector('[data-qc-quick]');
    var bad = [];
    var want = qc.cols.length;
    inp.value.trim().split(/\s+/).filter(Boolean).forEach(function (tok) {
      var parts = tok.split(/[x×*]/i).map(num);
      if (parts.length !== want || parts.some(function (v) { return !(v > 0); })) { bad.push(tok); return; }
      [].forEach.call(qc.el.querySelectorAll('[data-qc-row]'), function (tr) { if (rowPiece(tr) === null) tr.remove(); });
      var p = {};
      qc.cols.forEach(function (c, j) { p[c[0]] = fq(parts[j]); });
      addRow(p);
    });
    inp.value = bad.join(' ');
    qcTotals();
    if (bad.length) toast('Không hiểu: ' + bad.join(', ') + ' (cần ' + want + ' số nối bằng x, vd ' + inp.placeholder.replace(/^vd /, '').split(' ')[0] + ')');
  }

  function closeQC() { if (qc) { qc.el.remove(); qc = null; } }

  // doneQC gửi các đoạn (pieces rỗng = bỏ quy cách).
  function doneQC(clear) {
    var ps = [];
    if (!clear) {
      var rows = qc.el.querySelectorAll('[data-qc-row]');
      for (var i = 0; i < rows.length; i++) {
        var p = rowPiece(rows[i]);
        if (p === false) { toast('Đoạn ' + (i + 1) + ' chưa đủ hoặc sai số'); rows[i].querySelector('input').focus(); return; }
        if (p) ps.push(rows[i]);
      }
      if (!ps.length && !qc.had) { closeQC(); return; }
    }
    var body = new URLSearchParams();
    ps.forEach(function (tr) {
      body.append('kind', qc.kind);
      ['len', 'wid', 'hei', 'count', 'label'].forEach(function (k) {
        var inp = tr.querySelector('[name=' + k + ']');
        body.append(k, inp ? inp.value.trim() : '');
      });
    });
    var job = { key: qc.key, action: qc.action, body: body, after: 'nofocus' };
    var same = cur() && tabKey(cur()) === qc.key;
    closeQC();
    if (same) enqueue(job);
  }

  document.addEventListener('input', function (e) {
    if (qc && qc.el.contains(e.target) && e.target.closest('[data-qc-row]')) qcTotals();
  });
  document.addEventListener('click', function (e) {
    if (!qc || !qc.el.contains(e.target)) return;
    var t = e.target;
    if (t.closest('[data-qc-del]')) { t.closest('[data-qc-row]').remove(); qcTotals(); }
    else if (t.closest('[data-qc-add]')) { addRow({}).querySelector('input').focus(); qcTotals(); }
    else if (t.closest('[data-qc-cancel]')) closeQC();
    else if (t.closest('[data-qc-clear]')) doneQC(true);
    else if (t.closest('[data-qc-ok]')) doneQC(false);
    else if (t === qc.el) closeQC();
  });
  document.addEventListener('keydown', function (e) {
    if (!qc) return;
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeQC(); return; }
    if (e.key !== 'Enter' || !qc.el.contains(e.target) || e.target.tagName === 'BUTTON') return;
    e.preventDefault();
    e.stopPropagation();
    if (e.target.matches('[data-qc-quick]') && e.target.value.trim()) parseQuick();
    else doneQC(false);
  }, true);

  // ---------- khung chi tiết hàng (11.23, 11.24) ----------
  // Mở theo một dòng; nháp vẽ lại (sau +/−, đổi mẫu) thì khung đọc lại theo hàng hiện tại của dòng.

  var det = null; // {el, line, key}
  var detSeq = 0;
  function openDetail(row) {
    det = { el: det && det.el, line: row.dataset.line, key: tabKey(cur()) };
    loadDetail();
  }
  function loadDetail() {
    var row = det && work.querySelector('[data-line="' + det.line + '"]');
    var doc = curDoc();
    if (!row || !doc || !cur() || tabKey(cur()) !== det.key) { closeDetail(); return; }
    var seq = ++detSeq;
    req('GET', '/sell/product/' + row.dataset.product + '?draft=' + doc.dataset.id + '&line=' + det.line).then(function (r) {
      if (!r.ok) throw new Error('chi tiết ' + r.status);
      return r.text();
    }).then(function (html) {
      if (!det || detSeq !== seq) return;
      var wrap = document.createElement('div');
      wrap.innerHTML = html;
      var el = wrap.firstElementChild;
      if (det.el) det.el.replaceWith(el); else document.body.appendChild(el);
      det.el = el;
    }).catch(function () { toast('Không mở được chi tiết hàng'); });
  }
  function closeDetail() { if (det && det.el) det.el.remove(); det = null; }
  function detailRow() { return det && work.querySelector('[data-line="' + det.line + '"]'); }

  document.addEventListener('click', function (e) {
    if (!det || !det.el || !det.el.contains(e.target)) return;
    var t = e.target;
    var row = detailRow();
    if (t === det.el || t.closest('[data-detail-close]')) { closeDetail(); return; }
    if (!row) return;
    if (t.closest('[data-dt-plus]')) row.querySelector('[data-plus]').click();
    else if (t.closest('[data-dt-minus]')) row.querySelector('[data-minus]').click();
    else if (t.closest('[data-dt-qc]')) openQC(row);
    else {
      var v = t.closest('[data-variant]');
      if (!v || v.disabled) return;
      var body = new URLSearchParams();
      body.append('product', v.dataset.variant);
      enqueue({ key: det.key, action: row.dataset.piecesAction.replace(/\/pieces$/, '/product'), body: body, after: 'nofocus' });
    }
  });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape' && det && !qc && !pp) { e.preventDefault(); e.stopPropagation(); closeDetail(); }
  }, true);

  // ---------- Nháp chờ (11.4) ----------

  function openIDs() {
    return state.tabs.filter(function (t) { return t.t === 'draft'; }).map(function (t) { return t.id; }).join(',');
  }
  var waitingN = root.querySelector('[data-waiting-n]');
  var waitingPop = root.querySelector('[data-waiting-pop]');
  function refreshWaiting() {
    return req('GET', '/sell/waiting?open=' + encodeURIComponent(openIDs())).then(function (r) { return r.text(); }).then(function (html) {
      waitingPop.innerHTML = html;
      var box = waitingPop.querySelector('[data-waiting-list]');
      waitingN.textContent = box ? box.dataset.n : '0';
    }).catch(function () { /* thử lại lần sau */ });
  }

  // ---------- thanh tab, công cụ ----------

  root.addEventListener('click', function (e) {
    var t = e.target;
    var close = t.closest('[data-close]');
    if (close) { e.stopPropagation(); closeTab(indexOfTab(close.closest('[data-tab]'))); return; }
    var tabEl = t.closest('[data-tab]');
    if (tabEl) { open(indexOfTab(tabEl)); return; }
    if (t.closest('[data-new-draft]')) { newDraft(); return; }
    if (t.closest('[data-waiting]')) { waitingPop.hidden = !waitingPop.hidden; if (!waitingPop.hidden) refreshWaiting(); return; }
    var w = t.closest('[data-waiting-pop] [data-draft]');
    if (w) { waitingPop.hidden = true; addTab({ t: 'draft', id: w.dataset.draft, name: '' }, true); return; }
    if (t.closest('[data-keys]')) { keysBox.hidden = false; return; }
    if (t.closest('[data-keys-x]') || t === keysBox) { keysBox.hidden = true; return; }
    if (t.closest('[data-print-menu]')) { var pp = root.querySelector('[data-print-pop]'); pp.hidden = !pp.hidden; return; }
    var or = t.closest('[data-open-return]');
    if (or) { addTab({ t: 'return', id: or.dataset.openReturn, name: '' }); return; }
    var os = t.closest('[data-open-sale]');
    if (os) { addTab({ t: 'sale', id: os.dataset.openSale, name: '' }); return; }
    var rt = t.closest('[data-return]');
    if (rt) { addTab({ t: 'return-new', id: rt.dataset['return'], code: curDoc().dataset.code, name: '' }); return; }
    var pb = t.closest('[data-line] [data-price]');
    if (pb && !pb.disabled) { if (pp && pp.line === pb.closest('[data-line]').dataset.line) closePrice(true); else openPrice(pb); return; }
    var db = t.closest('[data-line] [data-detail]');
    if (db) { openDetail(db.closest('[data-line]')); return; }
    var qb = t.closest('[data-line] [data-qc]');
    if (qb && !qb.disabled) { openQC(qb.closest('[data-line]')); return; }
    var nb = t.closest('[data-line] [data-note]');
    if (nb) { openNote(nb.closest('[data-line]')); return; }
    var hit = t.closest('[data-hit]');
    if (hit) { pickHit(hit.dataset.hit); return; }
    if (t.closest('[data-browse]')) { openBrowse(); return; }
    if (t.closest('[data-browse-done]')) { closeBrowse(); focusSearch(); return; }
    var pg = t.closest('[data-browse-box] [data-page]');
    if (pg) { reloadBrowse(pg.dataset.page); return; }
    var cell = t.closest('[data-browse-box] [data-add]');
    if (cell) { addLine(cell.dataset.add); return; }
    if (t.closest('[data-pay-full]')) { payFull(); return; }
    var rs = t.closest('[data-ret-step]');
    if (rs && retForm()) { retStep(rs); return; }
    if (t.closest('[data-ret-save]') && retForm()) { saveReturn(retForm()); return; }
    if (t.closest('[data-new-x]') && retForm()) { t.closest('[data-new-line]').remove(); retPreview(true); return; }
    if (t.closest('[data-ret-full]')) { var rf = retForm(); rf.elements.cash.value = curDoc().dataset.extra; retPreview(true); return; }
    var act = t.closest('[data-sale-act]');
    if (act) { saleAct(act.dataset.saleAct); return; }
    var ptab = t.closest('[data-paytab]');
    if (ptab) { payTab(ptab.dataset.paytab); return; }
    if (t.closest('[data-add-charge]')) { addCharge(); return; }
    if (t.closest('[data-delete-draft]')) { deleteDraft(); return; }
    if (t.closest('[data-ship-open]')) { shipUnfold(true); return; }
    var minus = t.closest('[data-minus], [data-plus]');
    if (minus) { step(minus); }
  });

  function indexOfTab(el) {
    return el ? state.tabs.map(tabKey).indexOf(el.dataset.tab) : -1;
  }

  function closeTab(i) {
    var tab = state.tabs[i];
    if (!tab) return;
    if (tab.t === 'return-new' && i === state.on && dirtyReturn() && !confirm('Bỏ phiếu đổi trả đang lập?')) return;
    if (i === state.on) { drop(i); refreshWaiting(); return; }
    state.tabs.splice(i, 1);
    if (i < state.on) state.on--;
    store();
    renderTabs();
    refreshWaiting();
  }

  function dirtyReturn() {
    var doc = curDoc();
    if (!doc) return false;
    return [].some.call(doc.querySelectorAll('input[name=qty], input[name=new_code]'), function (i) { return i.value.trim() !== ''; });
  }

  root.querySelector('[data-open-doc]').addEventListener('submit', function (e) {
    e.preventDefault();
    var input = e.target.querySelector('input');
    var code = input.value.trim();
    if (!code) return;
    req('GET', '/sell/open?code=' + encodeURIComponent(code)).then(function (r) {
      if (r.status === 404) { toast('Không có đơn, phiếu đổi trả mã ' + code); return; }
      return r.json().then(function (hit) {
        input.value = '';
        addTab({ t: hit.type, id: String(hit.id), name: '' });
      });
    }).catch(function () { toast('Không tìm được (mất mạng?)'); });
  });

  // ---------- tiền (11.27) ----------

  // Tab trả tiền chọn theo từng tab chứng từ; vẽ lại mảnh (sau mỗi lần lưu) không đưa về Tiền mặt.
  var payKinds = {};
  var payAccts = {}; // tài khoản nhận đã chọn theo nháp (009 câu chuyện 1.6), giữ qua lần vẽ lại
  var qrTimer = 0, qrSeq = 0;

  // payQR vẽ mã QR ngay ở ô trả tiền (009 câu chuyện 1.6): số chuyển khoản đã gõ (tab Chuyển khoản trống: cả số
  // khách cần trả), tài khoản đang chọn; chờ 250 ms sau lần gõ cuối. Tiền mặt: ẩn.
  function payQR(doc, kind) {
    var box = doc.querySelector('[data-pay-qr]');
    if (!box) return;
    clearTimeout(qrTimer);
    var amount = '';
    if (kind !== 'cash') {
      amount = doc.querySelector('input[name=transfer]').value.replace(/[.\s]/g, '');
      if (!amount && kind === 'transfer') amount = doc.dataset.due || '';
    }
    if (!amount || amount === '0') { box.hidden = true; box.innerHTML = ''; box.dataset.q = ''; return; }
    var acct = doc.querySelector('[data-pay-acct] [name=bank_account]');
    var q = 'amount=' + encodeURIComponent(amount) + (acct ? '&account=' + encodeURIComponent(acct.value) : '');
    if (box.dataset.q === q) { box.hidden = !box.innerHTML.trim(); return; }
    var url = doc.querySelector('[data-pay-form]').getAttribute('action').replace(/\/pay$/, '/qr') + '?' + q;
    var seq = ++qrSeq;
    qrTimer = setTimeout(function () {
      req('GET', url).then(function (r) { return r.ok ? r.text() : ''; }).then(function (html) {
        if (seq !== qrSeq || !box.isConnected) return;
        box.innerHTML = html;
        box.dataset.q = q;
        box.hidden = !html.trim();
      });
    }, 250);
  }

  function payTab(kind) {
    payKinds[work.dataset.key] = kind;
    applyPay();
  }

  // applyPay hiện ô tiền theo tab trả tiền, rồi dòng Tiền thối / Còn nợ, link trả đủ (11.27).
  function applyPay() {
    var doc = curDoc();
    if (!doc || doc.dataset.doc !== 'draft' || !doc.querySelector('[data-pay-form]')) return;
    var kind = payKinds[work.dataset.key] || 'cash';
    [].forEach.call(doc.querySelectorAll('[data-paytab]'), function (b) { b.classList.toggle('on', b.dataset.paytab === kind); });
    doc.querySelector('[data-pay="cash"]').hidden = kind === 'transfer';
    doc.querySelector('[data-pay="transfer"]').hidden = kind === 'cash';
    var acctRow = doc.querySelector('[data-pay-acct]');
    if (acctRow) {
      acctRow.hidden = kind === 'cash';
      var sel = acctRow.querySelector('select[name=bank_account]');
      var keep = payAccts[work.dataset.key];
      if (sel && keep && sel.querySelector('option[value="' + keep + '"]')) sel.value = keep;
    }
    payQR(doc, kind);
    var due = +doc.dataset.due || 0;
    var paid = 0, typed = false;
    [].forEach.call(doc.querySelectorAll('[data-pay]:not([hidden]) input'), function (el) {
      var v = el.value.replace(/[.\s]/g, '');
      if (v) { typed = true; paid += parseInt(v, 10) || 0; }
    });
    var full = doc.querySelector('[data-full]');
    if (full) {
      full.hidden = typed;
      full.querySelector('[data-pay-full]').textContent = (kind === 'transfer' ? 'Chuyển đủ ' : 'Khách trả đủ ') + vnd(String(due));
    }
    var row = doc.querySelector('[data-change]');
    if (!typed || paid === due) { row.hidden = true; row.innerHTML = ''; return; }
    row.hidden = false;
    row.innerHTML = '<span>' + (paid > due ? 'Tiền thối' : 'Còn nợ') + '</span> <b>' + vnd(String(Math.abs(paid - due))) + '</b>';
  }

  // payBody: dữ liệu thanh toán chỉ gồm ô tiền đang thấy (đổi sang tab Chuyển khoản thì tiền mặt đã gõ bỏ).
  function payBody(form) {
    var body = new URLSearchParams(new FormData(form));
    [].forEach.call(form.querySelectorAll('[data-pay][hidden] input'), function (el) { body.delete(el.name); });
    return body;
  }

  // ---------- khung chọn hóa đơn để đổi trả (11.12) ----------

  var pickBox = root.querySelector('[data-pick-box]');
  var pickQ = pickBox.querySelector('[data-pick-q]');
  var pickSeq = 0;
  var pickTimer = 0;
  function openPick() {
    pickBox.hidden = false;
    pickQ.value = '';
    pickQ.focus();
    loadPick();
  }
  function closePick() {
    pickBox.hidden = true;
    pickSeq++;
  }
  function pickRange() {
    var on = pickBox.querySelector('[data-range].on');
    return on ? on.dataset.range : '7d';
  }
  function loadPick() {
    var seq = ++pickSeq;
    req('GET', '/sell/pick?q=' + encodeURIComponent(pickQ.value) + '&range=' + pickRange()).then(function (r) {
      return r.text().then(function (html) {
        if (seq !== pickSeq || pickBox.hidden) return;
        pickBox.querySelector('[data-pick-res]').innerHTML = html;
        movePick(0);
      });
    }).catch(function () { if (seq === pickSeq) toast('Không tìm được (mất mạng?)'); });
  }
  // movePick: d = 0 chọn dòng chọn được đầu tiên; ±1 lên xuống, bỏ qua đơn đã hủy.
  function movePick(d) {
    var rows = [].slice.call(pickBox.querySelectorAll('.pick-row:not([disabled])'));
    if (!rows.length) return;
    var i = rows.indexOf(pickBox.querySelector('.pick-row.on'));
    i = d === 0 || i < 0 ? 0 : (i + d + rows.length) % rows.length;
    rows.forEach(function (r, k) { r.classList.toggle('on', k === i); });
    if (rows[i].scrollIntoView) rows[i].scrollIntoView({ block: 'nearest' });
  }
  function choosePick(row) {
    if (!row || row.disabled) return;
    closePick();
    addTab({ t: 'return-new', id: row.dataset.order, code: row.dataset.code, name: '' });
  }
  root.querySelector('[data-pick]').addEventListener('click', function () { if (settle()) openPick(); });
  pickBox.addEventListener('click', function (e) {
    var t = e.target;
    if (t === pickBox || t.closest('[data-pick-x]')) { closePick(); return; }
    var rg = t.closest('[data-range]');
    if (rg) {
      [].forEach.call(pickBox.querySelectorAll('[data-range]'), function (b) { b.classList.toggle('on', b === rg); });
      loadPick();
      pickQ.focus();
      return;
    }
    choosePick(t.closest('.pick-row'));
  });
  pickQ.addEventListener('input', function () {
    clearTimeout(pickTimer);
    pickTimer = setTimeout(loadPick, 200);
  });
  pickBox.addEventListener('keydown', function (e) {
    if (e.key === 'ArrowDown') { e.preventDefault(); movePick(1); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); movePick(-1); }
    else if (e.key === 'Enter') { e.preventDefault(); choosePick(pickBox.querySelector('.pick-row.on')); }
    else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closePick(); }
  });

  // ---------- tab đổi trả mới (11.11) ----------

  // Mỗi lần đổi số: gửi cả biểu mẫu cho máy chủ tính lại (sales.PreviewReturn), vẽ lại mảnh. Kết quả của lần gõ
  // cũ về muộn thì bỏ (retSeq tăng ngay lúc gõ).
  var retSeq = 0;
  var retTimer = 0;
  function retForm() {
    var d = curDoc();
    return d && d.dataset.doc === 'return-new' ? d.querySelector('[data-return-form]') : null;
  }
  function retPreview(now) {
    var seq = ++retSeq;
    clearTimeout(retTimer);
    retTimer = setTimeout(function () {
      var form = retForm();
      if (!form || seq !== retSeq) return;
      var key = work.dataset.key;
      var a = document.activeElement;
      var same = a && a.name && form.contains(a) ? [].filter.call(form.elements, function (x) { return x.name === a.name; }) : [];
      var keep = same.length ? { name: a.name, i: same.indexOf(a), end: a.selectionEnd } : null;
      req('POST', form.dataset.preview, new URLSearchParams(new FormData(form))).then(function (r) {
        return r.text().then(function (html) {
          if (seq !== retSeq || work.dataset.key !== key) return;
          if (r.status === 422) { show(html); return; } // đơn đã hủy trong lúc mở tab: hiện lời báo, hết nút Lưu
          if (!r.ok) { toast('Không tính được tiền (mã lỗi ' + r.status + ')'); return; }
          var find = form.querySelector('[data-find]');
          var findText = find ? find.value : ''; // ô tìm không thuộc phần tính tiền: giữ chữ đang gõ
          show(html);
          var f3 = work.querySelector('[data-return-form] [data-find]');
          if (f3 && findText) { f3.value = findText; search(findText); }
          var f2 = retForm();
          var el = keep && f2 && [].filter.call(f2.elements, function (x) { return x.name === keep.name; })[keep.i];
          if (el && !el.disabled) {
            el.focus();
            if (keep.end != null && el.setSelectionRange) try { el.setSelectionRange(keep.end, keep.end); } catch (e) { /* ô chọn */ }
          }
        });
      }).catch(function () { if (seq === retSeq) toast('Không tính được tiền (mất mạng?)'); });
    }, now ? 0 : 300);
  }
  // retStep: nút − / + của số trả (0 … còn trả được) và số lượng hàng mới (không xuống 0).
  function retStep(btn) {
    var row = btn.closest('[data-ret-line], [data-new-line]');
    var input = row.querySelector('input[name=qty], input[name=new_qty]');
    var v = parseFloat(input.value.replace(/\./g, '').replace(',', '.')) || 0;
    v += +btn.dataset.retStep;
    if (input.name === 'qty') {
      var max = parseFloat((input.dataset.max || '0').replace(/\./g, '').replace(',', '.'));
      if (v > max) { toast('Chỉ còn trả được ' + input.dataset.max); v = max; }
      if (v < 0) v = 0;
    } else if (v <= 0) {
      toast('Muốn bỏ dòng thì bấm thùng rác');
      return;
    }
    input.value = v ? qtyText(v) : '';
    retPreview(true);
  }
  function addRetNew(code) {
    var form = retForm();
    var box = form && form.querySelector('.new-lines');
    if (!box) return;
    var row = document.createElement('div');
    row.className = 'ln';
    row.setAttribute('data-new-line', '');
    [['new_code', code], ['new_unit', ''], ['new_qty', '1'], ['new_price', '']].forEach(function (p) {
      var i = document.createElement('input');
      i.type = 'hidden';
      i.name = p[0];
      i.value = p[1];
      row.appendChild(i);
    });
    box.appendChild(row);
    retPreview(true);
  }
  // saveReturn lưu phiếu: được thì tab thành tab phiếu đổi trả đã lưu; lỗi nhập: mảnh giữ ô đã gõ, kèm lời báo.
  function saveReturn(form) {
    var key = work.dataset.key;
    var btn = form.querySelector('[data-ret-save]');
    if (btn.disabled) return;
    btn.disabled = true;
    retSeq++;
    req('POST', form.getAttribute('action'), new URLSearchParams(new FormData(form))).then(function (r) {
      return r.text().then(function (html) {
        if (work.dataset.key !== key) return;
        if (r.ok || r.status === 422) {
          show(html);
          if (r.ok) { toast('Đã lưu phiếu đổi trả ' + (curDoc() ? curDoc().dataset.code : '')); }
          return;
        }
        btn.disabled = false;
        toast('Chưa lưu được (mã lỗi ' + r.status + ')');
      });
    }).catch(function () {
      btn.disabled = false;
      toast('Chưa lưu được (mất mạng?), thử lại');
    });
  }
  work.addEventListener('input', function (e) {
    var f = retForm();
    if (!f || !f.contains(e.target) || e.target.matches('[data-find]')) return;
    retPreview(); // cả lý do: đơn quá hạn phải có lý do mới tính, lưu được
  });
  work.addEventListener('change', function (e) {
    var f = retForm();
    if (f && f.contains(e.target) && e.target.tagName === 'SELECT') retPreview(true);
  });
  work.addEventListener('keydown', function (e) {
    var f = retForm();
    if (e.key !== 'Enter' || !f || !f.contains(e.target) || e.target.matches('[data-find]') || e.target.tagName === 'BUTTON') return;
    e.preventDefault(); // Enter trong ô số: tính lại, không lưu phiếu (lưu bằng nút)
    retPreview(true);
  });

  // ---------- hóa đơn chỉ xem: Thu nợ, Hủy đơn (11.10) ----------

  // saleAct mở khung nhỏ (debt, cancel) dưới nút; '' đóng cả hai.
  function saleAct(kind) {
    var doc = curDoc();
    if (!doc) return;
    [].forEach.call(doc.querySelectorAll('[data-sale-form]'), function (f) { f.hidden = f.dataset.saleForm !== kind; });
    var f = kind && doc.querySelector('[data-sale-form="' + kind + '"]');
    var first = f && f.querySelector('input:not([type=hidden])');
    if (first) { first.focus(); first.select(); }
  }

  // saleSubmit gửi khung Thu nợ / Hủy đơn; máy chủ trả mảnh hóa đơn mới (lỗi: 422 kèm lời báo).
  function saleSubmit(form) {
    var key = work.dataset.key;
    var btn = form.querySelector('[type=submit]');
    btn.disabled = true;
    var kind = form.dataset.saleForm;
    var body = new URLSearchParams(new FormData(form));
    req('POST', form.getAttribute('action'), body).then(function (r) {
      return r.text().then(function (html) {
        if (work.dataset.key === key && r.ok) { show(html); return; }
        if (work.dataset.key === key && r.status === 422) {
          // Lỗi nhập: khung vẫn mở, giữ số đã gõ để sửa.
          show(html);
          var f = curDoc().querySelector('[data-sale-form="' + kind + '"]');
          if (f) {
            body.forEach(function (v, k) { var el = f.elements[k]; if (el && el.type !== 'hidden') el.value = v; });
            saleAct(kind);
          }
          return;
        }
        btn.disabled = false;
        if (!r.ok) toast('Chưa làm được (mã lỗi ' + r.status + ')');
      });
    }).catch(function () {
      btn.disabled = false;
      toast('Chưa làm được (mất mạng?), thử lại');
    });
  }

  function payFull() {
    var doc = curDoc();
    var transfer = (payKinds[work.dataset.key] || 'cash') === 'transfer';
    doc.querySelector(transfer ? 'input[name=transfer]' : 'input[name=cash]').value = doc.dataset.due;
    applyPay();
  }

  work.addEventListener('input', function (e) {
    if (e.target.closest && e.target.closest('[data-pay]')) applyPay();
  });
  work.addEventListener('change', function (e) {
    if (e.target.name !== 'bank_account' || !e.target.closest('[data-pay-acct]')) return;
    payAccts[work.dataset.key] = e.target.value;
    applyPay();
  });

  function addCharge() {
    var row = curDoc().querySelector('[data-new-charge]');
    if (!row) return;
    row.hidden = false;
    row.querySelector('input[name=charge_amount]').focus();
  }

  function deleteDraft() {
    var tab = cur();
    if (!tab || tab.t !== 'draft' || !confirm('Xóa hẳn Nháp ' + tab.id + '?')) return;
    req('POST', '/drafts/' + tab.id + '/delete', new URLSearchParams()).then(function (r) {
      if (!r.ok && r.status !== 303) { toast('Không xóa được nháp'); return; }
      drop(state.on);
      refreshWaiting();
    }).catch(function () { toast('Không xóa được nháp (mất mạng?)'); });
  }

  // step: nút − / + của số lượng (11.17): không xuống 0.
  function step(btn) {
    var form = btn.closest('form');
    var input = form.querySelector('input[name=qty]');
    var v = parseFloat(input.value.replace(/\./g, '').replace(',', '.')) || 0;
    if (btn.hasAttribute('data-minus')) {
      if (v - 1 <= 0) { toast('Muốn bỏ dòng thì bấm thùng rác'); return; }
      v -= 1;
    } else {
      v += 1;
    }
    input.value = qtyText(v);
    send(form, 'nofocus');
  }

  // qtyText viết số lượng như máy chủ: tối đa 3 chữ số lẻ, dấu phẩy, nghìn ngăn bằng dấu chấm (1.234,5).
  function qtyText(n) {
    var p = String(Math.round(n * 1000) / 1000).split('.');
    return vnd(p[0]) + (p[1] ? ',' + p[1] : '');
  }

  // ---------- phím tắt (11.30) ----------

  function typing(el) {
    return el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);
  }

  // settle: trước khi chuyển tab, tạo nháp, thanh toán: lưu khung giá, ghi chú đang mở, đóng khung chi tiết.
  // Khung quy cách đang mở hoặc khung giá gõ sai: báo, trả false (không làm tiếp).
  function settle() {
    if (qc) { toast('Đang mở khung quy cách: bấm Xong hoặc Hủy trước'); return false; }
    if (!closePrice(true)) return false;
    var note = work.querySelector('[data-note-in]');
    if (note) closeNote(note, true);
    closeDetail();
    return true;
  }

  document.addEventListener('keydown', function (e) {
    if (e.key === '?' && !typing(e.target)) { e.preventDefault(); keysBox.hidden = false; return; }
    var shortcut = (e.altKey && /^[1-9]$/.test(e.key)) || /^F(2|3|4|6|7|8|9|10)$/.test(e.key);
    if (shortcut && !settle()) { e.preventDefault(); return; }
    if (e.altKey && /^[1-9]$/.test(e.key)) { e.preventDefault(); open(+e.key - 1); return; }
    switch (e.key) {
      case 'F2': e.preventDefault(); newDraft(); return;
      case 'F4': {
        e.preventDefault();
        var cq = cur() && cur().t === 'draft' && work.querySelector('.doc:not([hidden]) [data-cpick=customer] [data-cpick-q]:not([disabled])');
        if (cq) cq.focus();
        return;
      }
      case 'F10': {
        e.preventDefault();
        if (cur() && cur().t === 'draft') shipUnfold(true);
        return;
      }
      case 'F3': e.preventDefault(); focusSearch(); return;
      case 'F6': e.preventDefault(); root.querySelector('[data-open-doc] input').focus(); return;
      case 'F7': e.preventDefault(); openPick(); return;
      case 'F8': {
        e.preventDefault();
        var pd = work.querySelector('.doc:not([hidden]) [data-print-draft]');
        if (pd) window.open(pd.getAttribute('href'), '_blank');
        return;
      }
      case 'F9': {
        e.preventDefault();
        // 003 tiêu chí 3.9: bỏ luật 11.32; F9 luôn mở khung xem trước.
        pay();
        return;
      }
      case 'Escape':
        if (!keysBox.hidden) { keysBox.hidden = true; return; }
        if (browse.open) { closeBrowse(); focusSearch(); return; }
        waitingPop.hidden = true;
        root.querySelector('[data-print-pop]').hidden = true;
        return;
    }
    if (e.key === 'Enter' && e.target.closest && e.target.closest('[data-pay-form]') && e.target.name) {
      e.preventDefault();
      pay();
    }
  });

  // ---------- khách, thầu, khung xem trước (specs/003-khach-hang câu chuyện 2, 3) ----------

  // Ô Khách, ô Thầu: gõ → danh sách chọn (máy chủ tìm); ↑↓ Enter lấy; Esc đóng; dòng cuối "+ Khách mới".
  var cpickTimer = null, cpickSeq = 0;
  function cpickOf(el) { return el && el.closest && el.closest('[data-cpick]'); }
  function cpickHits(box) { return box.querySelector('[data-cpick-hits]'); }
  // cpickLoad tải danh sách cho chữ q; then(fn) chạy khi danh sách đó đã hiện (bỏ kết quả của chữ cũ).
  function cpickLoad(box, q, then) {
    var seq = ++cpickSeq;
    var drop = cpickHits(box);
    if (!q) { drop.hidden = true; drop.innerHTML = ''; drop.dataset.q = ''; return; }
    var url = '/customers/search?q=' + encodeURIComponent(q) + (box.dataset.cpick === 'contractor' ? '&thau=1' : '');
    req('GET', url).then(function (r) {
      return r.text().then(function (html) {
        if (r.status === 401) { toLogin(r); return; }
        if (seq !== cpickSeq || !box.isConnected) return;
        drop.innerHTML = r.ok ? html : '';
        drop.dataset.q = q;
        var first = drop.querySelector('.o');
        if (first) first.classList.add('on');
        drop.hidden = !first;
        if (then) then();
      });
    }).catch(function () { if (seq === cpickSeq) toast('Chưa tìm được khách (mất mạng?)'); });
  }
  function cpickMove(box, d) {
    var os = [].slice.call(cpickHits(box).querySelectorAll('.o'));
    var i = os.indexOf(cpickHits(box).querySelector('.o.on'));
    if (!os.length) return;
    if (i >= 0) os[i].classList.remove('on');
    var n = os[Math.max(0, Math.min(os.length - 1, i + d))];
    n.classList.add('on');
    n.scrollIntoView({ block: 'nearest' });
  }
  // cpickChoose: lấy dòng o: khách có sẵn thì đặt cho nháp (qua hàng đợi lưu: mất mạng thì gửi lại sau);
  // "+ Khách mới" thì mở khung Khách mới.
  function cpickChoose(box, o) {
    if (!o) return;
    var drop = cpickHits(box);
    drop.hidden = true;
    if (o.hasAttribute('data-cpick-new')) { openCustForm(box, o.dataset.cpickNew); return; }
    setDraftCust(box.dataset.cpick, box.dataset.action, o.dataset.cpickId);
  }
  function setDraftCust(kind, action, id) {
    var tab = cur();
    if (!tab || tab.t !== 'draft') return;
    var body = new URLSearchParams();
    body.set(kind, id);
    enqueue({ key: tabKey(tab), action: action, body: body, after: 'nofocus' });
  }
  work.addEventListener('input', function (e) {
    var box = e.target.matches('[data-cpick-q]') && cpickOf(e.target);
    if (!box) return;
    clearTimeout(cpickTimer);
    var q = e.target.value.trim();
    cpickTimer = setTimeout(function () { cpickLoad(box, q); }, 150);
  });
  work.addEventListener('keydown', function (e) {
    var box = e.target.matches && e.target.matches('[data-cpick-q]') && cpickOf(e.target);
    if (!box) return;
    var drop = cpickHits(box);
    var q = e.target.value.trim();
    if (e.key === 'ArrowDown' && !drop.hidden) { e.preventDefault(); cpickMove(box, 1); }
    else if (e.key === 'ArrowUp' && !drop.hidden) { e.preventDefault(); cpickMove(box, -1); }
    else if (e.key === 'Escape' && !drop.hidden) { e.stopPropagation(); cpickSeq++; drop.hidden = true; }
    else if (e.key === 'Enter') {
      e.preventDefault();
      if (!q) return;
      if (!drop.hidden && drop.dataset.q === q) { cpickChoose(box, drop.querySelector('.o.on')); return; }
      // Danh sách chưa về, hoặc là của chữ cũ: tìm ngay chữ đang có, về thì lấy dòng đầu.
      clearTimeout(cpickTimer);
      cpickLoad(box, q, function () { cpickChoose(box, cpickHits(box).querySelector('.o.on')); });
    }
  });
  work.addEventListener('mousedown', function (e) {
    if (e.target.closest && e.target.closest('[data-cpick-hits] .o')) e.preventDefault(); // giữ con trỏ ở ô
  });
  work.addEventListener('click', function (e) {
    var o = e.target.closest && e.target.closest('[data-cpick-hits] .o');
    if (o) { cpickChoose(cpickOf(o), o); return; }
    [].forEach.call(work.querySelectorAll('[data-cpick-hits]:not([hidden])'), function (d) {
      if (!cpickOf(d).contains(e.target)) d.hidden = true;
    });
  });

  // Khung nổi (Khách mới, hóa đơn xem trước): một khung một lúc, đè lên màn hình.
  var sheet = null; // { el, key, kind: 'cust' | 'preview', box }
  function closeSheet(focusPay) {
    if (!sheet) return;
    var s0 = sheet;
    sheet = null;
    s0.el.remove();
    if (focusPay) {
      // 3.5: về ô tiền đang hiện (Tiền mặt, hoặc Chuyển khoản ở tab Chuyển khoản).
      var ins = [].filter.call(work.querySelectorAll('.doc:not([hidden]) [data-pay-form] input[name=cash], .doc:not([hidden]) [data-pay-form] input[name=transfer]'), function (el) { return !el.closest('[data-pay][hidden]'); });
      if (ins[0]) ins[0].focus();
    } else if (s0.box && s0.box.isConnected) {
      var q = s0.box.querySelector('[data-cpick-q]');
      if (q) q.focus();
    }
  }
  var enterHeld = false;
  document.addEventListener('keydown', function (e) { if (e.key === 'Enter') enterHeld = true; }, true);
  document.addEventListener('keyup', function (e) {
    if (e.key !== 'Enter') return;
    enterHeld = false;
    if (sheet) sheet.hold = false;
  }, true);
  function openSheet(html, key, kind, box) {
    if (sheet) sheet.el.remove();
    var el = document.createElement('div');
    el.className = 'modal-bg';
    el.setAttribute('data-sheet', '');
    el.innerHTML = html;
    document.body.appendChild(el);
    // hold: khung mở khi Enter chưa nhả (Enter ở ô Khách mở khung): Enter đó, hay Enter lặp khi giữ phím, không lưu.
    sheet = { el: el, key: key, kind: kind || 'preview', box: box, hold: enterHeld };
    var f = el.querySelector('[data-cust-form] [name=name]');
    if (f) { f.focus(); f.setSelectionRange(f.value.length, f.value.length); }
    else { var c = el.querySelector('[data-complete]') || el.querySelector('[data-close]'); if (c) c.focus(); }
  }
  function openCustForm(box, text) {
    var key = cur() && tabKey(cur());
    var url = '/customers/new?ten=' + encodeURIComponent(text) + (box.dataset.cpick === 'contractor' ? '&thau=1' : '');
    req('GET', url).then(function (r) {
      return r.text().then(function (html) {
        if (r.status === 401) { toLogin(r); return; }
        if (!r.ok) { toast('Chưa mở được khung khách mới (mã lỗi ' + r.status + ')'); return; }
        if (cur() && tabKey(cur()) === key) openSheet(html, key, 'cust', box);
      });
    }).catch(function () { toast('Chưa mở được khung khách mới (mất mạng?)'); });
  }
  var sheetBusy = false;
  function saveCustForm(form) {
    if (sheetBusy || !sheet) return;
    sheetBusy = true;
    var s0 = sheet;
    req('POST', form.getAttribute('action'), new URLSearchParams(new FormData(form))).then(function (r) {
      return r.text().then(function (html) {
        sheetBusy = false;
        if (r.status === 401) { toLogin(r); return; }
        if (sheet !== s0) return;
        if (r.status === 422) { openSheet(html, s0.key, 'cust', s0.box); return; }
        if (!r.ok) { toast('Chưa lưu được khách (mã lỗi ' + r.status + ')'); return; }
        var tmp = document.createElement('div');
        tmp.innerHTML = html;
        var made = tmp.querySelector('[data-created]');
        closeSheet(false);
        if (made && s0.box && cur() && tabKey(cur()) === s0.key) setDraftCust(s0.box.dataset.cpick, s0.box.dataset.action, made.dataset.created);
      });
    }).catch(function () { sheetBusy = false; toast('Chưa lưu được khách (mất mạng?), thử lại'); });
  }
  // complete: Hoàn thành ở khung xem trước (3.4): lưu hóa đơn với revision của khung. Nháp vừa đổi (409): vẽ lại
  // khung theo số mới. Kết quả về khi đã sang tab khác: tab nháp thành tab hóa đơn tại chỗ, không đè tab đang xem.
  function complete() {
    if (!sheet || sheet.kind !== 'preview' || sheetBusy) return;
    var form = sheet.el.querySelector('[data-preview]');
    if (!form || !form.querySelector('[data-complete]')) return;
    var key = sheet.key;
    sheetBusy = true;
    closeSheet(false);
    req('POST', form.getAttribute('action'), new URLSearchParams(new FormData(form))).then(function (r) {
      return r.text().then(function (html) {
        sheetBusy = false;
        if (r.status === 401) { toLogin(r); return; }
        if (r.status === 410) { gone(key, html); return; }
        var here = cur() && tabKey(cur()) === key && work.dataset.key === key;
        if (r.status === 409) {
          if (here) openSheet(html, key); else toast('Nháp vừa đổi, xem lại: chưa thanh toán');
          return;
        }
        if (!r.ok && r.status !== 422) { toast('Chưa thanh toán được (mã lỗi ' + r.status + ')'); return; }
        if (here) {
          show(html);
        } else {
          var i = indexOfKey(key);
          var tmp = document.createElement('div');
          tmp.innerHTML = html;
          var doc = tmp.querySelector('.doc');
          if (i >= 0 && doc) { retype(state.tabs[i], doc); renderTabs(); }
          if (r.ok) toast((doc && doc.dataset.doc === 'booking' ? 'Đã lưu đơn đặt ' : 'Đã thanh toán ') + (doc ? doc.dataset.code : ''));
        }
        autoPrint(r, html);
        refreshWaiting();
      });
    }).catch(function () {
      sheetBusy = false;
      toast('Chưa thanh toán được (mất mạng?), thử lại');
    });
  }
  document.addEventListener('submit', function (e) {
    if (!sheet || !sheet.el.contains(e.target)) return;
    e.preventDefault();
    if (e.target.matches('[data-cust-form]')) { if (!sheet.hold) saveCustForm(e.target); }
    else if (e.target.matches('[data-preview]')) complete();
  });
  document.addEventListener('click', function (e) {
    if (!sheet) return;
    // 011 tiêu chí 1.4: số đã là của khách khác: "Chọn <mã>" lấy khách đó cho nháp thay vì tạo mới.
    var dp = e.target.closest && e.target.closest('[data-sheet] [data-dup-pick]');
    if (dp) {
      var s0 = sheet;
      closeSheet(false);
      if (s0.box && cur() && tabKey(cur()) === s0.key) setDraftCust(s0.box.dataset.cpick, s0.box.dataset.action, dp.dataset.dupPick);
      return;
    }
    if (e.target === sheet.el || (e.target.closest && e.target.closest('[data-sheet] [data-close]'))) closeSheet(sheet.kind === 'preview');
  });
  // Phím khi khung mở: Esc hủy; ở khung xem trước Enter, F9 là Hoàn thành; phím tắt khác không chạy.
  document.addEventListener('keydown', function (e) {
    if (!sheet) return;
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeSheet(sheet.kind === 'preview'); return; }
    if (sheet.kind === 'preview' && (e.key === 'Enter' || e.key === 'F9')) { e.preventDefault(); e.stopPropagation(); complete(); return; }
    if (/^F\d+$/.test(e.key) || (e.altKey && /^[1-9]$/.test(e.key))) { e.preventDefault(); e.stopPropagation(); }
  }, true);

  // ---------- khởi động ----------

  function start() {
    var ready = function () { root.dataset.ready = '1'; };
    // /sell?mo=draft-12: mở nháp 12 (bấm dòng nháp ở trang Đơn hàng, tiêu chí 9.10); địa chỉ về /sell.
    // /sell?mo=return-5: mở tab đổi trả cho đơn 5 (nút Đổi trả trong khung chi tiết, tiêu chí 9.14).
    var mo = /^(draft|return)-(\d+)$/.exec(new URLSearchParams(location.search).get('mo') || '');
    if (location.search) history.replaceState(null, '', '/sell');
    if (mo) {
      var t = mo[1] === 'draft' ? { t: 'draft', id: mo[2], name: '' } : { t: 'return-new', id: mo[2], code: '', name: '' };
      addTab(t, true).then(function () { store(); ready(); });
      return;
    }
    if (!state.tabs.length) { newDraft().then(ready); return; }
    if (state.on >= state.tabs.length) state.on = 0;
    open(state.on, true).then(ready);
  }
  start();
})();
