// Flutter 3.47 deprecates this library for package:material_ui.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:gofilament_admin/src/help/guide_bridge.dart';
import 'package:gofilament_admin/src/help/help_chat.dart';
import 'package:golaravel/golaravel.dart';

import 'admin_test.dart' show pumpApp, signIn;
import 'fake_panel.dart';
import 'help_chat_test.dart' show helpPanel;

/// A panel at `/admin` with the help chat and walkthroughs on, the
/// tickets resource (record 12 among its rows) and a Reports page.
FakePanel _guidePanel({bool guide = true}) {
  final panel = helpPanel()
    ..withTickets = true
    ..panelPath = '/admin'
    ..ticketsMetaExtras = {
      'abilities': {'create': true},
    }
    ..support = {
      'chat_url': '/app/api/help',
      if (guide) 'guide_url': '/app/api/help/guide',
    };
  panel.tickets.add({'id': 12, 'subject': 'Printer jam', 'status': 'open'});
  return panel;
}

final _pages = [
  AdminPage(
    id: 'reports',
    label: 'Reports',
    builder: (_, __) => const Text('REPORTS'),
  ),
];

Future<void> _pump(WidgetTester tester, FakePanel panel) async {
  await pumpApp(tester, panel, pages: _pages);
  await signIn(tester);
}

/// The bridge the walkthrough overlay was given.
AdminGuideNavigator _bridge(WidgetTester tester) =>
    tester.widget<SupportGuide>(find.byType(SupportGuide)).navigator
        as AdminGuideNavigator;

Future<void> _openTickets(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('nav-resource:tickets')));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('reportsShellLocation', (tester) async {
    await _pump(tester, _guidePanel());
    final bridge = _bridge(tester);
    expect(bridge.path, '/admin/');

    await _openTickets(tester);
    expect(bridge.path, '/admin/resources/tickets');

    await tester.tap(find.byKey(const Key('nav-dashboard')));
    await tester.pumpAndSettle();
    expect(bridge.path, '/admin/');
  });

  testWidgets('reportsCreateForm', (tester) async {
    await _pump(tester, _guidePanel());
    await _openTickets(tester);
    final bridge = _bridge(tester);
    var changes = 0;
    bridge.changes.addListener(() => changes++);

    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);
    expect(bridge.path, '/admin/resources/tickets/new');
    expect(changes, greaterThan(0));

    Navigator.of(tester.element(find.byType(ResourceForm))).pop();
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsNothing);
    expect(bridge.path, '/admin/resources/tickets');
  });

  testWidgets('reportsRecordView', (tester) async {
    await _pump(tester, _guidePanel());
    await _openTickets(tester);

    await tester.tap(find.text('Printer jam'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsOneWidget);
    expect(_bridge(tester).path, '/admin/resources/tickets/12');
  });

  testWidgets('dialogKeepsPath', (tester) async {
    final panel = _guidePanel()
      ..ticketActions = [
        {'name': 'view'},
        {'name': 'edit'},
        {
          'name': 'assign',
          'label': 'Assign',
          'custom': true,
          'requires_confirmation': true,
        },
      ];
    await _pump(tester, panel);
    await _openTickets(tester);
    final bridge = _bridge(tester);

    await tester.tap(find.byKey(const Key('row-action-assign-1')));
    await tester.pumpAndSettle();
    expect(find.byType(AlertDialog), findsOneWidget);
    expect(bridge.path, '/admin/resources/tickets');
  });

  testWidgets('openNavigates', (tester) async {
    await _pump(tester, _guidePanel());
    final bridge = _bridge(tester);

    await bridge.open('/admin/pages/reports');
    await tester.pumpAndSettle();
    expect(find.text('REPORTS'), findsOneWidget);
    expect(bridge.path, '/admin/pages/reports');
  });

  testWidgets('openUnknownChangesNothing', (tester) async {
    await _pump(tester, _guidePanel());
    await _openTickets(tester);
    final bridge = _bridge(tester);

    await bridge.open('/admin/resources/nope');
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(bridge.path, '/admin/resources/tickets');

    // another panel's path: not opened here, even though tickets exist
    await tester.tap(find.byKey(const Key('nav-dashboard')));
    await tester.pumpAndSettle();
    await bridge.open('/other/resources/tickets');
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(bridge.path, '/admin/');
    expect(find.byType(DashboardPage), findsOneWidget);
  });

  testWidgets('overlayWiredWhenGuideUrl', (tester) async {
    await _pump(tester, _guidePanel());
    expect(find.byType(SupportGuide), findsOneWidget);
  });

  testWidgets('no overlay without a guide url', (tester) async {
    await _pump(tester, _guidePanel(guide: false));
    expect(find.byType(HelpButton), findsOneWidget);
    expect(find.byType(SupportGuide), findsNothing);
  });

  testWidgets('the help button and chat show above the create form', (
    tester,
  ) async {
    await _pump(tester, _guidePanel());
    await _openTickets(tester);
    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);

    final button = find.byKey(const Key('help-button'));
    expect(button.hitTestable(), findsOneWidget);
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('help-window')).hitTestable(), findsOneWidget);
    expect(find.byType(SupportChat), findsOneWidget);
    // the form stays open beneath
    expect(find.byType(ResourceForm), findsOneWidget);
  });
}
