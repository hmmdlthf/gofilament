import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'fake_panel.dart';

final _tabs = <Map<String, dynamic>>[
  {
    'key': 'mine',
    'label': 'My work',
    'badge': '2',
    'query': {'assignee': 'me', 'state': 'open'},
  },
  {
    'key': 'pool',
    'label': 'Pool',
    'badge': '7',
    'query': {'pool': '1'},
  },
  {'key': 'all', 'label': 'All'},
];

Future<void> _open(WidgetTester tester, FakePanel panel) async {
  tester.view.physicalSize = const Size(1400, 1000);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = panel.api()..token = 'token-1';
  final admin = AdminController(api: api)..schema = await api.schema();
  await tester.pumpWidget(MaterialApp(
    home: Scaffold(body: ResourceListPage(admin: admin, slug: 'tickets')),
  ));
  await tester.pumpAndSettle();
}

List<Map<String, String>> _listQueries(FakePanel panel) => [
      for (final r in panel.requests)
        if (r.method == 'GET' && r.url.path.endsWith('/resources/tickets'))
          r.url.queryParameters,
    ];

void main() {
  testWidgets('first tab query is sent on the first fetch', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsTabs = _tabs;
    await _open(tester, panel);

    final first = _listQueries(panel).first;
    expect(first['filter_assignee'], 'me');
    expect(first['filter_state'], 'open');
    expect(first.containsKey('filter_pool'), isFalse);
  });

  testWidgets('tapping a tab resets to page 1 and keeps search',
      (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsTabs = _tabs;
    await _open(tester, panel);

    await tester.enterText(find.byType(TextField).first, 'refund');
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('list-tab-pool')));
    await tester.pumpAndSettle();

    final q = _listQueries(panel).last;
    expect(q['page'], '1');
    expect(q['search'], 'refund');
    expect(q['filter_pool'], '1');
    // the previous tab's filters do not linger
    expect(q.containsKey('filter_assignee'), isFalse);
    expect(q.containsKey('filter_state'), isFalse);

    // a tab without a query sends no tab filters at all
    await tester.tap(find.byKey(const Key('list-tab-all')));
    await tester.pumpAndSettle();
    final all = _listQueries(panel).last;
    expect(all.keys.where((k) => k.startsWith('filter_')), isEmpty);
    expect(all['search'], 'refund');
  });

  testWidgets('tab badges show', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsTabs = _tabs;
    await _open(tester, panel);

    expect(find.text('My work'), findsOneWidget);
    expect(find.byKey(const Key('list-tab-badge-mine')), findsOneWidget);
    expect(find.text('2'), findsOneWidget);
    expect(find.text('7'), findsOneWidget);
    expect(find.byKey(const Key('list-tab-badge-all')), findsNothing);
  });

  testWidgets('no tab bar without tabs', (tester) async {
    final panel = FakePanel()..withTickets = true;
    await _open(tester, panel);

    expect(find.byKey(const Key('list-tabs')), findsNothing);
    expect(
        _listQueries(panel).first.keys.where((k) => k.startsWith('filter_')),
        isEmpty);
  });
}
