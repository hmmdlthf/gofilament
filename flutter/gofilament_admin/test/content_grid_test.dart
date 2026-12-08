import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'admin_test.dart' show pumpApp, signIn, openItems;
import 'fake_panel.dart';

void main() {
  for (final size in const [Size(1400, 900), Size(375, 812)]) {
    testWidgets('a content grid lists records as cards at ${size.width}px',
        (tester) async {
      final panel = FakePanel()..itemsResourceExtras = {'content_grid': 240};
      await pumpApp(tester, panel, size: size);
      await signIn(tester);
      if (size.width < 600) {
        await tester.tap(find.byTooltip('Menu'));
        await tester.pumpAndSettle();
      }
      await openItems(tester);

      expect(find.byKey(const Key('resource-grid')), findsOneWidget);
      expect(find.byKey(const Key('grid-card-1')), findsOneWidget);
      expect(find.byKey(const Key('grid-card-2')), findsOneWidget);
      expect(find.byType(DataTable), findsNothing);
      // tapping a card opens the record
      await tester.tap(find.byKey(const Key('grid-card-1')));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    });
  }
}
