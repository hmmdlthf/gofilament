import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn, openItems;
import 'fake_panel.dart';

const _rules = {
  'options': [
    {
      'name': 'Size',
      'values': [
        {
          'value': 'Small',
          'words': ['S'],
        },
        {
          'value': 'Medium',
          'words': ['M'],
        },
      ],
      'at_end': true,
    },
  ],
  'labels': [
    {
      'words': ['tee'],
      'set': {'category': 'Tees'},
    },
  ],
};

Map<String, dynamic> _group(String name) => {
  'name': name,
  'options': ['Size'],
  'members': [
    for (final s in ['Small', 'Medium'])
      {
        'id': '$name $s',
        'name': '$name $s',
        'options': {'Size': s},
      },
  ],
};

Map<String, dynamic> _preview(String mark) => {
  'mark': mark,
  'counts': {
    'items': 6,
    'groups': 2,
    'grouped': 4,
    'labelled': 2,
    'noted': 1,
    'unknown': 1,
  },
  'groups': [_group('Tee'), _group('Polo')],
  'labels': [
    {
      'field': 'category',
      'value': 'Tees',
      'new': true,
      'count': 2,
      'items': ['Tee S', 'Tee M'],
    },
  ],
  'notes': [
    ['Cap S', 'It is the only one of its kind.'],
  ],
  'unknown': ['Mug'],
};

Map<String, dynamic> _state([Map<String, dynamic> more = const {}]) => {
  'intro': 'Puts sizes together.',
  'item': 'product',
  'items': 'products',
  'fields': [
    {'name': 'category', 'within': '', 'label': 'Category'},
  ],
  'max_options': 3,
  'can_run': true,
  'running': false,
  'rules': <String, dynamic>{},
  'summary': '',
  'replace': false,
  'runs': <Object>[],
  'ai': {
    'available': true,
    'notice': {'text': '200 credits left.'},
  },
  ...more,
};

Future<void> _open(WidgetTester tester, FakePanel panel) async {
  tester.view.physicalSize = const Size(1400, 3000);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  panel.clientPages = ['sort'];
  await tester.pumpWidget(
    GoFilamentAdmin(
      api: panel.api(),
      pages: [
        AdminPage(
          id: 'sort',
          label: 'Sort',
          serverControlled: true,
          builder: (_, admin) => SorterPage(admin: admin, id: 'sort'),
        ),
      ],
    ),
  );
  await tester.pumpAndSettle();
  await signIn(tester);
}

Future<void> _tap(WidgetTester tester, String key) async {
  await tester.ensureVisible(find.byKey(Key(key)));
  await tester.tap(find.byKey(Key(key)));
  await tester.pumpAndSettle();
}

void main() {
  tearDown(
    () => adminPickFiles =
        ({bool multiple = false, List<String> extensions = const []}) async =>
            const [],
  );

  testWidgets(
    'the AI writes rules, the user unticks a group, runs and undoes',
    (tester) async {
      var asked = 0;
      final runs = <Map<String, dynamic>>[];
      final bodies = <Map<String, dynamic>>[];
      final panel = FakePanel();
      panel.extraRoutes.addAll({
        'GET /sorters/sort': (_) => asked < 2
            ? _state()
            : _state({
                'ai': {
                  'available': true,
                  'notice': {'text': '120 credits left.'},
                },
              }),
        'POST /sorters/sort/propose': (r) {
          bodies.add(json.decode(r.body) as Map<String, dynamic>);
          return {'running': true};
        },
        'GET /sorters/sort/propose': (_) => asked++ == 0
            ? {'running': true}
            : {
                'running': false,
                'rules': _rules,
                'summary': 'Sizes at the end.',
                'replace': false,
                'preview': _preview('one'),
              },
        'POST /sorters/sort/run': (r) {
          bodies.add(json.decode(r.body) as Map<String, dynamic>);
          runs.add({
            'id': '7',
            'at': '2026-12-23T10:00:00Z',
            'by': 'Sam',
            'groups': 1,
            'grouped': 2,
            'labelled': 2,
            'can_undo': true,
          });
          return _state({'rules': _rules, 'runs': runs});
        },
        'POST /sorters/sort/undo': (r) {
          bodies.add(json.decode(r.body) as Map<String, dynamic>);
          return _state({
            'rules': _rules,
            'runs': <Object>[],
            'note': 'All back.',
          });
        },
      });
      await _open(tester, panel);
      await tester.tap(find.text('Sort').first);
      await tester.pumpAndSettle();
      expect(find.text('200 credits left.'), findsOneWidget);

      await tester.enterText(
        find.byKey(const Key('sorter-hint')),
        'Sizes last',
      );
      await tester.tap(find.byKey(const Key('sorter-propose')));
      await tester.pump();
      await tester.pump();
      expect(find.byKey(const Key('sorter-running')), findsOneWidget);
      await tester.pump(const Duration(seconds: 3));
      await tester.pump(const Duration(seconds: 3));
      await tester.pumpAndSettle();
      expect(bodies.single['hint'], 'Sizes last');
      expect(find.text('Sizes at the end.'), findsOneWidget);
      expect(find.text('120 credits left.'), findsOneWidget);
      expect(
        find.textContaining('4 of 6 products go into 2 groups'),
        findsOneWidget,
      );
      expect(find.text('Size: Small, Medium'), findsNWidgets(2));
      expect(find.text('Category: Tees'), findsOneWidget);
      expect(find.text('New'), findsOneWidget);

      await _tap(tester, 'sorter-group-1');
      expect(
        find.textContaining('2 of 6 products go into 1 groups'),
        findsOneWidget,
      );
      await _tap(tester, 'sorter-run');
      await _tap(tester, 'sorter-sure');
      expect(bodies.last['mark'], 'one');
      expect(bodies.last['skip'], [1]);
      final o = (bodies.last['rules'] as Map)['options'] as List;
      expect((o.single as Map)['at_end'], true);
      expect(find.byKey(const Key('sorter-done')), findsOneWidget);
      expect(find.byKey(const Key('sorter-result')), findsNothing);

      await _tap(tester, 'sorter-undo-7');
      await _tap(tester, 'sorter-sure');
      expect(bodies.last, {'id': '7'});
      expect(find.text('All back.'), findsOneWidget);
    },
  );

  testWidgets('rules by hand: problems are listed, a changed list is shown', (
    tester,
  ) async {
    final bodies = <Map<String, dynamic>>[];
    final panel = FakePanel();
    var bad = true;
    panel.extraRoutes.addAll({
      'GET /sorters/sort': (_) => _state({'ai': null}),
      'POST /sorters/sort/preview': (r) {
        bodies.add(json.decode(r.body) as Map<String, dynamic>);
        panel.extraStatus['POST /sorters/sort/preview'] = bad ? 422 : 200;
        return bad
            ? {
                'error': "The rules can't be used yet.",
                'problems': ['The option Size has no values.'],
              }
            : {'preview': _preview('one')};
      },
      'POST /sorters/sort/run': (_) => {
        'error': 'The list has changed since you looked.',
        'preview': {
          ..._preview('two'),
          'groups': [_group('Vest')],
        },
      },
    });
    panel.extraStatus['POST /sorters/sort/run'] = 409;
    await _open(tester, panel);
    await tester.tap(find.text('Sort').first);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('sorter-ai')), findsNothing);

    await tester.tap(find.text('Rules'));
    await tester.pumpAndSettle();
    await _tap(tester, 'sorter-add-option');
    await tester.enterText(find.byKey(const Key('sorter-option-0')), 'Size');
    await _tap(tester, 'sorter-preview');
    expect(find.text('The option Size has no values.'), findsOneWidget);

    bad = false;
    await tester.enterText(find.byKey(const Key('sorter-value-0-0')), 'Small');
    await tester.enterText(find.byKey(const Key('sorter-words-0-0')), 'S, Sm');
    await _tap(tester, 'sorter-add-label');
    await _tap(tester, 'sorter-preview');
    final r = bodies.last['rules'] as Map;
    expect(((r['options'] as List).single as Map)['values'], [
      {
        'value': 'Small',
        'words': ['S', 'Sm'],
      },
    ]);
    expect(r['labels'], isEmpty); // the empty row isn't sent

    await _tap(tester, 'sorter-run');
    await _tap(tester, 'sorter-sure');
    expect(find.text('The list has changed since you looked.'), findsOneWidget);
    expect(find.byKey(const Key('sorter-group-0')), findsOneWidget);
    expect(find.text('Vest'), findsOneWidget);

    // changing a rule takes the old preview away
    await tester.enterText(find.byKey(const Key('sorter-value-0-0')), 'Smal');
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('sorter-result')), findsNothing);
  });

  testWidgets('a locked screen only shows why', (tester) async {
    final panel = FakePanel();
    panel.extraRoutes['GET /sorters/sort'] = (_) => {
      'intro': 'Puts sizes together.',
      'can_run': true,
      'locked': {
        'text': 'This is a one-time add-on.',
        'action': 'Add it',
        'open': 'resources/items',
      },
    };
    await _open(tester, panel);
    await tester.tap(find.text('Sort').first);
    await tester.pumpAndSettle();
    expect(find.text('This is a one-time add-on.'), findsOneWidget);
    expect(find.byKey(const Key('sorter-preview')), findsNothing);
    await _tap(tester, 'sorter-notice-action');
    expect(panel.requests.last.url.path, endsWith('/resources/items'));
  });

  testWidgets('a finished import offers the page', (tester) async {
    final panel = FakePanel()
      ..canImport = true
      ..afterImport = {'label': 'Sort them', 'page': 'sort'};
    panel.extraRoutes['GET /sorters/sort'] = (_) => _state();
    adminPickFiles =
        ({bool multiple = false, List<String> extensions = const []}) async => [
          (
            name: 'a.csv',
            bytes: Uint8List.fromList(
              utf8.encode('Name,Mail\nBea,bea@x.io\nCal,nope\n'),
            ),
          ),
        ];
    await _open(tester, panel);
    await openItems(tester);
    await _tap(tester, 'list-import');
    await _tap(tester, 'import-map-Mail');
    await tester.tap(find.text('Email *').last);
    await tester.pumpAndSettle();
    await _tap(tester, 'import-recheck');
    await _tap(tester, 'import-run');
    await _tap(tester, 'import-after');
    expect(find.text('Puts sizes together.'), findsOneWidget);
  });
}
