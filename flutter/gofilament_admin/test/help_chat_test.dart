import 'dart:convert';

// Flutter 3.47 deprecates this library for package:material_ui.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:gofilament_admin/src/help/help_chat.dart';
import 'package:golaravel/golaravel.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

/// A panel with the help chat on: `/help/config` and `/help/tickets`
/// answer, and a second user ("other") can sign in.
FakePanel helpPanel({bool support = true}) {
  final panel = FakePanel();
  if (support) panel.support = {'chat_url': '/app/api/help'};
  panel.extraRoutes['GET /help/config'] = (_) => {
        'max_message_len': 2000,
        'max_recording_bytes': 1000000,
        'max_recording_seconds': 60,
        'voice': false,
      };
  panel.extraRoutes['GET /help/tickets'] = (_) => {'tickets': []};
  return panel;
}

/// The admin over [panel], signed in as the owner at [size].
Future<AdminController> pumpSignedIn(WidgetTester tester, FakePanel panel,
    {Size size = const Size(1280, 800)}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = AdminApi(
      baseUrl: 'http://acme.test/app',
      client: MockClient((req) async {
        if (req.url.path == '/app/api/login' &&
            (json.decode(req.body) as Map)['username'] == 'other') {
          return http.Response(
              json.encode({
                'token': 'token-1',
                'user': {'id': '2', 'login': 'other', 'name': 'Omar Other'},
              }),
              200,
              headers: {'content-type': 'application/json'});
        }
        return panel.handle(req);
      }),
      store: MemorySessionStore());
  final admin = AdminController(api: api);
  await tester.pumpWidget(GoFilamentAdmin(controller: admin));
  await tester.pumpAndSettle();
  await signIn(tester);
  return admin;
}

Future<void> openHelp(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('help-button')));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('noHelpButtonWithoutChatUrl', (tester) async {
    final admin = await pumpSignedIn(tester, helpPanel(support: false));
    expect(find.byType(AdminShell), findsOneWidget);
    expect(find.byType(HelpButton), findsNothing);
    expect(admin.helpChatUrl, isNull);
    expect(admin.helpGuideUrl, isNull);
  });

  testWidgets('the schema urls resolve against the server', (tester) async {
    final panel = helpPanel()
      ..support = {
        'chat_url': '/app/api/help',
        'guide_url': '/app/api/help/guide',
      };
    final admin = await pumpSignedIn(tester, panel);
    expect(admin.helpChatUrl, Uri.parse('http://acme.test/app/api/help'));
    expect(
        admin.helpGuideUrl, Uri.parse('http://acme.test/app/api/help/guide'));
    expect(find.byType(HelpButton), findsOneWidget);
  });

  testWidgets('helpOpensWindowOnWide', (tester) async {
    final panel = helpPanel();
    await pumpSignedIn(tester, panel);
    await openHelp(tester);

    expect(find.byType(SupportChat), findsOneWidget);
    final window = find.byKey(const Key('help-window'));
    expect(find.descendant(of: window, matching: find.byType(SupportChat)),
        findsOneWidget);
    final size = tester.getSize(window);
    expect(size.width, lessThanOrEqualTo(400));
    expect(size.height, lessThanOrEqualTo(600));
    // the shell stays visible beside the window
    expect(find.byType(AdminShell), findsOneWidget);
    expect(find.byKey(const Key('sidebar-expanded')), findsOneWidget);
    expect(find.byType(BottomSheet), findsNothing);

    // the chat loaded through /help with the admin's credentials
    final config =
        panel.requests.where((r) => r.url.path == '/app/api/help/config');
    expect(config, isNotEmpty);
    expect(config.last.headers['Authorization'], 'Bearer token-1');
    expect(find.text('No conversations yet.'), findsOneWidget);

    await tester.tap(find.byKey(const Key('help-minimise')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('help-window')), findsNothing);
    expect(find.byKey(const Key('help-button')), findsOneWidget);
  });

  testWidgets('helpOpensSheetOnPhone', (tester) async {
    await pumpSignedIn(tester, helpPanel(), size: const Size(375, 812));
    await openHelp(tester);

    final sheet = find.byKey(const Key('help-sheet'));
    expect(sheet, findsOneWidget);
    expect(find.descendant(of: sheet, matching: find.byType(SupportChat)),
        findsOneWidget);
    expect(find.byKey(const Key('help-window')), findsNothing);
    // the whole height between the system bars
    final view = tester.view;
    final safe =
        (view.padding.top + view.padding.bottom) / view.devicePixelRatio;
    expect(tester.getSize(sheet).height, 812 - safe);
    expect(tester.getBottomLeft(sheet).dy,
        812 - view.padding.bottom / view.devicePixelRatio);

    await tester.tap(find.byKey(const Key('help-close')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('help-sheet')), findsNothing);
  });

  testWidgets('reopenKeepsController', (tester) async {
    final admin = await pumpSignedIn(tester, helpPanel());
    await openHelp(tester);
    final help = admin.help;
    expect(help.open, isTrue);
    final chat = help.chat;
    expect(chat, isNotNull);

    await tester.tap(find.byKey(const Key('help-close')));
    await tester.pumpAndSettle();
    expect(help.open, isFalse);
    expect(find.byType(SupportChat), findsNothing);

    await openHelp(tester);
    expect(help.open, isTrue);
    expect(help.chat, same(chat));
  });

  testWidgets('freshChatAfterUserOrTenantChange', (tester) async {
    final panel = helpPanel()
      ..tenants = [
        {'key': 'acme', 'name': 'Acme'},
        {'key': 'globex', 'name': 'Globex'},
      ];
    final admin = await pumpSignedIn(tester, panel);
    await openHelp(tester);
    final help = admin.help;
    final first = help.chat!;

    // another person signs in on this device
    await admin.logout();
    await tester.pumpAndSettle();
    expect(help.chat, isNull);
    expect(help.client, isNull);
    expect(help.open, isFalse);
    expect(() => first.addListener(() {}), throwsFlutterError,
        reason: 'the old chat is disposed');
    await tester.enterText(find.byKey(const Key('login-username')), 'other');
    await tester.enterText(
        find.byKey(const Key('login-password')), 'secret-pass');
    await tester.tap(find.byKey(const Key('login-submit')));
    await tester.pumpAndSettle();
    expect(admin.user['id'], '2');
    final second = admin.help.chat;
    expect(second, isNotNull);
    expect(second, isNot(same(first)));

    // a tenant switch starts another chat, in that tenant
    await openHelp(tester);
    await admin.switchTenant('globex');
    await tester.pumpAndSettle();
    final third = admin.help.chat;
    expect(third, isNotNull);
    expect(third, isNot(same(second)));
    expect(() => second!.addListener(() {}), throwsFlutterError);
    await openHelp(tester);
    final config =
        panel.requests.where((r) => r.url.path == '/app/api/help/config').last;
    expect(config.headers['X-Tenant-ID'], 'globex');
  });

  testWidgets('collapseAndRestore', (tester) async {
    final admin = await pumpSignedIn(tester, helpPanel());
    await openHelp(tester);
    final help = admin.help;

    help.collapseForWalk();
    await tester.pumpAndSettle();
    expect(help.open, isFalse);
    expect(help.collapsedForWalk, isTrue);
    expect(find.byKey(const Key('help-window')), findsNothing);
    help.restoreAfterWalk();
    await tester.pumpAndSettle();
    expect(help.open, isTrue);
    expect(help.collapsedForWalk, isFalse);
    expect(find.byKey(const Key('help-window')), findsOneWidget);

    // closed before the walk: stays closed
    help.hide();
    help.collapseForWalk();
    expect(help.collapsedForWalk, isFalse);
    help.restoreAfterWalk();
    await tester.pumpAndSettle();
    expect(help.open, isFalse);
    expect(find.byKey(const Key('help-window')), findsNothing);
  });

  testWidgets('a walk collapses and reopens the phone sheet', (tester) async {
    final admin =
        await pumpSignedIn(tester, helpPanel(), size: const Size(375, 812));
    await openHelp(tester);
    admin.help.collapseForWalk();
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('help-sheet')), findsNothing);
    admin.help.restoreAfterWalk();
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('help-sheet')), findsOneWidget);
  });

  testWidgets('signing out takes the phone sheet away', (tester) async {
    final admin =
        await pumpSignedIn(tester, helpPanel(), size: const Size(375, 812));
    await openHelp(tester);
    expect(find.byKey(const Key('help-sheet')), findsOneWidget);
    await admin.logout();
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('help-sheet')), findsNothing);
    expect(find.byType(SupportChat), findsNothing);
    expect(find.byKey(const Key('login-username')), findsOneWidget);
  });

  testWidgets('the chat speaks the admin language when it can', (tester) async {
    final admin = await pumpSignedIn(tester, helpPanel());
    expect(admin.help.language, 'en');
    expect(admin.help.chat!.language, 'en');
  });

  test('a 401 from /help does not sign the admin out', () async {
    final panel = helpPanel();
    panel.extraRoutes['GET /help/config'] = (_) => {'error': 'unauthorized'};
    panel.extraStatus['GET /help/config'] = 401;
    final api = panel.api();
    await api.login('owner', 'secret-pass');
    final admin = AdminController(api: api)
      ..schema = {
        'support': {'chat_url': '/app/api/help'}
      }
      ..stage = AdminStage.signedIn;
    final help = HelpController(admin: admin);
    await help.chat!.start();
    expect(help.chat!.error, isA<GoLaravelHttpError>());
    expect(admin.stage, AdminStage.signedIn);
    expect(api.isAuthenticated, isTrue);
    help.dispose();
  });
}
