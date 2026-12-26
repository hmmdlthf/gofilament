import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

/// One device: what it keeps outlives each start of the app.
class Device {
  Device(this.panel);

  final FakePanel panel;
  final prefs = MemorySessionStore();
  final store = MemoryOfflineStore();

  /// What stands in for the server: null is the panel itself.
  Future<http.Response> Function(http.Request)? instead;
  void unplug() => instead =
      (r) async => throw http.ClientException('Failed to fetch', r.url);
  void plug() => instead = null;

  AdminController start() => AdminController(
        api: AdminApi(
            baseUrl: 'http://acme.test/app',
            client: MockClient((r) => instead?.call(r) ?? panel.handle(r)),
            store: prefs),
        pages: [
          AdminPage(
              id: 'till', label: 'Till', builder: (_, __) => const Text('till'))
        ],
        deviceStore: store,
      );
}

void main() {
  late FakePanel panel;
  late Device device;
  AdminController? running;

  setUp(() {
    panel = FakePanel()..offline = true;
    device = Device(panel);
  });
  tearDown(() {
    running?.dispose();
    running = null;
  });

  Future<AdminController> open(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1400, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    // the app that was open is closed
    await tester.pumpWidget(const SizedBox());
    running?.dispose();
    final admin = running = device.start();
    await tester.pumpWidget(GoFilamentAdmin(key: UniqueKey(), controller: admin));
    await tester.pumpAndSettle();
    return admin;
  }

  testWidgets('opens without the server, and notices when it is back',
      (tester) async {
    await open(tester);
    await signIn(tester);
    expect(find.byKey(const Key('offline-banner')), findsNothing);

    device.unplug();
    final admin = await open(tester);
    expect(admin.stage, AdminStage.signedIn);
    expect(admin.isOffline, isTrue);
    expect(find.text('Acme Stores'), findsWidgets);
    expect(find.byKey(const Key('offline-banner')), findsOneWidget);
    await tester.tap(find.byKey(const Key('nav-page:till')));
    await tester.pumpAndSettle();
    expect(find.text('till'), findsOneWidget);

    device.plug();
    await tester.pump(const Duration(seconds: 16));
    await tester.pumpAndSettle();
    expect(admin.isOffline, isFalse);
    expect(find.byKey(const Key('offline-banner')), findsNothing);
    expect(find.text('till'), findsOneWidget, reason: 'the page stays open');
  });

  testWidgets('a gateway error and a Wi-Fi sign-in page are not the server',
      (tester) async {
    await open(tester);
    await signIn(tester);
    for (final answer in [
      http.Response('<html>Bad gateway</html>', 502),
      http.Response('<html>Welcome to the hotel</html>', 200),
    ]) {
      device.instead = (_) async => answer;
      expect((await open(tester)).isOffline, isTrue);
    }
    device.plug();
    expect((await open(tester)).isOffline, isFalse);
  });

  testWidgets('a session that ran out opens only while the server is away',
      (tester) async {
    await open(tester);
    await signIn(tester);
    final key = 'gofilament:acme.test/app:session';
    final session = json.decode((await device.prefs.read(key))!) as Map;
    session['expires_at'] = '2020-01-01T00:00:00Z';
    await device.prefs.write(key, json.encode(session));

    device.unplug();
    expect((await open(tester)).stage, AdminStage.signedIn);
    device.plug();
    expect((await open(tester)).stage, AdminStage.signedOut);
  });

  testWidgets('signing out removes what the user could see, and no more',
      (tester) async {
    final admin = await open(tester);
    await signIn(tester);
    await admin.userStore!.write({'items': 'secret'});
    await admin.offlineStore!.write({'unsent': 'a sale'});
    await admin.logout();
    expect(device.store.values.values, ['a sale']);

    device.unplug();
    final after = await open(tester);
    expect(after.stage, AdminStage.failed);
    device.plug();
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(after.stage, AdminStage.signedOut);
  });

  testWidgets('a session the server ended does not open offline either',
      (tester) async {
    final admin = await open(tester);
    await signIn(tester);
    device.instead = (_) async => http.Response('{"error":"Signed out"}', 401);
    await expectLater(admin.api.me(), throwsA(isA<ApiException>()));
    await tester.pumpAndSettle();
    device.unplug();
    expect((await open(tester)).stage, AdminStage.failed);
  });

  testWidgets('keeps nothing when the panel does not work offline',
      (tester) async {
    panel.offline = false;
    final admin = await open(tester);
    await signIn(tester);
    expect(admin.offlineStore, isNull);
    expect(device.store.values, isEmpty);
    device.unplug();
    expect((await open(tester)).stage, AdminStage.failed);
  });

  testWidgets('switched off again, it removes what it kept', (tester) async {
    await open(tester);
    await signIn(tester);
    expect(device.store.values, isNotEmpty);
    panel.offline = false;
    await open(tester);
    expect(device.store.values, isEmpty);
  });

  test('an app page is told in words that the server is out of reach',
      () async {
    device.unplug();
    final api = device.start().api;
    final told = throwsA(isA<ApiException>()
        .having((e) => e.status, 'status', 0)
        .having((e) => e.message, 'message', contains("Can't reach")));
    await expectLater(api.get('/till'), told);
    await expectLater(api.getText('/till'), told);
    await expectLater(api.send('POST', '/till', {}), told);
    expect(AdminApi.unreachable(ApiException(0, '')), isTrue);
  });
}
