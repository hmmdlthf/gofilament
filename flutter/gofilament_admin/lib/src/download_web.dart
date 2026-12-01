import 'dart:js_interop';
import 'dart:js_interop_unsafe';
import 'dart:typed_data';

import 'package:web/web.dart' as web;

Future<bool> saveFile(String filename, Uint8List bytes, String mimeType) async {
  final blob = web.Blob([bytes.toJS].toJS, web.BlobPropertyBag(type: mimeType));
  final url = web.URL.createObjectURL(blob);
  final anchor = web.HTMLAnchorElement()
    ..href = url
    ..download = filename
    ..style.display = 'none';
  web.document.body?.append(anchor);
  anchor.click();
  anchor.remove();
  web.URL.revokeObjectURL(url);
  return true;
}

/// Replaces the address bar's URL without loading it (drops a one-time
/// parameter such as the delegation token).
void replaceUrl(String url) => web.window.history.replaceState(null, '', url);

/// Leaves the app for [url] in this tab.
Future<bool> goToUrl(String url) async {
  web.window.location.assign(url);
  return true;
}

/// Opens [url] in a new browser tab.
Future<bool> openUrl(String url) async {
  // With "noopener" the browser returns null even when the tab opened.
  web.window.open(url, '_blank', 'noopener');
  return true;
}

/// Opens the browser's share sheet (Web Share API) where there is one.
Future<bool> shareUrl(String url, {String? text, String? subject}) async {
  final nav = web.window.navigator;
  if (!(nav as JSObject).has('share')) return false;
  try {
    await nav
        .share(web.ShareData(url: url, text: text ?? '', title: subject ?? ''))
        .toDart;
    return true;
  } catch (_) {
    // Cancelled counts as handled: don't also copy.
    return true;
  }
}
