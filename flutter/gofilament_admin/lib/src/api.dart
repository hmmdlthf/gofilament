import 'dart:async';
import 'dart:convert';
import 'i18n.dart';

import 'package:flutter/foundation.dart';
import 'package:golaravel/golaravel.dart' show isUnreachable;
import 'package:http/http.dart' as http;

import 'format.dart' show recordId;
import 'session_store.dart';

/// An error answered by the panel API. [message] is safe to show to the user.
/// What a button under a form field (forms.FieldAction) answered.
class FieldActionResult {
  const FieldActionResult({
    this.set = const {},
    this.files = const [],
    this.message = '',
    this.copy,
    this.lock,
  });

  factory FieldActionResult.fromJson(Map<String, dynamic> json) =>
      FieldActionResult(
        set: json['set'] is Map
            ? Map<String, dynamic>.from(json['set'] as Map)
            : const {},
        files: [
          if (json['files'] is Map)
            for (final f in (json['files'] as Map).values.whereType<Map>())
              StoredFile.fromJson(f),
        ],
        message: '${json['message'] ?? ''}',
        copy: json['copy'] is Map
            ? CopyTexts.fromJson(Map<String, dynamic>.from(json['copy'] as Map))
            : null,
        lock: json['lock'] is Map ? json['lock'] as Map : null,
      );

  /// Values to fill into the form, by field name.
  final Map<String, dynamic> set;

  /// Links and names of the files the button made; [set] has their values.
  final List<StoredFile> files;
  final String message;
  final CopyTexts? copy;

  /// The button's lock (forms.ActionLock) from now on.
  final Map? lock;
}

/// Texts to choose from and copy.
class CopyTexts {
  const CopyTexts({required this.title, this.help = '', required this.texts});

  factory CopyTexts.fromJson(Map<String, dynamic> json) => CopyTexts(
        title: '${json['title'] ?? ''}',
        help: '${json['help'] ?? ''}',
        texts: [
          for (final t
              in (json['texts'] is List ? json['texts'] as List : const [])
                  .whereType<Map>())
            CopyText(
              label: '${t['label'] ?? ''}',
              description: '${t['description'] ?? ''}',
              image: '${t['image'] ?? ''}',
              text: '${t['text'] ?? ''}',
            ),
        ],
      );

  final String title;
  final String help;
  final List<CopyText> texts;
}

class CopyText {
  const CopyText({
    required this.label,
    this.description = '',
    this.image = '',
    required this.text,
  });

  final String label;
  final String description;
  final String image;
  final String text;
}

class ApiException implements Exception {
  ApiException(this.status, this.message, [this.body]);

  final int status;
  final String message;

  /// The decoded error body, when the server sent JSON.
  final Map<String, dynamic>? body;

  bool get isConflict => status == 409;

  bool get isUnauthorized => status == 401;
  bool get isForbidden => status == 403;

  /// The account must verify its email address first.
  bool get isEmailUnverified =>
      status == 403 && body?['email_unverified'] == true;

  @override
  String toString() => message;
}

/// One page of a resource list.
class ListPage {
  ListPage(
      {required this.rows,
      required this.total,
      required this.page,
      required this.perPage});

  final List<Map<String, dynamic>> rows;
  final int total;

  /// Per-record abilities: `{id: {update, delete, actions: [...]}}`.
  Map<String, Map<String, dynamic>> rowMeta = const {};

  /// Aggregates over all matching records (resource SummariesUsing):
  /// `{column: {sum: 1.5, count: 3}}`.
  Map<String, Map<String, double>> summaries = const {};

  /// Live counts of the refined filters' values, ignoring each column's own
  /// filter: `{column: {value: count}}`.
  Map<String, Map<String, int>> facets = const {};
  final int page;
  final int perPage;

  /// How often the resource wants its list refreshed ("15s"); '' when it
  /// does not poll.
  String poll = '';

  /// The navigation badge of the resource; '' when none.
  String badge = '';
}

/// One record as the view page needs it: its data, the infolist entries the
/// server describes and what the user may do with the record.
class RecordAnswer {
  RecordAnswer(
      {required this.data,
      required this.infolist,
      required this.row,
      required this.relations,
      this.poll = ''});

  final Map<String, dynamic> data;

  /// Entry maps (`name`, `type`, `label` and type fields); [] when the
  /// resource has no infolist.
  final List<Map<String, dynamic>> infolist;

  /// `{update, delete, actions: [...], links?: {name: url}}`.
  final Map<String, dynamic> row;
  final List<Map<String, dynamic>> relations;

  /// How often the open page refreshes (`5s`); '' when it does not.
  final String poll;
}

/// A fetched recording: its bytes and the content type the server answered,
/// or, for a recording stored elsewhere, the [url] to play it from.
class AudioBytes {
  AudioBytes(this.bytes, this.mime) : url = null;

  /// A recording stored at an http(s) [url] (the server's `link=1` answer):
  /// the player streams it from there, with no panel credentials.
  AudioBytes.link(String this.url, {this.mime = ''}) : bytes = Uint8List(0);

  final Uint8List bytes;
  final String mime;

  /// Where to play the recording from; null when [bytes] hold it.
  final String? url;
}

/// A resource form: its component tree, the record being edited and what the
/// user may do with it.
class FormPayload {
  FormPayload({
    required this.mode,
    required this.schema,
    required this.state,
    required this.abilities,
    required this.optionLabels,
    this.version,
    this.files = const {},
  });

  /// The stored files of each file field (edit forms): links to show and
  /// download them, signed on private disks.
  final Map<String, List<StoredFile>> files;

  /// The record's version (Versioned resources): sent back as `_version`
  /// on save so the server can refuse to overwrite a newer change.
  final String? version;

  final String mode;
  final List<Map<String, dynamic>> schema;
  final Map<String, dynamic> state;
  final Map<String, bool> abilities;
  final Map<String, String> optionLabels;

  bool get isEdit => mode == 'edit';
}

/// Row key under which list rows carry their image column links.
const imageLinksKey = '_images';

/// A file stored for a file field: the field value, a link to show or
/// download it, and its display name.
class StoredFile {
  const StoredFile(
      {required this.value, required this.name, this.url, this.thumb});

  factory StoredFile.fromJson(Map m) => StoredFile(
        value: '${m['value']}',
        name: '${m['name'] ?? '${m['value']}'.split('/').last}',
        url: m['url'] == null || '${m['url']}'.isEmpty ? null : '${m['url']}',
        thumb: m['thumb'] == null || '${m['thumb']}'.isEmpty
            ? null
            : '${m['thumb']}',
      );

  final String value;
  final String name;
  final String? url;

  /// A small size of an image, for previews (fields with sizes).
  final String? thumb;
}

/// Reports upload progress: bytes sent and the total.
typedef UploadProgress = void Function(int sent, int total);

/// A choice of a select field.
class FieldOption {
  FieldOption(this.value, this.label, [this.description, this.image]);

  final String value;
  final String label;
  final String? description;

  /// The URL of a picture of the choice.
  final String? image;

  static List<FieldOption> listFrom(dynamic raw) {
    if (raw is! List) return [];
    return raw
        .whereType<Map>()
        .map((m) => FieldOption('${m['value']}', '${m['label'] ?? m['value']}',
            m['description'] as String?, m['image'] as String?))
        .toList();
  }
}

/// Client of a GoFilament panel API.
///
/// The panel path is taken from the page URL on web (the first path segment,
/// which is the `<base href>` the server injects), so one build serves every
/// panel and every host. Pass [baseUrl] explicitly on mobile and desktop.
class AdminApi {
  AdminApi(
      {String? baseUrl,
      http.Client? client,
      SessionStore? store,
      String fallbackPanelPath = '/admin'})
      : baseUrl = _trim(baseUrl ?? defaultBaseUrl(fallbackPanelPath)),
        _http = client ?? http.Client(),
        _store = store ?? PrefsSessionStore();

  final String baseUrl;
  final http.Client _http;
  final SessionStore _store;

  /// The HTTP client every request goes through (also the help chat's).
  http.Client get httpClient => _http;

  String? token;
  Map<String, dynamic>? user;

  /// The token of a delegated session (someone from a partner working in
  /// this account with the access it gave), sent as X-Delegation-Token
  /// instead of a sign-in token. See [startDelegation].
  String? delegationToken;

  /// Who is acting, for whom, with which role and until when, while a
  /// delegated session is on (from /api/me); null otherwise.
  Map<String, dynamic>? delegation;

  bool get isDelegated =>
      delegationToken != null && delegationToken!.isNotEmpty;

  /// Called when the server rejects the session (expired or revoked token).
  VoidCallback? onUnauthorized;

  bool get isAuthenticated =>
      (token != null && token!.isNotEmpty) || isDelegated;

  /// The credentials of every request: the delegation token in a delegated
  /// session, otherwise the sign-in token.
  Map<String, String> get authHeaders => {
        if (isDelegated)
          'X-Delegation-Token': delegationToken!
        else if (token != null && token!.isNotEmpty)
          'Authorization': 'Bearer $token',
        if (tenant != null && tenant!.isNotEmpty) 'X-Tenant-ID': tenant!,
      };

  static String _trim(String s) =>
      s.endsWith('/') ? s.substring(0, s.length - 1) : s;

  static String defaultBaseUrl(String fallbackPanelPath) {
    if (kIsWeb) {
      final segments =
          Uri.base.pathSegments.where((s) => s.isNotEmpty).toList();
      final panel =
          segments.isNotEmpty ? '/${segments.first}' : fallbackPanelPath;
      return '${Uri.base.origin}$panel';
    }
    return fallbackPanelPath;
  }

  String get _key =>
      'gofilament:${Uri.parse(baseUrl).host}${Uri.parse(baseUrl).path}';

  /// The tenant to work in (sent as X-Tenant-ID; the panel checks the user
  /// belongs to it); null: the panel's default.
  String? tenant;

  /// The language the panel answers in (sent as Accept-Language); null:
  /// the panel's default.
  String? locale;

  Map<String, String> get _headers => {
        'Accept': 'application/json',
        'Content-Type': 'application/json',
        if (locale != null && locale!.isNotEmpty) 'Accept-Language': locale!,
        ...authHeaders,
      };

  /// Names what this panel keeps on the device, apart from other panels.
  String get storageKey => _key;

  /// Whether [error] means that the server was not reached, rather than that
  /// it answered with an error.
  static bool unreachable(Object error) => error is ApiException
      ? error.status == 0 || (error.status >= 502 && error.status <= 504)
      : isUnreachable(error);

  Uri _uri(String path, [Map<String, String>? query]) {
    final uri = Uri.parse('$baseUrl/api$path');
    if (query == null || query.isEmpty) return uri;
    return uri.replace(queryParameters: {...uri.queryParameters, ...query});
  }

  dynamic _decode(http.Response res) {
    dynamic body;
    if (res.body.isNotEmpty) {
      try {
        body = json.decode(utf8.decode(res.bodyBytes));
      } catch (_) {
        body = null;
      }
    }
    if (res.statusCode >= 200 && res.statusCode < 300) return body;

    var message = tr('Request failed ({code})', {'code': res.statusCode});
    if (body is Map && body['error'] is String) {
      message = body['error'] as String;
    } else if (body is Map && body['message'] is String) {
      message = body['message'] as String;
    }
    if (res.statusCode == 401 && isAuthenticated) {
      token = null;
      user = null;
      // or a device without internet would open the panel with it again
      unawaited(_store.remove('$_key:session'));
      if (isDelegated) {
        // ended, revoked or expired: back to signing in
        delegationToken = null;
        delegation = null;
        unawaited(_store.remove('$_key:delegation'));
      }
      onUnauthorized?.call();
    }
    throw ApiException(res.statusCode, message,
        body is Map ? Map<String, dynamic>.from(body) : null);
  }

  Future<dynamic> _get(String path,
          [Map<String, String>? query, Map<String, String>? headers]) async =>
      _decode(await _http
          .get(_uri(path, query), headers: {..._headers, ...?headers}));

  /// Tells the panel which language the signed-in person chose; it may keep it
  /// with them (`Panel.OnLocale`).
  Future<void> switchLocale(String code) =>
      _send('POST', '/locale/switch', {'locale': code});

  Future<dynamic> _send(String method, String path, [Object? body]) async {
    final req = http.Request(method, _uri(path))..headers.addAll(_headers);
    if (body != null) req.body = json.encode(body);
    return _decode(await http.Response.fromStream(await _http.send(req)));
  }

  static Map<String, dynamic> _map(dynamic v) =>
      v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};

  // ---------------------------------------------------------------- session

  /// Brand, theme and auth settings. Public: used to draw the login screen.
  Future<Map<String, dynamic>> boot() async => _map(await _get('/boot'));

  /// Full panel description for the signed-in user.
  Future<Map<String, dynamic>> schema() async => _map(await _get('/schema'));

  /// A workflow map (filament.WorkflowMap) as the signed-in user sees it.
  Future<Map<String, dynamic>> workflowMap(String id) async =>
      _map(await _get('/maps/${Uri.encodeComponent(id)}'));

  /// Signs in. Returns null when signed in, or the challenge id when the
  /// user has two-factor sign-in on: finish with [loginTwoFactor].
  Future<String?> login(String username, String password,
      {bool remember = false}) async {
    final data = _map(await _send('POST', '/login',
        {'username': username, 'password': password, 'remember': remember}));
    if (data['two_factor'] == true) {
      final challenge = '${data['challenge'] ?? ''}';
      if (challenge.isEmpty) {
        throw ApiException(500, tr('The server did not return a challenge'));
      }
      return challenge;
    }
    await _storeSession(data);
    return null;
  }

  /// The second sign-in step: an authenticator or recovery code.
  Future<void> loginTwoFactor(String challenge, String code) async {
    final data = _map(await _send(
        'POST', '/login/two-factor', {'challenge': challenge, 'code': code}));
    await _storeSession(data);
  }

  Future<void> _storeSession(Map<String, dynamic> data) async {
    token = data['token'] as String?;
    user = _map(data['user']);
    if (token == null || token!.isEmpty) {
      throw ApiException(500, tr('The server did not return a session'));
    }
    await _store.write(
        '$_key:session',
        json.encode(
            {'token': token, 'user': user, 'expires_at': data['expires_at']}));
  }

  // ---------------------------------------------------------------- account

  /// The signed-in user's account: name, email, features, two-factor state.
  Future<Map<String, dynamic>> account() async => _map(await _get('/account'));

  Future<Map<String, dynamic>> updateAccount(String name, String email) async =>
      _map(await _send('PUT', '/account', {'name': name, 'email': email}));

  Future<void> changePassword(
          String current, String password, String confirmation) =>
      _send('POST', '/account/password', {
        'current_password': current,
        'password': password,
        'password_confirmation': confirmation,
      });

  /// Starts two-factor setup: returns {secret, otpauth_uri}.
  Future<Map<String, dynamic>> twoFactorEnable(String currentPassword) async =>
      _map(await _send('POST', '/account/two-factor/enable',
          {'current_password': currentPassword}));

  /// Confirms setup with a code; the reply may hold new recovery_codes.
  Future<Map<String, dynamic>> twoFactorConfirm(String code) async =>
      _map(await _send('POST', '/account/two-factor/confirm', {'code': code}));

  Future<Map<String, dynamic>> twoFactorDisable(String currentPassword) async =>
      _map(await _send('POST', '/account/two-factor/disable',
          {'current_password': currentPassword}));

  /// Replaces the recovery codes; the reply holds the new recovery_codes.
  Future<Map<String, dynamic>> newRecoveryCodes(String currentPassword) async =>
      _map(await _send('POST', '/account/two-factor/recovery-codes',
          {'current_password': currentPassword}));

  /// Creates an account (Panel.Registration) and signs it in.
  Future<void> register(
      String name, String email, String password, String confirmation) async {
    final data = _map(await _send('POST', '/register', {
      'name': name,
      'email': email,
      'password': password,
      'password_confirmation': confirmation,
    }));
    if (data['token'] == null) {
      throw ApiException(
          200, tr('Your account was created. Sign in to continue.'), data);
    }
    await _storeSession(data);
  }

  /// Sends the email verification link again. Returns true when the
  /// address is already verified.
  Future<bool> resendVerification() async {
    final data = _map(await _send('POST', '/email/verification-notification'));
    return data['email_verified'] == true;
  }

  /// Verifies the signed-in user's email with the code from the
  /// verification email.
  Future<void> verifyEmailCode(String code) async {
    await _send('POST', '/email/verify', {'code': code.trim()});
  }

  /// Sends a sign-in code to an email address or phone number on
  /// [channel] ('email', 'sms', 'whatsapp'). The reply has masked,
  /// expires_at and retry_at.
  Future<Map<String, dynamic>> sendSignInCode(
          String channel, String address) async =>
      _map(await _send(
          'POST', '/login/code', {'channel': channel, 'address': address}));

  /// Signs in with a code from [sendSignInCode]. [name] names a new
  /// account when the server signs up unknown addresses. Returns a
  /// two-factor challenge id, or null when signed in.
  Future<String?> loginWithCode(String channel, String address, String code,
      {String? name, bool remember = true}) async {
    final data = _map(await _send('POST', '/login/code/verify', {
      'channel': channel,
      'address': address,
      'code': code.trim(),
      if (name != null && name.isNotEmpty) 'name': name,
      'remember': remember,
    }));
    return _finishLogin(data);
  }

  /// Signs in with an ID token from a native Google or Apple SDK.
  Future<String?> loginWithIdToken(String provider, String idToken,
      {String? nonce, bool remember = true}) async {
    final data = _map(await _send('POST', '/login/social', {
      'provider': provider,
      'id_token': idToken,
      if (nonce != null) 'nonce': nonce,
      'remember': remember,
    }));
    return _finishLogin(data);
  }

  Future<String?> _finishLogin(Map<String, dynamic> data) async {
    if (data['two_factor'] == true) {
      final challenge = '${data['challenge'] ?? ''}';
      if (challenge.isEmpty) {
        throw ApiException(500, tr('The server did not return a challenge'));
      }
      return challenge;
    }
    await _storeSession(data);
    return null;
  }

  /// Web only: signs the browser session shared with the site around the
  /// panel (Panel.ShareSession) in with the current token. Best effort.
  Future<void> shareSession({bool remember = true}) async {
    if (!kIsWeb || token == null || token!.isEmpty) return;
    try {
      await _send('POST', '/session', {'remember': remember});
    } catch (_) {}
  }

  /// Web only: picks up a browser session started outside the app (a
  /// social or link sign-in, the storefront). Returns true when signed in.
  Future<bool> adoptSession() async {
    if (!kIsWeb) return false;
    try {
      final data = _map(await _send('POST', '/session/token'));
      if (data['token'] == null) return false;
      await _storeSession(data);
      return true;
    } catch (_) {
      return false;
    }
  }

  /// Fetches a file (a font) by URL: absolute, or a path on the panel's
  /// host. Returns null when it can't be loaded.
  Future<Uint8List?> fetchBytes(String url) async {
    try {
      final uri = Uri.parse(baseUrl).resolve(url);
      final res = await _http.get(uri);
      return res.statusCode == 200 ? res.bodyBytes : null;
    } catch (_) {
      return null;
    }
  }

  /// Asks for a password reset link; returns the server's message.
  Future<String> forgotPassword(String email) async {
    final data =
        _map(await _send('POST', '/forgot-password', {'email': email}));
    return '${data['message'] ?? tr('Check your email.')}';
  }

  /// Restores a stored session. Returns false when there is none or it
  /// expired. [evenExpired] is for a server that can't be reached: only it
  /// can say who may do what, and it will once it is back.
  Future<bool> restore({bool evenExpired = false}) async {
    final raw = await _store.read('$_key:session');
    if (raw == null || raw.isEmpty) return false;
    try {
      final data = _map(json.decode(raw));
      final expires = DateTime.tryParse('${data['expires_at'] ?? ''}');
      if (!evenExpired &&
          expires != null &&
          DateTime.now().isAfter(expires)) {
        return false;
      }
      token = data['token'] as String?;
      user = _map(data['user']);
      return isAuthenticated;
    } catch (_) {
      return false;
    }
  }

  /// The signed-in user (and, in a delegated session, its `delegation`).
  Future<Map<String, dynamic>> me() async => _map(await _get('/me'));

  /// Starts a delegated session with the token from the access link: checks
  /// it with the server and keeps it (a reload stays in the session).
  /// Throws [ApiException] when the access has ended.
  Future<void> startDelegation(String delegation, {bool keep = true}) async {
    delegationToken = delegation;
    token = null;
    try {
      final data = await me();
      user = data;
      this.delegation = data['delegation'] is Map
          ? Map<String, dynamic>.from(data['delegation'] as Map)
          : null;
      if (this.delegation == null) {
        throw ApiException(401, tr('This access link is no longer valid.'));
      }
      if (keep) await _store.write('$_key:delegation', delegation);
    } catch (_) {
      delegationToken = null;
      this.delegation = null;
      user = null;
      rethrow;
    }
  }

  /// Keeps the current delegated session across reloads (after the
  /// delegate confirmed it).
  Future<void> keepDelegation() async {
    if (isDelegated) await _store.write('$_key:delegation', delegationToken!);
  }

  /// Picks a delegated session back up after a reload. Returns false when
  /// there is none or it has ended.
  Future<bool> restoreDelegation() async {
    final saved = await _store.read('$_key:delegation');
    if (saved == null || saved.isEmpty) return false;
    try {
      await startDelegation(saved);
      return true;
    } catch (_) {
      await _store.remove('$_key:delegation');
      return false;
    }
  }

  /// Ends the delegated session. Returns where to go next (the partner's
  /// own panel, say).
  Future<String?> endDelegation() async {
    String? next;
    try {
      final data = _map(await _send('POST', '/delegation/end'));
      next = data['return_url'] as String?;
    } catch (_) {}
    next ??= delegation?['return_url'] as String?;
    delegationToken = null;
    delegation = null;
    user = null;
    await _store.remove('$_key:delegation');
    return next;
  }

  Future<void> logout() async {
    try {
      if (isAuthenticated) await _send('POST', '/logout');
    } catch (_) {}
    token = null;
    user = null;
    delegationToken = null;
    delegation = null;
    await _store.remove('$_key:session');
    await _store.remove('$_key:delegation');
  }

  Future<String?> readPreference(String name) =>
      _store.read('$_key:pref:$name');

  Future<void> writePreference(String name, String value) =>
      _store.write('$_key:pref:$name', value);

  // ---------------------------------------------------------------- resources

  Future<ListPage> list(
    String slug, {
    int page = 1,
    int perPage = 25,
    String search = '',
    String sort = '',
    bool descending = false,
    Map<String, String> filters = const {},
    String advancedSearch = '',

    /// A refresh the user did not ask for: sends X-Filament-Poll so the
    /// server can tell it from a user's own load.
    bool background = false,
  }) async {
    final data = _map(await _get(
        '/resources/$slug',
        {
          if (advancedSearch.isNotEmpty) 'advanced_search': advancedSearch,
          'page': '$page',
          'per_page': '$perPage',
          if (search.isNotEmpty) 'search': search,
          if (sort.isNotEmpty) 'sort': sort,
          if (sort.isNotEmpty) 'direction': descending ? 'desc' : 'asc',
          for (final e in filters.entries)
            if (e.value.isNotEmpty) 'filter_${e.key}': e.value,
        },
        background ? const {'X-Filament-Poll': '1'} : null));
    final rows = (data['data'] is List ? data['data'] as List : const [])
        .whereType<Map>()
        .map((m) => Map<String, dynamic>.from(m))
        .toList();
    final meta = _map(data['row_meta']);
    _attachImageLinks(rows, meta);
    return ListPage(
      rows: rows,
      total: (data['total'] as num?)?.toInt() ?? rows.length,
      page: (data['page'] as num?)?.toInt() ?? page,
      perPage: (data['per_page'] as num?)?.toInt() ?? perPage,
    )
      ..poll = '${data['poll'] ?? ''}'
      ..badge = '${data['badge'] ?? ''}'
      ..rowMeta = meta.map((k, v) => MapEntry(k, _map(v)))
      ..summaries = _map(data['summaries']).map((col, v) => MapEntry(col,
          _map(v).map((k, n) => MapEntry(k, (n is num) ? n.toDouble() : 0.0))))
      ..facets = _map(data['facets']).map((col, v) => MapEntry(
          col, _map(v).map((k, n) => MapEntry(k, (n is num) ? n.toInt() : 0))));
  }

  /// The values of one filter ([name]) with how many records have each,
  /// given the search and the other filters: `{value, label, count}`. Null
  /// when the server doesn't list them.
  Future<List<Map<String, dynamic>>?> filterValues(
    String slug,
    String name, {
    String search = '',
    Map<String, String> filters = const {},
    String advancedSearch = '',
  }) async {
    final data = _map(
      await _get('/resources/$slug', {
        '_filter_values': name,
        if (advancedSearch.isNotEmpty) 'advanced_search': advancedSearch,
        if (search.isNotEmpty) 'search': search,
        for (final e in filters.entries)
          if (e.value.isNotEmpty) 'filter_${e.key}': e.value,
      }),
    );
    final values = data['values'];
    return values is List ? values.map(_map).toList() : null;
  }

  /// Image columns hold storage paths; the server sends their links in
  /// row_meta, which rows carry under [imageLinksKey].
  static void _attachImageLinks(
      List<Map<String, dynamic>> rows, Map<String, dynamic> meta) {
    for (final row in rows) {
      final images = _map(_map(meta[recordId(row)])['images']);
      if (images.isNotEmpty) row[imageLinksKey] = images;
    }
  }

  /// One record, as the resource's Go type serializes it.
  Future<Map<String, dynamic>> find(String slug, String id) async =>
      _map(_map(await _get('/resources/$slug/$id'))['data']);

  /// One record with its infolist and row abilities (the view page).
  /// [background] marks a refresh the user did not ask for (see [list]).
  Future<RecordAnswer> record(String slug, String id,
      {bool background = false}) async {
    final data = _map(await _get('/resources/$slug/$id', null,
        background ? const {'X-Filament-Poll': '1'} : null));
    return RecordAnswer(
      data: _map(data['data']),
      infolist: _maps(data['infolist']),
      row: _map(data['row']),
      relations: _maps(data['relations']),
      poll: '${data['poll'] ?? ''}',
    );
  }

  static List<Map<String, dynamic>> _maps(dynamic v) =>
      (v is List ? v : const [])
          .whereType<Map>()
          .map((m) => Map<String, dynamic>.from(m))
          .toList();

  /// Fetches a recording by the URL the server sent (a path on the panel's
  /// host, bearer auth needed). Throws [ApiException] when it can't be had.
  ///
  /// It asks with `link=1`: a recording stored at an http(s) URL comes back
  /// as that URL ([AudioBytes.url]) for the player to stream, instead of a
  /// redirect (which a web build can't follow). Redirects are never
  /// followed, so the sign-in, delegation and tenant headers stay on the
  /// panel's host.
  Future<AudioBytes> fetchAudio(String url) async {
    final resolved = Uri.parse(baseUrl).resolve(url);
    final uri = resolved.replace(queryParameters: {
      ...resolved.queryParameters,
      'link': '1',
    });
    final req = http.Request('GET', uri)
      ..followRedirects = false
      ..headers.addAll({
        ...authHeaders,
        if (locale != null && locale!.isNotEmpty) 'Accept-Language': locale!
      });
    final res = await http.Response.fromStream(await _http.send(req));
    if (res.statusCode < 200 || res.statusCode >= 300) {
      _decode(res); // throws the ApiException (and handles a 401)
      throw ApiException(
        res.statusCode,
        tr('Request failed ({code})', {'code': res.statusCode}),
      );
    }
    final type = res.headers['content-type'] ?? 'application/octet-stream';
    if (type.split(';').first.trim().toLowerCase() == 'application/json') {
      final body = _decode(res);
      final link = body is Map ? body['url'] : null;
      final scheme = link is String ? Uri.tryParse(link)?.scheme : null;
      if (scheme != 'http' && scheme != 'https') {
        throw ApiException(res.statusCode, tr('Not a recording'));
      }
      return AudioBytes.link(link as String);
    }
    return AudioBytes(res.bodyBytes, type);
  }

  ///
  /// [fill] are values for a new record, by field, as a create link carries
  /// them.
  Future<FormPayload> form(String slug,
      {String? id, Map<String, String> fill = const {}}) async {
    final data = _map(await _get('/resources/$slug/form', {
      if (id != null)
        'id': id
      else
        for (final e in fill.entries) 'fill[${e.key}]': e.value,
    }));
    return FormPayload(
      mode: '${data['mode'] ?? (id == null ? 'create' : 'edit')}',
      schema: (data['schema'] is List ? data['schema'] as List : const [])
          .whereType<Map>()
          .map((m) => Map<String, dynamic>.from(m))
          .toList(),
      state: _map(data['state']),
      abilities: _map(data['abilities']).map((k, v) => MapEntry(k, v == true)),
      optionLabels: _map(
        data['option_labels'],
      ).map((k, v) => MapEntry(k, '$v')),
      version: data['version'] == null ? null : '${data['version']}',
      files: _files(data['files']),
    );
  }

  static Map<String, List<StoredFile>> _files(dynamic raw) =>
      _map(raw).map((field, list) => MapEntry(field, [
            if (list is List)
              for (final f in list.whereType<Map>()) StoredFile.fromJson(f)
          ]));

  /// The form that creates a missing option of select [field]
  /// (`create_option` in the field's schema).
  Future<FormPayload> createOptionForm(String slug, String field) async =>
      _formPayload(
          _map(await _get(
              '/resources/$slug/form/options/create', {'field': field})),
          false);

  /// Creates an option of select [field] from the create form's [data] and
  /// returns it, so it can be selected.
  Future<FieldOption> createOption(
      String slug, String field, Map<String, dynamic> data) async {
    final out = _map(await _send(
        'POST',
        '/resources/$slug/form/options/create'
            '?field=${Uri.encodeQueryComponent(field)}',
        data));
    final o = _map(out['option']);
    return FieldOption('${o['value']}', '${o['label'] ?? o['value']}');
  }

  /// Runs [action] of form field [field] (`actions` in the field's schema)
  /// with the form's current values. [id] is the record being edited.
  /// [unlock] presses the button of its lock instead.
  Future<FieldActionResult> runFieldAction(
          String slug, String field, String action, Map<String, dynamic> data,
          {String? id, bool unlock = false}) async =>
      FieldActionResult.fromJson(_map(await _send(
          'POST',
          Uri(path: '/resources/$slug/form/field-action', queryParameters: {
            'field': field,
            'action': action,
            if (id != null) 'id': id,
            if (unlock) 'unlock': '1',
          }).toString(),
          data)));

  Future<List<FieldOption>> options(String slug, String field, String query,
      {int limit = 25}) async {
    final data = _map(await _get('/resources/$slug/form/options',
        {'field': field, 'q': query, 'limit': '$limit'}));
    return FieldOption.listFrom(data['options']);
  }

  /// Creates a record; returns its id when the server reports it.
  Future<String?> create(String slug, Map<String, dynamic> data) async {
    final out = await _send('POST', '/resources/$slug', data);
    onWrite?.call(slug);
    final id = out is Map ? out['id'] : null;
    return id == null || '$id'.isEmpty ? null : '$id';
  }

  Future<void> update(
      String slug, String id, Map<String, dynamic> data) async {
    await _send('PUT', '/resources/$slug/$id', data);
    onWrite?.call(slug);
  }

  Future<void> delete(String slug, String id) async {
    await _send('DELETE', '/resources/$slug/$id');
    onWrite?.call(slug);
  }

  /// Called after a record of the resource was created, changed or deleted
  /// here, or an action ran on it.
  void Function(String slug)? onWrite;

  /// Uploads one file for the file field [field] of a resource form;
  /// returns `{value, url, name}` (value is what the field keeps).
  /// [onProgress] follows the bytes sent; completing [cancel] aborts the
  /// upload (it then fails with http.RequestAbortedException).
  Future<Map<String, dynamic>> upload(
      String slug, String field, String filename, Uint8List bytes,
      {UploadProgress? onProgress, Future<void>? cancel}) async {
    final req = _ProgressMultipartRequest(
        'POST', _uri('/resources/$slug/uploads', {'field': field}),
        onProgress: onProgress, abortTrigger: cancel)
      ..headers.addAll({
        'Accept': 'application/json',
        ...authHeaders,
      })
      ..files
          .add(http.MultipartFile.fromBytes('file', bytes, filename: filename));
    return _map(_decode(await http.Response.fromStream(await _http.send(req))));
  }

  /// How complete a setup checklist is (filament.SetupChecklist): label,
  /// percent, done, total and its steps.
  Future<Map<String, dynamic>> setup(String id) async =>
      _map(await _get('/setup/$id'));

  /// The form of a setup step, with its current values.
  Future<FormPayload> setupForm(String id, String step) async =>
      _formPayload(_map(await _get('/setup/$id/steps/$step/form')), true);

  /// Saves a setup step and returns the checklist's new state.
  Future<Map<String, dynamic>> saveSetup(
          String id, String step, Map<String, dynamic> data) async =>
      _map(await _send('POST', '/setup/$id/steps/$step', data));

  /// Choices of a server-searched select of a setup step.
  Future<List<FieldOption>> setupOptions(
      String id, String step, String field, String query) async {
    final data = _map(await _get('/setup/$id/steps/$step/form/options',
        {'field': field, if (query.isNotEmpty) 'q': query}));
    return FieldOption.listFrom(data['options']);
  }

  /// Uploads a file for a field of a setup step, as [upload] does.
  Future<Map<String, dynamic>> uploadSetup(String id, String step, String field,
      String filename, Uint8List bytes,
      {UploadProgress? onProgress, Future<void>? cancel}) async {
    final req = _ProgressMultipartRequest(
        'POST', _uri('/setup/$id/steps/$step/uploads', {'field': field}),
        onProgress: onProgress, abortTrigger: cancel)
      ..headers.addAll({
        'Accept': 'application/json',
        ...authHeaders,
      })
      ..files
          .add(http.MultipartFile.fromBytes('file', bytes, filename: filename));
    return _map(_decode(await http.Response.fromStream(await _http.send(req))));
  }

  /// A record's history (Resource.History): newest first, each entry
  /// {event, description, causer_name, at, changes: [{field, label, old, new}]}.
  Future<List<Map<String, dynamic>>> history(String slug, String id) async {
    final data = _map(await _get('/resources/$slug/$id/history'));
    final e = data['entries'];
    return e is List
        ? [
            for (final x in e)
              if (x is Map) Map<String, dynamic>.from(x)
          ]
        : const [];
  }

  /// Saved views of a resource: {views: [{id, name, shared, mine,
  /// can_delete, state}], can_share}.
  Future<Map<String, dynamic>> views(String slug) async =>
      _map(await _get('/resources/$slug/views'));

  Future<Map<String, dynamic>> saveView(
          String slug, String name, Map<String, dynamic> state,
          {bool shared = false}) async =>
      _map(await _send('POST', '/resources/$slug/views',
          {'name': name, 'shared': shared, 'state': state}));

  Future<void> deleteView(String slug, String id) =>
      _send('DELETE', '/resources/$slug/views/$id');

  /// Sends a CSV, TSV or .xlsx file to a resource's import endpoint. With
  /// [dryRun] the server only previews it: {headers, mapping, fields, rows,
  /// total, valid, invalid, problems}. Otherwise it imports the valid rows:
  /// {imported, failed, rows}. [mapping] maps a file header to a field name
  /// ('' skips the column).
  Future<Map<String, dynamic>> importFile(
      String slug, String filename, Uint8List bytes,
      {Map<String, String>? mapping, bool dryRun = false}) async {
    final req = http.MultipartRequest('POST', _uri('/resources/$slug/import'))
      ..headers.addAll({
        'Accept': 'application/json',
        ...authHeaders,
      })
      ..fields.addAll({
        if (dryRun) 'dry_run': '1',
        if (mapping != null) 'mapping': json.encode(mapping),
      })
      ..files
          .add(http.MultipartFile.fromBytes('file', bytes, filename: filename));
    return _map(_decode(await http.Response.fromStream(await _http.send(req))));
  }

  /// The user's notifications: {unread_count, notifications: [{id, type,
  /// title, body, created_at, read, action_label, action_url}]}.
  Future<Map<String, dynamic>> notifications() async =>
      _map(await _get('/notifications'));

  Future<void> markNotificationRead(String id) =>
      _send('POST', '/notifications/mark-read', {'id': id});

  Future<void> markAllNotificationsRead() =>
      _send('POST', '/notifications/mark-all-read');

  Future<void> clearNotifications() => _send('POST', '/notifications/clear');

  /// Downloads a file from an API path; returns its bytes and file name.
  Future<({Uint8List bytes, String name})> downloadFile(String path) async {
    final res = await _http.get(_uri(path), headers: _headers);
    if (res.statusCode >= 400) _decode(res); // throws ApiException
    final m = RegExp(r'filename="([^"]+)"')
        .firstMatch(res.headers['content-disposition'] ?? '');
    return (bytes: res.bodyBytes, name: m?.group(1) ?? 'download');
  }

  /// Starts a server-side export job (Panel.BackgroundJobs) of the list as
  /// filtered now. Returns the job ({id, status, progress, ...}).
  Future<Map<String, dynamic>> startExportJob(String slug, String format,
      {String search = '',
      String sort = '',
      bool descending = false,
      Map<String, String> filters = const {},
      String advancedSearch = '',
      List<String> ids = const [],
      List<String> columns = const []}) async {
    return _map(await _get('/resources/$slug/export', {
      'background': '1',
      'format': format,
      if (search.isNotEmpty) 'search': search,
      if (sort.isNotEmpty) 'sort': sort,
      if (sort.isNotEmpty) 'direction': descending ? 'desc' : 'asc',
      for (final f in filters.entries) 'filter_${f.key}': f.value,
      if (advancedSearch.isNotEmpty) 'advanced_search': advancedSearch,
      if (ids.isNotEmpty) 'ids': ids.join(','),
      if (columns.isNotEmpty) 'columns': columns.join(','),
    }));
  }

  /// A background job's state.
  Future<Map<String, dynamic>> job(String id) async =>
      _map(await _get('/jobs/$id'));

  /// The file a finished job produced.
  Future<Uint8List> jobFile(String id) async {
    final res = await _http.get(_uri('/jobs/$id/download'), headers: _headers);
    if (res.statusCode >= 400) _decode(res); // throws ApiException
    return res.bodyBytes;
  }

  /// Restores a soft-deleted record.
  Future<void> restoreRecord(String slug, String id) =>
      _send('POST', '/resources/$slug/restore', {'id': id});

  /// Deletes a soft-deleted record for good.
  Future<void> forceDelete(String slug, String id) =>
      _send('POST', '/resources/$slug/force-delete', {'id': id});

  /// Sets [field] to [value] on the records [ids] (Resource.BulkEditable).
  /// Returns {updated, failed, errors: {id: message}}.
  Future<Map<String, dynamic>> bulkUpdate(
          String slug, List<String> ids, String field, dynamic value) async =>
      _map(await _send('POST', '/resources/$slug/bulk-update',
          {'ids': ids, 'field': field, 'value': value}));

  /// A resource's kanban board: [{value, label, color, cards: [{id,
  /// title, description, version}], total}].
  Future<List<Map<String, dynamic>>> board(String slug,
      {String search = ''}) async {
    final data = _map(await _get(
        '/resources/$slug/board', {if (search.isNotEmpty) 'search': search}));
    final c = data['columns'];
    return c is List
        ? [
            for (final x in c)
              if (x is Map) Map<String, dynamic>.from(x)
          ]
        : const [];
  }

  /// Moves a card to another column. Returns the record's new version.
  Future<String?> moveCard(String slug, String id, String value,
      {String? version}) async {
    final data = _map(await _send('POST', '/resources/$slug/board/move', {
      'id': id,
      'value': value,
      if (version != null && version.isNotEmpty) '_version': version,
    }));
    return data['version']?.toString();
  }

  /// Saves a new row order: [ids] in order, the first at position [offset].
  Future<void> reorder(String slug, List<String> ids, {int offset = 0}) =>
      _send(
          'POST', '/resources/$slug/reorder', {'order': ids, 'offset': offset});

  /// The AI connector (Panel.MCP): {url, enabled, disabled_reason, scopes,
  /// connections: [{id, app, access, static, created_at, last_used_at,
  /// expires_at, last_ip}], pending}.
  Future<Map<String, dynamic>> aiConnector() async => _map(await _get('/mcp'));

  /// Creates a personal token for AI apps without sign-in. The answer's
  /// token is shown once: {token, connection, url}.
  Future<Map<String, dynamic>> createAiToken(
          {required String label,
          required List<String> scopes,
          required int expiresInDays,
          List<String> areasOff = const []}) async =>
      _map(await _send('POST', '/mcp/tokens', {
        'label': label,
        'scopes': scopes,
        'expires_in_days': expiresInDays,
        'areas_off': areasOff,
      }));

  /// Changes where a connected AI app may work: the areas it may not use.
  Future<Map<String, dynamic>> setAiConnectionAreas(
          String id, List<String> areasOff) async =>
      _map(await _send('PUT', '/mcp/connections/${Uri.encodeComponent(id)}',
          {'areas_off': areasOff}));

  /// Disconnects one AI app (or revokes a personal token).
  Future<void> revokeAiConnection(String id) =>
      _send('DELETE', '/mcp/connections/${Uri.encodeComponent(id)}');

  /// AI requests waiting for the user's approval: [{id, app, tool, summary,
  /// arguments, created_at, expires_at}].
  Future<List<Map<String, dynamic>>> aiRequests() async {
    final data = _map(await _get('/mcp/approvals'));
    final d = data['data'];
    return d is List
        ? [
            for (final x in d)
              if (x is Map) Map<String, dynamic>.from(x)
          ]
        : const [];
  }

  /// Approves or rejects an AI request.
  Future<void> decideAiRequest(String id, {required bool approve}) => _send(
      'POST',
      '/mcp/approvals/${Uri.encodeComponent(id)}/${approve ? 'approve' : 'reject'}');

  /// Roles (Panel.Roles): {roles: [{name, label, permissions, users}],
  /// permissions: {name: label}, can_find_users}.
  Future<Map<String, dynamic>> roles() async => _map(await _get('/roles'));

  /// Creates a role, or updates [original] (renaming it to [name]).
  Future<Map<String, dynamic>> saveRole(
          {String? original,
          required String name,
          required String label,
          required List<String> permissions,
          Map<String, dynamic>? ai}) async =>
      _map(await _send(original == null ? 'POST' : 'PUT',
          original == null ? '/roles' : '/roles/$original', {
        'name': name,
        'label': label,
        'permissions': permissions,
        if (ai != null) 'ai': ai,
      }));

  Future<void> deleteRole(String name) => _send('DELETE', '/roles/$name');

  /// Users with their role bindings: [{id, name, bindings: [{role, panel,
  /// tenant, can_remove}]}].
  Future<List<Map<String, dynamic>>> roleUsers(String query) async {
    final data =
        _map(await _get('/roles/users', {if (query.isNotEmpty) 'q': query}));
    final u = data['users'];
    return u is List
        ? [
            for (final x in u)
              if (x is Map) Map<String, dynamic>.from(x)
          ]
        : const [];
  }

  /// Gives [userId] the role in every panel x tenant listed ('*' = all).
  Future<void> grantRole(String userId, String role,
          {required List<String> panels, required List<String> tenants}) =>
      _send('POST', '/roles/bindings', {
        'user': userId,
        'role': role,
        'panels': panels,
        'tenants': tenants,
      });

  /// Takes one role binding away.
  Future<void> revokeRole(
          String userId, String role, String panel, String tenant) =>
      _send('DELETE', '/roles/bindings',
          {'user': userId, 'role': role, 'panel': panel, 'tenant': tenant});

  /// The tenant's settings (Panel.Features), at [path] from the schema's
  /// tenant_settings.path: {tenant, groups: [{name, features: [{key, type,
  /// label, description, options, min, max, default, value, overridden}]}]}.
  Future<Map<String, dynamic>> tenantSettings(String path) async =>
      _map(await _get(path));

  /// Saves changed settings. A 422 ApiException carries the messages per
  /// key in body['errors']; valid values are saved regardless.
  Future<Map<String, dynamic>> saveTenantSettings(
          String path, Map<String, dynamic> values) async =>
      _map(await _send('PUT', path, {'values': values}));

  /// The central tenant features screen's tenants (Panel.TenantFeaturesAdmin
  /// at [path]): {tenants: [{key, name}], free_entry}. Each tenant's
  /// features are at '[path]/{key}', in the tenantSettings shape.
  Future<Map<String, dynamic>> tenantFeatureTenants(String path) async =>
      _map(await _get(path));

  /// Puts one setting back to its default.
  Future<Map<String, dynamic>> resetTenantSetting(
          String path, String key) async =>
      _map(await _send('DELETE', '$path/${Uri.encodeComponent(key)}'));

  /// The user's tenants: {active_tenant, tenants: [{key, name, avatar}]}.
  Future<Map<String, dynamic>> tenants() async => _map(await _get('/tenants'));

  /// The top bar's meter (Panel.TopbarMeter): {label, value, icon, color,
  /// percent, rows: [{label, value}], note, links: [{label, url}]}. Empty:
  /// nothing to show to this user.
  Future<Map<String, dynamic>> topbarMeter() async =>
      _map(_map(await _get('/meter'))['meter']);

  /// The seasonal look the user's account has now, null for none
  /// (Panel.SeasonalLook).
  Future<dynamic> season() async => _map(await _get('/season'))['season'];

  /// Turns a season off for the whole account, or on again. Returns the look
  /// as [season] does.
  Future<dynamic> turnOffSeason(String key, bool off) async =>
      _map(await _send('POST', '/season', {'season': key, 'off': off}))[
          'season'];

  /// Switches tenant (checked by the panel); later requests use it.
  Future<void> switchTenant(String key) async {
    await _send('POST', '/tenants/switch', {'tenant': key});
    tenant = key;
  }

  Future<void> deleteMany(String slug, List<String> ids) => _send('POST',
      '/resources/$slug/bulk', {'bulk_action': 'delete_bulk', 'ids': ids});

  /// The page a link bulk action (`BulkActionDef.URL`) opens for the records
  /// [ids]; null when the server gave none.
  Future<String?> bulkLink(String slug, String action, List<String> ids) async {
    final res = _map(await _send('POST', '/resources/$slug/bulk',
        {'bulk_action': action, 'ids': ids}));
    final url = res['url'];
    return url is String && url.isNotEmpty ? url : null;
  }

  /// Saves one cell. With [version] (the row's version from row meta) the
  /// server refuses the change with 409 when the record changed meanwhile.
  /// Returns the record's new version, when the resource is versioned.
  Future<String?> updateCell(
      String slug, String id, String column, dynamic value,
      {String? version}) async {
    final data = _map(await _send('POST', '/resources/$slug/$id/cell', {
      'column': column,
      'value': value,
      if (version != null) '_version': version,
    }));
    return data['version']?.toString();
  }

  // ---------------------------------------------------------------- actions

  /// The path of a row action, or of a list header action when [id] is
  /// empty (Table.HeaderActions).
  static String _actionPath(String slug, String id, String action) => id.isEmpty
      ? '/resources/$slug/actions/$action'
      : '/resources/$slug/$id/actions/$action';

  /// The input form of a row action (or a header action: [id] empty).
  Future<FormPayload> actionForm(String slug, String id, String action) async {
    final data = _map(await _get('${_actionPath(slug, id, action)}/form'));
    return FormPayload(
      mode: 'action',
      schema: (data['schema'] is List ? data['schema'] as List : const [])
          .whereType<Map>()
          .map((m) => Map<String, dynamic>.from(m))
          .toList(),
      state: const {},
      abilities: const {'run': true},
      optionLabels: const {},
    );
  }

  /// Runs a row action (or a header action: [id] empty); returns the
  /// server's success message.
  Future<String> runAction(String slug, String id, String action,
      [Map<String, dynamic> data = const {}]) async {
    final out = _map(await _send('POST', _actionPath(slug, id, action), data));
    onWrite?.call(slug);
    return '${out['message'] ?? tr('Done')}';
  }

  // ---------------------------------------------------------------- relations

  FormPayload _formPayload(Map<String, dynamic> data, bool edit) => FormPayload(
        mode: '${data['mode'] ?? (edit ? 'edit' : 'create')}',
        schema: (data['schema'] is List ? data['schema'] as List : const [])
            .whereType<Map>()
            .map((m) => Map<String, dynamic>.from(m))
            .toList(),
        state: _map(data['state']),
        abilities:
            _map(data['abilities']).map((k, v) => MapEntry(k, v == true)),
        optionLabels:
            _map(data['option_labels']).map((k, v) => MapEntry(k, '$v')),
        version: data['version'] == null ? null : '${data['version']}',
        files: _files(data['files']),
      );

  /// The relation managers of a record, with their columns and abilities.
  Future<List<Map<String, dynamic>>> relations(String slug, String id) async {
    final data = _map(await _get('/resources/$slug/$id/relations'));
    return (data['relations'] is List ? data['relations'] as List : const [])
        .whereType<Map>()
        .map((m) => Map<String, dynamic>.from(m))
        .toList();
  }

  Future<ListPage> relationList(String slug, String id, String relation,
      {int page = 1, int perPage = 50, String search = ''}) async {
    final data = _map(await _get('/resources/$slug/$id/relations/$relation', {
      'page': '$page',
      'per_page': '$perPage',
      if (search.isNotEmpty) 'search': search,
    }));
    final rows = (data['data'] is List ? data['data'] as List : const [])
        .whereType<Map>()
        .map((m) => Map<String, dynamic>.from(m))
        .toList();
    final meta = _map(data['row_meta']);
    _attachImageLinks(rows, meta);
    return ListPage(
      rows: rows,
      total: (data['total'] as num?)?.toInt() ?? rows.length,
      page: page,
      perPage: perPage,
    )..rowMeta = meta.map((k, v) => MapEntry(k, _map(v)));
  }

  /// Uploads one file for the file field [field] of a relation form (see
  /// [upload]).
  Future<Map<String, dynamic>> uploadRelation(String slug, String id,
      String relation, String field, String filename, Uint8List bytes,
      {UploadProgress? onProgress, Future<void>? cancel}) async {
    final req = _ProgressMultipartRequest(
        'POST',
        _uri('/resources/$slug/$id/relations/$relation/uploads',
            {'field': field}),
        onProgress: onProgress,
        abortTrigger: cancel)
      ..headers.addAll({
        'Accept': 'application/json',
        ...authHeaders,
      })
      ..files
          .add(http.MultipartFile.fromBytes('file', bytes, filename: filename));
    return _map(_decode(await http.Response.fromStream(await _http.send(req))));
  }

  Future<FormPayload> relationForm(String slug, String id, String relation,
      {String? childId}) async {
    final data = _map(await _get(
        '/resources/$slug/$id/relations/$relation/form',
        {if (childId != null) 'child_id': childId}));
    return _formPayload(data, childId != null);
  }

  Future<List<FieldOption>> relationOptions(String slug, String id,
      String relation, String field, String query) async {
    final data = _map(await _get(
        '/resources/$slug/$id/relations/$relation/form/options',
        {'field': field, 'q': query}));
    return FieldOption.listFrom(data['options']);
  }

  Future<void> relationCreate(
          String slug, String id, String relation, Map<String, dynamic> data) =>
      _send('POST', '/resources/$slug/$id/relations/$relation', data);

  Future<void> relationUpdate(String slug, String id, String relation,
          String childId, Map<String, dynamic> data) =>
      _send('PUT', '/resources/$slug/$id/relations/$relation/$childId', data);

  /// Runs header action [action] of [relation] on record [id]; returns the
  /// message to show.
  Future<String> relationAction(
      String slug, String id, String relation, String action) async {
    final out = _map(await _send('POST',
        '/resources/$slug/$id/relations/$relation/actions/$action', {}));
    return '${out['message'] ?? tr('Done')}';
  }

  /// The input form of a relation row action.
  Future<FormPayload> relationActionForm(String slug, String parentId,
      String relation, String childId, String action) async {
    final data = _map(await _get(
        '/resources/$slug/$parentId/relations/$relation/$childId/actions/$action/form'));
    return FormPayload(
      mode: 'action',
      schema: (data['schema'] is List ? data['schema'] as List : const [])
          .whereType<Map>()
          .map((m) => Map<String, dynamic>.from(m))
          .toList(),
      state: const {},
      abilities: const {'run': true},
      optionLabels: const {},
    );
  }

  /// Runs row action [action] on [childId] in [relation]; returns the
  /// server's success message.
  Future<String> runRelationRowAction(String slug, String parentId,
      String relation, String childId, String action,
      [Map<String, dynamic> data = const {}]) async {
    final out = _map(await _send(
        'POST',
        '/resources/$slug/$parentId/relations/$relation/$childId/actions/$action',
        data));
    return '${out['message'] ?? tr('Done')}';
  }

  Future<void> relationDelete(
          String slug, String id, String relation, String childId) =>
      _send('DELETE', '/resources/$slug/$id/relations/$relation/$childId');

  // ---------------------------------------------------------------- dashboard

  Future<List<Map<String, dynamic>>> widgets() async =>
      (await dashboard()).widgets;

  /// The dashboard's widgets and the choices above them
  /// (`Panel.DashboardFilters`), for what is [chosen] there by name.
  Future<
      ({
        List<Map<String, dynamic>> widgets,
        List<Map<String, dynamic>> filters
      })> dashboard([Map<String, String> chosen = const {}]) async {
    final data = _map(await _get('/widgets', dashboardQuery(chosen)));
    List<Map<String, dynamic>> list(dynamic v) => (v is List ? v : const [])
        .whereType<Map>()
        .map((m) => Map<String, dynamic>.from(m))
        .toList();
    return (widgets: list(data['widgets']), filters: list(data['filters']));
  }

  /// The choices above the dashboard as the server reads them.
  static Map<String, String> dashboardQuery(Map<String, String> chosen) => {
        for (final e in chosen.entries) 'filter_${e.key}': e.value,
      };

  /// Authenticated GET against a custom panel endpoint (for app-specific pages).
  Future<dynamic> get(String path, [Map<String, String>? query]) =>
      _reached(() => _get(path, query));

  /// Runs a request of an app page. When the server can't be reached it
  /// throws an [ApiException] with status 0, so a page that shows the message
  /// of an [ApiException] shows this one too.
  static Future<T> _reached<T>(Future<T> Function() ask) async {
    try {
      return await ask();
    } on ApiException {
      rethrow;
    } catch (e) {
      if (!unreachable(e)) rethrow;
      throw ApiException(
          0, tr("Can't reach the server. Check the internet connection."));
    }
  }

  /// Authenticated GET returning the raw response text (HTML, CSV, ...).
  Future<String> getText(String path, [Map<String, String>? query]) async {
    final res = await _reached(
        () => _http.get(_uri(path, query), headers: _headers));
    if (res.statusCode >= 200 && res.statusCode < 300) {
      return utf8.decode(res.bodyBytes);
    }
    _decode(res); // throws ApiException with the server's message
    return '';
  }

  /// Authenticated request with a JSON body against a custom panel endpoint.
  Future<dynamic> send(String method, String path, [Object? body]) =>
      _reached(() => _send(method, path, body));
}

/// A multipart request that reports how much of its body was sent.
class _ProgressMultipartRequest extends http.MultipartRequest
    with http.Abortable {
  _ProgressMultipartRequest(super.method, super.url,
      {this.onProgress, this.abortTrigger});

  final UploadProgress? onProgress;

  @override
  final Future<void>? abortTrigger;

  @override
  http.ByteStream finalize() {
    final stream = super.finalize();
    final report = onProgress;
    if (report == null) return stream;
    final total = contentLength;
    var sent = 0;
    return http.ByteStream(stream.map((chunk) {
      sent += chunk.length;
      report(sent, total);
      return chunk;
    }));
  }
}
