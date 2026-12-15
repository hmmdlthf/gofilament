// The walkthroughs' view of the admin's navigation: the shell's screen and
// the routes pushed above it (forms, record views), as GoLaravel's
// GuideNavigator.

import 'package:flutter/scheduler.dart';
import 'package:flutter/widgets.dart';
import 'package:golaravel/golaravel.dart';

import '../controller.dart';

/// The admin's [GuideNavigator]: add it to `MaterialApp.navigatorObservers`
/// and give it to `SupportGuide`.
///
/// [path] is the panel's path (`/admin`) followed by the location of the
/// topmost route above the shell that carries an [AdminRouteLocation]
/// (`/resources/<slug>/new`, `/resources/<slug>/<id>`,
/// `/resources/<slug>/<id>/edit`, `/pages/<id>`), or else the shell's
/// screen ([AdminController.location]). Other popups (dialogs, menus,
/// sheets) keep the page's path. [changes] notifies after the frame in
/// which the shell moved or a route was pushed, popped, replaced or
/// removed. [open] opens a path under the panel's path the way a pushed
/// browser location does ([AdminController.openLocation]); the path shown
/// now, any other path, or one the admin has no screen for, changes
/// nothing.
class AdminGuideNavigator extends NavigatorObserver implements GuideNavigator {
  AdminGuideNavigator({required this.admin}) {
    admin.location.addListener(_changed);
  }

  final AdminController admin;

  final _routes = <Route<dynamic>>[];
  final _changes = _Changes();
  bool _scheduled = false;
  bool _disposed = false;

  @override
  String get path {
    for (final r in _routes.reversed) {
      // the first route is the app's home (named `/`): the shell
      if (r.isFirst) break;
      final at = r.settings.arguments;
      if (at is AdminRouteLocation) return '${admin.panelPath}${at.path}';
    }
    return '${admin.panelPath}${admin.location.value}';
  }

  @override
  Listenable get changes => _changes;

  @override
  Future<void> open(String path) async {
    final p = Uri.tryParse(path)?.path ?? path;
    final base = admin.panelPath;
    // another panel's path (or an app route): not a screen of this panel
    if (base.isNotEmpty && p != base && !p.startsWith('$base/')) return;
    // already there (a marked link's own tap got there first): the screen
    // stays as it is
    if (p == this.path) return;
    // the shell strips the panel path itself
    admin.openLocation(p);
  }

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) {
    _routes.add(route);
    _changed();
  }

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) {
    _routes.remove(route);
    _changed();
  }

  @override
  void didRemove(Route<dynamic> route, Route<dynamic>? previousRoute) {
    _routes.remove(route);
    _changed();
  }

  @override
  void didReplace({Route<dynamic>? newRoute, Route<dynamic>? oldRoute}) {
    final i = oldRoute == null ? -1 : _routes.indexOf(oldRoute);
    if (newRoute != null) {
      if (i >= 0) {
        _routes[i] = newRoute;
      } else {
        _routes.add(newRoute);
      }
    } else if (i >= 0) {
      _routes.removeAt(i);
    }
    _changed();
  }

  // Routes and shell moves are reported while the app builds: listeners
  // hear of them once the frame showing the new screen is done.
  void _changed() {
    if (_scheduled || _disposed) return;
    _scheduled = true;
    SchedulerBinding.instance
      ..addPostFrameCallback((_) {
        _scheduled = false;
        if (!_disposed) _changes.ping();
      })
      ..ensureVisualUpdate();
  }

  /// Stops following the shell.
  void dispose() {
    _disposed = true;
    admin.location.removeListener(_changed);
    _changes.dispose();
  }
}

/// A pushed route's location under the panel's path, for walkthroughs:
/// given as the route's `RouteSettings.arguments`. (A route name would do,
/// but the app's navigator reports named routes to the browser, moving its
/// hash off the list's location.)
class AdminRouteLocation {
  const AdminRouteLocation(this.path);

  /// The location, such as `/resources/tickets/new`.
  final String path;

  @override
  String toString() => 'AdminRouteLocation($path)';
}

class _Changes extends ChangeNotifier {
  void ping() => notifyListeners();
}
