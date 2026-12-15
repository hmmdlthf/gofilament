import 'dart:io';
import 'dart:typed_data';

import 'package:file_picker/file_picker.dart';

/// Native platforms: asks where to save (a save dialog on desktop, the
/// system picker on mobile) and writes the file. Returns false when the user
/// cancels or the platform cannot save.
Future<bool> saveFile(String filename, Uint8List bytes, String mimeType) async {
  try {
    final saved = await FilePicker.saveFile(
        fileName: filename, bytes: bytes, mimeType: mimeType);
    if (saved == null) return false;
    if (saved.scheme != 'file') return true;
    // Make sure a desktop picker's chosen path holds the bytes.
    final file = File(saved.toFilePath());
    if (!await file.exists() || await file.length() != bytes.length) {
      await file.writeAsBytes(bytes, flush: true);
    }
    return true;
  } catch (_) {
    return false;
  }
}

/// Non-web platforms: there is no address bar.
void replaceUrl(String url) {}

/// Non-web platforms: leaving the app for a URL is left to the host app.
Future<bool> goToUrl(String url) async => false;

/// Non-web platforms: opening links is left to the host app (see [openLink]).
Future<bool> openUrl(String url) async => false;

/// Non-web platforms: sharing is left to the host app (see [shareLink]).
Future<bool> shareUrl(String url, {String? text, String? subject}) async =>
    false;
