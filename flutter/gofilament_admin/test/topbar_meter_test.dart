import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

Map<String, dynamic> _meter() => {
  'meter': {
    'label': 'AI credits',
    'value': '97',
    'icon': 'sparkles',
    'color': 'warning',
    'percent': 3,
    'rows': [
      {'label': 'Bought ones left', 'value': '50'},
    ],
    'note': 'New free credits on 1 January.',
    'links': [
      {'label': 'See usage', 'url': '/app/resources/items'},
      {'label': 'Buy credits', 'url': '/app/buy'},
    ],
  },
};

void main() {
  Future<void> open(WidgetTester tester, FakePanel panel, Size size) async {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
    await tester.pumpAndSettle();
    await signIn(tester);
  }

  for (final size in const [Size(1400, 1000), Size(390, 800)]) {
    testWidgets('the meter shows its details and links at ${size.width}', (
      tester,
    ) async {
      final panel = FakePanel()
        ..topbarMeter = true
        ..extraRoutes['GET /meter'] = (_) => _meter();
      await open(tester, panel, size);
      expect(find.text('97'), size.width > 600 ? findsOneWidget : findsNothing);

      await tester.tap(find.byKey(const Key('topbar-meter')));
      await tester.pumpAndSettle();
      expect(find.text('97'), findsWidgets);
      expect(find.text('Bought ones left'), findsOneWidget);
      expect(find.text('New free credits on 1 January.'), findsOneWidget);

      await tester.tap(find.byKey(const Key('meter-link-0')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('meter-dialog')), findsNothing);
      expect(
        tester.widget<Text>(find.byKey(const Key('topbar-title'))).data,
        'Items',
      );
    });
  }

  testWidgets('no meter for users the panel shows none', (tester) async {
    final panel = FakePanel()
      ..topbarMeter = true
      ..extraRoutes['GET /meter'] = (_) => {'meter': null};
    await open(tester, panel, const Size(1400, 1000));
    expect(find.byKey(const Key('topbar-meter')), findsNothing);
  });
}
