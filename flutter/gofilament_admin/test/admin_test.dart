import 'dart:convert';

import 'package:archive/archive.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'fake_panel.dart';

Future<void> pumpApp(WidgetTester tester, FakePanel panel,
    {Size size = const Size(1400, 900),
    List<AdminPage> pages = const []}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(GoFilamentAdmin(api: panel.api(), pages: pages));
  await tester.pumpAndSettle();
}

Future<void> signIn(WidgetTester tester) async {
  await tester.enterText(find.byKey(const Key('login-username')), 'owner');
  await tester.enterText(
      find.byKey(const Key('login-password')), 'secret-pass');
  await tester.tap(find.byKey(const Key('login-submit')));
  await tester.pumpAndSettle();
}

Future<void> openItems(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('nav-resource:items')));
  await tester.pumpAndSettle();
}

void main() {
  group('login', () {
    testWidgets('shows the brand from the public boot payload', (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);

      expect(find.text('Acme Stores'), findsOneWidget);
      expect(find.text('Retail made simple'), findsOneWidget);
      expect(
          find.text('Powered by GoFilament'), findsNothing); // hide_powered_by
      expect(panel.requests.first.url.path, '/app/api/boot');
      expect(
          panel.requests.first.headers.containsKey('Authorization'), isFalse);
    });

    testWidgets('validates, rejects wrong credentials, then signs in',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);

      await tester.tap(find.byKey(const Key('login-submit')));
      await tester.pumpAndSettle();
      expect(find.text('Enter your username or email'), findsOneWidget);

      await tester.enterText(find.byKey(const Key('login-username')), 'owner');
      await tester.enterText(find.byKey(const Key('login-password')), 'wrong');
      await tester.tap(find.byKey(const Key('login-submit')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('login-error')), findsOneWidget);
      expect(
          find.text('The username or password is incorrect.'), findsOneWidget);

      await signIn(tester);
      expect(find.text('Welcome back, Olivia'), findsOneWidget);
      expect(find.text('12,500.00'), findsOneWidget); // dashboard stat
    });

    testWidgets('signing out returns to the login screen', (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);

      await tester.tap(find.byKey(const Key('account-menu')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('account-menu-logout')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('confirm-sign-out')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('login-submit')), findsOneWidget);
    });
  });

  group('shell', () {
    testWidgets('groups navigation and applies the server palette',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);

      expect(find.text('CATALOGUE'), findsOneWidget);
      expect(find.text('Items'), findsOneWidget);
      final theme = Theme.of(tester.element(find.text('Items')));
      expect(theme.extension<AdminPalette>()!.color('primary', 600),
          const Color(0xFF4F46E5));
    });

    testWidgets(
        'custom pages appear in navigation; fullscreen pages take the window',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel, pages: [
        AdminPage(
            id: 'reports',
            label: 'Reports',
            group: 'Catalogue',
            builder: (_, __) => const Center(child: Text('REPORTS BODY'))),
        AdminPage(
          id: 'pos',
          label: 'Point of Sale',
          fullscreen: true,
          builder: (ctx, admin) =>
              Scaffold(body: Center(child: Text('POS for ${admin.brandName}'))),
        ),
      ]);
      await signIn(tester);

      await tester.tap(find.byKey(const Key('nav-page:reports')));
      await tester.pumpAndSettle();
      expect(find.text('REPORTS BODY'), findsOneWidget);
      expect(find.byKey(const Key('account-menu')), findsOneWidget);

      await tester.tap(find.byKey(const Key('nav-page:pos')));
      await tester.pumpAndSettle();
      expect(find.text('POS for Acme Stores'), findsOneWidget);
      expect(find.byKey(const Key('account-menu')).hitTestable(), findsNothing);
    });

    testWidgets('a custom page opens a record of the panel in place',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel, pages: [
        AdminPage(
            id: 'agenda',
            label: 'Agenda',
            builder: (_, admin) => Center(
                child: TextButton(
                    key: const Key('agenda-open'),
                    onPressed: () => admin.open('/app/resources/items/1'),
                    child: const Text('Open Rings')))),
      ]);
      await signIn(tester);
      await tester.tap(find.byKey(const Key('nav-page:agenda')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('agenda-open')));
      await tester.pumpAndSettle();
      // the Items list, with record 1 open
      expect(find.byKey(const Key('agenda-open')), findsNothing);
      expect(find.text('Variants (1)'), findsOneWidget);
    });

    testWidgets('narrow screens use a drawer', (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel, size: const Size(420, 800));
      await signIn(tester);

      expect(find.byKey(const Key('nav-resource:items')), findsNothing);
      await tester.tap(find.byTooltip('Menu'));
      await tester.pumpAndSettle();
      await openItems(tester);
      expect(find.text('Rings'), findsOneWidget); // card list
    });
  });

  group('resource list', () {
    testWidgets('renders typed cells, pages, sorts, filters and searches',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      // per_page = 2 from the schema
      expect(find.text('Rings'), findsOneWidget);
      expect(find.text('Chains'), findsOneWidget);
      expect(find.text('Bangles'), findsNothing);
      expect(find.text('1–2 of 3'), findsOneWidget);
      expect(find.text('LKR 1,500.50'), findsOneWidget); // money
      expect(find.text('live'), findsOneWidget); // badge
      expect(find.text('HIDDEN'), findsNothing); // hidden-by-default column

      await tester.tap(find.byKey(const Key('list-next')));
      await tester.pumpAndSettle();
      expect(find.text('Bangles'), findsOneWidget);
      expect(find.text('3–3 of 3'), findsOneWidget);

      await tester.tap(find.text('NAME'));
      await tester.pumpAndSettle();
      expect(panel.requests.last.url.queryParameters['sort'], 'name');
      expect(panel.requests.last.url.queryParameters['page'], '1');

      await tester.tap(find.byKey(const Key('filter-status')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Draft').last);
      await tester.pumpAndSettle();
      expect(panel.requests.last.url.queryParameters['filter_status'], 'draft');
      expect(find.text('Status: Draft'), findsOneWidget);
      expect(find.text('1–1 of 1'), findsOneWidget);

      await tester.enterText(find.byKey(const Key('list-search')), 'zzz');
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pumpAndSettle();
      expect(panel.requests.last.url.queryParameters['search'], 'zzz');
      expect(find.text('No records match your search.'), findsOneWidget);
    });

    testWidgets('inline toggle updates the cell through the API',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('cell-is_active-2')));
      await tester.pumpAndSettle();
      expect(panel.items[1]['is_active'], isTrue);
      expect(panel.requests.last.url.path, '/app/api/resources/items/2/cell');
    });

    testWidgets('deletes one record after confirmation and several in bulk',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-delete-1')));
      await tester.pumpAndSettle();
      expect(panel.items.length, 3); // nothing until confirmed
      await tester.tap(find.byKey(const Key('confirm-delete')));
      await tester.pumpAndSettle();
      expect(panel.items.map((i) => i['id']), [2, 3]);

      await tester.tap(find.byType(Checkbox).first); // select all on the page
      await tester.pumpAndSettle();
      expect(find.text('2 selected'), findsOneWidget);
      await tester.tap(find.byKey(const Key('bulk-delete')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('confirm-delete')));
      await tester.pumpAndSettle();
      expect(panel.items, isEmpty);
      expect(find.text('No records yet.'), findsOneWidget);
    });

    testWidgets('hides actions the user is not allowed to use', (tester) async {
      final panel = FakePanel()
        ..canCreate = false
        ..canDelete = false;
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      expect(find.byKey(const Key('list-create')), findsNothing);
      expect(find.byKey(const Key('row-delete-1')), findsNothing);
      expect(find.byKey(const Key('row-edit-1')), findsOneWidget);
    });
  });

  group('resource form', () {
    testWidgets('after_create edit: the new record opens with its relations',
        (tester) async {
      final panel = FakePanel()..editAfterCreate = true;
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('list-create')));
      await tester.pumpAndSettle();
      expect(find.text('Edit Item'), findsNothing);
      expect(find.byKey(const Key('relation-tabs')), findsNothing);
      await tester.enterText(find.byKey(const Key('field-code')), 'BANGLE');
      await tester.enterText(find.byKey(const Key('field-name')), 'Bangle');
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();

      expect(panel.items.length, 4);
      expect(find.text('Edit Item'), findsOneWidget); // still open, now editing
      expect(find.text('Created'), findsOneWidget);
      expect(find.byKey(const Key('relation-tabs')), findsOneWidget);
      expect(find.byKey(const Key('rel-variants-add')), findsOneWidget);

      // saving again updates the same record instead of creating another
      await tester.enterText(
          find.byKey(const Key('field-name')), 'Gold bangle');
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
      expect(panel.items.length, 4);
      expect(panel.items.last['name'], 'Gold bangle');
    });

    testWidgets('closing the form after it created a record reloads the list',
        (tester) async {
      final panel = FakePanel()..editAfterCreate = true;
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);
      await tester.tap(find.byKey(const Key('list-create')));
      await tester.pumpAndSettle();
      await tester.enterText(find.byKey(const Key('field-code')), 'BANGLE');
      await tester.enterText(find.byKey(const Key('field-name')), 'Bangle');
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
      int listLoads() => panel.requests
          .where((r) =>
              r.method == 'GET' && r.url.path.endsWith('/resources/items'))
          .length;
      final before = listLoads();
      await tester.tap(find.byKey(const Key('form-close')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('form-close')), findsNothing);
      expect(listLoads(), greaterThan(before));
    });

    testWidgets('create: renders the schema, validates and posts typed values',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('list-create')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('form-close')), findsOneWidget);
      expect(find.text('Basic details'), findsOneWidget);
      expect(find.text('Code *'), findsOneWidget);

      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
      expect(find.text('Code is required'), findsOneWidget);
      expect(panel.items.length, 3);

      await tester.enterText(
          find.byKey(const Key('field-code')), 'EARRING-TOO-LONG');
      await tester.enterText(find.byKey(const Key('field-name')), 'Earrings');
      await tester.enterText(find.byKey(const Key('field-price')), '99.5');

      // short local select -> dropdown
      await tester.tap(find.byKey(const Key('field-category_id')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Jewellery').last);
      await tester.pumpAndSettle();

      // remote select -> searchable picker
      await tester.tap(find.byKey(const Key('field-supplier_id')));
      await tester.pumpAndSettle();
      await tester.enterText(find.byKey(const Key('picker-search')), 'bright');
      await tester.pump(const Duration(milliseconds: 350));
      await tester.pumpAndSettle();
      expect(find.text('Agasthi Traders'), findsNothing);
      await tester.tap(find.byKey(const Key('option-41')));
      await tester.pumpAndSettle();
      expect(find.text('Bright Metals'), findsOneWidget);

      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();

      final created = panel.items.last;
      expect(created['code'], 'EARRING-TO'); // max_length 10 enforced
      expect(created['name'], 'Earrings');
      expect(created['price'], 99.5); // number, not string
      expect(created['category_id'], '2');
      expect(created['supplier_id'], '41');
      expect(created['is_active'], isTrue); // toggle default
      expect(
          find.byKey(const Key('form-close')), findsNothing); // dialog closed
    });

    testWidgets('edit: prefills the record, shows remote labels and saves',
        (tester) async {
      final panel = FakePanel();
      panel.items[0]['supplier_id'] = 40;
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-edit-1')));
      await tester.pumpAndSettle();
      expect(find.text('Edit Item'), findsOneWidget);
      expect(
          tester
              .widget<TextFormField>(find.byKey(const Key('field-name')))
              .controller!
              .text,
          'Rings');
      expect(find.text('Agasthi Traders'),
          findsOneWidget); // label of the saved remote value
      expect(find.text('Jewellery'), findsOneWidget); // category 2

      await tester.enterText(find.byKey(const Key('field-name')), 'Gold Rings');
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
      expect(panel.items[0]['name'], 'Gold Rings');
      expect(
          panel.requests.last.url.path.startsWith('/app/api/resources/items'),
          isTrue);
    });

    testWidgets(
        'shows the server message when saving fails and keeps the form open',
        (tester) async {
      final panel = FakePanel()
        ..failNextSaveWith = 'A record with the same code already exists';
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('list-create')));
      await tester.pumpAndSettle();
      await tester.enterText(find.byKey(const Key('field-code')), 'RING');
      await tester.enterText(find.byKey(const Key('field-name')), 'Dup');
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();

      expect(find.byKey(const Key('form-error')), findsOneWidget);
      expect(find.text('A record with the same code already exists'),
          findsOneWidget);
      expect(find.byKey(const Key('form-close')), findsOneWidget);
    });

    testWidgets('view mode is read only', (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-view-1')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('form-save')), findsNothing);
      expect(
          tester
              .widget<TextFormField>(find.byKey(const Key('field-name')))
              .enabled,
          isFalse);
    });
  });

  group('row actions', () {
    testWidgets('per-row abilities hide edit and delete on locked records',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      expect(find.byKey(const Key('row-edit-1')), findsOneWidget);
      expect(find.byKey(const Key('row-edit-2')), findsNothing);
      expect(find.byKey(const Key('row-delete-2')), findsNothing);
      expect(find.byKey(const Key('row-view-2')), findsOneWidget);
    });

    testWidgets('confirmed action runs and refreshes the row', (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-action-archive-1')));
      await tester.pumpAndSettle();
      expect(find.text('Archive item?'), findsOneWidget);
      await tester.tap(find.byKey(const Key('confirm-action')));
      await tester.pumpAndSettle();
      expect(panel.items[0]['archived'], isTrue);
      expect(find.text('Archived'), findsOneWidget);
      expect(find.byKey(const Key('row-action-archive-1')), findsNothing);
    });

    testWidgets('link action opens the row URL without calling the server',
        (tester) async {
      final panel = FakePanel();
      final opened = <String>[];
      final previous = openLink;
      openLink = (url) async {
        opened.add(url);
        return true;
      };
      addTearDown(() => openLink = previous);
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      expect(find.byKey(const Key('row-action-receipt-2')), findsNothing);
      await tester.tap(find.byKey(const Key('row-action-receipt-1')));
      await tester.pumpAndSettle();
      expect(opened, ['https://example.test/receipt/1']);
      expect(
          panel.requests.where((r) => r.url.path.contains('/actions/receipt')),
          isEmpty);
    });

    testWidgets('list header actions confirm or ask, then run on the list',
        (tester) async {
      final panel = FakePanel()..headerActions = true;
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      Finder button(String id) => find.byKey(Key('list-$id')).evaluate().isEmpty
          ? find.byKey(Key('list-more-$id'))
          : find.byKey(Key('list-$id'));
      Future<void> tapTool(String id) async {
        if (find.byKey(Key('list-$id')).evaluate().isEmpty) {
          await tester.tap(find.byKey(const Key('list-more')));
          await tester.pumpAndSettle();
        }
        await tester.tap(button(id));
        await tester.pumpAndSettle();
      }

      await tapTool('header-archive_all');
      expect(find.text('Archive every item?'), findsOneWidget);
      await tester.tap(find.byKey(const Key('confirm-header-action')));
      await tester.pumpAndSettle();
      expect(panel.items.every((i) => i['archived'] == true), isTrue);
      expect(find.text('All archived'), findsOneWidget);

      final price = panel.items[0]['price'] as num;
      await tapTool('header-discount_all');
      await tester.enterText(find.byKey(const Key('field-percent')), '10');
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
      expect(panel.items[0]['price'], closeTo(price * 0.9, 0.001));
      expect(
          panel.requests.any((r) =>
              r.url.path.endsWith('/resources/items/actions/discount_all')),
          isTrue);

      final opened = <String>[];
      final previous = openLink;
      openLink = (url) async {
        opened.add(url);
        return true;
      };
      addTearDown(() => openLink = previous);
      await tapTool('header-help');
      expect(opened, ['/help']);
    });

    testWidgets('a refresh-on-return link reloads the list once back',
        (tester) async {
      final panel = FakePanel()..receiptRefreshOnReturn = true;
      final previous = openLink;
      openLink = (url) async => true;
      addTearDown(() => openLink = previous);
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);
      int lists() => panel.requests
          .where((r) =>
              r.method == 'GET' && r.url.path.endsWith('/resources/items'))
          .length;

      final before = lists();
      await tester.tap(find.byKey(const Key('row-action-receipt-1')));
      await tester.pumpAndSettle();
      expect(lists(), before);
      // the user goes to the browser and comes back
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await tester.pump();
      expect(lists(), before);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pumpAndSettle();
      expect(lists(), before + 1);
      // only once
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pumpAndSettle();
      expect(lists(), before + 1);
    });

    testWidgets('action with a form collects input before running',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-action-discount-1')));
      await tester.pumpAndSettle();
      expect(find.text('Reduce the price by a percentage.'), findsOneWidget);
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
      expect(find.text('Percent is required'), findsOneWidget);

      await tester.enterText(find.byKey(const Key('field-percent')), '10');
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
      expect(panel.items[0]['price'], closeTo(1350.45, 0.001));
      expect(find.text('LKR 1,350.45'), findsOneWidget);
    });
  });

  group('relations', () {
    testWidgets(
        'a record lists its related rows and can add, edit and delete them',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-edit-1')));
      await tester.pumpAndSettle();
      expect(find.text('Variants (1)'), findsOneWidget);
      expect(find.text('RING-S'), findsOneWidget);
      expect(find.text('CHAIN-L'), findsNothing); // belongs to another record

      // add
      await tester.ensureVisible(find.byKey(const Key('rel-variants-add')));
      await tester.tap(find.byKey(const Key('rel-variants-add')));
      await tester.pumpAndSettle();
      expect(find.text('New Variant'), findsOneWidget);
      await tester.enterText(find.byKey(const Key('field-sku')).last, 'RING-M');
      await tester.enterText(find.byKey(const Key('field-price')).last, '1750');
      await tester.tap(find.byKey(const Key('form-save')).last);
      await tester.pumpAndSettle();
      expect(panel.variants.last['sku'], 'RING-M');
      expect(panel.variants.last['item_id'], 1);
      expect(find.text('Variants (2)'), findsOneWidget);
      expect(find.text('Edit Item'), findsOneWidget); // parent form still open

      // edit
      await tester.ensureVisible(find.byKey(const Key('rel-variants-edit-10')));
      await tester.tap(find.byKey(const Key('rel-variants-edit-10')));
      await tester.pumpAndSettle();
      expect(find.text('Edit Variant'), findsOneWidget);
      await tester.enterText(
          find.byKey(const Key('field-sku')).last, 'RING-SMALL');
      await tester.tap(find.byKey(const Key('form-save')).last);
      await tester.pumpAndSettle();
      expect(panel.variants.first['sku'], 'RING-SMALL');

      // delete
      await tester
          .ensureVisible(find.byKey(const Key('rel-variants-delete-10')));
      await tester.tap(find.byKey(const Key('rel-variants-delete-10')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('confirm-delete')));
      await tester.pumpAndSettle();
      expect(panel.variants.any((v) => v['id'] == 10), isFalse);
      expect(find.text('Variants (1)'), findsOneWidget);
    });

    testWidgets('several relations show as tabs, one table at a time',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-edit-1')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('relation-tabs')), findsOneWidget);
      expect(find.text('Variants (1)'), findsOneWidget);
      expect(find.text('BC-1'), findsNothing);

      await tester.ensureVisible(find.byKey(const Key('rel-tab-barcodes')));
      await tester.tap(find.byKey(const Key('rel-tab-barcodes')));
      await tester.pumpAndSettle();
      expect(find.text('BC-1'), findsOneWidget);
      expect(find.text('Variants (1)'), findsNothing);

      await tester.tap(find.byKey(const Key('rel-tab-variants')));
      await tester.pumpAndSettle();
      expect(find.text('RING-S'), findsOneWidget);
    });

    testWidgets('a relation header action runs on the parent after confirming',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-edit-1')));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byKey(const Key('rel-tab-barcodes')));
      await tester.tap(find.byKey(const Key('rel-tab-barcodes')));
      await tester.pumpAndSettle();
      final button = find.byKey(const Key('rel-barcodes-header-generate'));
      expect(button, findsOneWidget);
      expect(find.text('Generate barcodes'), findsOneWidget);

      // cancelling the confirmation runs nothing
      await tester.tap(button);
      await tester.pumpAndSettle();
      expect(find.text('Adds a barcode to every variant.'), findsOneWidget);
      await tester.tap(find.text('Cancel').last);
      await tester.pumpAndSettle();
      expect(panel.generatedBarcodes, 0);

      await tester.tap(button);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('rel-barcodes-confirm-generate')));
      await tester.pumpAndSettle();
      expect(panel.generatedBarcodes, 1);
      expect(find.text('1 barcode generated'), findsOneWidget);
      expect(find.text('GEN-0'), findsOneWidget); // the tab reloaded
    });

    testWidgets('relation header actions are hidden when viewing',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);
      await tester.tap(find.byKey(const Key('row-view-1')));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byKey(const Key('rel-tab-barcodes')));
      await tester.tap(find.byKey(const Key('rel-tab-barcodes')));
      await tester.pumpAndSettle();
      expect(
          find.byKey(const Key('rel-barcodes-header-generate')), findsNothing);
    });

    testWidgets('a relation row link action opens its URL, also when viewing',
        (tester) async {
      final panel = FakePanel();
      final opened = <String>[];
      final previous = openLink;
      openLink = (url) async {
        opened.add(url);
        return true;
      };
      addTearDown(() => openLink = previous);
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-view-1')));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byKey(const Key('rel-tab-barcodes')));
      await tester.tap(find.byKey(const Key('rel-tab-barcodes')));
      await tester.pumpAndSettle();
      final print = find.byKey(const Key('rel-barcodes-action-print-1'));
      expect(print, findsOneWidget);
      expect(find.byTooltip('Print labels'), findsOneWidget);
      await tester.tap(print);
      await tester.pumpAndSettle();
      expect(opened, ['https://shop.test/print/labels/1']);
    });

    testWidgets('relations are read only in view mode and absent on create',
        (tester) async {
      final panel = FakePanel();
      await pumpApp(tester, panel);
      await signIn(tester);
      await openItems(tester);

      await tester.tap(find.byKey(const Key('row-view-1')));
      await tester.pumpAndSettle();
      expect(find.text('Variants (1)'), findsOneWidget);
      expect(find.byKey(const Key('rel-variants-add')), findsNothing);
      expect(find.byKey(const Key('rel-variants-edit-10')), findsNothing);
      await tester.tap(find.byKey(const Key('form-close')));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const Key('list-create')));
      await tester.pumpAndSettle();
      expect(find.textContaining('Variants'), findsNothing);
    });
  });

  group('deep links', () {
    testWidgets('a link to a record opens its form after sign-in',
        (tester) async {
      final panel = FakePanel();
      final admin = AdminController(api: panel.api())
        ..initialLocation = '/resources/items/2';
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(GoFilamentAdmin(controller: admin));
      await tester.pumpAndSettle();
      await signIn(tester);

      expect(find.text('Edit Item'), findsOneWidget);
      expect(
          tester
              .widget<TextFormField>(find.byKey(const Key('field-name')))
              .controller!
              .text,
          'Chains');
      expect(admin.initialLocation, isEmpty);
    });

    testWidgets('a link to "new" opens the create form', (tester) async {
      final panel = FakePanel();
      final admin = AdminController(api: panel.api())
        ..initialLocation = '/resources/items/new';
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(GoFilamentAdmin(controller: admin));
      await tester.pumpAndSettle();
      await signIn(tester);

      expect(find.byKey(const Key('form-save')), findsOneWidget);
      expect(find.text('Create'), findsOneWidget);
    });
  });

  group('deep links to pages', () {
    testWidgets('a link to a full-screen page opens it after sign-in',
        (tester) async {
      final panel = FakePanel();
      final admin = AdminController(api: panel.api(), pages: [
        AdminPage(
            id: 'pos',
            label: 'Till',
            fullscreen: true,
            builder: (_, __) => const Scaffold(body: Text('TILL'))),
      ])
        ..initialLocation = '/pages/pos';
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(GoFilamentAdmin(controller: admin));
      await tester.pumpAndSettle();
      await signIn(tester);
      expect(find.text('TILL'), findsOneWidget);
    });
  });

  group('session', () {
    testWidgets('an expired session sends the user back to sign in',
        (tester) async {
      final panel = FakePanel();
      final api = panel.api();
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(GoFilamentAdmin(api: api));
      await tester.pumpAndSettle();
      await signIn(tester);

      api.token = 'revoked';
      await openItems(tester);
      expect(find.byKey(const Key('login-submit')), findsOneWidget);
    });
  });

  group('export', () {
    final export = TableExport(headers: [
      'Code',
      'Name',
      'Price'
    ], rows: [
      ['RING', 'Rings, "gold"', '1500.50'],
      ['X', '=HYPERLINK("http://evil")', '-5'],
    ]);

    test('CSV quotes fields and neutralises formulas', () {
      final csv = utf8.decode(export.toCsv().sublist(3));
      expect(export.toCsv().sublist(0, 3), [0xEF, 0xBB, 0xBF]);
      final lines = const LineSplitter().convert(csv);
      expect(lines[0], 'Code,Name,Price');
      expect(lines[1], 'RING,"Rings, ""gold""",1500.50');
      expect(lines[2].startsWith("X,\"'=HYPERLINK"), isTrue);
      expect(lines[2].endsWith("'-5"), isTrue);
    });

    test('XLSX is a valid workbook with numbers stored as numbers', () {
      final archive =
          ZipDecoder().decodeBytes(export.toXlsx(sheetName: 'Items'));
      final names = archive.files.map((f) => f.name).toSet();
      expect(
          names,
          containsAll([
            '[Content_Types].xml',
            'xl/workbook.xml',
            'xl/worksheets/sheet1.xml',
            'xl/styles.xml'
          ]));
      final sheet = utf8.decode(
          archive.findFile('xl/worksheets/sheet1.xml')!.content as List<int>);
      expect(sheet, contains('<c r="C2"><v>1500.50</v></c>'));
      expect(sheet, contains('Rings, &quot;gold&quot;'));
      expect(
          utf8.decode(
              archive.findFile('xl/workbook.xml')!.content as List<int>),
          contains('name="Items"'));
    });
  });

  group('helpers', () {
    test('palette parses colours and falls back to the nearest shade', () {
      final palette = AdminPalette.fromJson(FakePanel.colors);
      expect(palette.color('primary', 600), const Color(0xFF4F46E5));
      expect(palette.color('primary', 700), const Color(0xFF4F46E5)); // nearest
      expect(palette.color('unknown'), isA<Color>());
      expect(parseColor('#fff'), const Color(0xFFFFFFFF));
    });

    test('formatting', () {
      expect(formatNumber(1234567.5), '1,234,567.50');
      expect(formatNumber(-950), '-950.00');
      expect(formatMoney('250', 'Rs.'), 'Rs. 250.00');
      expect(humanize('created_at'), 'Created At');
      expect(formatDateOnly('2026-11-09T00:00:00+03:00'), '2026-11-09');
      expect(
          valueAt({
            'edges': {
              'category': {'name': 'Rings'}
            }
          }, 'edges.category.name'),
          'Rings');
      expect(valueAt({'a': 1}, 'edges.category.name'), isNull);
      expect(displayValue(7.0), '7');
      expect(displayValue(true), 'Yes');
    });
  });
}
