import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/src/api.dart';
import 'package:gofilament_admin/src/picture_choices.dart';
import 'package:gofilament_admin/src/resource_form.dart';

import 'admin_test.dart' show pumpApp, signIn, openItems;
import 'fake_panel.dart';

Map<String, dynamic> _field(String type, String name) => {
      'kind': 'field',
      'type': type,
      'name': name,
      'label': name,
      'options': [
        {
          'value': 'wood',
          'label': 'On wood',
          'description': 'A dark table',
          'image': 'https://shop.test/wood.webp',
        },
        {'value': 'plain', 'label': 'Plain'},
      ],
    };

void main() {
  testWidgets('radio and checkbox list choices with pictures are cards',
      (tester) async {
    final panel = FakePanel()
      ..moreFields = [_field('radio', 'look'), _field('checkbox_list', 'looks')];
    await pumpApp(tester, panel);
    await signIn(tester);
    await openItems(tester);
    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('field-code')), 'POT');
    await tester.enterText(find.byKey(const Key('field-name')), 'Pot');

    expect(find.byType(PictureChoices), findsNWidgets(2));
    expect(find.text('A dark table'), findsNWidgets(2));
    for (final key in [
      'option-look-plain',
      'option-look-wood', // a radio keeps one
      'option-looks-wood',
      'option-looks-plain',
      'option-looks-wood', // a second tap unticks
    ]) {
      await tester.ensureVisible(find.byKey(Key(key)));
      await tester.tap(find.byKey(Key(key)));
      await tester.pumpAndSettle();
    }
    await tester.tap(find.byKey(const Key('form-save')));
    await tester.pumpAndSettle();
    final sent = panel.requests
        .where((r) => r.method == 'POST' && r.body.contains('"looks"'))
        .map((r) => jsonDecode(r.body))
        .last;
    expect(sent, containsPair('look', 'wood'));
    expect(sent, containsPair('looks', ['plain']));
  });

  testWidgets('a radio shows its question and every choice in full',
      (tester) async {
    const ask = 'The internet stops in the middle of the day. What happens?';
    final panel = FakePanel()
      ..moreFields = [
        {
          'kind': 'field',
          'type': 'radio',
          'name': 'q',
          'label': ask,
          'required': true,
          'options': [
            {'value': '0', 'label': 'Nobody can sell until it is back'},
            {'value': '1', 'label': 'It keeps selling', 'description': 'Later'},
          ],
        },
      ];
    await pumpApp(tester, panel);
    await signIn(tester);
    await openItems(tester);
    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('field-code')), 'POT');
    await tester.enterText(find.byKey(const Key('field-name')), 'Pot');
    expect(find.text('$ask *'), findsOneWidget);
    expect(find.text('Later'), findsOneWidget);

    Future<void> save() async {
      await tester.tap(find.byKey(const Key('form-save')));
      await tester.pumpAndSettle();
    }

    Iterable<String> sent() => panel.requests
        .where((r) => r.method == 'POST' && r.body.contains('"q"'))
        .map((r) => r.body);
    await save();
    expect(sent(), isEmpty); // nothing chosen yet
    for (final o in ['0', '1']) {
      await tester.ensureVisible(find.byKey(Key('option-q-$o')));
      await tester.tap(find.byKey(Key('option-q-$o')));
      await tester.pumpAndSettle();
    }
    await save();
    expect(jsonDecode(sent().last), containsPair('q', '1'));
  });

  for (final (size, columns) in [
    (const Size(360, 740), 2),
    (const Size(1200, 900), 4),
  ]) {
    testWidgets('texts to copy with pictures, $columns next to each other',
        (tester) async {
      tester.view
        ..physicalSize = size
        ..devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(
        MaterialApp(
          home: CopyTextsDialog(
            texts: CopyTexts.fromJson({
              'title': 'Photo prompt',
              'texts': [
                for (var i = 0; i < 4; i++)
                  {
                    'label': 'Look $i',
                    'description': 'What look $i is like',
                    'image': 'https://shop.test/$i.webp',
                    'text': 'prompt $i',
                  },
              ],
            }),
          ),
        ),
      );
      await tester.pumpAndSettle();
      final top = tester.getTopLeft(find.byKey(const Key('copy-text-0'))).dy;
      var inRow = 0;
      for (var i = 0; i < 4; i++) {
        if (tester.getTopLeft(find.byKey(Key('copy-text-$i'))).dy == top) {
          inRow++;
        }
      }
      expect(inRow, columns);
      expect(find.text('What look 2 is like'), findsOneWidget);
      await tester.ensureVisible(find.byKey(const Key('copy-text-2')));
      await tester.tap(find.byKey(const Key('copy-text-2')));
      await tester.pumpAndSettle();
      expect(find.text('prompt 2'), findsOneWidget);
    });
  }
}
