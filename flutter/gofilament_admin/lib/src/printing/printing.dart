import 'dart:async';
import 'dart:convert';
import 'dart:math';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import '../i18n.dart';
import 'link.dart';
import 'link_io.dart' if (dart.library.js_interop) 'link_web.dart' as platform;
import 'trayspool.dart';

/// What happened to a page given to [Printing.printPage].
enum PrintWay {
  /// The printer has it, without a dialog.
  printed,

  /// The browser's print dialog shows it.
  dialog,

  /// This device can do neither.
  unavailable,
}

/// Prints receipts and tickets on this device: without a dialog through
/// TraySpool when the device uses it, or through the printing built into a
/// desktop app; otherwise with the browser's print dialog.
///
/// Whether a browser uses TraySpool is a choice of each device, made on the
/// [PrintersPage]. Until then nothing looks for it, so a browser never asks
/// people for access to a program they do not have.
class Printing extends ChangeNotifier {
  Printing({PrintLinkOpener? open, this.dialog = platform.showPrintDialog})
      : _open = open ?? (() => platform.openPrintLink(address));

  /// The printing of this device.
  static Printing instance = Printing();

  static final Uri address = Uri.parse('ws://127.0.0.1:17890');

  // golaravel pages read the first one too: in a browser it is
  // localStorage['flutter.print.trayspool'].
  static const _kUse = 'print.trayspool';
  static const _kDrawer = 'print.drawer';

  /// Shows the browser's print dialog, and answers whether there is one.
  final Future<bool> Function(String html) dialog;

  PrintLinkOpener _open;
  bool _builtIn = false;
  Future<TraySpool>? _connecting;
  TraySpool? _bridge;
  final Map<String, String> _pictures = {};

  /// Printing is built into this app: no TraySpool to install or to allow.
  bool get isBuiltIn => _builtIn;

  /// A desktop app that carries TraySpool's core gives the way to reach it
  /// here, before it runs.
  void useBuiltIn(PrintLinkOpener open) {
    _open = open;
    _builtIn = true;
  }

  Future<bool> get isOn async =>
      _builtIn ||
      ((await SharedPreferences.getInstance()).getBool(_kUse) ?? false);

  /// Whether a cash sale opens the drawer, on this device.
  Future<bool> get opensDrawer async =>
      (await SharedPreferences.getInstance()).getBool(_kDrawer) ?? true;

  Future<void> setOpensDrawer(bool on) async {
    await (await SharedPreferences.getInstance()).setBool(_kDrawer, on);
    notifyListeners();
  }

  /// Starts to use TraySpool on this device. Throws when it cannot be reached:
  /// it does not run, or its user did not allow this site.
  Future<TraySpool> turnOn() async {
    final b = await connect();
    await (await SharedPreferences.getInstance()).setBool(_kUse, true);
    notifyListeners();
    return b;
  }

  /// Goes back to the print dialog.
  Future<void> turnOff() async {
    await (await SharedPreferences.getInstance()).setBool(_kUse, false);
    _bridge?.close();
    _bridge = null;
    notifyListeners();
  }

  /// The open connection, or a new one.
  Future<TraySpool> connect(
      {Duration timeout = const Duration(seconds: 65)}) async {
    final b = _bridge;
    if (b != null && !b.isClosed) return b;
    return _connecting ??= () async {
      try {
        return _bridge = await TraySpool.connect(_open, timeout: timeout);
      } finally {
        _connecting = null;
      }
    }();
  }

  /// Prints a page made by golaravel's `pkg/printing` or a `PrintRoll`.
  ///
  /// [role] is what it is: `receipt` or `kitchen`. With TraySpool each has its
  /// own printer. [openDrawer] opens the cash drawer, if the device does that.
  ///
  /// When TraySpool does not answer, or the page has nothing it can print, the
  /// dialog shows instead. When its printer refuses, this throws a
  /// [PrintException] that says why.
  Future<PrintWay> printPage(
    String html, {
    String role = 'receipt',
    bool openDrawer = false,
    http.Client? client,
    Uri? base,
  }) async {
    if (await isOn) {
      final docs = documentsOf(html);
      if (docs.isNotEmpty) {
        if (openDrawer && await opensDrawer) {
          (docs.first['blocks'] as List).add({'type': 'drawer'});
        }
        for (final d in docs) {
          await _loadPictures(d, client, base);
        }
        if (await _send(docs, role)) return PrintWay.printed;
      }
    }
    return await dialog(html) ? PrintWay.dialog : PrintWay.unavailable;
  }

  /// Sends the documents; false when there was no connection at all, so
  /// nothing can have been printed.
  Future<bool> _send(List<Map<String, dynamic>> docs, String role) async {
    final run = _newId();
    var sent = false;
    for (var attempt = 0;; attempt++) {
      final TraySpool b;
      try {
        // It was allowed before, so it answers at once or is not there.
        b = await connect(timeout: const Duration(seconds: 4));
      } catch (_) {
        if (!sent) return false;
        throw const PrintConnectionLost();
      }
      try {
        sent = true;
        await Future.wait([
          for (final (i, d) in docs.indexed)
            b.print(id: '$run-$i', kind: 'receipt', role: role, data: d),
        ]).timeout(const Duration(seconds: 75));
        return true;
      } on PrintException catch (e) {
        if (e is! PrintConnectionLost) {
          // the app TraySpool asks which printer; a built-in one has no
          // question of its own
          if (_builtIn && e.message.contains('no printer was chosen')) {
            throw PrintException(
                tr('Choose a printer for this first, on the Printers page.'));
          }
          rethrow;
        }
        // the ids are the same, so what did print does not print again
        if (attempt > 0) rethrow;
      } on TimeoutException {
        throw const PrintException(
            'The printer has not finished yet. Check it before you print again.');
      }
    }
  }

  static final _random = Random.secure();

  static String _newId() => [
        DateTime.now().millisecondsSinceEpoch.toRadixString(36),
        for (var i = 0; i < 3; i++)
          _random.nextInt(1000000000).toRadixString(36),
      ].join('-');

  static final _documents = RegExp(
      r'<script type="application/json" id="print-documents">(.*?)</script>',
      dotAll: true);

  /// The TraySpool documents a page carries; none for any other page.
  static List<Map<String, dynamic>> documentsOf(String html) {
    final m = _documents.firstMatch(html);
    if (m == null) return [];
    try {
      final v = jsonDecode(m.group(1)!);
      return [
        for (final d in v is List ? v : const [])
          if (d is Map && d['blocks'] is List) Map<String, dynamic>.from(d),
      ];
    } on FormatException {
      return [];
    }
  }

  // Puts each picture in the document. One that cannot be loaded is left out:
  // a receipt without its logo is better than none.
  Future<void> _loadPictures(
      Map<String, dynamic> doc, http.Client? client, Uri? base) async {
    final blocks = doc['blocks'] as List;
    final gone = <Object?>[];
    for (final b in blocks) {
      if (b is! Map || b['type'] != 'image' || b['image'] != null) continue;
      final src = '${b.remove('src') ?? ''}';
      try {
        b['image'] = _pictures[src] ??= await _picture(src, client, base)
            .timeout(const Duration(seconds: 5));
      } catch (_) {
        gone.add(b);
      }
    }
    blocks.removeWhere(gone.contains);
  }

  static Future<String> _picture(
      String src, http.Client? client, Uri? base) async {
    final Uint8List bytes;
    if (src.startsWith('data:')) {
      bytes = Uri.parse(src).data!.contentAsBytes();
    } else {
      final uri = (base ?? Uri.base).resolve(src);
      final res = await (client == null ? http.get(uri) : client.get(uri));
      if (res.statusCode != 200) throw http.ClientException('', uri);
      bytes = res.bodyBytes;
    }
    // Always a PNG no wider than any receipt, whatever the logo's format.
    final buffer = await ui.ImmutableBuffer.fromUint8List(bytes);
    final codec = await ui.instantiateImageCodecWithSize(buffer,
        getTargetSize: (w, h) => w <= 640
            ? ui.TargetImageSize(width: w, height: h)
            : ui.TargetImageSize(width: 640, height: max(1, h * 640 ~/ w)));
    final image = (await codec.getNextFrame()).image;
    final png = await image.toByteData(format: ui.ImageByteFormat.png);
    image.dispose();
    codec.dispose();
    return base64Encode(png!.buffer.asUint8List());
  }
}
