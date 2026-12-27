import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/src/api.dart';
import 'package:gofilament_admin/src/resource_form.dart';

import 'admin_test.dart' show pumpApp, signIn, openItems;
import 'fake_panel.dart';

const _write = {'name': 'write', 'label': 'Write it', 'icon': 'sparkles'};
final _button = find.byKey(const Key('field-action-remarks-write'));

Future<void> _newItem(WidgetTester tester, FakePanel panel) async {
  await pumpApp(tester, panel);
  await signIn(tester);
  await openItems(tester);
  await tester.tap(find.byKey(const Key('list-create')));
  await tester.pumpAndSettle();
  await tester.enterText(find.byKey(const Key('field-name')), 'Bangles');
  await tester.enterText(find.byKey(const Key('field-remarks')), 'rough');
}

Future<void> _press(WidgetTester tester) async {
  await tester.ensureVisible(_button);
  await tester.tap(_button);
  await tester.pumpAndSettle();
}

String _textOf(WidgetTester tester, String field) => tester
    .widget<TextField>(find.descendant(
        of: find.byKey(Key('field-$field')), matching: find.byType(TextField)))
    .controller!
    .text;

void main() {
  testWidgets('a field button fills the form from unsaved values, with undo',
      (tester) async {
    final panel = FakePanel()
      ..remarksActions = [_write]
      ..fieldActionAnswer = {
        'set': {'remarks': 'Polished text', 'unknown': 'x'},
        'message': 'Written. Check it.',
      };
    await _newItem(tester, panel);
    await _press(tester);

    final req = panel.requests
        .lastWhere((r) => r.url.path.endsWith('/form/field-action'));
    expect(req.url.queryParameters, {'field': 'remarks', 'action': 'write'});
    expect(jsonDecode(req.body), containsPair('name', 'Bangles'));
    expect(jsonDecode(req.body), containsPair('remarks', 'rough'));
    expect(_textOf(tester, 'remarks'), 'Polished text');
    expect(find.text('Written. Check it.'), findsOneWidget);

    await tester.tap(find.text('Undo'));
    await tester.pumpAndSettle();
    expect(_textOf(tester, 'remarks'), 'rough');
    expect(_textOf(tester, 'name'), 'Bangles');
  });

  testWidgets('a field button offers texts to copy', (tester) async {
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        copied = '${(call.arguments as Map)['text']}';
      }
      return null;
    });
    final panel = FakePanel()
      ..remarksActions = [_write]
      ..fieldActionAnswer = {
        'copy': {
          'title': 'Photo prompt',
          'help': 'Paste it into an image AI.',
          'texts': [
            {'label': 'Table', 'description': 'On wood', 'text': 'prompt one'},
            {'label': 'Studio', 'text': 'prompt two'},
          ],
        },
      };
    await _newItem(tester, panel);
    await _press(tester);

    expect(find.text('Photo prompt'), findsOneWidget);
    expect(find.text('On wood'), findsOneWidget);
    await tester.tap(find.byKey(const Key('copy-text-1')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('copy-text-button')));
    await tester.pumpAndSettle();
    expect(copied, 'prompt two');
    expect(find.text('Copied'), findsOneWidget);
    await tester.tap(find.text('Close'));
    await tester.pumpAndSettle();
    expect(_textOf(tester, 'remarks'), 'rough'); // nothing was changed
  });

  testWidgets('a refused copy says so', (tester) async {
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async => call.method == 'Clipboard.setData'
          ? throw PlatformException(code: 'copy_fail')
          : null,
    );
    await tester.pumpWidget(
      const MaterialApp(
        home: CopyTextsDialog(
          texts: CopyTexts(
            title: 'Photo prompt',
            texts: [CopyText(label: 'Table', text: 'prompt one')],
          ),
        ),
      ),
    );
    await tester.tap(find.byKey(const Key('copy-text-button')));
    await tester.pumpAndSettle();
    expect(find.text('Copied'), findsNothing);
    expect(find.textContaining('Could not copy'), findsOneWidget);
  });

  testWidgets('an error is shown and the form is kept', (tester) async {
    final panel = FakePanel()
      ..remarksActions = [_write]
      ..fieldActionStatus = 402
      ..fieldActionAnswer = {'error': 'No credits left'};
    await _newItem(tester, panel);
    await _press(tester);
    expect(find.text('No credits left'), findsOneWidget);
    expect(_textOf(tester, 'remarks'), 'rough');
    expect(tester.widget<OutlinedButton>(_button).onPressed, isNotNull);
  });

  testWidgets('a locked button is grey, says why, and asks for access',
      (tester) async {
    final panel = FakePanel()
      ..remarksActions = [
        {
          ..._write,
          'lock': {
            'hint': 'Request access: this costs extra',
            'help': 'We switch it on for shops one by one.',
            'button': 'Request access',
          },
        }
      ]
      ..fieldActionAnswer = {
        'message': "We'll email you.",
        'lock': {'hint': 'You asked for this'},
      };
    await _newItem(tester, panel);
    Iterable asked() =>
        panel.requests.where((r) => r.url.path.endsWith('/form/field-action'));
    expect(find.byTooltip('Request access: this costs extra'), findsOneWidget);
    expect(find.byIcon(Icons.lock_outline), findsOneWidget);

    await _press(tester);
    expect(find.text('We switch it on for shops one by one.'), findsOneWidget);
    await tester.tap(find.text('Cancel').last);
    await tester.pumpAndSettle();
    expect(asked(), isEmpty);

    await _press(tester);
    await tester.tap(find.byKey(const Key('field-action-unlock')));
    await tester.pumpAndSettle();
    expect(asked().single.url.queryParameters['unlock'], '1');
    expect(find.text("We'll email you."), findsOneWidget);
    expect(find.byTooltip('You asked for this'), findsOneWidget);

    await _press(tester); // nothing left to ask for
    expect(find.byKey(const Key('field-action-unlock')), findsNothing);
    expect(find.text('You asked for this'), findsOneWidget);
  });
}
