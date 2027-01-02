import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

/// A shop with an address and phone to fill in and optional bank details.
class _Shop {
  String phone = '', address = 'Galle Road', bank = '';
  final saved = <String>[];

  Map<String, dynamic> state() {
    final steps = [
      {'key': 'phone', 'title': 'Phone', 'done': phone != ''},
      {'key': 'bank', 'title': 'Bank', 'optional': true, 'done': bank != ''},
      {'key': 'address', 'title': 'Address', 'done': address != ''},
    ];
    final must = steps.where((s) => s['optional'] != true);
    final done = must.where((s) => s['done'] == true).length;
    return {
      'label': 'Shop profile',
      'description': 'What customers see.',
      'percent': done * 100 ~/ must.length,
      'done': done,
      'total': must.length,
      'steps': steps,
    };
  }

  Map<String, dynamic> form(String name, String value) => {
    'mode': 'edit',
    'schema': [
      {
        'kind': 'field',
        'name': name,
        'type': 'text',
        'label': name.toUpperCase(),
      },
    ],
    'state': {name: value},
    'abilities': {'update': true},
  };
}

Future<void> _pump(
  WidgetTester tester,
  FakePanel panel,
  _Shop shop, {
  double width = 1400,
}) async {
  tester.view.physicalSize = Size(width, 2000);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  panel.clientPages = ['profile'];
  Map<String, dynamic> body(dynamic r) =>
      json.decode(r.body as String) as Map<String, dynamic>;
  panel.extraRoutes.addAll({
    'GET /setup/profile': (_) => shop.state(),
    'GET /setup/profile/steps/phone/form': (_) =>
        shop.form('phone', shop.phone),
    'GET /setup/profile/steps/bank/form': (_) => shop.form('bank', shop.bank),
    'GET /setup/profile/steps/address/form': (_) =>
        shop.form('address', shop.address),
    'POST /setup/profile/steps/phone': (r) {
      shop.phone = '${body(r)['phone']}';
      shop.saved.add('phone');
      return shop.state();
    },
    'POST /setup/profile/steps/address': (r) {
      shop.address = '${body(r)['address']}';
      shop.saved.add('address');
      return shop.state();
    },
  });
  await tester.pumpWidget(
    GoFilamentAdmin(
      api: panel.api(),
      pages: [
        AdminPage(
          id: 'profile',
          label: 'Shop profile',
          serverControlled: true,
          builder: (_, admin) =>
              SetupChecklistPage(admin: admin, id: 'profile'),
        ),
      ],
    ),
  );
  await tester.pumpAndSettle();
  await signIn(tester);
}

Future<void> _tap(WidgetTester tester, String key) async {
  await tester.ensureVisible(find.byKey(Key(key)));
  await tester.tap(find.byKey(Key(key)));
  await tester.pumpAndSettle();
}

Future<void> _openPage(WidgetTester tester) => _tap(tester, 'nav-page:profile');

void main() {
  testWidgets('fills in the missing steps one by one', (tester) async {
    final shop = _Shop();
    await _pump(tester, FakePanel(), shop);
    await _openPage(tester);

    // opens on the first thing missing
    expect(find.text('Step 1 of 3'), findsOneWidget);
    expect(find.text('50%'), findsOneWidget);
    await tester.enterText(
      find.byKey(const Key('field-phone')),
      '077 123 4567',
    );
    await _tap(tester, 'setup-save');
    expect(shop.phone, '077 123 4567');

    // on to the optional step beside it; leaving it goes to the next one
    expect(find.text('100%'), findsOneWidget);
    expect(find.text('Step 2 of 3'), findsOneWidget);
    await _tap(tester, 'setup-skip');
    expect(find.text('Step 3 of 3'), findsOneWidget);
    expect(find.text('Galle Road'), findsOneWidget);
    await _tap(tester, 'setup-save');
    expect(find.byKey(const Key('setup-finished')), findsOneWidget);
    expect(shop.saved, ['phone', 'address']);
  });

  testWidgets('a refused value shows on its field and the step stays', (
    tester,
  ) async {
    final shop = _Shop();
    final panel = FakePanel();
    await _pump(tester, panel, shop);
    panel.extraRoutes['POST /setup/profile/steps/phone'] = (_) =>
        throw ApiException(422, 'Invalid', {
          'errors': {'phone': 'Enter a phone number.'},
        });
    await _openPage(tester);
    await _tap(tester, 'setup-save');
    expect(find.text('Step 1 of 3'), findsOneWidget);
    expect(find.textContaining('Enter a phone number.'), findsWidgets);
  });

  for (final width in [1400.0, 390.0]) {
    testWidgets('the notice lists what is missing at $width', (tester) async {
      final shop = _Shop()..address = '';
      String? opened;
      tester.view.physicalSize = Size(width, 1200);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: SetupNotice(
              dto: {
                'id': 'n',
                'page': 'profile',
                'heading': 'Complete your shop profile',
                'text': 'Customers need this.',
                'button': 'Complete profile',
                'setup': shop.state(),
              },
              onOpen: (url) => opened = url,
            ),
          ),
        ),
      );
      expect(find.text('0 of 2 done'), findsOneWidget);
      // optional steps aren't asked for here
      expect(find.byKey(const Key('setup-missing-bank')), findsNothing);
      expect(find.byKey(const Key('setup-missing-phone')), findsOneWidget);
      await tester.tap(find.byKey(const Key('setup-missing-address')));
      expect(opened, 'pages/profile');
    });
  }

  testWidgets('a missing thing on the dashboard opens its step', (
    tester,
  ) async {
    final shop = _Shop()..address = '';
    final panel = FakePanel();
    final notice = {
      'id': 'n',
      'type': 'setup',
      'column_span': 3,
      'page': 'profile',
      'heading': 'Complete your shop profile',
      'setup': shop.state(),
    };
    panel.extraRoutes['GET /widgets'] = (_) => {
      'widgets': [notice],
    };
    await _pump(tester, panel, shop);
    await _tap(tester, 'setup-missing-address');
    expect(find.text('Step 3 of 3'), findsOneWidget);
  });

  testWidgets('a step on another page opens it and goes on when it is done', (
    tester,
  ) async {
    var signed = false;
    final opened = <String>[];
    final before = openLink;
    openLink = (url) async {
      opened.add(url);
      return true;
    };
    addTearDown(() => openLink = before);
    final shop = _Shop();
    final panel = FakePanel();
    await _pump(tester, panel, shop);
    panel.extraRoutes['GET /setup/profile'] = (_) => {
      'label': 'Profile',
      'percent': signed ? 100 : 0,
      'done': signed ? 1 : 0,
      'total': 1,
      'steps': [
        {
          'key': 'agreement',
          'title': 'Agreement',
          'done': signed,
          'link': {'label': 'Read and sign', 'url': '/sign?x=1'},
        },
      ],
    };
    await _openPage(tester);
    expect(find.byKey(const Key('setup-save')), findsNothing);
    await _tap(tester, 'setup-link');
    expect(opened, ['/sign?x=1']);

    // not signed yet: the step stays
    await _tap(tester, 'setup-check');
    expect(find.byKey(const Key('setup-link')), findsOneWidget);

    // back from the other tab
    signed = true;
    for (final s in [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
      AppLifecycleState.inactive,
      AppLifecycleState.resumed,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(s);
    }
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('setup-finished')), findsOneWidget);
  });
}
