import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:golaravel/golaravel.dart';
import 'i18n.dart';

import 'api.dart';
import 'components.dart';
import 'account.dart';
import 'controller.dart';
import 'download_stub.dart' if (dart.library.js_interop) 'download_web.dart'
    as platform;
import 'delegation.dart';
import 'help/guide_bridge.dart';
import 'help/help_chat.dart';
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
    // On the web the page's own loading screen covers the app until there is
    // a screen to show, so [_Splash] is only seen elsewhere and on a retry.
    AppLoading.hold();
    _admin.addListener(_endLoading);
    _admin.start();
    _admin.updates
      // a till opened over the shell is not in the address: the new version
      // opens where the user was
      ..beforeReload = (() => platform
          .replaceUrl('#${_admin.withoutPanelPath(_guideNavigator.path)}'))
      ..start();
  }

  /// Takes the page's loading screen away once the first real screen (the
  /// admin, the sign-in or an error) is drawn.
  void _endLoading() {
    if (_admin.stage == AdminStage.loading) return;
    _admin.removeListener(_endLoading);
    WidgetsBinding.instance
        .addPostFrameCallback((_) => AppLoading.release());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _admin.updates.stop();
    _admin.removeListener(_endLoading);
    _guideNavigator.dispose();
    _guideClient?.close();
    super.dispose();
  }

  // The help chat and walkthroughs sit above the navigator, so they stay
  // over pushed forms and record views. Made once, not in `builder`.
  final _navigatorKey = GlobalKey<NavigatorState>();

  /// The app below the walkthrough overlay; keyed so it moves, state and
  /// all, when that overlay comes or goes.
  final _appKey = GlobalKey();
  late final _guideNavigator = AdminGuideNavigator(admin: _admin);
  late final _navigatorObservers = <NavigatorObserver>[
    _guideNavigator,
    AppUpdateRouteObserver(_admin.updates),
  ];
  GuideClient? _guideClient;

  /// The help button, in an overlay of its own above the navigator (its
  /// tooltip and the chat's text fields need one), while the admin is
  /// signed in to a panel with a help chat.
  late final _helpEntry = OverlayEntry(
    builder: (context) => ListenableBuilder(
      listenable: _admin,
      builder: (context, _) {
        if (_admin.stage != AdminStage.signedIn ||
            _admin.helpChatUrl == null) {
          return const SizedBox.shrink();
        }
        final padding = MediaQuery.paddingOf(context);
        return Stack(children: [
          PositionedDirectional(
            end: 16 +
                (padding.left > padding.right ? padding.left : padding.right),
            bottom: _helpLift(context) + padding.bottom,
            child: HelpButton(help: _admin.help, navigatorKey: _navigatorKey),
          ),
        ]);
      },
    ),
  );

  /// How far above the bottom edge the help button sits. On phones it is
  /// raised above the bottom-end controls every screen may have there: a
  /// full-screen form's Save and Cancel row, the list's New button over its
  /// pagination bar and, in the storefront layout, the bottom navigation
  /// bar. On wide screens it sits in the corner: the list's pagination bar
  /// and form dialogs keep out of its column themselves
  /// ([ResourceListPage], showResourceForm).
  double _helpLift(BuildContext context) {
    final sizes = AdminSizes.of(context);
    if (!sizes.isPhone) return 16;
    // the list's New button: 12 page padding + 60 pagination + 56 button
    const aboveListButton = 140.0;
    // NavigationBar's height
    const bottomNavigation = 80.0;
    return aboveListButton +
        (_admin.layout == 'storefront' ? bottomNavigation : 0);
  }

  /// The guide routes' client for [url]; the same instance while it stays.
  GuideClient _guide(Uri url) {
    final current = _guideClient;
    if (current != null && current.baseUrl == url) return current;
    current?.close();
    final api = _admin.api;
    return _guideClient = GuideClient(
        baseUrl: url, headers: () => api.authHeaders, client: api.httpClient);
  }

  /// [navigator] with the help button over it and, when the panel has
  /// walkthroughs (`support.guide_url`), their overlay over both.
  Widget _withHelp(Widget navigator) {
    final help = _admin.help;
    return ListenableBuilder(
      listenable: help,
      builder: (context, _) {
        final app = Stack(key: _appKey, fit: StackFit.expand, children: [
          navigator,
          Positioned.fill(child: Overlay(initialEntries: [_helpEntry])),
        ]);
        final chat = help.chat, url = _admin.helpGuideUrl;
        if (chat == null || url == null) return app;
        return SupportGuide(
          client: _guide(url),
          chat: chat,
          navigator: _guideNavigator,
          openChat: help.show,
          // the walk's runner reopens the chat when the walk ends
          closeChat: help.hide,
          chatOpen: help.openState,
          child: app,
        );
      },
    );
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
        locale: _materialLocale(_admin.locale),
        supportedLocales: kMaterialSupportedLanguages.map(Locale.new),
        localizationsDelegates: GlobalMaterialLocalizations.delegates,
        navigatorKey: _navigatorKey,
        navigatorObservers: _navigatorObservers,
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
              child: AppUpdateGate(
                  updates: _admin.updates,
                  translate: tr,
                  child: _withHelp(child!))),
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

/// The language Flutter's own parts (calendars, text menus) show in: the
/// panel's, or English when Flutter doesn't have it.
Locale _materialLocale(String code) {
  final language = code.split(RegExp('[-_]')).first;
  return Locale(
      kMaterialSupportedLanguages.contains(language) ? language : 'en');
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
