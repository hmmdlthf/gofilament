import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:golaravel/golaravel.dart'
    show AppNoticeBar, AppUpdateController;

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

void main() {
  testWidgets('a new version shows over the admin, but not over a form',
      (tester) async {
    tester.view.physicalSize = const Size(1400, 1000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    var available = false, reloads = 0;
    final panel = FakePanel()
      ..extraRoutes['GET /version'] = (_) => {
            'update_available': available,
            'force_update': false,
            'build_id': 'b2',
            'title': 'A new version is ready',
            'message': 'Reload to start using it.',
          };
    final api = panel.api();
    final admin = AdminController(
        api: api,
        updates: AppUpdateController(
          url: Uri.parse('${api.baseUrl}/api/version'),
          headers: () async => api.authHeaders,
          client: api.httpClient,
          platform: 'web',
          buildId: 'b1',
          reload: () async => reloads++,
        ));
    await tester.pumpWidget(GoFilamentAdmin(controller: admin));
    await tester.pumpAndSettle();
    await signIn(tester);
    expect(find.byType(AppNoticeBar), findsNothing);

    // an open form, then a release
    showDialog<void>(
        context: tester.element(find.byType(AdminShell)),
        builder: (_) => const Dialog(child: TextField()));
    await tester.pumpAndSettle();
    available = true;
    await tester.pump(const Duration(minutes: 5));
    await tester.pumpAndSettle();
    expect(admin.updates.found, isNotNull);
    expect(find.byType(AppNoticeBar), findsNothing);

    Navigator.of(tester.element(find.byType(Dialog))).pop();
    await tester.pumpAndSettle(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 3));
    expect(find.text('A new version is ready'), findsOneWidget);
    expect(tester.getTopLeft(find.byType(AdminShell)).dy,
        tester.getBottomLeft(find.byType(AppNoticeBar)).dy,
        reason: 'it covers nothing');

    await tester.tap(find.text('Reload'));
    await tester.pump();
    await tester.pump();
    expect(reloads, 1);
  });

  testWidgets('an installed app too old for the panel stops there',
      (tester) async {
    final asked = <String?>[];
    Future<void> open(String version) async {
      final panel = FakePanel()
        ..extraRoutes['GET /version'] = (r) {
          asked.add(r.url.queryParameters['version']);
          return {
            'update_available': true,
            'force_update': true,
            'title': 'Update to continue',
            'message': 'Install the new one.',
            'update_url': 'https://acme.test/setup.exe',
          };
        };
      final admin = AdminController(api: panel.api(), appVersion: version);
      await tester.pumpWidget(GoFilamentAdmin(key: UniqueKey(), controller: admin));
      await tester.pumpAndSettle();
      // the fake panel answers nobody before the sign-in
      await signIn(tester);
      await tester.pump(const Duration(minutes: 5));
      await tester.pumpAndSettle();
    }

    await open('1.0.0');
    expect(find.text('Update to continue'), findsOneWidget);
    expect(find.byType(AdminShell).hitTestable(), findsNothing);
    expect(asked, ['1.0.0']);

    // a build without a version
    await open('0.0.0');
    expect(find.text('Update to continue'), findsNothing);
    expect(asked, ['1.0.0']);
    await tester.pumpWidget(const SizedBox());
  });
}
