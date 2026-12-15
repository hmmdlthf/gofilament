import 'package:flutter/material.dart';
import 'i18n.dart';

import 'api.dart';
import 'components.dart';
import 'account.dart';
import 'controller.dart';
import 'delegation.dart';
import 'login.dart';
import 'responsive.dart';
import 'shell.dart';
import 'theme.dart';

/// A complete admin application for a GoFilament panel.
///
/// ```dart
/// void main() => runApp(GoFilamentAdmin());
/// ```
///
/// Everything shown (brand, colours, navigation, lists, forms, permissions)
/// comes from the panel API. Applications extend it with [pages].
class GoFilamentAdmin extends StatefulWidget {
  const GoFilamentAdmin(
      {super.key,
      this.api,
      this.pages = const [],
      this.controller,
      this.initialSchema,
      this.components = const AdminComponents(),
      this.demoLogin,
      this.demoLogins = const []});

  /// API client; defaults to the panel the page was served from.
  final AdminApi? api;

  /// Extra application pages (for example a point of sale screen).
  final List<AdminPage> pages;

  /// A schema snapshot compiled into the app (the generated `panelSchema`),
  /// so the first frame needs no network. Permissions still come from the
  /// live schema.
  final Map<String, dynamic>? initialSchema;

  /// Custom field, cell and dashboard widget components (the generated
  /// `panelComponents`).
  final AdminComponents components;

  /// Optional demo account button on the sign-in screen (debug builds only
  /// unless [DemoLogin.debugOnly] is false). Keep it out of production apps.
  final DemoLogin? demoLogin;

  /// Several demo accounts, one button each (shown after [demoLogin]), for
  /// a demo with more than one role.
  final List<DemoLogin> demoLogins;

  /// Supply your own controller to drive the app from outside (tests, embedding).
  final AdminController? controller;

  @override
  State<GoFilamentAdmin> createState() => _GoFilamentAdminState();
}

class _GoFilamentAdminState extends State<GoFilamentAdmin>
    with WidgetsBindingObserver {
  late final AdminController _admin = widget.controller ??
      AdminController(
          api: widget.api ?? AdminApi(),
          pages: widget.pages,
          initialSchema: widget.initialSchema,
          components: widget.components);

  @override
  void initState() {
    super.initState();
    // Registered before the MaterialApp's own observer, so a route the
    // platform pushes reaches the shell instead of Navigator.pushNamed,
    // which has no named routes to build (the app draws its screens from
    // shell state, not routes).
    WidgetsBinding.instance.addObserver(this);
    _admin.start();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  /// The browser's URL hash changed from outside the app (back/forward, a
  /// typed hash, a link): move the shell to that screen. Always handled, so
  /// an unknown path never reaches the navigator.
  // An outer WidgetsApp that embeds the admin registers its observer first
  // and handles pushed routes itself; this one is then not asked.
  @override
  Future<bool> didPushRouteInformation(
      RouteInformation routeInformation) async {
    _admin.openLocation(routeInformation.uri.toString());
    return true;
  }

  /// Themes built so far, keyed by what they depend on, so resizing the
  /// window only rebuilds a theme when the layout changes.
  final _themes = <Object, ThemeData>{};

  ThemeData _theme(Brightness brightness, AdminFormFactor formFactor) {
    final style = AdminBrandStyle.fromBrand(_admin.brand);
    final key =
        (_admin.palette, _admin.fontFamily, style, brightness, formFactor);
    if (_themes.length > 12) _themes.clear();
    return _themes[key] ??= buildAdminTheme(_admin.palette, brightness,
        fontFamily: _admin.fontFamily, formFactor: formFactor, style: style);
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: _admin,
      builder: (context, _) => MaterialApp(
        title: _admin.brandName,
        debugShowCheckedModeBanner: false,
        themeMode: _admin.themeMode,
        theme: buildAdminTheme(_admin.palette, Brightness.light,
            fontFamily: _admin.fontFamily),
        darkTheme: buildAdminTheme(_admin.palette, Brightness.dark,
            fontFamily: _admin.fontFamily),
        builder: (context, child) => Theme(
          // the same theme sized for this window: phone, tablet or desktop
          data:
              _theme(Theme.of(context).brightness, AdminFormFactor.of(context)),
          child: Directionality(
              textDirection:
                  _admin.isRtl ? TextDirection.rtl : TextDirection.ltr,
              child: child!),
        ),
        home: switch (_admin.stage) {
          AdminStage.loading => const _Splash(),
          AdminStage.failed => _Failure(
              message: _admin.error ?? tr('Something went wrong'),
              onRetry: _admin.start),
          AdminStage.signedOut => LoginScreen(
              admin: _admin,
              demoLogin: widget.demoLogin,
              demoLogins: widget.demoLogins),
          AdminStage.signedIn => AdminShell(admin: _admin),
          AdminStage.verifyEmail => VerifyEmailScreen(admin: _admin),
          AdminStage.confirmDelegation =>
            DelegationConfirmScreen(admin: _admin),
        },
      ),
    );
  }
}

class _Splash extends StatelessWidget {
  const _Splash();

  @override
  Widget build(BuildContext context) =>
      const Scaffold(body: Center(child: CircularProgressIndicator()));
}

class _Failure extends StatelessWidget {
  const _Failure({required this.message, required this.onRetry});

  final String message;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.cloud_off_outlined,
                    size: 48,
                    color: Theme.of(context).colorScheme.onSurfaceVariant),
                const SizedBox(height: 16),
                Text(message, textAlign: TextAlign.center),
                const SizedBox(height: 20),
                FilledButton.icon(
                    onPressed: onRetry,
                    icon: const Icon(Icons.refresh),
                    label: Text(tr('Try again'))),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
