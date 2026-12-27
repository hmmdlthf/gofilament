import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'i18n.dart';

import 'account_hub.dart';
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

class _AdminShellState extends State<AdminShell> {
  static const _dashboard = 'dashboard';
  String _current = _dashboard;

  /// What the panel opens on: its start page when it has one the user may
  /// open, else the dashboard.
  String get _home {
    final page = admin.startPage;
    return page == null ? _dashboard : 'page:${page.id}';
  }

  /// Record to open once after a deep link such as `#/resources/products/12`
  /// ("new" opens the create form).
  String? _pendingRecord;

  /// Filters and search a link carried (`?filter_status=open&search=x`),
  /// applied once to the list it opens.
  Map<String, String> _pendingQuery = const {};
  int _listGeneration = 0;

  /// [_pendingRecord] came from a `<slug>/<id>/edit` link: open its form.
  bool _pendingEdit = false;

  /// Key of the list a link opened (a fresh list per link, kept across
  /// rebuilds); null for the plain list of the current resource.
  String? _listKey;

  /// Navigation badges the lists reported (nav id -> badge), newer than the
  /// schema's; '' hides one.
  final _badges = ValueNotifier<Map<String, String>>(const {});

  @override
  void initState() {
    super.initState();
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
        setState(() {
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
  /// `/maps/<id>` or `/pages/<id>`.
  String get _location => _current == _dashboard || _current == _home
      ? '/'
      : (_current.startsWith('resource:')
          ? '/resources/${_current.substring(9)}'
          : (_current.startsWith('map:')
              ? '/maps/${_current.substring(4)}'
              : '/pages/${_current.substring(5)}'));

  /// Tells the controller ([AdminController.location]) which screen shows.
  void _showLocation() => admin.showLocation(_location);

  void _publishLocation() {
    admin.initialLocation = '';
    _showLocation();
    SystemNavigator.routeInformationUpdated(
        uri: Uri.parse(_location), replace: true);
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
    setState(() {
      _current = id;
      _pendingRecord = null;
      _pendingEdit = false;
      _listKey = null;
    });
    _publishLocation();
  }

  String _title() {
    if (_current == _dashboard) return tr('Dashboard');
    if (_current.startsWith('map:')) {
      return '${admin.workflowMap(_current.substring(4))?['label'] ?? ''}';
    }
    if (_current.startsWith('resource:')) {
      final r = admin.resource(_current.substring(9));
      return '${r?['plural_model_name'] ?? r?['model_name'] ?? ''}';
    }
    final page = admin.pages.where((p) => 'page:${p.id}' == _current);
    return page.isEmpty ? '' : admin.pageLabel(page.first);
  }

  Widget _body() {
    if (_current.startsWith('resource:')) {
      final slug = _current.substring(9);
      if (admin.resource(slug) != null) {
        final open = _pendingRecord;
        _pendingRecord = null;
        final edit = _pendingEdit;
        _pendingEdit = false;
        final query = _pendingQuery;
        _pendingQuery = const {};
        return ResourceListPage(
            key: ValueKey(_listKey ?? slug),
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
    if (_current.startsWith('page:')) {
      final page = admin.pages
          .where((p) => 'page:${p.id}' == _current && admin.canOpenPage(p));
      if (page.isNotEmpty) return page.first.builder(context, admin);
    }
    if (_current.startsWith('map:')) {
      final id = _current.substring(4);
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
    }
    final wide = AdminFormFactor.of(context) == AdminFormFactor.desktop;
    final mode = wide ? admin.sidebarMode : 'expanded';
    final modes = admin.sidebarOptions;
    final next = modes[(modes.indexOf(mode) + 1) % modes.length];
    // a panel with a start page has no dashboard
    if (_current == _dashboard) _current = _home;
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
          onSelect: (id) => _go(id, closeDrawer: !wide),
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
    return Scaffold(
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
                AdminBarTheme.topbar(
                  child: _TopBar(
                      admin: admin,
                      title: _title(),
                      showMenu: !wide,
                      sidebarMode: mode,
                      nextSidebarMode: next,
                      onToggleSidebar:
                          wide && modes.length > 1 ? _cycleSidebar : null,
                      onSearch: _searchEnabled ? _openSearch : null),
                ),
                if (admin.hasSeasons)
                  SeasonTrim(season: admin.season, scene: _current),
                Expanded(child: dressed(_body())),
              ]),
            ),
          ],
        ),
      ),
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
      this.onSearch});

  final AdminController admin;
  final String title;
  final bool showMenu;
  final String sidebarMode;
  final String nextSidebarMode;

  /// Switches the desktop sidebar to [nextSidebarMode] (null: no button).
  final VoidCallback? onToggleSidebar;
  final VoidCallback? onSearch;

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

    return Container(
      height: sizes.topBarHeight,
      padding: EdgeInsets.symmetric(horizontal: sizes.isPhone ? 4 : 12),
      decoration: BoxDecoration(
        color: theme.colorScheme.surface,
        border: Border(bottom: BorderSide(color: theme.dividerColor)),
      ),
      child: Row(children: [
        if (showMenu)
          IconButton(
            tooltip: tr('Menu'),
            icon: const Icon(Icons.menu),
            onPressed: () => Scaffold.of(context).openDrawer(),
          ),
        if (onToggleSidebar != null)
          IconButton(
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
          ),
        SizedBox(width: sizes.isPhone ? 4 : 8),
        Expanded(
          child: Text(title,
              key: const Key('topbar-title'),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: (sizes.isPhone
                      ? theme.textTheme.titleMedium
                      : theme.textTheme.titleLarge?.copyWith(fontSize: 18))
                  ?.copyWith(fontWeight: FontWeight.w600)),
        ),
        if (admin.hasTenancy && !sizes.isPhone)
          TenantSwitcher(admin: admin, compact: sizes.isTablet),
        if (admin.schema['topbar_meter'] == true)
          TopbarMeter(
              key: ValueKey('meter-${admin.currentTenant}'),
              api: admin.api,
              onOpen: admin.open,
              compact: sizes.isPhone),
        if (admin.schema['notifications'] == true)
          NotificationBell(api: admin.api),
        if (onSearch != null)
          IconButton(
            key: const Key('global-search'),
            tooltip: tr('Search'),
            icon: const Icon(Icons.search),
            onPressed: onSearch,
          ),
        if (showThemeToggle)
          IconButton(
            tooltip: theme.brightness == Brightness.dark
                ? tr('Light mode')
                : tr('Dark mode'),
            icon: Icon(theme.brightness == Brightness.dark
                ? Icons.light_mode_outlined
                : Icons.dark_mode_outlined),
            onPressed: () => admin.toggleTheme(theme.brightness),
          ),
        const SizedBox(width: 4),
        Tooltip(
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
        ),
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
