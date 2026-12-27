import 'dart:async';
import 'dart:convert';

import '../i18n.dart';
import 'link.dart';

/// Something the print bridge or its printer refused; [message] can be shown.
class PrintException implements Exception {
  const PrintException(this._text);
  final String _text;

  /// In the language of the panel.
  String get message => tr(_text);
  @override
  String toString() => message;
}

/// The connection to the bridge ended before it answered.
class PrintConnectionLost extends PrintException {
  const PrintConnectionLost()
      : super('The connection to the printer app was lost');
}

Map<String, dynamic> _map(Object? v) =>
    v is Map ? Map<String, dynamic>.from(v) : {};
List<Map<String, dynamic>> _maps(Object? v) =>
    v is List ? [for (final x in v) _map(x)] : [];
double _num(Object? v) => v is num ? v.toDouble() : 0;

/// A printer model the bridge knows.
class PrinterModel {
  PrinterModel(Map<String, dynamic> j)
      : id = '${j['id'] ?? ''}',
        vendor = '${j['vendor'] ?? ''}',
        name = '${j['name'] ?? ''}',
        isLabel = j['kind'] == 'label',
        dpi = _num(j['dpi']).round(),
        dots = _num(j['dots']).round(),
        rolls = {
          for (final e in _map(j['rolls']).entries)
            int.tryParse(e.key) ?? 0: _num(e.value).round(),
        };

  final String id, vendor, name;
  final bool isLabel;
  final int dpi;

  /// Label printers: dots across the head.
  final int dots;

  /// Receipt printers: the paper widths it takes, with the dots of a line.
  final Map<int, int> rolls;

  String get title => '$vendor $name';
}

/// A printer installed on the bridge's computer, and how it is set up.
class BridgePrinter {
  BridgePrinter(this.json);

  final Map<String, dynamic> json;

  String get name => '${json['name'] ?? ''}';
  bool get isDefault => json['default'] == true;
  bool get isReceipt => json['receipt'] == true;
  bool get isLabel => json['label'] == true;
  bool get isSetUp => isReceipt || isLabel;
  int get rollMM => _num(json['rollMM']).round();
  String get model => '${json['model'] ?? ''}';

  /// The model its name or driver looks like, while it is not set up.
  String get suggestModel => '${json['suggestModel'] ?? ''}';
  List<String> get roles => [
        for (final r in json['roles'] as List? ?? const []) '$r',
      ];
}

/// One piece of paper of a preview.
class PreviewSheet {
  PreviewSheet(Map<String, dynamic> j)
      : png = base64Decode('${j['png'] ?? ''}'),
        widthMM = _num(j['widthMM']),
        heightMM = _num(j['heightMM']);

  final List<int> png;
  final double widthMM, heightMM;
}

class PrintPreview {
  PrintPreview(Map<String, dynamic> j)
      : sheets = [for (final s in _maps(j['sheets'])) PreviewSheet(s)],
        warnings = [for (final w in j['warnings'] as List? ?? const []) '$w'],
        error = '${j['error'] ?? ''}';

  final List<PreviewSheet> sheets;
  final List<String> warnings;
  final String error;
}

class _Ask {
  _Ask(this.answer, [this.id]);
  final String answer;
  final String? id;
  final done = Completer<Map<String, dynamic>>();
}

/// A client of TraySpool, the app that prints for web pages without a dialog
/// (https://github.com/hmmdlthf/trayspool). Most apps use `Printing` instead,
/// which opens it and falls back to the print dialog.
class TraySpool {
  TraySpool._(this._link, this.features);

  final PrintLink _link;

  /// What this version can do beyond printing: `models`, `labels`, `preview`,
  /// `styles`.
  final List<String> features;

  final Map<String, Completer<void>> _jobs = {};
  _Ask? _asking;
  Future<void> _turn = Future.value();
  bool _closed = false;
  int _previews = 0;

  bool get isClosed => _closed;

  /// Connects. [timeout] is long for a site the user has to allow first: the
  /// bridge asks them, and waits a minute.
  static Future<TraySpool> connect(PrintLinkOpener open,
      {Duration timeout = const Duration(seconds: 65)}) async {
    final link = open();
    final PrintLink l;
    try {
      l = await link.timeout(timeout);
    } on TimeoutException {
      unawaited(link.then((l) => l.close(), onError: (_) {}));
      rethrow;
    }
    final hello = Completer<TraySpool>();
    TraySpool? me;
    l.messages.listen((raw) {
      final Map<String, dynamic> m;
      try {
        m = _map(jsonDecode(raw));
      } on FormatException {
        return;
      }
      if (me == null) {
        if (m['type'] != 'hello') return;
        me = TraySpool._(
            l, [for (final f in m['features'] as List? ?? const []) '$f']);
        if (!hello.isCompleted) hello.complete(me);
        return;
      }
      me!._onMessage(m);
    }, onDone: () {
      if (!hello.isCompleted) {
        hello.completeError(const PrintConnectionLost());
      }
      me?._onClosed();
    }, onError: (_) {});
    return hello.future.timeout(timeout, onTimeout: () {
      l.close();
      throw TimeoutException('hello');
    });
  }

  void close() {
    _link.close();
    _onClosed();
  }

  void _onClosed() {
    if (_closed) return;
    _closed = true;
    final jobs = _jobs.values.toList();
    _jobs.clear();
    for (final j in jobs) {
      j.completeError(const PrintConnectionLost());
    }
    final a = _asking;
    _asking = null;
    if (a != null) a.done.completeError(const PrintConnectionLost());
  }

  void _onMessage(Map<String, dynamic> m) {
    final a = _asking;
    switch (m['type']) {
      case 'job.status':
        final state = m['state'];
        if (state != 'done' && state != 'failed') return;
        final job = _jobs.remove('${m['id']}');
        if (state == 'done') {
          job?.complete();
        } else {
          job?.completeError(PrintException(
              _sentence('${m['error'] ?? 'it could not be printed'}')));
        }
      case 'error':
        // it names no job: the question being asked, or the oldest job
        final e = PrintException(_sentence('${m['message'] ?? m['code']}'));
        if (a != null) {
          _asking = null;
          a.done.completeError(e);
        } else if (_jobs.isNotEmpty) {
          _jobs.remove(_jobs.keys.first)?.completeError(e);
        }
      default:
        if (a != null &&
            m['type'] == a.answer &&
            (a.id == null || m['id'] == a.id)) {
          _asking = null;
          a.done.complete(m);
        }
    }
  }

  static String _sentence(String s) =>
      s.isEmpty ? s : s[0].toUpperCase() + s.substring(1);

  // One question at a time: an error message does not say what it is about.
  Future<Map<String, dynamic>> _ask(Map<String, dynamic> message, String answer,
      {String? id}) {
    final a = _Ask(answer, id);
    final before = _turn;
    _turn = before.then((_) async {
      if (_closed) return a.done.completeError(const PrintConnectionLost());
      _asking = a;
      _link.send(jsonEncode(message));
      try {
        await a.done.future.timeout(const Duration(seconds: 20));
      } on TimeoutException {
        if (identical(_asking, a)) _asking = null;
        if (!a.done.isCompleted) {
          a.done.completeError(
              const PrintException('The printer app did not answer'));
        }
      } catch (_) {
        // the caller has it
      }
    });
    return a.done.future;
  }

  Future<List<BridgePrinter>> printers() async => _printers(
      await _ask({'type': 'printers.list'}, 'printers'));

  static List<BridgePrinter> _printers(Map<String, dynamic> m) =>
      [for (final p in _maps(m['printers'])) BridgePrinter(p)];

  Future<List<PrinterModel>> models() async => [
        for (final m
            in _maps((await _ask({'type': 'models.list'}, 'models'))['models']))
          PrinterModel(m),
      ];

  /// Sets a printer up; see `printer.setup` in TraySpool's protocol. Every
  /// setting is replaced.
  Future<List<BridgePrinter>> setup(Map<String, dynamic> settings) async =>
      _printers(await _ask({'type': 'printer.setup', ...settings}, 'printers'));

  /// What [data] looks like on paper, on a printer or on a [model].
  Future<PrintPreview> preview({
    required String kind,
    required Map<String, dynamic> data,
    String? model,
    int? rollMM,
  }) async {
    final id = 'preview-${++_previews}';
    return PrintPreview(await _ask({
      'type': 'preview',
      'id': id,
      'kind': kind,
      'data': data,
      if (model != null) 'model': model,
      if (rollMM != null && rollMM > 0) 'rollMM': rollMM,
    }, 'preview', id: id));
  }

  /// Prints. Completes when the computer's print queue has the job, and throws
  /// a [PrintException] when it failed. The same [id] prints only once.
  Future<void> print({
    required String id,
    required String kind,
    required Object data,
    String? role,
    String? printer,
  }) {
    if (_closed) return Future.error(const PrintConnectionLost());
    final done = _jobs[id] = Completer<void>();
    _link.send(jsonEncode({
      'type': 'print',
      'id': id,
      'kind': kind,
      'printer': printer != null ? {'name': printer} : {'role': role},
      'data': data,
    }));
    return done.future;
  }
}
