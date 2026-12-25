import 'dart:async';
import 'dart:js_interop';

import 'package:web/web.dart' as web;

import 'link.dart';

/// Opens a WebSocket in the browser.
Future<PrintLink> openPrintLink(Uri address) {
  final ws = web.WebSocket('$address');
  final opened = Completer<PrintLink>();
  final messages = StreamController<String>();
  ws.onopen = ((web.Event _) {
    if (opened.isCompleted) return;
    opened.complete(PrintLink(
      messages: messages.stream,
      send: (m) => ws.send(m.toJS),
      close: () => ws.close(),
    ));
  }).toJS;
  ws.onmessage = ((web.MessageEvent e) {
    if (e.data.isA<JSString>()) messages.add((e.data as JSString).toDart);
  }).toJS;
  ws.onclose = ((web.Event _) {
    if (!opened.isCompleted) opened.completeError('refused');
    messages.close();
  }).toJS;
  return opened.future;
}

/// Prints a page through a hidden frame: the browser's print dialog, or a
/// kiosk browser's silent printer.
Future<bool> showPrintDialog(String html) async {
  final frame = web.HTMLIFrameElement()
    ..style.position = 'fixed'
    ..style.right = '0'
    ..style.bottom = '0'
    ..style.width = '0'
    ..style.height = '0'
    ..style.border = '0';
  web.document.body?.append(frame);
  frame.srcdoc = html.toJS;
  frame.onload = ((web.Event _) {
    frame.contentWindow?.focus();
    frame.contentWindow?.print();
    Future.delayed(const Duration(seconds: 60), () => frame.remove());
  }).toJS;
  return true;
}
