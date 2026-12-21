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
  var KIND = { draft: 'Nháp', sale: 'Hóa đơn', 'return': 'Đổi trả', 'return-new': 'Đổi trả' };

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
      html = '<b>Nháp ' + esc(tab.id) + ' (đang lập)</b> → <span class="muted">Hóa đơn khi thanh toán · Đơn đặt <span class="later">sau</span></span>';
      if (unsaved(tabKey(tab))) html += ' <span class="save-err">Chưa lưu được (mất mạng?): giữ nguyên, sẽ lưu lại</span>';
      else if (savedAt[tabKey(tab)]) html += ' <span class="save-ok">✓ Nháp tự lưu lúc ' + esc(savedAt[tabKey(tab)]) + '</span>';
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
      case 'return': return '/sell/returns/' + tab.id;
      default: return '/sell/return?order=' + tab.id;
    }
  }

  // show đặt mảnh html (đã tải) vào vùng làm việc cho tab đang mở; mảnh nói loại thật (nháp đã thanh toán
  // trả hóa đơn: tab đổi loại tại chỗ, 11.8).
  function show(html) {
    work.innerHTML = html;
    var doc = curDoc();
    var tab = cur();
    if (doc && tab) retype(tab, doc);
    work.dataset.key = tab ? tabKey(tab) : '';
    renderTabs();
    renderSteps();
    attachBrowse();
  }

  // retype cho tab theo mảnh máy chủ trả (nháp đã thanh toán thành hóa đơn).
  function retype(tab, doc) {
    var kind = doc.dataset.doc;
    if (kind !== tab.t) {
      tab.t = kind;
      tab.id = doc.dataset.id;
    }
    tab.name = kind === 'draft' ? '' : kind === 'return-new' ? 'cho ' + doc.dataset.code : doc.dataset.code;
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

  // open mở tab i: tải mảnh mới từ máy chủ. Chứng từ không còn (410) hoặc không có (404): bỏ tab, báo.
  // Tải hỏng (mạng, máy chủ): quay về tab đang hiện nếu còn, không thì báo trong vùng làm việc. Bấm nhanh
  // nhiều tab thì chỉ lần bấm cuối được hiện (openSeq).
  var openSeq = 0;
  function open(i, focusFind) {
    if (i < 0 || i >= state.tabs.length) return Promise.resolve();
    var seq = ++openSeq;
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
    return req('GET', fragURL(tab)).then(function (r) {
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
        if (r.status === 410) { gone(job.key, html); pump(); return; }
        var later = queue.some(function (j) { return j.key === job.key; });
        if (!later && cur() && tabKey(cur()) === job.key && work.dataset.key === job.key) {
          var keep = job.after === 'nofocus' ? null : focusPath();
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
  });

  // ---------- thanh toán (11.8) ----------

  // pay thanh toán nháp đang mở. Ô sửa nháp đang gõ dở (chưa rời ô) thì gửi trước; còn lần lưu của nháp đang
  // đi hoặc chờ thì đợi xong, để hóa đơn đúng số vừa gõ. Lưu không được thì không thanh toán. Trong lúc đợi
  // mà sang tab khác thì thôi. Kết quả về khi đã sang tab khác: tab nháp thành tab hóa đơn tại chỗ, không
  // đè tab đang xem.
  function pay() {
    var key = cur() && tabKey(cur());
    if (!key || cur().t !== 'draft') return;
    var a = document.activeElement;
    if (a && a.form && a.form.matches('[data-order-form], [data-line-form]') && a.value !== a.defaultValue) {
      a.defaultValue = a.value;
      send(a.form);
    }
    var cash = work.querySelector('[data-pay-form]');
    var body = cash && new URLSearchParams(new FormData(cash));
    var attempt = function () {
      if (!cur() || tabKey(cur()) !== key) { toast('Chưa thanh toán: đã sang tab khác'); return; }
      if (unsaved(key)) { toast('Nháp chưa lưu được (mất mạng?): chưa thanh toán'); return; }
      if (pending(key)) { setTimeout(attempt, 100); return; }
      var form = work.querySelector('[data-pay-form]');
      var btn = form && form.querySelector('[data-pay-btn]');
      if (!btn || btn.disabled) return;
      // Tiền khách đưa lấy từ lúc bấm (mảnh có thể đã thay khi lưu xong).
      [].forEach.call(form.querySelectorAll('input[name=cash], input[name=transfer]'), function (el) {
        if (body && body.get(el.name) && !el.value) el.value = body.get(el.name);
      });
      var send2 = new URLSearchParams(new FormData(form));
      btn.disabled = true;
      req('POST', form.getAttribute('action'), send2).then(function (r) {
        return r.text().then(function (html) {
          if (r.status === 410) { gone(key, html); return; }
          if (cur() && tabKey(cur()) === key && work.dataset.key === key) {
            show(html);
          } else {
            var i = indexOfKey(key);
            var tmp = document.createElement('div');
            tmp.innerHTML = html;
            var doc = tmp.querySelector('.doc');
            if (i >= 0 && doc) { retype(state.tabs[i], doc); renderTabs(); }
            if (r.ok) toast('Đã thanh toán ' + (doc ? doc.dataset.code : ''));
          }
          refreshWaiting();
        });
      }).catch(function () {
        var b2 = work.querySelector('[data-pay-btn]');
        if (b2 && work.dataset.key === key) b2.disabled = false;
        toast('Chưa thanh toán được (mất mạng?), thử lại');
      });
    };
    attempt();
  }

  work.addEventListener('submit', function (e) {
    var form = e.target;
    if (form.matches('[data-pay-form]')) { e.preventDefault(); pay(); return; }
    if (form.matches('[data-browse-form]')) { e.preventDefault(); reloadBrowse(); return; }
    if (form.matches('[data-order-form], [data-line-form], .ln-unit')) { e.preventDefault(); send(form); return; }
    if (form.matches('.ln form[action$="/delete"]')) { e.preventDefault(); send(form, 'nofocus'); }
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
    var q = work.querySelector('[data-find]');
    findSeq++;
    clearTimeout(findTimer);
    hitsQ = '';
    hits = [];
    renderHits(false);
    if (q) { q.value = ''; q.focus(); }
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
  });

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
    if (t.closest('[data-print-menu]')) { var pp = root.querySelector('[data-print-pop]'); pp.hidden = !pp.hidden; return; }
    var or = t.closest('[data-open-return]');
    if (or) { addTab({ t: 'return', id: or.dataset.openReturn, name: '' }); return; }
    var os = t.closest('[data-open-sale]');
    if (os) { addTab({ t: 'sale', id: os.dataset.openSale, name: '' }); return; }
    var rt = t.closest('[data-return]');
    if (rt) { addTab({ t: 'return-new', id: rt.dataset['return'], code: curDoc().dataset.code, name: '' }); return; }
    var hit = t.closest('[data-hit]');
    if (hit) { pickHit(hit.dataset.hit); return; }
    if (t.closest('[data-browse]')) { openBrowse(); return; }
    if (t.closest('[data-browse-done]')) { closeBrowse(); focusSearch(); return; }
    var pg = t.closest('[data-browse-box] [data-page]');
    if (pg) { reloadBrowse(pg.dataset.page); return; }
    var cell = t.closest('[data-browse-box] [data-add]');
    if (cell) { addLine(cell.dataset.add); return; }
    if (t.closest('[data-pay-full]')) { payFull(); return; }
    var ptab = t.closest('[data-paytab]');
    if (ptab) { payTab(ptab.dataset.paytab); return; }
    if (t.closest('[data-add-charge]')) { addCharge(); return; }
    if (t.closest('[data-delete-draft]')) { deleteDraft(); return; }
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

  function payTab(kind) {
    var doc = curDoc();
    [].forEach.call(doc.querySelectorAll('[data-paytab]'), function (b) { b.classList.toggle('on', b.dataset.paytab === kind); });
    doc.querySelector('[data-pay="cash"]').hidden = kind === 'transfer';
    doc.querySelector('[data-pay="transfer"]').hidden = kind === 'cash';
  }

  function payFull() {
    var doc = curDoc();
    var due = doc.dataset.due;
    var transfer = !doc.querySelector('[data-pay="transfer"]').hidden && doc.querySelector('[data-pay="cash"]').hidden;
    doc.querySelector(transfer ? 'input[name=transfer]' : 'input[name=cash]').value = due;
  }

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
      if (v - 1 < 1) { toast('Muốn bỏ dòng thì bấm thùng rác'); return; }
      v -= 1;
    } else {
      v += 1;
    }
    input.value = String(Math.round(v * 1000) / 1000).replace('.', ',');
    send(form, 'nofocus');
  }

  // ---------- phím tắt (11.30) ----------

  function typing(el) {
    return el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);
  }

  document.addEventListener('keydown', function (e) {
    if (e.altKey && /^[1-9]$/.test(e.key)) { e.preventDefault(); open(+e.key - 1); return; }
    switch (e.key) {
      case 'F2': e.preventDefault(); newDraft(); return;
      case 'F3': e.preventDefault(); focusSearch(); return;
      case 'F6': e.preventDefault(); root.querySelector('[data-open-doc] input').focus(); return;
      case 'F9': e.preventDefault(); pay(); return;
      case 'Escape':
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

  // ---------- khởi động ----------

  function start() {
    var ready = function () { root.dataset.ready = '1'; };
    if (!state.tabs.length) { newDraft().then(ready); return; }
    if (state.on >= state.tabs.length) state.on = 0;
    open(state.on, true).then(ready);
  }
  start();
})();
