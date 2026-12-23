import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

void main() {
  testWidgets('a link bulk action opens one page for the selected rows',
      (tester) async {
    tester.view.physicalSize = const Size(1400, 1000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final opened = <String>[];
    final previous = openLink;
    openLink = (url) async {
      opened.add(url);
      return true;
    };
    addTearDown(() => openLink = previous);
    final sent = <Map<String, dynamic>>[];
    final panel = FakePanel()
      ..withTickets = true
      ..ticketBulkActions = [
        {'name': 'export_bulk'},
        {
          'name': 'print',
          'label': 'Print labels',
          'icon': 'printer',
          'link': true
        },
      ]
      ..extraRoutes['POST /resources/tickets/bulk'] = (r) {
        sent.add(Map<String, dynamic>.from(json.decode(r.body) as Map));
        return {'success': true, 'url': '/app/print/7'};
      };
    await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
    await tester.pumpAndSettle();
    await signIn(tester);
    await tester.tap(find.text('Tickets').first);
    await tester.pumpAndSettle();
    expect(find.text('Print labels'), findsNothing);
    await tester.tap(find.byType(Checkbox).first); // every row
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('bulk-link-print')));
    await tester.pumpAndSettle();
    expect(sent.single['bulk_action'], 'print');
    expect(sent.single['ids'], ['1', '2']);
    expect(opened, ['/app/print/7']);
    // the selection stays
    expect(find.byKey(const Key('bulk-link-print')), findsOneWidget);
  });
}
