/**
 * GoFilament Runtime
 * Minimal Alpine-compatible reactive state & HTMX integration engine.
 */
(function() {
  window.Filament = {
    // Theme Switcher
    theme: {
      get: function() {
        return localStorage.getItem('filament_theme') || (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
      },
      set: function(theme) {
        localStorage.setItem('filament_theme', theme);
        if (theme === 'dark') {
          document.documentElement.classList.add('dark');
        } else {
          document.documentElement.classList.remove('dark');
        }
        if (Filament.chartTheme) Filament.chartTheme(true);
      },
      toggle: function() {
        this.set(this.get() === 'dark' ? 'light' : 'dark');
      },
      init: function() {
        this.set(this.get());
      }
    },

    // Sidebar: a drawer on phones and tablets. On a desktop the menu button
    // goes round the panel's modes (full, icons only, hidden; see
    // Panel.SidebarCollapseModes) and this device remembers the choice.
    sidebar: {
      isDrawer: function() { return window.innerWidth <= 1024; },
      modes: function() {
        const el = document.getElementById('filament-sidebar');
        return ((el && el.getAttribute('data-modes')) || 'expanded icons hidden').split(' ');
      },
      mode: function() { return document.documentElement.getAttribute('data-sidebar') || 'expanded'; },
      init: function() {
        const el = document.getElementById('filament-sidebar');
        let saved = '';
        try { saved = localStorage.getItem('filament_sidebar') || ''; } catch (e) {}
        const modes = this.modes();
        this.apply(modes.indexOf(saved) >= 0 ? saved : (el && el.getAttribute('data-default')) || 'expanded');
      },
      apply: function(mode) { document.documentElement.setAttribute('data-sidebar', mode); },
      toggle: function() {
        if (!this.isDrawer()) {
          const modes = this.modes();
          const next = modes[(modes.indexOf(this.mode()) + 1) % modes.length];
          this.apply(next);
          try { localStorage.setItem('filament_sidebar', next); } catch (e) {}
          return;
        }
        const sidebar = document.getElementById('filament-sidebar');
        if (!sidebar) return;
        if (sidebar.classList.contains('open')) {
          this.close();
        } else {
          this.open();
        }
      },
      open: function() {
        const sidebar = document.getElementById('filament-sidebar');
        const backdrop = document.getElementById('filament-sidebar-backdrop');
        if (sidebar) sidebar.classList.add('open');
        if (backdrop) backdrop.classList.add('open');
        document.body.classList.add('sidebar-mobile-open');
      },
      close: function() {
        const sidebar = document.getElementById('filament-sidebar');
        const backdrop = document.getElementById('filament-sidebar-backdrop');
        if (sidebar) sidebar.classList.remove('open');
        if (backdrop) backdrop.classList.remove('open');
        document.body.classList.remove('sidebar-mobile-open');
      }
    },

    // Notification System
    notify: function(options) {
      const container = document.getElementById('filament-notifications') || this.createNotificationContainer();
      const toast = document.createElement('div');
      toast.className = 'toast animate-slide-in';
      
      const type = options.type || 'info';
      const color = type === 'success' ? '#10b981' : type === 'danger' ? '#ef4444' : type === 'warning' ? '#f59e0b' : '#3b82f6';
      
      toast.innerHTML = `
        <div style="width: 0.5rem; height: 100%; border-radius: 9999px; background-color: ${color};"></div>
        <div style="flex: 1;">
          <div style="font-weight: 600; font-size: 0.875rem;">${options.title || 'Notification'}</div>
          ${options.body ? `<div style="font-size: 0.75rem; color: #64748b; margin-top: 0.25rem;">${options.body}</div>` : ''}
        </div>
        <button onclick="this.parentElement.remove()" style="background: none; border: none; cursor: pointer; color: #94a3b8;">&times;</button>
      `;

      container.appendChild(toast);
      setTimeout(() => {
        toast.style.opacity = '0';
        toast.style.transform = 'translateY(10px)';
        setTimeout(() => toast.remove(), 250);
      }, options.duration || 4000);
    },

    createNotificationContainer: function() {
      const container = document.createElement('div');
      container.id = 'filament-notifications';
      container.className = 'notifications-container';
      document.body.appendChild(container);
      return container;
    },

    // Modal Manager
    openModal: function(modalId) {
      const modal = document.getElementById(modalId);
      if (modal) {
        modal.style.display = 'flex';
      }
    },

    closeModal: function(modalId) {
      const modal = document.getElementById(modalId);
      if (modal) {
        modal.style.display = 'none';
      }
    },

    // Inline Cell Editing
    updateCell: function(url, recordId, column, value, element) {
      if (element) {
        element.style.opacity = '0.6';
      }
      const row = element && element.closest ? element.closest('tr[data-version]') : null;
      const payload = { record_id: recordId, column: column, value: value };
      if (row) payload._version = row.dataset.version;
      fetch(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'application/json'
        },
        body: JSON.stringify(payload)
      })
      .then(r => {
        if (r.status === 409) {
          return r.json().catch(() => ({})).then(body => {
            const err = new Error('conflict');
            err.conflict = true;
            err.body = body;
            throw err;
          });
        }
        if (!r.ok) throw new Error('Save failed');
        return r.json().catch(() => ({ success: true }));
      })
      .then(data => {
        if (row && data && data.version) row.dataset.version = data.version;
        if (element) {
          element.style.opacity = '1';
          element.classList.add('cell-saved');
          setTimeout(() => element.classList.remove('cell-saved'), 1000);
        }
        this.notify({ type: 'success', title: 'Saved', body: 'Field value updated', duration: 2500 });
      })
      .catch(err => {
        if (element) {
          element.style.opacity = '1';
          element.style.borderColor = '#ef4444';
          setTimeout(() => element.style.borderColor = '', 2000);
        }
        if (err.conflict) {
          this.notify({ type: 'warning', title: 'Not saved', body: 'This record was changed by someone else. Reload the page to see their changes.', duration: 8000 });
          return;
        }
        this.notify({ type: 'danger', title: 'Error', body: 'Failed to update field', duration: 4000 });
        console.error('Cell update failed:', err);
      });
    },

    // Row Reordering
    reorderRows: function(url, tableElement) {
      if (!tableElement) return;
      const rows = tableElement.querySelectorAll('tbody tr[data-id]');
      const order = Array.from(rows).map(r => r.getAttribute('data-id'));
      
      fetch(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'application/json'
        },
        body: JSON.stringify({ order: order, offset: parseInt(tableElement.dataset.reorderOffset || '0', 10) })
      })
      .then(r => {
        if (!r.ok) throw new Error('Reorder failed');
        return r.json().catch(() => ({ success: true }));
      })
      .then(() => {
        this.notify({ type: 'success', title: 'Reordered', body: 'New row order saved', duration: 2500 });
      })
      .catch(err => {
        this.notify({ type: 'danger', title: 'Error', body: 'Failed to save row order', duration: 4000 });
        console.error('Row reorder failed:', err);
      });
    },

    // Live Field Debounce Update for Forms
    liveUpdate: function(formId, fieldName, triggerUrl) {
      const form = document.getElementById(formId);
      if (!form) return;
      const formData = new FormData(form);
      formData.set('_live_field', fieldName);

      fetch(triggerUrl || form.action, {
        method: 'POST',
        headers: {
          'X-Filament-Live': 'true',
          'Accept': 'text/html'
        },
        body: formData
      })
      .then(r => r.text())
      .then(html => {
        // Targeted swap of the form or fields
        const parser = new DOMParser();
        const doc = parser.parseFromString(html, 'text/html');
        const newForm = doc.getElementById(formId);
        if (newForm) {
          form.replaceWith(newForm);
        }
      })
      .catch(err => console.error('Filament live update error:', err));
    },

    // Notification Drawer Management
    openNotificationDrawer: function() {
      const d = document.getElementById('filament-notifications-drawer');
      if (d) d.style.display = 'flex';
    },

    closeNotificationDrawer: function() {
      const d = document.getElementById('filament-notifications-drawer');
      if (d) d.style.display = 'none';
    },

    markNotificationRead: function(url, id) {
      fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id: id })
      }).then(() => {
        const item = document.getElementById('notif-item-' + id);
        if (item) item.classList.remove('unread');
        this.decrementBadge();
      }).catch(err => console.error('mark notification read error:', err));
    },

    markAllNotificationsRead: function(url) {
      fetch(url, { method: 'POST' }).then(() => {
        document.querySelectorAll('.notification-item.unread').forEach(el => el.classList.remove('unread'));
        const badge = document.getElementById('notif-unread-badge');
        if (badge) badge.style.display = 'none';
        const count = document.getElementById('drawer-unread-count');
        if (count) count.textContent = '0 unread';
      }).catch(err => console.error('mark all read error:', err));
    },

    clearAllNotifications: function(url) {
      fetch(url, { method: 'POST' }).then(() => {
        const list = document.getElementById('notifications-drawer-list');
        if (list) list.innerHTML = '<div style="text-align: center; color: var(--gray-400); padding: 2rem;">No notifications.</div>';
        const badge = document.getElementById('notif-unread-badge');
        if (badge) badge.style.display = 'none';
        const count = document.getElementById('drawer-unread-count');
        if (count) count.textContent = '0 unread';
      }).catch(err => console.error('clear notifications error:', err));
    },

    initSSE: function(streamUrl) {
      if (!window.EventSource || !streamUrl) return;
      // Boosted navigation re-runs the page's inline script; keep one stream.
      if (this._sse && this._sseUrl === streamUrl && this._sse.readyState !== 2) return;
      if (this._sse) { try { this._sse.close(); } catch (e) {} }
      try {
        const es = new EventSource(streamUrl);
        this._sse = es;
        this._sseUrl = streamUrl;
        es.addEventListener('notification', (e) => {
          try {
            const data = JSON.parse(e.data);
            this.notify(data);
            this.incrementBadge();
            this.appendDrawerItem(data);
          } catch(err) {
            console.error('SSE notification parse error:', err);
          }
        });
      } catch(err) {
        console.error('SSE initialization failed:', err);
      }
    },

    incrementBadge: function() {
      const badge = document.getElementById('notif-unread-badge');
      if (badge) {
        let count = parseInt(badge.textContent || '0', 10) + 1;
        badge.textContent = count;
        badge.style.display = 'inline-flex';
      }
      const count = document.getElementById('drawer-unread-count');
      if (count) {
        let n = parseInt(count.textContent || '0', 10) + 1;
        count.textContent = n + ' unread';
      }
    },

    decrementBadge: function() {
      const badge = document.getElementById('notif-unread-badge');
      if (badge) {
        let count = parseInt(badge.textContent || '1', 10) - 1;
        if (count <= 0) {
          badge.style.display = 'none';
        } else {
          badge.textContent = count;
        }
      }
      const count = document.getElementById('drawer-unread-count');
      if (count) {
        let n = Math.max(0, parseInt(count.textContent || '1', 10) - 1);
        count.textContent = n + ' unread';
      }
    },

    appendDrawerItem: function(data) {
      const list = document.getElementById('notifications-drawer-list');
      if (!list) return;
      const emptyState = list.querySelector('.empty-notif-msg');
      if (emptyState) emptyState.remove();

      const item = document.createElement('div');
      item.id = 'notif-item-' + data.id;
      item.className = 'notification-item unread';
      item.innerHTML = `
        <div style="font-weight: 600; font-size: 0.875rem;">${data.title || 'Notification'}</div>
        ${data.body ? `<div style="font-size: 0.8125rem; color: #64748b; margin-top: 0.25rem;">${data.body}</div>` : ''}
        <div style="font-size: 0.75rem; color: #94a3b8; margin-top: 0.5rem;">Just now</div>
      `;
      list.prepend(item);
    },

    // Spotlight Command Palette
    spotlight: {
      activeIndex: -1,
      debounceTimer: null,
      open: function() {
        const modal = document.getElementById('filament-spotlight-modal');
        if (!modal) return;
        modal.style.display = 'flex';
        const input = document.getElementById('filament-spotlight-input');
        if (input) {
          input.value = '';
          input.focus();
        }
        this.activeIndex = -1;
        this.fetch('');
      },
      close: function() {
        const modal = document.getElementById('filament-spotlight-modal');
        if (modal) modal.style.display = 'none';
      },
      fetch: function(query) {
        clearTimeout(this.debounceTimer);
        const container = document.getElementById('filament-spotlight-results');
        if (!container) return;
        const panelPath = container.getAttribute('data-panel-path') || '';
        this.debounceTimer = setTimeout(() => {
          fetch(panelPath + '/global-search?query=' + encodeURIComponent(query))
            .then(r => r.text())
            .then(html => {
              container.innerHTML = html;
              Filament.spotlight.activeIndex = -1;
              Filament.spotlight.highlight();
            });
        }, 150);
      },
      navigate: function(dir) {
        const items = document.querySelectorAll('.spotlight-result-item');
        if (!items || items.length === 0) return;
        this.activeIndex += dir;
        if (this.activeIndex < 0) this.activeIndex = items.length - 1;
        if (this.activeIndex >= items.length) this.activeIndex = 0;
        this.highlight();
      },
      highlight: function() {
        const items = document.querySelectorAll('.spotlight-result-item');
        items.forEach((el, idx) => {
          if (idx === this.activeIndex) {
            el.classList.add('active');
            el.scrollIntoView({ block: 'nearest' });
          } else {
            el.classList.remove('active');
          }
        });
      },
      select: function() {
        const items = document.querySelectorAll('.spotlight-result-item');
        if (this.activeIndex >= 0 && this.activeIndex < items.length) {
          const href = items[this.activeIndex].getAttribute('href');
          if (href) window.location.href = href;
        } else if (items.length > 0) {
          const href = items[0].getAttribute('href');
          if (href) window.location.href = href;
        }
      }
    }
  };

  // Global Keyboard Shortcuts (Cmd+K / Ctrl+K and ESC)
  window.addEventListener('keydown', function(e) {
    if ((e.metaKey || e.ctrlKey) && e.key && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      const modal = document.getElementById('filament-spotlight-modal');
      if (modal && modal.style.display !== 'none' && modal.style.display !== '') {
        Filament.spotlight.close();
      } else {
        Filament.spotlight.open();
      }
    }
    if (e.key === 'Escape') {
      Filament.spotlight.close();
      if (Filament.sidebar) Filament.sidebar.close();
    }
  });

  window.addEventListener('resize', function() {
    if (window.innerWidth > 1024 && Filament.sidebar) {
      Filament.sidebar.close();
    }
  });

  // Conditional form components (forms.VisibleWhen): show a wrapper while
  // the named field holds one of its values; hidden inputs are disabled so
  // they are neither required nor submitted.
  Filament.conditions = {
    valueOf: function(form, name) {
      var els = form.querySelectorAll('[name="' + name + '"], [name="' + name + '[]"]');
      var out = [];
      els.forEach(function(el) {
        if (el.disabled) return;
        if (el.type === 'checkbox' || el.type === 'radio') {
          if (el.type === 'checkbox' && els.length === 1) { out.push(el.checked ? 'true' : 'false'); return; }
          if (el.checked) out.push(el.value);
        } else if (el.tagName === 'SELECT' && el.multiple) {
          Array.prototype.forEach.call(el.selectedOptions, function(o) { out.push(o.value); });
        } else {
          out.push(el.value);
        }
      });
      return out;
    },
    apply: function(root) {
      (root || document).querySelectorAll('form').forEach(function(form) {
        form.querySelectorAll('[data-visible-when]').forEach(function(box) {
          var want = (box.getAttribute('data-visible-values') || '').split('\x1f');
          var have = Filament.conditions.valueOf(form, box.getAttribute('data-visible-when'));
          var show = have.some(function(v) { return want.indexOf(v) >= 0; });
          box.style.display = show ? '' : 'none';
          box.querySelectorAll('input, select, textarea').forEach(function(el) {
            if (!show) {
              if (!el.disabled) { el.disabled = true; el.setAttribute('data-cond-disabled', '1'); }
            } else if (el.getAttribute('data-cond-disabled')) {
              el.disabled = false; el.removeAttribute('data-cond-disabled');
            }
          });
        });
      });
    }
  };
  document.addEventListener('change', function() { Filament.conditions.apply(); });
  document.addEventListener('input', function(e) {
    if (e.target && e.target.form && e.target.form.querySelector('[data-visible-when]')) Filament.conditions.apply();
  });
  document.addEventListener('DOMContentLoaded', function() { Filament.conditions.apply(); });

  // Reports kit (pkg/reports): one tooltip for every chart mark, the
  // chart/table switch, rows and columns that are links, filters that submit
  // on change.
  (function() {
    var tipEl = null;
    function showTip(el, x, y) {
      var raw = el.getAttribute('data-tip');
      if (!raw) return;
      var data;
      try { data = JSON.parse(raw); } catch (e) { return; }
      if (!tipEl) { tipEl = document.createElement('div'); tipEl.className = 'rp-tip'; document.body.appendChild(tipEl); }
      tipEl.textContent = '';
      var title = document.createElement('div');
      title.className = 'rp-tip-title';
      title.textContent = data.t || '';
      tipEl.appendChild(title);
      (data.r || []).forEach(function(r) {
        var row = document.createElement('div'); row.className = 'rp-tip-row';
        var key = document.createElement('i'); key.className = 'rp-tip-key'; key.style.setProperty('--c', r.c);
        var name = document.createElement('span'); name.textContent = r.n;
        var val = document.createElement('b'); val.textContent = r.v;
        row.appendChild(key); row.appendChild(name); row.appendChild(val);
        tipEl.appendChild(row);
      });
      tipEl.style.display = 'block';
      var w = tipEl.offsetWidth, h = tipEl.offsetHeight;
      var left = x + 14, top = y + 14;
      if (left + w > window.innerWidth - 8) left = x - w - 14;
      if (top + h > window.innerHeight - 8) top = y - h - 14;
      tipEl.style.left = Math.max(8, left) + 'px';
      tipEl.style.top = Math.max(8, top) + 'px';
    }
    function hideTip() { if (tipEl) tipEl.style.display = 'none'; }
    document.addEventListener('pointermove', function(e) {
      var el = e.target.closest ? e.target.closest('.rp-hit') : null;
      if (el) showTip(el, e.clientX, e.clientY); else hideTip();
    });
    document.addEventListener('focusin', function(e) {
      var el = e.target.closest ? e.target.closest('.rp-hit') : null;
      if (!el) { hideTip(); return; }
      var r = el.getBoundingClientRect();
      showTip(el, r.left + r.width / 2, r.top + r.height / 2);
    });
    document.addEventListener('scroll', hideTip, true);
    function go(el, e) {
      var href = el.getAttribute('data-href');
      if (!href) return;
      if (e.target.closest('a, button, input, select, .rp-pop-trigger, .rp-pop')) return;
      window.location.href = href;
    }
    document.addEventListener('click', function(e) {
      if (!e.target.closest) return;
      var t = e.target.closest('[data-rp-toggle]');
      if (t) {
        var fig = t.closest('.rp-chart');
        if (fig) {
          var on = fig.classList.toggle('rp-show-table');
          t.setAttribute('aria-pressed', on ? 'true' : 'false');
          t.textContent = on ? 'Chart' : 'Table';
        }
        return;
      }
      var el = e.target.closest('[data-href]');
      if (el) go(el, e);
    });
    document.addEventListener('keydown', function(e) {
      if (e.key !== 'Enter' || !e.target.matches || !e.target.matches('[data-href]')) return;
      window.location.href = e.target.getAttribute('data-href');
    });
    document.addEventListener('change', function(e) {
      if (e.target.matches && e.target.matches('[data-rp-submit]') && e.target.form) e.target.form.submit();
    });
  })();

  // Reports kit popovers (reports.Info, Popover, PopoverURL): one panel open
  // at a time. An ⓘ opens on click; a trigger also opens when the mouse
  // rests on it. Panels are position: fixed next to their trigger, so a
  // scrolling table doesn't clip them. A data-rp-pop-src panel is fetched
  // the first time it opens and kept.
  (function() {
    var open = null, openTimer = 0, closeTimer = 0;
    function panelOf(t) { return document.getElementById(t.getAttribute('data-rp-pop')); }
    function place(t, p) {
      // The page's own width and height: innerWidth counts the scrollbar.
      var r = t.getBoundingClientRect(), m = 8;
      var vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight;
      p.style.left = '0px'; p.style.top = '0px'; p.style.maxWidth = '';
      // A table too wide for the panel widens it to the table's natural
      // width, up to the page, rather than scrolling sideways or squeezing
      // its first column a word to a line.
      if (p.scrollWidth > p.clientWidth) {
        var need = 0;
        p.querySelectorAll('table').forEach(function(tb) {
          tb.style.width = 'max-content'; need = Math.max(need, tb.offsetWidth); tb.style.width = '';
        });
        var cs = getComputedStyle(p), pad = parseFloat(cs.paddingLeft) + parseFloat(cs.paddingRight);
        p.style.maxWidth = Math.min(Math.max(need + pad, p.scrollWidth) + (p.offsetWidth - p.clientWidth) + 1, vw - 2 * m) + 'px';
      }
      var w = p.offsetWidth, h = p.offsetHeight;
      var left = Math.min(Math.max(m, r.left), vw - w - m);
      var top = r.bottom + 6;
      if (top + h > vh - m && r.top - h - 6 >= m) top = r.top - h - 6;
      p.style.left = Math.max(m, left) + 'px';
      p.style.top = Math.max(m, top) + 'px';
    }
    function fail(t, p, body) {
      body.textContent = '';
      var msg = document.createElement('p'); msg.className = 'rp-pop-error'; msg.textContent = "Couldn't load this. ";
      var again = document.createElement('button'); again.type = 'button'; again.className = 'rp-pop-retry'; again.textContent = 'Try again';
      again.addEventListener('click', function(e) { e.stopPropagation(); t.removeAttribute('data-rp-pop-loaded'); load(t, p); });
      msg.appendChild(again); body.appendChild(msg);
      place(t, p);
    }
    function load(t, p) {
      var src = t.getAttribute('data-rp-pop-src');
      if (!src || t.hasAttribute('data-rp-pop-loaded')) return;
      t.setAttribute('data-rp-pop-loaded', '');
      var body = p.querySelector('.rp-pop-body');
      body.textContent = 'Loading…';
      var url;
      try { url = new URL(src, window.location.href); } catch (e) { fail(t, p, body); return; }
      if (url.origin !== window.location.origin) { fail(t, p, body); return; }
      fetch(url.href, { credentials: 'same-origin', headers: { 'X-Requested-With': 'XMLHttpRequest' } }).then(function(res) {
        var type = res.headers.get('Content-Type') || '';
        if (!res.ok || res.redirected || type.indexOf('text/html') !== 0) throw new Error('bad answer');
        return res.text();
      }).then(function(html) {
        body.innerHTML = html;
        if (open === t) place(t, p);
      }).catch(function() { fail(t, p, body); });
    }
    function show(t) {
      clearTimeout(closeTimer);
      if (open === t) return;
      hide();
      var p = panelOf(t);
      if (!p) return;
      open = t;
      p.hidden = false;
      t.setAttribute('aria-expanded', 'true');
      load(t, p);
      place(t, p);
    }
    function hide(focusBack) {
      clearTimeout(openTimer); clearTimeout(closeTimer);
      if (!open) return;
      var t = open, p = panelOf(t);
      open = null;
      if (p) p.hidden = true;
      t.setAttribute('aria-expanded', 'false');
      if (focusBack) t.focus();
    }
    function triggerOf(e) { return e.target.closest ? e.target.closest('[data-rp-pop]') : null; }
    function inPanel(e) { return e.target.closest ? e.target.closest('.rp-pop') : null; }
    document.addEventListener('pointerover', function(e) {
      if (e.pointerType !== 'mouse') return;
      var t = triggerOf(e);
      if (t && t.classList.contains('rp-pop-trigger')) {
        clearTimeout(closeTimer); clearTimeout(openTimer);
        if (open !== t) openTimer = setTimeout(function() { show(t); }, 250);
      } else if (open && (inPanel(e) === panelOf(open))) {
        clearTimeout(closeTimer);
      }
    });
    document.addEventListener('pointerout', function(e) {
      if (e.pointerType !== 'mouse') return;
      var t = triggerOf(e), p = inPanel(e);
      if (t && t.classList.contains('rp-pop-trigger')) clearTimeout(openTimer);
      if (open && open.classList.contains('rp-pop-trigger') && (t === open || p === panelOf(open))) {
        closeTimer = setTimeout(function() { hide(); }, 200);
      }
    });
    var lastPointer = 'mouse';
    document.addEventListener('pointerdown', function(e) { lastPointer = e.pointerType || 'mouse'; }, true);
    document.addEventListener('click', function(e) {
      if (!e.target.closest) return;
      if (inPanel(e)) return;
      var t = triggerOf(e);
      if (!t) { hide(); return; }
      var link = e.target.closest('a');
      if (link && t.contains(link) && lastPointer === 'mouse') return; // a mouse click follows the link
      e.preventDefault();
      e.stopPropagation();
      if (open === t) hide(); else show(t);
    }, true);
    document.addEventListener('keydown', function(e) {
      if (e.key === 'Escape' && open) { hide(true); return; }
      var t = e.target.matches && e.target.matches('.rp-pop-trigger[tabindex]') ? e.target : null;
      if (t && (e.key === 'Enter' || e.key === ' ')) {
        e.preventDefault();
        if (open === t) hide(); else show(t);
      }
    });
    window.addEventListener('resize', function() { hide(); });
    document.addEventListener('scroll', function(e) {
      if (open && !(e.target.closest && e.target.closest('.rp-pop'))) hide();
    }, true);
  })();

  // Boosted navigation: after the first page load, same-panel links and
  // forms are fetched in the background and only the page is swapped
  // (sidebar, content, title, notifications), like Turbo or htmx boost.
  // Anything unusual falls back to a normal page load. Turn it off with
  // Panel.DisableBoost(); opt single links or forms out with data-no-boost.
  Filament.boost = { enabled: false };
  function startBoost() {
    var meta = document.querySelector('meta[name="filament-boost"]');
    if (!meta || !window.fetch || !window.DOMParser || !window.history || !history.pushState) return;
    var base = (meta.getAttribute('content') || '/').replace(/\/+$/, '');
    var NEVER = /\/(login|logout|register|assets|api|email|two-factor|password|oauth|mcp)(\/|$)/;
    var bar = null, barTimer = null, inflight = null, seq = 0;

    function inPanel(url) {
      if (url.origin !== location.origin) return false;
      var path = url.pathname;
      if (base && path !== base && path.indexOf(base + '/') !== 0) return false;
      var rest = path.slice(base.length);
      if (NEVER.test(rest || '/')) return false;
      if (url.searchParams.has('export') || url.searchParams.has('download') || url.searchParams.has('print')) return false;
      return true;
    }
    function optedOut(el) { return !!(el.closest && el.closest('[data-no-boost]')); }
    // The help chat's guide (GoLaravel's guide.js) picks a walk up only on a
    // page load, so while a walk runs (its state is in sessionStorage under
    // "gl-guide:" + the guide endpoint) pages load in full.
    function walking() {
      var chat = document.getElementById('gl-support');
      var ep = chat && (chat.getAttribute('data-guide-endpoint') || '').replace(/\/+$/, '');
      if (!ep) return false;
      try { return !!sessionStorage.getItem('gl-guide:' + ep); } catch (err) { return false; }
    }

    function progress(on) {
      if (on) {
        if (!bar) {
          bar = document.createElement('div');
          bar.id = 'filament-boost-bar';
          bar.setAttribute('style', 'position:fixed;top:0;left:0;height:3px;width:0;z-index:99999;background:var(--primary-500,#3b82f6);transition:width .4s ease,opacity .3s;pointer-events:none');
          document.documentElement.appendChild(bar);
        }
        clearTimeout(barTimer);
        bar.style.opacity = '1';
        bar.style.width = '0';
        // only show for slow loads, so quick navigations do not flicker
        barTimer = setTimeout(function() { bar.style.width = '70%'; }, 120);
      } else if (bar) {
        clearTimeout(barTimer);
        bar.style.width = '100%';
        barTimer = setTimeout(function() { bar.style.opacity = '0'; bar.style.width = '0'; }, 200);
      }
    }

    function hard(url, post) {
      progress(false);
      // a POST was already sent (or never arrived): never re-send it blindly
      if (post) { Filament.notify({ type: 'danger', title: 'Request failed', body: 'Check your connection and try again.' }); return; }
      location.assign(url);
    }
    function saveScroll() {
      try { history.replaceState(Object.assign({}, history.state, { fbScroll: [window.scrollX, window.scrollY] }), ''); } catch (err) {}
    }

    var JS_TYPES = ['', 'text/javascript', 'application/javascript'];
    // A script the swap found, kept as a record and made inert in the page.
    function takeScript(sc) {
      var rec = { type: (sc.getAttribute('type') || '').toLowerCase(), src: sc.getAttribute('src'), text: sc.textContent,
        attrs: Array.prototype.map.call(sc.attributes, function(a) { return [a.name, a.value]; }) };
      sc.setAttribute('type', 'text/x-filament-inert');
      return rec;
    }
    function runScript(old) {
      if (JS_TYPES.indexOf(old.type) < 0) return;
      var src = old.src;
      if (src) {
        var abs = new URL(src, location.href).href;
        var have = Array.prototype.some.call(document.scripts, function(sc) { return sc.src === abs; });
        if (have) return;
        var el = document.createElement('script');
        old.attrs.forEach(function(a) { el.setAttribute(a[0], a[1]); });
        document.head.appendChild(el);
        return;
      }
      // Indirect eval runs in the global scope: var and function become
      // globals as in a classic script, while let/const stay local so a
      // re-run does not fail with "already declared".
      try {
        (0, eval)(old.text);
      } catch (err) {
        if (err instanceof EvalError) {
          var el2 = document.createElement('script');
          el2.textContent = old.text;
          document.head.appendChild(el2).remove();
        } else {
          console.error('Filament boost: page script failed', err);
        }
      }
    }

    function swap(doc) {
      var curShell = document.querySelector('.filament-shell');
      var newShell = doc.querySelector('.filament-shell');
      if (!curShell || !newShell) return false;
      var side = document.getElementById('filament-sidebar');
      var sideTop = side ? side.scrollTop : 0;

      document.title = doc.title;
      // head: add what the new page needs and the current one lacks
      var seen = {};
      Array.prototype.forEach.call(document.head.children, function(n) { seen[n.outerHTML] = true; });
      var late = [];
      Array.prototype.forEach.call(doc.head.children, function(n) {
        if (seen[n.outerHTML] || n.tagName === 'TITLE') return;
        if (n.tagName === 'SCRIPT') { late.push(takeScript(n)); return; }
        if (n.tagName === 'META' || n.tagName === 'LINK' && /icon|canonical/.test(n.getAttribute('rel') || '')) {
          var key = n.getAttribute('name') || n.getAttribute('property') || n.getAttribute('rel');
          var cur = key && document.head.querySelector('[name="' + key + '"],[property="' + key + '"],link[rel="' + key + '"]');
          if (cur) { cur.replaceWith(document.importNode(n, true)); return; }
        }
        document.head.appendChild(document.importNode(n, true));
      });
      document.documentElement.lang = doc.documentElement.lang || document.documentElement.lang;
      document.documentElement.dir = doc.documentElement.dir || document.documentElement.dir;
      document.body.className = doc.body.className;

      // body: everything except notifications created at runtime and the
      // help chat, whose widget.js binds its element once (kept, the chat
      // stays open and connected across pages)
      var keep = document.getElementById('filament-notifications');
      var chat = document.getElementById('gl-support');
      Array.prototype.slice.call(document.body.children).forEach(function(n) {
        if (n !== keep && n !== chat && n.id !== 'filament-boost-bar') n.remove();
      });
      var scripts = [];
      Array.prototype.slice.call(doc.body.childNodes).forEach(function(n) {
        if (n.nodeType === 1 && n.id === 'filament-notifications' && keep) return;
        if (n.nodeType === 1 && n.id === 'gl-support' && chat) return;
        var imp = document.importNode(n, true);
        if (imp.querySelectorAll) Array.prototype.forEach.call(imp.querySelectorAll('script'), function(sc) { scripts.push(takeScript(sc)); });
        if (imp.tagName === 'SCRIPT') scripts.push(takeScript(imp));
        document.body.insertBefore(imp, keep || null);
      });
      var side2 = document.getElementById('filament-sidebar');
      if (side2) side2.scrollTop = sideTop;
      late.concat(scripts).forEach(function(sc) { runScript(sc); });
      Filament.sidebar.close();
      if (Filament.conditions) Filament.conditions.apply();
      return true;
    }

    function scrollTo(url) {
      if (url.hash) {
        var t = document.getElementById(decodeURIComponent(url.hash.slice(1)));
        if (t) { t.scrollIntoView(); return; }
      }
      window.scrollTo(0, 0);
    }

    // visit(url, opts): opts.method, opts.body, opts.contentType, opts.push, opts.scroll
    function visit(url, opts) {
      opts = opts || {};
      var post = opts.method && opts.method !== 'GET';
      var my = ++seq;
      if (inflight) inflight.abort();
      inflight = window.AbortController ? new AbortController() : null;
      progress(true);
      var headers = { 'X-Filament-Boost': '1', 'Accept': 'text/html,application/xhtml+xml' };
      if (opts.contentType) headers['Content-Type'] = opts.contentType;
      return fetch(url.href, {
        method: opts.method || 'GET', body: opts.body, headers: headers,
        credentials: 'same-origin', signal: inflight ? inflight.signal : undefined
      }).then(function(res) {
        if (my !== seq) return;
        var final = new URL(res.url || url.href, location.href);
        if (!final.hash) final.hash = url.hash; // fetch drops the fragment
        var type = (res.headers.get('Content-Type') || '').toLowerCase();
        var disp = res.headers.get('Content-Disposition') || '';
        if (/attachment/i.test(disp) || type.indexOf('text/html') < 0) {
          if (post && res.ok) { // a POST that answers with a file: save it, stay here
            return res.blob().then(function(b) {
              var m = /filename\*?=(?:UTF-8'')?"?([^";]+)/i.exec(disp);
              var a = document.createElement('a');
              a.href = URL.createObjectURL(b);
              a.download = m ? decodeURIComponent(m[1]) : '';
              document.body.appendChild(a); a.click(); a.remove();
              setTimeout(function() { URL.revokeObjectURL(a.href); }, 1000);
              progress(false);
            });
          }
          return hard(final.href, post);
        }
        if (!inPanel(final)) return hard(final.href, post);
        return res.text().then(function(text) {
          if (my !== seq) return;
          var doc = new DOMParser().parseFromString(text, 'text/html');
          if (!swap(doc)) {
            if (post) { document.open(); document.write(text); document.close(); return; }
            return hard(final.href, false);
          }
          if (opts.push !== false) history.pushState({ fb: 1 }, '', final.pathname + final.search + final.hash);
          if (opts.scroll) window.scrollTo(opts.scroll[0], opts.scroll[1]); else scrollTo(final);
          progress(false);
          document.dispatchEvent(new CustomEvent('filament:navigate', { detail: { url: final.href } }));
        });
      }).catch(function(err) {
        if (err && err.name === 'AbortError') return;
        hard(url.href, post);
      });
    }

    document.addEventListener('click', function(e) {
      if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      var a = e.target.closest && e.target.closest('a[href]');
      if (!a || optedOut(a) || a.hasAttribute('download') || walking()) return;
      var tgt = a.getAttribute('target');
      if (tgt && tgt !== '_self') return;
      var raw = a.getAttribute('href');
      if (!raw || raw.charAt(0) === '#') return;
      if (/^(mailto|tel|javascript):/i.test(raw)) return;
      var url = new URL(a.href, location.href);
      if (!inPanel(url) || !inPanel(new URL(location.href))) return;
      if (url.pathname === location.pathname && url.search === location.search && url.hash) return; // same-page anchor
      e.preventDefault();
      saveScroll();
      visit(url);
    });

    document.addEventListener('submit', function(e) {
      if (e.defaultPrevented) return;
      var form = e.target;
      if (!form || form.tagName !== 'FORM' || optedOut(form) || walking()) return;
      var sub = e.submitter || null;
      if (sub && optedOut(sub)) return;
      var target = (sub && sub.getAttribute('formtarget')) || form.getAttribute('target');
      if (target && target !== '_self') return;
      var method = ((sub && sub.getAttribute('formmethod')) || form.getAttribute('method') || 'get').toUpperCase();
      if (method !== 'GET' && method !== 'POST') return;
      var action = (sub && sub.getAttribute('formaction')) || form.getAttribute('action') || location.href;
      var url = new URL(action, location.href);
      if (!inPanel(url) || !inPanel(new URL(location.href))) return;
      var fd;
      try { fd = sub ? new FormData(form, sub) : new FormData(form); } catch (err) { fd = new FormData(form); }
      // exports and downloads keep their normal behaviour
      if (fd.has('export') || fd.has('download')) return;
      var enc = ((sub && sub.getAttribute('formenctype')) || form.getAttribute('enctype') || 'application/x-www-form-urlencoded').toLowerCase();
      e.preventDefault();
      saveScroll();
      if (method === 'GET') {
        var q = new URLSearchParams();
        fd.forEach(function(v, k) { if (typeof v === 'string') q.append(k, v); });
        url.search = q.toString();
        visit(url);
      } else if (enc.indexOf('multipart') === 0) {
        visit(url, { method: 'POST', body: fd });
      } else {
        var body = new URLSearchParams();
        fd.forEach(function(v, k) { body.append(k, typeof v === 'string' ? v : v.name); });
        visit(url, { method: 'POST', body: body.toString(), contentType: 'application/x-www-form-urlencoded;charset=UTF-8' });
      }
    });

    // form.submit() (used by auto-submitting filters) fires no submit event;
    // route it through requestSubmit() so it is boosted like a button press.
    var nativeSubmit = HTMLFormElement.prototype.submit;
    HTMLFormElement.prototype.submit = function() {
      if (typeof this.requestSubmit === 'function' && !optedOut(this)) {
        var f = this, nv = this.noValidate;
        f.noValidate = true; // submit() never validates
        try { f.requestSubmit(); } finally { f.noValidate = nv; }
      } else {
        nativeSubmit.call(this);
      }
    };

    if ('scrollRestoration' in history) history.scrollRestoration = 'manual';
    history.replaceState(Object.assign({}, history.state, { fb: 1 }), '');
    window.addEventListener('popstate', function(e) {
      var st = e.state || {};
      if (!st.fb) return; // not one of ours (hash change)
      if (walking()) { location.reload(); return; }
      visit(new URL(location.href), { push: false, scroll: st.fbScroll || [0, 0] });
    });

    Filament.boost = { enabled: true, visit: visit };
  }
  // the panel's head (and its boost tag) comes after this script
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', startBoost);
  else startBoost();
  // Refined filter popover: search narrows the option list, Clear unticks
  // every box, and a click outside closes it.
  document.addEventListener('input', function(e) {
    var box = e.target.closest && e.target.closest('[data-refined-search]');
    if (!box) return;
    var q = box.value.trim().toLowerCase();
    box.closest('.refined-pop').querySelectorAll('.refined-option').forEach(function(o) {
      o.style.display = !q || (o.getAttribute('data-label') || '').indexOf(q) >= 0 ? '' : 'none';
    });
  });
  document.addEventListener('click', function(e) {
    var clear = e.target.closest && e.target.closest('[data-refined-clear]');
    if (clear) {
      clear.closest('.refined-pop').querySelectorAll('input[type=checkbox]').forEach(function(c) { c.checked = false; });
      clear.closest('form').submit();
      return;
    }
    document.querySelectorAll('.refined-details[open]').forEach(function(d) { if (!d.contains(e.target)) d.removeAttribute('open'); });
  });

  // Menus built on <details> close on a click outside, on Escape and once an
  // entry is chosen.
  document.addEventListener('click', function(e) {
    document.querySelectorAll('details.filament-dropdown[open], details.filament-user-menu[open]').forEach(function(d) {
      if (!d.contains(e.target) || (e.target.closest && e.target.closest('.filament-menu a'))) d.removeAttribute('open');
    });
  });
  document.addEventListener('keydown', function(e) {
    if (e.key !== 'Escape') return;
    document.querySelectorAll('details.filament-dropdown[open], details.filament-user-menu[open], details.refined-details[open]').forEach(function(d) {
      d.removeAttribute('open');
      if (d.contains(document.activeElement)) d.querySelector('summary').focus();
    });
  });

  // In the icons-only sidebar the label is the entry's tooltip.
  document.addEventListener('mouseover', function(e) {
    var a = e.target.closest && e.target.closest('.nav-link');
    if (!a) return;
    var label = a.querySelector('span:not(.nav-badge)');
    if (label && Filament.sidebar.mode() === 'icons' && !Filament.sidebar.isDrawer()) a.title = label.textContent;
    else if (label && a.title === label.textContent) a.removeAttribute('title');
  });

  // Ticked rows: the bar over the table says how many.
  function countTicked(form) {
    var out = form && form.querySelector('[data-bulk-count]');
    if (!out) return;
    var all = form.querySelectorAll('.row-select-checkbox'), n = 0;
    all.forEach(function(c) { if (c.checked) n++; });
    out.textContent = n + (n === 1 ? ' row selected' : ' rows selected');
    var head = form.querySelector('thead input[type=checkbox]');
    if (head) { head.checked = n > 0 && n === all.length; head.indeterminate = n > 0 && n < all.length; }
  }
  document.addEventListener('change', function(e) {
    if (e.target.matches && e.target.matches('.filament-bulk-form input[type=checkbox]')) countTicked(e.target.form);
  });
  document.addEventListener('click', function(e) {
    var clear = e.target.closest && e.target.closest('[data-bulk-clear]');
    if (clear) {
      clear.form.querySelectorAll('.row-select-checkbox').forEach(function(c) { c.checked = false; });
      countTicked(clear.form);
    }
    var eye = e.target.closest && e.target.closest('[data-reveal]');
    if (eye) {
      var input = document.getElementById(eye.getAttribute('data-reveal'));
      var show = input.type === 'password';
      input.type = show ? 'text' : 'password';
      eye.setAttribute('aria-pressed', show ? 'true' : 'false');
      eye.title = show ? 'Hide password' : 'Show password';
      eye.setAttribute('aria-label', eye.title);
    }
  });

  // Charts take the panel's font and greys, and follow the theme.
  Filament.chartTheme = function(redraw) {
    if (typeof Chart === 'undefined') return;
    var css = getComputedStyle(document.documentElement);
    var get = function(name) { return css.getPropertyValue(name).trim(); };
    Chart.defaults.color = get('--gf-muted');
    Chart.defaults.borderColor = get('--gf-line');
    Chart.defaults.font.family = get('--font-sans');
    Chart.defaults.font.size = 12;
    if (!redraw || !window.FilamentCharts) return;
    Object.keys(window.FilamentCharts.instances).forEach(function(id) {
      var c = window.FilamentCharts.instances[id].chart;
      if (!c || !c.canvas || !c.canvas.isConnected) return;
      c.options.color = Chart.defaults.color;
      ['x', 'y'].forEach(function(k) {
        var sc = c.options.scales && c.options.scales[k];
        if (sc) { sc.ticks.color = Chart.defaults.color; if (sc.grid) sc.grid.color = Chart.defaults.borderColor; }
      });
      if (c.options.plugins.legend.labels) c.options.plugins.legend.labels.color = Chart.defaults.color;
      c.update('none');
    });
  };

  // Menus, the Columns list and relation tabs. Their markup also speaks
  // Alpine, so an app that loads Alpine itself keeps driving them with it.
  var MENUS = '.filament-dropdown-wrapper, .filament-locale-switcher, .filament-tenant-switcher';
  function closeMenus(except) {
    document.querySelectorAll(MENUS).forEach(function(w) {
      var menu = w.querySelector('.filament-menu'), btn = w.querySelector('button');
      if (w === except || !menu) return;
      menu.style.display = 'none';
      if (btn) btn.setAttribute('aria-expanded', 'false');
    });
  }
  document.addEventListener('click', function(e) {
    if (window.Alpine || !e.target.closest) return;
    var tab = e.target.closest('[data-rel-tab]');
    if (tab) { showRelation(tab.closest('.filament-relations-section'), tab.getAttribute('data-rel-tab')); return; }
    var wrap = e.target.closest(MENUS), btn = e.target.closest('button');
    closeMenus(wrap);
    if (!wrap || !btn || btn.parentNode !== wrap) return;
    var menu = wrap.querySelector('.filament-menu');
    if (!menu) return;
    var open = menu.style.display === 'none';
    menu.style.display = open ? 'block' : 'none';
    btn.setAttribute('aria-expanded', open ? 'true' : 'false');
  });
  document.addEventListener('keydown', function(e) { if (e.key === 'Escape' && !window.Alpine) closeMenus(); });

  function showRelation(box, name) {
    if (!box) return;
    box.querySelectorAll('[data-rel-tab]').forEach(function(t) { t.classList.toggle('active', t.getAttribute('data-rel-tab') === name); });
    box.querySelectorAll('[data-rel-pane]').forEach(function(p) { p.style.display = p.getAttribute('data-rel-pane') === name ? 'block' : 'none'; });
  }

  function columnState(root) {
    var cols = JSON.parse(root.getAttribute('data-cols'));
    try { Object.assign(cols, JSON.parse(localStorage.getItem(root.getAttribute('data-cols-key')) || '{}')); } catch (e) {}
    return cols;
  }
  function applyColumns(root) {
    var cols = columnState(root);
    root.querySelectorAll('[data-col]').forEach(function(cell) {
      if (cell.closest('[data-cols]') === root) cell.style.display = cols[cell.getAttribute('data-col')] === false ? 'none' : '';
    });
    root.querySelectorAll('[data-col-toggle]').forEach(function(box) { box.checked = cols[box.getAttribute('data-col-toggle')] !== false; });
  }
  document.addEventListener('change', function(e) {
    var box = !window.Alpine && e.target.closest && e.target.closest('[data-col-toggle]');
    var root = box && box.closest('[data-cols]');
    if (!root) return;
    var cols = columnState(root);
    cols[box.getAttribute('data-col-toggle')] = box.checked;
    try { localStorage.setItem(root.getAttribute('data-cols-key'), JSON.stringify(cols)); } catch (err) {}
    applyColumns(root);
  });
  Filament.wireControls = function() {
    if (window.Alpine) return;
    document.querySelectorAll('[data-cols]').forEach(applyColumns);
    document.querySelectorAll('.filament-relations-section').forEach(function(box) {
      var first = box.querySelector('[data-rel-tab]');
      if (first && !box.querySelector('[data-rel-tab].active')) showRelation(box, first.getAttribute('data-rel-tab'));
    });
  };

  // Date range presets: choosing one fills the from/to boxes of its filter
  // (in the browser's calendar) and submits.
  document.addEventListener('change', function(e) {
    var sel = e.target.closest && e.target.closest('[data-range-preset]');
    if (!sel || !sel.value) return;
    var box = sel.closest('.range-filter, .rp-filter-range');
    var ins = box.querySelectorAll('input[type=date]');
    var now = new Date(), y = now.getFullYear(), m = now.getMonth(), d = now.getDate();
    function iso(t) { return t.getFullYear() + '-' + String(t.getMonth() + 1).padStart(2, '0') + '-' + String(t.getDate()).padStart(2, '0'); }
    var from = '', to = '';
    switch (sel.value) {
      case 'today': from = to = iso(now); break;
      case '7d': from = iso(new Date(y, m, d - 6)); to = iso(now); break;
      case '30d': from = iso(new Date(y, m, d - 29)); to = iso(now); break;
      case 'month': from = iso(new Date(y, m, 1)); to = iso(new Date(y, m + 1, 0)); break;
      case 'lastmonth': from = iso(new Date(y, m - 1, 1)); to = iso(new Date(y, m, 0)); break;
      case 'quarter': var q = Math.floor(m / 3) * 3; from = iso(new Date(y, q, 1)); to = iso(new Date(y, q + 3, 0)); break;
      case 'year': from = y + '-01-01'; to = y + '-12-31'; break;
    }
    ins[0].value = from; ins[1].value = to;
    sel.value = '';
    sel.form.submit();
  });

  // Table polish: a Compact/Comfortable row toggle and draggable column
  // edges (double-click an edge to reset). Both are remembered per browser;
  // widths per page. Run on load and after a boosted navigation.
  function initTables() {
    Filament.wireControls();
    var compact = false;
    try { compact = localStorage.getItem('filament_density') === 'compact'; } catch (e) {}
    document.querySelectorAll('.filament-table-root').forEach(function(root) {
      root.classList.toggle('filament-compact', compact);
      var btn = root.querySelector('[data-density-toggle]');
      if (btn) {
        btn.setAttribute('aria-pressed', compact ? 'true' : 'false');
      }
      var table = root.querySelector('table.filament-table');
      if (!table || table.__resizable) return;
      table.__resizable = true;
      var key = 'filament_widths_' + location.pathname, saved = {};
      try { saved = JSON.parse(localStorage.getItem(key) || '{}'); } catch (e) {}
      table.querySelectorAll('thead th[data-col]').forEach(function(th) {
        var col = th.getAttribute('data-col');
        if (saved[col]) th.style.width = th.style.minWidth = saved[col] + 'px';
        var h = document.createElement('span');
        h.className = 'col-resize';
        h.setAttribute('aria-hidden', 'true');
        th.appendChild(h);
        function store(w) {
          if (w) saved[col] = w; else delete saved[col];
          try { localStorage.setItem(key, JSON.stringify(saved)); } catch (e) {}
        }
        h.addEventListener('dblclick', function() { th.style.width = th.style.minWidth = ''; store(0); });
        h.addEventListener('pointerdown', function(e) {
          e.preventDefault();
          var x0 = e.clientX, w0 = th.offsetWidth;
          h.setPointerCapture(e.pointerId);
          function move(ev) { var w = Math.max(48, Math.round(w0 + ev.clientX - x0)); th.style.width = th.style.minWidth = w + 'px'; }
          function up(ev) {
            h.removeEventListener('pointermove', move); h.removeEventListener('pointerup', up);
            store(th.offsetWidth);
          }
          h.addEventListener('pointermove', move); h.addEventListener('pointerup', up);
        });
      });
    });
  }
  document.addEventListener('click', function(e) {
    var b = e.target.closest && e.target.closest('[data-density-toggle]');
    if (!b) return;
    var next = !document.querySelector('.filament-table-root.filament-compact');
    try { localStorage.setItem('filament_density', next ? 'compact' : 'comfortable'); } catch (err) {}
    initTables();
  });
  document.addEventListener('DOMContentLoaded', initTables);
  document.addEventListener('filament:navigate', initTables);

  // Polling (Table.Poll): an element with hx-get and hx-trigger="every 10s"
  // fetches hx-get on that interval and is replaced by the element matching
  // hx-select in the answer. A round is skipped while the browser tab is
  // hidden, a row is ticked or the focus is inside, so nothing the user is
  // doing is thrown away; polling stops when the element leaves the page.
  function pollInterval(trigger) {
    var m = /^every\s+(\d+)(ms|s|m)$/.exec((trigger || '').trim());
    if (!m) return 0;
    var n = parseInt(m[1], 10);
    return Math.max(1000, m[2] === 'ms' ? n : m[2] === 's' ? n * 1000 : n * 60000);
  }
  function startPolling() {
    document.querySelectorAll('[hx-get][hx-trigger^="every "]').forEach(function(el) {
      if (el.__polling) return;
      var ms = pollInterval(el.getAttribute('hx-trigger'));
      if (!ms) return;
      el.__polling = true;
      var busy = false;
      var timer = setInterval(function() {
        if (!el.isConnected) { clearInterval(timer); return; }
        if (busy || document.hidden || el.contains(document.activeElement) || el.querySelector('input[type=checkbox]:checked')) return;
        busy = true;
        fetch(el.getAttribute('hx-get'), { headers: { 'Accept': 'text/html', 'X-Filament-Poll': '1' }, credentials: 'same-origin' })
          .then(function(res) { return res.ok && !res.redirected ? res.text() : null; })
          .then(function(text) {
            busy = false;
            if (!text || !el.isConnected || el.contains(document.activeElement)) return;
            var doc = new DOMParser().parseFromString(text, 'text/html');
            var sel = el.getAttribute('hx-select');
            var fresh = sel ? doc.querySelector(sel) : null;
            if (!fresh) return;
            clearInterval(timer);
            el.replaceWith(document.importNode(fresh, true));
            initTables();
            startPolling();
          })
          .catch(function() { busy = false; });
      }, ms);
    });
  }
  document.addEventListener('DOMContentLoaded', startPolling);
  document.addEventListener('filament:navigate', startPolling);

  // Initialize theme on load
  document.addEventListener('DOMContentLoaded', () => {
    window.Filament.theme.init();
  });
})();
