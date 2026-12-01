import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'fake_panel.dart';

Future<AdminController> _open(WidgetTester tester, FakePanel panel, String link,
    List<String> left) async {
  tester.view.physicalSize = const Size(1400, 1100);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final admin = AdminController(api: panel.api())
    ..delegationLink = link
    ..leaveTo = (url) async {
      left.add(url);
      return true;
    };
  await tester.pumpWidget(GoFilamentAdmin(controller: admin));
  await tester.pumpAndSettle();
  return admin;
}

void main() {
  testWidgets(
      'an access link asks first, then works in the account with a banner',
      (tester) async {
    final panel = FakePanel()..delegationToken = 'deleg-1';
    final left = <String>[];
    final admin = await _open(tester, panel, 'deleg-1', left);

    // confirm first: whose account, who, the role and until when
    expect(find.text('Open Acme Ltd?'), findsOneWidget);
    expect(
        tester
            .widget<Text>(find.byKey(const Key('delegation-confirm-summary')))
            .data,
        startsWith('Pat for Acme Partners · role support · until 2 Jan 2030'));
    expect(admin.stage, AdminStage.confirmDelegation);

    await tester.tap(find.byKey(const Key('delegation-confirm-open')));
    await tester.pumpAndSettle();
    expect(admin.stage, AdminStage.signedIn);
    expect(find.byKey(const Key('delegation-banner')), findsOneWidget);
    expect(
        find.textContaining('Acting as Pat for Acme Partners'), findsOneWidget);
    // every request carries the delegation token, never a sign-in token
    final schema =
        panel.requests.lastWhere((r) => r.url.path.endsWith('/schema'));
    expect(schema.headers['X-Delegation-Token'], 'deleg-1');
    expect(schema.headers.containsKey('Authorization'), isFalse);

    await tester.tap(find.byKey(const Key('delegation-end')));
    await tester.pumpAndSettle();
    expect(panel.delegationEnded, isTrue);
    expect(left, ['/partner']);
    expect(admin.stage, AdminStage.signedOut);
    expect(admin.api.isDelegated, isFalse);
  });

  testWidgets('turning the link down ends it and goes back', (tester) async {
    final panel = FakePanel()..delegationToken = 'deleg-1';
    final left = <String>[];
    final admin = await _open(tester, panel, 'deleg-1', left);
    await tester.tap(find.byKey(const Key('delegation-confirm-cancel')));
    await tester.pumpAndSettle();
    expect(panel.delegationEnded, isTrue);
    expect(left, ['/partner']);
    expect(admin.api.isDelegated, isFalse);
  });

  testWidgets('an ended access link says so on the sign-in screen',
      (tester) async {
    final panel = FakePanel()..delegationToken = 'deleg-1';
    final admin = await _open(tester, panel, 'old-link', []);
    expect(admin.stage, AdminStage.signedOut);
    expect(
        find.text('This access link is no longer valid. Ask for access again.'),
        findsOneWidget);
  });
}
