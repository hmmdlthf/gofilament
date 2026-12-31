import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn, openItems;
import 'fake_panel.dart';

void main() {
  testWidgets('a signature is drawn, saved and cleared', (tester) async {
    final panel = FakePanel()
      ..extraFormFields = [
        {
          'kind': 'field',
          'type': 'custom',
          'component': 'signature',
          'name': 'signature',
          'label': 'Signature',
          'required': true,
        },
      ];
    tester.view.physicalSize = const Size(1400, 1000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
    await tester.pumpAndSettle();
    await signIn(tester);
    await openItems(tester);
    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('field-code')), 'NEW');
    await tester.enterText(find.byKey(const Key('field-name')), 'New item');
    await tester.tap(find.byKey(const Key('form-save')));
    await tester.pumpAndSettle();
    expect(panel.items.length, 3); // nobody signed

    Future<void> sign() async {
      await tester.ensureVisible(find.byType(InkPad));
      await tester.runAsync(() async {
        await tester.drag(find.byType(InkPad), const Offset(80, 30));
        await Future<void>.delayed(const Duration(milliseconds: 300));
      });
      await tester.pumpAndSettle();
    }

    await sign();
    await tester.ensureVisible(find.text('Clear'));
    await tester.tap(find.text('Clear'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('form-save')));
    await tester.pumpAndSettle();
    expect(panel.items.length, 3);

    await sign();
    await tester.tap(find.byKey(const Key('form-save')));
    await tester.pumpAndSettle();
    expect(
      '${panel.items.last['signature']}',
      startsWith('data:image/png;base64,'),
    );
  });
}
