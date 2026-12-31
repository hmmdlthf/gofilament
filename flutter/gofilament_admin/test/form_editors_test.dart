import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn, openItems;
import 'fake_panel.dart';

Future<FakePanel> openCreate(WidgetTester tester) async {
  final panel = FakePanel()
    ..extraFormFields = [
      {
        'kind': 'tabs',
        'children': [
          {
            'kind': 'tab',
            'label': 'Shipping',
            'children': [
              {
                'kind': 'field',
                'type': 'text',
                'name': 'ship_to',
                'label': 'Ship to',
                'required': true
              },
            ],
          },
          {
            'kind': 'tab',
            'label': 'Notes',
            'children': [
              {
                'kind': 'field',
                'type': 'text',
                'name': 'note',
                'label': 'Note'
              },
            ],
          },
        ],
      },
      {
        'kind': 'repeater',
        'name': 'lines',
        'label': 'Lines',
        'min_items': 1,
        'children': [
          {
            'kind': 'field',
            'type': 'text',
            'name': 'sku',
            'label': 'SKU',
            'required': true
          },
          {'kind': 'field', 'type': 'number', 'name': 'qty', 'label': 'Qty'},
          {'kind': 'field', 'type': 'hidden', 'name': 'key', 'label': 'Key', 'default': 'k'},
        ],
      },
      {
        'kind': 'field',
        'type': 'key_value',
        'name': 'attrs',
        'label': 'Attributes'
      },
    ];
  tester.view.physicalSize = const Size(1400, 2400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
  await tester.pumpAndSettle();
  await signIn(tester);
  await openItems(tester);
  await tester.tap(find.byKey(const Key('list-create')));
  await tester.pumpAndSettle();
  return panel;
}

Future<void> tapVisible(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
  await tester.tap(f);
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('selects in repeater rows are searched on the server',
      (tester) async {
    final panel = FakePanel()
      ..extraFormFields = [
        {
          'kind': 'repeater',
          'name': 'lines',
          'label': 'Lines',
          'columns': 2,
          'children': [
            {
              'kind': 'field',
              'type': 'select',
              'name': 'supplier_id',
              'label': 'Supplier',
              'remote': true,
              'required': true
            },
            {'kind': 'field', 'type': 'number', 'name': 'qty', 'label': 'Qty'},
          ],
        },
      ];
    panel.items.first['lines'] = [
      {'supplier_id': 40, 'qty': 2}
    ];
    panel.extraOptionLabels = {'supplier_id:40': 'Agasthi Traders'};
    tester.view.physicalSize = const Size(1400, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
    await tester.pumpAndSettle();
    await signIn(tester);
    await openItems(tester);
    await tester.tap(find.byIcon(Icons.edit_outlined).first);
    await tester.pumpAndSettle();

    // the saved value shows its label, beside the quantity
    final rows = find.byKey(const Key('field-lines'));
    Finder inRows(Finder f) => find.descendant(of: rows, matching: f);
    final saved = inRows(find.text('Agasthi Traders'));
    expect(saved, findsOneWidget);
    final qty = find.byKey(const Key('lines.0.qty'));
    expect((tester.getCenter(saved).dy - tester.getCenter(qty).dy).abs() < 20,
        isTrue);

    await tapVisible(tester, saved);
    await tester.enterText(find.byKey(const Key('picker-search')), 'bright');
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('option-41')));
    await tester.pumpAndSettle();
    expect(inRows(find.text('Bright Metals')), findsOneWidget);
    await tapVisible(tester, find.byKey(const Key('form-save')));
    expect(panel.items.first['lines'], [
      {'supplier_id': '41', 'qty': 2}
    ]);
  });

  testWidgets('server field errors are shown on the fields and repeater rows',
      (tester) async {
    final panel = await openCreate(tester);
    await tester.enterText(find.byKey(const Key('field-code')), 'BOX');
    await tester.enterText(find.byKey(const Key('field-name')), 'Box');
    await tester.enterText(find.byKey(const Key('field-ship_to')), 'Kandy');
    expect(find.text('Lines *'), findsOneWidget); // min_items marks it
    await tapVisible(tester, find.byKey(const Key('step-1')));
    await tapVisible(tester, find.byKey(const Key('lines-add')));
    final sku = find.descendant(
        of: find.byKey(const Key('lines.0.sku')),
        matching: find.byType(EditableText));
    await tester.enterText(sku, 'NOPE');

    panel.rejectNextSaveWith = {
      'code': 'The code is already used.',
      'lines.0.sku': 'Unknown SKU.',
    };
    await tapVisible(tester, find.byKey(const Key('form-save')));
    expect(panel.items.length, 3);
    expect(find.text('Please correct the 2 fields marked in red.'),
        findsOneWidget);
    expect(find.text('• Code: The code is already used.'), findsOneWidget);
    expect(find.text('• Lines, row 1: SKU: Unknown SKU.'), findsOneWidget);
    // on the fields themselves
    expect(
        find.descendant(
            of: find.byKey(const Key('field-code')),
            matching: find.text('The code is already used.')),
        findsOneWidget);
    expect(
        find.descendant(
            of: find.byKey(const Key('lines.0.sku')),
            matching: find.text('Unknown SKU.')),
        findsOneWidget);

    // editing a field clears its error
    await tester.enterText(find.byKey(const Key('field-code')), 'BOX-2');
    await tester.pump();
    expect(
        find.descendant(
            of: find.byKey(const Key('field-code')),
            matching: find.text('The code is already used.')),
        findsNothing);
    await tester.enterText(sku, 'A-1');
    await tester.pump();
    expect(
        find.descendant(
            of: find.byKey(const Key('lines.0.sku')),
            matching: find.text('Unknown SKU.')),
        findsNothing);

    await tapVisible(tester, find.byKey(const Key('form-save')));
    expect(panel.items.length, 4);
  });

  testWidgets('tabs, repeater and key-value fields are edited and saved',
      (tester) async {
    final panel = await openCreate(tester);
    await tester.enterText(find.byKey(const Key('field-code')), 'BOX');
    await tester.enterText(find.byKey(const Key('field-name')), 'Box');

    // fields of hidden tabs still validate
    await tapVisible(tester, find.byKey(const Key('step-1')));
    await tapVisible(tester, find.byKey(const Key('form-save')));
    expect(find.text('Lines needs at least 1 items'), findsOneWidget);
    expect(panel.items.length, 3);

    await tapVisible(tester, find.byKey(const Key('step-0')));
    await tester.enterText(find.byKey(const Key('field-ship_to')), 'Kandy');
    await tapVisible(tester, find.byKey(const Key('step-1')));
    await tester.enterText(find.byKey(const Key('field-note')), 'Fragile');

    await tapVisible(tester, find.byKey(const Key('lines-add')));
    await tapVisible(tester, find.byKey(const Key('lines-add')));
    expect(find.byKey(const Key('lines.0.key')), findsNothing); // hidden
    await tester.enterText(
        find.descendant(
            of: find.byKey(const Key('lines.0.sku')),
            matching: find.byType(EditableText)),
        'A-1');
    await tester.enterText(
        find.descendant(
            of: find.byKey(const Key('lines.0.qty')),
            matching: find.byType(EditableText)),
        '3');
    await tapVisible(tester, find.byKey(const Key('lines-remove-1')));

    await tapVisible(tester, find.byKey(const Key('attrs-add')));
    await tester.enterText(find.byKey(const Key('attrs-key-0')), 'colour');
    await tester.enterText(find.byKey(const Key('attrs-value-0')), 'red');

    await tapVisible(tester, find.byKey(const Key('form-save')));
    final saved = panel.items.last;
    expect(saved['ship_to'], 'Kandy');
    expect(saved['note'], 'Fragile');
    expect(saved['lines'], [
      {'sku': 'A-1', 'qty': 3, 'key': 'k'}
    ]);
    expect(saved['attrs'], {'colour': 'red'});
  });

  testWidgets('a repeater item with an empty required field is refused',
      (tester) async {
    final panel = await openCreate(tester);
    await tester.enterText(find.byKey(const Key('field-code')), 'BOX');
    await tester.enterText(find.byKey(const Key('field-name')), 'Box');
    await tester.enterText(find.byKey(const Key('field-ship_to')), 'Kandy');
    await tapVisible(tester, find.byKey(const Key('lines-add')));
    await tapVisible(tester, find.byKey(const Key('form-save')));
    expect(find.text('SKU is required'), findsOneWidget);
    expect(panel.items.length, 3);
  });
}
