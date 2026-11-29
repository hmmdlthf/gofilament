import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'admin_test.dart' show pumpApp, signIn, openItems;
import 'fake_panel.dart';

// A table wider than the window, with enough rows to scroll: the row actions
// sit off to the right and must stay reachable.
FakePanel _widePanel() {
  final panel = FakePanel()
    ..itemsResourceExtras = {
      'per_page': 25,
      'per_page_options': [25],
    }
    ..extraColumns = [
      for (var i = 0; i < 10; i++)
        {'name': 'wide$i', 'label': 'A rather long column $i', 'type': 'text'},
    ];
  for (var i = 4; i <= 30; i++) {
    panel.items.add({
      'id': i,
      'code': 'C$i',
      'name': 'Item $i',
      'price': i,
      'status': 'live',
    });
  }
  for (final row in panel.items) {
    for (var i = 0; i < 10; i++) {
      row['wide$i'] = 'some fairly long cell text $i';
    }
  }
  return panel;
}

void main() {
  testWidgets(
      'a wide table keeps its sideways scrollbar in view and scrolls to the '
      'row actions', (tester) async {
    const size = Size(1280, 720);
    await pumpApp(tester, _widePanel(), size: size);
    await signIn(tester);
    await openItems(tester);

    final bar = find.byKey(const Key('table-hscroll'));
    expect(bar, findsOneWidget);
    // the horizontal scroller fills the visible list area, so its scrollbar
    // is at the bottom of the screen, not below the last of 25 rows
    final rect = tester.getRect(bar);
    expect(rect.bottom, lessThanOrEqualTo(size.height));

    final view = tester.widget<SingleChildScrollView>(find
        .descendant(of: bar, matching: find.byType(SingleChildScrollView))
        .first);
    final h = view.controller!;
    expect(h.position.axis, Axis.horizontal);
    expect(h.position.maxScrollExtent, greaterThan(0));

    // the first row's edit action starts off screen to the right ...
    final edit = find.byKey(const Key('row-edit-1'));
    expect(tester.getCenter(edit).dx, greaterThan(size.width));

    // ... and dragging the always-visible thumb brings it into view
    await tester.dragFrom(
        Offset(rect.left + 40, rect.bottom - 4), Offset(rect.width, 0),
        kind: PointerDeviceKind.mouse);
    await tester.pumpAndSettle();
    expect(h.offset, greaterThan(0));
    expect(tester.getCenter(edit).dx, lessThan(size.width));
    await tester.tap(edit.hitTestable());
    await tester.pumpAndSettle();
  }, variant: TargetPlatformVariant.only(TargetPlatform.linux));
}
