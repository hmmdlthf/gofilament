import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/material.dart';

import '../i18n.dart';
import '../links.dart';
import 'printing.dart';
import 'roll.dart';
import 'trayspool.dart';

/// Where people get TraySpool.
const traySpoolDownload = 'https://github.com/hmmdlthf/trayspool/releases';

/// Sets up the printers of this device: choose the printer's model and its
/// paper, resolution and commands follow; see on screen what will come out;
/// print a test.
///
/// ```dart
/// AdminPage(
///   id: 'printers',
///   label: 'Printers',
///   builder: (_, admin) => const PrintersPage(),
/// )
/// ```
class PrintersPage extends StatefulWidget {
  const PrintersPage({
    super.key,
    this.printing,
    this.roles = const {
      'receipt': 'Receipts',
      'kitchen': 'Kitchen tickets',
      'label': 'Labels',
    },
    this.sampleReceipt,
    this.sampleLabel,
    this.download = traySpoolDownload,
  });

  /// [Printing.instance] when null.
  final Printing? printing;

  /// What this app prints, by TraySpool's role, with the name people know it
  /// by.
  final Map<String, String> roles;

  /// The receipt of the preview and the test print, for paper of a width.
  final PrintRoll Function(int widthMM)? sampleReceipt;

  /// The label document of the preview and the test print.
  final Map<String, dynamic>? sampleLabel;

  final String download;

  @override
  State<PrintersPage> createState() => _PrintersPageState();
}

class _PrintersPageState extends State<PrintersPage> {
  Printing get _p => widget.printing ?? Printing.instance;

  bool _loading = true, _busy = false, _on = false, _drawer = true;
  String? _error, _done;
  List<BridgePrinter> _printers = [];
  List<PrinterModel> _models = [];
  String? _open; // the printer being set up

  @override
  void initState() {
    super.initState();
    _start();
  }

  Future<void> _start() async {
    _on = await _p.isOn;
    _drawer = await _p.opensDrawer;
    if (_on) await _load();
    if (mounted) setState(() => _loading = false);
  }

  Future<void> _load() async {
    try {
      final b = await _p.connect();
      final printers = await b.printers();
      final models = b.features.contains('models')
          ? await b.models()
          : const <PrinterModel>[];
      if (!mounted) return;
      setState(() {
        _printers = printers;
        _models = models;
        _error = models.isEmpty
            ? tr('This version of TraySpool cannot be set up from here. Update it, or set the printers up in TraySpool itself.')
            : null;
      });
    } on PrintException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = _notThere);
    }
  }

  String get _notThere => _p.isBuiltIn
      ? tr('The printers could not be reached. Restart the app and try again.')
      : tr('TraySpool did not answer. Start it on this computer, and choose Allow when it, or the browser, asks about this site.');

  Future<void> _run(Future<void> Function() work) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = _done = null;
    });
    try {
      await work();
    } on PrintException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = _notThere);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _turnOn() => _run(() async {
        await _p.turnOn();
        _on = true;
        await _load();
      });

  Future<void> _turnOff() => _run(() async {
        await _p.turnOff();
        _on = false;
        _printers = [];
        _open = null;
      });

  PrintRoll _receipt(int mm) => (widget.sampleReceipt ?? sampleReceipt)(mm);
  Map<String, dynamic> get _label => widget.sampleLabel ?? sampleLabel;

  Future<void> _save(Map<String, dynamic> settings, {bool test = false}) =>
      _run(() async {
        final b = await _p.connect();
        final printers = await b.setup(settings);
        final name = '${settings['name']}';
        if (mounted) {
          setState(() {
            _printers = printers;
            _done = tr('{printer} is saved.', {'printer': name});
            if (!test) _open = null;
          });
        }
        if (!test) return;
        final p = printers.firstWhere((p) => p.name == name);
        await b
            .print(
              id: 'test-${DateTime.now().microsecondsSinceEpoch}',
              kind: p.isLabel ? 'label' : 'receipt',
              printer: name,
              data: p.isLabel ? _label : _receipt(p.rollMM).documents.first,
            )
            .timeout(const Duration(seconds: 60),
                onTimeout: () => throw PrintException(
                    tr('The printer has not finished yet. Is it on, with paper in it?')));
        if (mounted) {
          setState(() => _done =
              tr('The test went to {printer}.', {'printer': name}));
        }
      });

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 900),
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            if (_busy) const LinearProgressIndicator(),
            if (_error != null) _notice(_error!, error: true),
            if (_done != null) _notice(_done!),
            if (!_on) _connectCard(context) else ..._connected(context),
          ],
        ),
      ),
    );
  }

  Widget _notice(String text, {bool error = false}) {
    final c = Theme.of(context).colorScheme;
    return Card(
      key: Key(error ? 'printers-error' : 'printers-done'),
      color: error ? c.errorContainer : c.secondaryContainer,
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Row(children: [
          Icon(error ? Icons.error_outline : Icons.check_circle_outline,
              color: error ? c.onErrorContainer : c.onSecondaryContainer),
          const SizedBox(width: 12),
          Expanded(
              child: Text(text,
                  style: TextStyle(
                      color: error
                          ? c.onErrorContainer
                          : c.onSecondaryContainer))),
          if (error && _on)
            TextButton(
                onPressed: _busy ? null : () => _run(_load),
                child: Text(tr('Try again'))),
        ]),
      ),
    );
  }

  Widget _connectCard(BuildContext context) => Card(
        child: Padding(
          padding: const EdgeInsets.all(20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(tr('Print without the print dialog'),
                  style: Theme.of(context).textTheme.titleMedium),
              const SizedBox(height: 8),
              Text(tr(
                  'Receipts, tickets and labels go straight to the right printer, at the right size. It takes TraySpool, a small app on the computer the printers are connected to. Without it, everything prints with the browser\'s dialog.')),
              const SizedBox(height: 12),
              Text(tr('1. Install TraySpool on this computer and start it.')),
              Text(tr(
                  '2. Choose Connect here. Choose Allow when the browser or TraySpool asks.')),
              Text(tr('3. Pick the model of each printer.')),
              const SizedBox(height: 16),
              Wrap(spacing: 12, runSpacing: 8, children: [
                FilledButton.icon(
                  key: const Key('printers-connect'),
                  onPressed: _busy ? null : _turnOn,
                  icon: const Icon(Icons.power_outlined),
                  label: Text(tr('Connect')),
                ),
                OutlinedButton.icon(
                  onPressed: () => openLink(widget.download),
                  icon: const Icon(Icons.download_outlined),
                  label: Text(tr('Get TraySpool')),
                ),
              ]),
            ],
          ),
        ),
      );

  List<Widget> _connected(BuildContext context) => [
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Wrap(
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: 12,
            children: [
              Text(tr('Printers on this computer'),
                  style: Theme.of(context).textTheme.titleMedium),
              Row(mainAxisSize: MainAxisSize.min, children: [
                IconButton(
                  tooltip: tr('Look again'),
                  onPressed: _busy ? null : () => _run(_load),
                  icon: const Icon(Icons.refresh),
                ),
                if (!_p.isBuiltIn)
                  TextButton(
                    key: const Key('printers-off'),
                    onPressed: _busy ? null : _turnOff,
                    child: Text(tr('Use the print dialog instead')),
                  ),
              ]),
            ],
          ),
        ),
        if (_printers.isEmpty && _error == null)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(20),
              child: Text(tr(
                  'No printer is installed on this computer. Add it in the computer\'s own printer settings first, then look again.')),
            ),
          ),
        for (final p in _printers) _printerCard(context, p),
        if (_printers.any((p) => p.isReceipt))
          Card(
            child: SwitchListTile(
              key: const Key('printers-drawer'),
              title: Text(tr('Open the cash drawer after a cash sale')),
              subtitle: Text(
                  tr('For a drawer connected to the receipt printer.')),
              value: _drawer,
              onChanged: (v) async {
                await _p.setOpensDrawer(v);
                if (mounted) setState(() => _drawer = v);
              },
            ),
          ),
      ];

  PrinterModel? _model(String id) {
    for (final m in _models) {
      if (m.id == id) return m;
    }
    return null;
  }

  Widget _printerCard(BuildContext context, BridgePrinter p) {
    final model = _model(p.model), looks = _model(p.suggestModel);
    final about = [
      if (model != null)
        model.title
      else if (p.isReceipt)
        tr('Receipt printer'),
      if (p.isReceipt) tr('{mm} mm paper', {'mm': '${p.rollMM}'}),
      if (!p.isSetUp)
        looks != null
            ? tr('Looks like {model}', {'model': looks.title})
            : tr('Not set up'),
      for (final r in p.roles)
        if (widget.roles[r] != null) tr(widget.roles[r]!),
    ].join(' · ');
    return Card(
      key: Key('printer-${p.name}'),
      child: Column(children: [
        ListTile(
          leading: Icon(p.isLabel
              ? Icons.label_outline
              : p.isReceipt
                  ? Icons.receipt_long_outlined
                  : Icons.print_outlined),
          title: Text(p.name),
          subtitle: Text(about),
          trailing: _models.isEmpty
              ? null
              : TextButton(
                  key: Key('setup-${p.name}'),
                  onPressed: _busy
                      ? null
                      : () => setState(
                          () => _open = _open == p.name ? null : p.name),
                  child: Text(_open == p.name
                      ? tr('Close')
                      : p.isSetUp
                          ? tr('Change')
                          : tr('Set up')),
                ),
        ),
        if (_open == p.name)
          _PrinterEditor(
            key: ValueKey('editor-${p.name}'),
            printer: p,
            others: [
              for (final o in _printers)
                if (o.name != p.name) o,
            ],
            models: _models,
            roles: widget.roles,
            busy: _busy,
            preview: (model, roll) async => (await _p.connect()).preview(
              kind: model.isLabel ? 'label' : 'receipt',
              model: model.id,
              rollMM: roll,
              data: model.isLabel ? _label : _receipt(roll).documents.first,
            ),
            onSave: _save,
          ),
      ]),
    );
  }
}

class _PrinterEditor extends StatefulWidget {
  const _PrinterEditor({
    super.key,
    required this.printer,
    required this.others,
    required this.models,
    required this.roles,
    required this.busy,
    required this.preview,
    required this.onSave,
  });

  final BridgePrinter printer;
  final List<BridgePrinter> others;
  final List<PrinterModel> models;
  final Map<String, String> roles;
  final bool busy;
  final Future<PrintPreview> Function(PrinterModel model, int roll) preview;
  final Future<void> Function(Map<String, dynamic> settings, {bool test})
      onSave;

  @override
  State<_PrinterEditor> createState() => _PrinterEditorState();
}

class _PrinterEditorState extends State<_PrinterEditor> {
  PrinterModel? _model;
  int _roll = 0;
  late Set<String> _roles;
  late int _density, _speed;
  late bool _upsideDown;
  late final TextEditingController _x, _y;
  Future<PrintPreview>? _preview;

  @override
  void initState() {
    super.initState();
    final p = widget.printer, j = p.json;
    double n(String k) => j[k] is num ? (j[k] as num).toDouble() : 0;
    String mm(double v) => v == v.roundToDouble() ? '${v.toInt()}' : '$v';
    _density = n('density').round();
    _speed = n('speed').round();
    _upsideDown = j['upsideDown'] == true;
    _x = TextEditingController(text: mm(n('offsetXMM')));
    _y = TextEditingController(text: mm(n('offsetYMM')));
    _roles = {...p.roles};
    var id = p.isSetUp ? p.model : p.suggestModel;
    if (id.isEmpty && p.isReceipt) id = 'generic-${p.rollMM}mm';
    for (final m in widget.models) {
      if (m.id == id) _choose(m, p.isSetUp ? p.rollMM : 0);
    }
  }

  @override
  void dispose() {
    _x.dispose();
    _y.dispose();
    super.dispose();
  }

  void _choose(PrinterModel m, [int roll = 0]) {
    final kindChanged = _model != null && _model!.isLabel != m.isLabel;
    _model = m;
    final rolls = m.rolls.keys.toList()..sort();
    _roll = m.rolls.containsKey(roll)
        ? roll
        : rolls.isEmpty
            ? 0
            : rolls.last;
    // what nobody else prints goes to this one, until somebody chooses
    if (_roles.isEmpty || kindChanged) {
      final taken = {for (final o in widget.others) ...o.roles};
      _roles = {
        for (final r in widget.roles.keys)
          if ((r == 'label') == m.isLabel && !taken.contains(r)) r,
      };
    }
    _preview = widget.preview(m, _roll);
  }

  Map<String, dynamic> get _settings {
    double n(TextEditingController c) =>
        (double.tryParse(c.text.trim().replaceAll(',', '.')) ?? 0)
            .clamp(-20, 20)
            .toDouble();
    final m = _model!;
    return {
      'name': widget.printer.name,
      'model': m.id,
      if (!m.isLabel) 'rollMM': _roll,
      if (m.isLabel) ...{
        'density': _density,
        'speed': _speed,
        'offsetXMM': n(_x),
        'offsetYMM': n(_y),
        'upsideDown': _upsideDown,
      },
      'roles': _roles.toList()..sort(),
    };
  }

  @override
  Widget build(BuildContext context) {
    final m = _model;
    final ready = m != null && !widget.busy;
    final form = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        DropdownMenu<PrinterModel>(
          key: const Key('printer-model'),
          expandedInsets: EdgeInsets.zero,
          initialSelection: m,
          enableFilter: true,
          requestFocusOnTap: true,
          menuHeight: 360,
          label: Text(tr('Printer model')),
          helperText: tr(
              'Type a part of the name. If it is not there, choose Generic with your paper width.'),
          dropdownMenuEntries: [
            for (final m in widget.models)
              DropdownMenuEntry(
                value: m,
                label: m.title,
                leadingIcon: Icon(m.isLabel
                    ? Icons.label_outline
                    : Icons.receipt_long_outlined),
              ),
          ],
          onSelected: (v) {
            if (v != null) setState(() => _choose(v));
          },
        ),
        if (m != null) ...[
          if (m.rolls.length > 1) ...[
            const SizedBox(height: 16),
            Text(tr('Paper in the printer')),
            const SizedBox(height: 4),
            SegmentedButton<int>(
              key: const Key('printer-roll'),
              segments: [
                for (final r in m.rolls.keys.toList()..sort())
                  ButtonSegment(value: r, label: Text('$r mm')),
              ],
              selected: {_roll},
              onSelectionChanged: (s) => setState(() {
                _roll = s.first;
                _preview = widget.preview(m, _roll);
              }),
            ),
          ],
          const SizedBox(height: 16),
          Text(tr('Use it for')),
          const SizedBox(height: 4),
          Wrap(spacing: 8, runSpacing: 8, children: [
            for (final r in widget.roles.entries)
              if ((r.key == 'label') == m.isLabel)
                FilterChip(
                  key: Key('role-${r.key}'),
                  label: Text(tr(r.value)),
                  selected: _roles.contains(r.key),
                  onSelected: (on) => setState(
                      () => on ? _roles.add(r.key) : _roles.remove(r.key)),
                ),
          ]),
          if (m.isLabel) ..._labelSettings(),
        ],
        const SizedBox(height: 20),
        Wrap(spacing: 12, runSpacing: 8, children: [
          FilledButton(
            key: const Key('printer-save'),
            onPressed: ready ? () => widget.onSave(_settings) : null,
            child: Text(tr('Save')),
          ),
          OutlinedButton(
            key: const Key('printer-test'),
            onPressed:
                ready ? () => widget.onSave(_settings, test: true) : null,
            child: Text(tr('Save and print a test')),
          ),
          if (widget.printer.isSetUp)
            TextButton(
              onPressed: widget.busy
                  ? null
                  : () => widget.onSave({
                        'name': widget.printer.name,
                        'model': '',
                        'roles': <String>[],
                      }),
              child: Text(tr('Remove the setup')),
            ),
        ]),
      ],
    );
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 20),
      child: LayoutBuilder(builder: (context, box) {
        if (m == null) return form;
        final paper = _paper(context);
        if (box.maxWidth < 640) {
          return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [form, const SizedBox(height: 20), paper]);
        }
        return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Expanded(child: form),
          const SizedBox(width: 24),
          SizedBox(width: 320, child: paper),
        ]);
      }),
    );
  }

  List<Widget> _labelSettings() => [
        const SizedBox(height: 16),
        Text(_density == 0
            ? tr('Darkness: the printer\'s own')
            : tr('Darkness: {n} of 15', {'n': '$_density'})),
        Slider(
          key: const Key('printer-density'),
          max: 15,
          divisions: 15,
          value: _density.clamp(0, 15).toDouble(),
          onChanged: (v) => setState(() => _density = v.round()),
        ),
        Text(_speed == 0
            ? tr('Speed: the printer\'s own')
            : tr('Speed: {n} inches a second', {'n': '$_speed'})),
        Slider(
          max: 12,
          divisions: 12,
          value: _speed.clamp(0, 12).toDouble(),
          onChanged: (v) => setState(() => _speed = v.round()),
        ),
        Row(children: [
          Expanded(
            child: TextField(
              controller: _x,
              keyboardType: const TextInputType.numberWithOptions(
                  decimal: true, signed: true),
              decoration: InputDecoration(labelText: tr('Move right (mm)')),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: TextField(
              controller: _y,
              keyboardType: const TextInputType.numberWithOptions(
                  decimal: true, signed: true),
              decoration: InputDecoration(labelText: tr('Move down (mm)')),
            ),
          ),
        ]),
        CheckboxListTile(
          contentPadding: EdgeInsets.zero,
          controlAffinity: ListTileControlAffinity.leading,
          title: Text(tr('Print the other way up')),
          value: _upsideDown,
          onChanged: (v) => setState(() => _upsideDown = v ?? false),
        ),
      ];

  Widget _paper(BuildContext context) => FutureBuilder<PrintPreview>(
        future: _preview,
        builder: (context, snap) {
          final p = snap.data;
          if (snap.connectionState != ConnectionState.done) {
            return const Padding(
                padding: EdgeInsets.all(24),
                child: Center(child: CircularProgressIndicator()));
          }
          if (p == null || p.error.isNotEmpty || p.sheets.isEmpty) {
            return Text(p != null && p.error.isNotEmpty
                ? p.error
                : tr('The preview could not be drawn.'));
          }
          final theme = Theme.of(context);
          final s = p.sheets.first;
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(tr('On paper'), style: theme.textTheme.labelLarge),
              Text(
                  tr('{w} × {h} mm', {
                    'w': s.widthMM.toStringAsFixed(0),
                    'h': s.heightMM.toStringAsFixed(0),
                  }),
                  style: theme.textTheme.bodySmall),
              const SizedBox(height: 8),
              Container(
                key: const Key('printer-preview'),
                constraints: const BoxConstraints(maxHeight: 460),
                decoration: BoxDecoration(
                  color: Colors.white,
                  border: Border.all(color: theme.dividerColor),
                ),
                child: Image.memory(Uint8List.fromList(s.png),
                    fit: BoxFit.contain, filterQuality: FilterQuality.medium),
              ),
              for (final w in p.warnings)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(w,
                      style: TextStyle(color: theme.colorScheme.error)),
                ),
            ],
          );
        },
      );
}

/// The receipt of the preview and the test print when an app gives none.
PrintRoll sampleReceipt(int widthMM) => PrintRoll(widthMM, title: 'Test')
  ..text('Test print',
      const RollStyle(align: 'center', bold: true, size: 2))
  ..text('$widthMM mm paper', const RollStyle(align: 'center'))
  ..divider()
  ..text('Blue shirt, long sleeves, size M')
  ..pair('2 x 1,250.00', '2,500.00')
  ..text('කමිසය · சட்டை · قميص')
  ..pair('1 x 990.00', '990.00')
  ..divider()
  ..pair('Total', '3,490.00', const RollStyle(bold: true))
  ..divider()
  ..text('Both ends of this line should be on the paper:')
  ..pair('|<', '>|')
  ..text('White on black', const RollStyle(align: 'center', invert: true));

/// The labels of the preview and the test print when an app gives none.
const sampleLabel = <String, dynamic>{
  'version': '1',
  'widthMM': 38,
  'heightMM': 25,
  'gapMM': 3,
  'labels': [
    {
      'blocks': [
        {'type': 'text', 'text': 'Blue shirt, size M', 'bold': true},
        {'type': 'barcode', 'symbology': 'ean13', 'value': '4006381333931'},
        {'type': 'text', 'text': '4006381333931', 'maxLines': 1},
        {'type': 'text', 'text': '1,250.00', 'bold': true},
      ],
    },
  ],
};
