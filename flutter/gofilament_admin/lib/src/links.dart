import 'package:flutter/widgets.dart';

import 'download_stub.dart' if (dart.library.js_interop) 'download_web.dart'
    as platform;

/// The panel's address, for apps outside a browser. A panel may answer with
/// links and pictures of its own host as paths (`/files/logo.png`); a browser
/// completes them with the page's address, and other apps with this one.
Uri? linkBase;

/// [url] with [linkBase] when it is only a path.
String absoluteLink(String url) => linkBase?.resolve(url).toString() ?? url;

/// Opens a URL from a link action. Returns false when the platform cannot
/// open it (the list then copies the link instead).
typedef LinkOpener = Future<bool> Function(String url);

/// The opener used by link actions. Web opens a new tab; host apps on other
/// platforms (or tests) can replace it, e.g. with url_launcher.
LinkOpener openLink = platform.openUrl;

/// Shares a link (with an optional message and subject) through the
/// platform's share sheet. Returns false when there is none (the caller
/// then copies the link instead).
typedef LinkSharer = Future<bool> Function(String url,
    {String? text, String? subject});

/// The sharer used by share widgets. Web uses the browser's share sheet
/// where it has one; host apps on other platforms (or tests) can replace it,
/// e.g. with share_plus:
///
/// ```dart
/// shareLink = (url, {text, subject}) async {
///   await SharePlus.instance.share(ShareParams(
///       text: text == null ? url : '$text $url', subject: subject));
///   return true;
/// };
/// ```
LinkSharer shareLink = platform.shareUrl;

/// Calls [onReturn] once, the next time the app comes back to the
/// foreground (on the web: the tab is shown again), e.g. after a link opened
/// a gateway's onboarding in the browser. Returns a function that cancels
/// it.
VoidCallback whenAppResumes(VoidCallback onReturn) {
  late final AppLifecycleListener listener;
  var left = false, done = false;
  void finish() {
    if (done) return;
    done = true;
    listener.dispose();
  }

  listener = AppLifecycleListener(
    onHide: () => left = true,
    onPause: () => left = true,
    onInactive: () => left = true,
    onResume: () {
      // Only once the user actually left for the link.
      if (!left) return;
      finish();
      onReturn();
    },
  );
  return finish;
}
