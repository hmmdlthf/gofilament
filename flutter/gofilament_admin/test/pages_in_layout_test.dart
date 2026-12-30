import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show pumpApp, signIn;
import 'fake_panel.dart';

const _desktop = Size(1400, 900);
const _tablet = Size(800, 1000);
const _phone = Size(390, 800);

FakePanel _panel() => FakePanel()
  ..withTickets = true
  ..pagesInLayout = true;

final _menu = find.byKey(const Key('sidebar-expanded'));
final _topBar = find.byKey(const Key('topbar-title'));

Future<AdminController> _open(WidgetTester tester, FakePanel panel,
    {Size size = _desktop, String at = '/resources/tickets'}) async {
  await pumpApp(tester, panel, size: size);
  await signIn(tester);
  final admin = tester.widget<AdminShell>(find.byType(AdminShell)).admin;
  admin.openLocation(at);
  await tester.pumpAndSettle();
  return admin;
}

Future<void> _tap(WidgetTester tester, Finder at) async {
  await tester.tap(at);
  await tester.pumpAndSettle();
}

int _loads(FakePanel panel) => panel.requests
    .where((r) => r.method == 'GET' && r.url.path.endsWith('/tickets'))
    .length;

void main() {
  testWidgets('without it a record covers the window', (tester) async {
    await _open(tester, FakePanel()..withTickets = true);
    await _tap(tester, find.text('Cannot log in'));
    expect(find.byType(RecordView), findsOneWidget);
    expect(_menu, findsNothing);
  });

  testWidgets('on a desktop a record opens beside the menu', (tester) async {
    final admin = await _open(tester, _panel());
    await _tap(tester, find.text('Cannot log in'));
    expect(_menu, findsOneWidget);
    expect(_topBar, findsOneWidget);
    expect(tester.getTopLeft(find.byType(RecordView)).dx,
        tester.getTopRight(_menu).dx);
    expect(admin.location.value, '/resources/tickets/1');

    await _tap(tester, find.byType(BackButton));
    expect(find.byType(RecordView), findsNothing);
    expect(admin.location.value, '/resources/tickets');

    // the device's back button closes it too
    await _tap(tester, find.text('Cannot log in'));
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsNothing);
    expect(find.byType(ResourceListPage), findsOneWidget);
  });

  testWidgets('from right to left the menu is on the other side',
      (tester) async {
    final admin = await _open(tester, _panel()..bilingual = true);
    await admin.setLanguage('ar');
    await tester.pumpAndSettle();
    await _tap(tester, find.text('Cannot log in'));
    expect(tester.getTopRight(find.byType(RecordView)).dx,
        tester.getTopLeft(_menu).dx);
  });

  for (final (name, size) in [('tablet', _tablet), ('phone', _phone)]) {
    testWidgets('on a $name it has the whole screen', (tester) async {
      await _open(tester, _panel(), size: size);
      await _tap(tester, find.text('Cannot log in'));
      expect(tester.getSize(find.byType(RecordView)), size);
      expect(_topBar, findsNothing);
      await _tap(tester, find.byType(BackButton));
      expect(_topBar, findsOneWidget);
    });
  }

  testWidgets('a menu on a phone leaves the top bar, and back closes it',
      (tester) async {
    await _open(tester, _panel(), size: _phone);
    showMenu<void>(
        context: tester.element(find.byType(ResourceListPage)),
        position: RelativeRect.fill,
        items: const [PopupMenuItem(child: Text('A menu'))]);
    await tester.pumpAndSettle();
    expect(_topBar, findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.text('A menu'), findsNothing);
    expect(find.byType(ResourceListPage), findsOneWidget);
  });

  testWidgets('the window can change size with a record open', (tester) async {
    await _open(tester, _panel());
    await _tap(tester, find.text('Cannot log in'));
    final record = tester.state(find.byType(RecordView));
    tester.view.physicalSize = _tablet;
    await tester.pumpAndSettle();
    expect(tester.state(find.byType(RecordView)), same(record));
    expect(_topBar, findsNothing);
    tester.view.physicalSize = _desktop;
    await tester.pumpAndSettle();
    expect(tester.state(find.byType(RecordView)), same(record));
    expect(_menu, findsOneWidget);
  });

  testWidgets('the menu closes the record, on its own list too',
      (tester) async {
    final panel = _panel();
    final admin = await _open(tester, panel);
    await _tap(tester, find.text('Cannot log in'));
    await _tap(tester, find.byKey(const Key('nav-resource:tickets')));
    expect(find.byType(RecordView), findsNothing);
    expect(admin.location.value, '/resources/tickets');

    // after a change the list loads again
    final before = _loads(panel);
    await _tap(tester, find.text('Cannot log in'));
    admin.writes++; // as a save does
    await _tap(tester, find.byKey(const Key('nav-resource:tickets')));
    expect(_loads(panel), before + 1);

    await _tap(tester, find.text('Cannot log in'));
    await _tap(tester, find.byKey(const Key('nav-resource:items')));
    expect(find.byType(RecordView), findsNothing);
    expect(admin.location.value, '/resources/items');
    expect(tester.takeException(), isNull);
  });

  testWidgets('a link on a record opens the other record in its place',
      (tester) async {
    final panel = _panel()
      ..ticketActions = [
        {'name': 'view'},
        {'name': 'open', 'label': 'Open', 'custom': true, 'link': true},
      ];
    panel.ticketRow = {
      ...panel.ticketRow,
      'actions': ['open'],
      'links': {'open': '/app/tickets/2'},
    };
    final admin = await _open(tester, panel);
    await _tap(tester, find.text('Cannot log in'));
    await _tap(tester, find.byKey(const Key('view-action-open')));
    expect(tester.widget<RecordView>(find.byType(RecordView)).id, '2');
    expect(admin.location.value, '/resources/tickets/2');
    await _tap(tester, find.byType(BackButton));
    expect(find.byType(ResourceListPage), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a direct link opens the record beside the menu',
      (tester) async {
    final admin =
        await _open(tester, _panel(), at: '/resources/tickets/1');
    expect(find.byType(RecordView), findsOneWidget);
    expect(_menu, findsOneWidget);
    // and the same one again, such as from the search in the top bar
    admin.open('/resources/tickets/1');
    await tester.pumpAndSettle();
    expect(find.byType(RecordView, skipOffstage: false), findsOneWidget);
  });

  testWidgets('a form stays a dialog over the panel', (tester) async {
    final admin = await _open(tester, _panel());
    await _tap(tester, find.text('Cannot log in'));
    await _tap(tester, find.byKey(const Key('view-edit')));
    final form = find.byType(ResourceForm);
    expect(form, findsOneWidget);
    // the menu is behind the form: nothing typed is lost by pressing it
    await tester.tap(find.byKey(const Key('nav-resource:items')),
        warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(form, findsOneWidget);
    expect(admin.location.value, '/resources/tickets/1');
    await _tap(tester, find.byKey(const Key('form-view')));
    expect(find.byType(RecordView), findsOneWidget);
  });
}
