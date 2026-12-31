import 'dart:convert';

import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

/// An in-memory GoFilament panel API for widget tests.
class FakePanel {
  FakePanel();

  final List<http.Request> requests = [];
  final List<Map<String, dynamic>> items = [
    {
      'id': 1,
      'code': 'RING',
      'name': 'Rings',
      'price': 1500.5,
      'status': 'live',
      'is_active': true,
      'category_id': 2
    },
    {
      'id': 2,
      'code': 'CHAIN',
      'name': 'Chains',
      'price': 800,
      'status': 'draft',
      'category_id': 1
    },
    {
      'id': 3,
      'code': 'BANGLE',
      'name': 'Bangles',
      'price': 250,
      'status': 'live',
      'is_active': true
    },
  ];
  final List<Map<String, dynamic>> variants = [
    {'id': 10, 'item_id': 1, 'sku': 'RING-S', 'price': 1500},
    {'id': 11, 'item_id': 2, 'sku': 'CHAIN-L', 'price': 800},
  ];

  /// The `tickets` resource (record view, tabs, polling and audio tests).
  /// Its schema entry shows only when [withTickets] is on; its routes
  /// always answer.
  bool withTickets = false;

  /// Buttons under the remarks field, and what pressing one answers.
  List<Map<String, dynamic>> remarksActions = [];

  /// Further fields of the items form.
  List<Map<String, dynamic>> moreFields = [];
  Map<String, dynamic> fieldActionAnswer = {};
  int fieldActionStatus = 200;

  /// The panel's path in the schema (`schema['path']`).
  String panelPath = '/app';
  final List<Map<String, dynamic>> tickets = [
    {'id': 1, 'subject': 'Cannot log in', 'status': 'open'},
    {'id': 2, 'subject': 'Refund please', 'status': 'closed'},
  ];

  /// The record's infolist entries and `row` (abilities, actions, links).
  /// How often an open ticket's page refreshes; '' for never.
  String ticketPoll = '';
  List<Map<String, dynamic>> ticketInfolist = [
    {'name': 'subject', 'type': 'text', 'label': 'Subject'},
    {'name': 'status', 'type': 'badge', 'label': 'Status'},
    {'name': 'voice', 'type': 'audio', 'label': 'Voice note'},
    {'name': 'timeline', 'type': 'timeline', 'label': 'Timeline'},
  ];
  Map<String, dynamic> ticketRow = {
    'update': true,
    'delete': false,
    'actions': ['assign'],
    'links': {'customer': '/admin/resources/users/9'},
  };

  /// The tickets table's action definitions (`resource_meta.table.actions`).
  List<Map<String, dynamic>> ticketActions = [
    {'name': 'view'},
    {'name': 'edit'},
    {'name': 'delete'},
    {'name': 'assign', 'label': 'Assign', 'custom': true},
  ];
  String ticketsPoll = '';
  String ticketsBadge = '';
  bool ticketsHasInfolist = true;
  List<Map<String, dynamic>> ticketsTabs = [];

  /// The fields of the tickets form (`/resources/tickets/form`).
  List<Map<String, dynamic>> ticketFormFields = [
    {'kind': 'field', 'type': 'text', 'name': 'subject', 'label': 'Subject'},
  ];

  /// The tickets table's header actions (`resource_meta.table.header_actions`).
  List<Map<String, dynamic>> ticketHeaderActions = [];

  /// `row_meta[id].display` and `.audio` of the first tickets list row.
  Map<String, dynamic> ticketDisplay = {'status': 'Open'};
  Map<String, dynamic> ticketAudio = {
    'voice': {
      'url': '/app/api/resources/tickets/1/audio/voice?index=0',
      'mime': 'audio/ogg'
    },
  };

  /// `row_meta[id].actions` and `.links` of every tickets list row.
  List<String> ticketRowActions = ['assign'];
  Map<String, dynamic> ticketLinks = {};

  /// `row_meta[id].update` of every tickets list row.
  bool ticketRowUpdate = true;

  /// `row_meta[id].view` of every tickets list row (null: not sent).
  bool? ticketRowView;

  /// The tickets table's bulk actions (rows are selectable when non-empty).
  List<Map<String, dynamic>> ticketBulkActions = [];

  /// Columns added after the tickets' subject and status columns.
  List<Map<String, dynamic>> ticketExtraColumns = [];

  /// Extra keys of the tickets' `resource_meta` entry (e.g. board).
  Map<String, dynamic> ticketsMetaExtras = {};

  /// More resources' schema entries, after the others.
  List<Map<String, dynamic>> extraResources = [];

  /// Extra keys of the tickets resource's schema entry (e.g. content_grid).
  Map<String, dynamic> ticketsResourceExtras = {};

  /// Awaited before a tickets list answer is built (tests hold an answer
  /// in flight with it).
  Future<void> Function(http.Request req)? beforeTicketsList;

  /// What the audio route serves (the Content-Type is [audioMime]).
  List<int> audioBytes = [1, 2, 3, 4];
  String audioMime = 'audio/ogg';

  /// When set, the audio route answers `link=1` with `{"url": audioLink}`,
  /// as the server does for a recording stored at an http(s) URL.
  String? audioLink;

  bool canCreate = true;
  bool canDelete = true;
  String? failNextSaveWith;

  static const brand = {
    'name': 'Acme Stores',
    'tagline': 'Retail made simple',
    'hide_powered_by': true
  };
  static const colors = {
    'primary': {
      '50': '#eef2ff',
      '400': '#818cf8',
      '500': '#6366f1',
      '600': '#4f46e5',
      '950': '#1e1b4b'
    },
    'accent': {'500': '#8b5cf6', '600': '#7c3aed'},
    'gray': {
      '50': '#f8fafc',
      '100': '#f1f5f9',
      '200': '#e2e8f0',
      '500': '#64748b',
      '700': '#334155',
      '900': '#0f172a',
      '950': '#020617'
    },
    'success': {'600': '#059669'},
    'danger': {'600': '#e11d48'},
  };

  AdminApi api({SessionStore? store}) => AdminApi(
      baseUrl: 'http://acme.test/app',
      client: MockClient(_handle),
      store: store ?? MemorySessionStore());

  /// Extra items form fields, item columns and dashboard widgets (custom
  /// component tests).
  List<Map<String, dynamic>> extraFormFields = [];

  /// More `option_labels` in the edit form of an item.
  Map<String, String> extraOptionLabels = {};

  /// Extra fields of the variants relation form, extra columns of its
  /// table, and row_meta of its list.
  List<Map<String, dynamic>> extraVariantFields = [];
  List<Map<String, dynamic>> extraVariantColumns = [];
  Map<String, Map<String, dynamic>> variantRowMeta = {};

  /// Barcodes added by the barcodes relation's "generate" header action.
  int generatedBarcodes = 0;

  /// Items set after_create "edit": a new item opens in its edit form.
  bool editAfterCreate = false;

  /// When set, the next item create answers 422 with these field errors.
  Map<String, String>? rejectNextSaveWith;

  /// `files` of the edit form payload: stored file links per field.
  Map<String, List<Map<String, dynamic>>> formFiles = {};
  List<Map<String, dynamic>> extraColumns = [];
  List<Map<String, dynamic>> extraWidgets = [];
  List<Map<String, dynamic>> extraFilters = [];

  /// When true, the items form's Category select can create categories.
  bool creatableCategory = false;

  /// Categories created through the select's create form (name).
  final List<String> createdCategories = [];

  /// Live refined-filter counts returned with each list response.
  Map<String, Map<String, int>>? listFacets;

  /// Table.ColumnFilters, and what each filter's values are answered with.
  bool columnFilters = false;
  Map<String, List<Map<String, dynamic>>> filterValues = {};

  /// The schema's desktop sidebar settings (null: none sent).
  Map<String, dynamic>? sidebar;

  /// The schema's navigation groups.
  List<Map<String, dynamic>> navigation = [
    {'name': 'Catalogue', 'items': []},
  ];

  /// Sent as the list's "summaries" (totals over all results).
  Map<String, dynamic>? listSummaries;

  /// Extra keys of the items resource schema (advanced search, ...).
  Map<String, dynamic> itemsResourceExtras = {};
  bool totalsOnly = false;

  /// Extra JSON routes keyed by "METHOD /path" (path without /app/api).
  /// The access link token the panel accepts (X-Delegation-Token).
  String? delegationToken;
  bool delegationEnded = false;

  Map<String, Object Function(http.Request req)> extraRoutes = {};

  /// Whether the panel can have a seasonal look, and the one it has now.
  bool hasSeasons = false;
  Map<String, dynamic>? season;

  /// Status codes for extra routes (default 200), keyed like extraRoutes.
  /// Read after the route runs, so a route can set its own status.
  Map<String, int> extraStatus = {};

  /// The schema's support entry (chat_url, guide_url), if any.
  Map<String, dynamic>? support;

  /// The schema's workflow_maps entries (filament.WorkflowMap).
  List<Map<String, dynamic>> workflowMaps = [];

  /// The schema's tenant_settings entry (Panel.Features), if any.
  Map<String, dynamic>? tenantSettings;

  /// The schema's ai_connector entry (Panel.MCP), if any.
  Map<String, dynamic>? aiConnector;

  /// The schema's tenant_features_admin entry (central panels), if any.
  Map<String, dynamic>? featuresAdmin;

  bool globalSearch = false;

  /// Tenants offered by /tenants; the active one follows X-Tenant-ID.
  List<Map<String, String>> tenants = [];
  String activeTenant = '';
  bool manageRoles = false;
  bool board = false;

  /// Boot offers English and Arabic; Accept-Language "ar" answers RTL.
  bool bilingual = false;
  bool reorderable = false;
  bool notificationsOn = false;
  bool topbarMeter = false;

  /// The receipt link action reloads the list when the app resumes.
  bool receiptRefreshOnReturn = false;

  /// Where item 1's receipt link action points.
  String itemReceiptLink = 'https://example.test/receipt/1';

  /// The items list has header actions: archive all (confirmed) and a
  /// discount on all (with a form).
  bool headerActions = false;

  /// Fields sent as resource_meta.bulk_edit.
  List<String> bulkEdit = [];
  bool history = false;
  bool savedViews = false;
  bool backgroundJobs = false;

  /// Items accept imports; [importRequests] keeps each request's body.
  bool canImport = false;

  /// The button after an import (Resource.AfterImport).
  Map<String, dynamic>? afterImport;
  String? importHelp;
  final List<String> importRequests = [];

  /// Account features sent in boot (auth.accounts); empty = none.
  Map<String, dynamic> accountFeatures = {};

  /// When true, signing in needs the code "123456" (two-factor step).
  bool twoFactorLogin = false;
  final List<String> resetRequests = [];

  /// Sign-ups received; /schema answers "email_unverified" while
  /// [emailUnverified] is true.
  final List<Map<String, dynamic>> registrations = [];
  bool emailUnverified = false;
  int verificationMails = 0;

  /// Sent as auth.sign_in in boot (code channels, social, verification
  /// policy); empty = password only.
  Map<String, dynamic> signInOptions = {};

  /// Sent as resource_meta.refreshes_panel of the items.
  bool itemsRefreshPanel = false;

  /// Merged into the brand (theme tokens).
  Map<String, dynamic> brandExtra = {};

  /// Sign-in codes the fake "sent": address -> channel. The code is always
  /// "424242".
  final Map<String, String> codesSent = {};

  /// Verification codes accepted at /email/verify ("777777").
  int emailCodeChecks = 0;

  /// Sent as layout and storefront in boot and schema.
  String? layout;
  Map<String, dynamic>? storefront;

  /// Versioned items: the form sends 'version' and PUT refuses a stale
  /// '_version' with 409 (edit-conflict tests).
  int? itemVersion;

  /// Bodies of inline cell saves.
  final List<Map<String, dynamic>> cellBodies = [];
  final List<Map<String, dynamic>> putBodies = [];

  /// Row meta merged into the list's row_meta by record id.
  Map<String, Map<String, dynamic>> extraRowMeta = {};

  /// The page the panel opens on (schema `start_page`), '' for none.
  String startPage = '';

  /// Panel.Offline.
  bool offline = false;

  /// Panel.BrowserTabs: the most tabs that stay open (null: no tabs).
  int? browserTabs;
  bool splitTabs = true;

  /// Panel.PagesInLayout.
  bool pagesInLayout = false;

  /// Pages the server lists in `client_pages`.
  List<String> clientPages = const [];

  /// Answers one request (for tests that wrap the client).
  Future<http.Response> handle(http.Request req) => _handle(req);

  http.Response _json(Object body, [int status = 200]) =>
      http.Response(json.encode(body), status,
          headers: {'content-type': 'application/json; charset=utf-8'});

  Future<http.Response> _handle(http.Request req) async {
    requests.add(req);
    final path = req.url.path.replaceFirst('/app/api', '');
    final delegated = delegationToken != null &&
        req.headers['X-Delegation-Token'] == delegationToken;
    final authed =
        req.headers['Authorization'] == 'Bearer token-1' || delegated;
    if (delegated && path == '/me') {
      return _json({
        'id': 'shadow-9',
        'name': 'Pat (Acme Partners)',
        'delegation': {
          'id': 'g1',
          'user_name': 'Pat',
          'on_behalf_of': 'Acme Partners',
          'tenant_id': 'acme',
          'tenant_name': 'Acme Ltd',
          'role': 'support',
          'expires_at': '2030-01-02T12:00:00Z',
          'return_url': '/partner',
        }
      });
    }
    if (delegated && path == '/delegation/end') {
      delegationEnded = true;
      return _json({'return_url': '/partner'});
    }
    final extra = extraRoutes['${req.method} $path'];
    if (extra != null && authed) {
      var body = extra(req);
      if (body is Future) body = (await body) as Object;
      return _json(body, extraStatus['${req.method} $path'] ?? 200);
    }

    if (path == '/boot') {
      return _json({
        'brand': {...brand, ...brandExtra},
        'brand_name': brand['name'],
        'theme': {'colors': colors},
        if (req.headers['Accept-Language'] == 'de')
          'ui_translations': {
            'Sign in': 'Anmelden',
            'Username or email': 'Benutzername oder E-Mail'
          },
        if (bilingual) ...{
          'supported_locales': ['en', 'ar'],
          'locale_labels': {'en': 'English', 'ar': 'العربية'},
          'locale': req.headers['Accept-Language'] == 'ar' ? 'ar' : 'en',
          'direction': req.headers['Accept-Language'] == 'ar' ? 'rtl' : 'ltr',
        },
        'auth': {
          'login': true,
          if (accountFeatures.isNotEmpty) 'accounts': accountFeatures,
          if (signInOptions.isNotEmpty) 'sign_in': signInOptions,
        },
        if (layout != null) 'layout': layout,
        if (offline) 'offline': true,
        if (storefront != null) 'storefront': storefront,
      });
    }
    if (path == '/login/code') {
      final body = json.decode(req.body) as Map;
      final address = '${body['address']}';
      if (!address.contains('@') && !address.startsWith('+')) {
        return _json({
          'error':
              'Enter a valid email address or a phone number with its country code (+94…).'
        }, 422);
      }
      codesSent[address] = '${body['channel']}';
      return _json({
        'status': 'code_sent',
        'channel': body['channel'],
        'masked': '${address[0]}•••',
        'expires_at': '2030-01-01T00:10:00Z',
        'retry_at': '2000-01-01T00:00:00Z',
      });
    }
    if (path == '/login/code/verify') {
      final body = json.decode(req.body) as Map;
      if (body['code'] != '424242' || !codesSent.containsKey(body['address'])) {
        return _json({'error': 'The code is not valid or has expired.'}, 401);
      }
      if (twoFactorLogin) {
        return _json({'two_factor': true, 'challenge': 'ch-1'});
      }
      return _json({
        'token': 'token-1',
        'user': {
          'id': '7',
          'login': body['address'],
          'name': body['name'] ?? 'Coded'
        }
      });
    }
    if (path == '/register') {
      final body = Map<String, dynamic>.from(json.decode(req.body) as Map);
      registrations.add(body);
      if (body['email'] == 'o@acme.test') {
        return _json({
          'error': 'An account with this email address already exists.',
          'errors': {
            'email': 'An account with this email address already exists.'
          }
        }, 422);
      }
      return _json({
        'token': 'token-1',
        'user': {'id': '9', 'login': body['email'], 'name': body['name']},
        'email_verified': !emailUnverified,
      }, 201);
    }
    if (path == '/forgot-password') {
      resetRequests.add('${(json.decode(req.body) as Map)['email']}');
      return _json(
          {'message': 'If an account uses that address, we sent a link.'});
    }
    final loginBody = path == '/login' || path == '/login/two-factor'
        ? json.decode(req.body) as Map
        : const {};
    if (path == '/login' &&
        twoFactorLogin &&
        loginBody['username'] == 'owner' &&
        loginBody['password'] == 'secret-pass') {
      return _json({'two_factor': true, 'challenge': 'ch-1'});
    }
    if (path == '/login/two-factor' &&
        (loginBody['challenge'] != 'ch-1' || loginBody['code'] != '123456')) {
      return _json({'error': 'The code is not valid.'}, 401);
    }
    if (path == '/login' || path == '/login/two-factor') {
      final body = path == '/login/two-factor'
          ? {'username': 'owner', 'password': 'secret-pass'}
          : loginBody;
      if (body['username'] == 'owner' && body['password'] == 'secret-pass') {
        return _json({
          'token': 'token-1',
          'user': {
            'id': '1',
            'login': 'owner',
            'name': 'Olivia Owner',
            'email': 'o@acme.test'
          }
        });
      }
      return _json({'error': 'Invalid credentials'}, 401);
    }
    if (!authed) return _json({'error': 'Unauthorized'}, 401);

    if (tenants.isNotEmpty) {
      final h = req.headers['X-Tenant-ID'];
      activeTenant =
          tenants.any((t) => t['key'] == h) ? h! : tenants.first['key']!;
    }
    if (path == '/tenants') {
      return _json({'active_tenant': activeTenant, 'tenants': tenants});
    }
    if (path == '/tenants/switch') {
      final key = '${(json.decode(req.body) as Map)['tenant']}';
      if (!tenants.any((t) => t['key'] == key)) {
        return _json({'error': 'Unknown tenant'}, 403);
      }
      return _json({'success': true, 'active_tenant': key});
    }
    if (path == '/logout') return _json({'status': 'logged_out'});
    if (path == '/email/verification-notification') {
      verificationMails++;
      return _json({'email_verified': !emailUnverified});
    }
    if (path == '/email/verify') {
      emailCodeChecks++;
      if ((json.decode(req.body) as Map)['code'] != '777777') {
        return _json({'error': 'The code is not valid or has expired.'}, 422);
      }
      emailUnverified = false;
      return _json({'email_verified': true});
    }
    if (path == '/me') {
      return _json({
        'id': '1',
        'name': 'Olivia Owner',
        'email_verified': !emailUnverified
      });
    }
    if (path == '/schema' &&
        emailUnverified &&
        signInOptions['verification'] != 'soft') {
      return _json({
        'error': 'Verify your email address to continue.',
        'email_unverified': true
      }, 403);
    }
    if (path == '/schema') return _json(_schema());
    if (path == '/widgets') return _json({'widgets': _widgets()});

    final hold = beforeTicketsList;
    if (hold != null && path == '/resources/tickets' && req.method == 'GET') {
      await hold(req);
    }
    final ticket = _tickets(req, path);
    if (ticket != null) return ticket;

    if (path == '/resources/items/import') {
      final body = utf8.decode(req.bodyBytes, allowMalformed: true);
      importRequests.add(body);
      final mapped = body.contains('"Mail":"email"');
      final dry = body.contains('name="dry_run"');
      final invalid = mapped ? 1 : 2;
      if (!dry) {
        return _json({
          'imported': 2 - invalid + 1,
          'failed': invalid,
          'rows': [
            {
              'row': 3,
              'errors': {'email': 'Enter a valid email.'}
            }
          ],
        });
      }
      return _json({
        'headers': ['Name', 'Mail'],
        'mapping': {'Name': 'name', 'Mail': mapped ? 'email' : ''},
        'fields': [
          {'name': 'name', 'label': 'Name', 'required': true},
          {'name': 'email', 'label': 'Email', 'required': true},
        ],
        'rows': [
          {
            'row': 2,
            'values': {'name': 'Bea', if (mapped) 'email': 'bea@x.io'},
            if (!mapped) 'errors': {'email': 'Required.'}
          },
          {
            'row': 3,
            'values': {'name': 'Cal', if (mapped) 'email': 'nope'},
            'errors': {'email': mapped ? 'Enter a valid email.' : 'Required.'}
          },
        ],
        'total': 2,
        'valid': 2 - invalid,
        'invalid': invalid,
        'problems': [],
      });
    }
    if (path == '/resources/items' && req.method == 'GET') {
      final of = req.url.queryParameters['_filter_values'];
      if (of != null) {
        return filterValues[of] == null
            ? _json({'error': 'No such filter'}, 404)
            : _json({'values': filterValues[of]});
      }
      return _json(_list(req.url.queryParameters));
    }
    if (path == '/resources/items/form') {
      return _form(req.url.queryParameters['id'], {
        for (final e in req.url.queryParameters.entries)
          if (e.key.startsWith('fill['))
            e.key.substring(5, e.key.length - 1): e.value
      });
    }
    if (path == '/resources/items/form/field-action') {
      return _json(fieldActionAnswer, fieldActionStatus);
    }
    if (path == '/resources/items/form/options/create') {
      if (req.method == 'GET') {
        return _json({
          'mode': 'create',
          'schema': [
            {
              'kind': 'field',
              'type': 'text',
              'name': 'name',
              'label': 'Name',
              'required': true
            }
          ],
          'state': {},
          'abilities': {'create': true},
        });
      }
      final body = jsonDecode(req.body) as Map<String, dynamic>;
      final name = '${body['name'] ?? ''}'.trim();
      if (name.isEmpty) {
        return _json({
          'error': 'Validation failed',
          'errors': {'name': 'The Name field is required.'}
        }, 422);
      }
      createdCategories.add(name);
      return _json({
        'option': {'value': '${100 + createdCategories.length}', 'label': name}
      }, 201);
    }
    if (path == '/resources/items/form/options') {
      final q = (req.url.queryParameters['q'] ?? '').toLowerCase();
      const all = [
        {'value': '40', 'label': 'Agasthi Traders'},
        {'value': '41', 'label': 'Bright Metals'},
      ];
      return _json({
        'options':
            all.where((o) => o['label']!.toLowerCase().contains(q)).toList()
      });
    }
    if (path == '/resources/items' && req.method == 'POST') {
      if (rejectNextSaveWith != null) {
        final errors = rejectNextSaveWith!;
        rejectNextSaveWith = null;
        return _json({'error': errors.values.first, 'errors': errors}, 422);
      }
      if (failNextSaveWith != null) {
        final message = failNextSaveWith!;
        failNextSaveWith = null;
        return _json({'error': message}, 409);
      }
      final data = Map<String, dynamic>.from(json.decode(req.body) as Map);
      data['id'] = items.length + 1;
      items.add(data);
      return _json({'success': true, 'id': data['id']}, 201);
    }
    final head =
        RegExp(r'^/resources/items/actions/(\w+)(/form)?$').firstMatch(path);
    if (head != null) {
      if (head.group(2) != null) {
        return _json({
          'mode': 'action',
          'schema': [
            {
              'kind': 'field',
              'type': 'number',
              'name': 'percent',
              'label': 'Percent',
              'required': true
            },
          ],
        });
      }
      if (head.group(1) == 'archive_all') {
        for (final i in items) {
          i['archived'] = true;
        }
        return _json({'success': true, 'message': 'All archived'});
      }
      final pct = num.parse('${(json.decode(req.body) as Map)['percent']}');
      for (final i in items) {
        i['price'] = (i['price'] as num) * (100 - pct) / 100;
      }
      return _json({'success': true, 'message': 'Discounted'});
    }
    final act = RegExp(r'^/resources/items/(\d+)/actions/(\w+)(/form)?$')
        .firstMatch(path);
    if (act != null) {
      final item = items.firstWhere((i) => '${i['id']}' == act.group(1));
      if (act.group(3) != null) {
        return _json({
          'mode': 'action',
          'schema': [
            {
              'kind': 'field',
              'type': 'number',
              'name': 'percent',
              'label': 'Percent',
              'required': true
            },
          ],
        });
      }
      if (act.group(2) == 'archive') {
        item['archived'] = true;
        return _json({'success': true, 'message': 'Archived'});
      }
      final pct = num.parse('${(json.decode(req.body) as Map)['percent']}');
      item['price'] = (item['price'] as num) * (100 - pct) / 100;
      return _json({'success': true, 'message': 'Discount applied'});
    }
    if (path == '/resources/items/bulk') {
      final ids = (json.decode(req.body) as Map)['ids'] as List;
      items.removeWhere((i) => ids.contains('${i['id']}'));
      return _json({'success': true});
    }
    final relAct =
        RegExp(r'^/resources/items/(\d+)/relations/barcodes/actions/(\w+)$')
            .firstMatch(path);
    if (relAct != null && req.method == 'POST') {
      generatedBarcodes++;
      return _json({'success': true, 'message': '1 barcode generated'});
    }
    final rel = RegExp(
            r'^/resources/items/(\d+)/relations(/variants|/barcodes)?(/form)?(/(\d+))?$')
        .firstMatch(path);
    if (rel != null) {
      final parent = int.parse(rel.group(1)!);
      final mine = variants.where((v) => v['item_id'] == parent).toList();
      if (rel.group(2) == null) {
        return _json({
          'relations': [
            {
              'relationship': 'variants',
              'title': 'Variants',
              'has_form': true,
              'abilities': {'create': true, 'update': true, 'delete': true},
              'columns': [
                ...extraVariantColumns,
                {'name': 'sku', 'label': 'SKU', 'type': 'text'},
                {'name': 'price', 'label': 'Price', 'type': 'money'},
              ],
            },
            {
              'relationship': 'barcodes',
              'title': 'Barcodes',
              'has_form': false,
              'abilities': {},
              'columns': [
                {'name': 'code', 'label': 'Barcode', 'type': 'text'},
              ],
              'header_actions': [
                {
                  'name': 'generate',
                  'label': 'Generate barcodes',
                  'icon': 'qrcode',
                  'requires_confirmation': true,
                  'modal_description': 'Adds a barcode to every variant.',
                },
              ],
              'table': {
                'actions': [
                  {
                    'name': 'print',
                    'label': 'Print labels',
                    'icon': 'printer',
                    'link': true,
                    'custom': true
                  },
                ],
              },
            },
          ],
        });
      }
      if (rel.group(2) == '/barcodes') {
        return _json({
          'data': [
            {'id': 1, 'code': 'BC-$parent'},
            for (var i = 0; i < generatedBarcodes; i++)
              {'id': 2 + i, 'code': 'GEN-$i'},
          ],
          'total': 1 + generatedBarcodes,
          'row_meta': {
            '1': {
              'links': {'print': 'https://shop.test/print/labels/$parent'}
            }
          },
        });
      }
      final schema = [
        {
          'kind': 'field',
          'type': 'text',
          'name': 'sku',
          'label': 'SKU',
          'required': true
        },
        {'kind': 'field', 'type': 'number', 'name': 'price', 'label': 'Price'},
        ...extraVariantFields,
      ];
      if (rel.group(3) != null) {
        final childId = req.url.queryParameters['child_id'];
        if (childId == null) {
          return _json({
            'mode': 'create',
            'schema': schema,
            'state': {},
            'abilities': {'create': true}
          });
        }
        final child = mine.where((v) => '${v['id']}' == childId);
        if (child.isEmpty) return _json({'error': 'Record not found'}, 404);
        return _json({
          'mode': 'edit',
          'schema': schema,
          'state': child.first,
          'abilities': {'update': true, 'delete': true}
        });
      }
      final childId = rel.group(5);
      if (childId == null && req.method == 'GET') {
        return _json({
          'data': mine,
          'total': mine.length,
          if (variantRowMeta.isNotEmpty) 'row_meta': variantRowMeta,
        });
      }
      if (childId == null && req.method == 'POST') {
        final data = Map<String, dynamic>.from(json.decode(req.body) as Map);
        variants.add({...data, 'id': 100 + variants.length, 'item_id': parent});
        return _json({'success': true}, 201);
      }
      final index = variants
          .indexWhere((v) => '${v['id']}' == childId && v['item_id'] == parent);
      if (index < 0) return _json({'error': 'Record not found'}, 404);
      if (req.method == 'DELETE') {
        variants.removeAt(index);
      } else {
        variants[index]
            .addAll(Map<String, dynamic>.from(json.decode(req.body) as Map));
      }
      return _json({'success': true});
    }
    final cell = RegExp(r'^/resources/items/(\d+)/cell$').firstMatch(path);
    if (cell != null) {
      final body = Map<String, dynamic>.from(json.decode(req.body) as Map);
      cellBodies.add({...body});
      final sent = body['_version'];
      if (itemVersion != null && sent != null && sent != '$itemVersion') {
        return _json({
          'error': 'This record was changed by someone else.',
          'conflict': true,
          'version': '$itemVersion',
        }, 409);
      }
      items.firstWhere(
              (i) => '${i['id']}' == cell.group(1))['${body['column']}'] =
          body['value'];
      if (itemVersion != null) itemVersion = itemVersion! + 1;
      return _json({
        'success': true,
        if (itemVersion != null) 'version': '$itemVersion',
      });
    }
    final one = RegExp(r'^/resources/items/(\d+)$').firstMatch(path);
    if (one != null) {
      final index = items.indexWhere((i) => '${i['id']}' == one.group(1));
      if (index < 0) return _json({'error': 'Record not found'}, 404);
      if (req.method == 'GET') {
        return _json({'data': items[index], 'relations': []});
      }
      if (req.method == 'DELETE') {
        items.removeAt(index);
        return _json({'success': true});
      }
      if (req.method == 'PUT') {
        final body = Map<String, dynamic>.from(json.decode(req.body) as Map);
        putBodies.add({...body});
        final sent = body.remove('_version');
        if (itemVersion != null && sent != null && sent != '$itemVersion') {
          return _json({
            'error':
                'This record was changed by someone else after you opened it.',
            'version': '$itemVersion',
          }, 409);
        }
        items[index].addAll(body);
        if (itemVersion != null) itemVersion = itemVersion! + 1;
        return _json({'success': true});
      }
    }
    return _json({'error': 'Not found: ${req.method} $path'}, 404);
  }

  http.Response? _tickets(http.Request req, String path) {
    if (path == '/resources/tickets' && req.method == 'GET') {
      return _json({
        'data': tickets,
        'total': tickets.length,
        'page': 1,
        'per_page': 25,
        if (ticketsPoll.isNotEmpty) 'poll': ticketsPoll,
        if (ticketsBadge.isNotEmpty) 'badge': ticketsBadge,
        'row_meta': {
          for (final t in tickets)
            '${t['id']}': {
              'update': ticketRowUpdate,
              if (ticketRowView != null) 'view': ticketRowView,
              'delete': false,
              'actions': ticketRowActions,
              if (ticketLinks.isNotEmpty) 'links': ticketLinks,
              if (t == tickets.first && ticketDisplay.isNotEmpty)
                'display': ticketDisplay,
              if (t == tickets.first && ticketAudio.isNotEmpty)
                'audio': ticketAudio,
            },
        },
      });
    }
    if (path == '/resources/tickets' && req.method == 'POST') {
      final body = json.decode(req.body) as Map;
      tickets.add({...tickets.first, ...body, 'id': 77});
      return _json({'success': true, 'id': 77}, 201);
    }
    if (path == '/resources/tickets/form' && req.method == 'GET') {
      final id = req.url.queryParameters['id'];
      final found = tickets.where((t) => '${t['id']}' == id);
      return _json({
        'mode': id == null ? 'create' : 'edit',
        'schema': ticketFormFields,
        'state': found.isEmpty ? {} : found.first,
        'abilities': {'update': true},
      });
    }
    final audio =
        RegExp(r'^/resources/tickets/(\d+)/audio/(\w+)$').firstMatch(path);
    if (audio != null) {
      if (!tickets.any((t) => '${t['id']}' == audio.group(1))) {
        return _json({'error': 'Record not found'}, 404);
      }
      final link = audioLink;
      if (link != null && req.url.queryParameters['link'] == '1') {
        return _json({'url': link});
      }
      return http.Response.bytes(audioBytes, 200,
          headers: {'content-type': audioMime});
    }
    final one = RegExp(r'^/resources/tickets/(\d+)$').firstMatch(path);
    if (one != null && req.method == 'GET') {
      final found = tickets.where((t) => '${t['id']}' == one.group(1));
      if (found.isEmpty) return _json({'error': 'Record not found'}, 404);
      return _json({
        'data': found.first,
        'relations': [],
        'infolist': ticketInfolist,
        'row': ticketRow,
        if (ticketPoll.isNotEmpty) 'poll': ticketPoll,
      });
    }
    return null;
  }

  Map<String, dynamic> _list(Map<String, String> q) {
    var rows = [...items];
    final search = (q['search'] ?? '').toLowerCase();
    if (search.isNotEmpty) {
      rows = rows
          .where((r) => '${r['name']}'.toLowerCase().contains(search))
          .toList();
    }
    if (q['filter_status'] != null) {
      rows = rows.where((r) => r['status'] == q['filter_status']).toList();
    }
    if (q['sort'] != null) {
      rows.sort((a, b) => '${a[q['sort']]}'.compareTo('${b[q['sort']]}'));
      if (q['direction'] == 'desc') rows = rows.reversed.toList();
    }
    final perPage = int.parse(q['per_page'] ?? '25');
    final page = int.parse(q['page'] ?? '1');
    final start = (page - 1) * perPage;
    final page0 = start >= rows.length
        ? <Map<String, dynamic>>[]
        : rows.sublist(start, (start + perPage).clamp(0, rows.length));
    return {
      if (listSummaries != null) 'summaries': listSummaries,
      if (listFacets != null) 'facets': listFacets,
      'row_meta': {
        for (final r in page0)
          '${r['id']}': {
            'update': r['id'] != 2,
            'delete': r['id'] != 2,
            if (itemVersion != null) 'version': '$itemVersion',
            ...?extraRowMeta['${r['id']}'],
            'actions': [
              if (r['archived'] != true) 'archive',
              'discount',
              if (r['id'] == 1) 'receipt',
            ],
            if (r['id'] == 1) 'links': {'receipt': itemReceiptLink},
          },
      },
      'data': start >= rows.length
          ? []
          : rows.sublist(start, (start + perPage).clamp(0, rows.length)),
      'total': rows.length,
      'page': page,
      'per_page': perPage,
    };
  }

  http.Response _form(String? id, [Map<String, String> fill = const {}]) {
    final schema = [
      {
        'kind': 'section',
        'heading': 'Item',
        'description': 'Basic details',
        'children': [
          {
            'kind': 'grid',
            'columns': 2,
            'children': [
              {
                'kind': 'field',
                'type': 'text',
                'name': 'code',
                'label': 'Code',
                'required': true,
                'max_length': 10
              },
              {
                'kind': 'field',
                'type': 'text',
                'name': 'name',
                'label': 'Name',
                'required': true
              },
              {
                'kind': 'field',
                'type': 'number',
                'name': 'price',
                'label': 'Price',
                'prefix': 'Rs.',
                'default': 0
              },
              {
                'kind': 'field',
                'type': 'select',
                'name': 'category_id',
                'label': 'Category',
                'options': [
                  {'value': '1', 'label': 'Necklaces'},
                  {'value': '2', 'label': 'Jewellery'}
                ],
                if (creatableCategory)
                  'create_option': {
                    'label': 'Create category',
                    'resource': 'categories'
                  },
              },
              {
                'kind': 'field',
                'type': 'select',
                'name': 'supplier_id',
                'label': 'Supplier',
                'remote': true,
                'searchable': true
              },
            ],
          },
          {
            'kind': 'field',
            'type': 'textarea',
            'name': 'remarks',
            'label': 'Remarks',
            'rows': 2,
            if (remarksActions.isNotEmpty) 'actions': remarksActions,
          },
          {
            'kind': 'field',
            'type': 'toggle',
            'name': 'is_active',
            'label': 'Active',
            'default': true
          },
          ...moreFields,
        ],
      },
      ...extraFormFields,
    ];
    if (id == null) {
      if (!canCreate) {
        return _json({'error': '403 Forbidden: Access denied'}, 403);
      }
      return _json({
        'mode': 'create',
        'schema': schema,
        'state': fill,
        'abilities': {'create': true}
      });
    }
    final match = items.where((i) => '${i['id']}' == id);
    if (match.isEmpty) return _json({'error': 'Record not found'}, 404);
    return _json({
      'mode': 'edit',
      'schema': schema,
      'state': match.first,
      'option_labels': {
        'supplier_id': 'Agasthi Traders',
        ...extraOptionLabels
      },
      'abilities': {'view': true, 'update': true, 'delete': canDelete},
      if (itemVersion != null) 'version': '$itemVersion',
      if (formFiles.isNotEmpty) 'files': formFiles,
    });
  }

  List<Map<String, dynamic>> _widgets() => [
        {
          'type': 'stats_overview',
          'stats': [
            {
              'label': 'Sales Today',
              'value': '12,500.00',
              'description': '8 bills',
              'color': 'primary'
            },
            {
              'label': 'Low Stock',
              'value': '3',
              'description': 'Items needing attention',
              'color': 'warning'
            },
          ],
        },
        ...extraWidgets,
      ];

  Map<String, dynamic> _schema() => {
        if (browserTabs != null) 'browser_tabs': {
            'max': browserTabs,
            'split': splitTabs
          },
        'pages_in_layout': pagesInLayout,
        'path': panelPath,
        'global_search': {'enabled': globalSearch},
        if (sidebar != null) 'sidebar': sidebar,
        if (tenants.isNotEmpty) 'tenancy': true,
        if (tenants.isNotEmpty) 'tenant': activeTenant,
        'manage_roles': manageRoles,
        if (tenantSettings != null) 'tenant_settings': tenantSettings,
        if (aiConnector != null) 'ai_connector': aiConnector,
        if (featuresAdmin != null) 'tenant_features_admin': featuresAdmin,
        if (support != null) 'support': support,
        'workflow_maps': workflowMaps,
        'notifications': notificationsOn,
        'topbar_meter': topbarMeter,
        if (hasSeasons) 'season': season,
        'saved_views': savedViews,
        'background_jobs': backgroundJobs,
        if (startPage != '') 'start_page': startPage,
        'client_pages': [
          for (final id in clientPages) {'id': id, 'label': id}
        ],
        'brand': {...brand, ...brandExtra},
        'brand_name': brand['name'],
        'theme': {'colors': colors},
        if (layout != null) 'layout': layout,
        if (storefront != null) 'storefront': storefront,
        'navigation': navigation,
        'widgets': _widgets(),
        'export': {'max_rows': 1000},
        'currency': 'LKR',
        'resources': [
          {
            'slug': 'items',
            'model_name': 'Item',
            'plural_model_name': 'Items',
            'icon': 'cube',
            'group': 'Catalogue',
            'relations': [
              {'relationship': 'variants', 'title': 'Variants'},
              {'relationship': 'barcodes', 'title': 'Barcodes'},
            ],
            'per_page': 2,
            'per_page_options': [2, 25, 50],
            'columns': [
              {
                'name': 'code',
                'label': 'Code',
                'type': 'text',
                'sortable': true,
                'copyable': true
              },
              {
                'name': 'name',
                'label': 'Name',
                'type': 'text',
                'sortable': true,
                'weight': 'bold'
              },
              {'name': 'price', 'label': 'Price', 'type': 'money'},
              {
                'name': 'status',
                'label': 'Status',
                'type': 'badge',
                'colors': {'live': 'success', 'draft': 'warning'}
              },
              {
                'name': 'is_active',
                'label': 'Active',
                'type': 'toggle',
                'editable': true
              },
              {
                'name': 'secret',
                'label': 'Hidden',
                'type': 'text',
                'toggled_hidden_by_default': true
              },
              ...extraColumns,
            ],
            'filters': [
              {
                'name': 'status',
                'label': 'Status',
                'type': 'select',
                'column': 'status',
                'options': [
                  {'value': 'live', 'label': 'Live'},
                  {'value': 'draft', 'label': 'Draft'}
                ],
              },
              ...extraFilters,
            ],
            ...itemsResourceExtras,
          },
          if (withTickets)
            {
              'slug': 'tickets',
              'model_name': 'Ticket',
              'plural_model_name': 'Tickets',
              'icon': 'inbox',
              'group': 'Catalogue',
              'relations': [],
              'per_page': 25,
              'per_page_options': [25],
              'has_infolist': ticketsHasInfolist,
              if (ticketsBadge.isNotEmpty) 'badge': ticketsBadge,
              if (ticketsTabs.isNotEmpty) 'tabs_enabled': true,
              if (ticketsTabs.isNotEmpty) 'tabs': ticketsTabs,
              'columns': [
                {'name': 'subject', 'label': 'Subject', 'type': 'text'},
                {'name': 'status', 'label': 'Status', 'type': 'text'},
                ...ticketExtraColumns,
              ],
              'filters': [],
              ...ticketsResourceExtras,
            },
          ...extraResources,
        ],
        'resource_meta': {
          if (withTickets)
            'tickets': {
              'has_form': true,
              ...ticketsMetaExtras,
              'table': {
                'actions': ticketActions,
                if (ticketHeaderActions.isNotEmpty)
                  'header_actions': ticketHeaderActions,
                if (ticketBulkActions.isNotEmpty)
                  'bulk_actions': ticketBulkActions,
              },
            },
          'items': {
            'has_form': true,
            if (editAfterCreate) 'after_create': 'edit',
            if (itemsRefreshPanel) 'refreshes_panel': true,
            if (afterImport != null) 'after_import': afterImport,
            if (importHelp != null) 'import_help': importHelp,
            if (bulkEdit.isNotEmpty) 'bulk_edit': bulkEdit,
            if (board) 'board': {'field': 'status'},
            'abilities': {
              'create': canCreate,
              'delete_any': canDelete,
              if (history) 'history': true,
              if (canImport) 'import': true,
            },
            'table': {
              if (reorderable) 'reorderable': true,
              if (columnFilters) 'column_filters': true,
              if (totalsOnly) 'totals_only': true,
              'actions': [
                {'name': 'view'},
                {'name': 'edit'},
                {'name': 'delete'},
                {
                  'name': 'archive',
                  'label': 'Archive',
                  'custom': true,
                  'requires_confirmation': true,
                  'modal_heading': 'Archive item?'
                },
                {
                  'name': 'discount',
                  'label': 'Apply discount',
                  'custom': true,
                  'has_form': true,
                  'modal_description': 'Reduce the price by a percentage.'
                },
                {
                  'name': 'receipt',
                  'label': 'Receipt',
                  'custom': true,
                  'link': true,
                  if (receiptRefreshOnReturn) 'refresh_on_return': true,
                },
              ],
              'bulk_actions': [
                {'name': 'delete_bulk'}
              ],
              'header_actions': [
                if (headerActions) ...[
                  {
                    'name': 'archive_all',
                    'label': 'Archive all',
                    'custom': true,
                    'requires_confirmation': true,
                    'modal_description': 'Archive every item?'
                  },
                  {
                    'name': 'discount_all',
                    'label': 'Discount all',
                    'custom': true,
                    'has_form': true
                  },
                  {'name': 'help', 'label': 'Help', 'url': '/help'},
                ],
              ],
            },
          },
        },
      };
}
