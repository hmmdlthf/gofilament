import 'dart:async';
import 'dart:convert';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:golaravel/golaravel.dart'
    show
        AppUpdateController,
        OfflineAnswers,
        OfflineStore,
        connectionRestored;
import 'package:http/http.dart' as http;

import 'api.dart';
import 'download_stub.dart' if (dart.library.js_interop) 'download_web.dart'
    as platform;
import 'help/help_chat.dart';
import 'i18n.dart';
import 'components.dart';
import 'links.dart';
import 'season.dart';
import 'theme.dart';

/// Where the app is in its start-up sequence.
enum AdminStage {
  loading,
  signedOut,
  signedIn,
  failed,

  /// Signed in, but the email address must be verified first.
  verifyEmail,

  /// An access link was opened: the delegate confirms before acting in the
  /// account (see [AdminController.delegation]).
  confirmDelegation,
}

/// A custom page an application adds to the panel (for example a POS screen).
class AdminPage {
  const AdminPage({
    required this.id,
    required this.label,
    required this.builder,
    this.icon = Icons.widgets_outlined,
    this.group = '',
    this.fullscreen = false,
    this.visible,
    this.serverControlled = false,
  });

  /// Unique id, also used in navigation state.
  final String id;
  final String label;
  final IconData icon;

  /// Navigation group the page appears in ('' = top, with the dashboard).
  final String group;

  /// Fullscreen pages take the whole window: no sidebar and no top bar.
  final bool fullscreen;

  /// Hide the page for some users (receives the signed-in user payload).
  final bool Function(Map<String, dynamic> user)? visible;

  /// Pages declared in Go (filament.FlutterPage, see the generated
  /// `panelPages`) are shown only when the live schema lists them in
  /// `client_pages`: the server decides who may open them.
  final bool serverControlled;

  final Widget Function(BuildContext context, AdminController admin) builder;
}

/// Holds the panel state: brand, theme, session and schema.
class AdminController extends ChangeNotifier {
  AdminController(
      {required this.api,
      this.pages = const [],
      this.initialSchema,
      this.components = const AdminComponents(),
      this.appVersion,
      AppUpdateController? updates,
      OfflineStore? deviceStore})
      : _updates = updates,
        _deviceStore = deviceStore {
    api.onUnauthorized = _sessionRejected;
    api.onWrite = _written;
  }

  final AdminApi api;
  final List<AdminPage> pages;

  /// The version of an installed app, such as 1.2.0, for [updates]. Left out,
  /// it is `--dart-define=APP_VERSION`; a browser build knows its own. 0.0.0
  /// is a build without a version: it is never told to update.
  final String? appVersion;

  /// Custom field, cell and dashboard widget components by name (the
  /// generated `panelComponents`).
  final AdminComponents components;

  /// A schema snapshot compiled into the app (the generated `panelSchema`).
  /// It draws the brand and the shell at start-up without waiting for the
  /// network. It holds no permissions: until the live schema arrives nothing
  /// can be created, edited or run, and the live schema replaces it.
  final Map<String, dynamic>? initialSchema;

  /// What is chosen above the dashboard, by the filter's name. It stays while
  /// people go to another screen and come back.
  final Map<String, String> dashboardChoices = {};

  /// False while the shell is drawn from [initialSchema].
  bool get schemaIsLive => schema.isNotEmpty && schema['snapshot'] != true;

  /// The URL fragment the app was opened with (for example
  /// `/resources/products/12`). Captured at start-up, before sign-in, so a deep
  /// link survives the login screen.
  String initialLocation = Uri.base.fragment;

  /// Set by the admin shell while it is shown: opens a panel URL in place.
  void Function(String url)? _opener;

  /// Opens a screen of the panel from an app page, as a search result or a
  /// workflow-map task does: `<panel>/resources/<slug>[/<id>|/new]`,
  /// `<panel>/<slug>/<id>`, `<panel>/pages/<id>` or `<panel>/maps/<id>`
  /// (query parameters filter a list). Returns false when no shell is
  /// shown (e.g. a page opened full screen on its own).
  bool open(String url) {
    final opener = _opener;
    if (opener == null) return false;
    opener(url);
    return true;
  }

  /// A location the platform pushed while the app runs (on the web: the URL
  /// hash changed through back/forward, a typed hash or a link), such as
  /// `/resources/products/12`. The shown shell moves to that screen; an
  /// unknown path leaves it where it is. Before the shell is shown the
  /// location is kept, as a start-up deep link is, for after sign-in.
  void openLocation(String location) {
    final opener = _locationOpener;
    if (opener != null) {
      opener(location);
      return;
    }
    initialLocation = Uri.tryParse(location)?.path ?? location;
  }

  /// Set by the shell while it is shown: handles [openLocation].
  void Function(String location)? _locationOpener;

  /// Used by the shell: [openLocation] goes to [opener] while it is shown.
  // ignore: use_setters_to_change_properties
  void attachLocationOpener(void Function(String location)? opener) =>
      _locationOpener = opener;

  /// The panel's path (`schema['path']`, e.g. `/admin`) without a trailing
  /// slash; empty when the panel sits at the root.
  String get panelPath {
    var base = '${schema['path'] ?? ''}';
    while (base.endsWith('/')) {
      base = base.substring(0, base.length - 1);
    }
    return base;
  }

  /// [path] without [panelPath] in front, matched as whole segments.
  String withoutPanelPath(String path) {
    final base = panelPath;
    if (base.isNotEmpty && (path == base || path.startsWith('$base/'))) {
      return path.substring(base.length);
    }
    return path;
  }

  final _location = ValueNotifier<String>('/');

  /// The screen the shell shows, as it publishes it to the address bar:
  /// `/`, `/resources/<slug>`, `/pages/<id>` or `/maps/<id>` (list-level;
  /// routes pushed above the shell are not included).
  ValueListenable<String> get location => _location;

  /// Used by the shell: the screen it now shows.
  // ignore: use_setters_to_change_properties
  void showLocation(String location) => _location.value = location;

  /// Used by the shell: `open` goes to [opener] while it is shown.
  // ignore: use_setters_to_change_properties
  void attachOpener(void Function(String url)? opener) => _opener = opener;

  AdminStage stage = AdminStage.loading;
  String? error;

  Map<String, dynamic> boot = const {};
  Map<String, dynamic> schema = const {};
  AdminPalette palette = const AdminPalette({});
  ThemeMode themeMode = ThemeMode.system;

  /// The user's own choice, for when the panel does not fix the mode.
  ThemeMode _chosenMode = ThemeMode.system;

  /// The user's desktop sidebar choice ('expanded', 'icons' or 'hidden'),
  /// remembered on this device; null until chosen (the panel's default).
  String? sidebarChoice;

  /// The sidebar groups and folders this device's user left open
  /// (`Shop`, `Shop/Themes`).
  Set<String> navOpen = {};

  /// How often a record was changed through this app. A screen in a tab that
  /// was left compares it when it is opened again, to know that it is old.
  int get writes => written.value;
  set writes(int n) => written.value = n;

  /// [writes], for the page beside the one that changed something.
  final written = ValueNotifier<int>(0);

  /// The open tabs this device kept (Go: Panel.BrowserTabs), as the shell
  /// wrote them.
  String? savedTabs;

  /// Used by the shell: keeps the open tabs on this device.
  void saveTabs(String tabs) {
    if (tabs == savedTabs) return;
    savedTabs = tabs;
    api.writePreference('browser_tabs', tabs).catchError((_) {});
  }

  // ------------------------------------------------------------ derived

  /// Whether open pages stay open in tabs (Go: Panel.BrowserTabs), and how
  /// many at most.
  bool get hasBrowserTabs =>
      schema['browser_tabs'] is Map && layout != 'storefront';

  /// Whether record pages open beside the menu on desktops (Go:
  /// Panel.PagesInLayout), as they do in a panel with tabs.
  bool get pagesInLayout =>
      hasBrowserTabs ||
      (schema['pages_in_layout'] == true && layout != 'storefront');

  /// Whether two tabs can be shown side by side.
  bool get splitsBrowserTabs {
    final t = schema['browser_tabs'];
    return hasBrowserTabs && t is Map && t['split'] != false;
  }

  int get maxBrowserTabs {
    final t = schema['browser_tabs'];
    final max = t is Map ? t['max'] : null;
    return max is num && max > 0 ? max.toInt() : 20;
  }

  Map<String, dynamic> get brand {
    final b = (schema['brand'] ?? boot['brand'] ?? initialSchema?['brand']);
    return b is Map ? Map<String, dynamic>.from(b) : const {};
  }

  String get brandName =>
      '${brand['name'] ?? schema['brand_name'] ?? boot['brand_name'] ?? initialSchema?['brand_name'] ?? 'Admin'}';

  String? get fontFamily {
    final t = schema['theme'] ?? boot['theme'] ?? initialSchema?['theme'];
    final f = t is Map ? t['font_family'] : null;
    return f is String && f.isNotEmpty ? f : null;
  }

  Map<String, dynamic> get user => api.user ?? const {};

  List<Map<String, dynamic>> get resources => _maps(schema['resources']);

  Map<String, dynamic>? resource(String slug) {
    for (final r in resources) {
      if (r['slug'] == slug) return r;
    }
    return null;
  }

  Map<String, dynamic> resourceMeta(String slug) {
    final all = schema['resource_meta'];
    final m = all is Map ? all[slug] : null;
    return m is Map ? Map<String, dynamic>.from(m) : const {};
  }

  /// Whether [page] is shown to the signed-in user.
  bool canOpenPage(AdminPage page) {
    if (page.visible != null && !page.visible!(user)) return false;
    if (!page.serverControlled) return true;
    final listed = schema['client_pages'];
    return schema['snapshot'] != true &&
        listed is List &&
        listed.any((p) => p is Map && p['id'] == page.id);
  }

  /// The name of an app page in the panel's language: from the app's strings,
  /// else as the server names the page (`client_pages`), which translates it.
  String pageLabel(AdminPage page) => _pageText(page, 'label', page.label);

  /// The menu group of an app page, in the panel's language.
  String pageGroup(AdminPage page) => _pageText(page, 'group', page.group);

  String _pageText(AdminPage page, String key, String own) {
    final words = tr(own);
    if (own.isEmpty || words != own || locale.startsWith('en')) return words;
    final listed = schema['client_pages'];
    if (listed is List) {
      for (final p in listed) {
        if (p is Map && p['id'] == page.id && '${p[key] ?? ''}' != '') {
          return '${p[key]}';
        }
      }
    }
    return own;
  }

  /// The page the panel opens on instead of a dashboard (schema
  /// `start_page`, `Panel.StartPage` in Go), when the user may open it. A
  /// full-screen page can't be one: it opens over the shell.
  AdminPage? get startPage {
    final id = schema['start_page'];
    for (final p in pages) {
      if (p.id == id && !p.fullscreen && canOpenPage(p)) return p;
    }
    return null;
  }

  /// Where the panel serves the help chat (schema `support.chat_url`),
  /// resolved against the server; null when the panel has none.
  Uri? get helpChatUrl => _supportUrl('chat_url');

  /// Where the panel serves walkthroughs (schema `support.guide_url`),
  /// resolved against the server; null when walkthroughs are off.
  Uri? get helpGuideUrl => _supportUrl('guide_url');

  /// What a new help chat says (schema `support.chat`): `title`, `hello`,
  /// `intro` and `suggestions`, each only when the panel sets it.
  Map<String, dynamic> get helpChatWords {
    final s = schema['support'];
    final chat = s is Map ? s['chat'] : null;
    return chat is Map ? chat.cast<String, dynamic>() : const {};
  }

  Uri? _supportUrl(String key) {
    final s = schema['support'];
    final v = s is Map ? s[key] : null;
    final url = v is String && v.isNotEmpty ? Uri.tryParse(v) : null;
    return url == null ? null : Uri.parse(api.baseUrl).resolveUri(url);
  }

  AppUpdateController? _updates;

  /// Whether a newer version of this app is out. [GoFilamentAdmin] asks the
  /// panel (`api/version`) and shows the message.
  ///
  /// A page with work that a reload would lose keeps the message back with
  /// `updates.hold()` until it is saved; open dialogs do so by themselves.
  AppUpdateController get updates => _updates ??= AppUpdateController(
        url: Uri.parse('${api.baseUrl}/api/version'),
        version: appVersion == '0.0.0' ? '' : appVersion,
        client: api.httpClient,
        // the panel's middleware may choose by tenant
        headers: () async => api.authHeaders,
        openUrl: (url) => openLink(url),
      );

  /// The decoration the panel wears for some days, such as snow at Christmas
  /// (schema `season`, `Panel.SeasonalLook` in Go).
  late final SeasonController season = SeasonController(api);

  /// Whether the panel can have a seasonal look at all.
  bool get hasSeasons => schema.containsKey('season');

  HelpController? _help;

  /// The help chat: its window, client and conversation, one per signed-in
  /// user and tenant. Made on first use.
  HelpController get help => _help ??= HelpController(admin: this);

  @override
  void dispose() {
    _stopReconnecting();
    _help?.dispose();
    _updates?.dispose();
    season.dispose();
    _location.dispose();
    written.dispose();
    super.dispose();
  }

  /// The workflow maps the signed-in user can see (schema `workflow_maps`).
  List<Map<String, dynamic>> get workflowMaps => _maps(schema['workflow_maps']);

  Map<String, dynamic>? workflowMap(String id) {
    for (final m in workflowMaps) {
      if (m['id'] == id) return m;
    }
    return null;
  }

  bool can(String slug, String ability) {
    final a = resourceMeta(slug)['abilities'];
    return a is Map && a[ability] == true;
  }

  /// A mutable deep copy (the snapshot is a const literal).
  static dynamic _copy(dynamic v) => switch (v) {
        Map m => <String, dynamic>{
            for (final e in m.entries) '${e.key}': _copy(e.value)
          },
        List l => [for (final e in l) _copy(e)],
        _ => v,
      };

  static List<Map<String, dynamic>> _maps(dynamic v) => v is List
      ? v.whereType<Map>().map((m) => Map<String, dynamic>.from(m)).toList()
      : const [];

  // ------------------------------------------------------------ lifecycle

  /// The delegated session in use, or waiting to be confirmed: who acts,
  /// for whom, with which role and until when. Null otherwise.
  Map<String, dynamic>? get delegation => api.delegation;

  /// Where an ended delegated session goes; tests replace it.
  Future<bool> Function(String url) leaveTo = platform.goToUrl;

  /// The token of an access link this page was opened with
  /// (`?delegation=…`), taken off the address bar once read.
  static String? _linkToken() {
    final u = Uri.base;
    final t = u.queryParameters['delegation'];
    if (t == null || t.isEmpty) return null;
    final q = Map.of(u.queryParameters)..remove('delegation');
    platform.replaceUrl('${u.path}'
        '${q.isEmpty ? '' : '?${Uri(queryParameters: q).query}'}'
        '${u.hasFragment ? '#${u.fragment}' : ''}');
    return t;
  }

  /// The access link token to use instead of the address bar (tests).
  String? delegationLink;

  // ------------------------------------------------------------ offline

  OfflineStore? _deviceStore;
  bool _keeps = false;
  Timer? _reconnect;
  StreamSubscription<void>? _online;

  /// Where app pages keep what must outlive a sign-out, such as sales the
  /// server has not got yet. Null when the panel does not work offline (Go:
  /// Panel.Offline).
  OfflineStore? get offlineStore => _keeps
      ? (_deviceStore ??= OfflineStore('gofilament')).under('${api.storageKey}/')
      : null;

  /// Where app pages keep copies of what the signed-in user may see. It is
  /// emptied when they sign out. Null as [offlineStore] is.
  OfflineStore? get userStore => offlineStore?.under('user/');

  /// True while the panel is drawn from what this device kept, because the
  /// server could not be reached. It keeps trying, and becomes false once
  /// the server has answered.
  bool get isOffline => offlineSince != null;

  /// When the server last described the panel; null when not [isOffline].
  DateTime? offlineSince;

  /// [ask], or its last answer when the server can't be reached.
  Future<Map<String, dynamic>> _ask(
      String name, Future<Map<String, dynamic>> Function() ask) async {
    final store = userStore;
    if (store == null) return ask();
    if (isOffline) {
      // it was tried a moment ago
      final kept = await store.lastAnswer(name);
      if (kept != null) return kept.data;
    }
    final answer = await store.lastKnown(name, () async {
      final data = await ask();
      // the sign-in page of a hotel or a mobile network is an answer too
      if (data.isEmpty) throw http.ClientException('Not the panel');
      return data;
    }, unreachable: AdminApi.unreachable);
    if (answer.isOld) _wentOffline(answer.at);
    return answer.data;
  }

  Future<Map<String, dynamic>> _boot() async {
    final b = await _ask('boot', api.boot);
    final keeps = b['offline'] == true;
    if (keeps != _keeps && !isOffline) {
      if (!keeps) await _forget();
      _keeps = keeps;
      await api.writePreference('offline', keeps ? '1' : '');
      if (keeps) await _ask('boot', () async => b);
    }
    return b;
  }

  String get _schemaName =>
      'schema/${api.user?['id'] ?? ''}/${api.tenant ?? ''}/${api.locale ?? ''}';

  void _wentOffline(DateTime since) {
    offlineSince = since;
    _reconnect ??=
        Timer.periodic(const Duration(seconds: 15), (_) => reconnect());
    _online ??= connectionRestored.listen((_) => reconnect());
  }

  void _stopReconnecting() {
    offlineSince = null;
    _reconnect?.cancel();
    _online?.cancel();
    _reconnect = null;
    _online = null;
  }

  bool _reconnecting = false;

  /// Asks the server again while [isOffline]. Returns whether it answered.
  Future<bool> reconnect() async {
    if (!isOffline || _reconnecting) return !isOffline;
    _reconnecting = true;
    try {
      final b = await api.boot().timeout(const Duration(seconds: 8));
      if (b.isEmpty || !isOffline) return !isOffline;
      _stopReconnecting();
      boot = await _ask('boot', () async => b);
      _applyTheme(boot);
      _applyStrings(boot);
      if (stage == AdminStage.signedIn) {
        await _loadSchema();
      } else {
        notifyListeners();
      }
      return !isOffline;
    } catch (_) {
      return false;
    } finally {
      _reconnecting = false;
    }
  }

  /// Removes what was kept for the user.
  Future<void> _forget() async {
    try {
      await userStore?.clear();
    } catch (_) {}
  }

  /// Loads the brand, restores a stored session and, when signed in, the schema.
  Future<void> start() async {
    _stopReconnecting();
    stage = AdminStage.loading;
    error = null;
    notifyListeners();
    final link = delegationLink ?? _linkToken();
    delegationLink = null;
    try {
      if (link != null) {
        boot = await api.boot();
        _applyTheme(boot);
        _applyStrings(boot);
        try {
          await api.startDelegation(link, keep: false);
          stage = AdminStage.confirmDelegation;
        } on ApiException {
          error =
              tr('This access link is no longer valid. Ask for access again.');
          stage = AdminStage.signedOut;
        }
        notifyListeners();
        return;
      }
      final saved = await api.readPreference('theme');
      if (saved == 'dark') _chosenMode = ThemeMode.dark;
      if (saved == 'light') _chosenMode = ThemeMode.light;
      themeMode = _chosenMode;
      final savedSidebar = await api.readPreference('sidebar_mode');
      if (sidebarModes.contains(savedSidebar)) sidebarChoice = savedSidebar;
      navOpen = _savedNavOpen(await api.readPreference('nav_open'));
      savedTabs = await api.readPreference('browser_tabs');
      final savedTenant = await api.readPreference('tenant');
      if (savedTenant != null && savedTenant.isNotEmpty) {
        api.tenant = savedTenant;
      }
      final savedLocale = await api.readPreference('locale');
      if (savedLocale != null && savedLocale.isNotEmpty) {
        api.locale = savedLocale;
      }

      _keeps = await api.readPreference('offline') == '1';

      final seed = initialSchema;
      var restored = false;
      if (seed != null) {
        _applyTheme(seed);
        restored = await api.restore();
        if (restored) {
          // Draw the shell now; the live schema below replaces the snapshot.
          schema = _copy(seed) as Map<String, dynamic>;
          stage = AdminStage.signedIn;
          notifyListeners();
        }
      }

      boot = await _boot();
      _applyTheme(boot);
      _applyStrings(boot);

      if (isOffline) {
        if (await api.restore(evenExpired: true) &&
            await userStore?.lastAnswer(_schemaName) != null) {
          await _loadSchema();
          return;
        }
        // nobody to show the panel to, and nobody can sign in now
        _stopReconnecting();
        throw http.ClientException('No server');
      }
      if (await api.restoreDelegation()) {
        await _loadSchema();
        return;
      }
      if (restored || await api.restore()) {
        await _loadSchema();
        return;
      }
      if (sharesSession && await api.adoptSession()) {
        // signed in outside the app (social, email link, the storefront)
        await _loadSchema();
        return;
      }
      stage = AdminStage.signedOut;
    } on ApiException catch (e) {
      error = e.message;
      stage = AdminStage.failed;
    } catch (_) {
      error = tr(
          'Could not reach the server. Check your connection and try again.');
      stage = AdminStage.failed;
    }
    notifyListeners();
  }

  Future<void> _loadSchema() async {
    try {
      schema = await _ask(_schemaName, api.schema);
      _applyTheme(schema);
      season.useSchema(schema['season']);
      stage = AdminStage.signedIn;
      if (verificationPolicy == 'soft') unawaited(_checkEmailVerified());
    } on ApiException catch (e) {
      if (e.isUnauthorized) {
        stage = AdminStage.signedOut;
      } else if (e.isEmailUnverified) {
        stage = AdminStage.verifyEmail;
      } else {
        error = e.message;
        stage = AdminStage.failed;
      }
    }
    notifyListeners();
  }

  void _applyStrings(Map<String, dynamic> source) {
    final t = source['ui_translations'];
    if (t is Map) {
      AdminStrings.use(t.map((k, v) => MapEntry('$k', '$v')));
    }
  }

  void _applyTheme(Map<String, dynamic> source) {
    final theme = source['theme'];
    if (theme is Map && theme['colors'] is Map) {
      palette = AdminPalette.fromJson(theme['colors']);
    }
    unawaited(_loadHeadingFont());
    unawaited(_loadFontFiles());
    themeMode = switch (brand['theme_mode']) {
      'dark' => ThemeMode.dark,
      'light' => ThemeMode.light,
      _ => _chosenMode,
    };
  }

  /// How clients draw the panel: 'admin' (sidebar) or 'storefront' (a
  /// shop header, bottom navigation on phones and a footer).
  String get layout => '${schema['layout'] ?? boot['layout'] ?? 'admin'}';

  /// The storefront layout's links (home_url, search_url, cart_url,
  /// cart_count, links, footer_links, footer_text, announcement).
  Map<String, dynamic> get storefront {
    final s = schema['storefront'] ?? boot['storefront'];
    return s is Map ? Map<String, dynamic>.from(s) : const {};
  }

  /// How the server signs people in: password, code (channels), social
  /// providers, the verification policy and whether the browser session is
  /// shared with the site around the panel.
  Map<String, dynamic> get signInOptions {
    final a = boot['auth'];
    final f = a is Map ? a['sign_in'] : null;
    return f is Map ? Map<String, dynamic>.from(f) : const {};
  }

  /// Whether the panel takes passwords (false: codes or social only).
  bool get passwordSignIn => signInOptions['password'] != false;

  /// The channels a sign-in code can be sent on ('email', 'sms',
  /// 'whatsapp'); empty when code sign-in is off.
  List<String> get codeChannels {
    if (signInOptions['code'] != true) return const [];
    final c = signInOptions['channels'];
    return c is List ? [for (final v in c) '$v'] : const [];
  }

  /// Whether a code sign-in can create an account.
  bool get codeSignUp => signInOptions['code_signup'] == true;

  /// The social sign-in providers ({name, label, url, web, native}).
  List<Map<String, dynamic>> get socialProviders {
    final s = signInOptions['social'];
    return s is List
        ? [
            for (final p in s)
              if (p is Map) Map<String, dynamic>.from(p)
          ]
        : const [];
  }

  /// 'required', 'soft' or 'off'.
  String get verificationPolicy =>
      '${signInOptions['verification'] ?? 'required'}';

  /// Whether verification emails carry a code to type in.
  bool get verifyByCode => signInOptions['verify_code'] == true;

  bool get sharesSession => signInOptions['share_session'] == true;

  /// False while a soft-verification user has not verified their email
  /// (the shell shows a banner).
  bool emailVerified = true;

  Future<void> _checkEmailVerified() async {
    try {
      final me = await api.me();
      final v = me['email_verified'] != false;
      if (v != emailVerified) {
        emailVerified = v;
        notifyListeners();
      }
    } catch (_) {}
  }

  /// Verifies the email address with a code; refreshes the panel.
  Future<void> verifyEmailCode(String code) async {
    await api.verifyEmailCode(code);
    emailVerified = true;
    await _loadSchema();
  }

  /// The local path the app was opened to come back to after signing in
  /// (`?return_to=/shop/checkout`), or null.
  String? get returnTo {
    final v = Uri.base.queryParameters['return_to'] ?? '';
    if (!v.startsWith('/') || v.startsWith('//') || v.contains('\\')) {
      return null;
    }
    return v;
  }

  /// After any sign-in: share the browser session and go back where the
  /// person came from.
  Future<void> _signedIn() async {
    if (sharesSession) await api.shareSession();
    await _loadSchema();
    final back = returnTo;
    if (stage == AdminStage.signedIn && back != null) {
      await leaveTo(back);
    }
  }

  /// Sends a sign-in code; returns the server's reply (masked, retry_at).
  Future<Map<String, dynamic>> sendSignInCode(String channel, String address) =>
      api.sendSignInCode(channel, address);

  /// Signs in with a code. Returns a two-factor challenge id or null.
  Future<String?> loginWithCode(String channel, String address, String code,
      {String? name}) async {
    final challenge =
        await api.loginWithCode(channel, address, code, name: name);
    if (challenge != null) return challenge;
    await _signedIn();
    return null;
  }

  /// Signs in with an ID token from a native Google/Apple SDK.
  Future<String?> loginWithIdToken(String provider, String idToken,
      {String? nonce}) async {
    final challenge =
        await api.loginWithIdToken(provider, idToken, nonce: nonce);
    if (challenge != null) return challenge;
    await _signedIn();
    return null;
  }

  /// Starts a social sign-in in the browser (web: the whole page goes to
  /// the provider and comes back signed in).
  Future<void> socialSignIn(Map<String, dynamic> provider) async {
    var url = '${provider['url'] ?? ''}';
    if (url.isEmpty) return;
    final back = returnTo;
    if (back != null) url += '?return_to=${Uri.encodeQueryComponent(back)}';
    await leaveTo(url);
  }

  final Set<String> _loadedFonts = {};

  /// Loads the brand's heading font file (brand heading_font_url) under
  /// its family name (heading_font), once: web apps can't use the device's
  /// fonts, so a font the theme names must be loaded.
  Future<void> _loadHeadingFont() async {
    final family = '${brand['heading_font'] ?? ''}';
    final url = '${brand['heading_font_url'] ?? ''}';
    if (family.isEmpty || url.isEmpty || !_loadedFonts.add('$family|$url')) {
      return;
    }
    final bytes = await api.fetchBytes(url);
    if (bytes == null) return; // not again: a missing file stays missing
    try {
      await (FontLoader(family)
            ..addFont(Future.value(ByteData.sublistView(bytes))))
          .load();
      notifyListeners();
    } catch (_) {}
  }

  /// Loads the brand's font files (`font_files`: family to the files of its
  /// weights). Until they are here, and when they can't be loaded, text shows
  /// in the default font.
  Future<void> _loadFontFiles() async {
    final all = brand['font_files'];
    if (all is! Map) return;
    var loaded = false;
    for (final e in all.entries) {
      final family = '${e.key}';
      final urls = [
        if (e.value is List)
          for (final url in e.value as List) '$url'
      ];
      if (urls.isEmpty || !_loadedFonts.add('$family|${urls.join('|')}')) {
        continue;
      }
      final files = await Future.wait(
          [for (final url in urls) api.fetchBytes(url)]);
      final loader = FontLoader(family);
      var any = false;
      for (final bytes in files) {
        if (bytes == null) continue;
        any = true;
        loader.addFont(Future.value(ByteData.sublistView(bytes)));
      }
      if (!any) continue;
      try {
        await loader.load();
        loaded = true;
      } catch (_) {}
    }
    if (loaded) notifyListeners();
  }

  /// Signs in. Throws [ApiException] with a message for the login form.
  /// Returns a challenge id when a two-factor code is needed next
  /// ([loginTwoFactor]).
  Future<String?> login(String username, String password,
      {bool remember = false}) async {
    final challenge = await api.login(username, password, remember: remember);
    if (challenge != null) return challenge;
    await _signedIn();
    return null;
  }

  /// Creates an account and signs it in.
  Future<void> register(
      String name, String email, String password, String confirmation) async {
    await api.register(name, email, password, confirmation);
    await _signedIn();
  }

  /// Finishes a two-factor sign-in.
  Future<void> loginTwoFactor(String challenge, String code) async {
    await api.loginTwoFactor(challenge, code);
    await _signedIn();
  }

  /// The panel's language and text direction (from the server).
  String get locale => '${schema['locale'] ?? boot['locale'] ?? 'en'}';
  bool get isRtl =>
      '${schema['direction'] ?? boot['direction'] ?? 'ltr'}' == 'rtl';

  /// The languages the panel offers (code -> label); empty when only one.
  Map<String, String> get languages {
    final codes = boot['supported_locales'];
    if (codes is! List || codes.length < 2) return const {};
    final labels = boot['locale_labels'];
    return {
      for (final c in codes)
        '$c': labels is Map && labels['$c'] != null ? '${labels['$c']}' : '$c',
    };
  }

  /// Whether the panel has tenants, and the one in use.
  bool get hasTenancy => schema['tenancy'] == true;
  String get currentTenant => '${schema['tenant'] ?? ''}';

  /// Switches tenant (remembered on this device) and reloads the panel.
  Future<void> switchTenant(String key) async {
    await api.switchTenant(key);
    await api.writePreference('tenant', key);
    await _loadSchema();
  }

  /// Switches the panel's language (remembered on this device).
  Future<void> setLanguage(String code) async {
    api.locale = code;
    await api.writePreference('locale', code);
    if (stage == AdminStage.signedIn) {
      // the server may keep it with the person; the panel doesn't wait on it
      try {
        await api.switchLocale(code);
      } on ApiException {
        // it stays this device's choice
      }
    }
    boot = await api.boot();
    _applyTheme(boot);
    _applyStrings(boot);
    if (stage == AdminStage.signedIn) {
      await _loadSchema();
    } else {
      notifyListeners();
    }
  }

  /// Which account screens the server offers (profile, update_profile,
  /// password, password_reset, two_factor, recovery_codes).
  Map<String, dynamic> get accountFeatures {
    final a = boot['auth'];
    final f = a is Map ? a['accounts'] : null;
    return f is Map ? Map<String, dynamic>.from(f) : const {};
  }

  /// Whether the account screen has anything to show.
  bool get hasAccountScreen =>
      accountFeatures['profile'] == true ||
      accountFeatures['password'] == true ||
      accountFeatures['two_factor'] == true;

  /// The delegate confirmed the access link: work in the account.
  Future<void> confirmDelegation() async {
    await api.keepDelegation();
    await _loadSchema();
  }

  /// Ends a delegated session (or turns down an access link) and goes back
  /// where the delegate came from.
  Future<void> endDelegation() async {
    final next = await api.endDelegation();
    schema = const {};
    stage = AdminStage.signedOut;
    notifyListeners();
    if (next != null && next.isNotEmpty) await leaveTo(next);
  }

  Future<void> logout() async {
    if (api.isDelegated) return endDelegation();
    await _forget();
    await api.logout();
    emailVerified = true;
    schema = const {};
    stage = AdminStage.signedOut;
    notifyListeners();
  }

  /// Reloads navigation, permissions and dashboard after something changed.
  Future<void> refresh() => _loadSchema();

  /// Like [refresh], for a page that is open: the panel stays as it is when
  /// the server can't be reached.
  Future<void> reload() => _reload();

  /// After a change to a resource that can change the panel around it
  /// (Resource.RefreshesPanel), such as its theme.
  void _written(String slug) {
    written.value++;
    if (resourceMeta(slug)['refreshes_panel'] == true) unawaited(_reload());
  }

  /// Like [refresh], but keeps the panel as it is when the server can't be
  /// reached.
  Future<void> _reload() async {
    try {
      final next = await api.schema();
      if (stage != AdminStage.signedIn) return;
      schema = next;
      _applyTheme(schema);
      season.useSchema(schema['season']);
      notifyListeners();
    } catch (_) {}
  }

  void _sessionRejected() {
    unawaited(_forget());
    schema = const {};
    stage = AdminStage.signedOut;
    notifyListeners();
  }

  void toggleTheme(Brightness current) => setThemeMode(
      current == Brightness.dark ? ThemeMode.light : ThemeMode.dark);

  /// Light, dark or the device's setting (remembered on this device).
  void setThemeMode(ThemeMode mode) {
    themeMode = _chosenMode = mode;
    api.writePreference(
        'theme',
        switch (mode) {
          ThemeMode.dark => 'dark',
          ThemeMode.light => 'light',
          ThemeMode.system => 'system',
        });
    notifyListeners();
  }

  /// Whether the panel fixes light or dark mode (brand theme_mode), so
  /// users cannot switch.
  bool get themeLocked =>
      brand['theme_mode'] == 'dark' || brand['theme_mode'] == 'light';

  /// Every desktop sidebar mode there is.
  static const sidebarModes = ['expanded', 'icons', 'hidden'];

  /// The sidebar modes the panel offers (Go: SidebarCollapseModes),
  /// expanded first.
  List<String> get sidebarOptions {
    final s = schema['sidebar'];
    final raw = s is Map ? s['modes'] : null;
    return [
      'expanded',
      if (raw is List)
        for (final m in raw.map((e) => '$e'))
          if (m != 'expanded' && sidebarModes.contains(m)) m,
    ];
  }

  /// The desktop sidebar mode in use: the user's choice, else the panel's
  /// default.
  String get sidebarMode {
    final s = schema['sidebar'];
    final mode =
        sidebarChoice ?? (s is Map ? '${s['default'] ?? ''}' : 'expanded');
    return sidebarOptions.contains(mode) ? mode : 'expanded';
  }

  static Set<String> _savedNavOpen(String? saved) {
    try {
      final list = jsonDecode(saved ?? '[]');
      return list is List ? {for (final k in list) '$k'} : {};
    } on FormatException {
      return {};
    }
  }

  /// Opens or closes a sidebar group or folder (remembered on this device).
  void setNavOpen(String key, bool open) {
    navOpen = {...navOpen};
    open ? navOpen.add(key) : navOpen.remove(key);
    api
        .writePreference('nav_open', jsonEncode(navOpen.toList()))
        .catchError((_) {});
    notifyListeners();
  }

  /// Switches the desktop sidebar (remembered on this device).
  void setSidebarMode(String mode) {
    if (!sidebarModes.contains(mode)) return;
    sidebarChoice = mode;
    api.writePreference('sidebar_mode', mode).catchError((_) {});
    notifyListeners();
  }
}
