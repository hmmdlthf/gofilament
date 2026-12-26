import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'fake_panel.dart';

/// The tickets resource shaped like the desk's My work: no form, no
/// infolist, only custom row actions (Take, Hand over, Reassign, Open), a
/// header action, a poll, and rows that answer with Go-named keys plus the
/// `id` and column keys the server adds.
FakePanel _deskPanel() {
  final panel = FakePanel()
    ..withTickets = true
    ..ticketsHasInfolist = false
    ..ticketsMetaExtras = {'has_form': false}
    ..ticketsPoll = '15s'
    ..ticketActions = [
      {
        'name': 'take',
        'label': 'Take',
        'color': 'primary',
        'custom': true,
        'requires_confirmation': true,
      },
      {
        'name': 'hand_over',
        'label': 'Hand over',
        'custom': true,
        'has_form': true
      },
      {
        'name': 'reassign',
        'label': 'Reassign',
        'custom': true,
        'has_form': true
      },
      {'name': 'open', 'label': 'Open', 'custom': true, 'link': true},
    ]
    ..ticketHeaderActions = [
      {
        'name': 'status',
        'label': 'My status',
        'custom': true,
        'has_form': true
      },
    ]
    ..ticketRowActions = ['hand_over', 'open']
    ..ticketLinks = {'open': '/app/support-tickets/TKT-1'}
    ..ticketAudio = {}
    ..ticketDisplay = {
      'kind': 'Conversation',
      'language': 'English',
      'since': 'assigned 2 minutes ago',
      'step': 'Answer',
    }
    ..ticketExtraColumns = [
      {'name': 'title', 'label': 'Title', 'type': 'text'},
      {'name': 'kind', 'label': 'Kind', 'type': 'badge'},
      {'name': 'step', 'label': 'Step', 'type': 'text'},
    ];
  panel.tickets
    ..clear()
    ..addAll([
      {
        'Assignment': {
          'ID': 'a-1',
          'Kind': 'conversation',
          'Open': true,
          'AgentID': 'ana',
          'Language': 'en',
          'Step': 'answer',
        },
        'Title': 'Order help',
        'Link': '/app/support-tickets/TKT-1',
        'id': 'a-1',
        'title': 'Order help',
      },
      {
        'Assignment': {'ID': 'a-2', 'Kind': 'price', 'Open': true},
        'Title': 'Price check',
        'Link': '/app/support-tickets/TKT-2',
        'id': 'a-2',
        'title': 'Price check',
      },
    ]);
  return panel;
}

Future<List<String>> _openList(
  WidgetTester tester,
  FakePanel panel,
  Size size,
) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = panel.api()..token = 'token-1';
  final admin = AdminController(api: api)..schema = await api.schema();
  final opened = <String>[];
  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: ResourceListPage(
        admin: admin,
        slug: 'tickets',
        onOpenUrl: (url) {
          opened.add(url);
          return true;
        },
      ),
    ),
  ));
  await tester.pumpAndSettle();
  return opened;
}

void main() {
  testWidgets('desktop table shows custom-only row actions', (tester) async {
    final panel = _deskPanel();
    final opened = await _openList(tester, panel, const Size(1400, 900));
    expect(tester.takeException(), isNull);

    expect(find.text('Order help'), findsOneWidget);
    expect(find.byKey(const Key('row-action-hand_over-a-1')), findsOneWidget);
    expect(find.byKey(const Key('row-action-open-a-1')), findsOneWidget);
    // not allowed on the row: not shown
    expect(find.byKey(const Key('row-action-take-a-1')), findsNothing);
    expect(find.byKey(const Key('row-view-a-1')), findsNothing);
    expect(find.byKey(const Key('row-edit-a-1')), findsNothing);

    // the link action goes through the in-app opener
    await tester.tap(find.byKey(const Key('row-action-open-a-1')));
    await tester.pumpAndSettle();
    expect(opened, ['/app/support-tickets/TKT-1']);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('phone cards show custom-only row actions', (tester) async {
    final panel = _deskPanel();
    final opened = await _openList(tester, panel, const Size(400, 900));
    expect(tester.takeException(), isNull);

    expect(find.byKey(const Key('row-action-hand_over-a-2')), findsOneWidget);
    await tester.tap(find.byKey(const Key('row-action-open-a-2')));
    await tester.pumpAndSettle();
    expect(opened, ['/app/support-tickets/TKT-1']);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('badge cell shows the computed label without a raw value',
      (tester) async {
    final panel = _deskPanel();
    await _openList(tester, panel, const Size(1400, 900));
    expect(tester.takeException(), isNull);
    // the first row's kind comes only from row_meta display
    expect(find.text('Conversation'), findsOneWidget);
    expect(find.text('Answer'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('primary header actions are buttons with words', (tester) async {
    final panel = _deskPanel()
      ..ticketHeaderActions = [
        {'name': 'a', 'label': 'Make', 'color': 'primary', 'custom': true},
        {'name': 'b', 'label': 'Pay all', 'color': 'primary', 'custom': true},
        {'name': 'c', 'label': 'Other', 'custom': true},
      ];
    for (final size in const [Size(1400, 900), Size(400, 900)]) {
      await _openList(tester, panel, size);
      expect(tester.takeException(), isNull);
      expect(find.widgetWithText(FilledButton, 'Make'), findsOneWidget);
      expect(find.widgetWithText(OutlinedButton, 'Pay all'), findsOneWidget);
      expect(find.text('Other'), findsNothing); // an icon, or under the menu
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('desk-shaped list survives polls and tabs', (tester) async {
    final panel = _deskPanel()
      ..ticketsTabs = [
        {'key': 'mine', 'label': 'Mine'},
        {'key': 'waiting', 'label': 'Waiting'},
      ];
    await _openList(tester, panel, const Size(1400, 900));
    expect(tester.takeException(), isNull);
    await tester.pump(const Duration(seconds: 15));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    await tester.tap(find.text('Waiting'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.text('Order help'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('rows without an id still draw on the desktop table',
      (tester) async {
    // rows as the server sent them before it added "id": the table must
    // not key two rows alike (a release build fails with a null check)
    final panel = _deskPanel();
    for (final t in panel.tickets) {
      t.remove('id');
    }
    await _openList(tester, panel, const Size(1400, 900));
    expect(tester.takeException(), isNull);
    expect(find.text('Order help'), findsOneWidget);
    expect(find.text('Price check'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('phone cards fit a long column label', (tester) async {
    final panel = _deskPanel()
      ..ticketExtraColumns = [
        {'name': 'title', 'label': 'Title', 'type': 'text'},
        {
          'name': 'since',
          'label': 'Waiting since / assigned at',
          'type': 'text'
        },
      ]
      ..ticketDisplay = {'since': 'assigned 2026-12-15 09:26:26'};
    await _openList(tester, panel, const Size(400, 900));
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox());
  });
}
