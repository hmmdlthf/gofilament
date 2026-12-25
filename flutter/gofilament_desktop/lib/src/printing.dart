import 'dart:async';
import 'dart:io';

import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:trayspool_core/trayspool_core.dart';

EmbeddedTraySpool? _running;

/// Prints through the TraySpool core this app carries, as [panel]'s site.
/// Needs `trayspool_core.dll` next to the app.
Printing builtInPrinting({
  required Uri panel,
  required String dataDir,
  required String version,
}) {
  Future<EmbeddedTraySpool>? tray;
  // There is one core in the app: the one of the address before makes way.
  Future<EmbeddedTraySpool> start() async {
    final old = _running;
    _running = null;
    await old?.stop();
    return _running =
        EmbeddedTraySpool(dataDir: dataDir, site: panel, version: version);
  }

  return Printing(dialog: (html) => printInBrowser(html, panel))
    ..useBuiltIn(() async {
      final EmbeddedTraySpool t;
      try {
        t = await (tray ??= start());
      } catch (_) {
        tray = null; // the core library is not there
        rethrow;
      }
      final ws = await t.connect();
      return PrintLink(
        messages: ws.where((m) => m is String).cast<String>(),
        send: ws.add,
        close: () => ws.close(),
      );
    });
}

/// Shows a page in the browser with its print dialog open: for what the app
/// cannot print itself.
Future<bool> printInBrowser(String html, Uri panel) async {
  final dir = await Directory.systemTemp.createTemp('print');
  final file = File('${dir.path}${Platform.pathSeparator}print.html');
  // the base first: it must stand before the first address in the page
  await file.writeAsString('<!doctype html><base href="${panel.origin}/">'
      '$html'
      '<script>addEventListener("load", function () { print(); });</script>');
  // it holds a customer's receipt, so it does not stay
  Timer(const Duration(minutes: 2), () {
    dir.delete(recursive: true).ignore();
  });
  return openLink(file.uri.toString());
}

/// A folder of this user for [app]'s own files.
String appDataDir(String app) {
  final env = Platform.environment;
  final sep = Platform.pathSeparator;
  if (Platform.isWindows) {
    final base = env['LOCALAPPDATA'] ?? '${env['USERPROFILE']}\\AppData\\Local';
    return '$base$sep$app';
  }
  if (Platform.isMacOS) {
    return '${env['HOME']}/Library/Application Support/$app';
  }
  return '${env['XDG_DATA_HOME'] ?? '${env['HOME']}/.local/share'}/$app';
}
