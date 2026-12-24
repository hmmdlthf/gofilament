import 'dart:async';

import 'package:flutter/material.dart';

import 'api.dart';
import 'controller.dart';
import 'format.dart';
import 'i18n.dart';

/// The screen of a Go `sorter.Page`: rules that sort a long list, written by
/// an AI or by hand, a preview of every group and label they make, the run,
/// and its undo.
///
/// ```dart
/// AdminPage(
///   id: 'sort-products', // the ID in Go
///   label: 'Sort products',
///   serverControlled: true,
///   builder: (_, admin) => SorterPage(admin: admin, id: 'sort-products'),
/// )
/// ```
class SorterPage extends StatefulWidget {
  const SorterPage({
    super.key,
    required this.admin,
    required this.id,
    this.pollEvery = const Duration(seconds: 3),
  });

  final AdminController admin;
  final String id;

  /// How often the screen asks whether the AI is done.
  final Duration pollEvery;

  @override
  State<SorterPage> createState() => _SorterPageState();
}

Map<String, dynamic> _map(Object? v) =>
    v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
List<Map<String, dynamic>> _maps(Object? v) =>
    v is List ? [for (final x in v) _map(x)] : [];
String _join(Object? v) => v is List ? v.join(', ') : '';
List<String> _split(String s) => [
  for (final w in s.split(','))
    if (w.trim().isNotEmpty) w.trim(),
];

class _ValueRow {
  _ValueRow([Map<String, dynamic> v = const {}])
    : value = TextEditingController(text: '${v['value'] ?? ''}'),
      words = TextEditingController(text: _join(v['words']));
  final TextEditingController value, words;

  void dispose() {
    value.dispose();
    words.dispose();
  }
}

class _OptionRow {
  _OptionRow([Map<String, dynamic> o = const {}])
    : name = TextEditingController(text: '${o['name'] ?? ''}'),
      units = TextEditingController(text: _join(o['units'])),
      min = TextEditingController(text: _number(_map(o['numbers'])['min'])),
      max = TextEditingController(text: _number(_map(o['numbers'])['max'])),
      atEnd = o['at_end'] == true,
      values = [for (final v in _maps(o['values'])) _ValueRow(v)];
  final TextEditingController name, units, min, max;
  final List<_ValueRow> values;
  bool atEnd;

  static String _number(Object? v) =>
      v is num ? (v == v.roundToDouble() ? '${v.toInt()}' : '$v') : '';

  Map<String, dynamic> toJson() {
    final lo = double.tryParse(min.text.trim());
    final hi = double.tryParse(max.text.trim());
    return {
      'name': name.text.trim(),
      'values': [
        for (final v in values)
          if (v.value.text.trim().isNotEmpty || v.words.text.trim().isNotEmpty)
            {'value': v.value.text.trim(), 'words': _split(v.words.text)},
      ],
      'units': _split(units.text),
      if (lo != null || hi != null)
        'numbers': {'min': lo ?? hi, 'max': hi ?? lo},
      'at_end': atEnd,
    };
  }

  void dispose() {
    for (final c in [name, units, min, max]) {
      c.dispose();
    }
    for (final v in values) {
      v.dispose();
    }
  }
}

class _LabelRow {
  _LabelRow(List<String> fields, [Map<String, dynamic> l = const {}])
    : words = TextEditingController(text: _join(l['words'])),
      not = TextEditingController(text: _join(l['not'])),
      set = {
        for (final f in fields)
          f: TextEditingController(text: '${_map(l['set'])[f] ?? ''}'),
      };
  final TextEditingController words, not;
  final Map<String, TextEditingController> set;

  bool get isEmpty =>
      words.text.trim().isEmpty &&
      set.values.every((c) => c.text.trim().isEmpty);

  Map<String, dynamic> toJson() => {
    'words': _split(words.text),
    'not': _split(not.text),
    'set': {
      for (final e in set.entries)
        if (e.value.text.trim().isNotEmpty) e.key: e.value.text.trim(),
    },
  };

  void dispose() {
    for (final c in [words, not, ...set.values]) {
      c.dispose();
    }
  }
}

class _SorterPageState extends State<SorterPage> {
  static const _step = 50;

  Map<String, dynamic>? _state;
  Map<String, dynamic>? _preview;
  String? _error;
  List<String> _problems = const [];
  String? _done;
  bool _busy = false;
  bool _running = false;
  Timer? _poll;

  final _hint = TextEditingController();
  final _remove = TextEditingController();
  final _search = TextEditingController();
  final List<_OptionRow> _options = [];
  final List<_LabelRow> _labels = [];

  /// Decided name by name (by the AI, or with "Leave alone").
  List<Map<String, dynamic>> _exceptions = [];
  String _summary = '';
  bool _replace = false;

  final Set<int> _skip = {};
  int _shown = _step;

  AdminApi get _api => widget.admin.api;
  String get _path => '/sorters/${widget.id}';
  List<Map<String, dynamic>> get _fields => _maps(_state?['fields']);
  List<String> get _fieldNames => [for (final f in _fields) '${f['name']}'];
  String get _items => '${_state?['items'] ?? ''}';
  bool get _canRun => _state?['can_run'] == true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _poll?.cancel();
    for (final c in [_hint, _remove, _search]) {
      c.dispose();
    }
    _clearRules();
    super.dispose();
  }

  void _clearRules() {
    for (final o in _options) {
      o.dispose();
    }
    for (final l in _labels) {
      l.dispose();
    }
    _options.clear();
    _labels.clear();
  }

  void _useRules(Map<String, dynamic> from) {
    final r = _map(from['rules']);
    _clearRules();
    _options.addAll([for (final o in _maps(r['options'])) _OptionRow(o)]);
    _labels.addAll([
      for (final l in _maps(r['labels'])) _LabelRow(_fieldNames, l),
    ]);
    _remove.text = _join(r['remove']);
    _exceptions = _maps(r['exceptions']);
    _summary = '${from['summary'] ?? ''}';
    _replace = from['replace'] == true;
  }

  Map<String, dynamic> _payload() => {
    'rules': {
      'options': [for (final o in _options) o.toJson()],
      'remove': _split(_remove.text),
      'labels': [
        for (final l in _labels)
          if (!l.isEmpty) l.toJson(),
      ],
      'exceptions': _exceptions,
    },
    'summary': _summary,
    'replace': _replace,
  };

  void _usePreview(Object? pv) {
    _preview = pv is Map ? _map(pv) : null;
    _skip.clear();
    _shown = _step;
  }

  /// Runs one request; its errors go on the screen.
  Future<void> _do(Future<void> Function() work) async {
    setState(() {
      _busy = true;
      _error = null;
      _problems = const [];
      _done = null;
    });
    try {
      await work();
    } on ApiException catch (e) {
      _error = e.message;
      final p = e.body?['problems'];
      if (p is List) _problems = [for (final x in p) '$x'];
      if (e.body?['preview'] != null) _usePreview(e.body!['preview']);
      if (e.body?['locked'] != null) {
        _state = {...?_state, 'locked': e.body!['locked']};
      }
    } catch (_) {
      _error = tr('Could not reach the server.');
    }
    if (mounted) setState(() => _busy = false);
  }

  void _useState(Map<String, dynamic> s) {
    _state = s;
    if (s['rules'] != null) _useRules(s);
    _running = s['running'] == true;
    if (_running) _watch();
  }

  Future<void> _load() => _do(() async {
    final s = _map(await _api.get(_path));
    if (mounted) _useState(s);
  });

  Future<void> _look() => _do(() async {
    final res = _map(await _api.send('POST', '$_path/preview', _payload()));
    if (mounted) _usePreview(res['preview']);
  });

  Future<void> _propose() => _do(() async {
    await _api.send('POST', '$_path/propose', {'hint': _hint.text.trim()});
    if (!mounted) return;
    _running = true;
    _watch();
  });

  void _watch() {
    _poll?.cancel();
    _poll = Timer(widget.pollEvery, _ask);
  }

  Future<void> _ask() async {
    try {
      final res = _map(await _api.get('$_path/propose'));
      if (!mounted) return;
      if (res['running'] == true) return _watch();
      setState(() {
        _running = false;
        if (res['rules'] != null) {
          _useRules(res);
          _usePreview(res['preview']);
        } else {
          _error =
              '${res['error'] ?? tr('The AI stopped before it was done. Try again.')}';
        }
      });
      await _refreshAI();
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        _running = false;
        _error = e.message;
      });
    } catch (_) {
      if (mounted) _watch(); // offline for a moment; the AI goes on
    }
  }

  /// Reads again what the page says about the AI, such as the credits left;
  /// the rules on the screen stay as they are.
  Future<void> _refreshAI() async {
    try {
      final s = _map(await _api.get(_path));
      if (mounted) setState(() => _state = {...?_state, 'ai': s['ai']});
    } catch (_) {} // the old line stays until the page is opened again
  }

  Future<bool> _sure(String title, String text, String yes) async =>
      await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text(title),
          content: Text(text),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx, false),
              child: Text(tr('Cancel')),
            ),
            FilledButton(
              key: const Key('sorter-sure'),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(yes),
            ),
          ],
        ),
      ) ==
      true;

  /// What a run would do now, without the unticked groups.
  ({int groups, int grouped, int labelled}) get _plan {
    final groups = _maps(_preview?['groups']);
    var n = 0, members = 0;
    for (final (i, g) in groups.indexed) {
      if (_skip.contains(i)) continue;
      n++;
      members += (g['members'] as List? ?? const []).length;
    }
    final labelled = (_map(_preview?['counts'])['labelled'] as num?) ?? 0;
    return (groups: n, grouped: members, labelled: labelled.toInt());
  }

  Future<void> _run() async {
    final p = _plan;
    if (!await _sure(
      tr('Run these rules?'),
      tr(
        '{grouped} {items} go into {groups} groups and {labelled} get new labels. You can undo it afterwards.',
        {
          'grouped': p.grouped,
          'items': _items,
          'groups': p.groups,
          'labelled': p.labelled,
        },
      ),
      tr('Run'),
    )) {
      return;
    }
    await _do(() async {
      final s = _map(
        await _api.send('POST', '$_path/run', {
          ..._payload(),
          'mark': _preview?['mark'],
          'skip': _skip.toList()..sort(),
        }),
      );
      if (!mounted) return;
      _useState(s);
      _usePreview(null);
      _done = tr(
        'Done: {grouped} {items} are in {groups} groups and {labelled} have new labels.',
        {
          'grouped': p.grouped,
          'items': _items,
          'groups': p.groups,
          'labelled': p.labelled,
        },
      );
    });
  }

  Future<void> _undo(Map<String, dynamic> run) async {
    if (!await _sure(
      tr('Undo this run?'),
      tr(
        'Its groups are taken apart and its labels go back to what they were.',
      ),
      tr('Undo'),
    )) {
      return;
    }
    await _do(() async {
      final s = _map(
        await _api.send('POST', '$_path/undo', {'id': '${run['id']}'}),
      );
      if (!mounted) return;
      _useState(s);
      _usePreview(null);
      final note = '${s['note'] ?? ''}';
      _done = note.isEmpty ? tr('The run was undone.') : note;
    });
  }

  /// Changes the rules: the preview no longer fits them.
  void _change([VoidCallback? fn]) => setState(() {
    fn?.call();
    _preview = null;
    _done = null;
  });

  // --- the screen ---------------------------------------------------------

  @override
  Widget build(BuildContext context) {
    final s = _state;
    if (s == null) {
      return Center(
        child: _error == null
            ? const CircularProgressIndicator()
            : Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(_error!),
                  const SizedBox(height: 12),
                  FilledButton(onPressed: _load, child: Text(tr('Retry'))),
                ],
              ),
      );
    }
    final locked = _map(s['locked']);
    final canEdit = _canRun && !_running && !_busy;
    return SingleChildScrollView(
      padding: const EdgeInsets.all(16),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 960),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if ('${s['intro'] ?? ''}'.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(bottom: 16),
                  child: Text('${s['intro']}'),
                ),
              if (locked.isNotEmpty)
                _notice(locked, key: const Key('sorter-locked'))
              else ...[
                if (s['ai'] != null && _canRun) _aiCard(_map(s['ai'])),
                AbsorbPointer(
                  absorbing: !canEdit,
                  child: Opacity(
                    opacity: _running ? 0.5 : 1,
                    child: _rulesCard(),
                  ),
                ),
                _messages(),
                if (_canRun)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 8),
                    child: Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: _preview == null
                          ? FilledButton.icon(
                              key: const Key('sorter-preview'),
                              onPressed: canEdit ? _look : null,
                              icon: const Icon(Icons.visibility_outlined),
                              label: Text(tr('Show what would change')),
                            )
                          : null,
                    ),
                  ),
                if (_preview != null) _previewCard(_preview!, canEdit),
                if (_maps(s['runs']).isNotEmpty) _runsCard(_maps(s['runs'])),
              ],
              if (locked.isNotEmpty && _error != null) _messages(),
            ],
          ),
        ),
      ),
    );
  }

  Widget _card(String title, List<Widget> children, {Key? key}) => Card(
    key: key,
    margin: const EdgeInsets.only(bottom: 16),
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(title, style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 8),
          ...children,
        ],
      ),
    ),
  );

  Widget _notice(Map<String, dynamic> n, {Key? key}) => Card(
    key: key,
    margin: const EdgeInsets.only(bottom: 16),
    child: ListTile(
      leading: const Icon(Icons.info_outline),
      title: Text('${n['text'] ?? ''}'),
      trailing: '${n['action'] ?? ''}'.isEmpty
          ? null
          : FilledButton.tonal(
              key: const Key('sorter-notice-action'),
              onPressed: () => widget.admin.open('${n['open']}'),
              child: Text('${n['action']}'),
            ),
    ),
  );

  Widget _messages() {
    final scheme = Theme.of(context).colorScheme;
    Widget box(Key key, Color color, Color on, List<Widget> children) =>
        Container(
          key: key,
          width: double.infinity,
          margin: const EdgeInsets.only(bottom: 16),
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: color,
            borderRadius: BorderRadius.circular(8),
          ),
          child: DefaultTextStyle.merge(
            style: TextStyle(color: on),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: children,
            ),
          ),
        );
    return Column(
      children: [
        if (_error != null)
          box(
            const Key('sorter-error'),
            scheme.errorContainer,
            scheme.onErrorContainer,
            [
              Text(
                _error!,
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
              for (final p in _problems) Text(p),
            ],
          ),
        if (_done != null)
          box(
            const Key('sorter-done'),
            scheme.secondaryContainer,
            scheme.onSecondaryContainer,
            [Text(_done!)],
          ),
      ],
    );
  }

  Widget _aiCard(Map<String, dynamic> ai) {
    final available = ai['available'] == true;
    final notice = _map(ai['notice']);
    return _card(tr('Let AI write the rules'), key: const Key('sorter-ai'), [
      Text(
        tr(
          'It reads the words in the names and a few hundred names, not the whole list. Nothing changes until you run the rules.',
        ),
      ),
      if (notice.isNotEmpty) ...[
        const SizedBox(height: 8),
        Wrap(
          spacing: 12,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(
              '${notice['text'] ?? ''}',
              style: Theme.of(context).textTheme.bodySmall,
            ),
            if ('${notice['action'] ?? ''}'.isNotEmpty)
              TextButton(
                onPressed: () => widget.admin.open('${notice['open']}'),
                child: Text('${notice['action']}'),
              ),
          ],
        ),
      ],
      const SizedBox(height: 12),
      TextField(
        key: const Key('sorter-hint'),
        controller: _hint,
        enabled: available && !_running,
        minLines: 1,
        maxLines: 4,
        maxLength: 1000,
        decoration: InputDecoration(
          labelText: tr('Anything it should know (optional)'),
          hintText: tr('The number at the end is the shoe size'),
          border: const OutlineInputBorder(),
        ),
      ),
      const SizedBox(height: 8),
      if (_running)
        Row(
          key: const Key('sorter-running'),
          children: [
            const SizedBox(
              width: 20,
              height: 20,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                tr(
                  'The AI is working on it. This can take a few minutes; you can leave this screen and come back.',
                ),
              ),
            ),
          ],
        )
      else
        FilledButton.icon(
          key: const Key('sorter-propose'),
          onPressed: available && !_busy ? _propose : null,
          icon: const Icon(Icons.auto_awesome),
          label: Text(tr('Write the rules')),
        ),
    ]);
  }

  Widget _text(
    TextEditingController c,
    String label, {
    String? hint,
    Key? key,
    double width = 220,
    bool number = false,
  }) => SizedBox(
    width: width,
    child: TextField(
      key: key,
      controller: c,
      readOnly: !_canRun,
      keyboardType: number
          ? const TextInputType.numberWithOptions(decimal: true)
          : null,
      onChanged: (_) {
        if (_preview != null || _done != null) _change();
      },
      decoration: InputDecoration(
        isDense: true,
        labelText: label,
        hintText: hint,
        border: const OutlineInputBorder(),
      ),
    ),
  );

  Widget _drop(VoidCallback fn, {Key? key}) => IconButton(
    key: key,
    tooltip: tr('Remove'),
    onPressed: _canRun ? () => _change(fn) : null,
    icon: const Icon(Icons.close, size: 18),
  );

  Widget _rulesCard() {
    final n = _options.length + _labels.length;
    return Card(
      margin: const EdgeInsets.only(bottom: 16),
      clipBehavior: Clip.antiAlias,
      child: ExpansionTile(
        key: const Key('sorter-rules'),
        title: Text(tr('Rules')),
        subtitle: Text(
          _summary.isNotEmpty
              ? _summary
              : n == 0
              ? tr('None yet. Write them here, or let AI do it.')
              : tr('{n} rules', {'n': n}),
        ),
        childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
        expandedCrossAxisAlignment: CrossAxisAlignment.start,
        maintainState: true,
        children: [
          _heading(
            tr('Options'),
            tr(
              'What otherwise equal {items} differ in, such as size or colour.',
              {'items': _items},
            ),
          ),
          for (final o in [..._options]) _optionEditor(o),
          if (_canRun &&
              _options.length < ((_state?['max_options'] as num?) ?? 3))
            TextButton.icon(
              key: const Key('sorter-add-option'),
              onPressed: () => _change(
                () => _options.add(_OptionRow()..values.add(_ValueRow())),
              ),
              icon: const Icon(Icons.add),
              label: Text(tr('Add an option')),
            ),
          if (_fields.isNotEmpty) ...[
            _heading(
              tr('Labels'),
              tr(
                'Words in a name that say where it belongs. The first match counts.',
              ),
            ),
            for (final l in [..._labels])
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    _text(
                      l.words,
                      tr('Has one of these words'),
                      key: Key('sorter-label-${_labels.indexOf(l)}'),
                    ),
                    _text(l.not, tr('But none of these'), width: 160),
                    for (final f in _fields)
                      _text(
                        l.set['${f['name']}']!,
                        '${f['label']}',
                        width: 160,
                      ),
                    _drop(() {
                      _labels.remove(l);
                      _later(l.dispose);
                    }),
                  ],
                ),
              ),
            if (_canRun)
              TextButton.icon(
                key: const Key('sorter-add-label'),
                onPressed: () =>
                    _change(() => _labels.add(_LabelRow(_fieldNames))),
                icon: const Icon(Icons.add),
                label: Text(tr('Add a label')),
              ),
          ],
          _heading(
            tr('Words to leave out'),
            tr('Words that belong in no name, separated by commas.'),
          ),
          _text(
            _remove,
            tr('Words'),
            key: const Key('sorter-remove'),
            width: 460,
          ),
          if (_exceptions.isNotEmpty) ...[
            _heading(tr('Exceptions'), tr('Names decided one by one.')),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final e in [..._exceptions])
                  InputChip(
                    label: Text(_exception(e)),
                    onDeleted: _canRun
                        ? () => _change(() => _exceptions.remove(e))
                        : null,
                  ),
              ],
            ),
          ],
          const SizedBox(height: 12),
          CheckboxListTile(
            key: const Key('sorter-replace'),
            contentPadding: EdgeInsets.zero,
            controlAffinity: ListTileControlAffinity.leading,
            value: _replace,
            onChanged: _canRun
                ? (v) => _change(() => _replace = v == true)
                : null,
            title: Text(tr('Also change labels that are already filled in')),
          ),
        ],
      ),
    );
  }

  /// Controllers are still on screen until the next frame.
  void _later(VoidCallback fn) =>
      WidgetsBinding.instance.addPostFrameCallback((_) => fn());

  String _exception(Map<String, dynamic> e) {
    if (e['leave'] == true) {
      return tr('{name}: left alone', {'name': e['name']});
    }
    final to = [
      if ('${e['group'] ?? ''}'.isNotEmpty) '${e['group']}',
      ..._map(e['options']).values,
      ..._map(e['set']).values,
    ];
    return '${e['name']}: ${to.join(', ')}';
  }

  Widget _heading(String title, String text) => Padding(
    padding: const EdgeInsets.only(top: 16, bottom: 8),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(title, style: Theme.of(context).textTheme.titleSmall),
        Text(text, style: Theme.of(context).textTheme.bodySmall),
      ],
    ),
  );

  Widget _optionEditor(_OptionRow o) {
    final i = _options.indexOf(o);
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        border: Border.all(color: Theme.of(context).dividerColor),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Flexible(
                child: _text(
                  o.name,
                  tr('Name'),
                  hint: tr('Size'),
                  key: Key('sorter-option-$i'),
                ),
              ),
              const Spacer(),
              _drop(() {
                _options.remove(o);
                _later(o.dispose);
              }, key: Key('sorter-option-$i-remove')),
            ],
          ),
          const SizedBox(height: 12),
          for (final (j, v) in [...o.values].indexed)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Row(
                children: [
                  Flexible(
                    child: _text(
                      v.value,
                      tr('Value'),
                      hint: tr('Medium'),
                      width: 180,
                      key: Key('sorter-value-$i-$j'),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Flexible(
                    flex: 2,
                    child: _text(
                      v.words,
                      tr('Also written as'),
                      hint: 'M, Med',
                      width: 320,
                      key: Key('sorter-words-$i-$j'),
                    ),
                  ),
                  _drop(() {
                    o.values.remove(v);
                    _later(v.dispose);
                  }),
                ],
              ),
            ),
          if (_canRun)
            TextButton.icon(
              key: Key('sorter-add-value-$i'),
              onPressed: () => _change(() => o.values.add(_ValueRow())),
              icon: const Icon(Icons.add, size: 18),
              label: Text(tr('Add a value')),
            ),
          const SizedBox(height: 4),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _text(o.units, tr('Amounts in these units'), hint: 'ml, kg'),
              _text(o.min, tr('Numbers from'), width: 150, number: true),
              _text(o.max, tr('Numbers to'), width: 150, number: true),
            ],
          ),
          CheckboxListTile(
            contentPadding: EdgeInsets.zero,
            controlAffinity: ListTileControlAffinity.leading,
            dense: true,
            value: o.atEnd,
            onChanged: _canRun
                ? (v) => _change(() => o.atEnd = v == true)
                : null,
            title: Text(tr('Only at the end of a name')),
          ),
        ],
      ),
    );
  }

  Widget _previewCard(Map<String, dynamic> pv, bool canEdit) {
    final counts = _map(pv['counts']);
    final groups = _maps(pv['groups']);
    final labels = _maps(pv['labels']);
    final notes = [
      for (final n in (pv['notes'] as List? ?? const []))
        if (n is List && n.length == 2) n,
    ];
    final unknown = [
      for (final u in (pv['unknown'] as List? ?? const [])) '$u',
    ];
    final p = _plan;
    final q = _search.text.trim().toLowerCase();
    final found = [
      for (final (i, g) in groups.indexed)
        if (q.isEmpty ||
            '${g['name']}'.toLowerCase().contains(q) ||
            _maps(
              g['members'],
            ).any((m) => '${m['name']}'.toLowerCase().contains(q)))
          (i, g),
    ];
    final nothing = p.groups == 0 && p.labelled == 0;
    return _card(tr('What would change'), key: const Key('sorter-result'), [
      Text(
        tr(
          '{grouped} of {total} {items} go into {groups} groups, {labelled} get new labels, {noted} are left alone because the rules are not sure.',
          {
            'grouped': p.grouped,
            'total': counts['items'] ?? 0,
            'items': _items,
            'groups': p.groups,
            'labelled': p.labelled,
            'noted': counts['noted'] ?? 0,
          },
        ),
        key: const Key('sorter-counts'),
      ),
      const SizedBox(height: 12),
      if (groups.isNotEmpty)
        ExpansionTile(
          key: const Key('sorter-groups'),
          initiallyExpanded: true,
          tilePadding: EdgeInsets.zero,
          title: Text(tr('Groups ({n})', {'n': groups.length})),
          subtitle: Text(tr('Untick the ones that are wrong.')),
          children: [
            if (groups.length > 10)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: TextField(
                  key: const Key('sorter-search'),
                  controller: _search,
                  onChanged: (_) => setState(() => _shown = _step),
                  decoration: InputDecoration(
                    isDense: true,
                    prefixIcon: const Icon(Icons.search),
                    hintText: tr('Search'),
                    border: const OutlineInputBorder(),
                  ),
                ),
              ),
            for (final (i, g) in found.take(_shown)) _groupTile(i, g, canEdit),
            if (found.length > _shown)
              TextButton(
                key: const Key('sorter-more'),
                onPressed: () => setState(() => _shown += _step),
                child: Text(
                  tr('Show more ({n})', {'n': found.length - _shown}),
                ),
              ),
          ],
        ),
      if (labels.isNotEmpty)
        ExpansionTile(
          key: const Key('sorter-labels'),
          initiallyExpanded: true,
          tilePadding: EdgeInsets.zero,
          title: Text(tr('Labels')),
          children: [
            for (final l in labels)
              ListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                title: Wrap(
                  spacing: 8,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text('${_fieldLabel(l['field'])}: ${l['value']}'),
                    if (l['new'] == true)
                      Chip(
                        visualDensity: VisualDensity.compact,
                        label: Text(tr('New')),
                      ),
                  ],
                ),
                subtitle: Text(
                  _join(l['items']),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: Text('${l['count']}'),
              ),
          ],
        ),
      if (notes.isNotEmpty)
        _names(
          tr('Left alone ({n})', {'n': counts['noted'] ?? notes.length}),
          const Key('sorter-notes'),
          [
            for (final n in notes)
              Text.rich(
                TextSpan(
                  children: [
                    TextSpan(text: '${n[0]}  '),
                    TextSpan(
                      text: '${n[1]}',
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ],
                ),
              ),
          ],
        ),
      if (unknown.isNotEmpty)
        _names(
          tr('No rule fits ({n})', {'n': counts['unknown'] ?? unknown.length}),
          const Key('sorter-unknown'),
          [for (final u in unknown) Text(u)],
        ),
      const SizedBox(height: 12),
      if (_canRun)
        FilledButton.icon(
          key: const Key('sorter-run'),
          onPressed: canEdit && !nothing ? _run : null,
          icon: const Icon(Icons.play_arrow),
          label: Text(nothing ? tr('Nothing to change') : tr('Run')),
        ),
    ]);
  }

  String _fieldLabel(Object? name) =>
      '${_fields.firstWhere((f) => f['name'] == name, orElse: () => {'label': name})['label']}';

  Widget _names(String title, Key key, List<Widget> children) => ExpansionTile(
    key: key,
    tilePadding: EdgeInsets.zero,
    expandedCrossAxisAlignment: CrossAxisAlignment.start,
    title: Text(title),
    children: [
      for (final c in children)
        Padding(padding: const EdgeInsets.only(bottom: 4), child: c),
    ],
  );

  Widget _groupTile(int i, Map<String, dynamic> g, bool canEdit) {
    final options = [for (final o in (g['options'] as List? ?? const [])) '$o'];
    final members = _maps(g['members']);
    String of(Map<String, dynamic> m) {
      final v = m['options'];
      final values = v is Map
          ? [for (final o in options) '${v[o] ?? ''}']
          : [for (final x in (v as List? ?? const [])) '$x'];
      return values.where((x) => x.isNotEmpty).join(' / ');
    }

    return CheckboxListTile(
      key: Key('sorter-group-$i'),
      contentPadding: EdgeInsets.zero,
      controlAffinity: ListTileControlAffinity.leading,
      value: !_skip.contains(i),
      onChanged: canEdit
          ? (v) => setState(() => v == true ? _skip.remove(i) : _skip.add(i))
          : null,
      title: Text(
        '${g['into'] ?? ''}'.isEmpty
            ? '${g['name']}'
            : tr('{name} (adds to the group)', {'name': g['name']}),
      ),
      subtitle: Text(
        '${options.join(', ')}: ${[for (final m in members) of(m)].join(', ')}',
      ),
      secondary: Tooltip(
        message: [for (final m in members) '${m['name']}'].join('\n'),
        child: Text('${members.length}'),
      ),
    );
  }

  Widget _runsCard(List<Map<String, dynamic>> runs) =>
      _card(tr('Earlier runs'), key: const Key('sorter-runs'), [
        for (final r in runs)
          ListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(
              tr('{grouped} {items} in {groups} groups, {labelled} labelled', {
                'grouped': r['grouped'],
                'items': _items,
                'groups': r['groups'],
                'labelled': r['labelled'],
              }),
            ),
            subtitle: Text(
              [
                formatDateTime(r['at']),
                if ('${r['by'] ?? ''}'.isNotEmpty) '${r['by']}',
                if ('${r['undone_at'] ?? ''}'.isNotEmpty) tr('Undone'),
              ].join(' · '),
            ),
            trailing: r['can_undo'] == true && _canRun
                ? TextButton(
                    key: Key('sorter-undo-${r['id']}'),
                    onPressed: _busy || _running ? null : () => _undo(r),
                    child: Text(tr('Undo')),
                  )
                : null,
          ),
      ]);
}
