import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

Map<String, dynamic> _answer(Map<String, String> query) {
  final company = query['filter_company'] ?? 'all';
  final mode = query['filter_mode'] ?? 'live';
  return {
    'filters': [
      {
        'name': 'company',
        'label': 'Company',
        'value': company,
        'options': [
          {'value': 'all', 'label': 'All companies'},
          {'value': 'a', 'label': 'A company with a very long legal name'},
        ],
      },
      {
        'name': 'mode',
        'label': 'Invoices',
        'value': mode,
        'options': [
          {'value': 'live', 'label': 'Real'},
          {'value': 'test', 'label': 'Test'},
        ],
      },
    ],
    'widgets': [
      {
        'id': 'sales',
        'type': 'chart',
        'heading': 'Sales',
        'chart_type': 'bar',
        'filters': {'d': 'Days', 'm': 'Months'},
        'default_filter': 'd',
        'data': _data('default', company, mode),
      },
      {
        'id': 'states',
        'type': 'breakdown',
        'heading': 'States',
        'items': [
          {
            'label': 'Open ones',
            'value': 2,
            'percentage': 100,
            'url': '/app/resources/tickets?filter_status=open'
          },
        ],
      },
      {
        'id': 'todo',
        'type': 'table',
        'heading': 'To do',
        'columns': [
          {
            'name': 'what',
            'label': 'What',
            'wrap': true,
            'colors': {'Rejected': 'danger'}
          },
          {'name': 'other', 'label': 'Other', 'share': 1},
          {'name': 'more', 'label': 'More', 'hide_on_phone': true},
        ],
        'rows': [
          {'what': 'Rejected', 'other': 'x', 'more': 'y'}
        ],
      },
    ],
  };
}

Map<String, dynamic> _data(String period, String company, String mode) => {
      'labels': ['1'],
      'datasets': [
        {
          'label': '$period/$company/$mode',
          'data': [1]
        },
        {
          'label': 'VAT',
          'data': [1]
        },
      ],
    };

Future<FakePanel> _open(WidgetTester tester, Size size) async {
  final panel = FakePanel()
    ..withTickets = true
    ..extraRoutes['GET /widgets'] = ((req) => _answer(req.url.queryParameters))
    ..extraRoutes['GET /widgets/sales/data'] = (req) {
      final q = req.url.queryParameters;
      return _data(q['filter']!, q['filter_company'] ?? 'all',
          q['filter_mode'] ?? 'live');
    };
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
  await tester.pumpAndSettle();
  await signIn(tester);
  return panel;
}

void main() {
  for (final size in const [Size(1400, 2000), Size(390, 2400)]) {
    testWidgets('choices above the dashboard load it again at ${size.width}',
        (tester) async {
      final panel = await _open(tester, size);
      expect(find.text('default/all/live'), findsOneWidget);
      expect(
          find.text('More'), size.width < 600 ? findsNothing : findsOneWidget);

      await tester.tap(find.text('Test'));
      await tester.pumpAndSettle();
      expect(find.text('default/all/test'), findsOneWidget);

      // another period keeps the choices, and other choices keep the period
      await tester.tap(find.byKey(const Key('chart-filter-m')));
      await tester.pumpAndSettle();
      expect(find.text('m/all/test'), findsOneWidget);
      await tester
          .tap(find.byKey(const ValueKey('dashboard-filter-company-all')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('A company with a very long legal name').last);
      await tester.pumpAndSettle();
      expect(find.text('m/a/test'), findsOneWidget);
      expect(panel.requests.last.url.queryParameters['filter_company'], 'a');
      expect(
          tester
              .widget<AnimatedOpacity>(
                  find.byKey(const Key('dashboard-widgets')))
              .opacity,
          1);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('a breakdown opens its list and a table colours its values',
      (tester) async {
    final panel = await _open(tester, const Size(1400, 2000));
    final rejected = tester.widget<Text>(find.text('Rejected'));
    expect(rejected.style!.fontWeight, FontWeight.w600);
    expect(rejected.maxLines, isNull);
    expect(tester.widget<Text>(find.text('x')).maxLines, 1);
    // a share of 1 of 7, where the others have 3
    expect(
        tester.getTopLeft(find.text('y')).dx -
            tester.getTopLeft(find.text('x')).dx,
        lessThan(tester.getTopLeft(find.text('x')).dx -
            tester.getTopLeft(find.text('Rejected')).dx));

    await tester.tap(find.byKey(const Key('widget-states-item-0')));
    await tester.pumpAndSettle();
    expect(
        panel.requests.any((r) =>
            r.url.path.endsWith('/resources/tickets') &&
            r.url.queryParameters['filter_status'] == 'open'),
        isTrue);
  });
}
