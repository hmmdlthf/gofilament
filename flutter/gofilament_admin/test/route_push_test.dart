import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show pumpApp, signIn;
import 'fake_panel.dart';

/// The browser changing the URL hash while the app runs (back/forward, a
/// typed hash, a link) reaches the app as a pushed route.
Future<void> _push(WidgetTester tester, String location) async {
  await tester.binding.handlePushRoute(location);
  await tester.pumpAndSettle();
}

/// The locations the app publishes to the address bar.
List<String> _published(WidgetTester tester) {
  final out = <String>[];
  tester.binding.defaultBinaryMessenger
      .setMockMethodCallHandler(SystemChannels.navigation, (call) async {
    if (call.method == 'routeInformationUpdated') {
      out.add(
          '${(call.arguments as Map)['uri'] ?? (call.arguments as Map)['location']}');
    }
    return null;
  });
  addTearDown(() => tester.binding.defaultBinaryMessenger
      .setMockMethodCallHandler(SystemChannels.navigation, null));
  return out;
}

String? _listSlug(WidgetTester tester) {
  final lists = find.byType(ResourceListPage);
  if (lists.evaluate().isEmpty) return null;
  return tester.widget<ResourceListPage>(lists.first).slug;
}

void main() {
  group('a route pushed from outside the app', () {
    testWidgets('opens that resource list', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      expect(_listSlug(tester), isNull);

      await _push(tester, '/resources/tickets');
      expect(tester.takeException(), isNull);
      expect(_listSlug(tester), 'tickets');
    });

    testWidgets('opens a record', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);

      await _push(tester, '/resources/tickets/1');
      expect(tester.takeException(), isNull);
      expect(find.byType(RecordView, skipOffstage: false), findsOneWidget);
    });

    testWidgets('opens the create form with values filled in', (tester) async {
      await pumpApp(tester, FakePanel());
      await signIn(tester);

      await _push(tester,
          '/resources/items/create?fill%5Bname%5D=Vase&fill%5Bcode%5D=V1&search=x');
      expect(tester.takeException(), isNull);
      String value(String field) => tester
          .widget<TextField>(find.descendant(
              of: find.byKey(Key('field-$field')),
              matching: find.byType(TextField)))
          .controller!
          .text;
      expect(value('name'), 'Vase');
      expect(value('code'), 'V1');
    });

    testWidgets('an unknown path does not throw and stays put', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      await _push(tester, '/resources/tickets');

      await _push(tester, '/no/such/screen');
      expect(tester.takeException(), isNull);
      expect(_listSlug(tester), 'tickets');
    });

    testWidgets('the root goes to the dashboard', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      await _push(tester, '/resources/tickets');

      await _push(tester, '/');
      expect(tester.takeException(), isNull);
      expect(_listSlug(tester), isNull);
      expect(find.byType(DashboardPage), findsOneWidget);
    });

    testWidgets('before sign-in is kept for after it', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);

      await _push(tester, '/resources/tickets');
      expect(tester.takeException(), isNull);
      await signIn(tester);
      expect(_listSlug(tester), 'tickets');
    });

    testWidgets('a pushed list closes the record view above it',
        (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      await _push(tester, '/resources/tickets');
      await tester.tap(find.text('Cannot log in'));
      await tester.pumpAndSettle();
      expect(find.byType(RecordView, skipOffstage: false), findsOneWidget);

      await _push(tester, '/resources/tickets');
      expect(tester.takeException(), isNull);
      expect(find.byType(RecordView, skipOffstage: false), findsNothing);
      expect(_listSlug(tester), 'tickets');
    });

    testWidgets('a record pushed twice opens one record view', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      await _push(tester, '/resources/tickets/1');
      await _push(tester, '/resources/tickets/1');
      expect(tester.takeException(), isNull);
      expect(find.byType(RecordView, skipOffstage: false), findsOneWidget);
    });

    testWidgets('a pushed location closes an open dialog', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      final context = tester.element(find.byType(DashboardPage));
      showGeneralDialog<void>(
          context: context,
          pageBuilder: (_, __, ___) => const Center(child: Text('A dialog')));
      await tester.pumpAndSettle();
      expect(find.text('A dialog'), findsOneWidget);

      await _push(tester, '/resources/tickets');
      expect(find.text('A dialog'), findsNothing);
      expect(_listSlug(tester), 'tickets');
    });

    testWidgets('an unknown path keeps the record view and restores the hash',
        (tester) async {
      final published = _published(tester);
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      await _push(tester, '/resources/tickets/1');
      published.clear();

      await _push(tester, '/no/such/screen');
      expect(find.byType(RecordView, skipOffstage: false), findsOneWidget);
      expect(published, ['/resources/tickets']);
    });

    testWidgets('a page by its published path', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true, pages: [
        AdminPage(
            id: 'reports',
            label: 'Reports',
            builder: (_, __) => const Text('REPORTS')),
      ]);
      await signIn(tester);
      await _push(tester, '/pages/reports');
      expect(find.text('REPORTS'), findsOneWidget);
    });

    testWidgets('the panel path form', (tester) async {
      await pumpApp(tester, FakePanel()..withTickets = true);
      await signIn(tester);
      await _push(tester, '/app/resources/tickets');
      expect(_listSlug(tester), 'tickets');
    });

    testWidgets('a short panel path is stripped only as a whole segment',
        (tester) async {
      await pumpApp(
          tester,
          FakePanel()
            ..withTickets = true
            ..panelPath = '/p',
          pages: [
            AdminPage(
                id: 'reports',
                label: 'Reports',
                builder: (_, __) => const Text('REPORTS')),
          ]);
      await signIn(tester);
      await _push(tester, '/pages/reports');
      expect(find.text('REPORTS'), findsOneWidget);
      await _push(tester, '/p/resources/tickets');
      expect(_listSlug(tester), 'tickets');
    });

    testWidgets('a page the user may not open changes nothing', (tester) async {
      final published = _published(tester);
      await pumpApp(tester, FakePanel()..withTickets = true, pages: [
        AdminPage(
            id: 'secret',
            label: 'Secret',
            visible: (_) => false,
            builder: (_, __) => const Text('SECRET')),
      ]);
      await signIn(tester);
      await _push(tester, '/resources/tickets');
      published.clear();

      await _push(tester, '/pages/secret');
      expect(tester.takeException(), isNull);
      expect(find.text('SECRET'), findsNothing);
      expect(_listSlug(tester), 'tickets');
      expect(published, ['/resources/tickets']);
    });
  });
}
