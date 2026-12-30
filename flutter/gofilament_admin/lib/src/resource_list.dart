import 'dart:async';
import 'dart:convert';

import 'i18n.dart';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:golaravel/golaravel.dart';

import 'api.dart';
import 'browser_tabs.dart';
import 'board.dart';
import 'bulk_edit.dart';
import 'cells.dart';
import 'column_filter.dart';
import 'controller.dart';
import 'export.dart';
import 'format.dart';
import 'help/guide_bridge.dart';
import 'help/marks.dart';
import 'icons.dart';
import 'import_dialog.dart';
import 'links.dart';
import 'list_tools.dart';
import 'record_view.dart';
import 'reorder_dialog.dart';
import 'row_actions.dart';
import 'resource_form.dart';
import 'responsive.dart';
import 'theme.dart';

/// Lists the records of a resource: search, sort, filters, paging, inline
/// toggles, row and bulk actions and client-side export.
/// How often a running background job is checked (tests shorten it).
Duration jobPollInterval = const Duration(seconds: 1);

/// The interval of a list answer's `poll` ("15s", "1m", "500ms", "1h");
/// null when it is empty, zero or not understood (no polling).
Duration? parsePollInterval(String spec) {
  final m = RegExp(r'^\s*(\d+)\s*(ms|s|m|h)\s*$').firstMatch(spec);
  if (m == null) return null;
  final n = int.parse(m.group(1)!);
  if (n <= 0) return null;
  return switch (m.group(2)) {
    'ms' => Duration(milliseconds: n),
    's' => Duration(seconds: n),
    'm' => Duration(minutes: n),
    _ => Duration(hours: n),
  };
}

class ResourceListPage extends StatefulWidget {
  const ResourceListPage({
    super.key,
    required this.admin,
    required this.slug,
    this.openRecord,
    this.initialFilters = const {},
    this.initialSearch = '',
    this.onBadge,
    this.openRecordEdit = false,
    this.fill = const {},
    this.onOpenUrl,
  });

  final AdminController admin;
  final String slug;

  /// Filters (name -> value) and search to start with, e.g. from a dashboard
  /// link.
  final Map<String, String> initialFilters;
  final String initialSearch;

  /// Opens this record once the list is shown, as a row tap does: its view
  /// page when the resource has one, else its form ("new" = create form).
  final String? openRecord;

  /// Opens [openRecord] in its form even when the resource has a view page
  /// (a `<slug>/<id>/edit` link).
  final bool openRecordEdit;

  /// Values for the create form that [openRecord] "new" opens, by field.
  final Map<String, String> fill;

  /// Opens a link to a screen of this panel in the app (a row link action
  /// whose URL starts with the panel path). Returns false when the app has
  /// no screen for it; the link then opens as any other.
  final bool Function(String url)? onOpenUrl;

  /// Receives the resource's navigation badge from each list answer, polls
  /// included ('' when it has none).
  final ValueChanged<String>? onBadge;

  @override
  State<ResourceListPage> createState() => _ResourceListPageState();
}

class _ResourceListPageState extends State<ResourceListPage>
    with RefreshOnReturn<ResourceListPage> {
  @override
  AdminController get tabAdmin => widget.admin;

  @override
  void refreshOnReturn() => _reload();

  final _search = TextEditingController();
  // the table scrolls sideways when its columns are wider than the screen;
  // the horizontal scrollbar stays pinned to the bottom of the view
  final _hScroll = ScrollController();
  final _vScroll = ScrollController();
  Timer? _debounce;

  List<Map<String, dynamic>> _rows = const [];
  int _total = 0;
  int _page = 1;
  late int _perPage;
  String _sort = '';
  bool _descending = false;
  final Map<String, String> _filters = {};

  /// Key of the active resource tab ('' without tabs). The tab's query is
  /// merged into the request by [_requestFilters], never into [_filters], so
  /// it leaves no chips and no stale filters behind when the tab changes.
  String _activeTab = '';
  AdvancedSearch _advanced = AdvancedSearch();

  /// The column rows are grouped by ("" for none).
  late String _group;
  Map<String, Map<String, double>> _totals = const {};
  Map<String, Map<String, int>> _facets = const {};

  List<String> get _groups {
    final g = _resource['groups'];
    return g is List ? g.map((e) => '$e').toList() : const [];
  }

  Map<String, List<String>> get _summarized => {
    for (final c in _allColumns)
      if (c['summaries'] is List && (c['summaries'] as List).isNotEmpty)
        '${c['name']}': (c['summaries'] as List).map((e) => '$e').toList(),
  };

  String _columnLabel(String name) {
    final c = _allColumns.where((c) => c['name'] == name);
    return c.isEmpty ? humanize(name) : '${c.first['label'] ?? humanize(name)}';
  }

  /// Column widths the user set by dragging (name -> width).
  final Map<String, double> _widths = {};
  final Set<String> _selected = {};
  Map<String, Map<String, dynamic>> _rowMeta = const {};
  bool _loading = true;
  bool _exporting = false;
  String? _error;

  /// The generation of the latest user-started load: [_load] bumps it, and
  /// any answer (a poll's included) from an older generation is dropped.
  int _requestId = 0;

  /// The list answer's `poll` the timer runs on ('' for none).
  String _poll = '';
  Timer? _pollTimer;
  bool _polling = false;

  AdminController get admin => widget.admin;
  AdminApi get api => admin.api;
  Map<String, dynamic> get _resource => admin.resource(widget.slug) ?? const {};
  Map<String, dynamic> get _meta => admin.resourceMeta(widget.slug);

  /// The resource's tabs (`ResourceTab`: key, label, badge, query).
  List<Map<String, dynamic>> get _tabs {
    final t = _resource['tabs'];
    return t is List
        ? [
            for (final m in t)
              if (m is Map && '${m['key'] ?? ''}'.isNotEmpty)
                Map<String, dynamic>.from(m),
          ]
        : const [];
  }

  /// The active tab's query merged under the user's own filters.
  Map<String, String> get _requestFilters {
    final out = <String, String>{};
    for (final t in _tabs) {
      if ('${t['key']}' != _activeTab) continue;
      final q = t['query'];
      if (q is Map) q.forEach((k, v) => out['$k'] = '$v');
    }
    return {...out, ..._filters};
  }

  /// Columns the user chose to show (null: the server's defaults).
  Set<String>? _shown;

  /// Saved views (Panel.SavedViews) and the one applied, if any.
  List<Map<String, dynamic>> _views = const [];
  bool _canShareViews = false;
  String? _viewId;
  bool get _viewsEnabled => admin.schema['saved_views'] == true;

  List<Map<String, dynamic>> get _allColumns {
    final cols = _resource['columns'];
    return cols is List
        ? cols
              .whereType<Map>()
              .map((m) => Map<String, dynamic>.from(m))
              .toList()
        : <Map<String, dynamic>>[];
  }

  bool _isShown(Map<String, dynamic> c) {
    final shown = _shown;
    if (shown == null || c['toggleable'] != true) {
      return c['toggled_hidden_by_default'] != true;
    }
    return shown.contains('${c['name']}');
  }

  List<Map<String, dynamic>> get _columns =>
      _allColumns.where(_isShown).toList();

  String get _columnsPref => 'columns:${widget.slug}';

  Future<void> _loadColumnChoice() async {
    try {
      final raw = await api.readPreference(_columnsPref);
      if (raw == null || !mounted) return;
      final list = json.decode(raw);
      if (list is List) setState(() => _shown = list.map((e) => '$e').toSet());
    } catch (_) {}
  }

  String get _widthsPref => 'widths:${widget.slug}';

  Future<void> _loadWidths() async {
    try {
      final raw = await api.readPreference(_widthsPref);
      if (raw == null || !mounted) return;
      final m = json.decode(raw);
      if (m is Map) {
        setState(() {
          for (final e in m.entries) {
            final w = (e.value as num?)?.toDouble();
            if (w != null) _widths['${e.key}'] = w;
          }
        });
      }
    } catch (_) {}
  }

  void _saveWidths() => api.writePreference(_widthsPref, json.encode(_widths));

  bool get _advancedEnabled =>
      _resource['advanced_search_enabled'] == true &&
      _advancedFields.isNotEmpty;

  Map<String, String> get _advancedFields {
    final names = _resource['advanced_search_columns'];
    final labels = {
      for (final c in _allColumns)
        '${c['name']}': '${c['label'] ?? humanize('${c['name']}')}',
    };
    return {
      if (names is List)
        for (final n in names) '$n': labels['$n'] ?? humanize('$n'),
    };
  }

  Future<void> _editAdvanced() async {
    final next = await showAdvancedSearchDialog(
      context,
      fields: _advancedFields,
      current: _advanced,
    );
    if (next == null || !mounted) return;
    setState(() {
      _advanced = next;
      _page = 1;
    });
    _load();
  }

  // ------------------------------------------------------------- saved views

  Future<void> _loadViews() async {
    if (!_viewsEnabled) return;
    try {
      final data = await api.views(widget.slug);
      if (!mounted) return;
      final list = data['views'];
      setState(() {
        _views = list is List
            ? [
                for (final v in list)
                  if (v is Map) Map<String, dynamic>.from(v),
              ]
            : const [];
        _canShareViews = data['can_share'] == true;
      });
    } catch (_) {}
  }

  Map<String, dynamic> get _viewState => {
    if (_search.text.trim().isNotEmpty) 'search': _search.text.trim(),
    if (_sort.isNotEmpty) 'sort': _sort,
    if (_sort.isNotEmpty) 'direction': _descending ? 'desc' : 'asc',
    if (_filters.isNotEmpty) 'filters': {..._filters},
    if (_activeTab.isNotEmpty) 'tab': _activeTab,
    if (!_advanced.isEmpty) 'advanced_search': _advanced.encode(),
    if (_shown != null) 'columns': _shown!.toList()..sort(),
    if (_group.isNotEmpty) 'group': _group,
    'per_page': _perPage,
  };

  void _applyView(Map<String, dynamic>? view) {
    final st = view?['state'] is Map
        ? Map<String, dynamic>.from(view!['state'] as Map)
        : <String, dynamic>{};
    setState(() {
      _viewId = view == null ? null : '${view['id']}';
      _search.text = '${st['search'] ?? ''}';
      _sort = '${st['sort'] ?? ''}';
      _descending = st['direction'] == 'desc';
      _filters
        ..clear()
        ..addAll(
          st['filters'] is Map
              ? (st['filters'] as Map).map((k, v) => MapEntry('$k', '$v'))
              : const {},
        );
      _advanced = AdvancedSearch.decode('${st['advanced_search'] ?? ''}');
      final tab = '${st['tab'] ?? ''}';
      _activeTab = _tabs.any((t) => '${t['key']}' == tab)
          ? tab
          : (_tabs.isEmpty ? '' : '${_tabs.first['key']}');
      final cols = st['columns'];
      if (cols is List && cols.isNotEmpty) {
        _shown = {for (final c in cols) '$c'};
      }
      final g = '${st['group'] ?? ''}';
      _group = _groups.contains(g) ? g : '';
      final pp = (st['per_page'] as num?)?.toInt();
      if (pp != null && pp > 0) _perPage = pp;
      _page = 1;
    });
    _load();
  }

  Future<void> _saveView() async {
    final result = await showDialog<(String, bool)>(
      context: context,
      builder: (_) => _SaveViewDialog(canShare: _canShareViews),
    );
    if (result == null) return;
    try {
      final v = await api.saveView(
        widget.slug,
        result.$1,
        _viewState,
        shared: result.$2,
      );
      await _loadViews();
      if (mounted) setState(() => _viewId = '${v['id']}');
      _toast(tr('View saved.'));
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  Future<void> _deleteView(Map<String, dynamic> view) async {
    try {
      await api.deleteView(widget.slug, '${view['id']}');
      if (_viewId == '${view['id']}') setState(() => _viewId = null);
      await _loadViews();
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  Map<String, dynamic>? get _currentView {
    for (final v in _views) {
      if ('${v['id']}' == _viewId) return v;
    }
    return null;
  }

  void _onViewSelected(String v) {
    final current = _currentView;
    if (v == ':all') {
      _applyView(null);
    } else if (v == ':save') {
      _saveView();
    } else if (v == ':delete' && current != null) {
      _deleteView(current);
    } else {
      _applyView(_views.firstWhere((x) => '${x['id']}' == v));
    }
  }

  List<PopupMenuEntry<String>> _viewItems() {
    final current = _currentView;
    return [
      CheckedPopupMenuItem(
        key: const Key('view-all'),
        value: ':all',
        checked: _viewId == null,
        child: Text(tr('All records')),
      ),
      for (final v in _views)
        CheckedPopupMenuItem(
          key: Key('view-${v['id']}'),
          value: '${v['id']}',
          checked: '${v['id']}' == _viewId,
          child: Text(
            '${v['name']}${v['shared'] == true ? ' ${tr('(shared)')}' : ''}',
          ),
        ),
      const PopupMenuDivider(),
      PopupMenuItem(
        key: const Key('view-save'),
        value: ':save',
        child: Text(tr('Save current view…')),
      ),
      if (current != null && current['can_delete'] == true)
        PopupMenuItem(
          key: const Key('view-delete'),
          value: ':delete',
          child: Text(tr('Delete "{name}"', {'name': current['name']})),
        ),
    ];
  }

  Widget _viewsMenu() {
    final current = _currentView;
    return PopupMenuButton<String>(
      key: const Key('list-views'),
      tooltip: tr('Saved views'),
      onSelected: _onViewSelected,
      itemBuilder: (_) => _viewItems(),
      child: Padding(
        padding: const EdgeInsets.all(8),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.bookmarks_outlined, size: 20),
            if (current != null) ...[
              const SizedBox(width: 4),
              Text('${current['name']}', key: const Key('view-current')),
            ],
          ],
        ),
      ),
    );
  }

  void _toggleColumn(String name) {
    final shown =
        _shown ??
        _allColumns
            .where((c) => c['toggled_hidden_by_default'] != true)
            .map((c) => '${c['name']}')
            .toSet();
    final next = {...shown};
    if (!next.remove(name)) next.add(name);
    if (_allColumns.where((c) => next.contains('${c['name']}')).isEmpty) {
      return; // keep at least one column
    }
    setState(() => _shown = next);
    api.writePreference(_columnsPref, json.encode(next.toList()..sort()));
  }

  List<Map<String, dynamic>> get _filterDefs {
    final f = _resource['filters'];
    return f is List
        ? f.whereType<Map>().map((m) => Map<String, dynamic>.from(m)).toList()
        : const [];
  }

  // ---------------------------------------------- filters in the headings

  /// Whether filters are opened from the columns (Table.ColumnFilters).
  bool get _columnFilters {
    final t = _meta['table'];
    return t is Map && t['column_filters'] == true;
  }

  /// Rules of which one is enough can't be narrowed by a column's own
  /// filter; the server leaves those out then.
  bool get _eitherOr => _advanced.conjunction == 'OR' && _advanced.length > 1;

  /// The filters opened from the column [name].
  List<Map<String, dynamic>> _headingFilters(String name) => !_columnFilters
      ? const []
      : [
          for (final f in _filterDefs)
            if (filterKey(f) == name && !(f['derived'] == true && _eitherOr)) f,
        ];

  /// How a filter's value reads: "Colombo, Kandy", "≥ 10".
  String _filterText(Map<String, dynamic> f, String value) {
    switch (f['type']) {
      case 'date_range':
      case 'number_range':
        if (f['type'] == 'number_range' && value.endsWith(',empty')) {
          return tr('Empty or 0');
        }
        return rangeSummary('', value).replaceFirst(': ', '');
      case 'text':
        return tr('contains {text}', {'text': value});
    }
    final labels = {
      for (final o in refinedOptions(f['options']))
        '${o['value']}': '${o['label'] ?? o['value']}',
    };
    return value.split(',').map((v) => labels[v] ?? v).join(', ');
  }

  /// The value being taken from the cells of [name] for a filter of [type],
  /// with what the window held when it stepped aside.
  ({
    String name,
    String key,
    bool to,
    String type,
    Map<String, String> values,
    BuildContext? anchor,
  })?
  _pick;

  void _endPick([String? bound]) {
    final p = _pick;
    if (p == null) return;
    if (bound != null && p.type == 'text') {
      setState(() {
        _pick = null;
        _filters[p.key] = bound;
        _page = 1;
      });
      _load();
      return;
    }
    setState(() => _pick = null);
    final anchor = p.anchor;
    _openColumnFilter(
      p.name,
      anchor: anchor != null && anchor.mounted ? anchor : null,
      held: {
        ...p.values,
        if (bound != null)
          p.key: withRangeBound(p.values[p.key] ?? '', bound, to: p.to),
      },
    );
  }

  /// A cell's value as a filter of [type] takes it.
  static String? _pickable(dynamic value, String? type) => switch (type) {
    'text' => searchText(value),
    'number_range' => rangeBound(value, dates: false),
    'date_range' => rangeBound(value, dates: true),
    _ => null,
  };

  /// What a click on the cell takes while a value is chosen: null for a cell
  /// of another column or without a value.
  VoidCallback? _picker(Map<String, dynamic> column, Map<String, dynamic> row) {
    final p = _pick;
    if (p == null || column['name'] != p.name) return null;
    final bound = _pickable(valueAt(row, p.name), p.type);
    return bound == null ? null : () => _endPick(bound);
  }

  /// Says what to click, over the list.
  Widget _pickBar(BuildContext context) {
    final p = _pick!;
    final scheme = Theme.of(context).colorScheme;
    return Container(
      key: const Key('column-pick-bar'),
      color: scheme.primary.withValues(alpha: 0.08),
      padding: const EdgeInsetsDirectional.fromSTEB(16, 6, 8, 6),
      child: Row(
        children: [
          Icon(Icons.my_location, size: 18, color: scheme.primary),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              p.type == 'text'
                  ? tr('Click a value in {name} to search for it', {
                      'name': _columnLabel(p.name),
                    })
                  : '${tr('Click a value in {name}', {'name': _columnLabel(p.name)})} (${p.to ? tr('To') : tr('From')})',
            ),
          ),
          TextButton(
            key: const Key('column-pick-cancel'),
            onPressed: _endPick,
            child: Text(tr('Cancel')),
          ),
        ],
      ),
    );
  }

  Future<void> _openColumnFilter(
    String name, {
    BuildContext? anchor,
    Map<String, String>? held,
  }) async {
    final c = _allColumns.firstWhere((c) => c['name'] == name);
    final filters = _headingFilters(name);
    final type = '${c['type']}';
    final kinds = {for (final f in filters) f['type']};
    final result = await showColumnFilter(
      context,
      anchor: anchor,
      label: _columnLabel(name),
      filters: filters,
      values: {..._filters, ...?held},
      canPick:
          !_showBoard &&
          (_resource['content_grid'] as num? ?? 0) <= 0 &&
          _columns.any((c) => c['name'] == name) &&
          _rows.any(
            (r) => kinds.any((k) => _pickable(valueAt(r, name), '$k') != null),
          ),
      sortable: c['sortable'] == true,
      sorted: _sort == name ? _descending : null,
      kind: type == 'money' || kinds.contains('number_range')
          ? 'number'
          : type.startsWith('date') || kinds.contains('date_range')
          ? 'date'
          : '',
      load: (f) => api.filterValues(
        widget.slug,
        '${f['name']}',
        search: _search.text.trim(),
        filters: _requestFilters,
        advancedSearch: _advanced.encode(),
      ),
    );
    if (result == null || !mounted) return;
    final pick = result.pick;
    if (pick != null) {
      setState(
        () => _pick = (
          name: name,
          key: pick.key,
          to: pick.to,
          type:
              '${filters.firstWhere((f) => filterKey(f) == pick.key)['type']}',
          values: result.values!,
          anchor: anchor,
        ),
      );
      return;
    }
    setState(() {
      result.values?.forEach((k, v) {
        v.isEmpty ? _filters.remove(k) : _filters[k] = v;
      });
      if (result.descending != null) {
        _sort = name;
        _descending = result.descending!;
      }
      _page = 1;
    });
    _load();
  }

  /// Lists the columns, where there are no headings to open them from.
  Future<void> _chooseColumnFilter() async {
    final name = await showFilterColumns(
      context,
      columns:
          [
                for (final c in _allColumns)
                  if (c['sortable'] == true ||
                      _headingFilters('${c['name']}').isNotEmpty)
                    (
                      name: '${c['name']}',
                      label: _columnLabel('${c['name']}'),
                      now: [
                        for (final f in _headingFilters('${c['name']}'))
                          if ((_filters[filterKey(f)] ?? '').isNotEmpty)
                            _filterText(f, _filters[filterKey(f)]!),
                        if (_sort == c['name'])
                          _descending ? tr('Sorted, descending') : tr('Sorted'),
                      ].join(', '),
                    ),
              ]
              .map(
                (c) => c.now.isEmpty
                    ? (name: c.name, label: c.label, now: null)
                    : c,
              )
              .toList(),
    );
    if (name != null && mounted) await _openColumnFilter(name);
  }

  Widget _headingButton(String name) {
    final filters = _headingFilters(name);
    if (filters.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final on = filters.any((f) => (_filters[filterKey(f)] ?? '').isNotEmpty);
    return Builder(
      builder: (anchor) => IconButton(
        key: Key('column-filter-$name'),
        tooltip: tr('Filter {name}', {'name': _columnLabel(name)}),
        isSelected: on,
        iconSize: 16,
        padding: EdgeInsets.zero,
        visualDensity: VisualDensity.compact,
        constraints: const BoxConstraints.tightFor(width: 28, height: 28),
        style: on
            ? IconButton.styleFrom(
                backgroundColor: theme.colorScheme.primary.withValues(
                  alpha: 0.12,
                ),
              )
            : null,
        icon: Icon(
          on ? Icons.filter_alt : Icons.filter_alt_outlined,
          color: on
              ? theme.colorScheme.primary
              : theme.colorScheme.onSurfaceVariant,
        ),
        onPressed: () => _openColumnFilter(name, anchor: anchor),
      ),
    );
  }

  /// A filter that is on, to see and to take off.
  Widget _activeChip(Map<String, dynamic> f) {
    final key = filterKey(f);
    return InputChip(
      key: Key('active-filter-$key'),
      visualDensity: VisualDensity.compact,
      label: Text(
        '${f['label'] ?? humanize(key)}: ${_filterText(f, _filters[key]!)}',
      ),
      onPressed: () => _openColumnFilter(key),
      onDeleted: () {
        setState(() {
          _filters.remove(key);
          _page = 1;
        });
        _load();
      },
      deleteButtonTooltipMessage: tr('Clear'),
    );
  }

  Set<String> get _actions {
    final table = _meta['table'];
    final list = table is Map ? table['actions'] : null;
    return list is List
        ? list.whereType<Map>().map((a) => '${a['name']}').toSet()
        : const {};
  }

  List<Map<String, dynamic>> get _customActions {
    final table = _meta['table'];
    final list = table is Map ? table['actions'] : null;
    return list is List
        ? list
              .whereType<Map>()
              .map((a) => Map<String, dynamic>.from(a))
              .where((a) => a['custom'] == true)
              .toList()
        : const [];
  }

  bool _rowAllows(Map<String, dynamic> row, String ability) {
    final m = _rowMeta[recordId(row)];
    return m == null || m[ability] != false;
  }

  List<Map<String, dynamic>> _rowCustomActions(Map<String, dynamic> row) {
    final m = _rowMeta[recordId(row)];
    final allowed = m?['actions'];
    if (allowed is! List) return const [];
    return _customActions.where((a) => allowed.contains(a['name'])).toList();
  }

  Future<void> _runAction(
    Map<String, dynamic> row,
    Map<String, dynamic> action,
  ) async {
    final id = recordId(row);
    final links = _rowMeta[id]?['links'];
    try {
      final done = await runRowAction(
        context,
        admin: admin,
        slug: widget.slug,
        id: id,
        action: action,
        links: links is Map ? links : null,
        onOpenUrl: widget.onOpenUrl,
      );
      if (done == null) return;
      if (done.message != null) _toast(done.message!);
      if (done.refreshOnReturn) {
        // e.g. a gateway's onboarding: show its outcome on return
        _cancelResume?.call();
        _cancelResume = whenAppResumes(() {
          _cancelResume = null;
          if (mounted) _reload();
        });
      }
      if (done.changed) await _reload();
    } on ApiException catch (e) {
      if (e.isConflict) {
        // someone else got there first: a notice, then the current list
        _toast(e.message);
        _reload();
        return;
      }
      _toast(e.message, error: true);
    }
  }

  /// The list's own header actions (Table.HeaderActions with Handle), e.g.
  /// "Generate all barcodes": run on the list, not on a row. Or a page they
  /// open (TableAction.LinkTo).
  List<Map<String, dynamic>> get _headerActions {
    final table = _meta['table'];
    final list = table is Map ? table['header_actions'] : null;
    return list is List
        ? list
              .whereType<Map>()
              .map((a) => Map<String, dynamic>.from(a))
              .where(
                (a) =>
                    (a['custom'] == true && a['link'] != true) ||
                    '${a['url'] ?? ''}' != '',
              )
              .toList()
        : const [];
  }

  /// What people come to a list for when it has no create button: its
  /// primary header actions, drawn as buttons with words.
  List<Map<String, dynamic>> get _mainActions => _canCreate
      ? const []
      : _headerActions.where((a) => a['color'] == 'primary').toList();

  Widget _mainButton(Map<String, dynamic> action, {required bool first}) {
    final name = '${action['name']}';
    final label = '${action['label'] ?? humanize(name)}';
    final icon = Icon(
      adminIcon(action['icon'] as String?, fallback: Icons.play_circle_outline),
      size: 18,
    );
    final text = Text(label, maxLines: 1, overflow: TextOverflow.ellipsis);
    return GuideTarget.button(
      key: 'list.${widget.slug}.header.$name',
      label: label,
      onPressed: () => _runHeaderAction(action),
      builder: (_, onPressed) => first
          ? FilledButton.icon(
              key: Key('list-header-$name'),
              onPressed: onPressed,
              icon: icon,
              label: text,
            )
          : OutlinedButton.icon(
              key: Key('list-header-$name'),
              onPressed: onPressed,
              icon: icon,
              label: text,
            ),
    );
  }

  Future<void> _runHeaderAction(Map<String, dynamic> action) async {
    final name = '${action['name']}';
    final url = '${action['url'] ?? ''}';
    if (url != '') {
      if (!await openLink(url)) {
        await Clipboard.setData(ClipboardData(text: url));
        _toast(tr('Link copied'));
      }
      return;
    }
    if (action['has_form'] == true) {
      String? message;
      final done = await showResourceForm(
        context,
        admin: admin,
        slug: widget.slug,
        action: action,
        onActionDone: (m) => message = m,
      );
      if (done == true) {
        _toast(message ?? '${action['label'] ?? tr('Done')}');
        _load();
      }
      return;
    }
    if (action['requires_confirmation'] == true) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text(
            '${action['modal_heading'] ?? '${action['label'] ?? name}?'}',
          ),
          content: Text(
            '${action['modal_description'] ?? tr('Do you want to continue?')}',
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx, false),
              child: Text(tr('Cancel')),
            ),
            FilledButton(
              key: const Key('confirm-header-action'),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text('${action['label'] ?? tr('Continue')}'),
            ),
          ],
        ),
      );
      if (ok != true) return;
    }
    try {
      final message = await api.runAction(widget.slug, '', name);
      _toast(message);
      _load();
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  List<Map> get _bulkActionList {
    final table = _meta['table'];
    final list = table is Map ? table['bulk_actions'] : null;
    return list is List ? list.whereType<Map>().toList() : const [];
  }

  Set<String> get _bulkActions =>
      _bulkActionList.map((a) => '${a['name']}').toSet();

  /// Opens the page a link bulk action has for the selected records, e.g.
  /// one print page for several orders. The selection stays.
  Future<void> _openBulkLink(String action) async {
    try {
      // in the order the list shows them
      final ids = [
        for (final r in _rows)
          if (_selected.contains(recordId(r))) recordId(r),
      ];
      final url = await api.bulkLink(widget.slug, action, ids);
      if (url == null) return;
      if (!await openLink(url)) {
        await Clipboard.setData(ClipboardData(text: url));
        _toast(tr('Link copied'));
      }
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  bool get _exportEnabled {
    final e = admin.schema['export'];
    return !(e is Map && e['enabled'] == false);
  }

  bool get _hasForm => _meta['has_form'] == true;
  bool get _canCreate => _hasForm && admin.can(widget.slug, 'create');
  bool get _canDeleteAny => admin.can(widget.slug, 'delete_any');

  @override
  void initState() {
    super.initState();
    _perPage = (_resource['per_page'] as num?)?.toInt() ?? 25;
    _group = '${_resource['default_group'] ?? ''}';
    if (!_groups.contains(_group)) _group = '';
    _filters.addAll(widget.initialFilters);
    if (_tabs.isNotEmpty) _activeTab = '${_tabs.first['key']}';
    if (widget.initialSearch.isNotEmpty) _search.text = widget.initialSearch;
    _loadColumnChoice();
    _loadWidths();
    _loadViews();
    _load();
    final open = widget.openRecord;
    if (open != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        if (open == 'new') {
          if (_canCreate) _openForm(fill: widget.fill);
        } else if (!widget.openRecordEdit && _canView()) {
          _openView(open);
        } else if (_hasForm) {
          _openForm(id: open, readOnly: !_actions.contains('edit'));
        }
      });
    }
  }

  /// The resource has a view page (an infolist), and [row] (when given)
  /// does not deny view. A `view` table action is not needed: the server
  /// sends `has_infolist` only for resources with one and checks access
  /// when the record loads.
  bool _canView([Map<String, dynamic>? row]) =>
      _resource['has_infolist'] == true &&
      (row == null || _rowAllows(row, 'view'));

  /// What tapping [row] does: its view page when there is one, else its
  /// edit form, else its read-only form; null when none applies.
  VoidCallback? _rowOpener(Map<String, dynamic> row) {
    if (_pick != null) return null;
    final id = recordId(row);
    if (_canView(row)) return () => _openView(id);
    if (_actions.contains('edit') && _hasForm && _rowAllows(row, 'update')) {
      return () => _openForm(id: id);
    }
    if (_actions.contains('view') && _hasForm) {
      return () => _openForm(id: id, readOnly: true);
    }
    return null;
  }

  /// Opens record [id]'s view page as a route above the list (so polls
  /// pause while it is open); the list reloads when it reports a change.
  Future<void> _openView(String id) async {
    final writes = admin.writes;
    final changed = await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        settings: RouteSettings(
          arguments: AdminRouteLocation('/resources/${widget.slug}/$id'),
        ),
        builder: (_) => RecordView(
          admin: admin,
          slug: widget.slug,
          id: id,
          onEdit: _hasForm
              ? () => _openForm(
                  id: id,
                  readOnly: !_actions.contains('edit'),
                  inView: true,
                )
              : null,
          onOpenUrl: widget.onOpenUrl,
        ),
      ),
    );
    // closed from the menu it reports nothing
    if ((changed == true || writes != admin.writes) && mounted) _reload();
  }

  /// Cancels the reload a refresh-on-return link action waits for.
  VoidCallback? _cancelResume;

  @override
  void dispose() {
    _cancelResume?.call();
    _debounce?.cancel();
    _pollTimer?.cancel();
    _search.dispose();
    _hScroll.dispose();
    _vScroll.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    final request = ++_requestId;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final page = await _fetch();
      if (!mounted || request != _requestId) return;
      _show(page);
    } on ApiException catch (e) {
      if (!mounted || request != _requestId) return;
      setState(() {
        _error = e.message;
        _loading = false;
      });
    } catch (_) {
      if (!mounted || request != _requestId) return;
      setState(() {
        _error = tr('Could not load the records. Please try again.');
        _loading = false;
      });
    }
  }

  /// Reloads after a row action changed a record. When that fails the rows
  /// on screen stay (they are only stale) and an error notice says so.
  Future<void> _reload() async {
    final request = ++_requestId;
    setState(() => _loading = true);
    try {
      final page = await _fetch();
      if (!mounted || request != _requestId) return;
      _show(page);
    } catch (_) {
      if (!mounted || request != _requestId) return;
      setState(() => _loading = false);
      _toast(tr('Could not refresh. Please try again.'), error: true);
    }
  }

  /// Fetches the list as it stands: tab, search, sort, filters and page.
  Future<ListPage> _fetch({bool background = false}) => api.list(
    widget.slug,
    page: _page,
    perPage: _perPage,
    search: _search.text.trim(),
    sort: _group.isNotEmpty ? _group : _sort,
    descending: _group.isNotEmpty ? false : _descending,
    filters: _requestFilters,
    advancedSearch: _advanced.encode(),
    background: background,
  );

  /// Shows a list answer and follows its `poll` and `badge`.
  void _show(ListPage page) {
    setState(() {
      _rows = page.rows;
      _rowMeta = page.rowMeta;
      _total = page.total;
      _totals = page.summaries;
      _facets = page.facets;
      _loading = false;
      _error = null; // a poll can bring a failed list back
      _selected.removeWhere((id) => !_rows.any((r) => recordId(r) == id));
    });
    widget.onBadge?.call(page.badge);
    if (page.poll != _poll) {
      _poll = page.poll;
      _pollTimer?.cancel();
      final every = parsePollInterval(_poll);
      _pollTimer = every == null
          ? null
          : Timer.periodic(every, (_) => _pollRound());
    }
  }

  /// One background refetch of the current list. Skipped while the user is
  /// busy with it (rows selected, a dialog, sheet or page above it, a load
  /// or poll already running) or the app is not in front. A failure is
  /// silent: the next round tries again.
  Future<void> _pollRound() async {
    if (!mounted || _loading || _polling || _selected.isNotEmpty) return;
    if (!screenInFront(context)) return;
    final life = WidgetsBinding.instance.lifecycleState;
    if (life != null && life != AppLifecycleState.resumed) return;
    final generation = _requestId;
    _polling = true;
    try {
      final page = await _fetch(background: true);
      // a user-started load since then wins: drop this answer
      if (!mounted || generation != _requestId) return;
      _show(page);
    } catch (_) {
      // silent: no error toast every round
    } finally {
      _polling = false;
    }
  }

  void _onSearchChanged(String _) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 350), () {
      _page = 1;
      _load();
    });
  }

  void _toast(String message, {bool error = false}) {
    if (!mounted) return;
    final scheme = Theme.of(context).colorScheme;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(
          content: Text(message),
          backgroundColor: error ? scheme.error : null,
        ),
      );
  }

  /// Opens the create form, or record [id]'s form. An edit form shows View
  /// when the record has a view page; [inView] when the form was opened from
  /// that page, so View just goes back to it.
  Future<void> _openForm({
    String? id,
    bool readOnly = false,
    bool inView = false,
    Map<String, String> fill = const {},
  }) async {
    String? created;
    final saved = await showResourceForm(
      context,
      admin: admin,
      slug: widget.slug,
      id: id,
      readOnly: readOnly,
      onCreated: (id) => created = id,
      fill: fill,
      onView: id != null && _canView()
          ? (inView ? () {} : () => _openView(id))
          : null,
    );
    if (saved == true) {
      _toast(id == null ? tr('Created') : tr('Saved'));
      _load();
      if (created != null &&
          mounted &&
          _canView() &&
          admin.resourceMeta(widget.slug)['after_create'] == 'view') {
        await _openView(created!);
      }
    }
  }

  Future<bool> _confirm(String title, String message) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(title),
        content: Text(message),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(tr('Cancel')),
          ),
          FilledButton(
            key: const Key('confirm-delete'),
            style: FilledButton.styleFrom(
              backgroundColor: Theme.of(ctx).colorScheme.error,
            ),
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(tr('Delete')),
          ),
        ],
      ),
    );
    return ok == true;
  }

  Future<void> _delete(Map<String, dynamic> row) async {
    if (!await _confirm(
      tr('Delete this record?'),
      tr('This cannot be undone.'),
    )) {
      return;
    }
    try {
      await api.delete(widget.slug, recordId(row));
      _toast(tr('Deleted'));
      _load();
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  Future<void> _restore(Map<String, dynamic> row) async {
    try {
      await api.restoreRecord(widget.slug, recordId(row));
      _toast(tr('Restored'));
      _load();
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  Future<void> _forceDelete(Map<String, dynamic> row) async {
    if (!await _confirm(
      tr('Delete this record for good?'),
      tr('It cannot be restored afterwards.'),
    )) {
      return;
    }
    try {
      await api.forceDelete(widget.slug, recordId(row));
      _toast(tr('Deleted for good'));
      _load();
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  Future<void> _deleteSelected() async {
    final ids = _selected.toList();
    if (ids.isEmpty) return;
    if (!await _confirm(
      tr('Delete {n} records?', {'n': ids.length}),
      tr('This cannot be undone.'),
    )) {
      return;
    }
    try {
      await api.deleteMany(widget.slug, ids);
      _selected.clear();
      _toast(tr('Deleted'));
      _load();
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  Future<void> _toggleCell(
    Map<String, dynamic> row,
    String column,
    bool value,
  ) async {
    final previous = row[column];
    setState(() => row[column] = value);
    final id = recordId(row);
    final meta = _rowMeta[id];
    try {
      final version = await api.updateCell(
        widget.slug,
        id,
        column,
        value,
        version: meta?['version']?.toString(),
      );
      if (version != null && meta != null) meta['version'] = version;
    } on ApiException catch (e) {
      if (mounted) setState(() => row[column] = previous);
      _toast(
        e.isConflict
            ? tr(
                'This record was changed by someone else. Reload the list to see their changes.',
              )
            : e.message,
        error: true,
      );
    }
  }

  // ------------------------------------------------------------------ export

  String _exportText(Map<String, dynamic> column, dynamic value) {
    switch ('${column['type']}') {
      case 'money':
        final n = value is num ? value : num.tryParse('$value');
        return n == null ? '' : n.toStringAsFixed(2);
      case 'datetime':
        return formatDateTime(value);
      default:
        return displayValue(value);
    }
  }

  /// Exports on the server as a background job, then saves the file.
  Future<void> _exportJob(String format) async {
    final columns = [
      for (final c in _columns)
        if (c['type'] != 'image') '${c['name']}',
    ];
    var job = await api.startExportJob(
      widget.slug,
      format,
      search: _search.text.trim(),
      sort: _sort,
      descending: _descending,
      filters: _requestFilters,
      advancedSearch: _advanced.encode(),
      ids: _selected.toList(),
      columns: columns,
    );
    final id = '${job['id']}';
    _toast(tr('Preparing the export…'));
    while (job['status'] == 'queued' || job['status'] == 'running') {
      await Future<void>.delayed(jobPollInterval);
      if (!mounted) return;
      job = await api.job(id);
    }
    if (job['status'] != 'done') {
      _toast(
        tr('The export failed: {message}', {'message': job['message'] ?? ''}),
        error: true,
      );
      return;
    }
    final bytes = await api.jobFile(id);
    final name = '${job['file_name'] ?? '${widget.slug}.$format'}';
    final ok = await saveFile(
      name,
      bytes,
      format == 'xlsx'
          ? 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
          : 'text/csv',
    );
    _toast(
      ok
          ? tr('Exported {n} rows.', {'n': job['total'] ?? ''})
          : tr('Export is not available on this device yet.'),
    );
  }

  Future<void> _export(String format) async {
    if (_exporting) return;
    setState(() => _exporting = true);
    if (admin.schema['background_jobs'] == true) {
      try {
        await _exportJob(format);
      } on ApiException catch (e) {
        _toast(e.message, error: true);
      } finally {
        if (mounted) setState(() => _exporting = false);
      }
      return;
    }
    try {
      final columns = _columns.where((c) => c['type'] != 'image').toList();
      final limits = admin.schema['export'];
      final maxRows =
          (limits is Map ? (limits['max_rows'] as num?)?.toInt() : null) ??
          5000;
      final chunkSize =
          ((limits is Map ? (limits['max_per_page'] as num?)?.toInt() : null) ??
                  200)
              .clamp(1, 1000);

      var rows = <Map<String, dynamic>>[];
      if (_selected.isNotEmpty) {
        rows = _rows.where((r) => _selected.contains(recordId(r))).toList();
      } else {
        // page through the current search / filter result, capped
        var page = 1;
        while (rows.length < maxRows) {
          final chunk = await api.list(
            widget.slug,
            page: page,
            perPage: chunkSize,
            search: _search.text.trim(),
            sort: _sort,
            descending: _descending,
            filters: _requestFilters,
          );
          rows.addAll(chunk.rows);
          if (chunk.rows.isEmpty || rows.length >= chunk.total) break;
          page++;
        }
        if (rows.length > maxRows) rows = rows.sublist(0, maxRows);
      }

      final export = TableExport(
        headers: [
          for (final c in columns) '${c['label'] ?? humanize('${c['name']}')}',
        ],
        rows: [
          for (final r in rows)
            [
              for (final c in columns)
                _exportText(c, valueAt(r, '${c['name']}')),
            ],
        ],
      );
      final name = '${widget.slug}-${formatDate(DateTime.now())}';
      final ok = format == 'xlsx'
          ? await saveFile(
              '$name.xlsx',
              export.toXlsx(
                sheetName: '${_resource['plural_model_name'] ?? tr('Export')}',
              ),
              'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
            )
          : await saveFile('$name.csv', export.toCsv(), 'text/csv');
      if (ok) {
        _toast(
          rows.length >= maxRows && _selected.isEmpty
              ? tr('Exported {n} rows (limit reached).', {'n': rows.length})
              : tr('Exported {n} rows.', {'n': rows.length}),
        );
      } else {
        _toast(tr('Export is not available on this device yet.'), error: true);
      }
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    } finally {
      if (mounted) setState(() => _exporting = false);
    }
  }

  // ------------------------------------------------------------------ build

  @override
  Widget build(BuildContext context) {
    final sizes = AdminSizes.of(context);
    final wide = !sizes.isPhone;
    final page = Padding(
      padding: EdgeInsets.all(sizes.pagePadding),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _toolbar(context),
          SizedBox(height: sizes.gap + 2),
          if (_tabs.isNotEmpty) ...[
            _tabBar(context),
            SizedBox(height: sizes.gap),
          ],
          if (_selected.isNotEmpty) _selectionBar(context),
          Expanded(
            child: Card(
              clipBehavior: Clip.antiAlias,
              child: Column(
                children: [
                  if (_loading)
                    const LinearProgressIndicator(minHeight: 2)
                  else
                    const SizedBox(height: 2),
                  if (_pick != null) _pickBar(context),
                  Expanded(child: _content(context, wide)),
                  const Divider(),
                  _pagination(context),
                ],
              ),
            ),
          ),
        ],
      ),
    );
    if (!sizes.isPhone || !_canCreate || _showBoard) return page;
    // phones: "New" is a floating button above the pagination bar
    return Stack(
      children: [
        Positioned.fill(child: page),
        PositionedDirectional(
          end: sizes.pagePadding + 12,
          bottom: sizes.pagePadding + 60,
          child: _createLink(
            (onTap) => FloatingActionButton(
              key: const Key('list-create'),
              tooltip: _createLabel,
              onPressed: onTap,
              child: const Icon(Icons.add),
            ),
          ),
        ),
      ],
    );
  }

  /// The toolbar's secondary actions, most important first: the ones that
  /// do not fit go under the "more" menu (on a phone, all of them).
  List<_ToolAction> _toolActions(BuildContext context) {
    final primary = Theme.of(context).colorScheme.primary;
    final main = {for (final a in _mainActions) a['name']};
    return [
      for (final a in _headerActions)
        if (!main.contains(a['name']))
          _ToolAction(
            id: 'header-${a['name']}',
            label: '${a['label'] ?? humanize('${a['name']}')}',
            icon: Icon(
              adminIcon(
                a['icon'] as String?,
                fallback: Icons.play_circle_outline,
              ),
            ),
            onPressed: () => _runHeaderAction(a),
          ),
      // the headings have its filters; rules of a saved view stay editable
      if (_advancedEnabled && (!_columnFilters || !_advanced.isEmpty))
        _ToolAction(
          id: 'advanced-search',
          label: tr('Advanced search'),
          icon: Badge(
            isLabelVisible: !_advanced.isEmpty,
            label: Text('${_advanced.length}'),
            child: Icon(
              Icons.manage_search,
              color: _advanced.isEmpty ? null : primary,
            ),
          ),
          onPressed: _editAdvanced,
        ),
      if (_viewsEnabled)
        _ToolAction(
          id: 'views',
          label: _currentView == null
              ? tr('Saved views')
              : '${tr('Saved views')}: ${_currentView!['name']}',
          icon: const Icon(Icons.bookmarks_outlined),
          menu: _viewItems,
          onSelected: _onViewSelected,
          inline: _viewsMenu(),
        ),
      if (_groups.isNotEmpty)
        _ToolAction(
          id: 'group',
          label: tr('Group by'),
          icon: Icon(Icons.segment, color: _group.isEmpty ? null : primary),
          menu: () => [
            CheckedPopupMenuItem(
              key: const Key('group-none'),
              value: '',
              checked: _group.isEmpty,
              child: Text(tr('No grouping')),
            ),
            for (final g in _groups)
              CheckedPopupMenuItem(
                key: Key('group-$g'),
                value: g,
                checked: _group == g,
                child: Text(_columnLabel(g)),
              ),
          ],
          onSelected: (g) {
            setState(() {
              _group = g;
              _page = 1;
            });
            _load();
          },
        ),
      if (_allColumns.any((c) => c['toggleable'] == true))
        _ToolAction(
          id: 'columns',
          label: tr('Columns'),
          icon: const Icon(Icons.view_column_outlined),
          menu: () => [
            for (final c in _allColumns.where((c) => c['toggleable'] == true))
              CheckedPopupMenuItem<String>(
                key: Key('column-toggle-${c['name']}'),
                value: '${c['name']}',
                checked: _isShown(c),
                child: Text('${c['label'] ?? humanize('${c['name']}')}'),
              ),
          ],
          onSelected: _toggleColumn,
        ),
      if (_hasBoard)
        _ToolAction(
          id: 'board',
          label: _showBoard ? tr('Table') : tr('Board'),
          icon: Icon(
            _showBoard ? Icons.table_rows_outlined : Icons.view_kanban_outlined,
          ),
          onPressed: () => setState(() => _showBoard = !_showBoard),
        ),
      if (_exportEnabled)
        _ToolAction(
          id: 'export',
          label: tr('Export'),
          icon: const Icon(Icons.download_outlined),
          enabled: !_exporting,
          menu: () => [
            PopupMenuItem(value: 'csv', child: Text(tr('Export CSV'))),
            PopupMenuItem(value: 'xlsx', child: Text(tr('Export Excel'))),
          ],
          onSelected: _export,
          inline: PopupMenuButton<String>(
            key: const Key('list-export'),
            tooltip: tr('Export'),
            enabled: !_exporting,
            onSelected: _export,
            itemBuilder: (_) => [
              PopupMenuItem(value: 'csv', child: Text(tr('Export CSV'))),
              PopupMenuItem(value: 'xlsx', child: Text(tr('Export Excel'))),
            ],
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: _exporting
                  ? const SizedBox(
                      width: 20,
                      height: 20,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.download_outlined, size: 20),
            ),
          ),
        ),
      if (admin.can(widget.slug, 'import'))
        _ToolAction(
          id: 'import',
          label: tr('Import'),
          icon: const Icon(Icons.upload_file_outlined),
          onPressed: () async {
            final after = _meta['after_import'];
            final n = await showImportDialog(
              context,
              api: api,
              slug: widget.slug,
              title: '${_resource['plural_model_name'] ?? widget.slug}',
              help: _meta['import_help'] as String?,
              after: after is Map ? '${after['label']}' : null,
              onAfter: after is Map
                  ? () => admin.open('pages/${after['page']}')
                  : null,
            );
            if (n != null && n > 0 && mounted) _load();
          },
        ),
      if (_reorderable)
        _ToolAction(
          id: 'reorder',
          label: _canReorderNow
              ? tr('Reorder')
              : tr('Clear search, filters, sorting and grouping to reorder'),
          icon: const Icon(Icons.swap_vert),
          enabled: _canReorderNow && _rows.length > 1,
          onPressed: _reorder,
        ),
      _ToolAction(
        id: 'refresh',
        label: tr('Refresh'),
        icon: const Icon(Icons.refresh),
        onPressed: _load,
      ),
    ];
  }

  Widget _inlineAction(_ToolAction a) {
    if (a.inline != null) return a.inline!;
    if (a.menu != null) {
      return PopupMenuButton<String>(
        key: Key('list-${a.id}'),
        tooltip: a.label,
        enabled: a.enabled,
        icon: a.icon,
        onSelected: a.onSelected,
        itemBuilder: (_) => a.menu!(),
      );
    }
    IconButton button(VoidCallback? onPressed) => IconButton(
      key: Key('list-${a.id}'),
      tooltip: a.label,
      icon: a.icon,
      onPressed: onPressed,
    );
    if (a.id.startsWith('header-')) {
      return GuideTarget.button(
        key: 'list.${widget.slug}.header.${a.id.substring(7)}',
        label: a.label,
        onPressed: a.enabled ? a.onPressed : null,
        builder: (_, onPressed) => button(onPressed),
      );
    }
    return button(a.enabled ? a.onPressed : null);
  }

  final _moreKey = GlobalKey();

  /// The ⋮ menu with the actions that did not fit. An action with its own
  /// menu (group by, columns, export, views) opens it from the same spot.
  Widget _moreMenu(List<_ToolAction> actions) {
    return KeyedSubtree(
      key: _moreKey,
      child: PopupMenuButton<String>(
        key: const Key('list-more'),
        tooltip: tr('More'),
        icon: const Icon(Icons.more_vert),
        position: PopupMenuPosition.under,
        itemBuilder: (context) => [
          for (final a in actions)
            PopupMenuItem<String>(
              key: Key('list-more-${a.id}'),
              value: a.id,
              enabled: a.enabled,
              child: Row(
                children: [
                  IconTheme.merge(
                    data: const IconThemeData(size: 20),
                    child: a.icon,
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(
                      a.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (a.menu != null)
                    const Padding(
                      padding: EdgeInsetsDirectional.only(start: 8),
                      child: Icon(Icons.arrow_right, size: 20),
                    ),
                ],
              ),
            ),
        ],
        onSelected: (id) async {
          final a = actions.firstWhere((a) => a.id == id);
          if (a.menu == null) {
            a.onPressed?.call();
            return;
          }
          final anchor = _moreKey.currentContext;
          if (anchor == null) return;
          final button = anchor.findRenderObject()! as RenderBox;
          final overlay =
              Navigator.of(anchor).overlay!.context.findRenderObject()!
                  as RenderBox;
          final rect = Rect.fromPoints(
            button.localToGlobal(
              Offset(0, button.size.height),
              ancestor: overlay,
            ),
            button.localToGlobal(
              button.size.bottomRight(Offset.zero),
              ancestor: overlay,
            ),
          );
          final v = await showMenu<String>(
            context: anchor,
            position: RelativeRect.fromRect(rect, Offset.zero & overlay.size),
            items: a.menu!(),
          );
          if (v != null) a.onSelected?.call(v);
        },
      ),
    );
  }

  String get _createLabel =>
      tr('New {name}', {'name': _resource['model_name'] ?? ''}).trim();

  /// The create button, marked for walkthroughs as the link to the create
  /// form; [build] gets the tap to give the button.
  Widget _createLink(Widget Function(VoidCallback onTap) build) => guideLink(
    key: 'list.${widget.slug}.create',
    path: '${admin.panelPath}/resources/${widget.slug}/new',
    label: _createLabel,
    onTap: () => _openForm(),
    builder: (_, onTap) => build(onTap),
  );

  Widget _toolbar(BuildContext context) {
    final theme = Theme.of(context);
    final sizes = AdminSizes.of(context);
    final searchField = SizedBox(
      height: sizes.searchHeight,
      child: GuideTarget.text(
        key: 'list.${widget.slug}.search',
        controller: _search,
        label: tr('Search'),
        // a walkthrough's fill searches as typing does
        onFill: (v) {
          _search.text = v;
          _onSearchChanged(v);
          return true;
        },
        child: TextField(
          key: const Key('list-search'),
          controller: _search,
          onChanged: _onSearchChanged,
          textInputAction: TextInputAction.search,
          onSubmitted: (_) {
            _debounce?.cancel();
            _page = 1;
            _load();
          },
          style: theme.textTheme.bodyMedium,
          textAlignVertical: TextAlignVertical.center,
          // fill the toolbar's search height exactly
          expands: true,
          maxLines: null,
          decoration: InputDecoration(
            hintText: tr('Search'),
            contentPadding: const EdgeInsets.symmetric(horizontal: 12),
            prefixIcon: const Icon(Icons.search, size: 20),
            suffixIcon: _search.text.isEmpty
                ? null
                : IconButton(
                    tooltip: tr('Clear'),
                    icon: const Icon(Icons.close, size: 18),
                    onPressed: () {
                      _search.clear();
                      _page = 1;
                      _load();
                    },
                  ),
          ),
        ),
      ),
    );

    // those of a column are opened from it; over the table are the others,
    // and what is on
    final ofColumn = {
      if (_columnFilters)
        for (final c in _allColumns) '${c['name']}',
    };
    final headings =
        !sizes.isPhone &&
        !_showBoard &&
        ((_resource['content_grid'] as num?) ?? 0) <= 0;
    final filters = [
      if (_columnFilters && !headings && !_showBoard)
        OutlinedButton.icon(
          key: const Key('list-column-filters'),
          onPressed: _chooseColumnFilter,
          icon: const Icon(Icons.filter_alt_outlined, size: 18),
          label: Text(tr('Sort and filter')),
        ),
      for (final f in _filterDefs)
        if (!ofColumn.contains(filterKey(f)))
          _filterChip(context, f)
        else if ((_filters[filterKey(f)] ?? '').isNotEmpty)
          _activeChip(f),
    ];
    Widget filterRow() => GuideTarget.custom(
      key: 'list.${widget.slug}.filters',
      label: tr('Filters'),
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (final f in filters)
              Padding(
                padding: EdgeInsetsDirectional.only(end: sizes.gap - 2),
                child: f,
              ),
          ],
        ),
      ),
    );

    final all = _toolActions(context);
    final main = _mainActions;

    return LayoutBuilder(
      builder: (context, c) {
        // which actions show as icons: all of them when they fit, otherwise
        // the most important ones and a ⋮ menu; phones keep only ⋮
        final slot = sizes.iconButtonSize + 4;
        final createText = sizes.isDesktop || c.maxWidth >= 720
            ? _createLabel
            : tr('New');
        var createWidth = 0.0;
        for (final text in [
          if (_canCreate && !sizes.isPhone) createText,
          if (!sizes.isPhone)
            for (final a in main) '${a['label'] ?? humanize('${a['name']}')}',
        ]) {
          final painter = TextPainter(
            text: TextSpan(
              text: text,
              style: theme.textTheme.labelLarge?.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
            textDirection: Directionality.of(context),
          )..layout();
          createWidth += painter.width + 18 + 8 + 32 + sizes.gap;
        }
        final filtersInline = sizes.isDesktop && filters.isNotEmpty;
        final searchWidth = sizes.isPhone
            ? c.maxWidth * 0.6
            : (sizes.isDesktop
                  ? 300.0
                  : (c.maxWidth * 0.42).clamp(200.0, 300.0));
        final room =
            c.maxWidth -
            searchWidth -
            sizes.gap -
            createWidth -
            (filtersInline ? 180 : 0);
        final fit = sizes.isPhone ? 0 : (room / slot).floor();
        final List<_ToolAction> inline;
        final List<_ToolAction> overflow;
        if (all.length <= fit || (sizes.isPhone && all.length == 1)) {
          inline = all;
          overflow = const [];
        } else {
          final n = (fit - 1).clamp(0, all.length);
          // the n most important stay inline, the rest go under ⋮
          final keep = all.take(n).toSet();
          inline = [
            for (final a in all)
              if (keep.contains(a)) a,
          ];
          overflow = [
            for (final a in all)
              if (!keep.contains(a)) a,
          ];
        }
        // the inline icons in a stable visual order
        inline.sort((x, y) => _actionOrder(x.id).compareTo(_actionOrder(y.id)));

        final actions = <Widget>[
          for (final a in inline) _inlineAction(a),
          if (overflow.isNotEmpty) _moreMenu(overflow),
          if (!sizes.isPhone)
            for (final (i, a) in main.reversed.indexed) ...[
              SizedBox(width: sizes.gap),
              SizedBox(
                height: sizes.searchHeight,
                child: _mainButton(a, first: i == main.length - 1),
              ),
            ],
          if (_canCreate && !sizes.isPhone) ...[
            SizedBox(width: sizes.gap),
            SizedBox(
              height: sizes.searchHeight,
              child: _createLink(
                (onTap) => FilledButton.icon(
                  key: const Key('list-create'),
                  onPressed: onTap,
                  icon: const Icon(Icons.add, size: 18),
                  label: Text(createText),
                ),
              ),
            ),
          ],
        ];

        if (filtersInline) {
          return Row(
            children: [
              SizedBox(width: searchWidth, child: searchField),
              SizedBox(width: sizes.gap),
              Expanded(child: filterRow()),
              ...actions,
            ],
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                if (sizes.isPhone)
                  Expanded(child: searchField)
                else ...[
                  SizedBox(width: searchWidth, child: searchField),
                  const Spacer(),
                ],
                if (sizes.isPhone) const SizedBox(width: 4),
                ...actions,
              ],
            ),
            if (sizes.isPhone && main.isNotEmpty) ...[
              SizedBox(height: sizes.gap),
              Row(
                children: [
                  for (final (i, a) in main.indexed) ...[
                    if (i > 0) SizedBox(width: sizes.gap),
                    Expanded(child: _mainButton(a, first: i == 0)),
                  ],
                ],
              ),
            ],
            if (filters.isNotEmpty) ...[
              SizedBox(height: sizes.gap),
              filterRow(),
            ],
          ],
        );
      },
    );
  }

  static const _visualOrder = [
    'refresh',
    'group',
    'advanced-search',
    'columns',
    'board',
    'reorder',
    'views',
    'import',
    'export',
  ];

  static int _actionOrder(String id) => _visualOrder.indexOf(id);

  Widget _filterChip(BuildContext context, Map<String, dynamic> filter) {
    if (filter['type'] == 'refined') return _refinedChip(context, filter);
    if (filter['type'] == 'date_range' || filter['type'] == 'number_range') {
      return _rangeChip(context, filter);
    }
    final theme = Theme.of(context);
    final column = '${filter['column'] ?? filter['name']}';
    final options = FieldOption.listFrom(filter['options']);
    final current = _filters[column];
    final selected = options.where((o) => o.value == current);
    final label = '${filter['label'] ?? humanize(column)}';

    return PopupMenuButton<String>(
      key: Key('filter-$column'),
      tooltip: label,
      onSelected: (v) {
        setState(() {
          if (v.isEmpty) {
            _filters.remove(column);
          } else {
            _filters[column] = v;
          }
          _page = 1;
        });
        _load();
      },
      itemBuilder: (_) => [
        PopupMenuItem(value: '', child: Text(tr('All'))),
        for (final o in options)
          PopupMenuItem(value: o.value, child: Text(o.label)),
      ],
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: selected.isEmpty
                ? theme.dividerColor
                : theme.colorScheme.primary,
          ),
          color: selected.isEmpty
              ? null
              : theme.colorScheme.primary.withValues(alpha: 0.08),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.filter_list,
              size: 16,
              color: selected.isEmpty
                  ? theme.colorScheme.onSurfaceVariant
                  : theme.colorScheme.primary,
            ),
            const SizedBox(width: 6),
            Text(
              selected.isEmpty ? label : '$label: ${selected.first.label}',
              style: const TextStyle(fontSize: 13),
            ),
          ],
        ),
      ),
    );
  }

  /// The kanban board instead of the table (Resource.Kanban).
  bool _showBoard = false;
  bool get _hasBoard => _meta['board'] is Map;

  /// Only the server's all-results totals: no page row or subtotals
  /// (Table.TotalsOnly, for tables whose rows overlap).
  bool get _totalsOnly {
    final t = _meta['table'];
    return t is Map && t['totals_only'] == true;
  }

  void _selectTab(String key) {
    if (key == _activeTab) return;
    setState(() {
      _activeTab = key;
      _page = 1;
      _selected.clear();
    });
    _load();
  }

  Widget _tabBar(BuildContext context) {
    return SingleChildScrollView(
      key: const Key('list-tabs'),
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (final t in _tabs)
            Padding(
              padding: const EdgeInsetsDirectional.only(end: 8),
              child: GuideTarget.button(
                key: 'list.${widget.slug}.tab.${t['key']}',
                label: tr(_tabLabel(t)),
                safe: true,
                onPressed: () => _selectTab('${t['key']}'),
                builder: (_, onPressed) => ChoiceChip(
                  key: Key('list-tab-${t['key']}'),
                  selected: '${t['key']}' == _activeTab,
                  onSelected: (_) => onPressed?.call(),
                  label: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(tr(_tabLabel(t))),
                      if ('${t['badge'] ?? ''}'.isNotEmpty) ...[
                        const SizedBox(width: 6),
                        Text(
                          '${t['badge']}',
                          key: Key('list-tab-badge-${t['key']}'),
                          style: Theme.of(context).textTheme.labelSmall,
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }

  /// The tab's label as the server sent it; tr() translates it when the
  /// panel knows the words.
  String _tabLabel(Map<String, dynamic> t) => '${t['label'] ?? t['key']}';

  bool get _reorderable {
    final t = _meta['table'];
    return t is Map && t['reorderable'] == true;
  }

  /// Rows can be reordered on the plain list only, where they are shown in
  /// their real order: no tab query either.
  bool get _canReorderNow =>
      _search.text.trim().isEmpty &&
      _requestFilters.isEmpty &&
      _advanced.isEmpty &&
      _sort.isEmpty &&
      _group.isEmpty;

  Future<void> _reorder() async {
    final columns = _columns;
    final ids = await showReorderDialog(
      context,
      rows: [
        for (final r in _rows) (id: recordId(r), title: _title(r, columns)),
      ],
    );
    if (ids == null) return;
    try {
      await api.reorder(widget.slug, ids, offset: (_page - 1) * _perPage);
      _toast(tr('Order saved.'));
      _load();
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  List<String> get _bulkEditFields {
    final f = _meta['bulk_edit'];
    return f is List ? [for (final x in f) '$x'] : const [];
  }

  Future<void> _bulkEdit() async {
    final res = await showBulkEditDialog(
      context,
      api: api,
      slug: widget.slug,
      ids: _selected.toList(),
      fields: _bulkEditFields,
    );
    if (res == null) return;
    final failed = (res['failed'] as num?)?.toInt() ?? 0;
    _toast(
      failed == 0
          ? tr('{n} records changed.', {'n': res['updated']})
          : tr('{n} changed, {failed} not changed.', {
              'n': res['updated'],
              'failed': failed,
            }),
      error: failed > 0,
    );
    setState(_selected.clear);
    _load();
  }

  Widget _selectionBar(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
      decoration: BoxDecoration(
        color: theme.colorScheme.primary.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Row(
        children: [
          Text(
            tr('{n} selected', {'n': _selected.length}),
            style: const TextStyle(fontWeight: FontWeight.w600),
          ),
          const Spacer(),
          TextButton(
            onPressed: () => setState(_selected.clear),
            child: Text(tr('Clear')),
          ),
          for (final a in _bulkActionList)
            if (a['link'] == true)
              TextButton.icon(
                key: Key('bulk-link-${a['name']}'),
                onPressed: () => _openBulkLink('${a['name']}'),
                icon: Icon(adminIcon('${a['icon'] ?? ''}'), size: 18),
                label: Text('${a['label'] ?? a['name']}'),
              ),
          if (_bulkEditFields.isNotEmpty)
            TextButton.icon(
              key: const Key('bulk-edit'),
              onPressed: _bulkEdit,
              icon: const Icon(Icons.edit_note, size: 18),
              label: Text(tr('Change')),
            ),
          if (_canDeleteAny && _bulkActions.contains('delete_bulk'))
            TextButton.icon(
              key: const Key('bulk-delete'),
              onPressed: _deleteSelected,
              icon: Icon(
                Icons.delete_outline,
                size: 18,
                color: theme.colorScheme.error,
              ),
              label: Text(
                tr('Delete'),
                style: TextStyle(color: theme.colorScheme.error),
              ),
            ),
        ],
      ),
    );
  }

  Widget _content(BuildContext context, bool wide) {
    final theme = Theme.of(context);
    if (_showBoard) {
      return KanbanBoardView(
        api: api,
        slug: widget.slug,
        search: _search.text.trim(),
        onOpen: _canView()
            ? _openView
            : (_hasForm ? (id) => _openForm(id: id) : null),
      );
    }
    if (_error != null) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(_error!, style: TextStyle(color: theme.colorScheme.error)),
            const SizedBox(height: 12),
            OutlinedButton(onPressed: _load, child: Text(tr('Try again'))),
          ],
        ),
      );
    }
    if (_rows.isEmpty && !_loading) {
      final filtered = _search.text.isNotEmpty || _requestFilters.isNotEmpty;
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.inbox_outlined,
              size: 44,
              color: theme.colorScheme.onSurfaceVariant,
            ),
            const SizedBox(height: 10),
            Text(
              filtered
                  ? tr('No records match your search.')
                  : tr('No records yet.'),
              style: TextStyle(color: theme.colorScheme.onSurfaceVariant),
            ),
          ],
        ),
      );
    }
    final grid = (_resource['content_grid'] as num?)?.toDouble() ?? 0;
    if (grid > 0) return _grid(context, grid);
    return wide ? _table(context) : _cards(context);
  }

  /// The records as a grid of cards (Resource.ContentGrid): picture on
  /// top, title, up to two more columns, and the row actions.
  Widget _grid(BuildContext context, double minCardWidth) {
    final theme = Theme.of(context);
    final imageColumn = _columns.cast<Map<String, dynamic>?>().firstWhere(
      (c) => c!['type'] == 'image',
      orElse: () => null,
    );
    final columns = [
      for (final c in _columns)
        if (imageColumn == null || c['name'] != imageColumn['name']) c,
    ];
    final rows = [
      for (final e in _tableRows(_columns))
        if (e.row != null) e.row!,
    ];
    return LayoutBuilder(
      builder: (context, box) {
        const gap = 12.0;
        final usable = box.maxWidth - gap * 2;
        // phones: two narrow cards side by side rather than one huge card
        final min = usable < minCardWidth * 2
            ? (usable - gap) / 2
            : minCardWidth;
        final cols = (usable / min).floor().clamp(1, 6);
        final cardWidth = (usable - gap * (cols - 1)) / cols;
        final pictureHeight = imageColumn == null ? 0.0 : cardWidth * 3 / 4;
        final extra = columns.length > 1 ? (columns.length > 2 ? 2 : 1) : 0;
        // an audio player is a 48px button, not a 20px line of text
        final players = columns
            .skip(1)
            .take(2)
            .where((c) => c['type'] == 'audio')
            .length;
        final extent = pictureHeight + 74 + extra * 20 + players * 28 + 44;
        return GridView.builder(
          key: const Key('resource-grid'),
          padding: EdgeInsets.fromLTRB(gap, gap, gap, _canCreate ? 84 : gap),
          gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
            crossAxisCount: cols,
            crossAxisSpacing: gap,
            mainAxisSpacing: gap,
            mainAxisExtent: extent,
          ),
          itemCount: rows.length,
          itemBuilder: (context, i) {
            final row = rows[i];
            final title = _title(row, columns);
            final open = _rowOpener(row);
            return Card(
              key: Key('grid-card-${recordId(row)}'),
              margin: EdgeInsets.zero,
              clipBehavior: Clip.antiAlias,
              child: InkWell(
                onTap: open,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (imageColumn != null)
                      cardPicture(
                        context,
                        imageColumn,
                        row,
                        width: cardWidth,
                        height: pictureHeight,
                        radius: 0,
                      ),
                    Padding(
                      padding: const EdgeInsets.fromLTRB(12, 10, 12, 0),
                      child: Text(
                        title,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontWeight: FontWeight.w600,
                          fontSize: 15,
                        ),
                      ),
                    ),
                    for (final c in columns.skip(1).take(2))
                      Padding(
                        padding: const EdgeInsets.fromLTRB(12, 4, 12, 0),
                        child: DefaultTextStyle.merge(
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          child: Align(
                            alignment: AlignmentDirectional.centerStart,
                            child: _cell(context, c, row),
                          ),
                        ),
                      ),
                    const Spacer(),
                    Align(
                      alignment: AlignmentDirectional.centerEnd,
                      child: Padding(
                        padding: const EdgeInsetsDirectional.only(
                          end: 4,
                          bottom: 2,
                        ),
                        child: FittedBox(
                          fit: BoxFit.scaleDown,
                          child: _rowActions(context, row),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        );
      },
    );
  }

  Widget _refinedChip(BuildContext context, Map<String, dynamic> filter) {
    final theme = Theme.of(context);
    final column = '${filter['column'] ?? filter['name']}';
    final label = '${filter['label'] ?? humanize(column)}';
    final options = refinedOptions(filter['options'], facets: _facets[column]);
    final current = (_filters[column] ?? '')
        .split(',')
        .where((v) => v.isNotEmpty)
        .toSet();
    final labels = [
      for (final o in options)
        if (current.contains('${o['value']}')) '${o['label'] ?? o['value']}',
    ];
    final active = current.isNotEmpty;
    return InkWell(
      key: Key('filter-$column'),
      borderRadius: BorderRadius.circular(10),
      onTap: () async {
        final chosen = await showRefinedFilterDialog(
          context,
          label: label,
          options: options,
          selected: current,
          multiple: filter['multiple'] != false,
        );
        if (chosen == null || !mounted) return;
        setState(() {
          if (chosen.isEmpty) {
            _filters.remove(column);
          } else {
            _filters[column] = (chosen.toList()..sort()).join(',');
          }
          _page = 1;
        });
        _load();
      },
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: active ? theme.colorScheme.primary : theme.dividerColor,
          ),
          color: active
              ? theme.colorScheme.primary.withValues(alpha: 0.08)
              : null,
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.checklist,
              size: 16,
              color: active
                  ? theme.colorScheme.primary
                  : theme.colorScheme.onSurfaceVariant,
            ),
            const SizedBox(width: 6),
            Text(
              !active
                  ? label
                  : labels.length <= 2
                  ? '$label: ${labels.join(', ')}'
                  : '$label: ${tr('{n} selected', {'n': labels.length})}',
              style: const TextStyle(fontSize: 13),
            ),
          ],
        ),
      ),
    );
  }

  Widget _rangeChip(BuildContext context, Map<String, dynamic> filter) {
    final theme = Theme.of(context);
    final column = '${filter['column'] ?? filter['name']}';
    final label = '${filter['label'] ?? humanize(column)}';
    final dates = filter['type'] == 'date_range';
    final value = _filters[column] ?? '';
    final active = value.isNotEmpty;
    return InkWell(
      key: Key('filter-$column'),
      borderRadius: BorderRadius.circular(10),
      onTap: () async {
        final next = await showRangeFilterDialog(
          context,
          label: label,
          dates: dates,
          value: value,
        );
        if (next == null || !mounted) return;
        setState(() {
          if (next.isEmpty) {
            _filters.remove(column);
          } else {
            _filters[column] = next;
          }
          _page = 1;
        });
        _load();
      },
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(10),
          border: Border.all(
            color: active ? theme.colorScheme.primary : theme.dividerColor,
          ),
          color: active
              ? theme.colorScheme.primary.withValues(alpha: 0.08)
              : null,
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              dates ? Icons.date_range : Icons.straighten,
              size: 16,
              color: active
                  ? theme.colorScheme.primary
                  : theme.colorScheme.onSurfaceVariant,
            ),
            const SizedBox(width: 6),
            Text(
              rangeSummary(label, value),
              style: const TextStyle(fontSize: 13),
            ),
          ],
        ),
      ),
    );
  }

  bool get _selectable => _bulkActions.isNotEmpty;

  Widget _table(BuildContext context) {
    final columns = _columns;
    final sortIndex = columns.indexWhere((c) => c['name'] == _sort);
    // custom actions (e.g. the desk's Take / Hand over / Open) count too:
    // a resource whose only row actions are custom still gets the column
    final hasRowActions =
        _actions.intersection({'view', 'edit', 'delete'}).isNotEmpty ||
        _customActions.isNotEmpty ||
        _canView();
    // Rows are keyed by id; a row whose id is missing or repeats goes
    // unkeyed, since a table with two rows keyed alike fails (a null check
    // in release builds).
    final keyed = <String>{};

    // Horizontal outside, vertical inside: the sideways scrollbar sits at
    // the bottom of the visible area (not after the last row), and mouse
    // wheel/trackpad users can always reach the row actions.
    return LayoutBuilder(
      builder: (context, constraints) => Scrollbar(
        key: const Key('table-hscroll'),
        controller: _hScroll,
        thumbVisibility: true,
        notificationPredicate: (n) =>
            n.depth == 0 && n.metrics.axis == Axis.horizontal,
        child: SingleChildScrollView(
          controller: _hScroll,
          scrollDirection: Axis.horizontal,
          child: SizedBox(
            height: constraints.maxHeight,
            child: Scrollbar(
              controller: _vScroll,
              child: SingleChildScrollView(
                controller: _vScroll,
                child: ConstrainedBox(
                  constraints: BoxConstraints(minWidth: constraints.maxWidth),
                  child: DataTable(
                    showCheckboxColumn: _selectable,
                    sortColumnIndex: sortIndex < 0 ? null : sortIndex,
                    sortAscending: !_descending,
                    columnSpacing: 28,
                    horizontalMargin: 18,
                    columns: [
                      for (final c in columns)
                        DataColumn(
                          label: ResizableHeader(
                            name: '${c['name']}',
                            width: _widths['${c['name']}'],
                            label: _headingLabel(c),
                            onResize: (w) =>
                                setState(() => _widths['${c['name']}'] = w),
                            onResizeEnd: _saveWidths,
                            onReset: () {
                              setState(() => _widths.remove('${c['name']}'));
                              _saveWidths();
                            },
                          ),
                          numeric:
                              c['type'] == 'money' || c['align'] == 'right',
                          onSort: c['sortable'] == true
                              ? (_, ascending) {
                                  setState(() {
                                    _sort = '${c['name']}';
                                    _descending = !ascending;
                                    _page = 1;
                                  });
                                  _load();
                                }
                              : null,
                        ),
                      if (hasRowActions) const DataColumn(label: Text('')),
                    ],
                    rows: [
                      for (final entry in _tableRows(columns))
                        if (entry.row == null)
                          _extraRow(context, entry, columns, hasRowActions)
                        else ...[
                          for (final row in [entry.row!])
                            DataRow(
                              key: keyed.add(recordId(row))
                                  ? ValueKey(recordId(row))
                                  : null,
                              selected: _selected.contains(recordId(row)),
                              onSelectChanged: _selectable
                                  ? (v) => setState(
                                      () => v == true
                                          ? _selected.add(recordId(row))
                                          : _selected.remove(recordId(row)),
                                    )
                                  : null,
                              cells: [
                                for (final c in columns)
                                  DataCell(
                                    sizedCell(
                                      _widths['${c['name']}'],
                                      _cell(context, c, row),
                                    ),
                                    onTap: _picker(c, row) ?? _rowOpener(row),
                                  ),
                                if (hasRowActions)
                                  DataCell(_rowActions(context, row)),
                              ],
                            ),
                        ],
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _headingLabel(Map<String, dynamic> c) {
    final name = '${c['name']}';
    final text = Text(
      '${c['label'] ?? humanize(name)}'.toUpperCase(),
      overflow: TextOverflow.ellipsis,
    );
    if (_headingFilters(name).isEmpty) return text;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _widths[name] != null ? Flexible(child: text) : text,
        _headingButton(name),
      ],
    );
  }

  /// The table's rows in order: group headers, records, group subtotals
  /// and the summary rows at the end.
  List<_TableRow> _tableRows(List<Map<String, dynamic>> columns) {
    final out = <_TableRow>[];
    final summarized = _summarized;
    Map<String, Map<String, double>> sums(List<Map<String, dynamic>> rows) => {
      for (final e in summarized.entries)
        e.key: computeSummaries(rows.map((r) => valueAt(r, e.key)), e.value),
    };
    if (_group.isEmpty) {
      out.addAll(_rows.map((r) => _TableRow(row: r)));
    } else {
      String key(Map<String, dynamic> r) => displayValue(valueAt(r, _group));
      var i = 0;
      while (i < _rows.length) {
        final k = key(_rows[i]);
        final members = <Map<String, dynamic>>[];
        while (i < _rows.length && key(_rows[i]) == k) {
          members.add(_rows[i++]);
        }
        out.add(
          _TableRow(
            label:
                '${_columnLabel(_group)}: ${k.isEmpty ? tr('(none)') : _shownText(members.first, _group)} (${members.length})',
            kind: 'group',
          ),
        );
        out.addAll(members.map((r) => _TableRow(row: r)));
        if (summarized.isNotEmpty && !_totalsOnly) {
          out.add(
            _TableRow(
              label: tr('Subtotal'),
              kind: 'subtotal',
              sums: sums(members),
            ),
          );
        }
      }
    }
    if (summarized.isNotEmpty && _rows.isNotEmpty) {
      if (!_totalsOnly) {
        out.add(
          _TableRow(label: tr('This page'), kind: 'summary', sums: sums(_rows)),
        );
      }
      if (_totals.isNotEmpty) {
        out.add(
          _TableRow(label: tr('All results'), kind: 'summary', sums: _totals),
        );
      }
    }
    for (var i = 0; i < out.length; i++) {
      out[i].pos = i;
    }
    return out;
  }

  DataRow _extraRow(
    BuildContext context,
    _TableRow entry,
    List<Map<String, dynamic>> columns,
    bool hasRowActions,
  ) {
    final theme = Theme.of(context);
    final group = entry.kind == 'group';
    final summarized = _summarized;
    return DataRow(
      key: ValueKey('${entry.kind}-${entry.pos}'),
      color: WidgetStatePropertyAll(
        group
            ? theme.colorScheme.surfaceContainerHighest
            : theme.colorScheme.surfaceContainerLow,
      ),
      cells: [
        for (var i = 0; i < columns.length; i++)
          DataCell(
            sizedCell(
              _widths['${columns[i]['name']}'],
              group
                  ? (i == 0
                        ? Text(
                            entry.label,
                            key: Key('group-row-${entry.label}'),
                            style: const TextStyle(fontWeight: FontWeight.w700),
                          )
                        : const SizedBox.shrink())
                  : summarized.containsKey('${columns[i]['name']}')
                  ? summaryCell(
                      context,
                      entry.sums?['${columns[i]['name']}'],
                      summarized['${columns[i]['name']}']!,
                    )
                  : (i == 0
                        ? Text(
                            entry.label,
                            style: TextStyle(
                              fontWeight: FontWeight.w600,
                              color: theme.colorScheme.onSurfaceVariant,
                            ),
                          )
                        : const SizedBox.shrink()),
            ),
          ),
        if (hasRowActions) const DataCell(SizedBox.shrink()),
      ],
    );
  }

  Widget _cards(BuildContext context) {
    final theme = Theme.of(context);
    // the first image column becomes the card's picture; the others are
    // listed like any column
    final imageColumn = _columns.cast<Map<String, dynamic>?>().firstWhere(
      (c) => c!['type'] == 'image',
      orElse: () => null,
    );
    final columns = [
      for (final c in _columns)
        if (imageColumn == null || c['name'] != imageColumn['name']) c,
    ];
    final entries = _tableRows(_columns);
    return ListView.separated(
      // room for the floating "New" button over the last card
      padding: EdgeInsets.only(bottom: _canCreate ? 76 : 0),
      itemCount: entries.length,
      separatorBuilder: (_, i) =>
          entries[i].row == null &&
              (i + 1 >= entries.length || entries[i + 1].row == null)
          ? const SizedBox.shrink()
          : const Divider(height: 1),
      itemBuilder: (context, i) {
        final entry = entries[i];
        if (entry.row == null) return _extraCard(context, entry);
        final row = entry.row!;
        final title = _title(row, columns);
        final titleText = Text(
          title,
          style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 15),
        );
        final titlePick = columns.isEmpty ? null : _picker(columns.first, row);
        final buttons = _rowButtons(context, row);
        // more than a few leave no room for the title beside them
        final below = buttons.length > 3;
        return InkWell(
          onTap: _rowOpener(row),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (imageColumn != null)
                  Padding(
                    padding: const EdgeInsetsDirectional.only(end: 12, top: 2),
                    child: cardPicture(context, imageColumn, row),
                  ),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: titlePick == null
                                ? titleText
                                : _pickBox(context, row, titlePick, titleText),
                          ),
                          if (!below)
                            _rowActions(context, row, buttons: buttons),
                        ],
                      ),
                      const SizedBox(height: 4),
                      Wrap(
                        spacing: 16,
                        runSpacing: 6,
                        children: [
                          for (final c in columns.skip(1))
                            Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                // a long label wraps instead of pushing
                                // the value past the card's edge
                                Flexible(
                                  child: Text(
                                    '${c['label'] ?? humanize('${c['name']}')}: ',
                                    style: theme.textTheme.bodySmall?.copyWith(
                                      color: theme.colorScheme.onSurfaceVariant,
                                    ),
                                  ),
                                ),
                                // bounded by the card, so a wide cell (an
                                // audio player) shrinks instead of
                                // overflowing a phone's width
                                Flexible(child: _cell(context, c, row)),
                              ],
                            ),
                        ],
                      ),
                      if (below)
                        Padding(
                          padding: const EdgeInsets.only(top: 4),
                          child: _rowActions(
                            context,
                            row,
                            buttons: buttons,
                            wrap: true,
                          ),
                        ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  /// A group header or summary block of the card layout.
  Widget _extraCard(BuildContext context, _TableRow entry) {
    final theme = Theme.of(context);
    if (entry.kind == 'group') {
      return Container(
        key: Key('group-card-${entry.label}'),
        color: theme.colorScheme.surfaceContainerHighest,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
        child: Text(
          entry.label,
          key: Key('group-row-${entry.label}'),
          style: const TextStyle(fontWeight: FontWeight.w700),
        ),
      );
    }
    final summarized = _summarized;
    return Container(
      key: Key('${entry.kind}-card-${entry.pos}'),
      color: theme.colorScheme.surfaceContainerLow,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            entry.label,
            style: TextStyle(
              fontWeight: FontWeight.w600,
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 4),
          Wrap(
            spacing: 20,
            runSpacing: 6,
            children: [
              for (final e in summarized.entries)
                if (entry.sums?[e.key] != null)
                  Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        _columnLabel(e.key),
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                      summaryCell(context, entry.sums![e.key], e.value),
                    ],
                  ),
            ],
          ),
        ],
      ),
    );
  }

  /// The buttons of a row side by side, or on several lines with [wrap].
  Widget _rowActions(
    BuildContext context,
    Map<String, dynamic> row, {
    List<Widget>? buttons,
    bool wrap = false,
  }) {
    buttons ??= _rowButtons(context, row);
    final actions = wrap
        ? Wrap(children: buttons)
        : Row(mainAxisSize: MainAxisSize.min, children: buttons);
    // the first row's are marked for walkthroughs, see _rowButtons
    if (_rows.isEmpty || recordId(_rows.first) != recordId(row)) return actions;
    return GuideTarget.custom(
      key: 'list.${widget.slug}.row.menu',
      label: tr('Row actions'),
      child: actions,
    );
  }

  List<Widget> _rowButtons(BuildContext context, Map<String, dynamic> row) {
    final theme = Theme.of(context);
    final id = recordId(row);
    // the first row's actions are marked for walkthroughs (a key names one
    // control on the screen)
    final marked = _rows.isNotEmpty && recordId(_rows.first) == id;
    Widget action(
      String name,
      String label,
      VoidCallback onPressed,
      Widget Function(VoidCallback? onPressed) build,
    ) => marked
        ? GuideTarget.button(
            key: 'list.${widget.slug}.row.$name',
            label: label,
            onPressed: onPressed,
            builder: (_, onPressed) => build(onPressed),
          )
        : build(onPressed);
    return [
      if (_canView(row))
        action(
          'view',
          tr('View'),
          () => _openView(id),
          (onPressed) => IconButton(
            key: Key('row-view-$id'),
            tooltip: tr('View'),
            visualDensity: VisualDensity.compact,
            icon: const Icon(Icons.visibility_outlined, size: 19),
            onPressed: onPressed,
          ),
        )
      else if (_actions.contains('view') && _hasForm)
        action(
          'view',
          tr('View'),
          () => _openForm(id: id, readOnly: true),
          (onPressed) => IconButton(
            key: Key('row-view-$id'),
            tooltip: tr('View'),
            visualDensity: VisualDensity.compact,
            icon: const Icon(Icons.visibility_outlined, size: 19),
            onPressed: onPressed,
          ),
        ),
      for (final a in _rowCustomActions(row))
        action(
          '${a['name']}',
          '${a['label'] ?? a['name']}',
          () => _runAction(row, a),
          (onPressed) => IconButton(
            key: Key('row-action-${a['name']}-$id'),
            tooltip: '${a['label'] ?? a['name']}',
            visualDensity: VisualDensity.compact,
            icon: Icon(
              adminIcon(
                a['icon'] as String?,
                fallback: Icons.play_circle_outline,
              ),
              size: 19,
              color: AdminPalette.of(
                context,
              ).color('${a['color'] ?? 'primary'}', 500),
            ),
            onPressed: onPressed,
          ),
        ),
      if (_actions.contains('edit') && _hasForm && _rowAllows(row, 'update'))
        action(
          'edit',
          tr('Edit'),
          () => _openForm(id: id),
          (onPressed) => IconButton(
            key: Key('row-edit-$id'),
            tooltip: tr('Edit'),
            visualDensity: VisualDensity.compact,
            icon: const Icon(Icons.edit_outlined, size: 19),
            onPressed: onPressed,
          ),
        ),
      if (_rowMeta[id]?['restore'] == true)
        action(
          'restore',
          tr('Restore'),
          () => _restore(row),
          (onPressed) => IconButton(
            key: Key('row-restore-$id'),
            tooltip: tr('Restore'),
            visualDensity: VisualDensity.compact,
            icon: const Icon(Icons.restore_from_trash_outlined, size: 19),
            onPressed: onPressed,
          ),
        ),
      if (_rowMeta[id]?['force_delete'] == true)
        action(
          'force_delete',
          tr('Delete for good'),
          () => _forceDelete(row),
          (onPressed) => IconButton(
            key: Key('row-force-delete-$id'),
            tooltip: tr('Delete for good'),
            visualDensity: VisualDensity.compact,
            icon: Icon(
              Icons.delete_forever_outlined,
              size: 19,
              color: theme.colorScheme.error,
            ),
            onPressed: onPressed,
          ),
        ),
      if (_actions.contains('delete') &&
          _canDeleteAny &&
          _rowAllows(row, 'delete'))
        action(
          'delete',
          tr('Delete'),
          () => _delete(row),
          (onPressed) => IconButton(
            key: Key('row-delete-$id'),
            tooltip: tr('Delete'),
            visualDensity: VisualDensity.compact,
            icon: Icon(
              Icons.delete_outline,
              size: 19,
              color: theme.colorScheme.error,
            ),
            onPressed: onPressed,
          ),
        ),
    ];
  }

  /// A record's title in cards, the grid and the reorder dialog: the first
  /// column's computed label (`row_meta[id].display`) when the server sent
  /// one, else its value; the id without columns.
  String _title(Map<String, dynamic> row, List<Map<String, dynamic>> columns) {
    if (columns.isEmpty) return recordId(row);
    return _shownText(row, '${columns.first['name']}');
  }

  /// A column's text in a row: the server's (`row_meta[id].display`), else
  /// its value.
  String _shownText(Map<String, dynamic> row, String name) {
    final display = _rowMeta[recordId(row)]?['display'];
    if (display is Map && display[name] != null) return '${display[name]}';
    return displayValue(valueAt(row, name));
  }

  Widget _cell(
    BuildContext context,
    Map<String, dynamic> column,
    Map<String, dynamic> row,
  ) {
    final pick = _picker(column, row);
    final cell = adminCell(
      context,
      column,
      row,
      onToggle: (name, v) => _toggleCell(row, name, v),
      onNotice: _toast,
      currency: '${admin.schema['currency'] ?? ''}',
      admin: admin,
      meta: _rowMeta[recordId(row)],
    );
    return pick == null ? cell : _pickBox(context, row, pick, cell);
  }

  /// A cell to click while a value is chosen.
  Widget _pickBox(
    BuildContext context,
    Map<String, dynamic> row,
    VoidCallback pick,
    Widget cell,
  ) {
    final color = Theme.of(context).colorScheme.primary;
    return InkWell(
      key: Key('column-pick-${recordId(row)}'),
      onTap: pick,
      mouseCursor: SystemMouseCursors.precise,
      borderRadius: BorderRadius.circular(6),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
        decoration: BoxDecoration(
          color: color.withValues(alpha: 0.10),
          border: Border.all(color: color.withValues(alpha: 0.6)),
          borderRadius: BorderRadius.circular(6),
        ),
        child: IgnorePointer(child: cell),
      ),
    );
  }

  Widget _pagination(BuildContext context) {
    final theme = Theme.of(context);
    final pages = _total == 0 ? 1 : ((_total - 1) ~/ _perPage) + 1;
    final from = _total == 0 ? 0 : (_page - 1) * _perPage + 1;
    final to = (_page * _perPage) > _total ? _total : _page * _perPage;
    final raw = _resource['per_page_options'];
    final options = <int>{
      ...(raw is List
          ? raw.whereType<num>().map((n) => n.toInt())
          : const <int>[10, 25, 50, 100]),
      _perPage,
    }.toList()..sort();

    // count and controls share a line when both fit at their natural size;
    // otherwise the count goes above the controls, which shrink only when
    // they are wider than the screen on their own
    // on wide screens the help button is in the corner: "Next page" stops
    // before it
    final besideHelp =
        admin.helpChatUrl != null && !AdminSizes.of(context).isPhone;
    return Padding(
      padding: EdgeInsetsDirectional.fromSTEB(14, 6, besideHelp ? 72 : 14, 6),
      child: OverflowBar(
        alignment: MainAxisAlignment.spaceBetween,
        overflowAlignment: OverflowBarAlignment.end,
        children: [
          Text(
            tr('{from}–{to} of {total}', {
              'from': from,
              'to': to,
              'total': _total,
            }),
            key: const Key('list-count'),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          FittedBox(
            fit: BoxFit.scaleDown,
            alignment: AlignmentDirectional.centerEnd,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                DropdownButton<int>(
                  value: _perPage,
                  underline: const SizedBox.shrink(),
                  isDense: true,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurface,
                  ),
                  items: [
                    for (final o in options)
                      DropdownMenuItem(
                        value: o,
                        child: Text(tr('{n} / page', {'n': o})),
                      ),
                  ],
                  onChanged: (v) {
                    if (v == null) return;
                    setState(() {
                      _perPage = v;
                      _page = 1;
                    });
                    _load();
                  },
                ),
                IconButton(
                  key: const Key('list-prev'),
                  tooltip: tr('Previous page'),
                  icon: const Icon(Icons.chevron_left),
                  onPressed: _page > 1
                      ? () {
                          setState(() => _page--);
                          _load();
                        }
                      : null,
                ),
                Text('$_page / $pages', style: theme.textTheme.bodySmall),
                IconButton(
                  key: const Key('list-next'),
                  tooltip: tr('Next page'),
                  icon: const Icon(Icons.chevron_right),
                  onPressed: _page < pages
                      ? () {
                          setState(() => _page++);
                          _load();
                        }
                      : null,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _TableRow {
  _TableRow({this.row, this.label = '', this.kind = '', this.sums});
  final Map<String, dynamic>? row;
  final String label;
  final String kind;
  final Map<String, Map<String, double>>? sums;
  int pos = 0;
}

class _SaveViewDialog extends StatefulWidget {
  const _SaveViewDialog({required this.canShare});
  final bool canShare;

  @override
  State<_SaveViewDialog> createState() => _SaveViewDialogState();
}

class _SaveViewDialogState extends State<_SaveViewDialog> {
  final _name = TextEditingController();
  bool _shared = false;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  void _ok() {
    final n = _name.text.trim();
    if (n.isNotEmpty) Navigator.pop(context, (n, _shared));
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(tr('Save view')),
    content: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        TextField(
          key: const Key('view-name'),
          controller: _name,
          autofocus: true,
          maxLength: 80,
          decoration: InputDecoration(labelText: tr('Name')),
          onSubmitted: (_) => _ok(),
        ),
        if (widget.canShare)
          SwitchListTile(
            key: const Key('view-shared'),
            contentPadding: EdgeInsets.zero,
            title: Text(tr('Share with everyone')),
            value: _shared,
            onChanged: (v) => setState(() => _shared = v),
          ),
      ],
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.pop(context),
        child: Text(tr('Cancel')),
      ),
      FilledButton(
        key: const Key('view-save-ok'),
        onPressed: _ok,
        child: Text(tr('Save')),
      ),
    ],
  );
}

/// A list toolbar action: an icon button, or an icon with its own menu.
class _ToolAction {
  const _ToolAction({
    required this.id,
    required this.label,
    required this.icon,
    this.onPressed,
    this.menu,
    this.onSelected,
    this.enabled = true,
    this.inline,
  });

  /// Key suffix: the inline button is `list-<id>`, its ⋮ entry
  /// `list-more-<id>`.
  final String id;
  final String label;
  final Widget icon;
  final VoidCallback? onPressed;

  /// Items of the action's own menu (group by, columns, ...).
  final List<PopupMenuEntry<String>> Function()? menu;
  final ValueChanged<String>? onSelected;
  final bool enabled;

  /// A custom inline widget (e.g. the export button's progress).
  final Widget? inline;
}
