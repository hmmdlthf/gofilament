import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:gofilament_desktop/gofilament_desktop.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

void main() {
  test('an address, however it is typed', () {
    String? of(String s) => panelAddress(s, '/app')?.toString();
    expect(of('shop.example.com'), 'https://shop.example.com/app');
    expect(of(' HTTPS://Shop.example.com/app/orders?x=1 '),
        'https://shop.example.com/app');
    expect(of('http://shop.example.com'), 'https://shop.example.com/app');
    expect(of('shop.example.com:8443'), 'https://shop.example.com:8443/app');
    expect(of('demo.localhost:8080'), 'http://demo.localhost:8080/app');
    for (final bad in ['', 'shop', 'my shop.com', 'ftp://a.com', 'a@b.com']) {
      expect(of(bad), isNull, reason: bad);
    }
  });

  testWidgets('asks for the address once, and can change it', (t) async {
    final store = MemorySessionStore();
    final asked = <Uri>[];
    final client = MockClient((r) async {
      asked.add(r.url);
      if (r.url.host != 'shop.example.com') return http.Response('no', 404);
      return http.Response(
          jsonEncode({
            'brand': {'name': 'Green Basket'}
          }),
          200);
    });
    final printed = <Uri>[];
    Widget app() => GoFilamentDesktop(
          key: UniqueKey(),
          name: 'GoPOS',
          panelPath: '/app',
          store: store,
          client: client,
          printing: (panel) {
            printed.add(panel);
            return Printing(dialog: (_) async => true);
          },
        );
    await t.pumpWidget(app());
    await t.pumpAndSettle();

    await t.enterText(find.byType(TextField), 'wrong.example.com');
    await t.tap(find.text('Continue'));
    await t.pumpAndSettle();
    expect(find.textContaining('did not answer at wrong.example.com'),
        findsOneWidget);

    await t.enterText(find.byType(TextField), 'shop.example.com');
    await t.tap(find.text('Continue'));
    await t.pumpAndSettle();
    expect(asked.last.toString(), 'https://shop.example.com/app/api/boot');
    expect(printed.single.host, 'shop.example.com');
    expect(absoluteLink('/files/a.png'), 'https://shop.example.com/files/a.png');

    // the next start goes straight to the sign-in screen
    await t.pumpWidget(app());
    await t.pumpAndSettle();
    expect(find.text('Continue'), findsNothing);
    await t.tap(find.textContaining('Use another address'));
    await t.pumpAndSettle();
    expect(find.text('Continue'), findsOneWidget);
  });

  testWidgets('too old for the panel, it shows only the update', (t) async {
    final client = MockClient((r) async {
      if (r.url.path != '/app/api/version') {
        return http.Response(
            jsonEncode({
              'brand': {'name': 'Green Basket'}
            }),
            200);
      }
      final old = r.url.queryParameters['version'] == '1.0.0';
      return http.Response(
          jsonEncode({
            'update_available': old,
            'force_update': old,
            'title': 'Update to continue',
            'update_url': 'https://example.com/setup.exe',
          }),
          200);
    });
    Future<void> open(String version) async {
      final store = MemorySessionStore();
      await store.write('desktop:address', 'https://shop.example.com/app');
      await t.pumpWidget(GoFilamentDesktop(
        key: UniqueKey(),
        name: 'GoPOS',
        panelPath: '/app',
        version: version,
        store: store,
        client: client,
        printing: (_) => Printing(dialog: (_) async => true),
      ));
      await t.pumpAndSettle();
    }

    await open('1.0.0');
    expect(find.text('Update to continue'), findsOneWidget);
    await open('2.0.0');
    expect(find.text('Update to continue'), findsNothing);
    await t.pumpWidget(const SizedBox());
  });
}
