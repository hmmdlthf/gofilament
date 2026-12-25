import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show pumpApp, signIn;
import 'fake_panel.dart';

void main() {
  final pages = [
    AdminPage(
      id: 'jobs',
      label: 'My jobs',
      serverControlled: true,
      builder: (_, __) => const Text('the jobs'),
    ),
  ];

  testWidgets('a panel with a start page opens on it, without a dashboard',
      (tester) async {
    final panel = FakePanel()
      ..clientPages = ['jobs']
      ..startPage = 'jobs';
    await pumpApp(tester, panel, pages: pages);
    await signIn(tester);
    expect(find.text('the jobs'), findsOneWidget);
    expect(find.byKey(const Key('nav-dashboard')), findsNothing);

    // leaving and coming back
    await tester.tap(find.byKey(const Key('nav-resource:items')));
    await tester.pumpAndSettle();
    expect(find.text('the jobs'), findsNothing);
    await tester.tap(find.byKey(const Key('nav-page:jobs')));
    await tester.pumpAndSettle();
    expect(find.text('the jobs'), findsOneWidget);
  });

  testWidgets('a user who may not open the start page gets the dashboard',
      (tester) async {
    final panel = FakePanel()
      ..clientPages = []
      ..startPage = 'jobs';
    await pumpApp(tester, panel, pages: pages);
    await signIn(tester);
    expect(find.text('the jobs'), findsNothing);
    expect(find.byKey(const Key('nav-dashboard')), findsOneWidget);
  });
}
