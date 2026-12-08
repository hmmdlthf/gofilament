import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/src/form_editors.dart';

const node = {
  'kind': 'repeater',
  'type': 'builder',
  'name': 'sections',
  'label': 'Sections',
  'add_label': 'Add section',
  'blocks': [
    {
      'kind': 'block',
      'name': 'hero',
      'label': 'Hero',
      'icon': 'photo',
      'max_items': 1,
      'children': [
        {'kind': 'field', 'type': 'text', 'name': 'heading', 'label': 'Heading', 'required': true},
      ],
    },
    {
      'kind': 'block',
      'name': 'faq',
      'label': 'FAQ',
      'children': [
        {
          'kind': 'repeater',
          'name': 'items',
          'label': 'Questions',
          'children': [
            {'kind': 'field', 'type': 'text', 'name': 'q', 'label': 'Question'},
          ],
        },
      ],
    },
  ],
};

Future<List<Map<String, dynamic>>> pump(WidgetTester tester,
    List<Map<String, dynamic>> items, Map<String, String> errors) async {
  var out = items;
  tester.view.physicalSize = const Size(375, 900);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: SingleChildScrollView(
        child: RepeaterEditor(
          node: node,
          items: items,
          enabled: true,
          errors: errors,
          onChanged: (v) => out = v,
        ),
      ),
    ),
  ));
  return out;
}

void main() {
  testWidgets('builder adds blocks, honours per-block max, edits nested lists',
      (tester) async {
    var out = <Map<String, dynamic>>[];
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: SingleChildScrollView(
          child: RepeaterEditor(
            node: node,
            items: const [],
            enabled: true,
            onChanged: (v) => out = v,
          ),
        ),
      ),
    ));
    expect(find.text('Add section'), findsOneWidget);

    await tester.tap(find.byKey(const Key('sections-add')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('sections-add-hero')));
    await tester.pumpAndSettle();
    expect(out.single['type'], 'hero');
    expect(find.text('Hero'), findsOneWidget);

    await tester.enterText(find.byKey(const Key('sections.0.heading')), 'Welcome');
    expect(out.single['heading'], 'Welcome');

    // only one hero allowed: the menu no longer offers it
    await tester.tap(find.byKey(const Key('sections-add')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('sections-add-hero')), findsNothing);
    await tester.tap(find.byKey(const Key('sections-add-faq')));
    await tester.pumpAndSettle();
    expect(out.map((e) => e['type']), ['hero', 'faq']);

    // nested list inside the FAQ block
    await tester.tap(find.byKey(const Key('items-add')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('items.0.q')), 'Delivery?');
    expect(out[1]['items'], [
      {'q': 'Delivery?'}
    ]);

    // move the FAQ up, then remove the hero
    await tester.tap(find.byTooltip('Move up').at(1));
    await tester.pumpAndSettle();
    expect(out.map((e) => e['type']), ['faq', 'hero']);
    await tester.tap(find.byKey(const Key('sections-remove-1')));
    await tester.pumpAndSettle();
    expect(out.map((e) => e['type']), ['faq']);
  });

  testWidgets('builder shows server errors and keeps unknown blocks',
      (tester) async {
    await pump(tester, [
      {'type': 'hero'},
      {'type': 'retired', 'x': 1},
    ], {
      '0.heading': 'Heading is required.'
    });
    expect(find.text('Heading is required.'), findsOneWidget);
    expect(find.text('Unknown block (retired)'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
