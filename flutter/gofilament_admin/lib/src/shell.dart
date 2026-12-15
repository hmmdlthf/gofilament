import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'i18n.dart';

import 'account_hub.dart';
import 'controller.dart';
import 'global_search.dart';
import 'help/marks.dart';
import 'dashboard.dart';
import 'delegation.dart';
import 'icons.dart';
import 'login.dart';
import 'notifications.dart';
import 'responsive.dart';
import 'sign_in_options.dart';
import 'storefront_layout.dart';
import 'tenant_switcher.dart';
import 'resource_list.dart';
import 'theme.dart';
import 'workflow_map.dart';

class NavEntry {
  NavEntry(this.id, this.label, this.icon, this.group, {this.badge = ''});

  final String id;
  final String label;
  final IconData icon;
  final String group;

  /// Count or label shown beside the entry ('' for none).
  final String badge;
}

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
    if (parts.isEmpty) return () => _go(_dashboard);
    if (parts.length >= 2 &&
        parts[0] == 'maps' &&
        admin.workflowMap(parts[1]) != null) {
      return () => _go('map:${parts[1]}');
    }
    if (admin.resource(parts[0]) != null) {
      return () {
        setState(() {
          _current = 'resource:${parts[0]}';
          _pendingRecord = parts.length >= 2 && parts[1] != 'create'
              ? (parts[1] == 'new' ? 'new' : parts[1])
              : null;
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
  String get _location => _current == _dashboard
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

  /// Navigation entries grouped in the order the server lists its groups.
  Map<String, List<NavEntry>> _groups() {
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
      entries
          .add(NavEntry('page:${page.id}', page.label, page.icon, page.group));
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

    final order = <String>[''];
    final nav = admin.schema['navigation'];
    if (nav is List) {
      for (final g in nav) {
        if (g is Map && g['name'] is String && !order.contains(g['name'])) {
          order.add(g['name'] as String);
        }
      }
    }
    for (final e in entries) {
      if (!order.contains(e.group)) order.add(e.group);
    }

    final grouped = <String, List<NavEntry>>{};
    for (final name in order) {
      final items = entries.where((e) => e.group == name).toList();
      if (items.isNotEmpty) grouped[name] = items;
    }
    return grouped;
  }

  void _go(String id, {bool closeDrawer = false}) {
    if (closeDrawer) Navigator.of(context).pop();
    if (id.startsWith('page:')) {
      final page = admin.pages.firstWhere((p) => 'page:${p.id}' == id);
      if (page.fullscreen) {
        Navigator.of(context).push(MaterialPageRoute<void>(
          fullscreenDialog: true,
          // named after its location, so walkthroughs see it
          settings: RouteSettings(name: '/pages/${page.id}'),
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
    if (_current == _dashboard) return 'Dashboard';
    if (_current.startsWith('map:')) {
      return '${admin.workflowMap(_current.substring(4))?['label'] ?? ''}';
    }
    if (_current.startsWith('resource:')) {
      final r = admin.resource(_current.substring(9));
      return '${r?['plural_model_name'] ?? r?['model_name'] ?? ''}';
    }
    final page = admin.pages.where((p) => 'page:${p.id}' == _current);
    return page.isEmpty ? '' : page.first.label;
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
    _Sidebar sidebarFor({required bool compact}) => _Sidebar(
          admin: admin,
          groups: _groups(),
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
          NavEntry(
              _dashboard, tr('Overview'), Icons.space_dashboard_outlined, ''),
          for (final g in _groups().values) ...g
        ],
        current: _current,
        onSelect: _go,
        title: _title(),
        child: _body(),
      );
    }

    return Scaffold(
      drawer: wide ? null : Drawer(width: 288, child: SafeArea(child: sidebar)),
      body: SafeArea(
        child: Row(
          children: [
            if (wide && mode != 'hidden')
              Container(
                key: Key('sidebar-$mode'),
                width: mode == 'icons' ? 72 : 264,
                decoration: BoxDecoration(
                  color: Theme.of(context).colorScheme.surface,
                  border: Border(
                      right: BorderSide(color: Theme.of(context).dividerColor)),
                ),
                child: mode == 'icons' ? sidebarFor(compact: true) : sidebar,
              ),
            Expanded(
              child: Column(children: [
                DelegationBanner(admin: admin),
                VerifyEmailBanner(admin: admin),
                _TopBar(
                    admin: admin,
                    title: _title(),
                    showMenu: !wide,
                    sidebarMode: mode,
                    nextSidebarMode: next,
                    onToggleSidebar:
                        wide && modes.length > 1 ? _cycleSidebar : null,
                    onSearch: _searchEnabled ? _openSearch : null),
                Expanded(child: _body()),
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
      required this.current,
      required this.onSelect,
      required this.badges,
      this.compact = false});

  final AdminController admin;
  final Map<String, List<NavEntry>> groups;
  final String current;
  final ValueChanged<String> onSelect;

  /// Badges the lists reported since the schema (nav id -> badge).
  final ValueListenable<Map<String, String>> badges;

  /// Icon rail: icons only, labels as tooltips, groups as dividers.
  final bool compact;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
      valueListenable: badges, builder: (context, _, __) => _build(context));

  String _badge(NavEntry e) => badges.value[e.id] ?? e.badge;

  Widget _build(BuildContext context) {
    final theme = Theme.of(context);
    if (compact) return _rail(context);
    final children = <Widget>[
      _item(
          context,
          NavEntry(
              'dashboard', 'Dashboard', Icons.space_dashboard_outlined, '')),
    ];
    groups.forEach((name, items) {
      if (name.isNotEmpty) {
        children.add(Padding(
          padding: const EdgeInsets.fromLTRB(16, 18, 16, 6),
          child: Text(name.toUpperCase(),
              style: theme.textTheme.labelSmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 0.8)),
        ));
      }
      children.addAll(items.map((e) => _item(context, e)));
    });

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
      _railItem(
          context,
          NavEntry(
              'dashboard', 'Dashboard', Icons.space_dashboard_outlined, '')),
    ];
    groups.forEach((name, items) {
      if (name.isNotEmpty) {
        children.add(const Padding(
            padding: EdgeInsets.symmetric(horizontal: 16, vertical: 8),
            child: Divider(height: 1)));
      }
      children.addAll(items.map((e) => _railItem(context, e)));
    });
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
    final (key, location) = switch (e.id) {
      'dashboard' => ('nav.dashboard', '/'),
      final id when id.startsWith('resource:') => (
          'nav.resources.${id.substring(9)}',
          '/resources/${id.substring(9)}'
        ),
      final id when id.startsWith('page:') =>
        ('nav.pages.${id.substring(5)}', '/pages/${id.substring(5)}'),
      _ => ('', ''),
    };
    if (key.isEmpty) return build(select);
    return guideLink(
      key: key,
      path: '${admin.panelPath}$location',
      label: e.label,
      onTap: select,
      // the walkthrough opens the screen: close the phone's drawer first
      beforeOpen: (context) => Scaffold.maybeOf(context)?.closeDrawer(),
      builder: (_, onTap) => build(onTap),
    );
  }

  Widget _item(BuildContext context, NavEntry e) {
    final theme = Theme.of(context);
    final palette = AdminPalette.of(context);
    final selected = e.id == current;
    final color =
        selected ? theme.colorScheme.primary : theme.colorScheme.onSurface;
    final badge = _badge(e);
    return _navLink(e, (onTap) => Padding(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 1),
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
                Container(
                  key: Key('nav-badge-${e.id}'),
                  margin: const EdgeInsets.only(left: 8),
                  padding:
                      const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                  decoration: BoxDecoration(
                    color:
                        palette.color('primary', 500).withValues(alpha: 0.14),
                    borderRadius: BorderRadius.circular(999),
                  ),
                  child: Text(badge,
                      style: theme.textTheme.labelSmall?.copyWith(
                          color: theme.colorScheme.primary,
                          fontWeight: FontWeight.w700)),
                ),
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
