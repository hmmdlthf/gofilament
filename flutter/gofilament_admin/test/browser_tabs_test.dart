import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:gofilament_admin/src/browser_tabs.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

const _desktop = Size(1400, 900);
const _phone = Size(390, 800);

FakePanel _panel({int max = 20}) => FakePanel()
  ..withTickets = true
  ..browserTabs = max;

Future<void> _pump(WidgetTester tester, FakePanel panel,
    {Size size = _desktop, SessionStore? store, bool signedIn = false}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(GoFilamentAdmin(
      key: UniqueKey(), api: panel.api(store: store ?? MemorySessionStore())));
  await tester.pumpAndSettle();
  if (!signedIn) await signIn(tester);
}

List<BrowserTab> _tabs(WidgetTester tester) =>
    tester.widget<BrowserTabStrip>(find.byType(BrowserTabStrip)).tabs;
List<String> _titles(WidgetTester tester) =>
    [for (final t in _tabs(tester)) t.title];
String _active(WidgetTester tester) =>
    _tabs(tester).singleWhere((t) => t.active).title;
int _id(WidgetTester tester, String title) =>
    _tabs(tester).firstWhere((t) => t.title == title).id;

Future<void> _tap(WidgetTester tester, Finder at) async {
  await tester.tap(at);
  await tester.pumpAndSettle();
}

Future<void> _nav(WidgetTester tester, String id) =>
    _tap(tester, find.byKey(Key('nav-$id')));
Future<void> _tab(WidgetTester tester, String title) =>
    _tap(tester, find.byKey(Key('tab-${_id(tester, title)}')));

Future<void> _menu(WidgetTester tester, String title, String item) async {
  await tester.tap(find.byKey(Key('tab-${_id(tester, title)}')),
      buttons: kSecondaryMouseButton);
  await tester.pumpAndSettle();
  await _tap(tester, find.text(item));
}

/// The screen on show, not one waiting in another tab.
Finder _shown(Type type) => find.byType(type);

void main() {
  testWidgets('a panel without them has no tabs', (tester) async {
    await _pump(tester, FakePanel()..withTickets = true);
    expect(find.byType(BrowserTabStrip), findsNothing);
    await _nav(tester, 'resource:tickets');
    expect(find.byType(ResourceListPage, skipOffstage: false), findsOneWidget);
  });

  testWidgets('the menu opens a tab for each screen, once', (tester) async {
    await _pump(tester, _panel());
    expect(_titles(tester), ['Dashboard']);
    expect(_tabs(tester).single.closable, isFalse);

    await _nav(tester, 'resource:tickets');
    await _nav(tester, 'resource:items');
    expect(_titles(tester), ['Dashboard', 'Tickets', 'Items']);
    await _nav(tester, 'resource:tickets');
    expect(_titles(tester), ['Dashboard', 'Tickets', 'Items']);
    expect(_active(tester), 'Tickets');
    expect(tester.takeException(), isNull);
  });

  testWidgets('a tab keeps its screen while another is shown', (tester) async {
    await _pump(tester, _panel());
    await _nav(tester, 'resource:items');
    final list = tester.state(_shown(ResourceListPage));
    await tester.enterText(
        find.descendant(
            of: _shown(ResourceListPage), matching: find.byType(TextField)),
        'va');
    await tester.pumpAndSettle();
    await _nav(tester, 'resource:tickets');
    await _tab(tester, 'Items');
    expect(tester.state(_shown(ResourceListPage)), same(list));
    expect(find.text('va'), findsOneWidget);
  });

  testWidgets('a record opens in its tab, with the tabs in reach',
      (tester) async {
    await _pump(tester, _panel());
    final admin =
        tester.widget<AdminShell>(find.byType(AdminShell)).admin;
    await _nav(tester, 'resource:tickets');
    admin.openLocation('/resources/tickets/1');
    await tester.pumpAndSettle();
    expect(_shown(RecordView), findsOneWidget);
    expect(find.byType(BrowserTabStrip), findsOneWidget);
    expect(_active(tester), 'Ticket 1');
    expect(admin.location.value, '/resources/tickets/1');

    await _tab(tester, 'Dashboard');
    expect(_shown(RecordView), findsNothing);
    expect(admin.location.value, '/');
    await _tab(tester, 'Ticket 1');
    expect(_shown(RecordView), findsOneWidget);

    // the back button closes the record first
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(_shown(RecordView), findsNothing);
    expect(_active(tester), 'Tickets');
    expect(tester.takeException(), isNull);
  });

  testWidgets('a link on a record gets a tab of its own', (tester) async {
    await _pump(tester, _panel());
    final admin =
        tester.widget<AdminShell>(find.byType(AdminShell)).admin;
    await _nav(tester, 'resource:tickets');
    admin.openLocation('/resources/tickets/1');
    await tester.pumpAndSettle();
    admin.open('/resources/items');
    await tester.pumpAndSettle();
    expect(_titles(tester), ['Dashboard', 'Ticket 1', 'Items']);
    expect(_active(tester), 'Items');
  });

  testWidgets('closing, reopening, pinning and the other menu items',
      (tester) async {
    await _pump(tester, _panel());
    await _nav(tester, 'resource:tickets');
    await _nav(tester, 'resource:items');
    await _tap(tester, find.byKey(Key('close-tab-${_id(tester, 'Items')}')));
    expect(_titles(tester), ['Dashboard', 'Tickets']);
    expect(_active(tester), 'Tickets');
    await _menu(tester, 'Tickets', 'Reopen closed tab');
    expect(_titles(tester), ['Dashboard', 'Tickets', 'Items']);
    await _menu(tester, 'Items', 'Pin tab');
    expect(_titles(tester), ['Items', 'Dashboard', 'Tickets']);
    await _menu(tester, 'Tickets', 'Duplicate tab');
    expect(_titles(tester), ['Items', 'Dashboard', 'Tickets', 'Tickets']);
    await _menu(tester, 'Dashboard', 'Close the tabs after it');
    expect(_titles(tester), ['Items', 'Dashboard']);
    await _nav(tester, 'resource:tickets');
    await _menu(tester, 'Tickets', 'Close other tabs');
    expect(_titles(tester), ['Items', 'Tickets']);
    await tester.tap(find.byKey(Key('tab-${_id(tester, 'Tickets')}')),
        buttons: kMiddleMouseButton);
    await tester.pumpAndSettle();
    expect(_titles(tester), ['Items']);
    expect(tester.takeException(), isNull);
  });

  testWidgets('reloading a tab makes its screen anew', (tester) async {
    await _pump(tester, _panel());
    await _nav(tester, 'resource:items');
    final list = tester.state(_shown(ResourceListPage));
    await _menu(tester, 'Items', 'Reload tab');
    expect(tester.state(_shown(ResourceListPage)), isNot(same(list)));
  });

  testWidgets('a new tab takes the next screen', (tester) async {
    await _pump(tester, _panel());
    await _nav(tester, 'resource:tickets');
    await _tap(tester, find.byKey(const Key('new-tab')));
    expect(_active(tester), 'Dashboard');
    await _nav(tester, 'resource:tickets');
    expect(_titles(tester), ['Dashboard', 'Tickets', 'Tickets']);
  });

  testWidgets('Ctrl opens a screen behind', (tester) async {
    await _pump(tester, _panel());
    await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
    await _nav(tester, 'resource:tickets');
    await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
    expect(_titles(tester), ['Dashboard', 'Tickets']);
    expect(_active(tester), 'Dashboard');
  });

  testWidgets('dragging moves a tab', (tester) async {
    await _pump(tester, _panel());
    await _nav(tester, 'resource:tickets');
    await _nav(tester, 'resource:items');
    final from = tester.getCenter(find.byKey(Key('tab-${_id(tester, 'Items')}')));
    final drag = await tester.startGesture(from, kind: PointerDeviceKind.mouse);
    for (var i = 0; i < 12; i++) {
      await drag.moveBy(const Offset(-42, 0));
      await tester.pump(const Duration(milliseconds: 30));
    }
    await drag.up();
    await tester.pumpAndSettle();
    expect(_titles(tester), ['Items', 'Dashboard', 'Tickets']);
  });

  testWidgets('the limit closes the tab unused the longest', (tester) async {
    await _pump(tester, _panel(max: 3));
    await _nav(tester, 'resource:tickets');
    await _nav(tester, 'resource:items');
    await _tab(tester, 'Dashboard');
    await _tap(tester, find.byKey(const Key('new-tab')));
    expect(_titles(tester), ['Dashboard', 'Items', 'Dashboard']);
  });

  testWidgets('the tabs are there the next time, for the same user',
      (tester) async {
    final panel = _panel(), store = MemorySessionStore();
    await _pump(tester, panel, store: store);
    final admin =
        tester.widget<AdminShell>(find.byType(AdminShell)).admin;
    await _nav(tester, 'resource:tickets');
    admin.openLocation('/resources/tickets/1');
    await tester.pumpAndSettle();
    await _nav(tester, 'resource:items');
    await _menu(tester, 'Items', 'Pin tab');
    await _tab(tester, 'Ticket 1');

    await _pump(tester, panel, store: store, signedIn: true);
    expect(_titles(tester), ['Items', 'Dashboard', 'Ticket 1']);
    expect(_tabs(tester).first.pinned, isTrue);
    expect(_active(tester), 'Ticket 1');
    expect(_shown(RecordView), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a list loads again after a change in another tab',
      (tester) async {
    final panel = _panel();
    await _pump(tester, panel);
    final admin =
        tester.widget<AdminShell>(find.byType(AdminShell)).admin;
    await _nav(tester, 'resource:items');
    await _nav(tester, 'resource:tickets');
    int loads() => panel.requests
        .where((r) => r.method == 'GET' && r.url.path.endsWith('/items'))
        .length;
    final before = loads();
    await _tab(tester, 'Items');
    expect(loads(), before, reason: 'nothing changed');
    await _tab(tester, 'Tickets');
    admin.writes++; // as a save does
    await _tab(tester, 'Items');
    expect(loads(), greaterThan(before));
  });

  for (final (name, size, rtl) in [
    ('desktops', _desktop, false),
    ('small desktops', const Size(1024, 768), false),
    ('small tablets', const Size(600, 900), false),
    ('desktops in Arabic', _desktop, true),
  ]) {
    testWidgets('one line with the menu button and the others: $name',
        (tester) async {
      final panel = _panel()
        ..sidebar = {
          'modes': ['expanded', 'icons'],
          'default': 'expanded'
        }
        ..bilingual = rtl
        ..globalSearch = true
        ..notificationsOn = true
        ..topbarMeter = true
        ..tenants = [
          {'key': '1', 'name': 'A tenant with a rather long name of its own'},
          {'key': '2', 'name': 'Bee'},
        ];
      await _pump(tester, panel, size: size);
      final admin = tester.widget<AdminShell>(find.byType(AdminShell)).admin;
      if (rtl) {
        await admin.setLanguage('ar');
        await tester.pumpAndSettle();
      }
      for (var i = 0; i < 12; i++) {
        await _tap(tester, find.byKey(const Key('new-tab')));
      }
      expect(tester.takeException(), isNull);
      expect(find.byKey(const Key('topbar-title')), findsNothing);
      final line = [
        size.width < 1024
            ? find.byIcon(Icons.menu)
            : find.byKey(const Key('sidebar-toggle')),
        find.byType(ReorderableList),
        find.byKey(const Key('new-tab')),
        find.byKey(const Key('tenant-menu')),
        find.byKey(const Key('global-search')),
        find.byKey(const Key('account-menu')),
      ].map(tester.getRect).toList();
      for (var i = 1; i < line.length; i++) {
        final (a, b) = rtl ? (line[i], line[i - 1]) : (line[i - 1], line[i]);
        expect(a.right, lessThanOrEqualTo(b.left + 0.1), reason: 'part $i');
      }
      final bar = tester.getRect(find.byKey(const Key('browser-tabs')));
      for (final r in line) {
        expect(r.top, greaterThanOrEqualTo(bar.top));
        expect(r.bottom, lessThanOrEqualTo(bar.bottom));
      }
      expect(line[1].width, greaterThan(120), reason: 'room for a tab');
    });
  }

  group('split view', () {
    List<String> shown(WidgetTester tester) => [
          for (final t in _tabs(tester))
            if (t.onScreen) t.title
        ];
    // the pages on screen, from left to right
    List<Rect> pages(WidgetTester tester) => [
          for (final t in _tabs(tester))
            if (t.onScreen) tester.getRect(find.byKey(ValueKey('tab-view-${t.id}')))
        ]..sort((a, b) => a.left.compareTo(b.left));
    Future<void> split(WidgetTester tester, String item) async {
      await _tap(tester, find.byKey(const Key('split-view')));
      await _tap(tester, find.widgetWithText(PopupMenuItem<VoidCallback>, item));
    }

    Future<void> two(WidgetTester tester, {Size size = _desktop, SessionStore? store}) async {
      await _pump(tester, _panel(), size: size, store: store);
      await _nav(tester, 'resource:tickets');
      await _nav(tester, 'resource:items');
      await split(tester, 'Tickets');
    }

    testWidgets('two tabs side by side, each laid out for its width',
        (tester) async {
      await two(tester);
      expect(_titles(tester), ['Dashboard', 'Items', 'Tickets']);
      expect(shown(tester), ['Items', 'Tickets']);
      expect(_active(tester), 'Tickets');
      expect(find.byType(ResourceListPage), findsNWidgets(2));
      final at = pages(tester);
      expect(at[0].width, at[1].width);
      expect(at[1].left - at[0].right, 10);
      expect(
          AdminFormFactor.of(tester.element(find.byType(ResourceListPage).first)),
          AdminFormFactor.phone);
      expect(tester.takeException(), isNull);

      // a tap in the other one chooses it
      await tester.tapAt(at[0].center);
      await tester.pumpAndSettle();
      expect(_active(tester), 'Items');
      final admin =
          tester.widget<AdminShell>(find.byType(AdminShell)).admin;
      expect(admin.location.value, '/resources/items');
    });

    testWidgets('the menu opens a screen in the chosen side', (tester) async {
      await two(tester);
      await _nav(tester, 'dashboard');
      expect(_titles(tester), ['Dashboard', 'Items', 'Dashboard']);
      expect(shown(tester), ['Items', 'Dashboard']);
      await _nav(tester, 'resource:items');
      expect(_active(tester), 'Items');
      expect(shown(tester), ['Items', 'Dashboard']);
    });

    testWidgets('swapping, leaving, separating and closing', (tester) async {
      await two(tester);
      final list = tester.stateList(find.byType(ResourceListPage)).toSet();
      await split(tester, 'Swap sides');
      expect(shown(tester), ['Tickets', 'Items']);
      await _tab(tester, 'Dashboard');
      expect(shown(tester), ['Dashboard']);
      await _tab(tester, 'Items');
      expect(shown(tester), ['Tickets', 'Items']);
      expect(tester.stateList(find.byType(ResourceListPage)).toSet(), list);
      await split(tester, 'Separate split view');
      expect(shown(tester), ['Items']);
      await _menu(tester, 'Dashboard', 'Open in split view');
      expect(shown(tester), ['Items', 'Dashboard']);
      await split(tester, 'Close the right page');
      expect(shown(tester), ['Items']);
      await _menu(tester, 'Items', 'Open in split view');
      expect(shown(tester), ['Items', 'Dashboard']);
      await _nav(tester, 'resource:tickets');
      expect(shown(tester), ['Items', 'Tickets']);
      expect(tester.takeException(), isNull);
    });

    testWidgets('the divider is dragged and has keys', (tester) async {
      await two(tester);
      final half = pages(tester)[0].width;
      await tester.drag(find.byType(SplitDivider), const Offset(-80, 0));
      await tester.pumpAndSettle();
      expect(pages(tester)[0].width, half - 80);
      Focus.of(tester.element(find.descendant(
              of: find.byType(SplitDivider), matching: find.byType(MouseRegion))))
          .requestFocus();
      await tester.pump();
      await tester.sendKeyEvent(LogicalKeyboardKey.arrowRight);
      await tester.pumpAndSettle();
      expect(pages(tester)[0].width, greaterThan(half - 80));
      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      await tester.pumpAndSettle();
      expect(pages(tester)[0].width, half);
      await tester.drag(find.byType(SplitDivider), const Offset(-900, 0));
      await tester.pumpAndSettle();
      expect(pages(tester)[0].width, 340);
    });

    testWidgets('a tab is dragged onto a side', (tester) async {
      await _pump(tester, _panel());
      await _nav(tester, 'resource:tickets');
      await _nav(tester, 'resource:items');
      final drag = await tester.startGesture(
          tester.getCenter(find.byKey(Key('tab-${_id(tester, 'Tickets')}'))),
          kind: PointerDeviceKind.mouse);
      await drag.moveBy(const Offset(20, 5));
      await tester.pump();
      await drag.moveTo(const Offset(500, 400));
      await tester.pump();
      expect(find.byType(SplitDropZone), findsOneWidget);
      await drag.up();
      await tester.pumpAndSettle();
      expect(find.byType(SplitDropZone), findsNothing);
      expect(shown(tester), ['Tickets', 'Items']);
      expect(_active(tester), 'Tickets');
      expect(tester.takeException(), isNull);
    });

    testWidgets('a change on one side loads the other again', (tester) async {
      final panel = _panel();
      await _pump(tester, panel);
      await _nav(tester, 'resource:tickets');
      await _nav(tester, 'resource:items');
      await split(tester, 'Tickets');
      final admin =
          tester.widget<AdminShell>(find.byType(AdminShell)).admin;
      int loads(String slug) => panel.requests
          .where((r) => r.url.path.endsWith('/$slug') && r.method == 'GET')
          .length;
      final items = loads('items'), tickets = loads('tickets');
      admin.writes++;
      await tester.pumpAndSettle();
      expect(loads('items'), items + 1);
      expect(loads('tickets'), tickets);
    });

    testWidgets('the pair is there the next time, and when there is room',
        (tester) async {
      final store = MemorySessionStore();
      await two(tester, store: store);
      await _pump(tester, _panel(), store: store, signedIn: true);
      expect(shown(tester), ['Items', 'Tickets']);
      tester.view.physicalSize = const Size(650, 800);
      await tester.pumpAndSettle();
      expect(shown(tester), ['Tickets']);
      expect(find.byKey(const Key('split-view')), findsNothing);
      tester.view.physicalSize = _desktop;
      await tester.pumpAndSettle();
      expect(shown(tester), ['Items', 'Tickets']);
      expect(tester.takeException(), isNull);
    });

    testWidgets('a form is a dialog over both', (tester) async {
      await two(tester);
      final form = showResourceForm(
          tester.element(find.byType(ResourceListPage).last),
          admin: tester.widget<AdminShell>(find.byType(AdminShell)).admin,
          slug: 'items');
      await tester.pumpAndSettle();
      expect(tester.getSize(find.byType(ResourceForm)).width, 880);
      expect(AdminSizes.of(tester.element(find.byType(ResourceForm))).isDesktop,
          isTrue);
      Navigator.of(tester.element(find.byType(ResourceForm))).pop();
      await form;
    });

    testWidgets('a panel can do without', (tester) async {
      await _pump(tester, _panel()..splitTabs = false);
      expect(find.byKey(const Key('split-view')), findsNothing);
    });
  });

  testWidgets('phones have a count that opens the tabs as cards',
      (tester) async {
    await _pump(tester, _panel(), size: _phone);
    expect(find.byType(BrowserTabStrip), findsNothing);
    for (final id in ['resource:tickets', 'resource:items']) {
      await _tap(tester, find.byIcon(Icons.menu));
      await _nav(tester, id);
    }
    expect(
        find.descendant(
            of: find.byKey(const Key('tab-count')), matching: find.text('3')),
        findsOneWidget);
    String title() =>
        tester.widget<Text>(find.byKey(const Key('topbar-title'))).data!;
    expect(title(), 'Items');

    // a swipe over the bar goes to the tab beside it
    await tester.fling(
        find.byKey(const Key('topbar-title')), const Offset(120, 0), 900);
    await tester.pumpAndSettle();
    expect(title(), 'Tickets');

    await _tap(tester, find.byKey(const Key('tab-count')));
    final cards = find.byType(BrowserTabOverview);
    expect(find.descendant(of: cards, matching: find.text('Items')),
        findsOneWidget);
    await tester.drag(find.descendant(of: cards, matching: find.text('Tickets')),
        const Offset(300, 0));
    await tester.pumpAndSettle();
    expect(find.text('2 open tabs'), findsOneWidget);
    await _tap(
        tester, find.descendant(of: cards, matching: find.text('Dashboard')));
    expect(cards, findsNothing);
    expect(title(), 'Dashboard');
    expect(tester.takeException(), isNull);
  });

  testWidgets('on a phone a record has the whole screen', (tester) async {
    await _pump(tester, _panel(), size: _phone);
    final admin =
        tester.widget<AdminShell>(find.byType(AdminShell)).admin;
    admin.openLocation('/resources/tickets/1');
    await tester.pumpAndSettle();
    expect(_shown(RecordView), findsOneWidget);
    expect(find.byKey(const Key('topbar-title')), findsNothing);
    await _tap(tester, find.byType(BackButton));
    expect(find.byKey(const Key('topbar-title')), findsOneWidget);
  });
}
