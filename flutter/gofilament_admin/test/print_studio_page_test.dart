import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

Map<String, dynamic> _doc({bool saved = false, Object? design}) => {
  'key': 'receipt',
  'label': 'Receipt',
  'about': 'What the till prints.',
  'sizes': ['Normal', 'Large'],
  'areas': [
    {'key': 'top', 'label': 'Top', 'own': true},
    {'key': 'totals', 'label': 'Totals', 'plain': true},
  ],
  'fields': [
    {'key': 'shop', 'label': 'Shop name', 'area': 'top'},
    {
      'key': 'tax',
      'label': 'Tax number',
      'area': 'top',
      'caption': 'Tax No.',
      'style': {'align': 'center'},
    },
    {
      'key': 'total',
      'label': 'Total',
      'area': 'totals',
      'caption': 'TOTAL',
      'locked': true,
    },
  ],
  'options': [
    {
      'key': 'prices',
      'label': 'Item prices',
      'type': 'switch',
      'default': 'true',
    },
    {
      'key': 'paper',
      'label': 'Paper',
      'type': 'pick',
      'choices': [
        {'value': 'a4', 'label': 'A4'},
        {'value': 'own', 'label': 'Another size'},
      ],
      'default': 'a4',
    },
    {
      'key': 'paper_width',
      'label': 'Paper width in mm',
      'type': 'number',
      'min': 70,
      'max': 450,
      'default': '148',
      'when': {'option': 'paper', 'value': 'own'},
    },
  ],
  'presets': [
    {
      'key': 'plain',
      'label': 'Plain',
      'about': 'Only the name.',
      'design': {
        'areas': {
          'top': [
            {'id': 'shop'},
          ],
          'totals': [
            {'id': 'total'},
          ],
        },
        'options': {'prices': 'false'},
      },
    },
  ],
  'views': [
    {'value': 'sale', 'label': 'A sale'},
    {'value': 'refund', 'label': 'A return'},
  ],
  'design':
      design ??
      {
        'areas': {
          'top': [
            {'id': 'shop'},
            {'id': 'tax', 'hidden': true},
          ],
          'totals': [
            {'id': 'total'},
          ],
        },
        'options': {'prices': 'true'},
      },
  'saved': saved,
};

void main() {
  late List<Map<String, dynamic>> previews, saves;
  late FakePanel panel;

  Future<void> open(WidgetTester tester, {bool canSave = true}) async {
    previews = [];
    saves = [];
    panel = FakePanel();
    panel.clientPages = ['studio'];
    const base = '/print-studio/studio';
    panel.extraRoutes = {
      'GET $base': (_) => {
        'intro': 'Choose what is printed.',
        'can_save': canSave,
        'max_text': 500,
        'max_caption': 80,
        'details': {
          'label': 'Your business',
          'fields': [
            {'key': 'tax_no', 'label': 'Tax number', 'max': 40},
          ],
          'values': {'tax_no': '123'},
          'can_save': canSave,
        },
        'documents': [_doc()],
      },
      'POST $base/documents/receipt/preview': (req) {
        previews.add(jsonDecode(req.body) as Map<String, dynamic>);
        return {
          'html': '<p>hi</p>',
          'width': 300,
          'notes': ['A made-up sale.'],
        };
      },
      'PUT $base/documents/receipt': (req) {
        final body = jsonDecode(req.body) as Map<String, dynamic>;
        saves.add(body);
        return {'document': _doc(saved: true, design: body['design'])};
      },
      'DELETE $base/documents/receipt': (_) => {'document': _doc()},
      'PUT $base/details': (req) => {
        'details': {
          'label': 'Your business',
          'fields': [
            {'key': 'tax_no', 'label': 'Tax number', 'max': 40},
          ],
          'values': (jsonDecode(req.body) as Map)['values'],
          'can_save': true,
        },
      },
    };
    tester.view.physicalSize = const Size(1400, 2000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      GoFilamentAdmin(
        api: panel.api(),
        pages: [
          AdminPage(
            id: 'studio',
            label: 'Print studio',
            serverControlled: true,
            builder: (_, admin) => PrintStudioPage(admin: admin, id: 'studio'),
          ),
        ],
      ),
    );
    await tester.pumpAndSettle();
    await signIn(tester);
    await tester.tap(find.text('Print studio').first);
    await tester.pumpAndSettle();
  }

  Finder key(String k) => find.byKey(Key(k));

  Future<void> tap(WidgetTester tester, String k) async {
    await tester.ensureVisible(key(k));
    await tester.pumpAndSettle();
    await tester.tap(key(k));
    await tester.pumpAndSettle(const Duration(milliseconds: 400));
  }

  List<Map> top(Map<String, dynamic> body) =>
      List<Map>.from(body['design']['areas']['top'] as List);

  testWidgets('shows a hidden part, rewords it, and saves', (tester) async {
    await open(tester);
    expect(find.text('This is the standard design.'), findsOneWidget);
    expect(find.text('A made-up sale.'), findsOneWidget);
    expect(previews, hasLength(1));

    await tap(tester, 'studio-show-tax');
    expect(find.text('You have changes that are not saved.'), findsOneWidget);
    expect(top(previews.last)[1]['hidden'], isNull);

    await tap(tester, 'studio-edit-tax');
    final words = find.widgetWithText(TextFormField, 'Tax No.');
    await tester.ensureVisible(words);
    await tester.enterText(words, 'TIN');
    await tap(tester, 'studio-bold-tax');
    await tap(tester, 'studio-save');
    expect(top(saves.single)[1], {'id': 'tax', 'caption': 'TIN', 'bold': true});
    expect(
      find.text('Saved. New prints look like this from now on.'),
      findsOneWidget,
    );

    await tap(tester, 'studio-reset');
    await tap(tester, 'studio-sure');
    expect(find.text('This is the standard design.'), findsOneWidget);
  });

  testWidgets('adds and removes own text; what must print stays', (
    tester,
  ) async {
    await open(tester);
    await tap(tester, 'studio-add-top-text');
    await tester.enterText(
      find.widgetWithText(TextFormField, 'Text'),
      'Open daily',
    );
    await tester.pumpAndSettle(const Duration(milliseconds: 400));
    final own = top(previews.last).last;
    expect(own['kind'], 'text');
    expect(own['text'], 'Open daily');
    await tap(tester, 'studio-remove-${own['id']}');
    expect(top(previews.last), hasLength(2));

    expect(key('studio-show-total'), findsNothing);
    expect(key('studio-add-totals-text'), findsNothing);
  });

  testWidgets('presets, views and business details', (tester) async {
    await open(tester);
    await tap(tester, 'studio-view-refund');
    expect(previews.last['view'], 'refund');

    await tester.tap(find.widgetWithText(OutlinedButton, 'Use it'));
    await tester.pumpAndSettle(const Duration(milliseconds: 400));
    expect(top(previews.last), hasLength(1));
    expect(previews.last['design']['options']['prices'], 'false');

    await tester.ensureVisible(key('studio-detail-tax_no'));
    await tester.enterText(key('studio-detail-tax_no'), '999');
    await tap(tester, 'studio-details-save');
    expect(find.text('Saved.'), findsOneWidget);
    expect(find.text('999'), findsOneWidget);
  });

  testWidgets('people who may only look cannot change it', (tester) async {
    await open(tester, canSave: false);
    expect(key('studio-save'), findsNothing);
    expect(key('studio-details-save'), findsNothing);
  });

  testWidgets('on a phone the preview has its own side', (tester) async {
    await open(tester);
    tester.view.physicalSize = const Size(390, 800);
    await tester.pumpAndSettle();
    expect(key('studio-side'), findsOneWidget);
    await tester.tap(find.text('Preview'));
    await tester.pumpAndSettle();
    expect(find.text('A made-up sale.'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a paper size of one\'s own asks for its width', (tester) async {
    await open(tester);
    final width = find.widgetWithText(TextFormField, 'Paper width in mm');
    expect(width, findsNothing);
    await tester.tap(find.text('A4'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Another size').last);
    await tester.pumpAndSettle();
    expect(width, findsOneWidget);

    await tester.enterText(width, '140');
    await tester.pumpAndSettle(const Duration(seconds: 1));
    expect(previews.last['design']['options']['paper_width'], '140');
    // too small: said, and not sent
    await tester.enterText(width, '20');
    await tester.pumpAndSettle();
    expect(find.text('From 70 to 450'), findsOneWidget);
    expect(previews.last['design']['options']['paper_width'], '140');
  });
}
