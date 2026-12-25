import 'dart:io';

import 'link.dart';

/// Opens a WebSocket on a computer or phone.
Future<PrintLink> openPrintLink(Uri address) async {
  final ws = await WebSocket.connect('$address');
  return PrintLink(
    messages: ws.where((m) => m is String).cast<String>(),
    send: ws.add,
    close: () => ws.close(),
  );
}

/// There is no print dialog outside a browser.
Future<bool> showPrintDialog(String html) async => false;
