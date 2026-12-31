import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'api.dart';
import 'color_input.dart';
import 'controller.dart';
import 'html_preview_stub.dart'
    if (dart.library.js_interop) 'html_preview_web.dart';
import 'i18n.dart';

/// The screen of Go's `pkg/printstudio`: users choose what their receipts,
/// invoices and labels show, and see it at once.
///
/// ```dart
/// AdminPage(
///   id: 'print-studio',
///   label: 'Print studio',
///   serverControlled: true,
///   builder: (_, admin) => PrintStudioPage(admin: admin, id: 'print-studio'),
/// )
/// ```
class PrintStudioPage extends StatefulWidget {
  const PrintStudioPage({super.key, required this.admin, required this.id});

  final AdminController admin;
  final String id;

  @override
  State<PrintStudioPage> createState() => _PrintStudioPageState();
}

Map<String, dynamic> _map(Object? v) =>
    v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
List<Map<String, dynamic>> _maps(Object? v) =>
    v is List ? [for (final x in v) _map(x)] : [];

/// A block of a design being edited.
class _Block {
  _Block(Map<String, dynamic> j)
    : id = '${j['id'] ?? ''}',
      kind = '${j['kind'] ?? ''}',
      hidden = j['hidden'] == true,
      caption = j['caption'] as String?,
      text = '${j['text'] ?? ''}',
      align = '${j['align'] ?? ''}',
      size = (j['size'] as num?)?.toInt() ?? 0,
      bold = j['bold'] as bool?;

  final String id, kind;
  bool hidden;
  String? caption;
  String text, align;
  int size;
  bool? bold;

  Map<String, dynamic> toJson() => {
    'id': id,
    if (kind.isNotEmpty) 'kind': kind,
    if (hidden) 'hidden': true,
    if (caption != null) 'caption': caption,
    if (text.isNotEmpty) 'text': text,
    if (align.isNotEmpty) 'align': align,
    if (size > 0) 'size': size,
    if (bold != null) 'bold': bold,
  };
}

class _Design {
  _Design(Map<String, dynamic> j)
    : areas = {
        for (final e in _map(j['areas']).entries)
          e.key: [for (final b in _maps(e.value)) _Block(b)],
      },
      options = {
        for (final e in _map(j['options']).entries) e.key: '${e.value}',
      };

  final Map<String, List<_Block>> areas;
  final Map<String, String> options;

  Map<String, dynamic> toJson() => {
    'areas': {
      for (final e in areas.entries)
        e.key: [for (final b in e.value) b.toJson()],
    },
    'options': options,
  };
}

/// A document with the design on the screen.
class _Doc {
  _Doc(this.json) : design = _Design(_map(json['design']));

  final Map<String, dynamic> json;
  _Design design;
  bool changed = false;

  String get key => '${json['key']}';
  String get label => '${json['label']}';
  bool get saved => json['saved'] == true;
  List<Map<String, dynamic>> get areas => _maps(json['areas']);
  List<Map<String, dynamic>> get views => _maps(json['views']);
  List<Map<String, dynamic>> get presets => _maps(json['presets']);
  List<Map<String, dynamic>> get options => _maps(json['options']);
  List<String> get sizes => [
    for (final s in json['sizes'] as List? ?? const []) '$s',
  ];
  late final Map<String, Map<String, dynamic>> fields = {
    for (final f in _maps(json['fields'])) '${f['key']}': f,
  };
}

class _PrintStudioPageState extends State<PrintStudioPage> {
  Map<String, dynamic>? _state;
  List<_Doc> _docs = [];
  int _at = 0;
  String? _error;
  String? _done;
  bool _busy = false;

  /// Preview or editor, where there isn't room for both.
  bool _showPreview = false;

  String _view = '';
  String _html = '';
  double _width = 794;
  List<String> _notes = const [];
  String? _previewError;
  Timer? _soon;
  int _asked = 0;

  /// The blocks that are open for editing.
  final Set<String> _open = {};

  /// Counts designs put on the screen, so text boxes start afresh.
  int _round = 0;

  final Map<String, TextEditingController> _details = {};
  final Map<String, TextEditingController> _colours = {};

  /// The box of a colour option, with [value] when it changed elsewhere.
  TextEditingController _colour(String key, String value) {
    final c = _colours[key] ??= TextEditingController();
    if (c.text.trim() != value) c.text = value;
    return c;
  }

  AdminApi get _api => widget.admin.api;
  String get _path => '/print-studio/${widget.id}';
  _Doc get _doc => _docs[_at];
  bool get _canSave => _state?['can_save'] == true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _soon?.cancel();
    for (final c in [..._details.values, ..._colours.values]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _do(Future<void> Function() work) async {
    setState(() {
      _busy = true;
      _error = _done = null;
    });
    try {
      await work();
    } on ApiException catch (e) {
      _error = e.message;
    } catch (_) {
      _error = tr('Could not reach the server.');
    }
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _load() => _do(() async {
    final s = _map(await _api.get(_path));
    if (!mounted) return;
    _state = s;
    _docs = [for (final d in _maps(s['documents'])) _Doc(d)];
    _useDetails(_map(s['details']));
    if (_docs.isNotEmpty) _choose(0);
  });

  void _useDetails(Map<String, dynamic> d) {
    final values = _map(d['values']);
    for (final f in _maps(d['fields'])) {
      final key = '${f['key']}';
      (_details[key] ??= TextEditingController()).text = '${values[key] ?? ''}';
    }
  }

  void _choose(int i) {
    _at = i;
    _open.clear();
    _round++;
    _view = _doc.views.isEmpty ? '' : '${_doc.views.first['value']}';
    _html = '';
    _look();
  }

  /// Asks for the preview of what is on the screen. Only the newest answer
  /// is shown.
  Future<void> _look() async {
    _soon?.cancel();
    final mine = ++_asked;
    final doc = _doc;
    try {
      final p = _map(
        await _api.send('POST', '$_path/documents/${doc.key}/preview', {
          'design': doc.design.toJson(),
          'view': _view,
        }),
      );
      if (!mounted || mine != _asked) return;
      setState(() {
        _html = '${p['html'] ?? ''}';
        _width = (p['width'] as num?)?.toDouble() ?? 794;
        _notes = [for (final n in p['notes'] as List? ?? const []) '$n'];
        _previewError = null;
      });
    } on ApiException catch (e) {
      if (mounted && mine == _asked) setState(() => _previewError = e.message);
    } catch (_) {
      if (mounted && mine == _asked) {
        setState(() => _previewError = tr('Could not reach the server.'));
      }
    }
  }

  /// A change by the user; the preview follows when they pause.
  void _change(VoidCallback fn) {
    setState(() {
      fn();
      _doc.changed = true;
      _done = _error = null;
    });
    _soon?.cancel();
    _soon = Timer(const Duration(milliseconds: 350), _look);
  }

  void _useDoc(Object? json) {
    _docs[_at] = _Doc(_map(json));
    _round++;
    _look();
  }

  Future<void> _save() => _do(() async {
    final res = _map(
      await _api.send('PUT', '$_path/documents/${_doc.key}', {
        'design': _doc.design.toJson(),
      }),
    );
    if (!mounted) return;
    _useDoc(res['document']);
    _done = tr('Saved. New prints look like this from now on.');
  });

  Future<void> _reset() async {
    if (!await _sure(
      tr('Go back to the standard design?'),
      tr('Your changes to this document are removed.'),
      tr('Go back'),
    )) {
      return;
    }
    await _do(() async {
      if (!_doc.saved) {
        final s = _map(await _api.get(_path));
        if (!mounted) return;
        final d = _maps(s['documents']).where((d) => d['key'] == _doc.key);
        if (d.isNotEmpty) _useDoc(d.first);
        return;
      }
      final res = _map(
        await _api.send('DELETE', '$_path/documents/${_doc.key}'),
      );
      if (mounted) _useDoc(res['document']);
    });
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
              key: const Key('studio-sure'),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(yes),
            ),
          ],
        ),
      ) ==
      true;

  Future<void> _usePreset(Map<String, dynamic> p) async {
    if ((_doc.changed || _doc.saved) &&
        !await _sure(
          tr('Start from "{name}"?', {'name': p['label']}),
          tr(
            'It replaces the design on this screen. Nothing changes on your prints until you save.',
          ),
          tr('Use it'),
        )) {
      return;
    }
    _change(() {
      _doc.design = _Design(_map(p['design']));
      _open.clear();
      _round++;
    });
  }

  Future<void> _saveDetails() => _do(() async {
    final res = _map(
      await _api.send('PUT', '$_path/details', {
        'values': {
          for (final e in _details.entries) e.key: e.value.text.trim(),
        },
      }),
    );
    if (!mounted) return;
    _state = {...?_state, 'details': res['details']};
    _useDetails(_map(res['details']));
    _done = tr('Saved.');
    // the details can change the words of documents
    final fresh = {
      for (final d in _maps(_map(await _api.get(_path))['documents']))
        '${d['key']}': d,
    };
    if (!mounted) return;
    for (final (i, d) in _docs.indexed) {
      if (!d.changed && fresh[d.key] != null) _docs[i] = _Doc(fresh[d.key]!);
    }
    _round++;
    _look();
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
    if (_docs.isEmpty) {
      return Center(child: Text(tr('There is nothing to design yet.')));
    }
    return LayoutBuilder(
      builder: (context, box) {
        final wide = box.maxWidth >= 900;
        final editor = _editor(s);
        return Column(
          children: [
            if (!wide)
              Padding(
                padding: const EdgeInsets.fromLTRB(12, 12, 12, 0),
                child: SegmentedButton<bool>(
                  key: const Key('studio-side'),
                  segments: [
                    ButtonSegment(value: false, label: Text(tr('Edit'))),
                    ButtonSegment(value: true, label: Text(tr('Preview'))),
                  ],
                  selected: {_showPreview},
                  onSelectionChanged: (v) =>
                      setState(() => _showPreview = v.first),
                ),
              ),
            Expanded(
              child: wide
                  ? Row(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Expanded(flex: 5, child: editor),
                        Expanded(flex: 4, child: _previewPane()),
                      ],
                    )
                  : IndexedStack(
                      index: _showPreview ? 1 : 0,
                      children: [editor, _previewPane()],
                    ),
            ),
            if (_canSave) _bar(),
          ],
        );
      },
    );
  }

  Widget _bar() {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      elevation: 4,
      color: scheme.surface,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        child: Row(
          children: [
            Expanded(
              child: Text(
                _error ??
                    _done ??
                    (_doc.changed
                        ? tr('You have changes that are not saved.')
                        : _doc.saved
                        ? tr('This is your own design.')
                        : tr('This is the standard design.')),
                key: const Key('studio-message'),
                style: TextStyle(color: _error != null ? scheme.error : null),
              ),
            ),
            const SizedBox(width: 12),
            if (_doc.changed || _doc.saved)
              TextButton(
                key: const Key('studio-reset'),
                onPressed: _busy ? null : _reset,
                child: Text(tr('Standard design')),
              ),
            const SizedBox(width: 8),
            FilledButton(
              key: const Key('studio-save'),
              onPressed: _busy || !_doc.changed ? null : _save,
              child: Text(tr('Save')),
            ),
          ],
        ),
      ),
    );
  }

  Widget _previewPane() => Padding(
    padding: const EdgeInsetsDirectional.fromSTEB(8, 16, 16, 16),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (_doc.views.length > 1)
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final v in _doc.views)
                  ChoiceChip(
                    key: Key('studio-view-${v['value']}'),
                    label: Text('${v['label']}'),
                    selected: _view == '${v['value']}',
                    onSelected: (_) {
                      setState(() => _view = '${v['value']}');
                      _look();
                    },
                  ),
              ],
            ),
          ),
        if (_previewError != null)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(
              _previewError!,
              key: const Key('studio-preview-error'),
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
        for (final n in _notes)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(n, style: Theme.of(context).textTheme.bodySmall),
          ),
        Expanded(
          child: Container(
            clipBehavior: Clip.antiAlias,
            decoration: BoxDecoration(
              color: const Color(0xFFE5E7EB),
              borderRadius: BorderRadius.circular(8),
            ),
            padding: const EdgeInsets.all(12),
            child: _html.isEmpty
                ? const Center(child: CircularProgressIndicator())
                : htmlFrame(_html, width: _width),
          ),
        ),
      ],
    ),
  );

  Widget _editor(Map<String, dynamic> s) {
    final doc = _doc;
    final small = Theme.of(context).textTheme.bodySmall;
    return ListView(
      key: const Key('studio-editor'),
      padding: const EdgeInsetsDirectional.fromSTEB(16, 16, 8, 16),
      children: [
        if ('${s['intro'] ?? ''}'.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(bottom: 16),
            child: Text('${s['intro']}'),
          ),
        if (_map(s['details']).isNotEmpty) _detailsCard(_map(s['details'])),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final (i, d) in _docs.indexed)
              ChoiceChip(
                key: Key('studio-doc-${d.key}'),
                label: Text(d.changed ? '${d.label} •' : d.label),
                selected: i == _at,
                onSelected: (_) => setState(() => _choose(i)),
              ),
          ],
        ),
        const SizedBox(height: 12),
        if ('${doc.json['about'] ?? ''}'.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Text('${doc.json['about']}', style: small),
          ),
        if (_map(doc.json['link']).isNotEmpty)
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton.icon(
              onPressed: () =>
                  widget.admin.open('${_map(doc.json['link'])['open']}'),
              icon: const Icon(Icons.open_in_new, size: 18),
              label: Text('${_map(doc.json['link'])['label']}'),
            ),
          ),
        AbsorbPointer(
          absorbing: !_canSave,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (doc.presets.isNotEmpty)
                _card(tr('Start from'), [
                  for (final p in doc.presets)
                    ListTile(
                      key: Key('studio-preset-${p['key']}'),
                      contentPadding: EdgeInsets.zero,
                      title: Text('${p['label']}'),
                      subtitle: Text('${p['about'] ?? ''}'),
                      trailing: OutlinedButton(
                        onPressed: () => _usePreset(p),
                        child: Text(tr('Use it')),
                      ),
                    ),
                ]),
              if (doc.options.isNotEmpty)
                _card(tr('Options'), [
                  for (final o in doc.options)
                    if (_applies(o)) _option(o),
                ]),
              for (final a in doc.areas) _areaCard(a),
            ],
          ),
        ),
      ],
    );
  }

  Widget _card(String title, List<Widget> children, {String about = ''}) =>
      Card(
        margin: const EdgeInsets.only(bottom: 16),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(title, style: Theme.of(context).textTheme.titleMedium),
              if (about.isNotEmpty)
                Text(about, style: Theme.of(context).textTheme.bodySmall),
              const SizedBox(height: 8),
              ...children,
            ],
          ),
        ),
      );

  Widget _detailsCard(Map<String, dynamic> d) {
    final can = d['can_save'] == true;
    return _card('${d['label'] ?? ''}', about: '${d['about'] ?? ''}', [
      for (final f in _maps(d['fields']))
        Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: TextField(
            key: Key('studio-detail-${f['key']}'),
            controller: _details['${f['key']}'],
            readOnly: !can,
            maxLength: (f['max'] as num?)?.toInt(),
            decoration: InputDecoration(
              isDense: true,
              counterText: '',
              labelText: '${f['label']}',
              hintText: '${f['placeholder'] ?? ''}',
              helperText: '${f['help'] ?? ''}'.isEmpty ? null : '${f['help']}',
              helperMaxLines: 3,
              border: const OutlineInputBorder(),
            ),
          ),
        ),
      if (can)
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: FilledButton.tonal(
            key: const Key('studio-details-save'),
            onPressed: _busy ? null : _saveDetails,
            child: Text(tr('Save')),
          ),
        ),
    ]);
  }

  /// An option can depend on the value of another one.
  bool _applies(Map<String, dynamic> o) {
    final when = o['when'];
    if (when is! Map) return true;
    final other = _doc.options.firstWhere(
      (x) => x['key'] == when['option'],
      orElse: () => const {},
    );
    return (_doc.design.options['${when['option']}'] ??
            '${other['default'] ?? ''}') ==
        '${when['value']}';
  }

  /// A number of a range too long to pick from.
  Widget _numberOption(
    Map<String, dynamic> o,
    String about,
    String value,
    void Function(String) set,
  ) {
    final low = (o['min'] as num? ?? 0).toInt();
    final high = (o['max'] as num? ?? 0).toInt();
    bool fits(String v) {
      final n = int.tryParse(v);
      return n != null && n >= low && n <= high;
    }

    return TextFormField(
      key: ValueKey('studio-option-${o['key']}-$_round'),
      initialValue: value,
      readOnly: !_canSave,
      keyboardType: TextInputType.number,
      inputFormatters: [FilteringTextInputFormatter.digitsOnly],
      autovalidateMode: AutovalidateMode.onUserInteraction,
      validator: (v) => fits(v ?? '')
          ? null
          : tr('From {min} to {max}', {'min': low, 'max': high}),
      decoration: InputDecoration(
        isDense: true,
        labelText: '${o['label']}',
        helperText: about.isEmpty ? '$low – $high' : about,
        helperMaxLines: 3,
        border: const OutlineInputBorder(),
      ),
      // half a number on the way to a whole one changes nothing yet
      onChanged: (v) {
        if (fits(v)) set('${int.parse(v)}');
      },
    );
  }

  Widget _option(Map<String, dynamic> o) {
    final key = '${o['key']}';
    final about = '${o['about'] ?? ''}';
    final value = _doc.design.options[key] ?? '${o['default'] ?? ''}';
    void set(String v) => _change(() => _doc.design.options[key] = v);
    if (o['type'] == 'switch') {
      return SwitchListTile(
        key: Key('studio-option-$key'),
        contentPadding: EdgeInsets.zero,
        title: Text('${o['label']}'),
        subtitle: about.isEmpty ? null : Text(about),
        value: value == 'true',
        onChanged: (v) => set('$v'),
      );
    }
    if (o['type'] == 'number' &&
        (o['max'] as num? ?? 0) - (o['min'] as num? ?? 0) > 20) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: _numberOption(o, about, value, set),
      );
    }
    final choices = o['type'] == 'number'
        ? [
            for (
              var i = (o['min'] as num? ?? 0).toInt();
              i <= (o['max'] as num? ?? 0).toInt();
              i++
            )
              {'value': '$i', 'label': '$i'},
          ]
        : _maps(o['choices']);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: o['type'] == 'colour'
          ? ColorInput(
              key: ValueKey('studio-option-$key-$_round'),
              controller: _colour(key, value),
              enabled: _canSave,
              decoration: InputDecoration(
                isDense: true,
                labelText: '${o['label']}',
                helperText: about.isEmpty ? null : about,
                helperMaxLines: 3,
                border: const OutlineInputBorder(),
              ),
              onChanged: () => set(_colours[key]!.text.trim()),
            )
          : DropdownButtonFormField<String>(
              key: ValueKey('studio-option-$key-$_round'),
              initialValue: value,
              isExpanded: true,
              decoration: InputDecoration(
                isDense: true,
                labelText: '${o['label']}',
                helperText: about.isEmpty ? null : about,
                helperMaxLines: 3,
                border: const OutlineInputBorder(),
              ),
              items: [
                for (final c in choices)
                  DropdownMenuItem(
                    value: '${c['value']}',
                    child: Text('${c['label']}'),
                  ),
              ],
              onChanged: (v) => set(v ?? value),
            ),
    );
  }

  Widget _areaCard(Map<String, dynamic> a) {
    final key = '${a['key']}';
    final blocks = _doc.design.areas[key] ??= [];
    return _card('${a['label']}', about: '${a['about'] ?? ''}', [
      ReorderableListView(
        key: Key('studio-area-$key'),
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        buildDefaultDragHandles: false,
        onReorderItem: (from, to) =>
            _change(() => blocks.insert(to, blocks.removeAt(from))),
        children: [
          for (final (i, b) in blocks.indexed) _blockTile(a, blocks, i, b),
        ],
      ),
      if (a['own'] == true)
        Wrap(
          spacing: 8,
          children: [
            for (final (kind, icon, label) in [
              ('text', Icons.title, tr('Text')),
              ('divider', Icons.horizontal_rule, tr('Line')),
              ('space', Icons.expand, tr('Space')),
              ('qr', Icons.qr_code_2, tr('QR code')),
            ])
              TextButton.icon(
                key: Key('studio-add-$key-$kind'),
                onPressed: () => _change(() {
                  final id =
                      'own-${DateTime.now().microsecondsSinceEpoch.toRadixString(36)}';
                  blocks.add(_Block({'id': id, 'kind': kind}));
                  _open.add(id);
                }),
                icon: Icon(icon, size: 18),
                label: Text(label),
              ),
          ],
        ),
    ]);
  }

  String _name(_Block b) => switch (b.kind) {
    'text' => b.text.trim().isEmpty ? tr('Your text') : b.text.trim(),
    'divider' => tr('Line'),
    'space' => tr('Space'),
    'qr' => tr('QR code'),
    _ => '${_doc.fields[b.id]?['label'] ?? b.id}',
  };

  Widget _blockTile(
    Map<String, dynamic> area,
    List<_Block> blocks,
    int i,
    _Block b,
  ) {
    final f = _doc.fields[b.id] ?? const <String, dynamic>{};
    final own = b.kind.isNotEmpty;
    final locked = f['locked'] == true;
    final styled =
        area['plain'] != true &&
        f['plain'] != true &&
        b.kind != 'divider' &&
        b.kind != 'space' &&
        b.kind != 'qr';
    final caption = '${f['caption'] ?? ''}';
    final places = [
      for (final a in _doc.areas)
        if (a['key'] != area['key'] &&
            (own
                ? a['own'] == true
                : a['key'] == f['area'] ||
                      (f['areas'] as List? ?? const []).contains(a['key'])))
          a,
    ];
    final editable =
        styled || caption.isNotEmpty || b.kind == 'text' || b.kind == 'qr';
    final open = _open.contains(b.id) && editable;
    final about = '${f['about'] ?? ''}';
    final scheme = Theme.of(context).colorScheme;
    return Material(
      key: ValueKey('studio-block-${b.id}'),
      type: MaterialType.transparency,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              ReorderableDragStartListener(
                index: i,
                child: const Padding(
                  padding: EdgeInsets.all(8),
                  child: Icon(Icons.drag_indicator, size: 20),
                ),
              ),
              Expanded(
                child: InkWell(
                  key: Key('studio-edit-${b.id}'),
                  onTap: editable
                      ? () => setState(
                          () => open ? _open.remove(b.id) : _open.add(b.id),
                        )
                      : null,
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: 8),
                    child: Row(
                      children: [
                        Flexible(
                          child: Text(
                            _name(b),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: b.hidden ? scheme.onSurfaceVariant : null,
                            ),
                          ),
                        ),
                        if (editable)
                          Icon(
                            open ? Icons.expand_less : Icons.expand_more,
                            size: 18,
                            color: scheme.onSurfaceVariant,
                          ),
                      ],
                    ),
                  ),
                ),
              ),
              if (places.isNotEmpty)
                PopupMenuButton<String>(
                  key: Key('studio-move-${b.id}'),
                  tooltip: tr('Move to'),
                  icon: const Icon(Icons.swap_vert, size: 20),
                  onSelected: (to) => _change(() {
                    blocks.remove(b);
                    (_doc.design.areas[to] ??= []).add(b);
                  }),
                  itemBuilder: (_) => [
                    for (final a in places)
                      PopupMenuItem(
                        value: '${a['key']}',
                        child: Text(
                          tr('Move to {place}', {'place': a['label']}),
                        ),
                      ),
                  ],
                ),
              if (own)
                IconButton(
                  key: Key('studio-remove-${b.id}'),
                  tooltip: tr('Remove'),
                  onPressed: () => _change(() => blocks.remove(b)),
                  icon: const Icon(Icons.close, size: 20),
                )
              else if (locked)
                Tooltip(
                  message: tr('Always printed'),
                  child: const Padding(
                    padding: EdgeInsets.all(12),
                    child: Icon(Icons.lock_outline, size: 18),
                  ),
                )
              else
                Switch(
                  key: Key('studio-show-${b.id}'),
                  value: !b.hidden,
                  onChanged: (v) => _change(() => b.hidden = !v),
                ),
            ],
          ),
          if (open)
            Padding(
              padding: const EdgeInsetsDirectional.fromSTEB(36, 4, 8, 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (about.isNotEmpty)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Text(
                        about,
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ),
                  if (own)
                    _words(
                      b,
                      b.kind == 'qr'
                          ? tr('Link or text in the code')
                          : tr('Text'),
                      b.text,
                      (_state?['max_text'] as num?)?.toInt() ?? 500,
                      (v) => b.text = v,
                      lines: b.kind == 'text' ? 4 : 1,
                    )
                  else if (caption.isNotEmpty)
                    _words(
                      b,
                      tr('Wording'),
                      b.caption ?? caption,
                      (_state?['max_caption'] as num?)?.toInt() ?? 80,
                      (v) => b.caption = v == caption ? null : v,
                    ),
                  if (styled)
                    _style(
                      b,
                      _map(f['style']),
                      rows: area['rows'] == true && !own,
                    ),
                ],
              ),
            ),
        ],
      ),
    );
  }

  Widget _words(
    _Block b,
    String label,
    String value,
    int max,
    ValueChanged<String> set, {
    int lines = 1,
  }) => Padding(
    padding: const EdgeInsets.only(bottom: 12),
    child: TextFormField(
      key: ValueKey('studio-words-${b.id}-$_round'),
      initialValue: value,
      maxLength: max,
      minLines: 1,
      maxLines: lines,
      onChanged: (v) => _change(() => set(v)),
      decoration: InputDecoration(
        isDense: true,
        counterText: '',
        labelText: label,
        border: const OutlineInputBorder(),
      ),
    ),
  );

  Widget _style(_Block b, Map<String, dynamic> std, {bool rows = false}) {
    final align = b.align.isNotEmpty ? b.align : '${std['align'] ?? 'left'}';
    final size = b.size > 0 ? b.size : (std['size'] as num?)?.toInt() ?? 0;
    final bold = b.bold ?? std['bold'] == true;
    final sizes = _doc.sizes;
    return Wrap(
      spacing: 12,
      runSpacing: 8,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        if (!rows)
          SegmentedButton<String>(
            key: Key('studio-align-${b.id}'),
            showSelectedIcon: false,
            segments: [
              for (final (v, icon, tip) in [
                ('left', Icons.format_align_left, tr('Left')),
                ('center', Icons.format_align_center, tr('Centre')),
                ('right', Icons.format_align_right, tr('Right')),
              ])
                ButtonSegment(
                  value: v,
                  icon: Icon(icon, size: 18),
                  tooltip: tip,
                ),
            ],
            selected: {align},
            onSelectionChanged: (v) => _change(() => b.align = v.first),
          ),
        FilterChip(
          key: Key('studio-bold-${b.id}'),
          label: Text(tr('Bold')),
          selected: bold,
          onSelected: (v) => _change(() => b.bold = v),
        ),
        if (sizes.length > 1)
          DropdownButton<int>(
            key: Key('studio-size-${b.id}'),
            value: size > 0 && size <= sizes.length ? size : null,
            hint: Text(tr('Text size')),
            items: [
              for (final (i, s) in sizes.indexed)
                DropdownMenuItem(value: i + 1, child: Text(s)),
            ],
            onChanged: (v) => _change(() => b.size = v ?? 0),
          ),
      ],
    );
  }
}
