import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

Future<void> _pump(WidgetTester tester, AdminApi api,
    {Size size = const Size(1400, 900)}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(GoFilamentAdmin(api: api));
  await tester.pumpAndSettle();
}

Future<void> _toggle(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('sidebar-toggle')));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('the desktop sidebar cycles through expanded, icons and hidden',
      (tester) async {
    final panel = FakePanel()
      ..sidebar = {
        'collapsible': true,
        'modes': ['expanded', 'icons', 'hidden'],
        'default': 'expanded'
      };
    await _pump(tester, panel.api());
    await signIn(tester);
    expect(find.byKey(const Key('sidebar-expanded')), findsOneWidget);

    await _toggle(tester);
    expect(find.byKey(const Key('sidebar-icons')), findsOneWidget);
    expect(tester.getSize(find.byKey(const Key('sidebar-icons'))).width, 72);
    // labels become tooltips, and items still navigate
    expect(find.byTooltip('Dashboard'), findsOneWidget);
    await tester.tap(find.byKey(const Key('nav-resource:items')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('sidebar-icons')), findsOneWidget);

    await _toggle(tester);
    expect(find.byKey(const Key('sidebar-hidden')), findsNothing);
    expect(find.byKey(const Key('sidebar-icons')), findsNothing);
    expect(find.byKey(const Key('nav-dashboard')), findsNothing);

    await _toggle(tester);
    expect(find.byKey(const Key('sidebar-expanded')), findsOneWidget);
  });

  testWidgets('the chosen mode is remembered on the device', (tester) async {
    final panel = FakePanel()
      ..sidebar = {
        'modes': ['expanded', 'icons', 'hidden']
      };
    final api = panel.api();
    await _pump(tester, api);
    await signIn(tester);
    await _toggle(tester); // icons
    expect(find.byKey(const Key('sidebar-icons')), findsOneWidget);

    await tester.pumpWidget(const SizedBox());
    await _pump(tester, api);
    expect(find.byKey(const Key('sidebar-icons')), findsOneWidget);
  });

  testWidgets('the panel picks the modes and the starting one', (tester) async {
    final panel = FakePanel()
      ..sidebar = {
        'modes': ['expanded', 'icons'],
        'default': 'icons'
      };
    await _pump(tester, panel.api());
    await signIn(tester);
    expect(find.byKey(const Key('sidebar-icons')), findsOneWidget);
    await _toggle(tester);
    expect(find.byKey(const Key('sidebar-expanded')), findsOneWidget);
    await _toggle(tester);
    expect(find.byKey(const Key('sidebar-icons')), findsOneWidget);
  });

  testWidgets('no toggle without collapse modes, nor on narrow screens',
      (tester) async {
    await _pump(tester, FakePanel().api());
    await signIn(tester);
    expect(find.byKey(const Key('sidebar-toggle')), findsNothing);
    expect(find.byKey(const Key('sidebar-expanded')), findsOneWidget);

    final narrow = FakePanel()
      ..sidebar = {
        'modes': ['expanded', 'icons', 'hidden'],
        'default': 'icons'
      };
    await tester.pumpWidget(const SizedBox());
    await _pump(tester, narrow.api(), size: const Size(700, 900));
    await signIn(tester);
    expect(find.byKey(const Key('sidebar-toggle')), findsNothing);
    expect(find.byKey(const Key('sidebar-icons')), findsNothing);
  });

  group('navigation groups', () {
    FakePanel grouped() => FakePanel()
      ..withTickets = true
      ..ticketsBadge = '3'
      ..workflowMaps = [
        {'id': 'flow', 'label': 'Flow', 'group': 'Shop'}
      ]
      ..clientPages = const []
      ..navigation = [
        {
          'name': '',
          'items': [
            {'id': 'dashboard', 'label': 'Dashboard'}
          ]
        },
        {
          'name': 'Shop',
          'icon': 'tag',
          'collapsible': true,
          'items': [
            {'id': 'resource:tickets', 'folder': 'Help'},
            {'id': 'resource:items'},
          ]
        },
      ];
    final shop = find.byKey(const Key('nav-section-Shop'));
    final help = find.byKey(const Key('nav-section-Shop/Help'));
    final items = find.byKey(const Key('nav-resource:items'));
    final tickets = find.byKey(const Key('nav-resource:tickets'));

    testWidgets('start closed, open on a tap and are remembered',
        (tester) async {
      final api = grouped().api();
      await _pump(tester, api);
      await signIn(tester);
      expect(shop, findsOneWidget);
      expect(items, findsNothing);
      // what waits inside a closed group still shows
      expect(find.descendant(of: shop, matching: find.text('3')),
          findsOneWidget);

      await tester.tap(shop);
      await tester.pumpAndSettle();
      expect(items, findsOneWidget);
      expect(tickets, findsNothing);
      await tester.tap(help);
      await tester.pumpAndSettle();
      // the server's order, not the resources' own; maps come first
      final y = [
        for (final f in [
          find.byKey(const Key('nav-map:flow')),
          help,
          tickets,
          items
        ])
          tester.getTopLeft(f).dy
      ];
      expect(y, [...y]..sort());

      await tester.pumpWidget(const SizedBox());
      await _pump(tester, api);
      expect(tickets, findsOneWidget);
      await tester.tap(shop);
      await tester.pumpAndSettle();
      expect(items, findsNothing);
    });

    testWidgets('the current screen opens its group, which can be closed',
        (tester) async {
      await _pump(tester, grouped().api());
      await signIn(tester);
      final admin =
          tester.widget<AdminShell>(find.byType(AdminShell)).admin;
      admin.openLocation('/resources/tickets');
      await tester.pumpAndSettle();
      expect(tickets, findsOneWidget);
      expect(admin.navOpen, isEmpty);
      await tester.tap(shop);
      await tester.pumpAndSettle();
      expect(tickets, findsNothing);
      await tester.tap(shop);
      await tester.pumpAndSettle();
      expect(tickets, findsOneWidget);
    });

    testWidgets('are one icon each on the icon rail, with a menu',
        (tester) async {
      final panel = grouped()
        ..sidebar = {
          'modes': ['expanded', 'icons'],
          'default': 'icons'
        };
      await _pump(tester, panel.api());
      await signIn(tester);
      expect(items, findsNothing);
      await tester.tap(shop);
      await tester.pumpAndSettle();
      expect(find.text('Help'), findsOneWidget);
      await tester.tap(items);
      await tester.pumpAndSettle();
      expect(
          tester
              .widget<AdminShell>(find.byType(AdminShell))
              .admin
              .location
              .value,
          '/resources/items');
    });
  });
}
