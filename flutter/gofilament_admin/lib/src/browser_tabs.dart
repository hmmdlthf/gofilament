import 'dart:math' as math;

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'controller.dart';
import 'i18n.dart';
import 'responsive.dart';
import 'theme.dart';

/// An open tab as the row of tabs and the cards show it (Go:
/// Panel.BrowserTabs). The shell holds the tabs themselves.
@immutable
class BrowserTab {
  const BrowserTab({
    required this.id,
    required this.title,
    required this.icon,
    this.pinned = false,
    this.active = false,
    this.closable = true,
  });

  final int id;
  final String title;
  final IconData icon;
  final bool pinned;
  final bool active;

  /// False for the only tab on the home screen: closing it would open the
  /// same again.
  final bool closable;
}

/// What people do with tabs. The shell does it.
abstract interface class BrowserTabActions {
  void select(int id);
  void close(int id);
  void closeOthers(int id);
  void closeAfter(int id);
  void openNew();
  void duplicate(int id);
  void reload(int id);
  void togglePin(int id);
  void move(int id, int to);
  void reopen();
  bool get canReopen;
}

/// Tells the screens in a tab whether their tab is the one on screen. A tab
/// that is left keeps its screens as they are.
class AdminTabScope extends InheritedWidget {
  const AdminTabScope({super.key, required this.active, required super.child});

  final bool active;

  /// Whether the tab around [context] is on screen; true without tabs.
  static bool isActive(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<AdminTabScope>()?.active ??
      true;

  @override
  bool updateShouldNotify(AdminTabScope old) => active != old.active;
}

/// Whether the user sees the screen [context] is on: no page or dialog is
/// above it, in its tab or over the whole app, and its tab is on screen.
bool screenInFront(BuildContext context) {
  if (ModalRoute.of(context)?.isCurrent == false) return false;
  final tab = context.getInheritedWidgetOfExactType<AdminTabScope>();
  if (tab == null) return true;
  if (!tab.active) return false;
  final shell = Navigator.of(context).context;
  return ModalRoute.of(shell)?.isCurrent != false;
}

/// Loads a screen again when its tab is opened after records were changed
/// elsewhere.
mixin RefreshOnReturn<T extends StatefulWidget> on State<T> {
  bool _onScreen = true;
  int _writes = 0;

  AdminController get tabAdmin;
  void refreshOnReturn();

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final now = AdminTabScope.isActive(context);
    if (now == _onScreen) return;
    _onScreen = now;
    if (!now) {
      _writes = tabAdmin.writes;
    } else if (_writes != tabAdmin.writes) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) refreshOnReturn();
      });
    }
  }
}

/// The tabs in the top bar of tablets and desktops, as in a browser: the
/// active tab is joined to the page below, tabs get narrower as more are
/// open, and then the row scrolls.
class BrowserTabStrip extends StatefulWidget {
  const BrowserTabStrip(
      {super.key,
      required this.tabs,
      required this.actions,
      required this.ground});

  final List<BrowserTab> tabs;
  final BrowserTabActions actions;

  /// The colour of the top of the page, which the active tab is part of.
  final Color ground;

  /// The height of the bar, and the space over the tabs in it.
  static const double height = 48;
  static const double topGap = 8;

  /// The bar behind the tabs.
  static Color barColor(ColorScheme scheme) => Color.alphaBlend(
      scheme.onSurfaceVariant.withValues(alpha: 0.14), scheme.surface);

  @override
  State<BrowserTabStrip> createState() => _BrowserTabStripState();
}

class _BrowserTabStripState extends State<BrowserTabStrip> {
  static const _pinnedWidth = 44.0;
  static const _maxWidth = 232.0;
  static const _side = 10.0;

  final _scroll = ScrollController();
  double _width = _maxWidth;

  List<BrowserTab> get _tabs => widget.tabs;

  static int _activeId(List<BrowserTab> tabs) =>
      tabs.firstWhere((t) => t.active, orElse: () => tabs.first).id;

  @override
  void didUpdateWidget(BrowserTabStrip old) {
    super.didUpdateWidget(old);
    if (_activeId(old.tabs) != _activeId(_tabs) ||
        old.tabs.length != _tabs.length) {
      _showActive();
    }
  }

  @override
  void initState() {
    super.initState();
    _showActive();
  }

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  void _showActive() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_scroll.hasClients) return;
      var start = _side;
      for (final t in _tabs) {
        final width = t.pinned ? _pinnedWidth : _width;
        if (t.active) {
          final at = _scroll.position;
          final to = start < at.pixels
              ? start - _side
              : math.max(
                  at.pixels, start + width + _side - at.viewportDimension);
          final target = to.clamp(at.minScrollExtent, at.maxScrollExtent);
          if (target != at.pixels) _scroll.jumpTo(target);
          return;
        }
        start += width;
      }
    });
  }

  void _wheel(PointerSignalEvent e) {
    if (e is! PointerScrollEvent || !_scroll.hasClients) return;
    if (e.scrollDelta.dx.abs() > e.scrollDelta.dy.abs()) return;
    final at = _scroll.position;
    final to = (at.pixels + e.scrollDelta.dy)
        .clamp(at.minScrollExtent, at.maxScrollExtent);
    if (to == at.pixels) return;
    GestureBinding.instance.pointerSignalResolver
        .register(e, (_) => _scroll.jumpTo(to));
  }

  @override
  Widget build(BuildContext context) {
    final sizes = AdminSizes.of(context);
    final minWidth = sizes.isDesktop ? 104.0 : 132.0;
    return SizedBox(
      key: const Key('browser-tabs'),
      height: BrowserTabStrip.height,
      child: LayoutBuilder(builder: (context, box) {
        const plus = 44.0;
        final pinned = _tabs.where((t) => t.pinned).length;
        final free = box.maxWidth - plus - 2 * _side - pinned * _pinnedWidth;
        final wide = _tabs.length - pinned;
        _width = wide == 0
            ? _maxWidth
            : (free / wide).clamp(minWidth, _maxWidth).toDouble();
        final all = 2 * _side + pinned * _pinnedWidth + wide * _width;
        return Row(children: [
          SizedBox(
            width: math.max(0, math.min(all, box.maxWidth - plus)),
            child: Listener(
              onPointerSignal: _wheel,
              // Not a ReorderableListView: its global keys move a tab's
              // semantics while it is dragged, which Flutter asserts against.
              child: ReorderableList(
                controller: _scroll,
                scrollDirection: Axis.horizontal,
                padding: const EdgeInsets.symmetric(horizontal: _side),
                proxyDecorator: (child, _, __) =>
                    Material(color: Colors.transparent, child: child),
                itemCount: _tabs.length,
                onReorderItem: (from, to) =>
                    widget.actions.move(_tabs[from].id, to),
                itemBuilder: (context, i) {
                  final t = _tabs[i];
                  final tab = SizedBox(
                    width: t.pinned ? _pinnedWidth : _width,
                    child: _Tab(
                      tab: t,
                      actions: widget.actions,
                      only: _tabs.length == 1,
                      last: i == _tabs.length - 1,
                      // a line between two tabs at rest
                      line: i > 0 && !t.active && !_tabs[i - 1].active,
                      ground: widget.ground,
                    ),
                  );
                  // a finger scrolls the row, and drags a tab after a hold
                  return sizes.isDesktop
                      ? ReorderableDragStartListener(
                          key: ValueKey(t.id), index: i, child: tab)
                      : ReorderableDelayedDragStartListener(
                          key: ValueKey(t.id), index: i, child: tab);
                },
              ),
            ),
          ),
          SizedBox(
            width: plus,
            child: Padding(
              padding: const EdgeInsets.only(top: BrowserTabStrip.topGap - 2),
              child: IconButton(
                key: const Key('new-tab'),
                tooltip: tr('New tab'),
                visualDensity: VisualDensity.compact,
                icon: const Icon(Icons.add, size: 20),
                onPressed: widget.actions.openNew,
              ),
            ),
          ),
        ]);
      }),
    );
  }
}

class _Tab extends StatefulWidget {
  const _Tab(
      {required this.tab,
      required this.actions,
      required this.only,
      required this.last,
      required this.line,
      required this.ground});

  final BrowserTab tab;
  final BrowserTabActions actions;
  final bool only;
  final bool last;
  final bool line;
  final Color ground;

  @override
  State<_Tab> createState() => _TabState();
}

class _TabState extends State<_Tab> {
  bool _hover = false;

  BrowserTab get tab => widget.tab;
  bool get _closes => tab.closable && !tab.pinned;

  Future<void> _menu(Offset at) async {
    final a = widget.actions;
    final overlay =
        Overlay.of(context, rootOverlay: true).context.findRenderObject()!
            as RenderBox;
    PopupMenuItem<VoidCallback> item(String text, VoidCallback run,
            {bool enabled = true}) =>
        PopupMenuItem(
            value: run, enabled: enabled, height: 38, child: Text(text));
    final run = await showMenu<VoidCallback>(
      context: context,
      useRootNavigator: true,
      position: RelativeRect.fromRect(
          overlay.globalToLocal(at) & Size.zero, Offset.zero & overlay.size),
      items: [
        item(tr('Reload tab'), () => a.reload(tab.id)),
        item(tr('Duplicate tab'), () => a.duplicate(tab.id)),
        item(tab.pinned ? tr('Unpin tab') : tr('Pin tab'),
            () => a.togglePin(tab.id)),
        const PopupMenuDivider(),
        item(tr('Close tab'), () => a.close(tab.id), enabled: tab.closable),
        item(tr('Close other tabs'), () => a.closeOthers(tab.id),
            enabled: !widget.only),
        item(tr('Close the tabs after it'), () => a.closeAfter(tab.id),
            enabled: !widget.last),
        item(tr('Reopen closed tab'), a.reopen, enabled: a.canReopen),
      ],
    );
    run?.call();
  }

  @override
  Widget build(BuildContext context) {
    // the active tab is part of the page, also under a bar with its own colours
    final theme = tab.active
        ? AdminBarTheme.pageTheme(context)
        : Theme.of(context);
    final scheme = theme.colorScheme;
    final touch = !AdminSizes.of(context).isDesktop;
    final color = tab.active
        ? scheme.onSurface
        : (_hover ? scheme.onSurface : scheme.onSurfaceVariant);
    final icon = Icon(tab.icon,
        size: 16, color: tab.active ? scheme.primary : color);
    return Semantics(
      container: true,
      selected: tab.active,
      label: tab.pinned ? tab.title : null,
      child: CallbackShortcuts(
        bindings: {
          if (_closes)
            const SingleActivator(LogicalKeyboardKey.delete): () =>
                widget.actions.close(tab.id),
        },
        child: MouseRegion(
          onEnter: (_) => setState(() => _hover = true),
          onExit: (_) => setState(() => _hover = false),
          child: Listener(
            onPointerDown: (e) {
              if (e.buttons == kMiddleMouseButton && _closes) {
                widget.actions.close(tab.id);
              }
            },
            child: CustomPaint(
              painter: _TabPainter(
                fill: tab.active
                    ? widget.ground
                    : (_hover ? scheme.surface.withValues(alpha: 0.55) : null),
                joined: tab.active,
                line: widget.line && !_hover
                    ? scheme.onSurfaceVariant.withValues(alpha: 0.4)
                    : null,
                rtl: Directionality.of(context) == TextDirection.rtl,
              ),
              child: Padding(
                padding: const EdgeInsets.only(top: BrowserTabStrip.topGap),
                child: Tooltip(
                  message: tab.title,
                  waitDuration: const Duration(milliseconds: 600),
                  child: InkWell(
                    key: Key('tab-${tab.id}'),
                    borderRadius:
                        const BorderRadius.vertical(top: Radius.circular(10)),
                    hoverColor: Colors.transparent,
                    onTap: () => widget.actions.select(tab.id),
                    onSecondaryTapUp: (d) => _menu(d.globalPosition),
                    child: tab.pinned
                        ? Center(child: icon)
                        : Row(children: [
                            const SizedBox(width: 12),
                            icon,
                            const SizedBox(width: 8),
                            Expanded(
                              child: Text(tab.title,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: theme.textTheme.bodySmall?.copyWith(
                                      fontSize: 13,
                                      color: color,
                                      fontWeight: tab.active
                                          ? FontWeight.w600
                                          : FontWeight.w500)),
                            ),
                            if (_closes)
                              _CloseButton(
                                  tab: tab,
                                  actions: widget.actions,
                                  size: touch ? 30 : 20,
                                  color: scheme.onSurfaceVariant),
                            SizedBox(width: touch ? 2 : 7),
                          ]),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _CloseButton extends StatelessWidget {
  const _CloseButton(
      {required this.tab,
      required this.actions,
      required this.size,
      required this.color});

  final BrowserTab tab;
  final BrowserTabActions actions;
  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) => Semantics(
        button: true,
        label: '${tr('Close tab')}: ${tab.title}',
        child: InkResponse(
          key: Key('close-tab-${tab.id}'),
          radius: size / 2,
          onTap: () => actions.close(tab.id),
          child: SizedBox(
            width: size,
            height: size,
            child: Icon(Icons.close,
                size: size > 32 ? 18 : 14,
                color: color),
          ),
        ),
      );
}

/// A tab's shape: round at the top and, for the active one, curving out into
/// the page below it.
class _TabPainter extends CustomPainter {
  const _TabPainter(
      {required this.fill,
      required this.joined,
      required this.line,
      required this.rtl});

  final Color? fill;
  final bool joined;
  final Color? line;
  final bool rtl;

  @override
  void paint(Canvas canvas, Size size) {
    const top = BrowserTabStrip.topGap, r = 10.0;
    final w = size.width, h = size.height;
    if (line != null) {
      canvas.drawRect(
          Rect.fromLTWH(rtl ? w - 1 : 0, top + 12, 1, 16), Paint()..color = line!);
    }
    if (fill == null) return;
    final out = joined ? r : 0.0;
    const round = Radius.circular(r);
    final path = Path()..moveTo(-out, h);
    if (joined) path.arcToPoint(Offset(0, h - r), radius: round, clockwise: false);
    path
      ..lineTo(0, top + r)
      ..arcToPoint(const Offset(r, top), radius: round)
      ..lineTo(w - r, top)
      ..arcToPoint(Offset(w, top + r), radius: round)
      ..lineTo(w, h - (joined ? r : 0));
    if (joined) {
      path.arcToPoint(Offset(w + r, h), radius: round, clockwise: false);
    }
    canvas.drawPath(path..close(), Paint()..color = fill!);
  }

  @override
  bool shouldRepaint(_TabPainter old) =>
      fill != old.fill ||
      joined != old.joined ||
      line != old.line ||
      rtl != old.rtl;
}

/// Phones: the number of open tabs in the top bar, as mobile browsers have.
class BrowserTabCount extends StatelessWidget {
  const BrowserTabCount({super.key, required this.count, required this.onTap});

  final int count;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final color = Theme.of(context).colorScheme.onSurfaceVariant;
    return IconButton(
      key: const Key('tab-count'),
      tooltip: tr('{count} open tabs', {'count': '$count'}),
      onPressed: onTap,
      icon: Container(
        width: 22,
        height: 22,
        alignment: Alignment.center,
        decoration: BoxDecoration(
            border: Border.all(color: color, width: 2),
            borderRadius: BorderRadius.circular(6)),
        child: Text(count > 99 ? '99+' : '$count',
            textScaler: TextScaler.noScaling,
            style: TextStyle(
                color: color,
                fontSize: 11,
                height: 1,
                fontWeight: FontWeight.w700)),
      ),
    );
  }
}

/// Phones: every open tab as a card, two beside each other. A card closes
/// with its button or a swipe to the side.
class BrowserTabOverview extends StatelessWidget {
  const BrowserTabOverview(
      {super.key,
      required this.tabs,
      required this.changes,
      required this.actions});

  final List<BrowserTab> Function() tabs;
  final Listenable changes;
  final BrowserTabActions actions;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
        listenable: changes,
        builder: (context, _) {
          final all = tabs();
          return Scaffold(
            appBar: AppBar(
              automaticallyImplyLeading: false,
              title: Text(tr('{count} open tabs', {'count': '${all.length}'})),
              actions: [
                CloseButton(onPressed: () => Navigator.of(context).pop()),
                const SizedBox(width: 4),
              ],
            ),
            body: GridView.builder(
              padding: const EdgeInsets.all(12),
              gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
                  maxCrossAxisExtent: 240,
                  mainAxisExtent: 152,
                  crossAxisSpacing: 12,
                  mainAxisSpacing: 12),
              itemCount: all.length,
              itemBuilder: (context, i) => _card(context, all[i]),
            ),
            bottomNavigationBar: SafeArea(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 8, 12, 10),
                child: FilledButton.icon(
                  key: const Key('new-tab'),
                  icon: const Icon(Icons.add),
                  label: Text(tr('New tab')),
                  onPressed: () {
                    Navigator.of(context).pop();
                    actions.openNew();
                  },
                ),
              ),
            ),
          );
        },
      );

  Widget _card(BuildContext context, BrowserTab t) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final card = Semantics(
      container: true,
      selected: t.active,
      child: Material(
        color: scheme.surface,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(14),
          side: BorderSide(
              width: 2, color: t.active ? scheme.primary : theme.dividerColor),
        ),
        child: InkWell(
          key: Key('tab-${t.id}'),
          onTap: () {
            Navigator.of(context).pop();
            actions.select(t.id);
          },
          child: Column(children: [
            SizedBox(
              height: 40,
              child: Row(children: [
                const SizedBox(width: 10),
                Icon(t.pinned ? Icons.push_pin : t.icon,
                    size: 16,
                    color:
                        t.active ? scheme.primary : scheme.onSurfaceVariant),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(t.title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall?.copyWith(
                          fontSize: 13, fontWeight: FontWeight.w600)),
                ),
                if (t.closable)
                  _CloseButton(
                      tab: t,
                      actions: actions,
                      size: 40,
                      color: scheme.onSurfaceVariant),
              ]),
            ),
            Expanded(
              child: Container(
                margin: const EdgeInsets.fromLTRB(6, 0, 6, 6),
                alignment: Alignment.center,
                decoration: BoxDecoration(
                    color: theme.scaffoldBackgroundColor,
                    borderRadius: BorderRadius.circular(8)),
                child: Icon(t.icon,
                    size: 36,
                    color: (t.active
                            ? AdminPalette.of(context).color('primary', 500)
                            : scheme.onSurfaceVariant)
                        .withValues(alpha: 0.6)),
              ),
            ),
          ]),
        ),
      ),
    );
    return Dismissible(
      key: ValueKey(t.id),
      direction:
          t.closable ? DismissDirection.horizontal : DismissDirection.none,
      onDismissed: (_) => actions.close(t.id),
      child: card,
    );
  }
}
