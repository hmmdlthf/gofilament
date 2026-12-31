/**
 * GoFilament Runtime
 * Plain script for the panel's pages; nothing else to load.
 */
(function() {
  // The panel's language: a page in another language than English brings the
  // words in <meta name="filament-words">. The Go side finds the texts to
  // send by the calls of word and phrase in this file, so write each as one
  // plain string, with {name} for what goes in it.
  var wordsFrom = null, wordsNow = {};
  function word(english, put) {
    var meta = document.querySelector('meta[name="filament-words"]'), json = meta ? meta.getAttribute('content') : '';
    if (json !== wordsFrom) {
      wordsFrom = json;
      try { wordsNow = JSON.parse(json || '{}'); } catch (e) { wordsNow = {}; }
    }
    var text = Object.prototype.hasOwnProperty.call(wordsNow, english) ? wordsNow[english] : english;
    return put ? text.replace(/\{(\w+)\}/g, function(all, name) { return name in put ? put[name] : all; }) : text;
  }
  // A text that goes through word() later.
  function phrase(english) { return english; }
  // This page is a side of the split view (Panel.BrowserTabs): the panel's
  // window has the menu, the top bar and the tabs, and is told what happens
  // here. See Filament.tabs.
  var host = null;
  try { if (window.frameElement && window.frameElement.classList.contains('gf-pane')) host = window.parent.Filament.tabs; } catch (e) {}
  if (host) document.documentElement.classList.add('gf-in-pane');

  window.Filament = {
    word: word,

    // Theme Switcher
    theme: {
      get: function() {
        return localStorage.getItem('filament_theme') || (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
      },
      // What was chosen: 'light', 'dark', or 'system' to follow the device.
      mode: function() {
        var kept = localStorage.getItem('filament_theme');
        return kept === 'dark' || kept === 'light' ? kept : 'system';
      },
      choose: function(mode) {
        if (mode !== 'system') { this.set(mode); return; }
        localStorage.removeItem('filament_theme');
        this.init();
      },
      set: function(theme) {
        localStorage.setItem('filament_theme', theme);
        this.apply(theme);
      },
      apply: function(theme) {
        if (theme === 'dark') {
          document.documentElement.classList.add('dark');
        } else {
          document.documentElement.classList.remove('dark');
        }
        if (Filament.chartTheme) Filament.chartTheme(true);
        if (Filament.choices) Filament.choices.show();
      },
      toggle: function() {
        this.set(this.get() === 'dark' ? 'light' : 'dark');
      },
      init: function() {
        this.apply(this.get());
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
      // Groups and folders of the menu that open and close: this device keeps
      // what its user left open; the one with the current screen is open.
      restoreGroups: function() {
        let kept = {};
        try { kept = JSON.parse(localStorage.getItem('filament_nav_open') || '{}') || {}; } catch (e) {}
        document.querySelectorAll('details[data-nav-section]').forEach(function(d) {
          const key = d.getAttribute('data-nav-section');
          if (!d.hasAttribute('data-current')) d.open = kept[key] === true;
          d.querySelector('summary').addEventListener('click', function() {
            kept[key] = !d.open;
            try { localStorage.setItem('filament_nav_open', JSON.stringify(kept)); } catch (e) {}
          });
        });
      },
      apply: function(mode) { document.documentElement.setAttribute('data-sidebar', mode); },
      choose: function(mode) {
        if (this.modes().indexOf(mode) < 0) return;
        this.apply(mode);
        try { localStorage.setItem('filament_sidebar', mode); } catch (e) {}
        if (Filament.choices) Filament.choices.show();
      },
      toggle: function() {
        if (!this.isDrawer()) {
          const modes = this.modes();
          const next = modes[(modes.indexOf(this.mode()) + 1) % modes.length];
          this.choose(next);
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
          <div style="font-weight: 600; font-size: 0.875rem;">${options.title ? word(options.title) : word('Notification')}</div>
          ${options.body ? `<div style="font-size: 0.75rem; color: #64748b; margin-top: 0.25rem;">${word(options.body)}</div>` : ''}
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
      if (!modal) return;
      const body = modal.querySelector('.modal-body');
      // what the server sent, put back on close: Cancel drops the changes
      if (body && modal._filamentBody === undefined) modal._filamentBody = body.innerHTML;
      modal._filamentOpener = document.activeElement;
      modal.style.display = 'flex';
      const first = body && body.querySelector('input:not([type=hidden]):not([disabled]):not(.sr-only), select:not([disabled]), textarea:not([disabled])');
      if (first) first.focus();
    },

    closeModal: function(modalId) {
      const modal = document.getElementById(modalId);
      if (!modal) return;
      modal.style.display = 'none';
      const body = modal.querySelector('.modal-body');
      if (body && modal._filamentBody !== undefined) {
        body.innerHTML = modal._filamentBody;
        if (Filament.wireForms) Filament.wireForms();
        if (Filament.conditions) Filament.conditions.apply();
      }
      if (modal._filamentOpener && modal._filamentOpener.focus) modal._filamentOpener.focus();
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
        Filament.tabs.changed();
        if (element) {
          element.style.opacity = '1';
          element.classList.add('cell-saved');
          setTimeout(() => element.classList.remove('cell-saved'), 1000);
        }
        this.notify({ type: 'success', title: phrase('Saved'), body: phrase('Field value updated'), duration: 2500 });
      })
      .catch(err => {
        if (element) {
          element.style.opacity = '1';
          element.style.borderColor = '#ef4444';
          setTimeout(() => element.style.borderColor = '', 2000);
        }
        if (err.conflict) {
          this.notify({ type: 'warning', title: phrase('Not saved'), body: phrase('This record was changed by someone else. Reload the page to see their changes.'), duration: 8000 });
          return;
        }
        this.notify({ type: 'danger', title: phrase('Error'), body: phrase('Failed to update field'), duration: 4000 });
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
        this.notify({ type: 'success', title: phrase('Reordered'), body: phrase('New row order saved'), duration: 2500 });
      })
      .catch(err => {
        this.notify({ type: 'danger', title: phrase('Error'), body: phrase('Failed to save row order'), duration: 4000 });
        console.error('Row reorder failed:', err);
      });
    },

    // Live fields: asks the server for the form as it looks with what is
    // entered now, and takes over what differs. Nothing is saved. Only
    // forms marked data-live do this, or those given a triggerUrl.
    liveUpdate: function(formId, fieldName, triggerUrl) {
      const form = document.getElementById(formId);
      if (!form || (!triggerUrl && !form.hasAttribute('data-live'))) return;
      const live = form._live = form._live || { fields: {}, edits: 0 };
      const field = document.activeElement;
      live.fields[fieldName] = true;
      live.url = triggerUrl || form.action;
      live.wait = Number(field && field.name === fieldName && field.getAttribute('data-live-debounce')) || 0;
      clearTimeout(live.timer);
      live.timer = setTimeout(function() { sendLive(form); }, live.wait);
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
        if (count) count.textContent = word('{num} unread', { num: 0 });
      }).catch(err => console.error('mark all read error:', err));
    },

    clearAllNotifications: function(url) {
      fetch(url, { method: 'POST' }).then(() => {
        const list = document.getElementById('notifications-drawer-list');
        if (list) list.innerHTML = '<div style="text-align: center; color: var(--gray-400); padding: 2rem;">' + word('No notifications.') + '</div>';
        const badge = document.getElementById('notif-unread-badge');
        if (badge) badge.style.display = 'none';
        const count = document.getElementById('drawer-unread-count');
        if (count) count.textContent = word('{num} unread', { num: 0 });
      }).catch(err => console.error('clear notifications error:', err));
    },

    initSSE: function(streamUrl) {
      if (!window.EventSource || !streamUrl || host) return; // the window around a pane has the notifications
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
        let n = parseInt((/\d+/.exec(count.textContent) || ['0'])[0], 10) + 1;
        count.textContent = word('{num} unread', { num: n });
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
        let n = Math.max(0, parseInt((/\d+/.exec(count.textContent) || ['1'])[0], 10) - 1);
        count.textContent = word('{num} unread', { num: n });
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
        <div style="font-weight: 600; font-size: 0.875rem;">${data.title || word('Notification')}</div>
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
          items[this.activeIndex].click();
        } else if (items.length > 0) {
          items[0].click();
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

  // The other pages of this panel, in a split view or another window, follow.
  window.addEventListener('storage', function(e) { if (e.key === 'filament_theme' || e.key === null) Filament.theme.init(); });
  // Without a choice of its own the panel follows the device.
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', function() {
    if (Filament.theme.mode() === 'system') Filament.theme.init();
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
          if (el.type === 'checkbox' && els.length === 1 && !/\[\]$/.test(el.name)) { out.push(el.checked ? 'true' : 'false'); return; }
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
          var name = box.getAttribute('data-visible-when'), row = box.closest('.repeater-item-row'), inRow = null;
          if (row) inRow = Array.prototype.find.call(row.querySelectorAll('[name]'), function(el) { return /\]\[([^\]]+)\]/.test(el.name) && RegExp.$1 === name; });
          var have = Filament.conditions.valueOf(form, inRow ? inRow.name.replace(/\[\]$/, '') : name);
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
          t.textContent = on ? word('Chart') : word('Table');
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

  // Reports kit popovers (reports.Info, Working, Popover, PopoverURL): one
  // panel open at a time. An ⓘ and a figure's working open on click; a
  // trigger also opens when the mouse rests on it. While a panel with a
  // formula is open, the figures it names take its colours on the page. Panels are position: fixed next to their trigger, so a
  // scrolling table doesn't clip them. A data-rp-pop-src panel is fetched
  // the first time it opens and kept.
  (function() {
    var open = null, openTimer = 0, closeTimer = 0, at = null;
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
      at = t.getBoundingClientRect();
    }
    function fail(t, p, body) {
      body.textContent = '';
      var msg = document.createElement('p'); msg.className = 'rp-pop-error'; msg.textContent = word('Could not load this.') + ' ';
      var again = document.createElement('button'); again.type = 'button'; again.className = 'rp-pop-retry'; again.textContent = word('Try again');
      again.addEventListener('click', function(e) { e.stopPropagation(); t.removeAttribute('data-rp-pop-loaded'); load(t, p); });
      msg.appendChild(again); body.appendChild(msg);
      place(t, p);
    }
    function load(t, p) {
      var src = t.getAttribute('data-rp-pop-src');
      if (!src || t.hasAttribute('data-rp-pop-loaded')) return;
      t.setAttribute('data-rp-pop-loaded', '');
      var body = p.querySelector('.rp-pop-body');
      body.textContent = word('Loading…');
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
    var lit = [];
    function light(t, p) {
      // a cell of the same row first, then a tile of the page
      var row = t.closest('tr');
      p.querySelectorAll('[data-rp-ref]').forEach(function(r) {
        var name = CSS.escape(r.getAttribute('data-rp-ref')), colour = (r.className.match(/rp-ref-\d/) || [])[0];
        var at = row && !row.closest('.rp-pop') && row.querySelector(':scope > [data-col="' + name + '"]') || document.querySelector('[data-rp-name="' + name + '"]');
        if (!at || !colour || at.contains(t)) return;
        at.classList.add('rp-lit', colour); lit.push([at, colour]);
      });
      var home = t.closest('td, .rp-tile');
      if (lit.length && home) { home.classList.add('rp-lit-home'); lit.push([home, 'rp-lit-home']); }
    }
    function unlight() { lit.forEach(function(l) { l[0].classList.remove('rp-lit', l[1]); }); lit = []; }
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
      light(t, p);
      place(t, p);
    }
    function hide(focusBack) {
      clearTimeout(openTimer); clearTimeout(closeTimer);
      if (!open) return;
      var t = open, p = panelOf(t);
      open = null;
      unlight();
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
      if (!open || (e.target.closest && e.target.closest('.rp-pop'))) return;
      // A scroll that ended just before the click is only told of now: the
      // panel closes when its trigger has moved from under it.
      var r = open.getBoundingClientRect();
      if (Math.abs(r.top - at.top) > 1 || Math.abs(r.left - at.left) > 1) hide();
    }, true);
  })();

  // Pages of the panel that the background navigation and the tabs may show.
  var NOT_PAGES = /\/(login|logout|register|assets|api|email|two-factor|password|oauth|mcp)(\/|$)/;
  function isPanelPage(url, base) {
    if (url.origin !== location.origin) return false;
    var path = url.pathname;
    if (base && path !== base && path.indexOf(base + '/') !== 0) return false;
    if (path.indexOf(base + '/profile/') === 0) return true; // the account's forms: profile/password, profile/two-factor
    if (NOT_PAGES.test(path.slice(base.length) || '/')) return false;
    return !(url.searchParams.has('export') || url.searchParams.has('download') || url.searchParams.has('print'));
  }

  // Browser tabs (Panel.BrowserTabs): the pages people open stay open, each
  // in a tab. A tab that is left keeps its page as it is, out of the
  // document, with what was typed and how far it was scrolled; coming back
  // puts it in place again without a request, and then refreshes it if
  // something was saved elsewhere meanwhile. The list of tabs is kept in
  // sessionStorage (this window) and localStorage (the next one).
  //
  // Split view: two tabs are mates, next to each other in the row, and are
  // shown side by side. Each is a page of its own in an iframe over the
  // window's page, so it has the layout for its width, and ids and scripts
  // to itself. Only a form that was being typed in when the split began
  // stays in the window's page, which then is that side.
  Filament.tabs = (function() {
    var tabs = [], closed = [];   // { id, url, title, nav, pin, fresh, scroll, used, dirty, seen, dom, mate, part, frame … }
    var active = '';              // the chosen tab
    var target = '', shown = '';  // the tab the document is for, and the one whose page is in it; '' when a frame has it
    var panes = [], splits = true; // the tabs shown in panes: two, one (a frame that must stay) or none
    var key = null, home = '/', max = 20;
    var writes = 0, clock = 0, stripLeft = 0, lastActive = '', pressed = null, ready = false, lang = null;
    var PARKED = 10; // pages kept out of the document
    // names pages put on window after this script, see globalsNow
    var before = {};
    Object.keys(window).forEach(function(k) { before[k] = true; });

    function strip() { return document.getElementById('filament-tabs'); }
    function on() { return key !== null && !!strip(); }
    function find(id) { return tabs.concat(closed).filter(function(t) { return t.id === id; })[0]; }
    function open(id) { return tabs.filter(function(t) { return t.id === id; })[0]; }
    function here() { return location.pathname + location.search + location.hash; }
    function base() { return home.replace(/\/+$/, ''); }
    function mateOf(t) { return t && t.mate ? open(t.mate) : null; }
    function inPane(t) { return panes.indexOf(t) >= 0; }
    function rtl() { return document.documentElement.dir === 'rtl'; }
    function boosted() { return Filament.boost.enabled && !Filament.boost.walking(); }
    function make(url, title, nav) {
      return { id: Math.random().toString(36).slice(2, 10), url: url, title: title || '', nav: nav || '', pin: false, fresh: false, scroll: [0, 0], used: ++clock, dirty: false, seen: 0 };
    }

    // ---- remembering
    function storageKey() { return 'filament_tabs:' + key; }
    function read(store) {
      try {
        var s = JSON.parse(store.getItem(storageKey()) || 'null');
        if (!s || !Array.isArray(s.tabs)) return null;
        ['tabs', 'closed'].forEach(function(list) {
          s[list] = (s[list] || []).filter(function(t) { return t && typeof t.id === 'string' && typeof t.url === 'string' && isPanelPage(new URL(t.url, location.href), base()); })
            .map(function(t) { var n = make(t.url, String(t.title || ''), String(t.nav || '')); n.id = t.id; n.at = Number(t.at) || 0; n.pin = !!t.pin; n.fresh = !!t.fresh; n.scroll = Array.isArray(t.scroll) ? t.scroll : [0, 0]; n.mate = String(t.mate || ''); n.part = Number(t.part) || 0.5; return n; });
        });
        s.tabs.forEach(function(t, i) { // pairs that are not whole any more
          if (![s.tabs[i - 1], s.tabs[i + 1]].some(function(m) { return splits && m && m.id === t.mate && m.mate === t.id; })) t.mate = '';
        });
        return s.tabs.length ? s : null;
      } catch (e) { return null; }
    }
    function save() {
      function plain(t) { return { id: t.id, url: t.url, title: t.title, nav: t.nav, at: t.at, pin: t.pin, fresh: t.fresh, scroll: t.scroll, mate: t.mate || undefined, part: t.mate ? t.part : undefined }; }
      var s = JSON.stringify({ active: active, own: own || undefined, tabs: tabs.map(plain), closed: closed.map(plain) });
      try { sessionStorage.setItem(storageKey(), s); } catch (e) {}
      try { localStorage.setItem(storageKey(), s); } catch (e) {}
    }
    // Signing out leaves no names of records behind on the computer.
    function forget() {
      [localStorage, sessionStorage].forEach(function(store) {
        try { Object.keys(store).forEach(function(k) { if (k.indexOf('filament_tabs:') === 0) store.removeItem(k); }); } catch (e) {}
      });
      key = null; tabs = []; closed = [];
    }
    function mark() { // which tab this entry of the browser's history belongs to
      try { history.replaceState(Object.assign({}, history.state, { tab: active }), ''); } catch (e) {}
    }
    function address(push) { // the address bar has the page of the chosen tab
      var t = open(active);
      if (!t) return;
      if (push) history.pushState({ fb: 1, tab: t.id }, '', t.url);
      else try { history.replaceState(Object.assign({}, history.state, { tab: t.id }), '', t.url); } catch (e) {}
    }

    // ---- starting: called by the page right after the empty row, so the
    // tabs are there when it is first painted, and again after every swap
    function init() {
      var el = strip();
      if (!el) return;
      if (el.getAttribute('data-key') !== key) { // the first page, or another user or tenant
        key = el.getAttribute('data-key');
        home = el.getAttribute('data-home') || '/';
        max = Number(el.getAttribute('data-max')) || 20;
        splits = el.getAttribute('data-split') !== 'false';
        var mine = read(sessionStorage), was = mine || read(localStorage), at = (history.state || {}).tab, now = here();
        tabs = was ? was.tabs : [];
        closed = mine ? mine.closed : [];
        if (mine) active = open(at) ? at : mine.active;
        else active = (tabs.filter(function(t) { return t.url === now; })[0] || {}).id;
        if (!open(active)) {
          var t = make(now, document.title.split(' - ')[0]);
          tabs.push(t);
          active = t.id;
        }
        open(active).url = now;
        shown = target = active;
        // without background navigation, what its form answered comes like this
        own = mine && mine.own === active && !document.querySelector('meta[name="filament-boost"]') ? active : '';
        ready = false;
      }
      draw();
    }
    // The page in the document is now the active tab's.
    function arrive(url, post, failed) {
      if (!on()) return;
      var t = open(target);
      if (post && !failed) writes++;
      if (!t) { shown = target = ''; ready = true; draw(); freshen(); return; } // the window's own page, behind the panes
      if (lang !== document.documentElement.lang) { // the kept pages are in the old language
        if (lang !== null) tabs.concat(closed).forEach(function(x) { if (!x.dirty) x.dom = null; });
        lang = document.documentElement.lang;
      }
      describe(t, document, url, failed);
      shown = target;
      ready = true;
      trim();
      save();
      draw();
      freshen();
    }
    function describe(t, doc, url, failed) {
      var bar = doc.querySelector('.filament-topbar-title'), nav = doc.querySelector('#filament-sidebar .nav-link.active[href]');
      t.url = url.pathname + url.search + url.hash;
      t.title = (bar && bar.textContent.trim()) || doc.title;
      t.docTitle = doc.title;
      t.nav = nav ? nav.getAttribute('href') : '';
      if (url.pathname.replace(/\/+$/, '') !== base()) t.fresh = false;
      t.dirty = !!failed; // the form came back with what was typed
      t.seen = writes;
      t.used = ++clock;
    }

    // ---- pages out of the document
    function pageNodes() {
      return Array.prototype.filter.call(document.body.children, function(n) {
        return n.id !== 'filament-notifications' && n.id !== 'gl-support' && n.id !== 'filament-boost-bar' && !n.hasAttribute('data-split');
      });
    }
    // Pages share one window: a function that a page's script made is put
    // back with the page, as another page may have one of the same name.
    function globalsNow() {
      var out = {};
      Object.keys(window).forEach(function(k) { if (!before[k]) { try { out[k] = window[k]; } catch (e) {} } });
      return out;
    }
    var SCROLLERS = '.filament-table-wrapper, .rp-table-wrap, .filament-kanban';
    function rememberScroll() {
      var t = find(shown);
      if (t) t.scroll = scrolled();
      tabs.forEach(function(x) { if (x.frame && !x.loading) x.scroll = scrollIn(x); });
    }
    // Takes the page in the document out of it, and keeps it when its tab is
    // not the one that gets the next page.
    function park() {
      var t = find(shown), frag = document.createDocumentFragment();
      if (t && on() && shown !== target) {
        t.scroll = scrolled();
        t.inner = Array.prototype.filter.call(document.querySelectorAll(SCROLLERS), function(el) { return el.scrollLeft || el.scrollTop; })
          .map(function(el) { return [el, el.scrollLeft, el.scrollTop]; });
        t.docTitle = document.title;
        t.bodyClass = document.body.className;
        t.globals = globalsNow();
        t.dom = frag;
      }
      if (pop) closeMenu();
      setPane(null);
      pageNodes().forEach(function(n) { frag.appendChild(n); });
      shown = target;
      var kept = tabs.concat(closed).filter(function(x) { return x.dom && !x.dirty; }).sort(function(a, b) { return b.used - a.used; });
      kept.slice(PARKED).forEach(function(x) { x.dom = null; });
    }
    function holds(el) { // el is in a page that waits in a tab
      var root = el.getRootNode();
      return tabs.concat(closed).some(function(t) { return t.dom && t.dom === root; });
    }
    function putBack(t, push) {
      // what is the same on every page goes along as it is now
      var side = document.getElementById('filament-sidebar'), sideNav = side && side.querySelector('.filament-sidebar-nav'), sideTop = sideNav ? sideNav.scrollTop : 0;
      var dom = t.dom, badge = document.getElementById('notif-unread-badge'), shell = dom.querySelector('.filament-shell');
      ['notif-unread-badge', 'drawer-unread-count', 'notifications-drawer-list'].forEach(function(id) {
        var from = document.getElementById(id), to = dom.querySelector('#' + id);
        if (from && to) { to.innerHTML = from.innerHTML; if (from === badge) to.style.display = from.style.display; }
      });
      if (side) side.remove();
      park();
      t.dom = null;
      var keep = document.getElementById('filament-notifications');
      if (side && shell) {
        var old = shell.querySelector('#filament-sidebar');
        if (old) old.replaceWith(side); else shell.prepend(side);
      }
      Object.keys(t.globals || {}).forEach(function(k) { try { if (window[k] !== t.globals[k]) window[k] = t.globals[k]; } catch (e) {} });
      document.body.insertBefore(dom, keep && keep.parentNode === document.body ? keep : null);
      document.title = t.docTitle;
      document.body.className = t.bodyClass;
      document.body.classList.remove('sidebar-mobile-open');
      document.querySelectorAll('.filament-topbar details[open]').forEach(function(d) { d.open = false; });
      markNav(t);
      if (sideNav) sideNav.scrollTop = sideTop;
      address(push);
      Filament.sidebar.close();
      t.used = ++clock;
      save();
      draw();
      scrollTo(t.scroll);
      (t.inner || []).forEach(function(x) { x[0].scrollLeft = x[1]; x[0].scrollTop = x[2]; });
      document.dispatchEvent(new CustomEvent('filament:navigate', { detail: { url: location.href, restored: true } }));
      if (t.seen !== writes && !t.dirty) refresh(t);
    }
    function markNav(t) { // the menu marks the tab's screen
      var side = document.getElementById('filament-sidebar');
      if (!side) return;
      side.querySelectorAll('.nav-link[href]').forEach(function(a) { a.classList.toggle('active', !!t.nav && a.getAttribute('href') === t.nav); });
      var now = side.querySelector('.nav-link.active');
      for (var d = now && now.closest('details'); d; d = d.parentElement.closest('details')) d.open = true;
    }
    // Nothing would be lost if the page were loaded again now.
    function idle() {
      var at = document.activeElement;
      return !(at && at.closest && at.closest('.filament-content, dialog') && /^(INPUT|SELECT|TEXTAREA)$/.test(at.tagName));
    }
    // Loads the page of the tab again behind what it shows.
    function refresh(t) {
      t.seen = writes;
      Filament.boost.visit(new URL(t.url, location.href), { push: false, quiet: function() {
        return target === t.id && shown === t.id && !t.dirty && idle();
      } });
    }

    // ---- what people do
    function activate(id, opts) {
      var t = open(id), push = !opts || opts.push !== false;
      if (!t || (id === active && (inPane(t) || (id === shown && id === target)))) return;
      if (panes.length > 1 && inPane(t)) { // the other side
        active = id;
        t.used = ++clock;
        address(false);
        save();
        draw();
        return;
      }
      bring(t, push);
    }
    // Shows a tab that is not on screen, or not the way it should be.
    function bring(t, push) {
      var m = roomy() ? mateOf(t) : null, busy = m && waits(m) ? m : null;
      if (waits(t)) busy = t;
      if (!boosted() && !(m && (t.id === shown || m.id === shown || inPane(t) || inPane(m)))) {
        active = target = t.id;
        rememberScroll();
        save();
        if (t.url === here()) mark(); // a load of the same address keeps the history entry
        location.assign(t.url);
        return;
      }
      if (Filament.boost.enabled) Filament.boost.leave();
      push = push && active !== t.id && boosted();
      active = t.id;
      t.used = ++clock;
      if (m || (t.frame && (t.dirty || mateOf(t)))) { // in panes
        if (m) m.used = clock;
        target = busy ? busy.id : shown;
        if (busy && busy.id !== shown) putBack(busy, push);
        else { address(push); save(); draw(); }
        freshen();
        return;
      }
      if (t.frame) t.scroll = scrollIn(t);
      target = t.id;
      if (shown === t.id) { // its page never left
        address(push);
        save();
        draw();
        if (t.seen !== writes && !t.dirty) refresh(t);
        return;
      }
      if (t.dom) { putBack(t, push); return; }
      save();
      draw();
      Filament.boost.visit(new URL(t.url, location.href), { push: push, scroll: t.scroll });
    }
    function add(url, opts) {
      opts = opts || {};
      var t = make(url, opts.title, opts.nav), at = tabs.indexOf(open(active));
      t.fresh = !!opts.fresh;
      if (opts.beside && at >= 0) {
        at++;
        while (tabs[at] && tabs[at].pin) at++;
        tabs.splice(at, 0, t);
      } else tabs.push(t);
      if (opts.background) { trim(); save(); draw(); } else activate(t.id);
      return t;
    }
    function fresh() { add(home, { title: word('New tab'), nav: home, fresh: true }); }
    function trim() {
      while (tabs.length > max) {
        var out = tabs.filter(function(t) { return !t.pin && !t.dirty && t.id !== active && t.id !== shown && t.mate !== active; }).sort(function(a, b) { return a.used - b.used; })[0];
        if (!out) return;
        drop(out);
      }
    }
    function drop(t) {
      t.at = tabs.indexOf(t);
      unpair(t);
      tabs.splice(t.at, 1);
      closed.push(t);
      if (closed.length > 10) dropFrame(closed.shift());
    }
    function close(id) {
      var t = open(id);
      if (!t) return;
      var focus = strip() && strip().contains(document.activeElement), was = inPane(t), m = mateOf(t);
      drop(t);
      if (id === active) {
        var next = m || tabs[t.at] || tabs[t.at - 1];
        if (next) bring(next, true); else fresh();
      } else if (was) bring(open(active), false); // the other side has the window to itself
      else { save(); draw(); }
      if (focus) focusTab(active);
    }
    function closeMany(which) {
      var was = panes.length;
      tabs.filter(function(t) { return !t.pin && which(t); }).forEach(drop);
      if (open(active) && was > 1 && !open(active).mate) bring(open(active), false);
      else if (!open(active)) { if (tabs.length) activate(tabs[tabs.length - 1].id); else fresh(); }
      else { save(); draw(); }
    }
    function reopen() {
      var t = closed.pop();
      if (!t) return;
      tabs.splice(Math.min(t.at, tabs.length), 0, t);
      activate(t.id);
    }
    function pin(t) {
      t.pin = !t.pin;
      if (mateOf(t)) mateOf(t).pin = t.pin;
      tabs = tabs.filter(function(x) { return x.pin; }).concat(tabs.filter(function(x) { return !x.pin; }));
      save();
      draw();
    }
    function reload(t) {
      t.dom = null;
      if (t.frame) {
        t.scroll = scrollIn(t);
        t.dirty = false;
        dropFrame(t);
        if (inPane(t)) { active = t.id; bring(t, false); return; }
      }
      if (t.id !== active) { activate(t.id); return; }
      if (!boosted()) { location.reload(); return; }
      Filament.boost.visit(new URL(t.url, location.href), { push: false, scroll: scrolled() });
    }
    function step(by) {
      var i = tabs.indexOf(open(active)) + by;
      if (tabs[i]) activate(tabs[i].id);
    }
    // The browser's back and forward: to the tab the entry was made in.
    // False leaves it to the navigation.
    function back(state) {
      if (!on() || !state.tab || !open(state.tab)) return false;
      var t = open(state.tab), moved = t.url !== here();
      if (t.frame && inPane(t)) { // the page in its pane goes back
        active = t.id;
        if (moved) { t.url = here(); go(t, t.url, true); }
        draw();
        return true;
      }
      if (t.id === shown && (moved || t.id === active)) { active = target = t.id; return false; }
      if (t.id === active) return false;
      if (moved) { dropFrame(t); t.url = here(); t.dom = null; t.dirty = false; t.scroll = state.fbScroll || [0, 0]; }
      activate(t.id, { push: false });
      return true;
    }

    // ---- split view: two tabs side by side
    var MIN = 340, GAP = 10, EDGE = 6; // of a pane, between two, and around them
    var docPane = null, own = ''; // the side that is the window's own page, and its tab
    var divider = null, dropBox = null, watch = null, watched = null, drawn = '', fronted = '';

    function mainOf() { return document.querySelector('.filament-main'); }
    function area() { // what the panes have: all under the top bar, beside the menu
      var main = mainOf(), bar = document.querySelector('.filament-topbar');
      if (!main || !bar) return null;
      var r = main.getBoundingClientRect(), top = bar.offsetHeight;
      return { left: r.left + EDGE, top: top + EDGE, width: r.width - 2 * EDGE, height: window.innerHeight - top - 2 * EDGE };
    }
    function roomy() {
      var a = splits && !host && window.innerWidth > 640 && area();
      return !!a && a.width >= 2 * MIN + GAP;
    }
    // Its page is the window's and has a form that is not saved, which a
    // frame would load without what was typed.
    function waits(t) { return t.dirty && !t.frame && (!!t.dom || t.id === shown); }
    function canPair(a, b) { return a !== b && !(waits(a) && waits(b)); }
    function unpair(t) {
      var m = mateOf(t);
      if (m) m.mate = '';
      t.mate = '';
    }
    // The mate of a tab that was moved follows it.
    function together(t) {
      var m = mateOf(t);
      if (!m) return;
      var first = tabs.indexOf(t) < tabs.indexOf(m);
      tabs.splice(tabs.indexOf(m), 1);
      tabs.splice(tabs.indexOf(t) + (first ? 1 : 0), 0, m);
    }
    // Puts b beside a, at the start or the end; the mate a had becomes a tab
    // like the others.
    function pair(a, b, side) {
      var part = a.mate && a.part || 0.5;
      unpair(a);
      unpair(b);
      a.mate = b.id;
      b.mate = a.id;
      a.part = b.part = part;
      a.pin = b.pin = a.pin && b.pin;
      tabs.splice(tabs.indexOf(b), 1);
      tabs.splice(tabs.indexOf(a) + (side === 'start' ? 0 : 1), 0, b);
      tabs = tabs.filter(function(x) { return x.pin; }).concat(tabs.filter(function(x) { return !x.pin; }));
    }
    function sideOf(t) { return tabs.indexOf(t) < tabs.indexOf(mateOf(t)) ? 'start' : 'end'; }
    // The chosen page with another tab beside it.
    function splitTab(t) {
      var a = open(active);
      pair(a, t, mateOf(a) && mateOf(a) !== t ? sideOf(mateOf(a)) : 'end');
      bring(t, true);
    }
    // The chosen page with a page of the panel beside it, which goes in the
    // side that is there when it has nothing to lose.
    function splitWith(url, opts) {
      var a = open(active), m = mateOf(a);
      if (!roomy()) { add(url, opts); return; }
      if (panes.length > 1 && m && !m.dirty) { go(m, url); return; }
      var t = make(url, opts.title, opts.nav);
      t.fresh = !!opts.fresh;
      tabs.push(t);
      pair(a, t, m ? sideOf(m) : 'end');
      trim();
      bring(opts.fresh ? t : a, true);
    }
    function swapSides() {
      var t = open(active), m = mateOf(t), i = tabs.indexOf(t), j = tabs.indexOf(m);
      tabs[i] = m;
      tabs[j] = t;
      t.part = m.part = 1 - t.part;
      save();
      draw();
    }
    function separate() {
      unpair(open(active));
      bring(open(active), false);
    }
    // A page in a pane, or in the window when that is the tab's side.
    function go(t, url, replace) {
      var w = t.frame && t.frame.contentWindow, u = new URL(url, location.href);
      if (!t.frame) { if (boosted()) Filament.boost.visit(u); else location.assign(u.href); return; }
      t.loading = true;
      t.scroll = [0, 0];
      if (w.Filament && w.Filament.boost.enabled) w.Filament.boost.visit(new w.URL(u.href), { push: !replace });
      else if (replace) w.location.replace(u.href);
      else w.location.assign(u.href);
      draw();
    }

    function scrollIn(t) { try { return [t.frame.contentWindow.scrollX, t.frame.contentWindow.scrollY]; } catch (e) { return t.scroll; } }
    function scrolled() { return docPane ? [docPane.scrollLeft, docPane.scrollTop] : [window.scrollX, window.scrollY]; }
    function scrollTo(at) { (docPane || window).scrollTo(at[0], at[1]); }

    function giveFrame(t) {
      var f = t.frame = el('iframe', 'gf-pane', { title: t.title, 'data-split': t.id });
      t.loading = true;
      f.addEventListener('load', function() { frameLoaded(t, f); });
      f.src = t.url;
      document.body.appendChild(f);
    }
    function dropFrame(t) {
      if (t && t.frame) { t.frame.remove(); t.frame = null; t.loading = false; }
    }
    // What came is not a page of the panel: the window goes there, as it
    // does without a split. A page that may not be in a frame gets the
    // window's page.
    function frameLoaded(t, f) {
      if (t.frame !== f) return;
      var at = null;
      try { at = f.contentDocument.querySelector('.filament-shell') ? '' : f.contentWindow.location.href; } catch (e) {}
      if (at === '') return;
      if (at && at !== 'about:blank') { save(); location.assign(at); return; }
      if (at) return;
      var shownNow = inPane(t);
      unpair(t);
      t.dirty = false;
      dropFrame(t);
      Filament.notify({ type: 'warning', title: phrase('This page cannot be shown in split view') });
      if (shownNow) bring(open(active), false); else { save(); draw(); }
    }
    // The window's own page as a side.
    function setPane(main) {
      if (docPane === main) return;
      var at = scrolled(), was = docPane;
      docPane = main;
      if (was) { was.classList.remove('gf-pane', 'gf-pane-active'); was.removeAttribute('style'); }
      document.documentElement.classList.toggle('gf-split-page', !!main);
      if (main) main.classList.add('gf-pane');
      return at;
    }

    // Which pages are in panes, and where. Called on every change.
    function layout() {
      var t = open(active), root = document.documentElement;
      if (!t || host) return;
      tabs.slice().forEach(function(x) { // a pair stays together, whatever was put in the row
        var m = mateOf(x), i = tabs.indexOf(x), j = tabs.indexOf(m);
        if (m && j > i + 1) { tabs.splice(j, 1); tabs.splice(i + 1, 0, m); }
      });
      var m = roomy() ? mateOf(t) : null, now;
      if (m) now = sideOf(t) === 'start' ? [t, m] : [m, t];
      else if (t.frame && (t.dirty || mateOf(t))) now = [t];
      else if (shown !== active) return; // its page is on the way, and what is on screen stays
      else now = [];
      panes = now;
      now.forEach(function(x) {
        if (x.frame || waits(x) || (x.id === own && x.id === shown)) return;
        if (x.id === shown) { x.scroll = scrolled(); shown = ''; if (target === x.id) target = ''; }
        x.dom = null;
        giveFrame(x);
      });
      root.classList.toggle('gf-split', now.length > 0);
      own = (now.filter(function(x) { return !x.frame; })[0] || {}).id || '';
      var at = setPane(own ? mainOf().querySelector('.filament-content') : null);
      place();
      if (at) scrollTo(at);
      now.forEach(function(x) {
        var box = x.frame || docPane;
        if (!box) return; // still being read
        box.classList.toggle('gf-pane-active', x === t && now.length > 1);
        if (x.frame) x.frame.title = x.title;
      });
      // frames that wait: those of the pairs used last
      var spare = tabs.concat(closed).filter(function(x) { return x.frame && now.indexOf(x) < 0 && !x.dirty; }).sort(function(a, b) { return b.used - a.used; });
      spare.forEach(function(x, i) {
        x.frame.style.visibility = 'hidden';
        if (x.mate && i < 4) return;
        if (!x.loading) x.scroll = scrollIn(x);
        dropFrame(x);
      });
      tabs.concat(closed).forEach(function(x) { if (x.frame && now.indexOf(x) < 0) x.frame.style.visibility = 'hidden'; });
      front(t, now.length > 0);
      if (window.ResizeObserver && watched !== mainOf()) {
        if (watch) watch.disconnect();
        watched = mainOf();
        watch = new ResizeObserver(relayout);
        if (watched) watch.observe(watched);
      }
      drawn = roomy() + ':' + now.length;
    }
    // The window or the menu changed its size.
    function relayout() {
      if (!on()) return;
      var t = open(active);
      if (roomy() + ':' + (roomy() && mateOf(t) ? 2 : Math.min(panes.length, 1)) !== drawn) draw(); else place();
    }
    function place() {
      var a = panes.length && area();
      if (!a) { if (divider) divider.hidden = true; return; }
      var two = panes.length > 1, free = a.width - (two ? GAP : 0), first = free;
      if (two) first = Math.round(Math.max(MIN, Math.min(free - MIN, free * panes[0].part)));
      panes.forEach(function(x, i) {
        var box = x.frame || docPane, width = i ? free - first : first;
        if (!box) return;
        var left = i ? first + GAP : 0;
        if (rtl()) left = a.width - left - width;
        box.style.left = a.left + left + 'px';
        box.style.top = a.top + 'px';
        box.style.width = width + 'px';
        box.style.height = a.height + 'px';
        box.style.visibility = 'visible';
      });
      if (!divider) {
        divider = el('div', 'gf-split-bar', { 'data-split': '', role: 'separator', tabindex: '0', 'aria-orientation': 'vertical', 'aria-valuemin': '0', 'aria-valuemax': '100' });
        divider.addEventListener('pointerdown', dragDivider);
        divider.addEventListener('dblclick', function() { setPart(0.5); save(); });
        divider.addEventListener('keydown', function(e) {
          var by = { ArrowLeft: -0.03, ArrowRight: 0.03 }[e.key];
          if (by) setPart(panes[0].part + (rtl() ? -by : by));
          else if (e.key === 'Home') setPart(0);
          else if (e.key === 'End') setPart(1);
          else if (e.key === 'Enter') setPart(0.5);
          else return;
          e.preventDefault();
          save();
        });
      }
      if (!divider.isConnected) document.body.appendChild(divider);
      divider.hidden = !two;
      if (!two) return;
      divider.setAttribute('aria-label', word('Width of the two pages'));
      divider.setAttribute('aria-valuenow', Math.round(first / free * 100));
      divider.style.left = a.left + (rtl() ? a.width - first - GAP : first) + 'px';
      divider.style.top = a.top + 'px';
      divider.style.width = GAP + 'px';
      divider.style.height = a.height + 'px';
    }
    function setPart(part) {
      var free = area().width - GAP, least = MIN / free;
      panes[0].part = panes[1].part = Math.max(least, Math.min(1 - least, part));
      place();
    }
    function dragDivider(e) {
      if (e.button !== 0) return;
      e.preventDefault();
      divider.focus({ preventScroll: true });
      divider.setPointerCapture(e.pointerId);
      hold(true);
      function move(ev) {
        var a = area(), x = ev.clientX - a.left - GAP / 2, free = a.width - GAP;
        setPart((rtl() ? free - x : x) / free);
      }
      function end() {
        divider.removeEventListener('pointermove', move);
        hold(false);
        save();
      }
      divider.addEventListener('pointermove', move);
      divider.addEventListener('lostpointercapture', end, { once: true });
    }
    // While something is dragged, the pages in the frames let it pass.
    function hold(on) { document.documentElement.classList.toggle('gf-split-hold', on); }

    // The window around the panes is as if it had the chosen page.
    function front(t, inPanes) {
      var k = inPanes ? [t.id, t.nav, t.title, t.docTitle].join('|') : '';
      if (k === fronted) return;
      fronted = k;
      if (t.docTitle) document.title = t.docTitle;
      var bar = document.querySelector('.filament-topbar-title');
      if (bar && t.title) bar.textContent = t.title;
      markNav(t);
    }

    // A tab dragged over the page: the side it would go to.
    function dropSide(t, e) {
      var a = roomy() && area(), x = open(active);
      if (!a || !t || e.clientY < a.top + 30 || (t === x && !mateOf(t))) return '';
      var left = e.clientX < a.left + a.width / 2, side = left !== rtl() ? 'start' : 'end';
      return canPair(partner(t, side), t) ? side : '';
    }
    // Which page stays when the tab is dropped on that side.
    function partner(t, side) {
      var x = open(active), m = mateOf(x);
      if (!m) return x;
      if (t === x) return m;
      if (t === m) return x;
      return sideOf(x) === side ? m : x;
    }
    function dropOn(t, side) {
      pair(partner(t, side), t, side);
      if (t.id === active || inPane(t)) { save(); draw(); } else bring(t, true);
    }
    function showDrop(side) {
      if (!dropBox) { if (!side) return; dropBox = el('div', 'gf-split-drop', { 'data-split': '' }); }
      if (!side) { dropBox.remove(); return; }
      var a = area(), half = (a.width - GAP) / 2, left = (side === 'start') !== rtl();
      dropBox.style.left = a.left + (left ? 0 : half + GAP) + 'px';
      dropBox.style.top = a.top + 'px';
      dropBox.style.width = half + 'px';
      dropBox.style.height = a.height + 'px';
      document.body.appendChild(dropBox);
    }

    // A link outside the pages (the menu, the top bar, the search): it opens
    // in the chosen side. True when that is done.
    function paneLink(a, e) {
      var t = open(active), m = panes.length > 1 ? mateOf(t) : null;
      if (docPane && docPane.contains(a)) return false;
      if (/\/(locale|tenant)\/switch$/.test(a.pathname)) { e.preventDefault(); location.assign(a.href); return true; } // for all of the window
      var url = a.getAttribute('href'), menu = a.classList.contains('nav-link') && a.closest('#filament-sidebar');
      if (menu && !(t.nav === url || t.fresh)) {
        if (m && m.nav === url) { e.preventDefault(); Filament.sidebar.close(); activate(m.id); return true; }
        if (!m || t.dirty) return false; // a tab of its own
      }
      if (!t.frame) return !!m; // the window's page is the side: the link goes there by itself
      e.preventDefault();
      Filament.sidebar.close();
      Filament.spotlight.close();
      Filament.closeNotificationDrawer();
      document.querySelectorAll('.filament-topbar details[open]').forEach(function(d) { d.open = false; });
      go(t, url);
      return true;
    }

    // Pages on screen that are older than the last save load again.
    function freshen() {
      panes.forEach(function(t) {
        if (t.seen === writes || t.dirty || t.loading) return;
        if (!t.frame) { if (shown === t.id) refresh(t); return; }
        try { t.frame.contentWindow.Filament.tabs._refresh(); } catch (e) {}
      });
    }

    // ---- what the pages in the frames say
    function tabOf(win) { return tabs.concat(closed).filter(function(t) { return t.frame && t.frame.contentWindow === win; })[0]; }
    function paneArrived(win, post, failed) {
      var t = tabOf(win);
      if (!t) return;
      if ((post || t.sent) && !failed) writes++;
      var first = t.loading && !t.sent, at = t.scroll;
      t.loading = t.sent = false;
      describe(t, win.document, win.location, failed);
      if (t.id === active) address(false);
      save();
      draw();
      if (first && (at[0] || at[1])) win.scrollTo(at[0], at[1]);
      freshen();
    }
    function paneSays(win, what) {
      var t = tabOf(win);
      if (!t) return false;
      if (what === 'here') {
        if (pop) closeMenu();
        document.querySelectorAll('.filament-topbar details[open]').forEach(function(d) { d.open = false; });
        if (t.id !== active) activate(t.id);
      } else if (what === 'typed' && !t.dirty) { t.dirty = true; draw(); }
      else if (what === 'sent') t.sent = true;
      else if (what === 'changed') { writes++; t.seen = writes; freshen(); }
      return t.dirty;
    }
    // Typing in a form that is sent with a button.
    function typing(e) {
      var f = e.target && e.target.form;
      return e.isTrusted && f && (f.getAttribute('method') || '').toLowerCase() === 'post' && f.closest('.filament-content') && !e.target.closest('.filament-table-root');
    }
    // Filament.tabs of a page that is in a frame.
    function paneSide() {
      function say(what) { return host._says(window, what); }
      ['pointerdown', 'keydown'].forEach(function(type) { document.addEventListener(type, function() { say('here'); }, true); });
      ['input', 'change'].forEach(function(type) { document.addEventListener(type, function(e) { if (typing(e)) say('typed'); }); });
      document.addEventListener('submit', function(e) {
        if (!e.defaultPrevented && !Filament.boost.enabled && (e.target.getAttribute('method') || '').toLowerCase() === 'post') say('sent');
      });
      document.addEventListener('click', function(e) {
        var a = e.target.closest && e.target.closest('a[href]');
        if (!a || e.defaultPrevented || e.button !== 0 || e.altKey) return;
        if (e.metaKey || e.ctrlKey) { a = panelLink(e); if (a) aside(a, e); return; }
        var target = a.getAttribute('target');
        if (e.shiftKey || (target && target !== '_self') || a.hasAttribute('download')) return;
        // another site, and signing out, are for the whole window
        if (/^https?:$/.test(a.protocol) && (a.origin !== location.origin || /\/logout$/.test(a.pathname))) { e.preventDefault(); window.parent.location.assign(a.href); }
      });
      document.addEventListener('auxclick', function(e) {
        var a = e.button === 1 && !e.defaultPrevented ? panelLink(e) : null;
        if (a) aside(a, e);
      });
      var told = false;
      document.addEventListener('DOMContentLoaded', function() { if (!told && document.querySelector('.filament-shell')) { told = true; host._pane(window); } });
      return {
        init: function() { home = (strip() && strip().getAttribute('data-home')) || '/'; },
        overview: function() { host.overview(); },
        open: function(url, opts) { host.open(new URL(url, location.href).href, opts); },
        split: function(url, opts) { host.split(new URL(url, location.href).href, opts); },
        changed: function() { say('changed'); },
        holds: function() { return false; },
        _on: function() { return false; }, _back: function() { return false; }, _park: park, _scrolled: scrolled, _scrollTo: scrollTo,
        _arrive: function(url, post, failed) {
          // the address is in the history by now, or will not be
          host._pane(window, post, failed);
        },
        _refresh: function() {
          function may() { return !say('') && idle() && !document.querySelector('dialog[open], .row-select-checkbox:checked'); }
          if (Filament.boost.enabled ? Filament.boost.busy() : document.readyState !== 'complete') return;
          if (!may()) return;
          if (Filament.boost.enabled) Filament.boost.visit(new URL(location.href), { push: false, quiet: may });
          else location.reload();
        }
      };
    }

    // ---- drawing
    function el(tag, cls, attrs) {
      var n = document.createElement(tag);
      if (cls) n.className = cls;
      Object.keys(attrs || {}).forEach(function(k) { n.setAttribute(k, attrs[k]); });
      return n;
    }
    function builtIn(name) {
      var box = document.getElementById('filament-tab-icons'), svg = box && box.content.querySelector('.gf-ti-' + name);
      return svg ? svg.cloneNode(true) : el('span');
    }
    function iconOf(t) {
      var svg = null;
      if (t.nav) document.querySelectorAll('#filament-sidebar a.nav-link[href]').forEach(function(a) { if (!svg && a.getAttribute('href') === t.nav) svg = a.querySelector('svg'); });
      return svg ? svg.cloneNode(true) : builtIn('page');
    }
    function closeButton(t) {
      var b = el('button', 'gf-btab-close', { type: 'button', 'aria-label': word('Close tab') + ': ' + t.title, title: word('Close tab') });
      b.appendChild(builtIn('close'));
      return b;
    }
    // The only tab, on the home page: closing it would open the same again.
    function lastOne(t) { return tabs.length === 1 && new URL(t.url, location.href).pathname.replace(/\/+$/, '') === base(); }
    function draw() {
      var bar = strip();
      if (!bar || key === null || (pressed && pressed.moved)) return;
      layout();
      var focused = bar.contains(document.activeElement) && document.activeElement.closest('[data-tab]');
      var list = el('ul', 'gf-btab-list');
      tabs.forEach(function(t) {
        var now = t.id === active, m = mateOf(t), wait = inPane(t) && t.frame ? t.loading : now && shown !== active;
        var li = el('li', 'gf-btab' + (now ? ' gf-btab-active' : inPane(t) ? ' gf-btab-beside' : '') + (m ? tabs.indexOf(m) > tabs.indexOf(t) ? ' gf-btab-first' : ' gf-btab-second' : '') + (t.pin ? ' gf-btab-pinned' : '') + (t.dirty ? ' gf-btab-dirty' : '') + (wait ? ' gf-btab-busy' : ''), { 'data-tab': t.id });
        var a = el('a', '', { href: t.url, title: t.title + (m ? ' (' + word('Split view') + ': ' + m.title + ')' : '') + (t.dirty ? ' (' + word('Not saved yet') + ')' : ''), draggable: 'false', 'data-no-boost': '' });
        if (now) a.setAttribute('aria-current', 'page');
        var name = el('span', 'gf-btab-name');
        name.textContent = t.title;
        a.appendChild(iconOf(t));
        a.appendChild(name);
        li.appendChild(a);
        if (!t.pin && !lastOne(t)) li.appendChild(closeButton(t));
        list.appendChild(li);
      });
      var plus = el('button', 'gf-btab-new', { type: 'button', title: word('New tab'), 'aria-label': word('New tab') });
      plus.appendChild(builtIn('add'));
      bar.replaceChildren(list, plus);
      if (roomy()) {
        var split = el('button', 'gf-btab-split', { type: 'button', title: word('Split view'), 'aria-label': word('Split view'), 'aria-haspopup': 'menu', 'aria-pressed': String(panes.length > 1) });
        split.appendChild(builtIn('split'));
        bar.appendChild(split);
      }
      // as wide as its tabs would like to be; they shrink together from there
      list.style.flexBasis = tabs.reduce(function(sum, t) { return sum + (t.pin ? 44 : 232); }, 20) + 'px';
      list.addEventListener('scroll', function() { stripLeft = list.scrollLeft; }, { passive: true });
      list.scrollLeft = stripLeft;
      if (lastActive !== active) { lastActive = active; showTab(list); }
      if (focused) focusTab(focused.getAttribute('data-tab'));
      document.querySelectorAll('.filament-tabs-count span').forEach(function(n) { n.textContent = tabs.length > 99 ? '99+' : tabs.length; });
      var cards = document.getElementById('filament-tabs-overview');
      if (cards && cards.open) fillOverview(cards);
    }
    function showTab(list) {
      var li = list.querySelector('.gf-btab-active');
      if (!li) return;
      var a = li.getBoundingClientRect(), b = list.getBoundingClientRect();
      if (a.left < b.left) list.scrollLeft -= b.left - a.left; else if (a.right > b.right) list.scrollLeft += a.right - b.right;
    }
    function focusTab(id) {
      var a = strip() && strip().querySelector('[data-tab="' + id + '"] a');
      if (a) a.focus({ preventScroll: false });
    }

    // ---- the menus of a tab and of the split button
    var pop = null;
    function closeMenu(refocus) {
      if (!pop) return;
      var was = pop;
      pop = null;
      was.box.remove();
      if (refocus) was.back();
    }
    // fill(item, line, head) puts the entries in; x and y are where it opens.
    function showMenu(label, x, y, back, fill) {
      closeMenu();
      var box = el('div', 'filament-menu gf-btab-menu', { role: 'menu', 'aria-label': label });
      fill(function(text, run, off, icon) {
        var b = el('button', '', { type: 'button', role: 'menuitem' });
        if (icon) b.appendChild(icon);
        var name = el('span');
        name.textContent = text;
        b.appendChild(name);
        b.disabled = !!off;
        b.addEventListener('click', function() { closeMenu(true); run(); });
        box.appendChild(b);
      }, function() { box.appendChild(el('hr')); }, function(text) {
        var h = el('p', 'gf-btab-menu-head', { role: 'presentation' });
        h.textContent = text;
        box.appendChild(h);
      });
      document.body.appendChild(box);
      var r = box.getBoundingClientRect();
      box.style.left = Math.max(8, Math.min(rtl() ? x - r.width : x, window.innerWidth - r.width - 8)) + 'px';
      box.style.top = Math.max(8, Math.min(y, window.innerHeight - r.height - 8)) + 'px';
      pop = { box: box, back: back };
      var first = box.querySelector('button:not(:disabled)');
      if (first) first.focus();
    }
    function openMenu(t, x, y) {
      var at = tabs.indexOf(t);
      showMenu(t.title, x, y, function() { focusTab(t.id); }, function(item, line) {
        item(word('Reload tab'), function() { reload(t); });
        item(word('Duplicate tab'), function() { add(t.url, { title: t.title, nav: t.nav, beside: true }); });
        item(t.pin ? word('Unpin tab') : word('Pin tab'), function() { pin(t); });
        if (roomy()) {
          line();
          if (inPane(t) && mateOf(t)) {
            item(word('Swap sides'), swapSides);
            item(word('Separate split view'), separate);
          } else if (t.id === active) item(word('Open in split view'), splitHome);
          else item(word('Open in split view'), function() { splitTab(t); }, !canPair(open(active), t));
        }
        line();
        item(word('Close tab'), function() { close(t.id); }, lastOne(t));
        item(word('Close other tabs'), function() { closeMany(function(x) { return x !== t; }); }, !tabs.some(function(x) { return x !== t && !x.pin; }));
        item(word('Close the tabs after it'), function() { closeMany(function(x) { return tabs.indexOf(x) > tabs.indexOf(t); }); }, !tabs.some(function(x, i) { return i > at && !x.pin; }));
        item(word('Reopen closed tab'), reopen, !closed.length);
      });
    }
    function splitHome() { splitWith(home, { title: word('New tab'), nav: home, fresh: true }); }
    function splitMenu(button) {
      var r = button.getBoundingClientRect(), two = panes.length > 1;
      showMenu(word('Split view'), rtl() ? r.right : r.left, r.bottom + 4, function() { var b = strip() && strip().querySelector('.gf-btab-split'); if (b) b.focus(); }, function(item, line, head) {
        if (two) {
          var left = panes[rtl() ? 1 : 0], right = panes[rtl() ? 0 : 1];
          item(word('Swap sides'), swapSides);
          item(word('Separate split view'), separate);
          line();
          item(word('Close the left page'), function() { close(left.id); });
          item(word('Close the right page'), function() { close(right.id); });
          return;
        }
        var a = open(active);
        head(word('Open beside this page'));
        item(word('New tab'), splitHome, false, builtIn('add'));
        tabs.forEach(function(t) { if (t !== a) item(t.title, function() { splitTab(t); }, !canPair(a, t), iconOf(t)); });
      });
    }

    // ---- phones: every tab as a card
    function overview() {
      if (!on()) return;
      var d = document.getElementById('filament-tabs-overview');
      if (!d) {
        d = el('dialog', 'gf-btabs-overview', { id: 'filament-tabs-overview', 'aria-label': word('Open tabs') });
        document.body.appendChild(d);
      }
      fillOverview(d);
      if (!d.open) d.showModal();
      var now = d.querySelector('.gf-btab-active');
      if (now) { now.scrollIntoView({ block: 'nearest' }); now.querySelector('a').focus(); }
    }
    function fillOverview(d) {
      var head = el('header'), title = el('h2'), done = el('button', 'filament-icon-btn', { type: 'button', 'aria-label': word('Close'), 'data-done': '' });
      title.textContent = word('{count} open tabs', { count: tabs.length });
      done.appendChild(builtIn('close'));
      head.appendChild(title);
      head.appendChild(done);
      var list = el('ul');
      tabs.forEach(function(t) {
        var li = el('li', 'gf-btab-card' + (t.id === active ? ' gf-btab-active' : '') + (t.dirty ? ' gf-btab-dirty' : ''), { 'data-tab': t.id });
        var a = el('a', '', { href: t.url, 'data-no-boost': '' }), top = el('span', 'gf-btab-card-top'), name = el('span', 'gf-btab-name'), big = el('span', 'gf-btab-card-page');
        if (t.id === active) a.setAttribute('aria-current', 'page');
        name.textContent = t.title;
        top.appendChild(iconOf(t));
        top.appendChild(name);
        big.appendChild(iconOf(t));
        a.appendChild(top);
        a.appendChild(big);
        li.appendChild(a);
        if (!lastOne(t)) li.appendChild(closeButton(t));
        list.appendChild(li);
      });
      var foot = el('footer'), plus = el('button', 'btn btn-primary gf-btab-new', { type: 'button' });
      plus.appendChild(builtIn('add'));
      plus.appendChild(document.createTextNode(word('New tab')));
      foot.appendChild(plus);
      var top0 = d.querySelector('ul') ? d.querySelector('ul').scrollTop : 0;
      d.replaceChildren(head, list, foot);
      list.scrollTop = top0;
    }
    function closeOverview() {
      var d = document.getElementById('filament-tabs-overview');
      if (d) d.remove();
    }

    // ---- listening
    if (host) return paneSide();
    function tabAt(e) {
      var li = e.target.closest && e.target.closest('.gf-btab[data-tab], .gf-btab-card[data-tab]');
      return li ? open(li.getAttribute('data-tab')) : null;
    }
    function panelLink(e) {
      var a = e.target.closest && e.target.closest('a[href]');
      if (!a || a.closest('[data-no-boost]') || a.hasAttribute('download') || !(on() || host)) return null;
      var target = a.getAttribute('target'), raw = a.getAttribute('href');
      if ((target && target !== '_self') || !raw || raw.charAt(0) === '#' || /^(mailto|tel|javascript):/i.test(raw)) return null;
      return isPanelPage(new URL(a.href, location.href), base()) ? a : null;
    }
    function aside(a, e) { // a link for a tab of its own, without going there
      e.preventDefault();
      var url = new URL(a.href, location.href), nav = a.classList.contains('nav-link') ? a.getAttribute('href') : (open(active) || {}).nav;
      var name = a.querySelector(':scope > span:not(.nav-badge)');
      var opts = { title: (name || a).textContent.trim().slice(0, 80) || a.title || url.pathname, nav: nav, background: true, beside: true };
      if (host) host[e.shiftKey ? 'split' : 'open'](url.href, opts);
      else if (e.shiftKey) splitWith(url.pathname + url.search + url.hash, opts);
      else add(url.pathname + url.search + url.hash, opts);
    }
    document.addEventListener('click', function(e) {
      if (e.defaultPrevented || !e.target.closest) return;
      if (pop && !pop.box.contains(e.target)) closeMenu();
      if (e.target.closest('[data-done]')) { closeOverview(); return; }
      var inTabs = e.target.closest('#filament-tabs, #filament-tabs-overview');
      if (inTabs) {
        var t = tabAt(e);
        if (e.target.closest('.gf-btab-split')) splitMenu(e.target.closest('.gf-btab-split'));
        else if (e.target.closest('.gf-btab-new')) { closeOverview(); fresh(); }
        else if (t && e.target.closest('.gf-btab-close')) close(t.id);
        else if (t && !(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)) {
          e.preventDefault();
          closeOverview();
          if (!pressed || !pressed.moved) activate(t.id);
        }
        return;
      }
      var out = e.target.closest('a[href]');
      if (out && /\/logout$/.test(out.pathname)) { forget(); return; }
      if (e.button !== 0 || e.altKey || (e.shiftKey && !(e.metaKey || e.ctrlKey))) return;
      var a = panelLink(e);
      if (!a) return;
      if (e.metaKey || e.ctrlKey) { aside(a, e); return; }
      if (panes.length && paneLink(a, e)) return;
      if (!a.classList.contains('nav-link') || !a.closest('#filament-sidebar') || (Filament.boost.enabled && Filament.boost.walking())) return;
      // the menu: to the screen's tab, or a new one
      var nav = a.getAttribute('href'), cur = open(active), has = tabs.filter(function(t) { return t.nav === nav; });
      if (cur && (cur.nav === nav || cur.fresh)) return; // goes there in this tab
      e.preventDefault();
      Filament.sidebar.close();
      if (has.length) activate(has.sort(function(x, y) { return y.used - x.used; })[0].id);
      else add(nav, { title: a.querySelector(':scope > span').textContent.trim(), nav: nav });
    });
    document.addEventListener('auxclick', function(e) {
      if (e.button !== 1 || e.defaultPrevented) return;
      var t = tabAt(e);
      if (t) { e.preventDefault(); if (!t.pin && !lastOne(t)) close(t.id); return; }
      var a = panelLink(e);
      if (a) aside(a, e);
    });
    document.addEventListener('contextmenu', function(e) {
      var t = e.target.closest && e.target.closest('#filament-tabs') ? tabAt(e) : null;
      if (!t) return;
      e.preventDefault();
      var r = e.target.getBoundingClientRect(), byKey = !e.clientX && !e.clientY;
      openMenu(t, byKey ? r.left : e.clientX, byKey ? r.bottom : e.clientY);
    });
    document.addEventListener('keydown', function(e) {
      if (pop) {
        var all = Array.prototype.slice.call(pop.box.querySelectorAll('button:not(:disabled)')), i = all.indexOf(document.activeElement);
        if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); closeMenu(true); }
        else if (e.key === 'ArrowDown') { e.preventDefault(); all[(i + 1) % all.length].focus(); }
        else if (e.key === 'ArrowUp') { e.preventDefault(); all[(i - 1 + all.length) % all.length].focus(); }
        return;
      }
      var t = e.target.closest && e.target.closest('#filament-tabs') && !e.ctrlKey && !e.metaKey && !e.altKey ? tabAt(e) : null;
      if (!t) return;
      var at = tabs.indexOf(t), by = document.documentElement.dir === 'rtl' ? -1 : 1, to = null;
      if (e.key === 'ArrowRight') to = tabs[(at + by + tabs.length) % tabs.length];
      else if (e.key === 'ArrowLeft') to = tabs[(at - by + tabs.length) % tabs.length];
      else if (e.key === 'Home') to = tabs[0];
      else if (e.key === 'End') to = tabs[tabs.length - 1];
      else if (e.key === 'Delete' && !t.pin && !lastOne(t)) { e.preventDefault(); close(t.id); return; }
      if (to) { e.preventDefault(); focusTab(to.id); }
    });
    // Dragging puts a tab elsewhere in the row.
    document.addEventListener('pointerdown', function(e) {
      if (pressed) pressed = null;
      if (e.button !== 0 || e.pointerType === 'touch' || !e.target.closest || !e.target.closest('#filament-tabs .gf-btab > a')) return;
      pressed = { li: e.target.closest('.gf-btab'), x: e.clientX, y: e.clientY, moved: false };
    });
    document.addEventListener('pointermove', function(e) {
      if (!pressed || !e.buttons || !pressed.li.isConnected) return;
      if (!pressed.moved && Math.abs(e.clientX - pressed.x) < 6 && Math.abs(e.clientY - pressed.y) < 12) return;
      if (!pressed.moved) hold(true);
      pressed.moved = true;
      var li = pressed.li;
      pressed.side = dropSide(open(li.getAttribute('data-tab')), e);
      showDrop(pressed.side);
      if (pressed.side) return;
      li.classList.add('gf-btab-dragged');
      Array.prototype.some.call(li.parentNode.children, function(other) {
        if (other === li || other.classList.contains('gf-btab-pinned') !== li.classList.contains('gf-btab-pinned')) return false;
        var r = other.getBoundingClientRect(), mine = li.getBoundingClientRect();
        if (e.clientX < r.left || e.clientX > r.right) return false;
        // past its middle, seen from where the tab is
        if (mine.left < r.left ? e.clientX < r.left + r.width / 2 : e.clientX > r.left + r.width / 2) return true;
        if (li.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING) other.after(li); else other.before(li);
        return true;
      });
    });
    document.addEventListener('pointerup', function() {
      if (!pressed || !pressed.moved) return;
      var order = Array.prototype.map.call(pressed.li.parentNode.children, function(li) { return li.getAttribute('data-tab'); });
      tabs.sort(function(a, b) { return order.indexOf(a.id) - order.indexOf(b.id); });
      var was = pressed, t = open(was.li.getAttribute('data-tab'));
      together(t);
      hold(false);
      showDrop('');
      setTimeout(function() { // after the click that ends the drag
        if (pressed === was) pressed = null;
        if (was.side) dropOn(t, was.side); else { save(); draw(); }
      }, 0);
    });
    document.addEventListener('pointercancel', function() { hold(false); showDrop(''); });
    // The wheel moves a row that is wider than the window.
    document.addEventListener('wheel', function(e) {
      var list = e.target.closest && e.target.closest('.gf-btab-list');
      if (!list || list.scrollWidth <= list.clientWidth || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
      e.preventDefault();
      list.scrollLeft += document.documentElement.dir === 'rtl' ? -e.deltaY : e.deltaY;
    }, { passive: false });
    // Phones: a swipe over the top bar goes to the tab beside this one.
    var touch = null;
    document.addEventListener('touchstart', function(e) {
      touch = on() && window.innerWidth <= 640 && e.touches.length === 1 && e.target.closest && e.target.closest('.filament-topbar') && !e.target.closest('.filament-menu')
        ? [e.touches[0].clientX, e.touches[0].clientY] : null;
    }, { passive: true });
    document.addEventListener('touchend', function(e) {
      if (!touch) return;
      var dx = e.changedTouches[0].clientX - touch[0], dy = e.changedTouches[0].clientY - touch[1];
      touch = null;
      if (Math.abs(dx) < 60 || Math.abs(dy) > 40) return;
      step((dx < 0 ? 1 : -1) * (document.documentElement.dir === 'rtl' ? -1 : 1));
    }, { passive: true });
    // A form that people typed in, and did not send yet.
    function typed(e) {
      var t = on() && shown === target ? open(target) : null;
      if (!t || t.dirty || !typing(e)) return;
      t.dirty = true;
      draw();
    }
    document.addEventListener('input', typed);
    document.addEventListener('change', typed);
    // Work in the side that is the window's own page.
    ['pointerdown', 'keydown'].forEach(function(type) {
      document.addEventListener(type, function(e) {
        if (docPane && shown !== active && docPane.contains(e.target)) activate(shown);
      }, true);
    });
    window.addEventListener('resize', function() { if (on()) relayout(); });
    // Signing out, from the confirmation or (in the click above) the menu.
    document.addEventListener('submit', function(e) {
      if (/\/logout$/.test((e.target.getAttribute && e.target.getAttribute('action')) || '')) forget();
    });
    document.addEventListener('DOMContentLoaded', function() {
      init();
      if (on() && !ready) { mark(); arrive(new URL(location.href)); }
      if (on()) address(false);
    });
    window.addEventListener('pagehide', function() { if (on()) { rememberScroll(); save(); } });

    return {
      init: init, overview: overview,
      // Opens a page of the panel in a tab of its own.
      open: function(url, opts) {
        var u = new URL(url, location.href);
        if (!on() || !isPanelPage(u, base())) { location.assign(u.href); return; }
        opts = opts || {};
        add(u.pathname + u.search + u.hash, { title: opts.title || u.pathname, nav: opts.nav, background: !!opts.background, beside: true });
      },
      // Records were changed without a page load: the other tabs refresh
      // when they are opened next.
      changed: function() { writes++; var t = open(target); if (t) t.seen = writes; freshen(); },
      // Opens a page of the panel beside the one on screen.
      split: function(url, opts) {
        var u = new URL(url, location.href);
        if (!on() || !isPanelPage(u, base())) { location.assign(u.href); return; }
        splitWith(u.pathname + u.search + u.hash, Object.assign({ title: u.pathname }, opts));
      },
      holds: holds,
      _on: on, _park: park, _arrive: arrive, _back: back, _active: function() { return target; },
      _scrolled: scrolled, _scrollTo: scrollTo, _pane: paneArrived, _says: paneSays
    };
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
    var bar = null, barTimer = null, inflight = null, seq = 0, busy = false;

    function inPanel(url) { return isPanelPage(url, base); }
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
      if (post) { Filament.notify({ type: 'danger', title: phrase('Request failed'), body: phrase('Check your connection and try again.') }); return; }
      location.assign(url);
    }
    function saveScroll() {
      try { history.replaceState(Object.assign({}, history.state, { fbScroll: Filament.tabs._scrolled() }), ''); } catch (err) {}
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

      var newTitle = doc.title, newClass = doc.body.className;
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

      // body: everything except notifications created at runtime and the
      // help chat, whose widget.js binds its element once (kept, the chat
      // stays open and connected across pages)
      var keep = document.getElementById('filament-notifications');
      var chat = document.getElementById('gl-support');
      Filament.tabs._park(); // takes the page out, and keeps it for its tab
      document.title = newTitle;
      document.body.className = newClass;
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
      Filament.tabs._scrollTo([0, 0]);
    }

    // visit(url, opts): opts.method, opts.body, opts.contentType, opts.push,
    // opts.scroll, and opts.quiet for a refresh nobody asked for: a function
    // that says whether the answer may still be shown. It shows no progress,
    // moves nothing, and a failure changes nothing.
    function visit(url, opts) {
      opts = opts || {};
      var post = opts.method && opts.method !== 'GET';
      var my = ++seq;
      if (inflight) inflight.abort();
      inflight = window.AbortController ? new AbortController() : null;
      busy = !opts.quiet;
      if (!opts.quiet) progress(true);
      var headers = { 'X-Filament-Boost': '1', 'Accept': 'text/html,application/xhtml+xml' };
      if (opts.contentType) headers['Content-Type'] = opts.contentType;
      return fetch(url.href, {
        method: opts.method || 'GET', body: opts.body, headers: headers,
        credentials: 'same-origin', signal: inflight ? inflight.signal : undefined
      }).then(function(res) {
        if (my !== seq) return;
        busy = false;
        var final = new URL(res.url || url.href, location.href);
        if (!final.hash) final.hash = url.hash; // fetch drops the fragment
        var type = (res.headers.get('Content-Type') || '').toLowerCase();
        var disp = res.headers.get('Content-Disposition') || '';
        if (opts.quiet && (!res.ok || res.redirected || type.indexOf('text/html') < 0)) return;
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
          if (my !== seq || (opts.quiet && !opts.quiet())) return;
          var at = opts.quiet ? Filament.tabs._scrolled() : opts.scroll;
          var doc = new DOMParser().parseFromString(text, 'text/html');
          if (!swap(doc)) {
            if (post) { document.open(); document.write(text); document.close(); return; }
            return hard(final.href, false);
          }
          if (opts.push !== false) history.pushState(Filament.tabs._on() ? { fb: 1, tab: Filament.tabs._active() } : { fb: 1 }, '', final.pathname + final.search + final.hash);
          Filament.tabs._arrive(final, post, post && !res.ok);
          if (at) Filament.tabs._scrollTo(at); else scrollTo(final);
          progress(false);
          document.dispatchEvent(new CustomEvent('filament:navigate', { detail: { url: final.href } }));
        });
      }).catch(function(err) {
        if ((err && err.name === 'AbortError') || opts.quiet) return;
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
      if (Filament.tabs._back(st)) return;
      visit(new URL(location.href), { push: false, scroll: st.fbScroll || [0, 0] });
    });

    // Another tab is chosen: what was on its way is not wanted any more.
    function leave() { saveScroll(); seq++; busy = false; if (inflight) inflight.abort(); progress(false); }

    Filament.boost = { enabled: true, visit: visit, walking: walking, leave: leave, busy: function() { return busy; } };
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
    box.closest('.refined-pop, .gf-colf-pop').querySelectorAll('.refined-option').forEach(function(o) {
      o.style.display = !q || ((o.getAttribute('data-label') || '') + ' ' + o.textContent.toLowerCase()).indexOf(q) >= 0 ? '' : 'none';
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

  // Filters in the column headings (Table.ColumnFilters): a heading's button
  // opens its window under it; from the list of columns, which cards have in
  // place of headings, the window opens at the bottom of the screen.
  var colf = null; // { pop, btn, sheet }
  // From or To being taken from the table: the window steps aside until a
  // cell of the column is clicked.
  var picking = null; // { input, cells, bar, end }
  var PICK_ICON = '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="6"/><path d="M12 2v6M12 16v6M2 12h6M16 12h6"/></svg>';
  function pickCells(btn) { // [{ el, value }], those on the screen
    var out = [];
    if (colf.cells) out = colf.cells();
    else colf.btn.closest('.filament-table-root').querySelectorAll('td[data-raw]').forEach(function(td) {
      if (td.getAttribute('data-col') === colf.pop.getAttribute('data-colf-pop')) out.push({ el: td, value: td.getAttribute('data-raw') });
    });
    return out.filter(function(c) { return c.el.getClientRects().length > 0; });
  }
  function startPick(btn) {
    var label = btn.closest('label'), was = colf, search = btn.getAttribute('data-colf-pick') === 'search';
    if (was.before) was.before();
    var cells = pickCells(), bar = document.createElement('div'), words = document.createElement('span'), stop = document.createElement('button');
    bar.className = 'gf-pick-bar';
    words.setAttribute('role', 'status');
    words.textContent = cells.length ? (search ? word('Click a value in {column} to search for it', { column: colf.pop.querySelector('.gf-colf-head b').textContent })
      : word('Click a value in {column} for {field}', { column: colf.pop.querySelector('.gf-colf-head b').textContent, field: label.firstElementChild.textContent })) : word('No values here to choose from');
    stop.type = 'button';
    stop.className = 'btn btn-secondary btn-sm';
    stop.textContent = word('Cancel');
    bar.appendChild(words);
    bar.appendChild(stop);
    document.body.appendChild(bar);
    colf.pop.classList.add('gf-colf-away');
    cells.forEach(function(c) { c.el.classList.add('gf-pick'); c.el.tabIndex = 0; });
    picking = { input: label.querySelector('input'), cells: cells, bar: bar, search: search };
    (cells.length ? cells[0].el : stop).focus({ preventScroll: true });
  }
  function endPick(cell) {
    var was = picking;
    if (!was) return;
    picking = null;
    was.bar.remove();
    was.cells.forEach(function(c) { c.el.classList.remove('gf-pick'); c.el.removeAttribute('tabindex'); });
    if (!colf) return;
    colf.pop.classList.remove('gf-colf-away');
    if (cell) was.input.value = cell.value;
    if (cell && was.search) { was.input.form.requestSubmit(); return; }
    if (colf.after) colf.after();
    if (cell) was.input.dispatchEvent(new Event('input', { bubbles: true }));
    placeColumnFilter();
    was.input.focus({ preventScroll: true });
  }
  // Before anything else hears it: a row's link must not open meanwhile.
  function pickHears(e) {
    if (!picking) return;
    var key = e.type === 'keydown', cell = null;
    if (key && e.key !== 'Escape' && e.key !== 'Enter' && e.key !== ' ') return;
    if (key && e.key !== 'Escape' && picking.bar.contains(e.target)) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    if (e.type === 'click' || key && e.key !== 'Escape') cell = picking.cells.filter(function(c) { return c.el.contains(e.target); })[0];
    if (e.type === 'click' || cell || e.key === 'Escape') {
      if (e.type === 'click' && !cell && e.target.closest && e.target.closest('table')) return; // beside the column: try again
      endPick(cell);
    }
  }
  window.addEventListener('click', pickHears, true);
  window.addEventListener('keydown', pickHears, true);
  // Rows without a value have no from and to: the one undoes the other.
  document.addEventListener('input', function(e) {
    var pop = e.target.closest && e.target.closest('.gf-colf-pop'), is = pop && pop.querySelector('.gf-colf-is');
    if (!is) return;
    var none = is.querySelector('input[value="empty"]');
    if (e.target === none) pop.querySelectorAll('.gf-colf-range input').forEach(function(i) { i.value = ''; });
    else if (e.target.closest('.gf-colf-range') && e.target.value && none.checked) is.querySelector('input[value=""]').checked = true;
  });
  function placeColumnFilter() {
    if (!colf || colf.sheet || picking) return;
    var b = colf.btn.getBoundingClientRect(), pop = colf.pop, w = pop.offsetWidth, h = pop.offsetHeight, gap = 8;
    var wrap = colf.btn.closest('.filament-table-wrapper, .rp-table-wrap'), box = wrap && wrap.getBoundingClientRect();
    if (!colf.btn.isConnected || box && (b.right < box.left || b.left > box.right)) { closeColumnFilter(); return; } // scrolled away
    var left = document.documentElement.dir === 'rtl' ? b.right - w : b.left;
    pop.style.left = Math.max(gap, Math.min(left, document.documentElement.clientWidth - w - gap)) + 'px';
    pop.style.top = Math.max(gap, Math.min(b.bottom + 6, window.innerHeight - h - gap)) + 'px';
  }
  function closeColumnFilter(refocus) {
    if (!colf) return;
    var was = colf;
    colf = null;
    if (was.made) was.pop.remove(); else was.pop.hidden = true;
    was.pop.classList.remove('gf-sheet');
    was.btn.setAttribute('aria-expanded', 'false');
    if (refocus) (was.sheet && !was.made ? was.btn.closest('details').querySelector('summary') : was.btn).focus();
  }
  function openColumnFilter(btn) {
    var root = btn.closest('.filament-table-root'), pop = null;
    root.querySelectorAll('[data-colf-pop]').forEach(function(p) { if (p.getAttribute('data-colf-pop') === btn.getAttribute('data-colf')) pop = p; });
    if (!pop) return;
    var menu = btn.closest('details');
    if (menu) menu.removeAttribute('open');
    colf = { pop: pop, btn: btn, sheet: !!menu };
    pop.hidden = false;
    pop.classList.toggle('gf-sheet', colf.sheet);
    if (colf.sheet) pop.style.left = pop.style.top = '';
    btn.setAttribute('aria-expanded', 'true');
    placeColumnFilter();
    pop.querySelectorAll('[data-colf-values]').forEach(loadValues);
    // on a touch screen the keyboard would cover the values
    var first = pop.querySelector('.refined-search, input:not([type=hidden]):not([type=radio])');
    if (first && !colf.sheet) first.focus({ preventScroll: true }); else pop.querySelector('[data-colf-close]').focus({ preventScroll: true });
  }
  // The values of a column and how many rows have each, given the search and
  // the other columns' filters.
  function loadValues(list) {
    if (list.__loaded) return;
    list.__loaded = true;
    var note = document.createElement('div');
    note.className = 'gf-colf-note';
    note.setAttribute('role', 'status');
    note.textContent = word('Loading…');
    list.appendChild(note);
    fetch(list.getAttribute('data-colf-values'), { credentials: 'same-origin', headers: { 'X-Requested-With': 'XMLHttpRequest' } }).then(function(res) {
      if (!res.ok || res.redirected) throw new Error('HTTP ' + res.status);
      return res.text();
    }).then(function(text) {
      list.innerHTML = text;
      if (!list.children.length) { note.textContent = word('No values'); list.appendChild(note); }
      var box = list.parentNode.querySelector('.refined-search');
      if (box) box.hidden = list.children.length <= 8;
      if ((!box || box.hidden) && document.activeElement === document.body) { var c = list.querySelector('input'); if (c) c.focus({ preventScroll: true }); }
      placeColumnFilter();
    }).catch(function() {
      list.__loaded = false; // opening it again tries again
      note.textContent = word('The values could not be loaded. Close this and try again.');
    });
  }
  document.addEventListener('click', function(e) {
    var on = e.target.closest ? e.target : null;
    if (!on) return;
    var btn = on.closest('[data-colf], [data-tf], [data-tf-menu]');
    if (btn) {
      var same = colf && colf.btn === btn;
      closeColumnFilter();
      if (!same) (btn.hasAttribute('data-tf') ? openTableFilter : btn.hasAttribute('data-tf-menu') ? openTableMenu : openColumnFilter)(btn);
      return;
    }
    if (!colf) return;
    if (on.closest('[data-colf-pick]')) { startPick(on.closest('[data-colf-pick]')); return; }
    if (on.closest('[data-colf-close]')) { closeColumnFilter(true); return; }
    if (on.closest('[data-colf-clear]')) {
      colf.pop.querySelectorAll('input').forEach(function(i) {
        if (i.type === 'checkbox') i.checked = false;
        else if (i.type === 'radio') i.checked = i.value === '';
        else i.value = '';
      });
      colf.pop.closest('form').submit();
      return;
    }
    if (!colf.pop.contains(on)) closeColumnFilter();
  });
  document.addEventListener('keydown', function(e) {
    if (!colf) return;
    if (e.key === 'Escape') { closeColumnFilter(true); return; }
    // Enter in the box over the values takes the ones it found
    if (e.key === 'Enter' && e.target.matches && e.target.matches('.gf-colf-pop .refined-search') && e.target.value.trim()) {
      var found = Array.prototype.filter.call(colf.pop.querySelectorAll('.refined-option'), function(o) { return o.style.display !== 'none'; });
      if (!found.length) { e.preventDefault(); return; }
      if (!found.some(function(o) { return o.querySelector('input').checked; })) found.forEach(function(o) { o.querySelector('input').checked = true; });
      if (colf.made) { e.preventDefault(); found[0].querySelector('input').dispatchEvent(new Event('change', { bubbles: true })); closeColumnFilter(true); }
    }
  });
  // The same on a table that holds its whole list (reports.Table): it is
  // sorted and filtered here, on its rows, and what is chosen shows at once.
  function tfTable(btn) {
    var bar = btn.closest('.rp-tf-bar');
    return (bar ? bar.nextElementSibling : btn.closest('.rp-table-wrap')).querySelector('table');
  }
  function tfState(table) {
    if (!table.__tf) table.__tf = { on: {}, sort: null, rows: Array.prototype.slice.call(table.tBodies[0].rows), foot: table.tFoot && table.tFoot.innerHTML };
    return table.__tf;
  }
  function tfHeads(table) {
    return Array.prototype.map.call(table.querySelectorAll('thead [data-tf]'), function(b) {
      var th = b.closest('th');
      return { i: th.cellIndex, title: b.getAttribute('data-tf'), num: th.classList.contains('rp-num'), th: th, btn: b };
    });
  }
  function cellText(cell) {
    if (!cell) return '';
    if (cell.__text === undefined) {
      var walk = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT), out = [];
      while (walk.nextNode()) { if (!walk.currentNode.parentNode.closest('.rp-pop, .sr-only')) out.push(walk.currentNode.nodeValue.trim()); }
      cell.__text = out.filter(Boolean).join(' ').replace(/\s+/g, ' ');
    }
    return cell.__text;
  }
  // A figure as the pages write it: 1,234.50, −5, (5), 12%, LKR 1.2M.
  function cellNumber(text) {
    var m = /^\(?[^\d+\-\u2212\u2013(]*([+\-\u2212]?)\s*[^\d+\-\u2212(]*(\d[\d,]*(?:\.\d+)?|\.\d+)\s*([KMB]n?)?\b/i.exec(text);
    if (!m) return null;
    var n = parseFloat(m[2].replace(/,/g, '')) * ({ k: 1e3, m: 1e6, b: 1e9 }[(m[3] || '').charAt(0).toLowerCase()] || 1);
    return /[\-\u2212]/.test(m[1]) || /^\(.*\)$/.test(text) ? -n : n;
  }
  function cellDate(text) {
    var m = /^(?:[A-Z][a-z]{2,8},? )?(\d{1,2} )?([A-Z][a-z]{2,8}) (\d{4})(?: (\d{1,2}:\d\d))?$/.exec(text), d;
    if (m) d = Date.parse((m[1] || '1 ') + m[2] + ' ' + m[3] + (m[4] ? ' ' + m[4] : ''));
    else if (/^\d{4}-\d\d(-\d\d)?/.test(text)) d = Date.parse(text);
    return d === undefined || isNaN(d) ? null : d;
  }
  // How a column is ordered: by figure or date where every cell has one.
  function tfKind(table, h) {
    var some = false, date = true;
    tfState(table).rows.forEach(function(tr) {
      var t = cellText(tr.cells[h.i]);
      if (!t || t === '\u2013' || t === '-') return;
      some = true;
      if (date && cellDate(t) === null) date = false;
    });
    return some && date ? 'date' : h.num ? 'num' : 'text';
  }
  function tfCompare(kind) {
    var read = kind === 'num' ? cellNumber : kind === 'date' ? cellDate : null;
    return function(a, b) {
      if (!read) return a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' });
      var x = read(a), y = read(b);
      return x === null || y === null ? (x === null) - (y === null) : x - y;
    };
  }
  function tfActive(on) { return !!on && (on.values.length > 0 || on.from !== '' || on.to !== '' || !!on.is); }
  function tfMatches(table, tr, but) {
    var st = tfState(table);
    return Object.keys(st.on).every(function(i) {
      var on = st.on[i];
      if (+i === but || !tfActive(on)) return true;
      var text = cellText(tr.cells[i]);
      if (on.values.length && on.values.indexOf(text) < 0) return false;
      var n = cellNumber(text);
      if (on.is && (on.is === 'filled') !== !!n) return false;
      if (on.from === '' && on.to === '') return true;
      return n !== null && (on.from === '' || n >= +on.from) && (on.to === '' || n <= +on.to);
    });
  }
  // The totals under figures that are the sum of their column become the sum
  // of the rows shown; the others, such as a percentage, are left empty.
  function tfTotals(table, any) {
    var st = tfState(table);
    if (!table.tFoot) return;
    if (st.footNow !== '') { table.tFoot.innerHTML = st.foot; st.footNow = ''; }
    if (!any) return;
    st.footNow = '1';
    var heads = table.tHead.rows[0].cells;
    Array.prototype.forEach.call(table.tFoot.rows, function(foot) {
      Array.prototype.forEach.call(foot.cells, function(cell, i) {
        var was = cell.textContent.trim();
        if (!heads[i] || !heads[i].classList.contains('rp-num') || !was) return;
        var all = 0, shown = 0, dec = 0, pct = true, step = 1;
        st.rows.forEach(function(tr) {
          var t = cellText(tr.cells[i]), n = cellNumber(t);
          if (n === null) return;
          all += n;
          if (!tr.hidden) shown += n;
          pct = pct && /%$/.test(t);
          if (/\d\s*[KMB]n?$/i.test(t)) step = 0;
          dec = Math.max(dec, ((/\.(\d+)/.exec(t) || [])[1] || '').length);
        });
        // each row and the total are rounded by themselves
        var slack = (st.rows.length + 1) * 0.5 * Math.pow(10, -dec) + 1e-6, total = cellNumber(was);
        var sums = step && total !== null && Math.abs(all - total) <= slack && Math.abs(all) > slack;
        cell.textContent = !sums ? '' : (shown < 0 ? '\u2212' : '') + Math.abs(shown).toLocaleString('en-US', { minimumFractionDigits: dec, maximumFractionDigits: dec }) + (pct ? '%' : '');
      });
      var first = foot.cells[0];
      if (first && (/^total/i.test(first.textContent.trim()) || first.textContent.trim() === word('Total'))) first.textContent = word('Total shown');
    });
  }
  function tfApply(table) {
    var st = tfState(table), heads = tfHeads(table), body = table.tBodies[0], n = 0;
    var by = heads.filter(function(h) { return tfActive(st.on[h.i]); });
    var rows = st.rows.slice();
    if (st.sort) {
      var h = heads.filter(function(x) { return x.i === st.sort.i; })[0], cmp = tfCompare(tfKind(table, h));
      var keyed = rows.map(function(tr, at) { return { tr: tr, at: at, t: cellText(tr.cells[h.i]) }; });
      var blank = function(t) { return !t || t === '\u2013' || t === '-'; };
      keyed.sort(function(a, b) { // rows with nothing go last either way
        if (blank(a.t) || blank(b.t)) return blank(a.t) - blank(b.t) || a.at - b.at;
        return cmp(a.t, b.t) * (st.sort.desc ? -1 : 1) || a.at - b.at;
      });
      rows = keyed.map(function(k) { return k.tr; });
    }
    rows.forEach(function(tr) {
      tr.hidden = !tfMatches(table, tr);
      if (!tr.hidden) n++;
      body.appendChild(tr);
    });
    tfTotals(table, by.length > 0);
    heads.forEach(function(h) {
      var sorted = st.sort && st.sort.i === h.i;
      h.btn.classList.toggle('gf-on', tfActive(st.on[h.i]));
      if (sorted) h.th.setAttribute('aria-sort', st.sort.desc ? 'descending' : 'ascending'); else h.th.removeAttribute('aria-sort');
    });
    var wrap = table.closest('.rp-table-wrap'), note = wrap.nextElementSibling, bar = wrap.previousElementSibling;
    if (!note || !note.classList.contains('rp-tf-note')) {
      note = document.createElement('p');
      note.className = 'rp-note rp-tf-note';
      note.setAttribute('role', 'status');
      wrap.after(note);
    }
    note.hidden = !by.length;
    note.textContent = by.length ? word('{num} of {num_all} rows, by {columns}.', { num: n, num_all: st.rows.length, columns: by.map(function(h) { return h.title; }).join(', ') }) + ' ' : '';
    if (by.length) {
      var all = document.createElement('button');
      all.type = 'button';
      all.className = 'rp-tf-all';
      all.textContent = word('Show all');
      all.addEventListener('click', function() { st.on = {}; tfApply(table); });
      note.appendChild(all);
    }
    if (bar && bar.classList.contains('rp-tf-bar')) bar.firstElementChild.classList.toggle('gf-on', by.length > 0);
  }
  var TF_SORT = { num: [phrase('Smallest first'), phrase('Largest first')], date: [phrase('Oldest first'), phrase('Newest first')], text: [phrase('A to Z'), phrase('Z to A')] };
  function tfPop(btn, title, sheet) {
    var pop = document.createElement('div');
    pop.className = 'gf-colf-pop' + (sheet ? ' gf-sheet' : '');
    pop.setAttribute('role', 'dialog');
    pop.setAttribute('aria-label', title);
    pop.innerHTML = '<div class="gf-colf-head"><b></b><button type="button" class="filament-icon-btn" data-colf-close aria-label="Close">\u00d7</button></div>';
    pop.querySelector('[data-colf-close]').setAttribute('aria-label', word('Close'));
    pop.querySelector('b').textContent = title;
    document.body.appendChild(pop);
    colf = { pop: pop, btn: btn, sheet: sheet, made: true };
    btn.setAttribute('aria-expanded', 'true');
    return pop;
  }
  // On cards one button lists the columns, and each opens its window.
  function openTableMenu(btn) {
    var table = tfTable(btn), st = tfState(table), pop = tfPop(btn, word('Sort and filter'), true), list = document.createElement('div');
    list.className = 'gf-colf-cols';
    tfHeads(table).forEach(function(h) {
      var b = document.createElement('button');
      b.type = 'button';
      b.textContent = h.title;
      if (tfActive(st.on[h.i]) || st.sort && st.sort.i === h.i) {
        var dot = document.createElement('i');
        dot.className = 'gf-colf-dot';
        b.appendChild(dot);
      }
      b.addEventListener('click', function(e) {
        e.stopPropagation();
        closeColumnFilter();
        openTableFilter(btn, h);
      });
      list.appendChild(b);
    });
    pop.appendChild(list);
    pop.querySelector('[data-colf-close]').focus({ preventScroll: true });
  }
  function openTableFilter(btn, head) {
    var table = tfTable(btn), st = tfState(table), sheet = !!head;
    var h = head || tfHeads(table).filter(function(x) { return x.btn === btn; })[0];
    if (!h) return;
    var kind = tfKind(table, h), on = st.on[h.i] = st.on[h.i] || { values: [], from: '', to: '' };
    var pop = tfPop(btn, h.title, sheet);
    function add(cls, parent, tag) { var el = document.createElement(tag || 'div'); el.className = cls; (parent || pop).appendChild(el); return el; }
    var sorts = add('gf-colf-sort');
    TF_SORT[kind].forEach(function(words, desc) {
      var b = add('', sorts, 'button');
      b.type = 'button';
      b.textContent = (desc ? '\u2193 ' : '\u2191 ') + word(words);
      if (st.sort && st.sort.i === h.i && +st.sort.desc === desc) b.setAttribute('aria-current', 'true');
      b.addEventListener('click', function() {
        var same = b.hasAttribute('aria-current'); // again: back to the order it came in
        st.sort = same ? null : { i: h.i, desc: !!desc };
        tfApply(table);
        closeColumnFilter(true);
      });
    });
    var list = null;
    if (kind === 'num') {
      var is = add('gf-colf-is');
      is.setAttribute('role', 'radiogroup');
      is.setAttribute('aria-label', h.title);
      [['', word('All')], ['filled', word('Has a value')], ['empty', word('Empty or 0')]].forEach(function(o) {
        var text = add('', add('refined-option', is, 'label'), 'span'), dot = add('', text, 'input');
        dot.type = 'radio'; dot.name = 'gf-colf-is'; dot.value = o[0]; dot.checked = (on.is || '') === o[0];
        text.appendChild(document.createTextNode(' ' + o[1]));
      });
      var range = add('gf-colf-range');
      // heard last, once the one has undone the other
      pop.addEventListener('input', function() {
        setTimeout(function() {
          var at = range.querySelectorAll('input');
          on.from = at[0].value; on.to = at[1].value;
          on.is = is.querySelector('input:checked').value;
          tfApply(table);
          placeColumnFilter();
        });
      });
      colf.cells = function() {
        return st.rows.filter(function(tr) { return !tr.hidden && tr.cells[h.i]; }).map(function(tr) {
          return { el: tr.cells[h.i], value: cellNumber(cellText(tr.cells[h.i])) };
        }).filter(function(c) { return c.value !== null; });
      };
      // the rows this column's own filter hides can be chosen from too
      colf.before = function() { st.rows.forEach(function(tr) { tr.hidden = !tfMatches(table, tr, h.i); }); };
      colf.after = function() { tfApply(table); };
      [['from', word('From')], ['to', word('To')]].forEach(function(f) {
        var label = add('', range, 'label');
        add('', label, 'span').textContent = f[1];
        var box = add('gf-colf-in', label, 'span'), input = add('form-control', box, 'input'), pick = add('', box, 'button');
        pick.type = 'button'; pick.innerHTML = PICK_ICON;
        pick.title = word('Click a value of the column for {field}', { field: f[1] });
        pick.setAttribute('aria-label', pick.title);
        pick.setAttribute('data-colf-pick', '');
        input.type = 'number'; input.step = 'any'; input.inputMode = 'decimal';
        input.value = on[f[0]];
        input.setAttribute('aria-label', h.title + ': ' + f[1].toLowerCase());
      });
    } else {
      var counts = {}, names = [];
      st.rows.forEach(function(tr) {
        var v = cellText(tr.cells[h.i]);
        if (!Object.prototype.hasOwnProperty.call(counts, v)) { counts[v] = 0; names.push(v); }
        if (tfMatches(table, tr, h.i)) counts[v]++;
      });
      names = names.filter(function(v) { return counts[v] || on.values.indexOf(v) >= 0; }).sort(tfCompare(kind));
      if (names.length > 8) {
        var find = add('form-control refined-search', null, 'input');
        find.type = 'search'; find.placeholder = word('Search these'); find.autocomplete = 'off';
        find.setAttribute('aria-label', word('Search the values of {column}', { column: h.title }));
        find.setAttribute('data-refined-search', '');
      }
      list = add('refined-options-list');
      names.forEach(function(v) {
        var label = add('refined-option', list, 'label'), text = add('', label, 'span'), box = add('', text, 'input');
        label.setAttribute('data-label', v.toLowerCase());
        box.type = 'checkbox'; box.value = v; box.checked = on.values.indexOf(v) >= 0;
        text.appendChild(document.createTextNode(' ' + (v || word('(Empty)'))));
        add('badge refined-count', label, 'span').textContent = counts[v].toLocaleString('en-US');
      });
      list.addEventListener('change', function() {
        on.values = Array.prototype.filter.call(list.querySelectorAll('input'), function(x) { return x.checked; }).map(function(x) { return x.value; });
        tfApply(table);
        placeColumnFilter();
      });
    }
    var foot = add('refined-actions'), done = add('btn btn-primary btn-sm', foot, 'button'), clear = add('btn btn-secondary btn-sm', foot, 'button');
    done.type = clear.type = 'button';
    done.textContent = word('Done'); clear.textContent = word('Show all');
    done.addEventListener('click', function() { closeColumnFilter(true); });
    clear.addEventListener('click', function() { delete st.on[h.i]; tfApply(table); closeColumnFilter(true); });
    placeColumnFilter();
    var first = pop.querySelector('.refined-search, .gf-colf-range input') || pop.querySelector('.refined-option input');
    (sheet || !first ? pop.querySelector('[data-colf-close]') : first).focus({ preventScroll: true });
  }

  // A list page inside another screen (reports.LiveList): fetched when it
  // comes near the window, and its links and form answered in place. What was
  // chosen is kept with the page in the browser's history, for coming back.
  function loadLiveList(box, url, focus) {
    var asked = new URL(url.href), my = box.__seq = (box.__seq || 0) + 1, first = !box.__live;
    url.searchParams.delete('_embed');
    asked.searchParams.set('_embed', '1');
    box.setAttribute('aria-busy', 'true');
    return fetch(asked.href, { headers: { 'Accept': 'text/html' }, credentials: 'same-origin' }).then(function(res) {
      if (!res.ok || res.redirected) throw new Error('HTTP ' + res.status);
      return res.text();
    }).then(function(text) {
      if (my !== box.__seq || !box.isConnected) return;
      if (text.indexOf('filament-table-root') < 0) throw new Error('no table');
      if (colf && box.contains(colf.btn)) closeColumnFilter();
      var wrap = box.querySelector('.filament-table-wrapper'), left = wrap ? wrap.scrollLeft : 0;
      box.innerHTML = text;
      box.__live = true;
      box.__at = url.href;
      box.removeAttribute('aria-busy');
      wrap = box.querySelector('.filament-table-wrapper');
      if (wrap) wrap.scrollLeft = left;
      var card = box.closest('.rp-card'), all = card && card.querySelector('a[data-list-all]');
      if (all) all.href = url.pathname + url.search;
      if (!first) {
        var kept = Object.assign({}, (history.state || {}).gfLists);
        kept[box.getAttribute('data-live-list')] = url.pathname + url.search;
        try { history.replaceState(Object.assign({}, history.state, { gfLists: kept }), ''); } catch (e) {}
      }
      initTables();
      if (Filament.conditions) Filament.conditions.apply();
      var at = null;
      (focus || []).forEach(function(sel) { at = at || box.querySelector(sel); });
      if (at) {
        at.focus({ preventScroll: true });
        if (at.tagName === 'INPUT' && at.type !== 'number') at.setSelectionRange(at.value.length, at.value.length);
      }
    }).catch(function() {
      if (my !== box.__seq || !box.isConnected) return;
      box.removeAttribute('aria-busy');
      if (!first) location.assign(url.href); // else the first rows stay
    });
  }
  function liveURL(box, href) { // the list's own address, not a row's or a download's
    var url = new URL(href, location.href), own = new URL(box.getAttribute('data-live-list'), location.href);
    return url.origin === own.origin && url.pathname === own.pathname ? url : null;
  }
  function wireLiveLists() {
    document.querySelectorAll('[data-live-list]').forEach(function(box) {
      if (box.__wired) return;
      box.__wired = true;
      var kept = ((history.state || {}).gfLists || {})[box.getAttribute('data-live-list')];
      function load() { loadLiveList(box, kept && liveURL(box, kept) || new URL(box.getAttribute('data-live-list'), location.href)); }
      if (!window.IntersectionObserver) { load(); return; }
      var near = new IntersectionObserver(function(seen) {
        if (!seen.some(function(x) { return x.isIntersecting; })) return;
        near.disconnect();
        load();
      }, { rootMargin: '600px 0px' });
      near.observe(box);
    });
  }
  document.addEventListener('DOMContentLoaded', wireLiveLists);
  document.addEventListener('filament:navigate', wireLiveLists);
  document.addEventListener('click', function(e) {
    if (!e.target.closest || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var link = e.target.closest('a[href]'), box = link && link.closest('[data-live-list]'), url = box && box.__live && liveURL(box, link.href);
    if (!url) return;
    e.preventDefault();
    var th = link.closest('th[data-col]');
    loadLiveList(box, url, th ? ['th[data-col="' + th.getAttribute('data-col') + '"] a'] : link.closest('.filament-search') ? ['.filament-search input'] :
      link.closest('.filament-pagination') ? ['.filament-pagination a[title="' + link.title + '"]', '.filament-pagination a'] : []);
  });
  document.addEventListener('submit', function(e) {
    var form = e.target, box = form.matches && form.matches('.filament-toolbar') && form.closest('[data-live-list]');
    if (!box || !box.__live || e.defaultPrevented) return;
    e.preventDefault();
    var url = new URL(form.getAttribute('action'), location.href), q = new URLSearchParams();
    new FormData(form).forEach(function(v, k) { if (typeof v === 'string' && v !== '') q.append(k, v); });
    url.search = q.toString();
    var by = colf && form.contains(colf.pop) && colf.btn.closest('th') ? 'th[data-col="' + colf.btn.getAttribute('data-colf') + '"] .gf-colf-btn' : '.filament-search input';
    loadLiveList(box, url, [by]);
  });

  window.addEventListener('scroll', placeColumnFilter, true);
  window.addEventListener('resize', placeColumnFilter);
  document.addEventListener('filament:navigate', function() { if (picking) { picking.bar.remove(); picking = null; } colf = null; });
  // Filters left empty stay out of the address.
  document.addEventListener('formdata', function(e) {
    if (!e.target.matches || !e.target.matches('.filament-toolbar')) return;
    var empty = [];
    e.formData.forEach(function(v, k) { if (v === '' && k.indexOf('filter_') === 0) empty.push(k); });
    empty.forEach(function(k) { if (e.formData.getAll(k).every(function(v) { return v === ''; })) e.formData.delete(k); });
  });

  // Menus built on <details> close on a click outside, on Escape and once an
  // entry is chosen.
  document.addEventListener('click', function(e) {
    document.querySelectorAll('details.filament-dropdown[open]').forEach(function(d) {
      if (!d.contains(e.target) || (e.target.closest && e.target.closest('.filament-menu a'))) d.removeAttribute('open');
    });
  });
  document.addEventListener('keydown', function(e) {
    if (e.key !== 'Escape') return;
    document.querySelectorAll('details.filament-dropdown[open], details.refined-details[open]').forEach(function(d) {
      d.removeAttribute('open');
      if (d.contains(document.activeElement)) d.querySelector('summary').focus();
    });
  });

  // Dialogs written in the page: [data-dialog="id"] opens one, and a click
  // beside it, [data-dialog-close] or a link in it closes it. Escape is the
  // browser's own.
  document.addEventListener('click', function(e) {
    if (!e.target.closest) return;
    var open = e.target.closest('[data-dialog]'), d = e.target.closest('dialog.gf-dialog');
    if (open) {
      var to = document.getElementById(open.getAttribute('data-dialog'));
      if (to && !to.open) {
        Filament.choices.show();
        to.showModal();
        var body = to.querySelector('.gf-dialog-body');
        if (body) body.scrollTop = 0;
      }
      return;
    }
    if (!d) return;
    if (e.target === d || e.target.closest('[data-dialog-close]')) d.close();
    else if (e.target.closest('a[href]')) document.querySelectorAll('dialog.gf-dialog[open]').forEach(function(x) { x.close(); });
  });
  document.addEventListener('close', function(e) { // what was typed for a password does not wait in the page
    if (e.target.matches && e.target.matches('dialog.gf-dialog')) e.target.querySelectorAll('form').forEach(function(f) { f.reset(); });
  }, true);

  // The choices of this device in the account menu and on Settings:
  // [data-choose="theme"] and [data-choose="sidebar"] hold radio buttons.
  Filament.choices = {
    show: function() {
      document.querySelectorAll('[data-choose]').forEach(function(box) {
        var now = box.getAttribute('data-choose') === 'theme' ? Filament.theme.mode() : Filament.sidebar.mode();
        box.querySelectorAll('input[type=radio]').forEach(function(i) { i.checked = i.value === now; });
      });
    }
  };
  document.addEventListener('change', function(e) {
    var box = e.target.closest && e.target.closest('[data-choose]');
    if (!box) return;
    if (box.getAttribute('data-choose') === 'theme') Filament.theme.choose(e.target.value);
    else Filament.sidebar.choose(e.target.value);
  });
  document.addEventListener('filament:navigate', function() { Filament.choices.show(); });

  // [data-copy] copies its text. The browser's clipboard is only there on
  // https and localhost; elsewhere a selection is copied.
  document.addEventListener('click', function(e) {
    var btn = e.target.closest && e.target.closest('[data-copy]');
    if (!btn) return;
    var text = btn.getAttribute('data-copy');
    function done(ok) { Filament.notify(ok ? { type: 'success', title: phrase('Copied') } : { type: 'danger', title: phrase('Could not copy. Select the text instead.') }); }
    function old() {
      var area = document.createElement('textarea'), ok = false;
      area.value = text;
      area.setAttribute('style', 'position:fixed;opacity:0');
      btn.parentNode.appendChild(area);
      area.select();
      try { ok = document.execCommand('copy'); } catch (err) {}
      area.remove();
      btn.focus();
      done(ok);
    }
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(function() { done(true); }, old);
    else old();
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
    out.textContent = n === 1 ? word('1 row selected') : word('{num} rows selected', { num: n });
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
      eye.title = show ? word('Hide password') : word('Show password');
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
    if (tab) {
      showRelation(tab.closest('.filament-relations-section'), tab.getAttribute('data-rel-tab'));
      try { sessionStorage.setItem(relationKey(), tab.getAttribute('data-rel-tab')); } catch (err) {}
      return;
    }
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

  // Dialogs with a form (New and Edit of related records): a link to the
  // form's page opens the dialog that holds the same form.
  document.addEventListener('click', function(e) {
    if (!e.target.closest || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var close = e.target.closest('[data-modal-close]');
    if (close) { Filament.closeModal(close.closest('.modal-backdrop').id); return; }
    var link = e.target.closest('a[href]');
    if (!link) return;
    var href = link.getAttribute('href');
    var modal = Array.prototype.find.call(document.querySelectorAll('[data-modal-for]'), function(m) { return m.getAttribute('data-modal-for') === href; });
    if (!modal) return;
    e.preventDefault();
    Filament.openModal(modal.id);
  });
  document.addEventListener('keydown', function(e) {
    var open = Array.prototype.find.call(document.querySelectorAll('[data-modal-for]'), function(m) { return m.style.display !== 'none'; });
    if (!open) return;
    if (e.key === 'Escape' && !e.defaultPrevented) { Filament.closeModal(open.id); return; }
    if (e.key !== 'Tab') return;
    // keep the focus inside the dialog
    var stops = Array.prototype.filter.call(open.querySelectorAll('a[href], button, input, select, textarea, [contenteditable="true"]'), function(el) { return !el.disabled && el.tabIndex >= 0 && el.getClientRects().length; });
    if (!stops.length) return;
    var last = stops[stops.length - 1], at = document.activeElement;
    if (e.shiftKey && (at === stops[0] || !open.contains(at))) { e.preventDefault(); last.focus(); }
    else if (!e.shiftKey && (at === last || !open.contains(at))) { e.preventDefault(); stops[0].focus(); }
  });

  // Search, sort, group and pages of a table inside a record's page: only the
  // tables are fetched and swapped, so what was typed in the record's own
  // form stays, as does the scroll position.
  var listSeq = 0;
  function loadLists(url, prefix, focus) {
    var my = ++listSeq;
    var root = document.querySelector('[data-embedded-list="' + prefix + '"]');
    root.setAttribute('aria-busy', 'true');
    fetch(url.href, { headers: { 'Accept': 'text/html' }, credentials: 'same-origin' }).then(function(res) {
      if (!res.ok || res.redirected) throw new Error('not the page');
      return res.text();
    }).then(function(text) {
      if (my !== listSeq || !root.isConnected) return;
      var doc = new DOMParser().parseFromString(text, 'text/html');
      if (!doc.querySelector('[data-embedded-list="' + prefix + '"]')) throw new Error('no table');
      // every table: the links of each one hold the state of the others
      document.querySelectorAll('[data-embedded-list]').forEach(function(old) {
        var name = '[data-embedded-list="' + old.getAttribute('data-embedded-list') + '"]';
        var box = old.closest('.relation-manager-box'), next = doc.querySelector(name);
        next = next && next.closest('.relation-manager-box');
        if (box && next) box.replaceWith(document.importNode(next, true));
      });
      history.replaceState(history.state, '', url.pathname + url.search);
      initTables();
      startPolling();
      if (Filament.conditions) Filament.conditions.apply();
      // the same control again, or on the last page its neighbour
      var at = null;
      focus.forEach(function(sel) { at = at || document.querySelector('[data-embedded-list="' + prefix + '"] ' + sel); });
      if (at) {
        at.focus({ preventScroll: true });
        if (at.tagName === 'INPUT') at.setSelectionRange(at.value.length, at.value.length);
      }
    }).catch(function() { if (my === listSeq) location.assign(url.href); });
  }
  document.addEventListener('click', function(e) {
    if (!e.target.closest || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var link = e.target.closest('a[href]'), root = link && link.closest('[data-embedded-list]');
    if (!root || !window.DOMParser) return;
    var th = link.closest('th[data-col]'), focus;
    if (th) focus = ['th[data-col="' + th.getAttribute('data-col') + '"] a'];
    else if (link.closest('.filament-search')) focus = ['.filament-search input'];
    else if (link.closest('.filament-pagination')) focus = ['.filament-pagination a[title="' + link.title + '"]', '.filament-pagination a'];
    else return;
    e.preventDefault();
    loadLists(new URL(link.href), root.getAttribute('data-embedded-list'), focus);
  });
  document.addEventListener('submit', function(e) {
    var form = e.target, root = form.closest && form.classList.contains('filament-toolbar') && form.closest('[data-embedded-list]');
    if (!root || e.defaultPrevented || !window.DOMParser) return;
    e.preventDefault();
    var url = new URL(form.getAttribute('action'), location.href), q = new URLSearchParams();
    new FormData(form).forEach(function(v, k) { if (typeof v === 'string' && v !== '') q.append(k, v); });
    url.search = q.toString();
    var at = document.activeElement, group = at && at.tagName === 'SELECT' && form.contains(at);
    loadLists(url, root.getAttribute('data-embedded-list'), [group ? 'select[name="' + at.name + '"]' : '.filament-search input']);
  });

  // Live fields (Filament.liveUpdate)
  var WIDGETS = '[data-rich], [data-md], [data-kv], [data-tags], [data-color], [data-upload], [data-repeater]';
  function sendLive(form) {
    var live = form._live;
    if (!form.isConnected) return;
    var fields = Object.keys(live.fields), edits = live.edits, sent = live.sent = (live.sent || 0) + 1;
    var body = new FormData(form);
    // files go with the save; what a form leaves out is sent as it stands
    Array.prototype.forEach.call(form.elements, function(el) {
      if (!el.name) return;
      if (el.type === 'file') body.delete(el.name);
      // of a list of checkboxes nothing is sent when none is ticked: its marker says so
      else if (el.type === 'checkbox' && /\[\]$/.test(el.name)) { if (el.disabled && el.checked) body.append(el.name, el.value); }
      else if (el.type === 'checkbox' || el.type === 'radio') { if (!body.has(el.name)) body.append(el.name, el.checked ? el.value : ''); }
      else if (el.disabled && el.tagName !== 'BUTTON' && el.type !== 'submit' && !body.has(el.name)) body.append(el.name, el.value);
    });
    fields.forEach(function(f) { body.append('_live_field', f); });
    fetch(live.url, { method: 'POST', headers: { 'X-Filament-Live': 'true', 'Accept': 'text/html' }, credentials: 'same-origin', body: body }).then(function(res) {
      if (!res.ok || res.redirected) throw new Error('HTTP ' + res.status);
      return res.text();
    }).then(function(text) {
      if (sent !== live.sent || !form.isConnected) return;
      // something was entered meanwhile: ask again with it
      if (edits !== live.edits) { clearTimeout(live.timer); live.timer = setTimeout(function() { sendLive(form); }, live.wait); return; }
      var doc = new DOMParser().parseFromString(text, 'text/html'), next = doc.getElementById(form.id);
      var before = doc.querySelector('template[data-live-before]');
      live.fields = {};
      if (next) takeOver(form, next, before && before.content);
    }).catch(function(err) { console.error('Filament live update error:', err); });
  }
  function liveEdited(e) { var f = e.target && e.target.form; if (!f && e.target.closest) f = e.target.closest('form'); if (f && f._live) f._live.edits++; }
  document.addEventListener('input', liveEdited, true);
  document.addEventListener('change', liveEdited, true);

  function liveControls(group) {
    return Array.prototype.filter.call(group.querySelectorAll('input[name], select[name], textarea[name]'), function(el) { return el.type !== 'file'; });
  }
  function liveName(el) { return el.name.replace(/\[\d+\]/g, '[]'); }
  function liveOptions(el) {
    return el.tagName !== 'SELECT' ? '' : Array.prototype.map.call(el.options, function(o) { return o.value + '\x1f' + o.text; }).join('\x1e');
  }
  function liveState(el) {
    var on = el.type === 'checkbox' || el.type === 'radio' ? (el.checked ? '1' : '0') : '';
    // a field hidden by a condition is disabled by this script, not the server
    var off = el.disabled && !el.getAttribute('data-cond-disabled');
    return [liveName(el), el.value.replace(/\r\n?/g, '\n'), on, off ? '1' : '0', liveOptions(el)].join('\x1d');
  }
  function groupState(g) { return liveControls(g).map(liveState).join('\x1c'); }
  function liveGroups(root) {
    return Array.prototype.filter.call(root.querySelectorAll('.form-group'), function(g) {
      var up = g.parentNode.closest && g.parentNode.closest('.form-group');
      return !up || up === root || !root.contains(up);
    });
  }
  function liveNames(g) { return liveControls(g).map(liveName).join(' '); }
  // takeOver changes only the fields that the server's hooks changed (next
  // against before), so the focus, the caret, picked files, the open step
  // and everything else stay as they are.
  function takeOver(form, next, before) {
    if (!takeGroups(form, next, before)) { console.error('Filament live update: the form has other fields now'); return; }
    Filament.wireForms();
    Filament.conditions.apply();
  }
  function takeGroups(root, next, before) {
    var old = liveGroups(root), fresh = liveGroups(next), focus = document.activeElement;
    var plain = before && liveGroups(before);
    if (plain && plain.length !== fresh.length) plain = null;
    if (old.length !== fresh.length) return false;
    old.forEach(function(group, i) {
      var other = fresh[i];
      if (plain && !other.querySelector('[data-options-using]') && groupState(plain[i]) === groupState(other)) return;
      var a = liveControls(group), b = liveControls(other), whole = liveNames(group) !== liveNames(other);
      // the same rows: each of their fields on its own
      if (!whole && group.matches('[data-repeater]') && takeGroups(group, other, plain && plain[i])) return;
      a.forEach(function(el, j) {
        if (whole || liveState(el) === liveState(b[j])) return;
        var widget = el.closest(WIDGETS);
        // another choice than before: its label changes with it
        var swapped = (el.type === 'checkbox' || el.type === 'radio') && el.value !== b[j].value;
        if (swapped || (widget && group.contains(widget))) { whole = true; return; }
        setLive(el, b[j]);
      });
      if (!whole) return;
      // an editor or a list of rows: replaced, unless it is in use or holds
      // picked files, which the server has not seen
      if (group.contains(focus) || Array.prototype.some.call(group.querySelectorAll('input[type=file]'), function(f) { return f.files.length; })) return;
      var copy = document.importNode(other, true);
      if (group.parentNode.closest('[data-repeater]') && a[0] && b[0]) keepRow(copy, a[0].name, b[0].name);
      group.replaceWith(copy);
    });
    return true;
  }
  // The server numbers rows without gaps; a field put into a row of the page
  // takes that row's number.
  function keepRow(copy, name, theirs) {
    var mine = /^([^\[]+)\[(\d+)\]/.exec(name), from = /^([^\[]+)\[(\d+)\]/.exec(theirs);
    if (!mine || !from || mine[2] === from[2]) return;
    [copy].concat(Array.prototype.slice.call(copy.querySelectorAll('[name], [id], [for]'))).forEach(function(el) {
      ['name', 'id', 'for'].forEach(function(attr) {
        var v = el.getAttribute(attr);
        if (v) el.setAttribute(attr, v.replace(from[0], mine[0]).replace(from[1] + '_' + from[2] + '_', mine[1] + '_' + mine[2] + '_'));
      });
    });
  }
  function setLive(el, to) {
    if (liveOptions(el) !== liveOptions(to)) el.innerHTML = to.innerHTML;
    if (el.type === 'checkbox' || el.type === 'radio') el.checked = to.checked;
    else if (el.value !== to.value) {
      var at = el === document.activeElement && el.selectionStart;
      el.value = to.value;
      if (typeof at === 'number') el.setSelectionRange(at, at);
    }
    if (!el.getAttribute('data-cond-disabled')) el.disabled = to.disabled;
  }

  // The open relation tab is remembered per record, so saving a related
  // record comes back to its tab.
  function relationKey() { return 'filament_rel_' + location.pathname.replace(/\/edit$/, ''); }
  function showRelation(box, name) {
    if (!box) return;
    box.querySelectorAll('[data-rel-tab]').forEach(function(t) { t.classList.toggle('active', t.getAttribute('data-rel-tab') === name); });
    box.querySelectorAll('[data-rel-pane]').forEach(function(p) { p.style.display = p.getAttribute('data-rel-pane') === name ? 'block' : 'none'; });
  }

  function columnState(root) {
    if (root.__cols) return root.__cols;
    var cols = JSON.parse(root.getAttribute('data-cols'));
    if (root.getAttribute('data-cols-url')) return (root.__cols = cols); // the server keeps them
    try { Object.assign(cols, JSON.parse(localStorage.getItem(root.getAttribute('data-cols-key')) || '{}')); } catch (e) {}
    return cols;
  }
  function applyColumns(root) {
    var cols = columnState(root);
    root.querySelectorAll('[data-col]').forEach(function(cell) {
      if (cell.closest('[data-cols]') === root) cell.style.display = cols[cell.getAttribute('data-col')] === false ? 'none' : '';
    });
    root.querySelectorAll('[data-col-toggle]').forEach(function(box) { box.checked = cols[box.getAttribute('data-col-toggle')] !== false; });
    foldCards(root);
  }
  // Panel.RememberColumns: the choice goes to the server. While the address
  // names a view's columns, the page is loaded again without them, so its
  // links carry the user's own.
  function saveColumns(root, names) {
    var csv = names.join(',');
    document.querySelectorAll('.filament-saved-views input[name="state"]').forEach(function(i) {
      var q = new URLSearchParams(i.value);
      if (csv) q.set('columns', csv); else q.delete('columns');
      i.value = q.toString();
    });
    var before = root.__saving || Promise.resolve();
    root.__saving = before.then(function() {
      return fetch(root.getAttribute('data-cols-url'), {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded', 'X-CSRF-TOKEN': root.getAttribute('data-cols-token') || '' },
        body: 'columns=' + encodeURIComponent(csv)
      });
    }).then(function(res) {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      var url = new URL(location.href);
      if (!csv || url.searchParams.has('columns')) {
        url.searchParams.delete('columns');
        var box = root.closest('[data-live-list]');
        if (box) loadLiveList(box, new URL(box.__at || box.getAttribute('data-live-list'), location.href)); else location.replace(url.toString());
      }
    }).catch(function(err) { console.error('Filament: the columns were not saved', err); });
  }
  // FoldCards: on a card the first columns show and the rest wait behind
  // "More". Only the card layout hides them (see .gf-more).
  function foldCards(root) {
    var n = parseInt(root.getAttribute('data-fold-cards'), 10);
    if (!n) return;
    root.querySelectorAll('table.filament-table > tbody > tr').forEach(function(tr) {
      var shown = 0, folded = 0;
      Array.prototype.forEach.call(tr.children, function(td) {
        if (!td.hasAttribute('data-col')) return;
        td.classList.remove('gf-more');
        if (td.style.display === 'none' || !td.textContent.trim()) return;
        if (++shown > n + 1) { td.classList.add('gf-more'); folded++; }
      });
      var cell = tr.querySelector('.gf-more-cell');
      if (!folded || folded === 1) {
        tr.querySelectorAll('.gf-more').forEach(function(td) { td.classList.remove('gf-more'); });
        if (cell) cell.remove();
        return;
      }
      if (cell) return;
      cell = document.createElement('td');
      cell.className = 'gf-more-cell';
      cell.innerHTML = '<button type="button" class="gf-more-btn" aria-expanded="false">' + word('More') + '</button>';
      tr.appendChild(cell);
    });
  }
  document.addEventListener('click', function(e) {
    var btn = e.target.closest && e.target.closest('.gf-more-btn');
    if (btn) {
      var open = btn.closest('tr').classList.toggle('gf-open');
      btn.setAttribute('aria-expanded', open ? 'true' : 'false');
      btn.textContent = open ? word('Less') : word('More');
      return;
    }
    var reset = e.target.closest && e.target.closest('[data-cols-reset]');
    if (reset) saveColumns(reset.closest('[data-cols]'), []);
  });
  document.addEventListener('change', function(e) {
    if (!e.target.matches || !e.target.matches('select[data-go]')) return;
    var box = e.target.closest('[data-live-list]'), url = box && box.__live && liveURL(box, e.target.value);
    if (url) loadLiveList(box, url, ['select[data-go]']); else location.href = e.target.value;
  });

  // Refined search: rules on any column. The panel is built from the columns
  // in data-adv-fields and sends them as advanced_search.
  var ADV_OPS = {
    text: [['contains', phrase('contains')], ['not_contains', phrase('does not contain')], ['equals', phrase('is')], ['not_equals', phrase('is not')], ['starts_with', phrase('starts with')], ['ends_with', phrase('ends with')], ['is_empty', phrase('is empty')], ['is_not_empty', phrase('is not empty')]],
    choice: [['equals', phrase('is')], ['not_equals', phrase('is not')], ['is_empty', phrase('is empty')], ['is_not_empty', phrase('is not empty')]],
    number: [['equals', '='], ['not_equals', '\u2260'], ['greater_than', '>'], ['greater_or_equal', '\u2265'], ['less_than', '<'], ['less_or_equal', '\u2264'], ['between', phrase('between')], ['is_empty', phrase('is empty')], ['is_not_empty', phrase('is not empty')]],
    date: [['equals', phrase('is')], ['less_than', phrase('is before')], ['greater_than', phrase('is after')], ['less_or_equal', phrase('is on or before')], ['greater_or_equal', phrase('is on or after')], ['between', phrase('is between')], ['is_empty', phrase('is empty')], ['is_not_empty', phrase('is not empty')]]
  };
  function wireRefined(box) {
    if (box.__wired) return;
    box.__wired = true;
    var fields = JSON.parse(box.getAttribute('data-adv-fields')), byName = {};
    fields.forEach(function(f) { byName[f.name] = f; });
    var form = box.closest('form'), hidden = form.querySelector('input[name="advanced_search"]'), pop = box.querySelector('.gf-adv-pop');
    var state = { conjunction: 'AND', rules: [] };
    try { state = Object.assign(state, JSON.parse(hidden.value || '{}')); } catch (err) {}
    var rules = (state.rules || []).map(function(r) {
      var v = r.values && r.values.length ? r.values : [r.value === undefined || r.value === null ? '' : String(r.value)];
      return { field: r.field, operator: r.operator, values: r.operator === 'in' || r.operator === 'not_in' ? [v.join(', ')] : v, not: r.not };
    });
    var any = String(state.conjunction).toUpperCase() === 'OR';
    function blank() { return { field: fields[0].name, operator: opsOf(fields[0])[0][0], values: [''] }; }
    function opsOf(f) { return ADV_OPS[f.options && f.options.length ? 'choice' : f.kind] || ADV_OPS.text; }
    function el(tag, cls, text) { var n = document.createElement(tag); if (cls) n.className = cls; if (text) n.textContent = text; return n; }
    function select(options, value, label, change) {
      var s = el('select', 'form-control');
      s.setAttribute('aria-label', label);
      if (value !== '' && !options.some(function(o) { return o[0] === value; })) options = options.concat([[value, value.replace(/_/g, ' ')]]);
      options.forEach(function(o) { var x = el('option', '', word(o[1])); x.value = o[0]; x.selected = o[0] === value; s.appendChild(x); });
      s.addEventListener('change', function() { change(s.value); });
      return s;
    }
    function draw() {
      pop.textContent = '';
      var head = el('div', 'gf-adv-head', word('Refined search'));
      if (rules.length > 1) head.appendChild(select([['AND', phrase('Match every rule')], ['OR', phrase('Match any rule')]], any ? 'OR' : 'AND', word('How the rules join'), function(v) { any = v === 'OR'; }));
      pop.appendChild(head);
      rules.forEach(function(r, i) {
        var f = byName[r.field] || { name: r.field, label: r.field, kind: 'text' }, row = el('div', 'gf-adv-rule');
        row.appendChild(select(fields.map(function(x) { return [x.name, x.label]; }), r.field, word('Column'), function(v) {
          r.field = v; r.operator = opsOf(byName[v])[0][0]; r.values = ['']; draw();
        }));
        row.appendChild(select(opsOf(f), r.operator, word('Comparison'), function(v) { r.operator = v; draw(); }));
        var vals = el('div', 'gf-adv-vals'), n = /^is_/.test(r.operator) ? 0 : r.operator === 'between' ? 2 : 1;
        for (var k = 0; k < n; k++) (function(k) {
          if (f.options && f.options.length && (r.operator === 'equals' || r.operator === 'not_equals')) {
            vals.appendChild(select([['', phrase('Choose…')]].concat(f.options.map(function(o) { return [o.value, o.label]; })), r.values[k] || '', word('Value'), function(v) { r.values[k] = v; }));
            return;
          }
          var inp = el('input', 'form-control');
          inp.type = f.kind === 'date' ? 'date' : 'text';
          if (f.kind === 'number') inp.inputMode = 'decimal';
          inp.value = r.values[k] || '';
          inp.placeholder = n === 2 ? (k ? word('to') : word('from')) : word('value');
          inp.setAttribute('aria-label', n === 2 ? (k ? word('To') : word('From')) : word('Value'));
          inp.addEventListener('input', function() { r.values[k] = inp.value; });
          vals.appendChild(inp);
        })(k);
        row.appendChild(vals);
        var del = el('button', 'filament-icon-btn gf-adv-del', '\u00d7');
        del.type = 'button'; del.setAttribute('aria-label', word('Remove this rule'));
        del.addEventListener('click', function() { rules.splice(i, 1); if (!rules.length) rules.push(blank()); draw(); });
        row.appendChild(del);
        pop.appendChild(row);
      });
      var foot = el('div', 'gf-adv-foot'), add = el('button', 'btn btn-secondary btn-sm', word('Add a rule')), clear = el('button', 'btn btn-secondary btn-sm', word('Clear')), go = el('button', 'btn btn-primary btn-sm', word('Search'));
      add.type = clear.type = go.type = 'button';
      add.addEventListener('click', function() { rules.push(blank()); draw(); });
      clear.addEventListener('click', function() { rules = []; send(); });
      go.addEventListener('click', send);
      foot.appendChild(add); foot.appendChild(clear); foot.appendChild(go);
      pop.appendChild(foot);
    }
    function send() {
      var out = [];
      rules.forEach(function(r) {
        var f = byName[r.field] || {}, vals = r.values.map(function(v) {
          v = String(v).trim();
          return f.kind === 'number' && r.operator !== 'in' && r.operator !== 'not_in' ? v.replace(/[,\s]/g, '') : v;
        });
        var rule = { field: r.field, operator: r.operator };
        if (r.not) rule.not = true;
        if (r.operator === 'between') {
          if (!vals[0] && !vals[1]) return;
          if (!vals[0]) { rule.operator = 'less_or_equal'; rule.value = vals[1]; }
          else if (!vals[1]) { rule.operator = 'greater_or_equal'; rule.value = vals[0]; }
          else rule.values = [vals[0], vals[1]];
        } else if (r.operator === 'in' || r.operator === 'not_in') {
          rule.values = vals[0].split(',').map(function(v) { return v.trim(); }).filter(Boolean);
          if (!rule.values.length) return;
        } else if (!/^is_/.test(r.operator)) {
          if (!vals[0]) return;
          rule.value = vals[0];
        }
        out.push(rule);
      });
      hidden.value = out.length ? JSON.stringify({ conjunction: any ? 'OR' : 'AND', rules: out }) : '';
      hidden.disabled = !out.length;
      box.removeAttribute('open');
      if (form.requestSubmit) form.requestSubmit(); else form.submit();
    }
    // the drawing replaces what was clicked, which would read as a click outside
    pop.addEventListener('click', function(e) { e.stopPropagation(); });
    pop.addEventListener('keydown', function(e) {
      if (e.key === 'Enter' && e.target.tagName === 'INPUT') { e.preventDefault(); send(); }
    });
    if (!rules.length) rules.push(blank());
    draw();
  }
  document.addEventListener('change', function(e) {
    var box = !window.Alpine && e.target.closest && e.target.closest('[data-col-toggle]');
    var root = box && box.closest('[data-cols]');
    if (!root) return;
    var cols = columnState(root);
    cols[box.getAttribute('data-col-toggle')] = box.checked;
    if (root.getAttribute('data-cols-url')) {
      saveColumns(root, Object.keys(cols).filter(function(k) { return cols[k]; }));
    } else {
      try { localStorage.setItem(root.getAttribute('data-cols-key'), JSON.stringify(cols)); } catch (err) {}
    }
    applyColumns(root);
  });
  Filament.wireControls = function() {
    document.querySelectorAll('.gf-adv').forEach(wireRefined);
    if (window.Alpine) return;
    document.querySelectorAll('[data-cols]').forEach(applyColumns);
    document.querySelectorAll('.filament-relations-section').forEach(function(box) {
      var first = box.querySelector('[data-rel-tab]');
      if (!first || box.querySelector('[data-rel-tab].active')) return;
      var kept = null;
      try { kept = sessionStorage.getItem(relationKey()); } catch (err) {}
      var has = Array.prototype.some.call(box.querySelectorAll('[data-rel-tab]'), function(t) { return t.getAttribute('data-rel-tab') === kept; });
      showRelation(box, has ? kept : first.getAttribute('data-rel-tab'));
    });
  };

  // Form controls: steps and tabs, repeating rows, the text editors, tags,
  // colours, uploads, name/value lists and the activity log's filter. The
  // server renders their starting state (pkg/forms); these handlers listen
  // on the document, so rows added later and swapped pages work too.
  function up(el, sel) { return el && el.closest ? el.closest(sel) : null; }
  function each(root, sel, fn) { Array.prototype.forEach.call(root.querySelectorAll(sel), fn); }
  function changed(el) { el.dispatchEvent(new Event('input', { bubbles: true })); el.dispatchEvent(new Event('change', { bubbles: true })); }

  // Steps (wizard) and tabs
  function own(root, sel) { return Array.prototype.filter.call(root.querySelectorAll(sel), function(el) { return up(el, '[data-steps]') === root; }); }
  function showStep(root, n) {
    var wizard = root.getAttribute('data-steps') === 'wizard', total = +root.getAttribute('data-total');
    root.setAttribute('data-step', n);
    if (n > +root.getAttribute('data-max-step')) root.setAttribute('data-max-step', n);
    own(root, '[data-step-pane]').forEach(function(p) { p.style.display = +p.getAttribute('data-step-pane') === n ? 'block' : 'none'; });
    own(root, '[data-step-go]').forEach(function(b) {
      var i = +b.getAttribute('data-step-go');
      b.classList.toggle('is-current', i === n);
      if (!wizard) { b.setAttribute('aria-selected', i === n ? 'true' : 'false'); return; }
      b.classList.toggle('is-done', i < n);
      if (i === n) b.setAttribute('aria-current', 'step'); else b.removeAttribute('aria-current');
      if (i === n) own(root, '[data-step-title]').forEach(function(t) { t.textContent = b.getAttribute('data-title'); });
    });
    if (!wizard) return;
    own(root, '[data-step-count]').forEach(function(c) { c.textContent = n; });
    own(root, '.wizard-progress-bar').forEach(function(b) { b.style.width = n / total * 100 + '%'; });
    own(root, '.wizard-btn-prev').forEach(function(b) { b.hidden = n <= 1; });
    own(root, '.wizard-btn-next').forEach(function(b) { b.hidden = n >= total; });
    own(root, '.wizard-btn-submit').forEach(function(b) { b.hidden = n < total; });
  }
  function stepValid(root) {
    var pane = own(root, '[data-step-pane="' + root.getAttribute('data-step') + '"]')[0];
    var bad = pane && Array.prototype.find.call(pane.querySelectorAll('input, select, textarea'), function(el) { return el.willValidate && !el.validity.valid; });
    if (bad) bad.reportValidity();
    return !bad;
  }
  function goStep(root, n) {
    var at = +root.getAttribute('data-step'), free = root.getAttribute('data-steps') === 'tabs' || root.getAttribute('data-skippable') === 'true';
    if (n < 1 || n === at) return;
    if (!free && n > at && (n > Math.max(at + 1, +root.getAttribute('data-max-step')) || !stepValid(root))) return;
    showStep(root, n);
    var box = root.getBoundingClientRect();
    if (box.top < 0) root.scrollIntoView();
  }
  // Saving with something missing in a hidden step, tab or folded row: the
  // browser can't point at a hidden field, so open the first one.
  var revealed = false;
  document.addEventListener('invalid', function(e) {
    if (revealed) return;
    revealed = true;
    setTimeout(function() { revealed = false; }, 0);
    for (var pane = up(e.target, '[data-step-pane]'); pane; pane = up(pane.parentNode, '[data-step-pane]')) {
      if (pane.style.display === 'none') showStep(up(pane, '[data-steps]'), +pane.getAttribute('data-step-pane'));
    }
    var body = up(e.target, '.repeater-item-body');
    if (body && body.hidden) foldRow(up(body, '.repeater-item-row'), false);
  }, true);

  // Repeating rows
  function rowsOf(list) { return Array.prototype.filter.call(list.children, function(r) { return r.classList.contains('repeater-item-row'); }); }
  function foldRow(row, fold) {
    var body = row.querySelector('.repeater-item-body'), btn = row.querySelector('[data-repeater-collapse]');
    if (body) body.hidden = fold;
    if (btn) btn.setAttribute('aria-expanded', fold ? 'false' : 'true');
  }
  function refreshRows(root) {
    var rows = rowsOf(root.querySelector('[data-repeater-list]')), min = +root.getAttribute('data-min'), max = +root.getAttribute('data-max');
    rows.forEach(function(row, i) {
      each(row, '[data-repeater-number]', function(t) { t.textContent = t.getAttribute('data-repeater-number') + '#' + (i + 1); });
      each(row, '[data-repeater-remove]', function(b) { b.hidden = rows.length <= min; });
    });
    each(root, '[data-repeater-add]', function(b) { b.hidden = max > 0 && rows.length >= max; });
  }
  function nextIndex(root) {
    var n = +root.getAttribute('data-next');
    root.setAttribute('data-next', n + 1);
    return n;
  }
  function addRow(root) {
    var pick = root.querySelector('.builder-add select'), tpl = null;
    Array.prototype.forEach.call(root.children, function(c) {
      if (c.tagName === 'TEMPLATE' && (!pick || c.getAttribute('data-block') === pick.value)) tpl = c;
    });
    if (!tpl) return;
    var list = root.querySelector('[data-repeater-list]');
    list.insertAdjacentHTML('beforeend', tpl.innerHTML.replace(/__INDEX__/g, nextIndex(root)));
    refreshRows(root);
    Filament.wireForms();
    Filament.conditions.apply();
    var first = list.lastElementChild.querySelector('input:not([type=hidden]), select, textarea');
    if (first) first.focus();
  }
  // The server orders rows by the index in their names, so after a move
  // every row takes a new, higher index in its new order.
  function reindexRows(root) {
    var head = root.getAttribute('data-repeater') + '[';
    rowsOf(root.querySelector('[data-repeater-list]')).forEach(function(row) {
      var n = nextIndex(root);
      each(row, '[name]', function(el) {
        var name = el.getAttribute('name');
        if (name.indexOf(head) !== 0) return;
        var on = el.checked; // renaming a radio can untick it
        el.setAttribute('name', head + n + name.slice(name.indexOf(']', head.length)));
        if (on) el.checked = true;
      });
    });
  }

  // Tags: the hidden input holds them, the chips show them
  function tagList(root) { return Array.prototype.map.call(root.querySelectorAll('[data-tag]'), function(c) { return c.getAttribute('data-tag'); }); }
  function syncTags(root) {
    var tags = tagList(root), value = root.querySelector('[data-tags-value]');
    value.value = tags.join(root.getAttribute('data-separator'));
    each(root, '[data-tag-add]', function(b) { b.hidden = tags.indexOf(b.getAttribute('data-tag-add')) >= 0; });
    changed(value);
  }
  function addTags(root, text) {
    var input = root.querySelector('[data-tag-input]'), sep = root.getAttribute('data-separator'), max = +root.getAttribute('data-max');
    var left = [];
    (sep ? text.split(sep) : [text]).forEach(function(t) {
      t = t.trim();
      var have = tagList(root);
      if (!t || have.indexOf(t) >= 0) return;
      if (max > 0 && have.length >= max) { left.push(t); return; }
      var chip = document.createElement('span'), label = document.createElement('span'), x = document.createElement('button');
      chip.className = 'gf-tag'; chip.setAttribute('data-tag', t);
      label.textContent = t;
      x.type = 'button'; x.setAttribute('data-tag-remove', ''); x.setAttribute('aria-label', word('Remove')); x.textContent = '\u00d7';
      chip.appendChild(label); chip.appendChild(x);
      input.parentNode.insertBefore(chip, input);
    });
    input.value = left.join(sep || ' ');
    input.setCustomValidity(left.length ? word('At most {num} tags.', { num: max }) : '');
    if (left.length) input.reportValidity();
    syncTags(root);
  }

  // Rich text. Stored HTML reaches the editor only without its scripts.
  function cleanHTML(html) {
    var doc = new DOMParser().parseFromString('<body>' + html, 'text/html');
    each(doc, 'script, style, iframe, object, embed, link, meta, base, form, svg, math, template', function(el) { el.remove(); });
    each(doc, '*', function(el) {
      Array.prototype.slice.call(el.attributes).forEach(function(a) {
        var link = /^(href|src|action|formaction|xlink:href|srcset|poster|background)$/i.test(a.name);
        if (/^on/i.test(a.name) || link && !safeURL(a.value, el.tagName === 'IMG')) el.removeAttribute(a.name);
      });
    });
    return doc.body.innerHTML;
  }
  function safeURL(u, image) {
    u = u.replace(/[\u0000-\u0020]/g, '');
    return !/^[a-z][a-z0-9+.-]*:/i.test(u) || /^(https?|mailto|tel):/i.test(u) || !!image && /^data:image\/(png|jpe?g|gif|webp);/i.test(u);
  }
  function syncRich(root) {
    var area = root.querySelector('[data-rich-area]'), value = root.querySelector('[data-rich-value]');
    var empty = !area.textContent.trim() && !area.querySelector('img, hr, li, table');
    value.value = empty ? '' : area.innerHTML;
    area.classList.toggle('is-empty', empty);
    changed(value);
  }
  function richCommand(root, btn) {
    var area = root.querySelector('[data-rich-area]'), sel = window.getSelection();
    if (!sel.rangeCount || !area.contains(sel.anchorNode)) {
      area.focus();
      sel.selectAllChildren(area); sel.collapseToEnd();
    }
    if (btn.hasAttribute('data-rich-cmd')) {
      document.execCommand(btn.getAttribute('data-rich-cmd'), false, null);
    } else if (btn.hasAttribute('data-rich-block')) {
      var tag = btn.getAttribute('data-rich-block'), at = sel.anchorNode && sel.anchorNode.nodeType === 1 ? sel.anchorNode : sel.anchorNode && sel.anchorNode.parentNode;
      var inside = up(at, tag);
      if (inside && area.contains(inside) && inside !== area && tag === 'blockquote') document.execCommand('outdent');
      else document.execCommand('formatBlock', false, '<' + (inside && area.contains(inside) && inside !== area ? 'p' : tag) + '>');
    } else {
      var range = sel.getRangeAt(0).cloneRange(), url = (window.prompt(word('Link address:'), 'https://') || '').trim();
      if (!url || url === 'https://') return;
      if (!/^[a-z][a-z0-9+.-]*:|^[\/#]/i.test(url)) url = 'https://' + url;
      if (!safeURL(url)) return;
      area.focus(); sel.removeAllRanges(); sel.addRange(range);
      if (range.collapsed) {
        var a = document.createElement('a');
        a.href = url; a.textContent = url;
        document.execCommand('insertHTML', false, a.outerHTML);
      } else document.execCommand('createLink', false, url);
    }
    syncRich(root);
  }

  // Markdown
  function insertMarkdown(root, btn) {
    var ta = root.querySelector('[data-md-text]'), before = btn.getAttribute('data-md-before'), after = btn.getAttribute('data-md-after');
    var start = ta.selectionStart, end = ta.selectionEnd, v = ta.value;
    ta.focus();
    if (btn.getAttribute('data-md-each')) {
      start = v.lastIndexOf('\n', start - 1) + 1;
      var lines = v.slice(start, end).split('\n').map(function(l) { return before + l; }).join('\n');
      ta.setRangeText(lines, start, end, 'end');
    } else {
      var text = v.slice(start, end) || 'text';
      ta.setRangeText(before + text + after, start, end, 'end');
      ta.setSelectionRange(start + before.length, start + before.length + text.length);
    }
    changed(ta);
  }
  function markdownHTML(src) {
    function esc(s) { return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'); }
    function inline(s) {
      return esc(s).split(/(`[^`]+`)/).map(function(part) {
        if (/^`[^`]+`$/.test(part)) return '<code>' + part.slice(1, -1) + '</code>';
        return part.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, function(all, text, url) { return safeURL(url.replace(/&amp;/g, '&')) ? '<a href="' + url + '" target="_blank" rel="noopener">' + text + '</a>' : all; })
          .replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>').replace(/\*(.+?)\*/g, '<em>$1</em>').replace(/~~(.+?)~~/g, '<del>$1</del>');
      }).join('');
    }
    var out = [], open = '', para = [], code = null, m;
    function flush() { if (para.length) { out.push('<p>' + para.map(inline).join('<br>') + '</p>'); para = []; } }
    function block(tag) { flush(); if (open && open !== tag) out.push('</' + open + '>'); if (tag && open !== tag) out.push('<' + tag + '>'); open = tag; }
    src.replace(/\r/g, '').split('\n').forEach(function(l) {
      if (code !== null) { if (/^```/.test(l)) { out.push('<pre>' + esc(code.join('\n')) + '</pre>'); code = null; } else code.push(l); return; }
      if (/^```/.test(l)) { block(''); code = []; }
      else if ((m = /^(#{1,6}) +(.*)$/.exec(l))) { block(''); out.push('<h' + m[1].length + '>' + inline(m[2]) + '</h' + m[1].length + '>'); }
      else if ((m = /^\s*[-*+] +(.*)$/.exec(l))) { block('ul'); out.push('<li>' + inline(m[1]) + '</li>'); }
      else if ((m = /^\s*\d+[.)] +(.*)$/.exec(l))) { block('ol'); out.push('<li>' + inline(m[1]) + '</li>'); }
      else if ((m = /^> ?(.*)$/.exec(l))) { block('blockquote'); out.push(inline(m[1]) + '<br>'); }
      else if (/^(---+|\*\*\*+)$/.test(l)) { block(''); out.push('<hr>'); }
      else if (!l.trim()) block('');
      else { if (open) block(''); para.push(l); }
    });
    if (code !== null) out.push('<pre>' + esc(code.join('\n')) + '</pre>');
    block('');
    return out.join('') || '<p class="gf-hint">' + word('Nothing to preview') + '</p>';
  }

  // Uploads: what was picked shows at once; it is sent when the form is saved
  function setFiles(input, files) {
    var dt = new DataTransfer();
    files.forEach(function(f) { dt.items.add(f); });
    input.files = dt.files;
    input.__picked = files;
  }
  function freePreviews(root) { each(root, '[data-blob]', function(img) { URL.revokeObjectURL(img.src); }); }
  function showPicked(root) {
    var input = root.querySelector('[data-upload-input]'), files = input.__picked || [];
    freePreviews(root);
    if (root.getAttribute('data-upload') === 'avatar') {
      var img = root.querySelector('[data-upload-image]'), kept = root.querySelector('[data-upload-kept]');
      if (!img.hasAttribute('data-src')) img.setAttribute('data-src', img.getAttribute('src') || '');
      var src = files.length ? URL.createObjectURL(files[0]) : kept.value ? img.getAttribute('data-src') : '';
      if (files.length) img.setAttribute('data-blob', ''); else img.removeAttribute('data-blob');
      img.src = src; img.hidden = !src;
      root.querySelector('[data-upload-none]').hidden = !!src;
      root.querySelector('[data-upload-remove]').hidden = !files.length && !kept.value;
      return;
    }
    var list = root.querySelector('[data-upload-list]'), tpl = root.querySelector('[data-upload-row]');
    each(list, '[data-upload-picked]', function(li) { li.remove(); });
    // without "multiple" the new file replaces the kept one
    each(list, '[data-upload-kept]', function(li) { li.hidden = !input.multiple && files.length > 0; });
    files.forEach(function(f, i) {
      var li = tpl.content.firstElementChild.cloneNode(true);
      li.setAttribute('data-upload-picked', i);
      li.querySelector('.gf-file-name').textContent = f.name;
      if (/^image\//.test(f.type)) {
        var pic = document.createElement('img');
        pic.alt = ''; pic.src = URL.createObjectURL(f); pic.setAttribute('data-blob', '');
        li.querySelector('.gf-file-icon').replaceWith(pic);
      }
      list.appendChild(li);
    });
  }
  function pickFiles(root, files) {
    var input = root.querySelector('[data-upload-input]');
    files = Array.prototype.slice.call(files);
    if (!files.length && !input.multiple) return setFiles(input, input.__picked || []);
    setFiles(input, input.multiple ? (input.__picked || []).concat(files) : files.slice(0, 1));
    showPicked(root);
  }
  function removeFile(root, btn) {
    var input = root.querySelector('[data-upload-input]'), li = up(btn, 'li'), at = li && li.getAttribute('data-upload-picked');
    if (!li) { // the avatar: first the new picture, then the kept one
      if ((input.__picked || []).length) setFiles(input, []); else root.querySelector('[data-upload-kept]').value = '';
      showPicked(root);
    } else if (at !== null) {
      setFiles(input, input.__picked.filter(function(f, i) { return i !== +at; }));
      showPicked(root);
    } else li.remove();
  }
  ['dragover', 'dragleave', 'drop'].forEach(function(type) {
    document.addEventListener(type, function(e) {
      var zone = up(e.target, '[data-upload-zone]');
      if (!zone) return;
      e.preventDefault();
      zone.classList.toggle('is-over', type === 'dragover');
      if (type === 'drop' && e.dataTransfer.files.length) pickFiles(up(zone, '[data-upload]'), e.dataTransfer.files);
    });
  });

  // Name and value rows
  function syncPairs(root) {
    var out = {}, json = root.querySelector('[data-kv-json]');
    each(root, '[data-kv-row]', function(r) {
      var k = r.querySelector('[data-kv-key]').value.trim();
      if (k) Object.defineProperty(out, k, { value: r.querySelector('[data-kv-value]').value, enumerable: true, configurable: true, writable: true });
    });
    json.value = JSON.stringify(out);
  }

  function filterTimeline(root) {
    var q = root.querySelector('[data-timeline-search]').value.trim().toLowerCase(), ev = root.querySelector('[data-timeline-event]').value;
    each(root, '.activity-timeline-item', function(it) {
      it.hidden = !!(ev && it.getAttribute('data-event') !== ev || q && it.getAttribute('data-search').indexOf(q) < 0);
    });
  }

  document.addEventListener('click', function(e) {
    var btn = up(e.target, 'button'), root;
    if (!btn) return;
    function has(name) { return btn.hasAttribute(name); }
    if (has('data-step-go')) goStep(up(btn, '[data-steps]'), +btn.getAttribute('data-step-go'));
    else if (has('data-step-by')) { root = up(btn, '[data-steps]'); goStep(root, +root.getAttribute('data-step') + +btn.getAttribute('data-step-by')); }
    else if (has('data-repeater-add')) addRow(up(btn, '[data-repeater]'));
    else if (has('data-repeater-remove')) {
      root = up(btn, '[data-repeater]');
      up(btn, '.repeater-item-row').remove();
      refreshRows(root);
    } else if (has('data-repeater-move')) {
      var row = up(btn, '.repeater-item-row'), down = btn.getAttribute('data-repeater-move') === '1', next = down ? row.nextElementSibling : row.previousElementSibling;
      if (!next) return;
      root = up(btn, '[data-repeater]');
      row.parentNode.insertBefore(down ? next : row, down ? row : next);
      reindexRows(root); refreshRows(root); btn.focus();
    } else if (has('data-repeater-collapse')) foldRow(up(btn, '.repeater-item-row'), btn.getAttribute('aria-expanded') === 'true');
    else if (has('data-tag-remove')) { root = up(btn, '[data-tags]'); up(btn, '[data-tag]').remove(); syncTags(root); root.querySelector('[data-tag-input]').focus(); }
    else if (has('data-tag-add')) addTags(up(btn, '[data-tags]'), btn.getAttribute('data-tag-add'));
    else if (up(btn, '[data-rich] .gf-toolbar')) richCommand(up(btn, '[data-rich]'), btn);
    else if (has('data-md-before')) insertMarkdown(up(btn, '[data-md]'), btn);
    else if (has('data-md-tab')) {
      root = up(btn, '[data-md]');
      var write = btn.getAttribute('data-md-tab') === 'write', view = root.querySelector('[data-md-preview]');
      each(root, '[data-md-tab]', function(b) { b.classList.toggle('is-current', b === btn); });
      each(root, '[data-md-write]', function(el) { el.hidden = !write; });
      view.hidden = write;
      if (!write) view.innerHTML = markdownHTML(root.querySelector('[data-md-text]').value);
    } else if (has('data-color-preset')) { root = up(btn, '[data-color]').querySelector('[data-color-text]'); root.value = btn.getAttribute('data-color-preset'); changed(root); }
    else if (has('data-upload-remove')) removeFile(up(btn, '[data-upload]'), btn);
    else if (has('data-kv-add')) {
      root = up(btn, '[data-kv]');
      var rows = root.querySelector('[data-kv-rows]');
      rows.appendChild(root.querySelector('template').content.cloneNode(true));
      rows.lastElementChild.querySelector('input').focus();
    } else if (has('data-kv-remove')) { root = up(btn, '[data-kv]'); up(btn, '[data-kv-row]').remove(); syncPairs(root); }
    else if (has('data-timeline-diff')) { var open = btn.getAttribute('aria-expanded') !== 'true'; btn.setAttribute('aria-expanded', open ? 'true' : 'false'); btn.nextElementSibling.hidden = !open; }
  });
  // a toolbar button must not take the selection out of the editor
  document.addEventListener('mousedown', function(e) { if (up(e.target, '.gf-toolbar button')) e.preventDefault(); });
  document.addEventListener('input', function(e) {
    var t = e.target;
    if (!t.hasAttribute) return;
    if (t.hasAttribute('data-rich-area')) syncRich(up(t, '[data-rich]'));
    else if (t.hasAttribute('data-color-native')) { var text = up(t, '[data-color]').querySelector('[data-color-text]'); text.value = t.value; }
    else if (t.hasAttribute('data-color-text') && /^#[0-9a-f]{6}$/i.test(t.value)) up(t, '[data-color]').querySelector('[data-color-native]').value = t.value;
    else if (up(t, '[data-kv-row]')) syncPairs(up(t, '[data-kv]'));
    else if (t.hasAttribute('data-timeline-search')) filterTimeline(up(t, '[data-timeline]'));
    else if (t.hasAttribute('data-tag-input')) {
      var sep = up(t, '[data-tags]').getAttribute('data-separator');
      t.setCustomValidity('');
      if (sep && t.value.indexOf(sep) >= 0) addTags(up(t, '[data-tags]'), t.value);
    }
  });
  document.addEventListener('change', function(e) {
    var t = e.target;
    if (!t.hasAttribute) return;
    if (t.hasAttribute('data-upload-input')) pickFiles(up(t, '[data-upload]'), t.files);
    else if (t.hasAttribute('data-timeline-event')) filterTimeline(up(t, '[data-timeline]'));
    else if (t.hasAttribute('data-tag-input') && t.value.trim()) addTags(up(t, '[data-tags]'), t.value); // typed, then left without Enter
  });
  document.addEventListener('keydown', function(e) {
    var t = e.target;
    if (e.defaultPrevented || e.isComposing || !t.hasAttribute || t.tagName !== 'INPUT') return;
    if (t.hasAttribute('data-tag-input')) {
      var root = up(t, '[data-tags]');
      if (e.key === 'Enter') { e.preventDefault(); if (t.value.trim()) addTags(root, t.value); }
      else if (e.key === 'Backspace' && !t.value) { var chips = root.querySelectorAll('[data-tag]'); if (chips.length) { chips[chips.length - 1].remove(); syncTags(root); } }
      return;
    }
    // Enter in a step goes on to the next one instead of saving
    var pane = up(t, '.wizard-step-pane'), steps = pane && up(pane, '[data-steps]');
    if (e.key === 'Enter' && steps && +steps.getAttribute('data-step') < +steps.getAttribute('data-total') && ['button', 'submit', 'file'].indexOf(t.type) < 0) {
      e.preventDefault();
      goStep(steps, +steps.getAttribute('data-step') + 1);
    }
  });
  document.addEventListener('paste', function(e) {
    var area = up(e.target.nodeType === 1 ? e.target : e.target.parentNode, '[data-rich-area]'), html = area && e.clipboardData && e.clipboardData.getData('text/html');
    if (!html) return;
    e.preventDefault();
    document.execCommand('insertHTML', false, cleanHTML(html));
  });
  Filament.wireForms = function() {
    each(document, '[data-rich-area]:not([data-ready])', function(area) {
      area.setAttribute('data-ready', '');
      area.innerHTML = cleanHTML(up(area, '[data-rich]').querySelector('[data-rich-value]').value);
      area.classList.toggle('is-empty', !area.textContent.trim() && !area.children.length);
    });
    each(document, '[data-repeater]', refreshRows);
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
    var none = box.parentNode.querySelector('.gf-colf-is input[value="empty"]');
    if (none && none.checked) none.checked = false;
    sel.value = '';
    sel.form.submit();
  });

  // Table polish: a Compact/Comfortable row toggle and draggable column
  // edges (double-click an edge to reset). Both are remembered per browser;
  // widths per page. Run on load and after a boosted navigation.
  function initTables() {
    Filament.wireControls();
    Filament.wireForms();
    var compact = false;
    try { compact = localStorage.getItem('filament_density') === 'compact'; } catch (e) {}
    var narrow = false;
    try { narrow = localStorage.getItem('filament_columns') === 'narrow'; } catch (e) {}
    document.querySelectorAll('.filament-table-wrapper').forEach(wireScroll);
    document.querySelectorAll('.filament-table-root').forEach(function(root) {
      root.classList.toggle('filament-compact', compact);
      var btn = root.querySelector('[data-density-toggle]');
      if (btn) {
        btn.setAttribute('aria-pressed', compact ? 'true' : 'false');
      }
      root.classList.toggle('filament-narrow', narrow);
      btn = root.querySelector('[data-width-toggle]');
      if (btn) {
        btn.setAttribute('aria-pressed', narrow ? 'true' : 'false');
        btn.title = narrow ? word('Full-width columns') : word('Narrow columns');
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
  // Narrow columns take as little room as their longest word; full-width ones
  // keep their text on a line, and the list scrolls sideways.
  document.addEventListener('click', function(e) {
    if (!e.target.closest || !e.target.closest('[data-width-toggle]')) return;
    var next = !document.querySelector('.filament-table-root.filament-narrow');
    try { localStorage.setItem('filament_columns', next ? 'narrow' : 'full'); } catch (err) {}
    initTables();
  });
  // Pressing and holding a row marks it, to read along it or scroll without
  // losing it. The click that ends the press does nothing, so the row does not
  // open. Holding it again, holding another one or Escape takes the mark off.
  (function() {
    var timer = 0, x = 0, y = 0, held = false;
    function rowAt(el) {
      if (!el.closest || el.closest('input, select, textarea, label, .gf-pick, .drag-handle, .col-resize, .table-cell-actions, .rp-pop, [draggable="true"]')) return null;
      var row = el.closest('.filament-table tbody tr, .rp-table tbody tr');
      return row && !row.querySelector(':scope > .filament-group-cell') ? row : null;
    }
    function release(root) { root.querySelectorAll('tr.gf-held').forEach(function(r) { r.classList.remove('gf-held'); }); }
    function stop() { clearTimeout(timer); }
    document.addEventListener('pointerdown', function(e) {
      stop();
      held = false;
      var row = e.isPrimary && e.button === 0 && rowAt(e.target);
      if (!row) return;
      x = e.clientX; y = e.clientY;
      timer = setTimeout(function() {
        var was = row.classList.contains('gf-held');
        held = true;
        release(document);
        row.classList.toggle('gf-held', !was);
      }, 450);
    }, true);
    document.addEventListener('pointermove', function(e) {
      if (Math.abs(e.clientX - x) > 8 || Math.abs(e.clientY - y) > 8) stop();
    }, { passive: true });
    document.addEventListener('pointerup', stop, true);
    document.addEventListener('pointercancel', stop, true);
    document.addEventListener('dragstart', stop, true);
    window.addEventListener('click', function(e) {
      if (!held) return;
      held = false;
      if (!e.detail) return; // a key, not the press
      e.preventDefault();
      e.stopImmediatePropagation();
    }, true);
    // the menu a phone opens for a long press on a link
    document.addEventListener('contextmenu', function(e) {
      if (held && rowAt(e.target)) e.preventDefault(); else stop();
    });
    document.addEventListener('keydown', function(e) {
      // the first Escape closes an open panel
      if (e.key === 'Escape' && !document.querySelector('.rp-pop-trigger[aria-expanded="true"], .rp-calc[aria-expanded="true"]')) release(document);
    }, true);
  })();

  // A wide list scrolls sideways. Its scrollbar would be below the last row,
  // out of sight, so one that moves with it sticks to the bottom of the window.
  function wireScroll(box) {
    if (box.__hscroll || !box.closest('.filament-table-root') || !window.ResizeObserver) return;
    var table = box.querySelector('table.filament-table');
    if (!table) return;
    box.__hscroll = true;
    var old = box.nextElementSibling;
    if (old && old.classList.contains('gf-hscroll')) old.remove(); // of a list replaced by polling
    var bar = document.createElement('div'), inner = document.createElement('div');
    bar.className = 'gf-hscroll';
    bar.setAttribute('aria-hidden', 'true');
    bar.tabIndex = -1;
    bar.hidden = true;
    bar.appendChild(inner);
    box.after(bar);
    function size() {
      var wide = box.scrollWidth > box.clientWidth + 1;
      bar.hidden = !wide;
      box.classList.toggle('gf-has-hscroll', wide);
      inner.style.width = box.scrollWidth + bar.clientWidth - box.clientWidth + 'px';
      bar.scrollLeft = box.scrollLeft;
    }
    box.addEventListener('scroll', function() {
      box.classList.toggle('gf-scrolled', Math.abs(box.scrollLeft) > 1);
      if (Math.abs(bar.scrollLeft - box.scrollLeft) > 1) bar.scrollLeft = box.scrollLeft;
    }, { passive: true });
    bar.addEventListener('scroll', function() {
      if (Math.abs(bar.scrollLeft - box.scrollLeft) > 1) box.scrollLeft = bar.scrollLeft;
    }, { passive: true });
    var seen = new ResizeObserver(size);
    seen.observe(box);
    seen.observe(table);
  }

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
  // A recording that is playing would stop if its element were replaced.
  function playing(el) {
    return Array.prototype.some.call(el.querySelectorAll('audio, video'), function(m) { return !m.paused && !m.ended; });
  }
  function startPolling() {
    document.querySelectorAll('[hx-get][hx-trigger^="every "]').forEach(function(el) {
      if (el.__polling) return;
      var ms = pollInterval(el.getAttribute('hx-trigger'));
      if (!ms) return;
      el.__polling = true;
      var busy = false;
      var timer = setInterval(function() {
        if (!el.isConnected) { if (!Filament.tabs.holds(el)) clearInterval(timer); return; }
        if (busy || document.hidden || el.contains(document.activeElement) || el.querySelector('input[type=checkbox]:checked') || playing(el)) return;
        busy = true;
        fetch(el.getAttribute('hx-get'), { headers: { 'Accept': 'text/html', 'X-Filament-Poll': '1' }, credentials: 'same-origin' })
          .then(function(res) { return res.ok && !res.redirected ? res.text() : null; })
          .then(function(text) {
            busy = false;
            if (!text || !el.isConnected || el.contains(document.activeElement) || playing(el)) return;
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
