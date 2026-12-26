import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'admin_test.dart' show pumpApp, signIn, openItems;
import 'fake_panel.dart';

// Filters in the column headings (Table.ColumnFilters).

FakePanel _panel() => FakePanel()
  ..columnFilters = true
  ..itemsResourceExtras = {
    'advanced_search_enabled': true,
    'advanced_search_columns': ['name', 'status', 'price'],
  }
  ..extraFilters = [
    {
      'name': 'name',
      'label': 'Name',
      'type': 'text',
      'column': 'name',
      'derived': true
    },
    {
      'name': 'price',
      'label': 'Price',
      'type': 'number_range',
      'has_value': true,
      'column': 'price',
      'derived': true
    },
    {
      'name': 'code',
      'label': 'Code',
      'type': 'refined',
      'column': 'code',
      'multiple': true,
      'options': [
        {'value': 'A', 'label': 'Alpha'},
      ],
    },
  ]
  ..filterValues = {
    'status': [
      {'value': 'live', 'label': 'Live', 'count': 2},
      {'value': 'draft', 'label': 'Draft', 'count': 1},
    ],
    'code': [
      for (var i = 0; i < 12; i++)
        {'value': 'C$i', 'label': 'Code $i', 'count': 12 - i},
    ],
  };

Future<void> _open(WidgetTester tester, FakePanel panel,
    {Size size = const Size(1400, 900)}) async {
  await pumpApp(tester, panel, size: size);
  await signIn(tester);
  if (size.width < 600) {
    await tester.tap(find.byTooltip('Menu'));
    await tester.pumpAndSettle();
  }
  await openItems(tester);
}

Iterable<Map<String, String>> _listQueries(FakePanel panel) => panel.requests
    .where((r) => r.method == 'GET' && r.url.path.endsWith('/resources/items'))
    .map((r) => r.url.queryParameters)
    .where((q) => !q.containsKey('_filter_values'));

Future<void> _tap(WidgetTester tester, String key) async {
  await tester.tap(find.byKey(Key(key)));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('a heading lists the values with their counts', (tester) async {
    final panel = _panel();
    await _open(tester, panel);
    // the row of filters and the advanced search have moved into the headings
    expect(find.byKey(const Key('filter-status')), findsNothing);
    expect(find.byKey(const Key('list-advanced-search')), findsNothing);

    await _tap(tester, 'column-filter-status');
    expect(tester.widget<Text>(find.byKey(const Key('column-count-live'))).data,
        '2');
    await _tap(tester, 'column-value-live');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_status'], 'live');
    expect(find.text('Status: Live'), findsOneWidget);

    // another column is counted among the rows that are left
    await _tap(tester, 'column-filter-code');
    final asked = panel.requests
        .lastWhere((r) => r.url.queryParameters.containsKey('_filter_values'))
        .url
        .queryParameters;
    expect(asked['_filter_values'], 'code');
    expect(asked['filter_status'], 'live');
    // a long list can be searched
    await tester.enterText(
        find.byKey(const Key('column-values-search')), 'code 11');
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('column-value-C1')), findsNothing);
    await _tap(tester, 'column-value-C11');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_code'], 'C11');

    // off again, from the column and from the chip
    await _tap(tester, 'column-filter-status');
    await _tap(tester, 'column-filter-clear');
    expect(_listQueries(panel).last.containsKey('filter_status'), isFalse);
    await tester.tap(find.descendant(
        of: find.byKey(const Key('active-filter-code')),
        matching: find.byIcon(Icons.clear)));
    await tester.pumpAndSettle();
    expect(_listQueries(panel).last.containsKey('filter_code'), isFalse);
  });

  testWidgets('text, figures and sorting', (tester) async {
    final panel = _panel();
    await _open(tester, panel);
    await _tap(tester, 'column-filter-name');
    await tester.enterText(find.byKey(const Key('column-text-name')), 'lamp');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(_listQueries(panel).last['filter_name'], 'lamp');
    expect(find.text('Name: contains lamp'), findsOneWidget);
    await tester.tap(find.byKey(const Key('active-filter-name')));
    await tester.pumpAndSettle();
    await _tap(tester, 'column-filter-clear');

    await _tap(tester, 'column-filter-price');
    await tester.enterText(find.byKey(const Key('column-from')), '10');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_price'], '10,');
    expect(find.text('Price: ≥ 10'), findsOneWidget);
    await _tap(tester, 'column-filter-name');
    await _tap(tester, 'column-sort-desc');
    expect(_listQueries(panel).last['sort'], 'name');
    expect(_listQueries(panel).last['direction'], 'desc');
    expect(_listQueries(panel).last['filter_price'], '10,');
  });

  testWidgets('values that can not be counted can still be chosen',
      (tester) async {
    final panel = _panel()..filterValues = {};
    await _open(tester, panel);
    await _tap(tester, 'column-filter-code');
    await _tap(tester, 'column-value-A');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_code'], 'A');
  });

  testWidgets('rows with a value, in one choice', (tester) async {
    final panel = _panel();
    await _open(tester, panel);
    await _tap(tester, 'column-filter-price');
    await _tap(tester, 'column-is-filled');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_price'], ',,filled');
    expect(find.text('Price: Has a value'), findsOneWidget);

    // rows without one have no bounds
    await _tap(tester, 'column-filter-price');
    await tester.enterText(find.byKey(const Key('column-to')), '9');
    await _tap(tester, 'column-is-empty');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_price'], ',,empty');
    expect(find.text('Price: Empty or 0'), findsOneWidget);
    await _tap(tester, 'column-filter-price');
    await tester.enterText(find.byKey(const Key('column-to')), '9');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_price'], ',9');
  });

  for (final size in const [Size(1400, 900), Size(390, 844)]) {
    testWidgets('from and to are taken from the column, ${size.width} wide',
        (tester) async {
      final panel = _panel();
      await _open(tester, panel, size: size);
      if (size.width < 600) {
        await _tap(tester, 'list-column-filters');
        await _tap(tester, 'filter-column-price');
      } else {
        await _tap(tester, 'column-filter-price');
      }
      await _tap(tester, 'column-from-pick');
      expect(find.byKey(const Key('column-filter-apply')), findsNothing);
      expect(find.text('Click a value in Price (From)'), findsOneWidget);
      await _tap(tester, 'column-pick-2');
      expect(find.byKey(const Key('column-pick-bar')), findsNothing);
      await _tap(tester, 'column-to-pick');
      await _tap(tester, 'column-pick-1');
      await _tap(tester, 'column-filter-apply');
      expect(_listQueries(panel).last['filter_price'], '800,1500.5');

      // giving up leaves the window as it was
      if (size.width >= 600) {
        await _tap(tester, 'column-filter-price');
        await _tap(tester, 'column-from-pick');
        await _tap(tester, 'column-pick-cancel');
        expect(
            tester
                .widget<TextField>(find.byKey(const Key('column-from')))
                .controller!
                .text,
            '800');
      }
      expect(tester.takeException(), isNull);
    });
  }

  for (final size in const [Size(1400, 900), Size(390, 844)]) {
    testWidgets('a name that is picked is searched for, ${size.width} wide',
        (tester) async {
      final panel = _panel();
      await _open(tester, panel, size: size);
      Future<void> open() async {
        if (size.width < 600) {
          await _tap(tester, 'list-column-filters');
          await _tap(tester, 'filter-column-name');
        } else {
          await _tap(tester, 'column-filter-name');
        }
      }

      await open();
      await _tap(tester, 'column-text-name-pick');
      expect(
          find.text('Click a value in Name to search for it'), findsOneWidget);
      await _tap(tester, 'column-pick-cancel');
      expect(find.byKey(const Key('column-text-name')), findsOneWidget);
      await _tap(tester, 'column-text-name-pick');
      await _tap(tester, 'column-pick-2');
      // at once, with no Apply
      expect(find.byKey(const Key('column-filter-apply')), findsNothing);
      expect(find.byKey(const Key('column-pick-bar')), findsNothing);
      final asked = _listQueries(panel).last['filter_name'];
      expect(asked, isNotEmpty);
      expect(find.text('Name: contains $asked'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('phones open the columns from one button', (tester) async {
    final panel = _panel();
    await _open(tester, panel, size: const Size(390, 844));
    expect(find.byKey(const Key('column-filter-status')), findsNothing);
    await _tap(tester, 'list-column-filters');
    await _tap(tester, 'filter-column-status');
    await _tap(tester, 'column-value-draft');
    await _tap(tester, 'column-filter-apply');
    expect(_listQueries(panel).last['filter_status'], 'draft');
    expect(tester.takeException(), isNull);
    await _tap(tester, 'list-column-filters');
    expect(find.text('Draft'), findsWidgets);
  });

  testWidgets('an either-or search keeps its panel', (tester) async {
    final panel = _panel()
      ..savedViews = true
      ..extraRoutes.addAll({
        'GET /resources/items/views': (_) => {
              'views': [
                {
                  'id': 'v1',
                  'name': 'Either',
                  'mine': true,
                  'state': {
                    'advanced_search': json.encode({
                      'conjunction': 'OR',
                      'rules': [
                        {'field': 'name', 'operator': 'contains', 'value': 'a'},
                        {
                          'field': 'status',
                          'operator': 'equals',
                          'value': 'live'
                        },
                      ]
                    })
                  },
                }
              ]
            },
      });
    await _open(tester, panel);
    expect(find.byKey(const Key('column-filter-name')), findsOneWidget);
    await _tap(tester, 'list-views');
    await _tap(tester, 'view-v1');
    expect(find.byKey(const Key('column-filter-name')), findsNothing);
    expect(find.byKey(const Key('column-filter-status')), findsOneWidget);
    expect(find.byKey(const Key('list-advanced-search')), findsOneWidget);
  });
}
