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
      expect(find.byType(RecordView), findsOneWidget);
    });

    testWidgets('an unknown path does not throw and stays put',
        (tester) async {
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
  });
}
