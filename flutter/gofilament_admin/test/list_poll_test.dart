import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:http/http.dart' as http;

import 'fake_panel.dart';

final _tabs = <Map<String, dynamic>>[
  {
    'key': 'mine',
    'label': 'My work',
    'query': {'assignee': 'me'},
  },
  {
    'key': 'pool',
    'label': 'Pool',
    'query': {'pool': '1'},
  },
];

Future<void> _open(
  WidgetTester tester,
  FakePanel panel, {
  ValueChanged<String>? onBadge,
  Size size = const Size(1400, 1000),
}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = panel.api()..token = 'token-1';
  final admin = AdminController(api: api)..schema = await api.schema();
  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: ResourceListPage(admin: admin, slug: 'tickets', onBadge: onBadge),
    ),
  ));
  await tester.pumpAndSettle();
}

List<http.Request> _listRequests(FakePanel panel) => [
      for (final r in panel.requests)
        if (r.method == 'GET' && r.url.path.endsWith('/resources/tickets')) r,
    ];

bool _isPoll(http.Request r) => r.headers['X-Filament-Poll'] == '1';

/// Unmounts the list so its poll timer is cancelled before the test ends.
Future<void> _close(WidgetTester tester) => tester.pumpWidget(const SizedBox());

void main() {
  testWidgets('poll refetches with the header', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s';
    await _open(tester, panel);
    expect(_listRequests(panel), hasLength(1));
    expect(_isPoll(_listRequests(panel).first), isFalse);

    await tester.pump(const Duration(seconds: 14));
    expect(_listRequests(panel), hasLength(1));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    final list = _listRequests(panel);
    expect(list, hasLength(2));
    expect(_isPoll(list.last), isTrue);
    await _close(tester);
  });

  testWidgets('poll keeps the current state of the list', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s'
      ..ticketsTabs = _tabs;
    await _open(tester, panel);
    await tester.tap(find.byKey(const Key('list-tab-pool')));
    await tester.pumpAndSettle();
    panel.tickets[0]['subject'] = 'Updated by poll';

    await tester.pump(const Duration(seconds: 15));
    await tester.pumpAndSettle();

    final last = _listRequests(panel).last;
    expect(_isPoll(last), isTrue);
    expect(last.url.queryParameters['filter_pool'], '1');
    expect(find.text('Updated by poll'), findsOneWidget);
    await _close(tester);
  });

  testWidgets('poll skips while rows are selected', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s'
      ..ticketBulkActions = [
        {'name': 'delete'}
      ];
    await _open(tester, panel);
    await tester.tap(find.byType(Checkbox).at(1)); // the first row
    await tester.pump();

    await tester.pump(const Duration(seconds: 31));
    expect(_listRequests(panel).where(_isPoll), isEmpty);
    await _close(tester);
  });

  testWidgets('poll skips while a dialog is open', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s';
    await _open(tester, panel);
    showDialog<void>(
      context: tester.element(find.byType(ResourceListPage)),
      builder: (_) => const AlertDialog(content: Text('Busy')),
    );
    await tester.pumpAndSettle();

    await tester.pump(const Duration(seconds: 31));
    expect(_listRequests(panel).where(_isPoll), isEmpty);

    // once the dialog is gone, the next round polls again
    Navigator.of(tester.element(find.text('Busy'))).pop();
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 15));
    await tester.pump();
    expect(_listRequests(panel).where(_isPoll), hasLength(1));
    await _close(tester);
  });

  testWidgets('poll skips while the app is in the background', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s';
    await _open(tester, panel);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);

    await tester.pump(const Duration(seconds: 31));
    expect(_listRequests(panel).where(_isPoll), isEmpty);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await _close(tester);
  });

  testWidgets('poll answer after a tab switch is dropped', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s'
      ..ticketsTabs = _tabs;
    final held = Completer<void>();
    panel.beforeTicketsList = (req) async {
      if (_isPoll(req)) await held.future;
    };
    await _open(tester, panel);

    await tester.pump(const Duration(seconds: 15)); // the poll is in flight
    expect(_listRequests(panel).where(_isPoll), hasLength(1));
    await tester.tap(find.byKey(const Key('list-tab-pool')));
    await tester.pumpAndSettle();
    expect(find.text('Cannot log in'), findsOneWidget);

    // the stale answer arrives after the user's own load
    panel.tickets[0]['subject'] = 'Stale poll answer';
    held.complete();
    await tester.pumpAndSettle();

    expect(find.text('Stale poll answer'), findsNothing);
    expect(find.text('Cannot log in'), findsOneWidget);
    await _close(tester);
  });

  testWidgets('a failed poll is silent and the next round tries again',
      (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s';
    await _open(tester, panel);
    var fail = true;
    panel.beforeTicketsList = (req) async {
      if (_isPoll(req) && fail) throw http.ClientException('offline');
    };

    await tester.pump(const Duration(seconds: 15));
    await tester.pumpAndSettle();
    expect(find.byType(SnackBar), findsNothing);
    expect(find.text('Cannot log in'), findsOneWidget);

    fail = false;
    panel.tickets[0]['subject'] = 'Back online';
    await tester.pump(const Duration(seconds: 15));
    await tester.pumpAndSettle();
    expect(find.text('Back online'), findsOneWidget);
    await _close(tester);
  });

  testWidgets('a poll after a failed load brings the list back',
      (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = '15s'
      ..ticketsTabs = _tabs;
    await _open(tester, panel);
    panel.beforeTicketsList = (req) async {
      if (!_isPoll(req)) throw http.ClientException('offline');
    };
    await tester.tap(find.byKey(const Key('list-tab-pool')));
    await tester.pumpAndSettle();
    expect(find.text('Try again'), findsOneWidget);
    expect(find.text('Cannot log in'), findsNothing);

    await tester.pump(const Duration(seconds: 15));
    await tester.pumpAndSettle();
    expect(find.text('Try again'), findsNothing);
    expect(find.text('Cannot log in'), findsOneWidget);
    await _close(tester);
  });

  testWidgets('no poll without poll', (tester) async {
    final panel = FakePanel()..withTickets = true;
    await _open(tester, panel);

    await tester.pump(const Duration(minutes: 2));
    expect(_listRequests(panel), hasLength(1));
    await _close(tester);
  });

  testWidgets('an unparseable poll means no polling', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsPoll = 'often';
    await _open(tester, panel);

    await tester.pump(const Duration(minutes: 2));
    expect(_listRequests(panel), hasLength(1));
    await _close(tester);
  });

  testWidgets('switching tabs clears the selection', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsTabs = _tabs
      ..ticketBulkActions = [
        {'name': 'delete'}
      ];
    await _open(tester, panel);
    await tester.tap(find.byType(Checkbox).at(1));
    await tester.pump();
    expect(find.text('1 selected'), findsOneWidget);

    await tester.tap(find.byKey(const Key('list-tab-pool')));
    await tester.pumpAndSettle();
    expect(find.text('1 selected'), findsNothing);
  });

  testWidgets('409 on an action shows a notice and reloads', (tester) async {
    final panel = FakePanel()..withTickets = true;
    panel.extraRoutes['POST /resources/tickets/1/actions/assign'] =
        (_) => {'message': 'Someone else took this ticket'};
    panel.extraStatus['POST /resources/tickets/1/actions/assign'] = 409;
    await _open(tester, panel);
    final before = _listRequests(panel).length;

    await tester.tap(find.byKey(const Key('row-action-assign-1')));
    await tester.pumpAndSettle();

    expect(find.text('Someone else took this ticket'), findsOneWidget);
    final bar = tester.widget<SnackBar>(find.byType(SnackBar));
    final scheme =
        Theme.of(tester.element(find.byType(ResourceListPage))).colorScheme;
    expect(bar.backgroundColor, isNot(scheme.error)); // a notice, not an error
    expect(_listRequests(panel).length, before + 1);
  });

  testWidgets('run message shows as info', (tester) async {
    final panel = FakePanel()..withTickets = true;
    panel.extraRoutes['POST /resources/tickets/1/actions/assign'] =
        (_) => {'success': true, 'message': 'Assigned to you'};
    await _open(tester, panel);
    final before = _listRequests(panel).length;

    await tester.tap(find.byKey(const Key('row-action-assign-1')));
    await tester.pumpAndSettle();

    expect(find.text('Assigned to you'), findsOneWidget);
    expect(find.byType(SnackBar), findsOneWidget);
    final bar = tester.widget<SnackBar>(find.byType(SnackBar));
    final scheme =
        Theme.of(tester.element(find.byType(ResourceListPage))).colorScheme;
    expect(bar.backgroundColor, isNot(scheme.error));
    expect(_listRequests(panel).length, before + 1);
  });

  testWidgets('display label replaces the raw cell', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketDisplay = {'status': 'Open (waiting on agent)'};
    await _open(tester, panel);

    expect(find.text('Open (waiting on agent)'), findsOneWidget);
    expect(find.text('open'), findsNothing);
    expect(find.text('closed'), findsOneWidget); // no display: raw value
  });

  testWidgets('audio column draws a player that fetches nothing',
      (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketExtraColumns = [
        {'name': 'voice', 'label': 'Voice', 'type': 'audio'},
      ];
    await _open(tester, panel);

    expect(find.byType(AudioPlayerTile), findsOneWidget); // only row 1
    expect(
        panel.requests.where((r) => r.url.path.contains('/audio/')), isEmpty);
  });

  testWidgets('onBadge receives the list badge', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsBadge = '4'
      ..ticketsPoll = '15s';
    final badges = <String>[];
    await _open(tester, panel, onBadge: badges.add);
    expect(badges, ['4']);

    panel.ticketsBadge = '5';
    await tester.pump(const Duration(seconds: 15));
    await tester.pumpAndSettle();
    expect(badges, ['4', '5']); // polls included
    await _close(tester);
  });

  group('narrow screens', () {
    final audio = <Map<String, dynamic>>[
      {'name': 'voice', 'label': 'Voice note', 'type': 'audio'},
    ];

    for (final size in const [Size(375, 812), Size(320, 640)]) {
      testWidgets('audio column fits a phone card at ${size.width}',
          (tester) async {
        final panel = FakePanel()
          ..withTickets = true
          ..ticketExtraColumns = audio;
        await _open(tester, panel, size: size);

        expect(find.byType(DataTable), findsNothing); // the card layout
        expect(find.byType(AudioPlayerTile), findsOneWidget);
        expect(tester.takeException(), isNull); // no RenderFlex overflow
      });

      testWidgets('audio column fits a grid card at ${size.width}',
          (tester) async {
        final panel = FakePanel()
          ..withTickets = true
          ..ticketsResourceExtras = {'content_grid': 240}
          ..ticketExtraColumns = audio;
        await _open(tester, panel, size: size);

        expect(find.byKey(const Key('resource-grid')), findsOneWidget);
        expect(find.byType(AudioPlayerTile), findsOneWidget);
        expect(tester.takeException(), isNull);
      });
    }

    testWidgets('paging controls keep their size at 375', (tester) async {
      final panel = FakePanel()..withTickets = true;
      await _open(tester, panel, size: const Size(375, 812));
      for (final key in const ['list-prev', 'list-next']) {
        // getRect follows the paint transform, so a scaled button shows
        final rect = tester.getRect(find.byKey(Key(key)));
        expect(rect.width, greaterThanOrEqualTo(48), reason: key);
        expect(rect.height, greaterThanOrEqualTo(48), reason: key);
      }
      expect(tester.takeException(), isNull);
    });

    testWidgets('paging controls fit at 320', (tester) async {
      final panel = FakePanel()..withTickets = true;
      await _open(tester, panel, size: const Size(320, 640));
      expect(find.byKey(const Key('list-next')), findsOneWidget);
      expect(find.byKey(const Key('list-count')), findsOneWidget);
      final next = tester.getRect(find.byKey(const Key('list-next')));
      expect(next.right, lessThanOrEqualTo(320));
      expect(tester.takeException(), isNull); // no RenderFlex overflow
    });

    testWidgets('card title uses the display label', (tester) async {
      final panel = FakePanel()
        ..withTickets = true
        ..ticketDisplay = {'subject': 'Ticket #1: Cannot log in'};
      await _open(tester, panel, size: const Size(375, 812));

      expect(find.byType(DataTable), findsNothing);
      expect(find.text('Ticket #1: Cannot log in'), findsOneWidget);
      expect(find.text('Cannot log in'), findsNothing);
      expect(find.text('Refund please'), findsOneWidget); // no display
    });

    testWidgets('grid title uses the display label', (tester) async {
      final panel = FakePanel()
        ..withTickets = true
        ..ticketsResourceExtras = {'content_grid': 240}
        ..ticketDisplay = {'subject': 'Ticket #1: Cannot log in'};
      await _open(tester, panel, size: const Size(375, 812));

      expect(find.byKey(const Key('resource-grid')), findsOneWidget);
      expect(find.text('Ticket #1: Cannot log in'), findsOneWidget);
      expect(find.text('Cannot log in'), findsNothing);
    });
  });
}
