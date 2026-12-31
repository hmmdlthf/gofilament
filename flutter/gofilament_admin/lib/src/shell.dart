import 'dart:convert';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'i18n.dart';

import 'account_hub.dart';
import 'browser_tabs.dart';
import 'controller.dart';
import 'global_search.dart';
import 'help/guide_bridge.dart';
import 'help/marks.dart';
import 'dashboard.dart';
import 'delegation.dart';
import 'icons.dart';
import 'login.dart';
import 'notifications.dart';
import 'offline_banner.dart';
import 'responsive.dart';
import 'season.dart';
import 'season_notice.dart';
import 'sign_in_options.dart';
import 'storefront_layout.dart';
import 'tenant_switcher.dart';
import 'topbar_meter.dart';
import 'resource_list.dart';
import 'theme.dart';
import 'workflow_map.dart';

class NavEntry {
  NavEntry(this.id, this.label, this.icon, this.group,
      {this.badge = '', this.folder = ''});

  final String id;
  final String label;
  final IconData icon;
  final String group;

  /// Count or label shown beside the entry ('' for none).
  final String badge;

  /// The folder of the group the entry is in ('' for none).
  final String folder;

  NavEntry _at(String group, String folder) =>
      NavEntry(id, label, icon, group, badge: badge, folder: folder);
}

/// A named part of the sidebar. A collapsible one opens and closes (Go:
/// Panel.CollapsibleNavigationGroups).
class _NavGroup {
  _NavGroup(this.name, {this.icon, this.collapsible = false});

  final String name;
  final IconData? icon;
  final bool collapsible;
  final entries = <NavEntry>[];

  /// The entries in runs: a run with a folder name is that folder.
  List<({String folder, List<NavEntry> entries})> get runs {
    final out = <({String folder, List<NavEntry> entries})>[];
    for (final e in entries) {
      if (out.isEmpty || out.last.folder != e.folder) {
        out.add((folder: e.folder, entries: []));
      }
      out.last.entries.add(e);
    }
    return out;
  }
}

/// How the open state of a group, or of a [folder] in it, is remembered.
String _navKey(String group, [String folder = '']) =>
    folder.isEmpty ? group : '$group/$folder';

/// The signed-in layout: grouped sidebar, top bar and the current page.
class AdminShell extends StatefulWidget {
  const AdminShell({super.key, required this.admin});

  final AdminController admin;

  @override
  State<AdminShell> createState() => _AdminShellState();
}

/// A tab of the shell: a screen of the menu and what is open above it. A
/// panel without Panel.BrowserTabs has one, and shows no tabs.
class _ShellTab {
  _ShellTab(this.current) : id = ++_ids;

  static int _ids = 0;
  final int id;

  /// The screen, as the menu names it (`dashboard`, `resource:<slug>`,
  /// `page:<id>`, `map:<id>`).
  String current;

  /// Record to open once after a deep link such as `#/resources/products/12`
  /// ("new" opens the create form).
  String? pendingRecord;

  /// [pendingRecord] came from a `<slug>/<id>/edit` link: open its form.
  bool pendingEdit = false;

  /// Filters and search a link carried (`?filter_status=open&search=x`),
  /// applied once to the list it opens.
  Map<String, String> pendingQuery = const {};

  /// Key of the list a link opened (a fresh list per link, kept across
  /// rebuilds); null for the plain list of the current resource.
  String? listKey;

  bool pinned = false;

  /// The tab next to it that it is shown side by side with (Go:
  /// Panel.BrowserTabs), and the part of the width the first of the two has.
  _ShellTab? mate;
  double part = 0.5;

  /// Opened with the + button and still on the home screen: the next screen
  /// opens in it.
  bool fresh = false;

  /// When it was last on screen, to find the one unused the longest.
  int used = 0;

  /// Its screens exist. A tab from the last visit gets them when opened.
  bool built = false;

  /// Raised to make its screens anew.
  int generation = 0;

  NavigatorState? get navigatorState => routes.navigator;
  _TabRoutes routes = _TabRoutes();
  late List<NavigatorObserver> observers = [routes];

  /// The location of the record open above the list (null: none).
  String? get above => built ? routes.location : null;

  /// The id of that record, or of the one still to be opened.
  String? get record {
    final at = above;
    if (at != null && at.startsWith('/resources/')) {
      final parts = at.split('/');
      return parts.length > 3 ? parts[3] : null;
    }
    return built || pendingRecord == 'new' ? null : pendingRecord;
  }

  void popToFirst() => navigatorState?.popUntil((r) => r.isFirst);

  /// Gives up its screens; it opens them again when it is shown. The new
  /// navigator needs an observer of its own.
  void sleep() {
    pendingRecord = record;
    built = false;
    generation++;
    routes.onChange = null;
    routes = _TabRoutes();
    observers = [routes];
  }
}

/// The pages open in one tab.
class _TabRoutes extends NavigatorObserver {
  final _routes = <Route<dynamic>>[];
  VoidCallback? onChange;

  /// How much is open above the tab's screen: pages, menus and sheets.
  int get depth => _routes.isEmpty ? 0 : _routes.length - 1;

  /// Whether a page is above the tab's screen, not only a menu or a sheet.
  bool get hasPage => _routes.skip(1).any((r) => r is PageRoute);

  String? get location {
    for (final r in _routes.reversed) {
      final at = r.settings.arguments;
      if (at is AdminRouteLocation) return at.path;
    }
    return null;
  }

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) {
    _routes.add(route);
    onChange?.call();
  }

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) =>
      didRemove(route, previousRoute);

  @override
  void didRemove(Route<dynamic> route, Route<dynamic>? previousRoute) {
    _routes.remove(route);
    onChange?.call();
  }

  @override
  void didReplace({Route<dynamic>? newRoute, Route<dynamic>? oldRoute}) {
    final i = oldRoute == null ? -1 : _routes.indexOf(oldRoute);
    if (i >= 0) _routes.removeAt(i);
    if (newRoute != null) _routes.insert(i < 0 ? _routes.length : i, newRoute);
    onChange?.call();
  }
}

class _AdminShellState extends State<AdminShell> implements BrowserTabActions {
  static const _dashboard = 'dashboard';

  /// The open tabs, pinned ones first, and the one on screen.
  List<_ShellTab> _tabs = [_ShellTab(_dashboard)];
  late _ShellTab _tab = _tabs.first;

  String get _current => _tab.current;
  set _current(String v) => _tab.current = v;
  set _pendingRecord(String? v) => _tab.pendingRecord = v;
  set _pendingEdit(bool v) => _tab.pendingEdit = v;
  set _pendingQuery(Map<String, String> v) => _tab.pendingQuery = v;
  set _listKey(String? v) => _tab.listKey = v;

  /// What the panel opens on: its start page when it has one the user may
  /// open, else the dashboard.
  String get _home {
    final page = admin.startPage;
    return page == null ? _dashboard : 'page:${page.id}';
  }

  int _listGeneration = 0;

  /// Navigation badges the lists reported (nav id -> badge), newer than the
  /// schema's; '' hides one.
  final _badges = ValueNotifier<Map<String, String>>(const {});

  @override
  void initState() {
    super.initState();
    _linked = !const ['', '/'].contains(admin.initialLocation);
    _restoreFromLocation();
    _showLocation();
    admin.attachOpener(openUrl);
    admin.attachLocationOpener(_openPushed);
  }

  @override
  void dispose() {
    admin.attachOpener(null);
    admin.attachLocationOpener(null);
    _badges.dispose();
    _tabsChanged.dispose();
    _dropBefore.dispose();
    super.dispose();
  }

  void _cycleSidebar() {
    final modes = admin.sidebarOptions;
    admin.setSidebarMode(
        modes[(modes.indexOf(admin.sidebarMode) + 1) % modes.length]);
  }

  /// Deep links: `#/resources/<slug>[/<id>|/new]` and `#/pages/<id>`, so a
  /// refresh or a shared link lands on the same screen.
  void _restoreFromLocation() {
    if (admin.initialLocation.isEmpty) return;
    final parts =
        admin.initialLocation.split('/').where((p) => p.isNotEmpty).toList();
    // Drawn from a schema snapshot: pages wait for the live schema, which
    // decides who may open them (see build).
    if (!admin.schemaIsLive &&
        parts.isNotEmpty &&
        (parts[0] == 'pages' || parts[0] == 'maps')) {
      return;
    }
    if (parts.length >= 2 &&
        parts[0] == 'resources' &&
        admin.resource(parts[1]) != null) {
      _current = 'resource:${parts[1]}';
      if (parts.length >= 3) _pendingRecord = parts[2];
      _pendingEdit = parts.length >= 4 && parts[3] == 'edit';
    } else if (parts.length >= 2 &&
        parts[0] == 'maps' &&
        admin.workflowMap(parts[1]) != null) {
      _current = 'map:${parts[1]}';
    } else if (parts.length >= 2 && parts[0] == 'pages') {
      final page =
          admin.pages.where((p) => p.id == parts[1] && admin.canOpenPage(p));
      if (page.isNotEmpty) {
        if (page.first.fullscreen) {
          // full-screen pages (e.g. a till) open over the shell once it is built
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (mounted) _go('page:${parts[1]}');
          });
        } else {
          _current = 'page:${parts[1]}';
        }
      }
    }
    admin.initialLocation = '';
  }

  bool get _searchEnabled {
    final g = admin.schema['global_search'];
    return g is Map && g['enabled'] == true;
  }

  Future<void> _openSearch() async {
    final url = await showDialog<String>(
        context: context, builder: (_) => GlobalSearchDialog(admin: admin));
    if (url != null && mounted) openUrl(url);
  }

  /// Opens a panel URL from the server (`<panel>/<slug>[/<id>[/view|/edit]]`
  /// or a page): global search results, notifications, row links. A record
  /// opens as a row tap does (its view page when it has one); `/edit` opens
  /// its form. Returns false when the app has no screen for the URL.
  bool openUrl(String url) {
    final open = _target(url);
    if (open == null) return false;
    open();
    return true;
  }

  /// A location the platform pushed (on the web: the URL hash changed
  /// through back/forward, a typed hash or a link). It is a deliberate
  /// navigation, as the web panel's back button is: everything above the
  /// shell (a record view, a full-screen page, a dialog; unsaved form input
  /// is discarded) closes before the screen opens. A path the app has no
  /// screen for changes nothing and puts the current screen's hash back,
  /// except while the shell is drawn from the schema snapshot: then it is
  /// kept and opened, if it can be, once the live schema arrives.
  void _openPushed(String location) {
    final open = _target(location);
    if (open == null) {
      if (!admin.schemaIsLive) {
        admin.initialLocation =
            _withoutPanelPath(Uri.tryParse(location)?.path ?? location);
      } else {
        _publishLocation();
      }
      return;
    }
    Navigator.of(context).popUntil((route) => route.isFirst);
    if (admin.hasBrowserTabs) {
      final path = _withoutPanelPath(Uri.tryParse(location)?.path ?? location);
      final has = _tabs.where((t) => _locationOf(t) == path);
      if (has.isNotEmpty) {
        select(has.first.id);
        return;
      }
    }
    _tab.popToFirst();
    open();
  }

  /// [path] without the panel's path (`schema['path']`, e.g. `/admin`) in
  /// front, matched as whole segments.
  String _withoutPanelPath(String path) => admin.withoutPanelPath(path);

  /// What opening [url] does, or null when the app has no screen for it.
  VoidCallback? _target(String url) {
    final uri = Uri.tryParse(url);
    final path = _withoutPanelPath(uri?.path ?? url);
    final query = uri?.queryParameters ?? const <String, String>{};
    final parts = path.split('/').where((p) => p.isNotEmpty).toList();
    if (parts.isNotEmpty && parts[0] == 'resources') {
      parts.removeAt(0);
    } else if (parts.length >= 2 &&
        parts[0] == 'pages' &&
        admin.resource('pages') == null) {
      parts.removeAt(0); // `#/pages/<id>`, as the shell publishes it
    }
    if (parts.isEmpty) return () => _go(_home);
    if (parts.length >= 2 &&
        parts[0] == 'maps' &&
        admin.workflowMap(parts[1]) != null) {
      return () => _go('map:${parts[1]}');
    }
    if (admin.resource(parts[0]) != null) {
      return () {
        // a link on a record: the record stays, the link gets its own tab
        if (admin.hasBrowserTabs &&
            _beside == null &&
            _tab.routes.depth > 0) {
          _add('resource:${parts[0]}');
        } else {
          _tab.popToFirst();
        }
        setState(() {
          _tab.fresh = false;
          _current = 'resource:${parts[0]}';
          _pendingRecord = parts.length < 2
              ? null
              : (parts[1] == 'create' ? 'new' : parts[1]);
          _pendingEdit = parts.length >= 3 && parts[2] == 'edit';
          _pendingQuery = query;
          _listGeneration++;
          _listKey = '${parts[0]}#$_listGeneration';
        });
        _publishLocation();
      };
    }
    final page =
        admin.pages.where((p) => p.id == parts[0] && admin.canOpenPage(p));
    if (page.isEmpty) return null;
    return () => _go('page:${page.first.id}');
  }

  void _setBadge(String slug, String badge) {
    final id = 'resource:$slug';
    final current = _badges.value;
    if (current[id] == badge) return;
    _badges.value = {...current, id: badge};
  }

  /// The shown screen's list-level location: `/`, `/resources/<slug>`,
  /// `/maps/<id>` or `/pages/<id>`; with tabs or pages in the layout also the
  /// open record, `/resources/<slug>/<id>`.
  String get _location => _locationOf(_tab);

  String _locationOf(_ShellTab tab) {
    final current = tab.current, record = tab.record;
    if (admin.pagesInLayout && record != null) {
      return tab.above ?? '/resources/${current.substring(9)}/$record';
    }
    return current == _dashboard || current == _home
        ? '/'
        : (current.startsWith('resource:')
            ? '/resources/${current.substring(9)}'
            : (current.startsWith('map:')
                ? '/maps/${current.substring(4)}'
                : '/pages/${current.substring(5)}'));
  }

  /// Tells the controller ([AdminController.location]) which screen shows.
  void _showLocation() => admin.showLocation(_location);

  void _publishLocation() {
    admin.initialLocation = '';
    _showLocation();
    SystemNavigator.routeInformationUpdated(
        uri: Uri.parse(_location), replace: true);
    _keepTabs();
  }

  // ------------------------------------------------------------ tabs

  /// Notifies the tabs shown as cards.
  final _tabsChanged = ValueNotifier<int>(0);
  final _closed = <({String current, String? record, int at})>[];
  int _clock = 0;

  /// The user and tenant the tabs are of; null before they were restored.
  String? _tabsOf;

  /// The app was opened with a link to a screen.
  bool _linked = false;

  /// Tabs whose screens stay alive. The one unused the longest gives its
  /// screens up, and opens them again when it is chosen.
  static const _alive = 10;

  _ShellTab? _find(int id) {
    for (final t in _tabs) {
      if (t.id == id) return t;
    }
    return null;
  }

  bool _exists(String current) {
    if (current == _dashboard) return true;
    if (current.startsWith('resource:')) {
      return admin.resource(current.substring(9)) != null;
    }
    if (current.startsWith('map:')) {
      return admin.workflowMap(current.substring(4)) != null;
    }
    return admin.pages.any((p) =>
        'page:${p.id}' == current && !p.fullscreen && admin.canOpenPage(p));
  }

  /// Brings back the tabs this device kept, once the live schema says which
  /// screens there are. A link the app was opened with goes to its tab, or
  /// gets one. After a change of tenant only the screen on show stays.
  void _restoreTabs() {
    final of = '${admin.user['id'] ?? ''}|${admin.currentTenant}';
    if (_tabsOf == of) return;
    final first = _tabsOf == null;
    _tabsOf = of;
    if (!first) {
      _closed.clear();
      _tabs = [_tab = _ShellTab(_exists(_current) ? _current : _home)];
      return;
    }
    try {
      final saved = jsonDecode(admin.savedTabs ?? 'null');
      if (saved is! Map || saved['of'] != of || saved['tabs'] is! List) return;
      final tabs = <_ShellTab>[];
      _ShellTab? active, first;
      for (final (i, t) in (saved['tabs'] as List).indexed) {
        if (t is! Map || !_exists('${t['screen']}')) continue;
        final tab = _ShellTab('${t['screen']}')
          ..pinned = t['pinned'] == true
          ..fresh = t['fresh'] == true;
        if (t['record'] is String && tab.current.startsWith('resource:')) {
          tab.pendingRecord = t['record'] as String;
        }
        tabs.add(tab);
        if (i == saved['active']) active = tab;
        // a pair, when both of it are still there
        if (first != null && t['second'] == true) {
          tab
            ..mate = first
            ..part = first.part;
          first.mate = tab;
        }
        final part = t['split'];
        first = part is num && admin.splitsBrowserTabs ? tab : null;
        if (part is num) tab.part = part.toDouble().clamp(0, 1);
      }
      if (tabs.isEmpty) return;
      final mine = _tab;
      if (_linked) {
        final at = _locationOf(mine);
        final same = tabs.indexWhere((t) => _locationOf(t) == at);
        if (same < 0) {
          tabs.add(mine);
        } else {
          final was = tabs[same];
          mine
            ..pinned = was.pinned
            ..mate = was.mate
            ..part = was.part;
          was.mate?.mate = mine;
          tabs[same] = mine;
        }
      } else {
        _tab = active ?? tabs.last;
      }
      _tabs = tabs;
    } on FormatException {
      return;
    }
  }

  void _keepTabs() {
    if (!admin.hasBrowserTabs || _tabsOf == null) return;
    admin.saveTabs(jsonEncode({
      'of': _tabsOf,
      'active': _tabs.indexOf(_tab),
      'tabs': [
        for (final t in _tabs)
          {
            'screen': t.current,
            if (t.record != null) 'record': t.record,
            if (t.pinned) 'pinned': true,
            if (t.fresh) 'fresh': true,
            if (t.mate != null) _first(t) ? 'split' : 'second':
                _first(t) ? t.part : true,
          }
      ],
    }));
  }

  /// After any change to the tabs.
  void _tabsMoved() {
    // a pair stays together, whatever was put in the row
    for (final t in [..._tabs]) {
      final mate = t.mate;
      if (mate == null || _tabs.indexOf(mate) <= _tabs.indexOf(t) + 1) continue;
      _tabs.remove(mate);
      _tabs.insert(_tabs.indexOf(t) + 1, mate);
    }
    setState(() {});
    _publishLocation();
    _tabsChanged.value++;
  }

  /// A page opened or closed in a tab. That happens while the app builds.
  void _routesMoved() => WidgetsBinding.instance
    ..addPostFrameCallback((_) {
      if (!mounted) return;
      // a link that waits for the live schema stays (see build)
      admin.initialLocation.isEmpty ? _tabsMoved() : setState(() {});
    })
    ..ensureVisualUpdate();

  /// Opens a tab and, unless [behind], shows it.
  _ShellTab _add(String current, {bool behind = false, int? at}) {
    final tab = _ShellTab(current)..used = ++_clock;
    _tabs.insert(at ?? _tabs.length, tab);
    if (!behind) _tab = tab;
    while (_tabs.length > admin.maxBrowserTabs) {
      final spare = _tabs.where((t) => !t.pinned && t != _tab && t != tab && t != _tab.mate);
      if (spare.isEmpty) break;
      _drop(spare.reduce((a, b) => a.used <= b.used ? a : b));
    }
    return tab;
  }

  void _drop(_ShellTab tab) {
    _closed.add(
        (current: tab.current, record: tab.record, at: _tabs.indexOf(tab)));
    if (_closed.length > 10) _closed.removeAt(0);
    _unpair(tab);
    _tabs.remove(tab);
  }

  @override
  void select(int id) {
    final tab = _find(id);
    if (tab == null) return;
    _tab = tab;
    _tabsMoved();
  }

  @override
  void openNew() {
    _add(_home).fresh = true;
    _tabsMoved();
  }

  @override
  void close(int id) {
    final tab = _find(id);
    if (tab == null) return;
    final at = _tabs.indexOf(tab), mate = tab.mate;
    _drop(tab);
    if (_tabs.isEmpty) {
      _add(_home).fresh = true;
    } else if (tab == _tab) {
      _tab = mate ?? _tabs[at < _tabs.length ? at : at - 1];
    }
    _tabsMoved();
  }

  void _closeMany(bool Function(_ShellTab) which) {
    _tabs.where((t) => !t.pinned && which(t)).toList().forEach(_drop);
    if (!_tabs.contains(_tab)) _tab = _tabs.last;
    _tabsMoved();
  }

  @override
  void closeOthers(int id) => _closeMany((t) => t.id != id);

  @override
  void closeAfter(int id) {
    final at = _tabs.indexWhere((t) => t.id == id);
    final after = _tabs.skip(at + 1).toSet();
    _closeMany(after.contains);
  }

  @override
  void duplicate(int id) {
    final tab = _find(id);
    if (tab == null) return;
    final pinned = _tabs.where((t) => t.pinned).length;
    final at = _tabs.indexOf(tab) + 1;
    _add(tab.current, at: at < pinned ? pinned : at).pendingRecord = tab.record;
    _tabsMoved();
  }

  @override
  void reload(int id) {
    final tab = _find(id);
    if (tab == null) return;
    tab.sleep();
    _tab = tab;
    _tabsMoved();
  }

  @override
  void togglePin(int id) {
    final tab = _find(id);
    if (tab == null) return;
    tab.pinned = !tab.pinned;
    tab.mate?.pinned = tab.pinned;
    _tabs = [..._tabs.where((t) => t.pinned), ..._tabs.where((t) => !t.pinned)];
    _tabsMoved();
  }

  @override
  void move(int id, int to) {
    final tab = _find(id);
    if (tab == null) return;
    _tabs.remove(tab);
    final pinned = _tabs.where((t) => t.pinned).length;
    _tabs.insert(
        tab.pinned ? to.clamp(0, pinned) : to.clamp(pinned, _tabs.length), tab);
    final mate = tab.mate;
    if (mate != null) {
      final first = _first(tab);
      _tabs.remove(mate);
      _tabs.insert(_tabs.indexOf(tab) + (first ? 1 : 0), mate);
    }
    _tabsMoved();
  }

  @override
  bool get canReopen => _closed.isNotEmpty;

  @override
  void reopen() {
    if (_closed.isEmpty) return;
    final was = _closed.removeLast();
    final pinned = _tabs.where((t) => t.pinned).length;
    _add(_exists(was.current) ? was.current : _home,
            at: was.at.clamp(pinned, _tabs.length))
        .pendingRecord = was.record;
    _tabsMoved();
  }

  /// To the tab beside this one (phones: a swipe over the top bar).
  void _step(int by) {
    final to = _tabs.indexOf(_tab) + by;
    if (to >= 0 && to < _tabs.length) select(_tabs[to].id);
  }

  // ------------------------------------------------------------ split view

  /// The least width of a page, the space between two and around them.
  static const _minPage = 340.0, _gap = 10.0, _edge = 6.0;

  /// Whether the window has room for two pages (see build).
  bool _roomy = false;

  /// The tab shown beside the chosen one, if any.
  _ShellTab? get _beside => _roomy ? _tab.mate : null;

  bool _first(_ShellTab tab) =>
      _tabs.indexOf(tab) < _tabs.indexOf(tab.mate ?? tab);

  void _unpair(_ShellTab tab) {
    tab.mate?.mate = null;
    tab.mate = null;
  }

  /// Puts [b] beside [a], before or after it. The mate [a] had becomes a tab
  /// like the others.
  void _pair(_ShellTab a, _ShellTab b, {bool before = false}) {
    final part = a.mate == null ? 0.5 : a.part;
    _unpair(a);
    _unpair(b);
    a
      ..mate = b
      ..part = part
      ..pinned = a.pinned && b.pinned;
    b
      ..mate = a
      ..part = part
      ..pinned = a.pinned;
    _tabs.remove(b);
    _tabs.insert(_tabs.indexOf(a) + (before ? 0 : 1), b);
    _tabs = [..._tabs.where((t) => t.pinned), ..._tabs.where((t) => !t.pinned)];
  }

  @override
  bool get canSplit => _roomy;

  @override
  void splitWith(int id) {
    final tab = _find(id);
    if (tab == null || tab == _tab) return;
    final mate = _tab.mate;
    _pair(_tab, tab, before: mate != null && _first(mate));
    _tab = tab;
    _tabsMoved();
  }

  @override
  void splitNew() {
    final from = _tab;
    final tab = _add(_home)..fresh = true;
    _pair(from, tab);
    _tabsMoved();
  }

  @override
  void swapSides() {
    final mate = _tab.mate;
    if (mate == null) return;
    final i = _tabs.indexOf(_tab), j = _tabs.indexOf(mate);
    _tabs[i] = mate;
    _tabs[j] = _tab;
    _tab.part = mate.part = 1 - mate.part;
    _tabsMoved();
  }

  @override
  void separate() {
    _unpair(_tab);
    _tabsMoved();
  }

  /// Work in the other side makes it the chosen one.
  void _choose(_ShellTab tab) {
    if (tab == _tab || tab != _beside) return;
    _tab = tab;
    _tabsMoved();
  }

  void _setPart(double part) {
    final mate = _tab.mate;
    if (mate == null) return;
    setState(() => _tab.part = mate.part = part.clamp(0, 1));
  }

  final _pages = GlobalKey();

  /// Where a tab that is dragged over the pages would go: before or after
  /// the page that stays (null: nowhere).
  final _dropBefore = ValueNotifier<bool?>(null);

  bool? _sideAt(int id, Offset at) {
    final tab = _find(id);
    final box = _pages.currentContext?.findRenderObject() as RenderBox?;
    if (!_roomy || tab == null || box == null) return null;
    if (tab == _tab && tab.mate == null) return null;
    final p = box.globalToLocal(at);
    if (p.dy < 30 || p.dy > box.size.height || p.dx < 0) return null;
    return (p.dx < box.size.width / 2) != admin.isRtl;
  }

  @override
  void dragOver(int id, Offset at) => _dropBefore.value = _sideAt(id, at);

  @override
  bool dropped(int id, Offset at) {
    _dropBefore.value = null;
    final before = _sideAt(id, at), tab = _find(id);
    if (before == null || tab == null) return false;
    final mate = _tab.mate;
    final stays = mate == null || tab == mate
        ? _tab
        : (tab == _tab || _first(_tab) == before ? mate : _tab);
    _pair(stays, tab, before: before);
    _tab = tab;
    _tabsMoved();
    return true;
  }

  /// Themes for pages narrower than the window.
  final _paneThemes = <Object, ThemeData>{};

  /// A page laid out for its own width when it has a part of the window.
  Widget _pane(BuildContext context, _ShellTab tab, Size? size, Widget child) {
    final theme = Theme.of(context), media = MediaQuery.of(context);
    final form = size == null ? null : AdminFormFactor.forWidth(size.width);
    var data = theme;
    if (form != null && form != AdminFormFactor.of(context)) {
      final style = AdminBrandStyle.fromBrand(admin.brand);
      final key =
          (admin.palette, admin.fontFamily, style, theme.brightness, form);
      if (_paneThemes.length > 6) _paneThemes.clear();
      data = _paneThemes[key] ??= buildAdminTheme(
          admin.palette, theme.brightness,
          fontFamily: admin.fontFamily, formFactor: form, style: style);
    }
    final radius = BorderRadius.circular(size == null ? 0 : 10);
    return Listener(
      onPointerDown: (_) => _choose(tab),
      child: Focus(
        canRequestFocus: false,
        skipTraversal: true,
        // not the focus alone, which comes back here when a menu closes
        onKeyEvent: (_, __) {
          _choose(tab);
          return KeyEventResult.ignored;
        },
        child: DecoratedBox(
          position: DecorationPosition.foreground,
          decoration: size == null
              ? const BoxDecoration()
              : BoxDecoration(
                  borderRadius: radius,
                  border: Border.all(
                      width: tab == _tab ? 2 : 1,
                      color: tab == _tab
                          ? theme.colorScheme.primary
                          : theme.dividerColor)),
          child: ClipRRect(
            borderRadius: radius,
            clipBehavior: size == null ? Clip.none : Clip.antiAlias,
            child: MediaQuery(
              data: size == null ? media : media.copyWith(size: size),
              child: Theme(data: data, child: child),
            ),
          ),
        ),
      ),
    );
  }

  List<BrowserTab> _tabList() {
    final icons = {
      _dashboard: Icons.space_dashboard_outlined,
      for (final g in _groups())
        for (final e in g.entries) e.id: e.icon,
    };
    return [
      for (final t in _tabs)
        BrowserTab(
          id: t.id,
          title: _tabTitle(t),
          icon: icons[t.current] ?? Icons.description_outlined,
          pinned: t.pinned,
          active: t == _tab,
          beside: t == _beside,
          pair: t.mate == null
              ? null
              : (_first(t) ? BrowserTabSide.first : BrowserTabSide.second),
          closable:
              _tabs.length > 1 || t.current != _home || t.record != null,
        )
    ];
  }

  String _tabTitle(_ShellTab tab) {
    final record = tab.record;
    if (record != null) {
      final r = admin.resource(tab.current.substring(9));
      final name = '${r?['model_name'] ?? r?['plural_model_name'] ?? ''}';
      // a short id tells two records apart, a long one only fills the tab
      return record.length > 8 ? name : '$name $record';
    }
    final title = _titleOf(tab.current);
    return title.isEmpty ? tr('Dashboard') : title;
  }

  void _showTabs() => Navigator.of(context).push(MaterialPageRoute<void>(
      fullscreenDialog: true,
      builder: (_) => BrowserTabOverview(
          tabs: _tabList, changes: _tabsChanged, actions: this)));

  /// The screens of the open tabs, each with a navigator of its own, so a
  /// record opens in its tab, beside the menu. Only the active tab's are on
  /// screen, and those of the tab it is shown side by side with. Without tabs
  /// there is one.
  Widget _tabViews() {
    final beside = _beside;
    for (final t in [if (beside != null) beside, _tab]) {
      t
        ..built = true
        ..used = ++_clock;
    }
    final alive = _tabs.where((t) => t.built).toList()
      ..sort((a, b) => b.used.compareTo(a.used));
    alive.skip(_alive).forEach((t) => t.sleep());
    return LayoutBuilder(
      key: _pages,
      builder: (context, box) {
        final whole = box.maxWidth - 2 * _edge - _gap;
        final first = beside == null
            ? 0.0
            : (whole * _tab.part)
                .clamp(_minPage, math.max(_minPage, whole - _minPage))
                .roundToDouble();
        final height = math.max(0.0, box.maxHeight - 2 * _edge);
        return Stack(fit: StackFit.expand, children: [
          for (final t in _tabs)
            if (t.built)
              if (beside != null && (t == _tab || t == beside))
                PositionedDirectional(
                  key: ValueKey('${t.id}-${t.generation}'),
                  start: _first(t) ? _edge : _edge + first + _gap,
                  width: _first(t) ? first : whole - first,
                  top: _edge,
                  height: height,
                  child: _view(context, t,
                      size: Size(_first(t) ? first : whole - first, height)),
                )
              else
                PositionedDirectional(
                  key: ValueKey('${t.id}-${t.generation}'),
                  start: 0,
                  end: 0,
                  top: 0,
                  bottom: 0,
                  child: _view(context, t),
                ),
          if (beside != null)
            PositionedDirectional(
              start: _edge + first,
              width: _gap,
              top: _edge,
              height: height,
              child: SplitDivider(
                part: first / whole,
                onMove: (by) => _setPart(_tab.part + by / whole),
                onStep: (by) => _setPart(first / whole + by),
                onReset: () => _setPart(0.5),
                onDone: () {
                  final least = _minPage / whole;
                  _setPart(_tab.part.clamp(least, math.max(least, 1 - least)));
                  _keepTabs();
                },
              ),
            ),
          ValueListenableBuilder(
            valueListenable: _dropBefore,
            builder: (context, before, _) => before == null
                ? const SizedBox.shrink()
                : Align(
                    alignment: before
                        ? AlignmentDirectional.centerStart
                        : AlignmentDirectional.centerEnd,
                    child: const FractionallySizedBox(
                        widthFactor: 0.5,
                        heightFactor: 1,
                        child: SplitDropZone()),
                  ),
          ),
        ]);
      },
    );
  }

  Widget _view(BuildContext context, _ShellTab t, {Size? size}) {
    final shown = t == _tab || t == _beside;
    return Offstage(
            offstage: !shown,
            child: TickerMode(
              enabled: shown,
              child: ExcludeFocus(
                excluding: !shown,
                child: AdminTabScope(
                  active: shown,
                  beside: t == _beside,
                  child: _pane(context, t, size, Navigator(
                    key: ValueKey('tab-view-${t.id}'),
                    observers: (t..routes.onChange = _routesMoved).observers,
                    pages: [
                      MaterialPage<void>(
                          key: const ValueKey('screen'),
                          child: _bodyOf(t)),
                    ],
                    onDidRemovePage: (_) {},
                  )),
                ),
              ),
            ),
          );
  }

  AdminController get admin => widget.admin;

  /// Navigation entries in the groups, folders and order the server lists
  /// them. Entries it does not list (workflow maps, the app's own pages,
  /// everything from an older server) keep their own group: maps come first,
  /// the others last.
  List<_NavGroup> _groups() {
    final entries = <NavEntry>[];
    final maps = [...admin.workflowMaps]..sort((a, b) =>
        ((a['sort'] as num?) ?? 0).compareTo((b['sort'] as num?) ?? 0));
    for (final m in maps) {
      entries.add(NavEntry(
          'map:${m['id']}',
          '${m['label'] ?? ''}',
          adminIcon(m['icon'] as String?,
              fallback: Icons.account_tree_outlined),
          '${m['group'] ?? ''}'));
    }
    for (final page in admin.pages) {
      if (!admin.canOpenPage(page)) continue;
      entries.add(NavEntry('page:${page.id}', admin.pageLabel(page), page.icon,
          admin.pageGroup(page)));
    }
    for (final r in admin.resources) {
      entries.add(NavEntry(
        'resource:${r['slug']}',
        '${r['plural_model_name'] ?? r['model_name'] ?? r['slug']}',
        adminIcon(r['icon'] as String?),
        '${r['group'] ?? ''}',
        badge: '${r['badge'] ?? ''}',
      ));
    }

    final groups = <String, _NavGroup>{'': _NavGroup('')};
    final byId = {for (final e in entries) e.id: e};
    final placed = <String, List<NavEntry>>{};
    final nav = admin.schema['navigation'];
    if (nav is List) {
      for (final g in nav) {
        if (g is! Map || g['name'] is! String) continue;
        final name = g['name'] as String;
        final icon = g['icon'];
        groups[name] = _NavGroup(name,
            icon: icon is String && icon.isNotEmpty ? adminIcon(icon) : null,
            collapsible: name.isNotEmpty && g['collapsible'] == true);
        final items = g['items'];
        if (items is! List) continue;
        for (final it in items) {
          final e = it is Map ? byId.remove('${it['id'] ?? ''}') : null;
          if (e == null) continue;
          (placed[name] ??= []).add(e._at(name, '${it['folder'] ?? ''}'));
        }
      }
    }
    final anyCollapsible = groups.values.any((g) => g.collapsible);
    for (final e in byId.values) {
      groups.putIfAbsent(
          e.group,
          () => _NavGroup(e.group,
              collapsible: anyCollapsible && e.group.isNotEmpty));
    }
    for (final g in groups.values) {
      final rest = byId.values.where((e) => e.group == g.name);
      g.entries
        ..addAll(rest.where((e) => e.id.startsWith('map:')))
        ..addAll(placed[g.name] ?? const [])
        ..addAll(rest.where((e) => !e.id.startsWith('map:')));
    }
    return [
      for (final g in groups.values)
        if (g.entries.isNotEmpty) g
    ];
  }

  /// The group and folder of the current screen are open without the user
  /// opening them, until the user closes them or goes elsewhere.
  Set<String> _autoOpen = {};
  String _autoOpenFor = '';

  void _openCurrent(List<_NavGroup> groups) {
    final now = '$_current ${admin.schemaIsLive}';
    if (_autoOpenFor == now) return;
    _autoOpenFor = now;
    _autoOpen = {
      for (final g in groups)
        for (final e in g.entries)
          if (e.id == _current) ...{
            _navKey(g.name),
            if (e.folder.isNotEmpty) _navKey(g.name, e.folder),
          }
    };
  }

  void _toggleNav(String key) {
    final open = _autoOpen.contains(key) || admin.navOpen.contains(key);
    setState(() => _autoOpen.remove(key));
    admin.setNavOpen(key, !open);
  }

  /// The menu: with tabs, Ctrl or Cmd opens the screen in a tab behind.
  void _select(String id, {bool closeDrawer = false}) {
    final keys = HardwareKeyboard.instance;
    if (admin.hasBrowserTabs &&
        _exists(id) &&
        (keys.isControlPressed || keys.isMetaPressed)) {
      if (closeDrawer) Navigator.of(context).pop();
      _add(id, behind: true);
      _tabsMoved();
      return;
    }
    _go(id, closeDrawer: closeDrawer);
  }

  void _go(String id, {bool closeDrawer = false}) {
    if (closeDrawer) Navigator.of(context).pop();
    if (id.startsWith('page:')) {
      final page = admin.pages.firstWhere((p) => 'page:${p.id}' == id);
      if (page.fullscreen) {
        Navigator.of(context).push(MaterialPageRoute<void>(
          fullscreenDialog: true,
          // carries its location, so walkthroughs see it
          settings:
              RouteSettings(arguments: AdminRouteLocation('/pages/${page.id}')),
          builder: (ctx) => page.builder(ctx, admin),
        ));
        return;
      }
    }
    if (admin.hasBrowserTabs) {
      final mate = _beside;
      if (_current == id) {
        _tab.popToFirst();
      } else if (mate != null) {
        // side by side: to the side that has it, or in the chosen side
        if (mate.current == id) {
          _tab = mate;
          _tabsMoved();
          return;
        }
        _tab.popToFirst();
      } else if (!_tab.fresh) {
        // to the screen's tab, or a new one
        final has = _tabs.where((t) => t.current == id);
        if (has.isEmpty) {
          _add(id);
        } else {
          _tab = has.reduce((a, b) => a.used >= b.used ? a : b);
        }
        _tabsMoved();
        return;
      }
      _tab.fresh = false;
      _tabsChanged.value++;
    } else {
      _tab.popToFirst();
    }
    setState(() {
      _current = id;
      _pendingRecord = null;
      _pendingEdit = false;
      _listKey = null;
    });
    _publishLocation();
  }

  String _title() => _titleOf(_current);

  String _titleOf(String current) {
    if (current == _dashboard) return tr('Dashboard');
    if (current.startsWith('map:')) {
      return '${admin.workflowMap(current.substring(4))?['label'] ?? ''}';
    }
    if (current.startsWith('resource:')) {
      final r = admin.resource(current.substring(9));
      return '${r?['plural_model_name'] ?? r?['model_name'] ?? ''}';
    }
    final page = admin.pages.where((p) => 'page:${p.id}' == current);
    return page.isEmpty ? '' : admin.pageLabel(page.first);
  }

  Widget _body() => admin.pagesInLayout ? _tabViews() : _bodyOf(_tab);

  Widget _bodyOf(_ShellTab tab) {
    final current = tab.current;
    if (current.startsWith('resource:')) {
      final slug = current.substring(9);
      if (admin.resource(slug) != null) {
        final open = tab.pendingRecord;
        tab.pendingRecord = null;
        final edit = tab.pendingEdit;
        tab.pendingEdit = false;
        final query = tab.pendingQuery;
        tab.pendingQuery = const {};
        return ResourceListPage(
            key: ValueKey(tab.listKey ?? slug),
            admin: admin,
            slug: slug,
            openRecord: open,
            openRecordEdit: edit,
            initialFilters: linkFilters(query),
            initialSearch: query['search'] ?? '',
            fill: createFill(query),
            onBadge: (badge) => _setBadge(slug, badge),
            onOpenUrl: openUrl);
      }
    }
    if (current.startsWith('page:')) {
      final page = admin.pages
          .where((p) => 'page:${p.id}' == current && admin.canOpenPage(p));
      if (page.isNotEmpty) return page.first.builder(context, admin);
    }
    if (current.startsWith('map:')) {
      final id = current.substring(4);
      if (admin.workflowMap(id) != null) {
        return WorkflowMapPage(
            key: ValueKey('map-$id'), admin: admin, id: id, onOpen: openUrl);
      }
    }
    return DashboardPage(admin: admin, onOpen: openUrl);
  }

  @override
  Widget build(BuildContext context) {
    if (admin.initialLocation.isNotEmpty && admin.schemaIsLive) {
      // a deep link held back while the shell showed the schema snapshot
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        setState(_restoreFromLocation);
        _showLocation();
      });
    } else if (admin.hasBrowserTabs && admin.schemaIsLive) {
      _restoreTabs();
    }
    final wide = AdminFormFactor.of(context) == AdminFormFactor.desktop;
    final mode = wide ? admin.sidebarMode : 'expanded';
    final modes = admin.sidebarOptions;
    final next = modes[(modes.indexOf(mode) + 1) % modes.length];
    // a panel with a start page has no dashboard
    for (final t in _tabs) {
      if (t.current == _dashboard) t.current = _home;
    }
    final groups = _groups();
    _openCurrent(groups);
    _Sidebar sidebarFor({required bool compact}) => _Sidebar(
          admin: admin,
          groups: groups,
          open: {...admin.navOpen, ..._autoOpen},
          onToggle: _toggleNav,
          current: _current,
          badges: _badges,
          compact: compact,
          onSelect: (id) => _select(id, closeDrawer: !wide),
        );
    final sidebar = sidebarFor(compact: false);
    if (admin.layout == 'storefront') {
      return StorefrontLayout(
        admin: admin,
        entries: [
          if (admin.startPage == null)
            NavEntry(
                _dashboard, tr('Overview'), Icons.space_dashboard_outlined, ''),
          for (final g in groups) ...g.entries
        ],
        current: _current,
        onSelect: _go,
        title: _title(),
        child: _body(),
      );
    }

    final bars = Theme.of(context).extension<AdminBars>();
    // with the seasonal look behind it, on panels that can have one
    Widget dressed(Widget child, {Color? ground, int seed = 1}) =>
        admin.hasSeasons
            ? SeasonBackdrop(
                season: admin.season,
                ground: ground,
                seed: seed,
                scene: _current,
                child: child)
            : child;
    final phone = AdminFormFactor.of(context) == AdminFormFactor.phone;
    final tabs = admin.hasBrowserTabs;
    final nested = admin.pagesInLayout;
    final side = !wide || mode == 'hidden' ? 0 : (mode == 'icons' ? 72 : 264);
    _roomy = !phone &&
        admin.splitsBrowserTabs &&
        MediaQuery.sizeOf(context).width - side >=
            2 * _minPage + _gap + 2 * _edge;
    final above = nested ? _tab.routes.depth : 0;
    // on a phone, and without tabs on a tablet, a record has the whole
    // screen, with a bar of its own
    final bar =
        wide || (tabs && !phone) || !nested || !_tab.routes.hasPage;
    final shell = Scaffold(
      drawerEnableOpenDragGesture: bar,
      drawer: wide
          ? null
          : Drawer(
              width: 288,
              backgroundColor: bars?.sidebar?.color,
              child: AdminBarTheme.sidebar(
                  child: dressed(SafeArea(child: sidebar),
                      ground: bars?.sidebar?.color, seed: 2))),
      body: SafeArea(
        child: Row(
          children: [
            if (wide && mode != 'hidden')
              AdminBarTheme.sidebar(
                child: Builder(
                  builder: (context) => Container(
                    key: Key('sidebar-$mode'),
                    width: mode == 'icons' ? 72 : 264,
                    decoration: BoxDecoration(
                      color: Theme.of(context).colorScheme.surface,
                      border: Border(
                          right: BorderSide(
                              color: Theme.of(context).dividerColor)),
                    ),
                    child: dressed(
                        mode == 'icons' ? sidebarFor(compact: true) : sidebar,
                        ground: Theme.of(context).colorScheme.surface,
                        seed: 2),
                  ),
                ),
              ),
            Expanded(
              child: Column(children: [
                OfflineBanner(admin: admin),
                DelegationBanner(admin: admin),
                VerifyEmailBanner(admin: admin),
                if (admin.hasSeasons) SeasonNotice(admin: admin),
                if (bar)
                  AdminBarTheme.topbar(
                    child: GestureDetector(
                      // phones: to the tab beside this one
                      onHorizontalDragEnd: tabs && phone
                          ? (d) {
                              final v = d.primaryVelocity ?? 0;
                              if (v.abs() < 200) return;
                              _step((v < 0 ? 1 : -1) * (admin.isRtl ? -1 : 1));
                            }
                          : null,
                      child: _TopBar(
                          admin: admin,
                          title: _title(),
                          // from tablets up the tabs are in the bar, where
                          // the open one says what is on screen
                          tabs: tabs && !phone
                              ? BrowserTabStrip(
                                  tabs: _tabList(),
                                  actions: this,
                                  // a record's page starts with a bar
                                  ground: _tab.routes.hasPage &&
                                          _beside == null
                                      ? Theme.of(context).colorScheme.surface
                                      : Theme.of(context)
                                          .scaffoldBackgroundColor)
                              : null,
                          showMenu: !wide,
                          sidebarMode: mode,
                          nextSidebarMode: next,
                          tabCount: tabs && phone ? _tabs.length : null,
                          onTabs: _showTabs,
                          onToggleSidebar: wide && modes.length > 1
                              ? _cycleSidebar
                              : null,
                          onSearch: _searchEnabled ? _openSearch : null),
                    ),
                  ),
                if (admin.hasSeasons && bar)
                  SeasonTrim(season: admin.season, scene: _current),
                Expanded(child: dressed(_body())),
              ]),
            ),
          ],
        ),
      ),
    );
    if (!nested) return shell;
    return PopScope(
      // the device's back button closes the record beside the menu first
      canPop: above == 0,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) _tab.navigatorState?.maybePop();
      },
      child: shell,
    );
  }
}

class _Sidebar extends StatelessWidget {
  const _Sidebar(
      {required this.admin,
      required this.groups,
      required this.open,
      required this.onToggle,
      required this.current,
      required this.onSelect,
      required this.badges,
      this.compact = false});

  final AdminController admin;
  final List<_NavGroup> groups;

  /// The groups and folders that are open ([_navKey]).
  final Set<String> open;
  final ValueChanged<String> onToggle;
  final String current;
  final ValueChanged<String> onSelect;

  /// Badges the lists reported since the schema (nav id -> badge).
  final ValueListenable<Map<String, String>> badges;

  /// Icon rail: icons only, labels as tooltips, groups as dividers. A
  /// collapsible group is one icon that lists its entries in a menu.
  final bool compact;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
      valueListenable: badges, builder: (context, _, __) => _build(context));

  String _badge(NavEntry e) => badges.value[e.id] ?? e.badge;

  /// The badge of a closed group or folder: the sum of its entries' badges,
  /// or a dot when they are not all numbers.
  String _badgeSum(List<NavEntry> entries) {
    final all = entries.map(_badge).where((b) => b.isNotEmpty);
    if (all.isEmpty) return '';
    final numbers = all.map(int.tryParse).toList();
    if (numbers.contains(null)) return '•';
    return '${numbers.fold<int>(0, (sum, n) => sum + n!)}';
  }

  Widget _build(BuildContext context) {
    final theme = Theme.of(context);
    if (compact) return _rail(context);
    final children = <Widget>[
      if (admin.startPage == null)
        _item(
            context,
            NavEntry(
                'dashboard', tr('Dashboard'), Icons.space_dashboard_outlined, '')),
    ];
    for (final g in groups) {
      final isOpen = !g.collapsible || open.contains(_navKey(g.name));
      if (g.collapsible) {
        children.add(_section(context, _navKey(g.name), g.name,
            g.icon ?? Icons.folder_outlined, g.entries,
            isOpen: isOpen, bold: true));
      } else if (g.name.isNotEmpty) {
        children.add(Padding(
          padding: const EdgeInsets.fromLTRB(16, 18, 16, 6),
          child: Text(g.name.toUpperCase(),
              style: theme.textTheme.labelSmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 0.8)),
        ));
      }
      if (!isOpen) continue;
      final indent = g.collapsible ? 14.0 : 0.0;
      for (final run in g.runs) {
        if (run.folder.isEmpty) {
          children.addAll(
              run.entries.map((e) => _item(context, e, indent: indent)));
          continue;
        }
        final key = _navKey(g.name, run.folder);
        final folderOpen = open.contains(key);
        children.add(_section(
            context,
            key,
            run.folder,
            folderOpen ? Icons.folder_open_outlined : Icons.folder_outlined,
            run.entries,
            isOpen: folderOpen,
            indent: indent));
        if (folderOpen) {
          children.addAll(
              run.entries.map((e) => _item(context, e, indent: indent + 14)));
        }
      }
    }

    return Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 12),
        child: Row(children: [
          BrandMark(admin: admin, size: 34),
          const SizedBox(width: 10),
          Expanded(
            child: Text(admin.brandName,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.titleMedium
                    ?.copyWith(fontWeight: FontWeight.w700)),
          ),
        ]),
      ),
      const Divider(),
      Expanded(
          child: ListView(
              padding: const EdgeInsets.symmetric(vertical: 8),
              children: children)),
    ]);
  }

  Widget _rail(BuildContext context) {
    final children = <Widget>[
      if (admin.startPage == null)
        _railItem(
            context,
            NavEntry(
                'dashboard', tr('Dashboard'), Icons.space_dashboard_outlined, '')),
    ];
    for (final g in groups) {
      if (g.collapsible) {
        children.add(_railGroup(context, g));
        continue;
      }
      if (g.name.isNotEmpty) {
        children.add(const Padding(
            padding: EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            child: Divider(height: 1)));
      }
      children.addAll(g.entries.map((e) => _railItem(context, e)));
    }
    return Column(children: [
      Padding(
        padding: const EdgeInsets.symmetric(vertical: 16),
        child: Tooltip(
            message: admin.brandName, child: BrandMark(admin: admin, size: 34)),
      ),
      const Divider(),
      Expanded(
          child: ListView(
              padding: const EdgeInsets.symmetric(vertical: 8),
              children: children)),
    ]);
  }

  /// The row that opens and closes a group or folder.
  Widget _section(BuildContext context, String key, String label,
      IconData icon, List<NavEntry> entries,
      {required bool isOpen, bool bold = false, double indent = 0}) {
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    final badge = isOpen ? '' : _badgeSum(entries);
    return Padding(
      padding: EdgeInsetsDirectional.fromSTEB(8 + indent, 1, 8, 1),
      child: Semantics(
        button: true,
        expanded: isOpen,
        child: Material(
          color: Colors.transparent,
          borderRadius: BorderRadius.circular(10),
          child: InkWell(
            key: Key('nav-section-$key'),
            borderRadius: BorderRadius.circular(10),
            onTap: () => onToggle(key),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
              child: Row(children: [
                Icon(icon, size: 20, color: muted),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                          fontWeight:
                              bold ? FontWeight.w700 : FontWeight.w500)),
                ),
                if (badge.isNotEmpty)
                  _badgePill(context, badge, Key('nav-badge-$key')),
                const SizedBox(width: 4),
                Icon(isOpen ? Icons.expand_less : Icons.expand_more,
                    size: 20, color: muted),
              ]),
            ),
          ),
        ),
      ),
    );
  }

  /// A collapsible group on the icon rail: its icon opens a menu of its
  /// entries, folders as headings.
  Widget _railGroup(BuildContext context, _NavGroup g) {
    final theme = Theme.of(context);
    final palette = AdminPalette.of(context);
    final selected = g.entries.any((e) => e.id == current);
    final badge = _badgeSum(g.entries);
    final icon = Icon(g.icon ?? Icons.folder_outlined,
        size: 22,
        semanticLabel: g.name,
        color: selected
            ? theme.colorScheme.primary
            : theme.colorScheme.onSurfaceVariant);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 2),
      child: Material(
        color: selected
            ? palette.color('primary', 500).withValues(alpha: 0.12)
            : Colors.transparent,
        borderRadius: BorderRadius.circular(10),
        child: PopupMenuButton<String>(
          key: Key('nav-section-${g.name}'),
          tooltip: g.name,
          borderRadius: BorderRadius.circular(10),
          // beside the rail, not over it
          offset: const Offset(60, 0),
          onSelected: onSelect,
          itemBuilder: (_) => [
            for (final run in g.runs) ...[
              if (run.folder.isNotEmpty)
                PopupMenuItem<String>(
                  enabled: false,
                  height: 32,
                  child: Text(run.folder,
                      style: theme.textTheme.labelMedium?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                          fontWeight: FontWeight.w700)),
                ),
              for (final e in run.entries)
                PopupMenuItem<String>(
                  key: Key('nav-${e.id}'),
                  value: e.id,
                  height: 40,
                  child: Row(children: [
                    if (run.folder.isNotEmpty) const SizedBox(width: 12),
                    Icon(e.icon,
                        size: 20,
                        color: e.id == current
                            ? theme.colorScheme.primary
                            : theme.colorScheme.onSurfaceVariant),
                    const SizedBox(width: 12),
                    Flexible(
                        child: Text(e.label,
                            overflow: TextOverflow.ellipsis,
                            style: e.id == current
                                ? TextStyle(color: theme.colorScheme.primary)
                                : null)),
                    if (_badge(e).isNotEmpty)
                      _badgePill(
                          context, _badge(e), Key('nav-badge-${e.id}')),
                  ]),
                ),
            ],
          ],
          child: SizedBox(
            height: 44,
            child: Center(
              child: badge.isEmpty
                  ? icon
                  : Badge(
                      key: Key('nav-badge-${g.name}'),
                      label: Text(badge),
                      child: icon),
            ),
          ),
        ),
      ),
    );
  }

  Widget _badgePill(BuildContext context, String badge, Key key) {
    final theme = Theme.of(context);
    return Container(
      key: key,
      margin: const EdgeInsetsDirectional.only(start: 8),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      decoration: BoxDecoration(
        color: AdminPalette.of(context)
            .color('primary', 500)
            .withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(badge,
          style: theme.textTheme.labelSmall?.copyWith(
              color: theme.colorScheme.primary, fontWeight: FontWeight.w700)),
    );
  }

  Widget _railItem(BuildContext context, NavEntry e) {
    final theme = Theme.of(context);
    final palette = AdminPalette.of(context);
    final selected = e.id == current;
    final badge = _badge(e);
    final icon = Icon(e.icon,
        size: 22,
        semanticLabel: e.label,
        color: selected
            ? theme.colorScheme.primary
            : theme.colorScheme.onSurfaceVariant);
    return _navLink(e, (onTap) => Padding(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 2),
      child: Tooltip(
        message: e.label,
        preferBelow: false,
        waitDuration: const Duration(milliseconds: 250),
        child: Material(
          color: selected
              ? palette.color('primary', 500).withValues(alpha: 0.12)
              : Colors.transparent,
          borderRadius: BorderRadius.circular(10),
          child: InkWell(
            key: Key('nav-${e.id}'),
            borderRadius: BorderRadius.circular(10),
            onTap: onTap,
            child: SizedBox(
              height: 44,
              child: Center(
                child: badge.isEmpty
                    ? icon
                    : Badge(
                        key: Key('nav-badge-${e.id}'),
                        label: Text(badge),
                        child: icon),
              ),
            ),
          ),
        ),
      ),
    ));
  }

  /// Entry [e] marked for walkthroughs (`nav.dashboard`,
  /// `nav.resources.<slug>`, `nav.pages.<id>`) as a link to its screen;
  /// [build] gets the tap to give the item. Workflow maps are not marked.
  Widget _navLink(NavEntry e, Widget Function(VoidCallback onTap) build) {
    void select() => onSelect(e.id);
    final mark = navMark(e.id);
    if (mark == null) return build(select);
    return guideLink(
      key: mark.key,
      path: '${admin.panelPath}${mark.location}',
      label: e.label,
      onTap: select,
      builder: (_, onTap) => build(onTap),
    );
  }

  Widget _item(BuildContext context, NavEntry e, {double indent = 0}) {
    final theme = Theme.of(context);
    final palette = AdminPalette.of(context);
    final selected = e.id == current;
    final color =
        selected ? theme.colorScheme.primary : theme.colorScheme.onSurface;
    final badge = _badge(e);
    return _navLink(e, (onTap) => Padding(
      padding: EdgeInsetsDirectional.fromSTEB(8 + indent, 1, 8, 1),
      child: Material(
        color: selected
            ? palette.color('primary', 500).withValues(alpha: 0.12)
            : Colors.transparent,
        borderRadius: BorderRadius.circular(10),
        child: InkWell(
          key: Key('nav-${e.id}'),
          borderRadius: BorderRadius.circular(10),
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
            child: Row(children: [
              Icon(e.icon,
                  size: 20,
                  color: selected ? color : theme.colorScheme.onSurfaceVariant),
              const SizedBox(width: 12),
              Expanded(
                child: Text(e.label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                        color: color,
                        fontWeight:
                            selected ? FontWeight.w600 : FontWeight.w500)),
              ),
              if (badge.isNotEmpty)
                _badgePill(context, badge, Key('nav-badge-${e.id}')),
            ]),
          ),
        ),
      ),
    ));
  }
}

class _TopBar extends StatelessWidget {
  const _TopBar(
      {required this.admin,
      required this.title,
      required this.showMenu,
      this.sidebarMode = 'expanded',
      this.nextSidebarMode = 'expanded',
      this.onToggleSidebar,
      this.onSearch,
      this.tabs,
      this.tabCount,
      this.onTabs});

  final AdminController admin;
  final String title;
  final bool showMenu;
  final String sidebarMode;
  final String nextSidebarMode;

  /// Switches the desktop sidebar to [nextSidebarMode] (null: no button).
  final VoidCallback? onToggleSidebar;
  final VoidCallback? onSearch;

  /// The open tabs, in place of the title (null: none, or on a phone).
  final Widget? tabs;

  /// Phones: how many tabs are open (null: no tabs), and what shows them.
  final int? tabCount;
  final VoidCallback? onTabs;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final sizes = AdminSizes.of(context);
    final name = '${admin.user['name'] ?? admin.user['login'] ?? ''}';
    // phones keep the bar to what is used all the time; the tenant and the
    // theme live in the account hub there
    final showThemeToggle = sizes.isDesktop &&
        admin.brand['theme_mode'] != 'dark' &&
        admin.brand['theme_mode'] != 'light';

    final tabs = this.tabs;
    // the buttons leave the tabs most of a narrow bar
    final tight = tabs != null && MediaQuery.sizeOf(context).width < 1280;

    // beside tabs, the buttons are level with the tabs' names
    Widget button(Widget child) => tabs == null
        ? child
        : Padding(
            padding: const EdgeInsets.only(top: BrowserTabStrip.topGap - 2),
            child: child);

    return Container(
      height: tabs == null ? sizes.topBarHeight : BrowserTabStrip.height,
      padding: EdgeInsets.symmetric(horizontal: sizes.isPhone ? 4 : 12),
      decoration: tabs == null
          ? BoxDecoration(
              color: theme.colorScheme.surface,
              border: Border(bottom: BorderSide(color: theme.dividerColor)),
            )
          : BoxDecoration(color: BrowserTabStrip.barColor(theme.colorScheme)),
      child: Row(children: [
        if (showMenu)
          button(IconButton(
            tooltip: tr('Menu'),
            icon: const Icon(Icons.menu),
            onPressed: () => Scaffold.of(context).openDrawer(),
          )),
        if (onToggleSidebar != null)
          button(IconButton(
            key: const Key('sidebar-toggle'),
            tooltip: switch (nextSidebarMode) {
              'icons' => tr('Collapse to icons'),
              'hidden' => tr('Hide sidebar'),
              _ => tr('Expand sidebar'),
            },
            icon: Icon(switch (sidebarMode) {
              'expanded' => Icons.menu_open,
              'icons' => Icons.view_sidebar_outlined,
              _ => Icons.menu,
            }),
            onPressed: onToggleSidebar,
          )),
        if (tabs == null) SizedBox(width: sizes.isPhone ? 4 : 8),
        Expanded(
          child: tabs ?? Text(title,
              key: const Key('topbar-title'),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: (sizes.isPhone
                      ? theme.textTheme.titleMedium
                      : theme.textTheme.titleLarge?.copyWith(fontSize: 18))
                  ?.copyWith(fontWeight: FontWeight.w600)),
        ),
        if (admin.hasTenancy && !sizes.isPhone)
          button(TenantSwitcher(
              admin: admin, compact: sizes.isTablet || tight)),
        if (tabCount != null)
          BrowserTabCount(count: tabCount!, onTap: () => onTabs?.call()),
        if (admin.schema['topbar_meter'] == true)
          button(TopbarMeter(
              key: ValueKey('meter-${admin.currentTenant}'),
              api: admin.api,
              onOpen: admin.open,
              compact: sizes.isPhone || tight)),
        if (admin.schema['notifications'] == true)
          button(NotificationBell(api: admin.api)),
        if (onSearch != null)
          button(IconButton(
            key: const Key('global-search'),
            tooltip: tr('Search'),
            icon: const Icon(Icons.search),
            onPressed: onSearch,
          )),
        if (showThemeToggle)
          button(IconButton(
            tooltip: theme.brightness == Brightness.dark
                ? tr('Light mode')
                : tr('Dark mode'),
            icon: Icon(theme.brightness == Brightness.dark
                ? Icons.light_mode_outlined
                : Icons.dark_mode_outlined),
            onPressed: () => admin.toggleTheme(theme.brightness),
          )),
        const SizedBox(width: 4),
        button(Tooltip(
          message: name.isEmpty ? tr('Account') : name,
          child: InkResponse(
            key: const Key('account-menu'),
            radius: 22,
            onTap: () => showAccountHub(context, admin),
            child: Padding(
              padding: const EdgeInsets.all(4),
              child: UserAvatar(admin: admin, radius: sizes.isPhone ? 16 : 17),
            ),
          ),
        )),
        SizedBox(width: sizes.isPhone ? 4 : 0),
      ]),
    );
  }
}

/// The list filters a panel link carries: `filter_<name>=value` or
/// `filters[<name>]=value`.
Map<String, String> linkFilters(Map<String, String> query) {
  final out = <String, String>{};
  final bracket = RegExp(r'^filters\[(.+)\]$');
  for (final e in query.entries) {
    if (e.key.startsWith('filter_')) {
      out[e.key.substring(7)] = e.value;
    } else {
      final m = bracket.firstMatch(e.key);
      if (m != null) out[m.group(1)!] = e.value;
    }
  }
  return out;
}

/// The values for a new record that a create link carries:
/// `fill[<name>]=value`.
Map<String, String> createFill(Map<String, String> query) => {
      for (final e in query.entries)
        if (e.key.startsWith('fill[') && e.key.endsWith(']'))
          e.key.substring(5, e.key.length - 1): e.value,
    };
