(function () {
  "use strict";
  var body = document.body;
  var deck = document.getElementById("deck");
  var slides = Array.prototype.slice.call(document.querySelectorAll(".slide"));
  var total = slides.length;
  var bar = document.getElementById("bar");
  var counter = document.getElementById("counter");
  var overview = document.getElementById("overview");
  var presenter = document.getElementById("presenter");
  var params = new URLSearchParams(location.search);
  var reduced = window.matchMedia && matchMedia("(prefers-reduced-motion: reduce)").matches;
  var cur = -1;
  var chan = null;
  try { chan = new BroadcastChannel("deck:" + body.dataset.slug); } catch (e) {}

  if (params.has("print")) {
    body.classList.add("print");
    return;
  }

  function fromHash() {
    var h = decodeURIComponent(location.hash.slice(1));
    if (!h) return 0;
    if (/^\d+$/.test(h)) return Math.min(Math.max(parseInt(h, 10) - 1, 0), total - 1);
    for (var i = 0; i < total; i++) if (slides[i].id === h) return i;
    return 0;
  }

  function fmt(v, dec) {
    var s = Math.abs(v).toFixed(dec).split(".");
    s[0] = s[0].replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    return (v < 0 ? "-" : "") + s.join(".");
  }

  function countUp(slide) {
    var els = slide.querySelectorAll(".count [data-to]");
    Array.prototype.forEach.call(els, function (el, k) {
      var to = parseFloat(el.dataset.to), dec = parseInt(el.dataset.dec || "0", 10);
      var pre = "", suf = "";
      if (reduced || isNaN(to)) { el.textContent = pre + fmt(to, dec) + suf; return; }
      var start = null, dur = 1500, delay = 350 + k * 120;
      el.textContent = pre + fmt(0, dec) + suf;
      function tick(t) {
        if (!slide.classList.contains("on")) { el.textContent = pre + fmt(to, dec) + suf; return; }
        if (start === null) start = t + delay;
        var p = Math.min(Math.max((t - start) / dur, 0), 1);
        var e = 1 - Math.pow(1 - p, 4);
        el.textContent = pre + fmt(to * e, dec) + suf;
        if (p < 1) requestAnimationFrame(tick);
      }
      requestAnimationFrame(tick);
    });
  }

  // fit: on a wide screen a slide never scrolls; its content shrinks to fit.
  var narrow = window.matchMedia("(max-width: 820px), (max-aspect-ratio: 1/1)");
  function fit(slide) {
    var inner = slide.querySelector(".inner");
    if (!inner) return;
    inner.style.zoom = "";
    if (narrow.matches) return;
    var z = 1;
    for (var k = 0; k < 6 && inner.scrollHeight > inner.clientHeight + 2 && z > 0.6; k++) {
      z = Math.max(0.6, z * Math.min(0.97, inner.clientHeight / inner.scrollHeight));
      inner.style.zoom = String(z);
    }
  }
  var fitTimer = 0;
  window.addEventListener("resize", function () {
    clearTimeout(fitTimer);
    fitTimer = setTimeout(function () { if (cur >= 0) fit(slides[cur]); }, 120);
  });

  function go(i, from) {
    i = Math.min(Math.max(i, 0), total - 1);
    if (i === cur) return;
    var prev = cur;
    cur = i;
    slides.forEach(function (s, k) {
      s.classList.toggle("on", k === i);
      s.classList.toggle("past", k < i);
      s.setAttribute("aria-hidden", k === i ? "false" : "true");
      if (k === i) s.removeAttribute("inert"); else s.setAttribute("inert", "");
    });
    var s = slides[i];
    var inner = s.querySelector(".inner");
    if (inner) inner.scrollTop = 0;
    fit(s);
    deck.classList.toggle("on-brand", s.classList.contains("bg-brand"));
    bar.style.width = ((i + 1) / total * 100) + "%";
    counter.textContent = (i + 1) + " / " + total;
    var hash = "#" + (i + 1);
    if (location.hash !== hash) history.replaceState(null, "", hash);
    countUp(s);
    updatePresenter();
    Array.prototype.forEach.call(overview.querySelectorAll("[data-go]"), function (b) {
      b.setAttribute("aria-current", String(parseInt(b.dataset.go, 10) === i + 1));
    });
    if (chan && from !== "remote" && prev !== -1) chan.postMessage({ slide: i });
  }
  function next() { go(cur + 1); }
  function prev() { go(cur - 1); }

  // presenter view
  var startAt = Date.now();
  function pad(n) { return (n < 10 ? "0" : "") + n; }
  // Links in notes: https://… and pages of this site, such as /app/students
  // (two parts or more, so "/month" stays text). Each opens in a new tab and
  // has a button that copies its full address.
  var linkRe = /(^|[\s(])(https?:\/\/[^\s<>"]+|\/[A-Za-z][\w.~-]*\/[^\s<>"]+)/g;
  function showNotes(box, text) {
    box.textContent = "";
    var at = 0, m;
    linkRe.lastIndex = 0;
    while ((m = linkRe.exec(text))) {
      var link = m[2].replace(/[.,;:!?)\]]+$/, ""), start = m.index + m[1].length, url;
      try { url = new URL(link, location.origin).href; } catch (e) { continue; }
      box.appendChild(document.createTextNode(text.slice(at, start)));
      box.appendChild(noteLink(link, url));
      at = start + link.length;
    }
    box.appendChild(document.createTextNode(text.slice(at)));
  }
  function noteLink(label, url) {
    var row = document.createElement("span"), a = document.createElement("a"), b = document.createElement("button");
    row.className = "pr-link";
    a.href = url; a.target = "_blank"; a.rel = "noopener"; a.textContent = label; a.title = "Open " + url;
    b.type = "button"; b.textContent = "Copy link"; b.setAttribute("aria-live", "polite");
    var timer = 0;
    b.addEventListener("click", function () {
      copyText(url, function (ok) {
        b.textContent = ok ? "Copied" : "Could not copy";
        b.classList.toggle("done", ok);
        clearTimeout(timer);
        timer = setTimeout(function () { b.textContent = "Copy link"; b.classList.remove("done"); }, 2000);
      });
    });
    row.appendChild(a);
    row.appendChild(b);
    return row;
  }
  function copyText(text, done) {
    // The clipboard API is only there on https and localhost.
    function old() {
      var t = document.createElement("textarea"), had = document.activeElement, ok = false;
      t.value = text;
      t.style.cssText = "position:fixed;top:0;opacity:0";
      body.appendChild(t);
      t.select();
      try { ok = document.execCommand("copy"); } catch (e) {}
      body.removeChild(t);
      if (had && had.focus) had.focus();
      done(ok);
    }
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(function () { done(true); }, old);
    else old();
  }
  function updatePresenter() {
    if (!body.classList.contains("presenting")) return;
    var n = slides[cur].querySelector(".notes");
    showNotes(document.getElementById("pr-notes"), n ? n.textContent : "No notes for this slide.");
    var nx = slides[cur + 1];
    document.getElementById("pr-next").textContent = nx ? (cur + 2) + ". " + nx.dataset.title : "End of the presentation";
  }
  function tickClock() {
    var s = Math.floor((Date.now() - startAt) / 1000);
    document.getElementById("pr-timer").textContent = pad(Math.floor(s / 60)) + ":" + pad(s % 60);
    var d = new Date();
    document.getElementById("pr-clock").textContent = pad(d.getHours()) + ":" + pad(d.getMinutes());
  }
  if (params.has("presenter")) {
    body.classList.add("presenting");
    presenter.hidden = false;
    setInterval(tickClock, 1000);
    tickClock();
    document.getElementById("pr-reset").addEventListener("click", function () { startAt = Date.now(); tickClock(); });
  }
  function openPresenter() {
    var u = new URL(location.href);
    u.searchParams.set("presenter", "1");
    u.hash = String(cur + 1);
    window.open(u.toString(), "presenter-" + body.dataset.slug, "width=1200,height=760");
  }
  if (chan) chan.onmessage = function (e) { if (e.data && typeof e.data.slide === "number") go(e.data.slide, "remote"); };

  // overview
  function toggleOverview(show) {
    var open = typeof show === "boolean" ? show : overview.hidden;
    overview.hidden = !open;
    if (open) {
      var b = overview.querySelector('[aria-current="true"]') || overview.querySelector("button[data-go]");
      if (b) b.focus();
    }
  }
  overview.addEventListener("click", function (e) {
    var b = e.target.closest("[data-go]");
    if (b) { go(parseInt(b.dataset.go, 10) - 1); toggleOverview(false); }
  });
  document.getElementById("ov-close").addEventListener("click", function () { toggleOverview(false); });

  function fullscreen() {
    if (document.fullscreenElement) document.exitFullscreen();
    else if (document.documentElement.requestFullscreen) document.documentElement.requestFullscreen().catch(function () {});
  }

  document.getElementById("next").addEventListener("click", next);
  document.getElementById("prev").addEventListener("click", prev);
  document.getElementById("grid").addEventListener("click", function () { toggleOverview(); });
  document.getElementById("present").addEventListener("click", openPresenter);
  document.getElementById("full").addEventListener("click", fullscreen);

  document.addEventListener("keydown", function (e) {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    var t = e.target;
    if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return;
    if (!overview.hidden) {
      if (e.key === "Escape" || e.key === "o" || e.key === "O") { e.preventDefault(); toggleOverview(false); }
      return;
    }
    switch (e.key) {
      case "ArrowRight": case "ArrowDown": case "PageDown": case " ": case "Enter":
        if (e.key === "Enter" && t && t.closest && t.closest("a,button")) return;
        e.preventDefault(); next(); break;
      case "ArrowLeft": case "ArrowUp": case "PageUp": case "Backspace":
        e.preventDefault(); prev(); break;
      case "Home": e.preventDefault(); go(0); break;
      case "End": e.preventDefault(); go(total - 1); break;
      case "o": case "O": e.preventDefault(); toggleOverview(); break;
      case "p": case "P": e.preventDefault(); openPresenter(); break;
      case "f": case "F": e.preventDefault(); fullscreen(); break;
    }
  });

  // click on the empty part of a slide moves on (not on links, buttons or text being selected)
  document.getElementById("stage").addEventListener("click", function (e) {
    if (e.target.closest("a,button,img,.card,.side,.stat,.quote")) return;
    if (window.getSelection && String(window.getSelection())) return;
    if (matchMedia("(max-width: 820px)").matches) return;
    if (e.clientX < window.innerWidth * 0.25) prev(); else next();
  });

  // swipe
  var sx = 0, sy = 0, st = 0;
  document.addEventListener("touchstart", function (e) {
    var p = e.changedTouches[0]; sx = p.clientX; sy = p.clientY; st = Date.now();
  }, { passive: true });
  document.addEventListener("touchend", function (e) {
    var p = e.changedTouches[0], dx = p.clientX - sx, dy = p.clientY - sy;
    if (Date.now() - st > 800 || Math.abs(dx) < 50 || Math.abs(dx) < Math.abs(dy) * 1.3) return;
    if (dx < 0) next(); else prev();
  }, { passive: true });

  // wheel (desktop trackpads) with a cooldown; slides that scroll keep their own scroll
  var wheelLock = 0;
  document.addEventListener("wheel", function (e) {
    if (!overview.hidden || Date.now() < wheelLock || Math.abs(e.deltaY) < 30) return;
    var inner = slides[cur].querySelector(".inner");
    if (inner && inner.scrollHeight > inner.clientHeight + 4) {
      var atEnd = inner.scrollTop + inner.clientHeight >= inner.scrollHeight - 2;
      var atTop = inner.scrollTop <= 0;
      if ((e.deltaY > 0 && !atEnd) || (e.deltaY < 0 && !atTop)) return;
    }
    wheelLock = Date.now() + 900;
    if (e.deltaY > 0) next(); else prev();
  }, { passive: true });

  window.addEventListener("hashchange", function () { go(fromHash()); });
  window.addEventListener("beforeprint", function () {
    Array.prototype.forEach.call(document.querySelectorAll(".count [data-to]"), function (el) {
      el.textContent = fmt(parseFloat(el.dataset.to), parseInt(el.dataset.dec || "0", 10));
    });
  });

  go(fromHash());
})();
