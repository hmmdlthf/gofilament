// Flutter 3.47 deprecates this library for package:material_ui.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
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
  AdminPage(
    id: 'till',
    label: 'Till',
    fullscreen: true,
    builder: (_, __) => const Scaffold(body: Text('TILL')),
  ),
];

Future<void> _pump(
  WidgetTester tester,
  FakePanel panel, {
  Size size = const Size(1400, 900),
}) async {
  await pumpApp(tester, panel, pages: _pages, size: size);
  await signIn(tester);
}

const _phone = Size(375, 812);

final _helpButton = find.byKey(const Key('help-button'));

/// [control] is fully clear of the help button: their boxes don't
/// overlap and taps reach it at its centre and near each corner.
void _expectClear(WidgetTester tester, Finder control) {
  expect(_helpButton, findsOneWidget);
  expect(control, findsOneWidget);
  final button = tester.getRect(_helpButton);
  final rect = tester.getRect(control);
  expect(
    button.overlaps(rect),
    isFalse,
    reason: 'help button $button covers $control at $rect',
  );
  for (final at in const [
    Alignment.center,
    Alignment(-0.9, -0.9),
    Alignment(0.9, -0.9),
    Alignment(-0.9, 0.9),
    Alignment(0.9, 0.9),
  ]) {
    expect(control.hitTestable(at: at), findsOneWidget, reason: '$at');
  }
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

  testWidgets('routes above the list keep the published location', (
    tester,
  ) async {
    await _pump(tester, _guidePanel());
    // the locations the app publishes to the address bar
    final published = <String>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.navigation,
      (call) async {
        if (call.method == 'routeInformationUpdated') {
          final args = call.arguments as Map;
          published.add('${args['uri'] ?? args['location']}');
        }
        return null;
      },
    );
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.navigation,
        null,
      ),
    );
    await _openTickets(tester);
    expect(published, isNotEmpty);
    published.clear();
    final bridge = _bridge(tester);

    await tester.tap(find.text('Printer jam'));
    await tester.pumpAndSettle();
    expect(bridge.path, '/admin/resources/tickets/12');
    Navigator.of(tester.element(find.byType(RecordView))).pop();
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    expect(bridge.path, '/admin/resources/tickets/new');
    Navigator.of(tester.element(find.byType(ResourceForm))).pop();
    await tester.pumpAndSettle();

    await bridge.open('/admin/pages/till');
    await tester.pumpAndSettle();
    expect(bridge.path, '/admin/pages/till');
    Navigator.of(tester.element(find.text('TILL'))).pop();
    await tester.pumpAndSettle();

    expect(find.byType(ResourceListPage), findsOneWidget);
    expect(bridge.path, '/admin/resources/tickets');
    expect(
      published.where((l) => l != '/resources/tickets'),
      isEmpty,
      reason: '$published',
    );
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

  testWidgets('reportsEditForm', (tester) async {
    await _pump(tester, _guidePanel());
    await _openTickets(tester);

    await tester.tap(find.byKey(const Key('row-edit-1')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);
    expect(_bridge(tester).path, '/admin/resources/tickets/1/edit');
  });

  testWidgets('reportsReadOnlyForm', (tester) async {
    final panel = _guidePanel()
      ..ticketsHasInfolist = false
      ..ticketActions = [
        {'name': 'view'},
      ];
    await _pump(tester, panel);
    await _openTickets(tester);

    await tester.tap(find.byKey(const Key('row-view-1')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);
    expect(_bridge(tester).path, '/admin/resources/tickets/1');
  });

  testWidgets('an action form keeps the page path', (tester) async {
    final panel = _guidePanel()
      ..ticketActions = [
        {'name': 'view'},
        {'name': 'edit'},
        {'name': 'assign', 'label': 'Assign', 'custom': true, 'has_form': true},
      ];
    await _pump(tester, panel);
    await _openTickets(tester);

    await tester.tap(find.byKey(const Key('row-action-assign-1')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);
    expect(_bridge(tester).path, '/admin/resources/tickets');
  });

  testWidgets('a relation form keeps the record form path', (tester) async {
    final panel = helpPanel()
      ..support = {
        'chat_url': '/app/api/help',
        'guide_url': '/app/api/help/guide',
      };
    await _pump(tester, panel);
    await tester.tap(find.byKey(const Key('nav-resource:items')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('row-edit-1')));
    await tester.pumpAndSettle();
    expect(_bridge(tester).path, '/app/resources/items/1/edit');

    await tester.tap(find.byKey(const Key('rel-variants-edit-10')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsNWidgets(2));
    expect(_bridge(tester).path, '/app/resources/items/1/edit');
  });

  testWidgets('a full-screen page reports its path', (tester) async {
    await _pump(tester, _guidePanel());
    await _openTickets(tester);
    final bridge = _bridge(tester);

    await bridge.open('/admin/pages/till');
    await tester.pumpAndSettle();
    expect(find.text('TILL'), findsOneWidget);
    expect(bridge.path, '/admin/pages/till');

    Navigator.of(tester.element(find.text('TILL'))).pop();
    await tester.pumpAndSettle();
    expect(find.text('TILL'), findsNothing);
    expect(bridge.path, '/admin/resources/tickets');
  });

  group('the phone help button stays clear', () {
    testWidgets('of the list create button', (tester) async {
      await _pump(tester, _guidePanel(), size: _phone);
      await tester.tap(find.byTooltip('Menu'));
      await tester.pumpAndSettle();
      await _openTickets(tester);
      _expectClear(tester, find.byKey(const Key('list-create')));
    });

    testWidgets('of the form Save and Cancel', (tester) async {
      await _pump(tester, _guidePanel(), size: _phone);
      await tester.tap(find.byTooltip('Menu'));
      await tester.pumpAndSettle();
      // the items form is long: its buttons sit at the screen's bottom
      await tester.tap(find.byKey(const Key('nav-resource:items')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('row-edit-1')));
      await tester.pumpAndSettle();
      expect(find.byType(Dialog), findsOneWidget);
      expect(
        tester.getRect(find.byKey(const Key('form-save'))).bottom,
        greaterThan(_phone.height - 80),
      );

      _expectClear(tester, find.byKey(const Key('form-save')));
      _expectClear(tester, find.widgetWithText(OutlinedButton, 'Cancel'));
    });

    testWidgets('of the bottom navigation', (tester) async {
      await _pump(tester, _guidePanel()..layout = 'storefront', size: _phone);
      final nav = find.byKey(const Key('storefront-bottom-nav'));
      expect(nav, findsOneWidget);
      final items = find.descendant(
        of: nav,
        matching: find.byType(NavigationDestination),
      );
      expect(items, findsWidgets);
      for (var i = 0; i < items.evaluate().length; i++) {
        _expectClear(tester, items.at(i));
      }
    });

    testWidgets('and is absent while its sheet is open', (tester) async {
      await _pump(tester, _guidePanel(), size: _phone);
      await tester.tap(_helpButton);
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('help-sheet')), findsOneWidget);
      expect(_helpButton, findsNothing);
      // the sheet's Send is free to tap
      await tester.tap(find.text('New conversation'));
      await tester.pumpAndSettle();
      final send = find.descendant(
        of: find.byKey(const Key('help-sheet')),
        matching: find.widgetWithText(FilledButton, 'Send'),
      );
      for (final at in const [
        Alignment.center,
        Alignment(-0.9, -0.9),
        Alignment(0.9, -0.9),
        Alignment(-0.9, 0.9),
        Alignment(0.9, 0.9),
      ]) {
        expect(send.hitTestable(at: at), findsOneWidget, reason: '$at');
      }

      await tester.tap(find.byKey(const Key('help-close')));
      await tester.pumpAndSettle();
      expect(_helpButton, findsOneWidget);
    });
  });

  group('the wide help button stays clear', () {
    for (final size in const [Size(1280, 800), Size(900, 1000)]) {
      testWidgets('of the list pagination at ${size.width}x${size.height}', (
        tester,
      ) async {
        await _pump(tester, _guidePanel(), size: size);
        // a tablet keeps the navigation in a drawer
        if (find.byTooltip('Menu').evaluate().isNotEmpty) {
          await tester.tap(find.byTooltip('Menu'));
          await tester.pumpAndSettle();
        }
        await _openTickets(tester);
        expect(tester.getRect(_helpButton).bottom, size.height - 16);
        _expectClear(tester, find.byKey(const Key('list-next')));
        _expectClear(tester, find.byKey(const Key('list-prev')));
      });
    }

    for (final size in const [
      Size(900, 1000),
      Size(1024, 768),
      Size(800, 600),
    ]) {
      testWidgets('of the form Save and Cancel at ${size.width}x${size.height}',
          (tester) async {
        await _pump(tester, _guidePanel(), size: size);
        if (find.byTooltip('Menu').evaluate().isNotEmpty) {
          await tester.tap(find.byTooltip('Menu'));
          await tester.pumpAndSettle();
        }
        // the items form is long: its dialog reaches the screen's bottom
        await tester.tap(find.byKey(const Key('nav-resource:items')));
        await tester.pumpAndSettle();
        // a narrow window scrolls the table sideways to its row actions
        await tester.ensureVisible(find.byKey(const Key('row-edit-1')));
        await tester.pumpAndSettle();
        await tester.tap(find.byKey(const Key('row-edit-1')));
        await tester.pumpAndSettle();
        expect(find.byType(Dialog), findsOneWidget);
        _expectClear(tester, find.byKey(const Key('form-save')));
        _expectClear(tester, find.widgetWithText(OutlinedButton, 'Cancel'));
      });
    }
  });
}
