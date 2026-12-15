import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:http/http.dart' as http;

import 'admin_test.dart' show pumpApp, signIn;
import 'fake_panel.dart';

/// The tickets list on its own, at phone width so rows are tappable cards.
Future<void> _openList(WidgetTester tester, FakePanel panel,
    {Size size = const Size(400, 900)}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = panel.api()..token = 'token-1';
  final admin = AdminController(api: api)..schema = await api.schema();
  await tester.pumpWidget(MaterialApp(
    home: Scaffold(body: ResourceListPage(admin: admin, slug: 'tickets')),
  ));
  await tester.pumpAndSettle();
}

Future<void> _openTickets(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('nav-resource:tickets')));
  await tester.pumpAndSettle();
}

List<http.Request> _lists(FakePanel panel) => [
      for (final r in panel.requests)
        if (r.method == 'GET' && r.url.path.endsWith('/resources/tickets')) r,
    ];

Finder _navBadge(String text) => find.descendant(
    of: find.byKey(const Key('nav-badge-resource:tickets')),
    matching: find.text(text));

/// A ticket row link action `open` pointing at [url].
FakePanel _withLink(String url) => FakePanel()
  ..withTickets = true
  ..ticketActions = [
    {'name': 'view'},
    {'name': 'edit'},
    {'name': 'open', 'label': 'Open', 'custom': true, 'link': true},
  ]
  ..ticketRowActions = ['open']
  ..ticketLinks = {'open': url};

/// Tickets as the desk's agent sees them: custom row actions only (no
/// `view` or `edit` table action), rows that deny update, and a `reply`
/// link to the record's own page.
FakePanel _deskTickets() => FakePanel()
  ..withTickets = true
  ..ticketActions = [
    {'name': 'reply', 'label': 'Reply', 'custom': true, 'link': true},
    {'name': 'escalate_live', 'label': 'Escalate', 'custom': true},
    {'name': 'escalate_super_admin', 'label': 'Escalate up', 'custom': true},
    {'name': 'resolve', 'label': 'Resolve', 'custom': true},
    {'name': 'hand_over', 'label': 'Hand over', 'custom': true},
    {'name': 'reassign', 'label': 'Reassign', 'custom': true},
  ]
  ..ticketRowActions = ['reply', 'resolve', 'hand_over']
  ..ticketLinks = {'reply': '/app/tickets/1'}
  ..ticketRowUpdate = false
  ..ticketRow = {
    'update': false,
    'delete': false,
    'actions': ['reply', 'resolve', 'hand_over'],
    'links': {'reply': '/app/tickets/1'},
  };

List<String> _captureLinks() {
  final opened = <String>[];
  final previous = openLink;
  openLink = (url) async {
    opened.add(url);
    return true;
  };
  addTearDown(() => openLink = previous);
  return opened;
}

void main() {
  testWidgets('nav shows schema badge', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsBadge = '3';
    await pumpApp(tester, panel);
    await signIn(tester);
    expect(_navBadge('3'), findsOneWidget);
  });

  testWidgets('list badge updates the nav badge', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsBadge = '3';
    await pumpApp(tester, panel);
    await signIn(tester);

    panel.ticketsBadge = '5';
    await _openTickets(tester);
    expect(_navBadge('5'), findsOneWidget);

    // an empty badge hides it
    panel.ticketsBadge = '';
    await tester.tap(find.byKey(const Key('nav-resource:items')));
    await tester.pumpAndSettle();
    await _openTickets(tester);
    expect(find.byKey(const Key('nav-badge-resource:tickets')), findsNothing);
  });

  testWidgets('nav badge shows in the phone drawer', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsBadge = '7';
    await pumpApp(tester, panel, size: const Size(400, 900));
    await signIn(tester);
    await tester.tap(find.byTooltip('Menu'));
    await tester.pumpAndSettle();
    expect(_navBadge('7'), findsOneWidget);
  });

  testWidgets('row tap opens RecordView when has_infolist', (tester) async {
    final panel = FakePanel()..withTickets = true;
    await _openList(tester, panel);
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsOneWidget);
    expect(find.byType(ResourceForm), findsNothing);
  });

  testWidgets('row tap opens the form without infolist', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsHasInfolist = false;
    await _openList(tester, panel);
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsNothing);
    expect(find.byType(ResourceForm), findsOneWidget);
  });

  testWidgets('record view Edit opens the form', (tester) async {
    final panel = FakePanel()..withTickets = true;
    await _openList(tester, panel);
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('view-edit')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);

    // View in that form goes back to the record view under it
    await tester.tap(find.byKey(const Key('form-view')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsNothing);
    expect(find.byType(RecordView), findsOneWidget);
  });

  testWidgets('list reloads when the record view reports a change',
      (tester) async {
    final panel = FakePanel()..withTickets = true;
    await _openList(tester, panel);
    final before = _lists(panel).length;
    // gone between list and view: the view says so and returns
    panel.tickets.removeAt(0);
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsNothing);
    expect(_lists(panel).length, before + 1);
    expect(find.text('Cannot log in'), findsNothing);
  });

  testWidgets('poll does not fire while RecordView is open', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s';
    await _openList(tester, panel);
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsOneWidget);
    final before = _lists(panel).length;

    await tester.pump(const Duration(seconds: 16));
    await tester.pump(const Duration(seconds: 16));
    expect(_lists(panel).length, before);

    // back on the list, polling resumes
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 15));
    await tester.pump();
    expect(_lists(panel).length, greaterThan(before));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('panel link opens the record in-app', (tester) async {
    // the fake panel lives at /app (schema path)
    final panel = _withLink('/app/tickets/1');
    final opened = _captureLinks();
    await pumpApp(tester, panel);
    await signIn(tester);
    await _openTickets(tester);

    await tester.tap(find.byKey(const Key('row-action-open-2')));
    await tester.pumpAndSettle();
    expect(opened, isEmpty);
    expect(find.byType(RecordView), findsOneWidget);
    expect(tester.widget<RecordView>(find.byType(RecordView)).id, '1');
  });

  testWidgets('panel link on the record view opens in-app', (tester) async {
    final panel = _withLink('/app/tickets/2');
    panel.ticketRow = {
      ...panel.ticketRow,
      'actions': ['open'],
      'links': {'open': '/app/tickets/2'}
    };
    final opened = _captureLinks();
    await pumpApp(tester, panel);
    await signIn(tester);
    await _openTickets(tester);
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(tester.widget<RecordView>(find.byType(RecordView)).id, '1');

    await tester.tap(find.byKey(const Key('view-action-open')));
    await tester.pumpAndSettle();
    expect(opened, isEmpty); // not handed to the browser
    expect(find.byType(RecordView), findsOneWidget);
    expect(tester.widget<RecordView>(find.byType(RecordView)).id, '2');
  });

  testWidgets('panel edit link opens the form', (tester) async {
    final panel = _withLink('/app/tickets/1/edit');
    final opened = _captureLinks();
    await pumpApp(tester, panel);
    await signIn(tester);
    await _openTickets(tester);

    await tester.tap(find.byKey(const Key('row-action-open-1')));
    await tester.pumpAndSettle();
    expect(opened, isEmpty);
    expect(find.byType(RecordView), findsNothing);
    expect(find.byType(ResourceForm), findsOneWidget);
  });

  testWidgets('external link uses openLink', (tester) async {
    final panel = _withLink('https://example.com/tickets/1');
    final opened = _captureLinks();
    await pumpApp(tester, panel);
    await signIn(tester);
    await _openTickets(tester);

    await tester.tap(find.byKey(const Key('row-action-open-1')));
    await tester.pumpAndSettle();
    expect(opened, ['https://example.com/tickets/1']);
    expect(find.byType(RecordView), findsNothing);
  });

  testWidgets('edit form has View when has_infolist', (tester) async {
    final panel = FakePanel()..withTickets = true;
    await _openList(tester, panel, size: const Size(1400, 900));
    await tester.tap(find.byKey(const Key('row-edit-1')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);

    await tester.tap(find.byKey(const Key('form-view')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsNothing);
    expect(find.byType(RecordView), findsOneWidget);
  });

  testWidgets('edit form has no View without infolist', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsHasInfolist = false;
    await _openList(tester, panel, size: const Size(1400, 900));
    await tester.tap(find.byKey(const Key('row-edit-1')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);
    expect(find.byKey(const Key('form-view')), findsNothing);
  });

  testWidgets('desktop table row tap opens RecordView when has_infolist',
      (tester) async {
    final panel = FakePanel()..withTickets = true;
    await _openList(tester, panel, size: const Size(1400, 900));
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsOneWidget);
    expect(find.byType(ResourceForm), findsNothing);
  });

  testWidgets('desktop table row tap opens the form without infolist',
      (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsHasInfolist = false;
    await _openList(tester, panel, size: const Size(1400, 900));
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsNothing);
    expect(find.byType(ResourceForm), findsOneWidget);
  });

  group('desk tickets (no view action)', () {
    testWidgets('card tap opens RecordView', (tester) async {
      await _openList(tester, _deskTickets());
      await tester.tap(find.text('Cannot log in'));
      await tester.pumpAndSettle();
      expect(find.byType(RecordView), findsOneWidget);
      expect(find.byType(ResourceForm), findsNothing);
    });

    testWidgets('desktop table row tap opens RecordView', (tester) async {
      await _openList(tester, _deskTickets(), size: const Size(1400, 900));
      await tester.tap(find.text('Cannot log in'));
      await tester.pumpAndSettle();
      expect(find.byType(RecordView), findsOneWidget);
      expect(tester.widget<RecordView>(find.byType(RecordView)).id, '1');
    });

    testWidgets('a row that denies view opens no RecordView', (tester) async {
      await _openList(tester, _deskTickets()..ticketRowView = false,
          size: const Size(1400, 900));
      await tester.tap(find.text('Cannot log in'));
      await tester.pumpAndSettle();
      expect(find.byType(RecordView), findsNothing);
    });

    testWidgets('panel link from another list opens its RecordView',
        (tester) async {
      final panel = _deskTickets()..itemReceiptLink = '/app/tickets/1';
      final opened = _captureLinks();
      await pumpApp(tester, panel);
      await signIn(tester);
      await tester.tap(find.byKey(const Key('nav-resource:items')));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const Key('row-action-receipt-1')));
      await tester.pumpAndSettle();
      expect(opened, isEmpty);
      expect(find.byType(RecordView), findsOneWidget);
      expect(tester.widget<RecordView>(find.byType(RecordView)).id, '1');
    });

    testWidgets('startup deep link opens RecordView', (tester) async {
      final admin = AdminController(api: _deskTickets().api())
        ..initialLocation = '/resources/tickets/1';
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(GoFilamentAdmin(controller: admin));
      await tester.pumpAndSettle();
      await signIn(tester);
      expect(find.byType(RecordView), findsOneWidget);
    });

    testWidgets('RecordView shows the row\'s actions but not a link to itself',
        (tester) async {
      await _openList(tester, _deskTickets());
      await tester.tap(find.text('Cannot log in'));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('view-action-resolve')), findsOneWidget);
      expect(find.byKey(const Key('view-action-hand_over')), findsOneWidget);
      expect(find.byKey(const Key('view-action-reply')), findsNothing);
      expect(find.byKey(const Key('view-action-reassign')), findsNothing);
    });
  });

  group('board card', () {
    FakePanel boardPanel() => FakePanel()
      ..withTickets = true
      ..ticketsMetaExtras = {
        'board': {'field': 'status'}
      }
      ..extraRoutes['GET /resources/tickets/board'] = (_) => {
            'columns': [
              {
                'value': 'open',
                'label': 'Open',
                'total': 1,
                'cards': [
                  {'id': '1', 'title': 'Cannot log in', 'version': '1'}
                ]
              },
            ]
          };

    Future<void> tapCard(WidgetTester tester, FakePanel panel) async {
      await _openList(tester, panel, size: const Size(1400, 900));
      await tester.tap(find.byKey(const Key('list-board')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('kanban-card-1')));
      await tester.pumpAndSettle();
    }

    testWidgets('opens RecordView when has_infolist', (tester) async {
      await tapCard(tester, boardPanel());
      expect(find.byType(RecordView), findsOneWidget);
      expect(tester.widget<RecordView>(find.byType(RecordView)).id, '1');
    });

    testWidgets('opens the form without infolist', (tester) async {
      await tapCard(tester, boardPanel()..ticketsHasInfolist = false);
      expect(find.byType(RecordView), findsNothing);
      expect(find.byType(ResourceForm), findsOneWidget);
    });
  });

  group('startup deep link', () {
    Future<void> boot(WidgetTester tester, String location) async {
      final panel = FakePanel()..withTickets = true;
      final admin = AdminController(api: panel.api())
        ..initialLocation = location;
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(GoFilamentAdmin(controller: admin));
      await tester.pumpAndSettle();
      await signIn(tester);
    }

    testWidgets('to a record opens RecordView when has_infolist',
        (tester) async {
      await boot(tester, '/resources/tickets/1');
      expect(find.byType(RecordView), findsOneWidget);
    });

    testWidgets('ending in edit opens the form', (tester) async {
      await boot(tester, '/resources/tickets/1/edit');
      expect(find.byType(RecordView), findsNothing);
      expect(find.byType(ResourceForm), findsOneWidget);
    });
  });
}
