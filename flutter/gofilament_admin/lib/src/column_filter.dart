import 'package:flutter/material.dart';

import 'i18n.dart';
import 'list_tools.dart';
import 'responsive.dart';

// Filters in the column headings (Table.ColumnFilters), as in a spreadsheet:
// a button in a heading opens a window with the column's sorting and its
// filter. Phones show cards, which have no headings, so there the same
// window is a sheet opened from a list of the columns.

/// Reads the values of one filter with their counts. Null when the server
/// can't list them.
typedef FilterValuesLoader = Future<List<Map<String, dynamic>>?> Function(
    Map<String, dynamic> filter);

/// What a column's window was closed with.
class ColumnFilterResult {
  ColumnFilterResult({this.values, this.descending, this.pick});

  /// The new value of each filter by [filterKey] ('' for none); null when
  /// the filters stay as they are.
  final Map<String, String>? values;

  /// The direction to sort by the column in; null to leave the order alone.
  final bool? descending;

  /// The filter to take a value for from the column's cells: a text to search
  /// for, or a bound of a range, and which one.
  /// [values] is what the window held, to open it with again.
  final ({String key, bool to})? pick;
}

/// A cell's value as a range is written ("1500.5", "2026-01-31"), or null
/// when it can't be a bound.
String? rangeBound(dynamic value, {required bool dates}) {
  final s = '${value ?? ''}'.trim();
  if (dates) {
    final day = RegExp(r'^\d{4}-\d\d-\d\d').stringMatch(s);
    return day == '0001-01-01' ? null : day;
  }
  final n = num.tryParse(s);
  if (n == null || !n.isFinite) return null;
  return n == n.truncate() && n.abs() < 1e15 ? '${n.truncate()}' : '$n';
}

/// What to search a text column for to find a cell's value: its text, and of
/// a long one the beginning. Null for a value that isn't text.
String? searchText(dynamic value) {
  if (value is! String && value is! num) return null;
  final line = '$value'.trim().split('\n').first;
  final text = String.fromCharCodes(line.runes.take(100)).trim();
  return text.isEmpty ? null : text;
}

/// [value] of a range with one of its bounds changed. Rows without a value
/// have no bounds, so a bound takes that choice off.
String withRangeBound(String value, String bound, {required bool to}) {
  final p = [...value.split(','), '', ''];
  p[to ? 1 : 0] = bound;
  return [p[0], p[1], if (p[2] == 'filled') p[2]].join(',');
}

/// The key a filter's value is kept and sent under.
String filterKey(Map<String, dynamic> filter) =>
    '${filter['column'] ?? filter['name']}';

/// Opens the window of a column: below [anchor], or as a sheet without one.
Future<ColumnFilterResult?> showColumnFilter(
  BuildContext context, {
  required String label,
  required List<Map<String, dynamic>> filters,
  required Map<String, String> values,
  required FilterValuesLoader load,
  bool sortable = false,
  bool? sorted,
  String kind = '',
  bool canPick = false,
  BuildContext? anchor,
}) {
  Widget panel(bool sheet) => ColumnFilterPanel(
        label: label,
        filters: filters,
        values: values,
        load: load,
        sortable: sortable,
        sorted: sorted,
        kind: kind,
        canPick: canPick,
        sheet: sheet,
      );
  if (anchor == null) {
    return showModalBottomSheet<ColumnFilterResult>(
      context: context,
      useRootNavigator: true,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => Padding(
        padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(ctx).bottom),
        child: panel(true),
      ),
    );
  }
  final navigator = Navigator.of(context);
  final box = anchor.findRenderObject()! as RenderBox;
  final overlay = navigator.overlay!.context.findRenderObject()! as RenderBox;
  final rect = box.localToGlobal(Offset.zero, ancestor: overlay) & box.size;
  return navigator.push(
    _ColumnFilterRoute(
      anchor: rect,
      barrierLabel: MaterialLocalizations.of(context).modalBarrierDismissLabel,
      themes: InheritedTheme.capture(from: context, to: navigator.context),
      child: panel(false),
    ),
  );
}

class _ColumnFilterRoute extends PopupRoute<ColumnFilterResult> {
  _ColumnFilterRoute({
    required this.anchor,
    required this.barrierLabel,
    required this.themes,
    required this.child,
  });

  final Rect anchor;
  final CapturedThemes themes;
  final Widget child;

  @override
  final String barrierLabel;
  @override
  Color? get barrierColor => null;
  @override
  bool get barrierDismissible => true;
  @override
  Duration get transitionDuration => const Duration(milliseconds: 120);

  @override
  Widget buildPage(
    BuildContext context,
    Animation<double> animation,
    Animation<double> secondaryAnimation,
  ) {
    final keyboard = MediaQuery.viewInsetsOf(context).bottom;
    return themes.wrap(
      CustomSingleChildLayout(
        delegate: _BelowAnchor(anchor, keyboard),
        child: Material(
          elevation: 8,
          clipBehavior: Clip.antiAlias,
          borderRadius: BorderRadius.circular(12),
          color: Theme.of(context).colorScheme.surface,
          child: SizedBox(width: 300, child: child),
        ),
      ),
    );
  }

  @override
  Widget buildTransitions(
    BuildContext context,
    Animation<double> animation,
    Animation<double> secondaryAnimation,
    Widget child,
  ) =>
      FadeTransition(opacity: animation, child: child);
}

/// Places the window under its button and keeps it inside the screen.
class _BelowAnchor extends SingleChildLayoutDelegate {
  _BelowAnchor(this.anchor, this.keyboard);
  final Rect anchor;
  final double keyboard;
  static const _edge = 8.0;

  @override
  BoxConstraints getConstraintsForChild(BoxConstraints constraints) =>
      BoxConstraints(
        maxWidth: constraints.maxWidth - 2 * _edge,
        maxHeight: (constraints.maxHeight - keyboard - 2 * _edge).clamp(
          120.0,
          480.0,
        ),
      );

  @override
  Offset getPositionForChild(Size size, Size child) {
    double fit(double at, double max) => at > max ? max : at;
    double min(double at) => at < _edge ? _edge : at;
    return Offset(
      min(fit(anchor.left - 12, size.width - child.width - _edge)),
      min(
        fit(anchor.bottom + 4, size.height - keyboard - child.height - _edge),
      ),
    );
  }

  @override
  bool shouldRelayout(_BelowAnchor old) =>
      old.anchor != anchor || old.keyboard != keyboard;
}

/// The inside of a column's window: how to sort it, its filters, and Clear
/// and Apply.
class ColumnFilterPanel extends StatefulWidget {
  const ColumnFilterPanel({
    super.key,
    required this.label,
    required this.filters,
    required this.values,
    required this.load,
    this.sortable = false,
    this.sorted,
    this.kind = '',
    this.canPick = false,
    this.sheet = false,
  });

  final String label;
  final List<Map<String, dynamic>> filters;
  final Map<String, String> values;
  final FilterValuesLoader load;
  final bool sortable;

  /// Whether the list is sorted by this column, and if so descending.
  final bool? sorted;

  /// 'number', 'date' or '' for text: how the two orders are named.
  final String kind;

  /// Whether the list shows cells to take a value from.
  final bool canPick;
  final bool sheet;

  @override
  State<ColumnFilterPanel> createState() => _ColumnFilterPanelState();
}

class _ColumnFilterPanelState extends State<ColumnFilterPanel> {
  late final Map<String, String> _values = {
    for (final f in widget.filters)
      filterKey(f): widget.values[filterKey(f)] ?? '',
  };

  bool get _filtered =>
      widget.filters.any((f) => (widget.values[filterKey(f)] ?? '') != '');

  void _apply() =>
      Navigator.pop(context, ColumnFilterResult(values: {..._values}));

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final (up, down) = switch (widget.kind) {
      'number' => (tr('Smallest first'), tr('Largest first')),
      'date' => (tr('Oldest first'), tr('Newest first')),
      _ => (tr('A to Z'), tr('Z to A')),
    };
    Widget sort(bool descending, String text) => ListTile(
          key: Key('column-sort-${descending ? 'desc' : 'asc'}'),
          dense: true,
          visualDensity: VisualDensity.compact,
          leading: Icon(
            descending ? Icons.arrow_downward : Icons.arrow_upward,
            size: 18,
          ),
          minLeadingWidth: 20,
          title: Text(text),
          selected: widget.sorted == descending,
          onTap: () => Navigator.pop(
              context, ColumnFilterResult(descending: descending)),
        );
    return SafeArea(
      top: false,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: EdgeInsets.fromLTRB(16, widget.sheet ? 0 : 12, 16, 4),
            child: Text(
              widget.label,
              style: theme.textTheme.titleSmall?.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
          if (widget.sortable) ...[
            sort(false, up),
            sort(true, down),
            if (widget.filters.isNotEmpty) const Divider(height: 9),
          ],
          for (final f in widget.filters) ...[
            if (widget.filters.length > 1)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                child: Text(
                  '${f['label'] ?? ''}',
                  style: theme.textTheme.labelMedium,
                ),
              ),
            Flexible(child: _body(f)),
          ],
          if (widget.filters.isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  if (_filtered)
                    TextButton(
                      key: const Key('column-filter-clear'),
                      onPressed: () => Navigator.pop(
                        context,
                        ColumnFilterResult(
                          values: {for (final k in _values.keys) k: ''},
                        ),
                      ),
                      child: Text(tr('Clear')),
                    ),
                  const SizedBox(width: 8),
                  FilledButton(
                    key: const Key('column-filter-apply'),
                    onPressed: _apply,
                    child: Text(tr('Apply')),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }

  Widget _body(Map<String, dynamic> f) {
    final key = filterKey(f);
    void set(String v) => _values[key] = v;
    switch (f['type']) {
      case 'date_range':
      case 'number_range':
        return SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
          child: _RangeFields(
            dates: f['type'] == 'date_range',
            asksForValue: f['has_value'] == true,
            onPick: !widget.canPick
                ? null
                : (to) => Navigator.pop(
                      context,
                      ColumnFilterResult(
                        values: {..._values},
                        pick: (key: key, to: to),
                      ),
                    ),
            value: _values[key]!,
            onChanged: set,
            onSubmitted: _apply,
          ),
        );
      case 'text':
        return Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
          child: TextFormField(
            key: Key('column-text-$key'),
            initialValue: _values[key],
            autofocus: !widget.sheet,
            decoration: InputDecoration(
              isDense: true,
              hintText: tr('Contains…'),
              prefixIcon: const Icon(Icons.search, size: 18),
              suffixIcon: !widget.canPick
                  ? null
                  : IconButton(
                      key: Key('column-text-$key-pick'),
                      tooltip: tr('Click a value of the column'),
                      icon: const Icon(Icons.my_location, size: 18),
                      onPressed: () => Navigator.pop(
                        context,
                        ColumnFilterResult(
                          values: {..._values},
                          pick: (key: key, to: false),
                        ),
                      ),
                    ),
            ),
            onChanged: (v) => set(v.trim()),
            onFieldSubmitted: (_) => _apply(),
          ),
        );
    }
    return _ValueList(
      filter: f,
      value: _values[key]!,
      load: widget.load,
      onChanged: set,
    );
  }
}

/// The values of a column to tick, with how many records have each and a box
/// to search them.
class _ValueList extends StatefulWidget {
  const _ValueList({
    required this.filter,
    required this.value,
    required this.load,
    required this.onChanged,
  });

  final Map<String, dynamic> filter;
  final String value;
  final FilterValuesLoader load;
  final ValueChanged<String> onChanged;

  @override
  State<_ValueList> createState() => _ValueListState();
}

class _ValueListState extends State<_ValueList> {
  late final Set<String> _chosen =
      widget.value.split(',').where((v) => v.isNotEmpty).toSet();
  List<Map<String, dynamic>>? _options;
  String _search = '';

  /// Selects and yes/no filters take one value.
  bool get _one =>
      widget.filter['type'] != 'refined' || widget.filter['multiple'] == false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    List<Map<String, dynamic>>? found;
    try {
      found = await widget.load(widget.filter);
    } catch (_) {
      // without counts, the values the filter lists are still there to pick
    }
    if (!mounted) return;
    setState(
      () => _options = found ?? refinedOptions(widget.filter['options']),
    );
  }

  void _set(String value, bool on) {
    setState(() {
      if (_one) _chosen.clear();
      on && value.isNotEmpty ? _chosen.add(value) : _chosen.remove(value);
    });
    widget.onChanged((_chosen.toList()..sort()).join(','));
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final options = _options;
    if (options == null) {
      return const Padding(
        padding: EdgeInsets.all(20),
        child: Center(
          child: SizedBox(
            width: 20,
            height: 20,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      );
    }
    if (options.isEmpty) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
        child: Text(tr('No values')),
      );
    }
    final q = _search.toLowerCase();
    final shown = [
      if (_one) {'value': '', 'label': tr('All')},
      for (final o in options)
        if (q.isEmpty ||
            '${o['label'] ?? o['value']}'.toLowerCase().contains(q))
          o,
    ];
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (options.length > 8)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
            child: TextField(
              key: const Key('column-values-search'),
              decoration: InputDecoration(
                isDense: true,
                hintText: tr('Search these'),
                prefixIcon: const Icon(Icons.search, size: 18),
              ),
              onChanged: (v) => setState(() => _search = v.trim()),
            ),
          ),
        Flexible(
          child: ListView.builder(
            shrinkWrap: true,
            itemCount: shown.length,
            itemBuilder: (_, i) {
              final o = shown[i];
              final value = '${o['value']}';
              final on =
                  value.isEmpty ? _chosen.isEmpty : _chosen.contains(value);
              final count = o['count'];
              return ListTile(
                key: Key('column-value-$value'),
                dense: true,
                visualDensity: VisualDensity.compact,
                minLeadingWidth: 20,
                leading: Semantics(
                  checked: on,
                  inMutuallyExclusiveGroup: _one,
                  child: Icon(
                    _one
                        ? (on
                            ? Icons.radio_button_checked
                            : Icons.radio_button_unchecked)
                        : (on
                            ? Icons.check_box
                            : Icons.check_box_outline_blank),
                    size: 20,
                    color: on
                        ? theme.colorScheme.primary
                        : theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                title: Text('${o['label'] ?? value}'),
                trailing: count == null
                    ? null
                    : Text(
                        _thousands(count),
                        key: Key('column-count-$value'),
                        style: theme.textTheme.bodySmall,
                      ),
                onTap: () => _set(value, !on || _one),
              );
            },
          ),
        ),
      ],
    );
  }
}

/// 12345 as 12,345.
String _thousands(Object n) =>
    '$n'.replaceAllMapped(RegExp(r'\B(?=(\d{3})+$)'), (_) => ',');

/// From and to, with quick ranges for dates.
class _RangeFields extends StatefulWidget {
  const _RangeFields({
    required this.dates,
    required this.asksForValue,
    required this.onPick,
    required this.value,
    required this.onChanged,
    required this.onSubmitted,
  });
  final bool dates;
  final bool asksForValue;
  final ValueChanged<bool>? onPick;
  final String value;
  final ValueChanged<String> onChanged;
  final VoidCallback onSubmitted;

  @override
  State<_RangeFields> createState() => _RangeFieldsState();
}

class _RangeFieldsState extends State<_RangeFields> {
  late final TextEditingController _from, _to;

  /// '' for all, 'filled' for rows with a value, 'empty' for those without.
  late String _is;

  @override
  void initState() {
    super.initState();
    final p = widget.value.split(',');
    _is = p.length > 2 ? p[2] : '';
    _from = TextEditingController(text: p.first)..addListener(_changed);
    _to = TextEditingController(text: p.length > 1 ? p[1] : '')
      ..addListener(_changed);
  }

  @override
  void dispose() {
    _from.dispose();
    _to.dispose();
    super.dispose();
  }

  void _changed() {
    final a = _from.text.trim(), b = _to.text.trim();
    if (_is == 'empty' && (a.isNotEmpty || b.isNotEmpty)) {
      setState(() => _is = '');
    }
    widget.onChanged(
      a.isEmpty && b.isEmpty && _is.isEmpty
          ? ''
          : [a, b, if (_is.isNotEmpty) _is].join(','),
    );
  }

  void _ask(String state) {
    if (state == 'empty') {
      _from.clear();
      _to.clear();
    }
    setState(() => _is = state);
    _changed();
  }

  Widget _choice(String state, String label) {
    final on = _is == state;
    final scheme = Theme.of(context).colorScheme;
    return ListTile(
      key: Key('column-is-${state.isEmpty ? 'all' : state}'),
      dense: true,
      visualDensity: VisualDensity.compact,
      contentPadding: EdgeInsets.zero,
      minLeadingWidth: 20,
      leading: Semantics(
        checked: on,
        inMutuallyExclusiveGroup: true,
        child: Icon(
          on ? Icons.radio_button_checked : Icons.radio_button_unchecked,
          size: 20,
          color: on ? scheme.primary : scheme.onSurfaceVariant,
        ),
      ),
      title: Text(label),
      onTap: () => _ask(state),
    );
  }

  static String _day(DateTime d) =>
      '${d.year.toString().padLeft(4, '0')}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';

  Widget _field(String key, String label, TextEditingController c) => TextField(
        key: Key(key),
        controller: c,
        readOnly: widget.dates,
        keyboardType: widget.dates
            ? null
            : const TextInputType.numberWithOptions(
                decimal: true, signed: true),
        decoration: InputDecoration(
          isDense: true,
          labelText: label,
          suffixIconConstraints:
              const BoxConstraints(minWidth: 32, minHeight: 32),
          suffixIcon: widget.onPick != null
              ? IconButton(
                  key: Key('$key-pick'),
                  tooltip: tr('Click a value of the column'),
                  visualDensity: VisualDensity.compact,
                  constraints:
                      const BoxConstraints.tightFor(width: 32, height: 32),
                  padding: EdgeInsets.zero,
                  icon: const Icon(Icons.my_location, size: 18),
                  onPressed: () => widget.onPick!(c == _to),
                )
              : widget.dates
                  ? const Icon(Icons.calendar_today_outlined, size: 18)
                  : null,
        ),
        onSubmitted: (_) => widget.onSubmitted(),
        onTap: !widget.dates
            ? null
            : () async {
                final picked = await showDatePicker(
                  context: context,
                  initialDate: DateTime.tryParse(c.text) ?? DateTime.now(),
                  firstDate: DateTime(1900),
                  lastDate: DateTime(2200),
                );
                if (picked != null) c.text = _day(picked);
              },
      );

  @override
  Widget build(BuildContext context) {
    final now = DateTime.now();
    DateTime day(int back) => DateTime(now.year, now.month, now.day - back);
    final quarter = (now.month - 1) ~/ 3 * 3 + 1;
    final quick = <String, (DateTime, DateTime)>{
      'Today': (day(0), day(0)),
      'Last 7 days': (day(6), day(0)),
      'Last 30 days': (day(29), day(0)),
      'This month': (
        DateTime(now.year, now.month),
        DateTime(now.year, now.month + 1, 0),
      ),
      'Last month': (
        DateTime(now.year, now.month - 1),
        DateTime(now.year, now.month, 0),
      ),
      'This quarter': (
        DateTime(now.year, quarter),
        DateTime(now.year, quarter + 3, 0),
      ),
      'This year': (DateTime(now.year), DateTime(now.year, 12, 31)),
    };
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (widget.asksForValue) ...[
          _choice('', tr('All')),
          _choice('filled', tr('Has a value')),
          _choice('empty', widget.dates ? tr('Empty') : tr('Empty or 0')),
          const SizedBox(height: 8),
        ],
        Row(
          children: [
            Expanded(child: _field('column-from', tr('From'), _from)),
            const SizedBox(width: 10),
            Expanded(child: _field('column-to', tr('To'), _to)),
          ],
        ),
        if (widget.dates) ...[
          const SizedBox(height: 10),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              for (final e in quick.entries)
                ActionChip(
                  key: Key('column-range-${e.key}'),
                  visualDensity: VisualDensity.compact,
                  label: Text(tr(e.key), style: const TextStyle(fontSize: 12)),
                  onPressed: () {
                    _from.text = _day(e.value.$1);
                    _to.text = _day(e.value.$2);
                  },
                ),
            ],
          ),
        ],
      ],
    );
  }
}

/// The columns that can be filtered, for lists without headings. Returns the
/// name of the one that was tapped.
Future<String?> showFilterColumns(
  BuildContext context, {
  required List<({String name, String label, String? now})> columns,
}) =>
    showAdaptiveSheet<String>(
      context,
      builder: (context) => AdaptiveDialog(
        title: Text(tr('Sort and filter')),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (final c in columns)
              ListTile(
                key: Key('filter-column-${c.name}'),
                contentPadding: EdgeInsets.zero,
                dense: true,
                title: Text(c.label),
                subtitle: c.now == null
                    ? null
                    : Text(
                        c.now!,
                        style: TextStyle(
                          color: Theme.of(context).colorScheme.primary,
                        ),
                      ),
                trailing: const Icon(Icons.chevron_right, size: 20),
                onTap: () => Navigator.pop(context, c.name),
              ),
          ],
        ),
      ),
    );
