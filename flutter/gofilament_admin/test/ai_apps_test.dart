import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

void main() {
  testWidgets(
      'a user sees the connector, approves a request, disconnects an app and makes a token',
      (tester) async {
    tester.view.physicalSize = const Size(1400, 1400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    var connections = <Map<String, dynamic>>[
      {
        'id': 'c1',
        'app': 'Claude',
        'access': ['read', 'write'],
        'static': false,
        'last_used_at': '2026-12-07T10:30:00Z',
        'areas_off': <String>[],
      },
    ];
    final areaSaves = <Object?>[];
    var requests = <Map<String, dynamic>>[
      {
        'id': 'r1',
        'app': 'Claude',
        'tool': 'payout_request',
        'summary': 'Pay out 10.00 SAR'
      },
    ];
    final decided = <String>[];
    final tokens = <Map<String, dynamic>>[];
    final panel = FakePanel()
      ..aiConnector = {
        'enabled': true,
        'path': '/mcp',
        'url': 'https://shop.test/app/mcp'
      };
    panel.extraRoutes.addAll({
      'GET /mcp': (_) => {
            'url': 'https://shop.test/app/mcp',
            'enabled': true,
            'scopes': ['read', 'write'],
            'connections': connections,
            'pending': requests.length,
            'ai_enabled': true,
            'areas': [
              {'key': 'sales', 'label': 'Sales', 'change': true},
              {'key': 'finance', 'label': 'Finance', 'change': false},
            ],
          },
      'PUT /mcp/connections/c1': (r) {
        final off = (json.decode(r.body) as Map)['areas_off'];
        areaSaves.add(off);
        connections = [
          {...connections.first, 'areas_off': off}
        ];
        return {'connection': connections.first};
      },
      'GET /mcp/approvals': (_) => {'data': requests},
      'POST /mcp/approvals/r1/approve': (_) {
        decided.add('r1');
        requests = [];
        return {'success': true};
      },
      'DELETE /mcp/connections/c1': (_) {
        connections = [];
        return {'success': true};
      },
      'POST /mcp/tokens': (r) {
        tokens.add(Map<String, dynamic>.from(json.decode(r.body) as Map));
        connections = [
          {
            'id': 'c2',
            'app': 'Cursor',
            'access': ['read'],
            'static': true
          }
        ];
        return {'token': 'mcps_secret123', 'connection': connections.first};
      },
    });

    await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
    await tester.pumpAndSettle();
    await signIn(tester);
    await tester.tap(find.byKey(const Key('account-menu')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('account-menu-ai-apps')));
    await tester.pumpAndSettle();

    expect(find.text('https://shop.test/app/mcp'), findsOneWidget);
    expect(find.text('AI requests waiting (1)'), findsOneWidget);
    expect(find.text('Pay out 10.00 SAR'), findsOneWidget);
    expect(find.text('Claude'), findsWidgets);
    expect(find.textContaining('See and change'), findsOneWidget);

    await tester.tap(find.byKey(const Key('ai-approve-r1')));
    await tester.pumpAndSettle();
    expect(decided, ['r1']);
    expect(find.text('Nothing is waiting for your approval.'), findsOneWidget);

    // Where Claude may work: untick Finance.
    await tester.tap(find.byKey(const Key('ai-areas-c1')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('ai-area-finance')));
    await tester.tap(find.byKey(const Key('ai-areas-save')));
    await tester.pumpAndSettle();
    expect(areaSaves.single, ['finance']);

    await tester.tap(find.byKey(const Key('ai-disconnect-c1')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('ai-disconnect-confirm')));
    await tester.pumpAndSettle();
    expect(find.text('No AI app is connected.'), findsOneWidget);

    await tester.tap(find.byKey(const Key('ai-token-new')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('ai-token-label')), 'Cursor');
    await tester.tap(find.byKey(const Key('ai-area-finance')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('ai-token-create')));
    await tester.pumpAndSettle();
    expect(tokens.single, {
      'label': 'Cursor',
      'scopes': ['read'],
      'expires_in_days': 30,
      'areas_off': ['finance'],
    });
    expect(find.text('mcps_secret123'), findsOneWidget);
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();
    expect(find.text('Cursor'), findsOneWidget);
    expect(find.textContaining('See only'), findsOneWidget);
  });

  testWidgets('the account hub hides AI apps without a connector',
      (tester) async {
    tester.view.physicalSize = const Size(1400, 1100);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final panel = FakePanel();
    await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
    await tester.pumpAndSettle();
    await signIn(tester);
    await tester.tap(find.byKey(const Key('account-menu')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('account-menu-ai-apps')), findsNothing);
  });
}
