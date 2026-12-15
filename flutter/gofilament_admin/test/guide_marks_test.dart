// Flutter 3.47 deprecates this library for package:material_ui.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:golaravel/golaravel.dart';

import 'admin_test.dart' show pumpApp, signIn;
import 'fake_panel.dart';
import 'help_chat_test.dart' show helpPanel;

/// A panel with the tickets resource (a Resolve row action, a create
/// ability and a form with a text, a select and a password field) and a
/// Reports page.
FakePanel _panel() => FakePanel()
  ..withTickets = true
  ..ticketsMetaExtras = {
    'abilities': {'create': true},
  }
  ..ticketActions = [
    {'name': 'view'},
    {'name': 'edit'},
    {'name': 'resolve', 'label': 'Resolve', 'custom': true},
  ]
  ..ticketRowActions = ['resolve']
  ..ticketRow = {
    'update': true,
    'delete': false,
    'actions': ['resolve'],
  }
  ..ticketFormFields = [
    {'kind': 'field', 'type': 'text', 'name': 'subject', 'label': 'Subject'},
    {
      'kind': 'field',
      'type': 'select',
      'name': 'priority',
      'label': 'Priority',
      'options': [
        {'value': 'low', 'label': 'Low'},
        {'value': 'high', 'label': 'High'},
      ],
    },
    {'kind': 'field', 'type': 'password', 'name': 'pin', 'label': 'PIN'},
    {
      'kind': 'field',
      'type': 'text',
      'name': 'code',
      'label': 'Code',
      'max_length': 4,
    },
    {'kind': 'field', 'type': 'number', 'name': 'hours', 'label': 'Hours'},
  ];

final _pages = [
  AdminPage(
    id: 'reports',
    label: 'Reports',
    builder: (_, __) => const Text('REPORTS'),
  ),
];

const _phone = Size(375, 812);

/// The admin under a [GuideMarksScope], signed in; returns the marks.
Future<GuideMarks> _pump(
  WidgetTester tester, {
  FakePanel? panel,
  Size size = const Size(1400, 900),
}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final marks = GuideMarks();
  addTearDown(marks.dispose);
  await tester.pumpWidget(
    GuideMarksScope(
      marks: marks,
      child: GoFilamentAdmin(api: (panel ?? _panel()).api(), pages: _pages),
    ),
  );
  await tester.pumpAndSettle();
  await signIn(tester);
  return marks;
}

Future<void> _openTickets(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('nav-resource:tickets')));
  await tester.pumpAndSettle();
}

void _expectMarks(GuideMarks marks, List<String> keys) {
  final shown = [for (final m in marks.current()) m.key];
  for (final k in keys) {
    expect(shown, contains(k));
  }
}

void main() {
  testWidgets('navMarks', (tester) async {
    final marks = await _pump(
      tester,
      panel: _panel()
        ..sidebar = {
          'collapsible': true,
          'modes': ['expanded', 'icons'],
          'default': 'expanded',
        },
    );
    _expectMarks(marks, [
      'nav.dashboard',
      'nav.resources.tickets',
      'nav.pages.reports',
    ]);
    final tickets = marks.find('nav.resources.tickets')!;
    expect(tickets.kind, 'link');
    expect(tickets.path, '/app/resources/tickets');
    expect(tickets.commit, isFalse);
    expect(marks.find('nav.dashboard')!.path, '/app/');
    expect(marks.find('nav.pages.reports')!.path, '/app/pages/reports');

    // the icon rail
    await tester.tap(find.byKey(const Key('sidebar-toggle')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('sidebar-icons')), findsOneWidget);
    _expectMarks(marks, [
      'nav.dashboard',
      'nav.resources.tickets',
      'nav.pages.reports',
    ]);
  });

  testWidgets('navMarks on a phone, in the open drawer', (tester) async {
    final marks = await _pump(tester, size: _phone);
    await tester.tap(find.byTooltip('Menu'));
    await tester.pumpAndSettle();
    _expectMarks(marks, [
      'nav.dashboard',
      'nav.resources.tickets',
      'nav.pages.reports',
    ]);

    // without a walkthrough navigator, a tap still opens the screen
    await tester.tap(find.byKey(const Key('nav-resource:tickets')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceListPage), findsOneWidget);
    expect(find.byType(Drawer), findsNothing);
  });

  testWidgets('with walkthroughs on, the phone drawer closes and opens', (
    tester,
  ) async {
    final panel = helpPanel()
      ..withTickets = true
      ..support = {
        'chat_url': '/app/api/help',
        'guide_url': '/app/api/help/guide',
      };
    await pumpApp(tester, panel, pages: _pages, size: _phone);
    await signIn(tester);
    expect(find.byType(SupportGuide), findsOneWidget);

    await tester.tap(find.byTooltip('Menu'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('nav-resource:tickets')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceListPage), findsOneWidget);
    expect(find.byType(Drawer), findsNothing);
  });

  testWidgets('navMarks in the storefront bottom navigation', (tester) async {
    final marks = await _pump(
      tester,
      panel: _panel()..layout = 'storefront',
      size: _phone,
    );
    expect(find.byKey(const Key('storefront-bottom-nav')), findsOneWidget);
    _expectMarks(marks, ['nav.dashboard', 'nav.resources.tickets']);
    final tickets = marks.find('nav.resources.tickets')!;
    expect(tickets.kind, 'link');
    expect(tickets.path, '/app/resources/tickets');

    // without a walkthrough navigator, a tap still opens the screen
    await tester.tap(
      find.descendant(
        of: find.byKey(const Key('storefront-bottom-nav')),
        matching: find.text('Tickets'),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byType(ResourceListPage), findsOneWidget);
  });

  group('with walkthroughs on, a tap runs the app\'s own navigation', () {
    FakePanel guidePanel() => helpPanel()
      ..withTickets = true
      ..ticketsMetaExtras = {
        'abilities': {'create': true},
      }
      ..support = {
        'chat_url': '/app/api/help',
        'guide_url': '/app/api/help/guide',
      };

    Future<void> pumpGuide(WidgetTester tester, FakePanel panel) async {
      await pumpApp(tester, panel, pages: _pages);
      await signIn(tester);
      expect(find.byType(SupportGuide), findsOneWidget);
    }

    Future<void> search(WidgetTester tester, String text) async {
      await tester.enterText(find.byKey(const Key('list-search')), text);
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pumpAndSettle();
    }

    String searchText(WidgetTester tester) => tester
        .widget<TextField>(find.byKey(const Key('list-search')))
        .controller!
        .text;

    testWidgets('create keeps the list', (tester) async {
      await pumpGuide(tester, guidePanel());
      await _openTickets(tester);
      await search(tester, 'jam');
      final list = tester.state(find.byType(ResourceListPage));

      await tester.tap(find.byKey(const Key('list-create')));
      await tester.pumpAndSettle();
      expect(find.byType(ResourceForm), findsOneWidget);
      await tester.tap(find.byKey(const Key('form-close')));
      await tester.pumpAndSettle();

      expect(find.byType(ResourceForm), findsNothing);
      expect(tester.state(find.byType(ResourceListPage)), same(list));
      expect(searchText(tester), 'jam');
      expect(find.text('Cannot log in'), findsOneWidget);
      expect(find.text('Refund please'), findsOneWidget);
    });

    testWidgets('a walk\'s press opens the create form', (tester) async {
      await pumpGuide(tester, guidePanel());
      await _openTickets(tester);
      final marks = tester
          .widget<GuideMarksScope>(find.byType(GuideMarksScope))
          .marks;
      expect(marks.find('list.tickets.create')!.press(), isTrue);
      await tester.pumpAndSettle();
      expect(find.byType(ResourceForm), findsOneWidget);
    });

    testWidgets('the current nav item keeps the list', (tester) async {
      await pumpGuide(tester, guidePanel());
      await _openTickets(tester);
      await search(tester, 'jam');
      final list = tester.state(find.byType(ResourceListPage));

      await _openTickets(tester);
      expect(tester.state(find.byType(ResourceListPage)), same(list));
      expect(searchText(tester), 'jam');
    });

    testWidgets('a page opens beside a resource slugged pages', (tester) async {
      await pumpGuide(
        tester,
        guidePanel()
          ..extraResources = [
            {
              'slug': 'pages',
              'model_name': 'Page',
              'plural_model_name': 'Pages',
              'columns': [],
              'filters': [],
            },
          ],
      );
      await tester.tap(find.byKey(const Key('nav-page:reports')));
      await tester.pumpAndSettle();
      expect(find.text('REPORTS'), findsOneWidget);
    });
  });

  testWidgets('listMarks', (tester) async {
    final marks = await _pump(tester);
    await _openTickets(tester);
    _expectMarks(marks, [
      'list.tickets.create',
      'list.tickets.search',
      'list.tickets.row.menu',
      'list.tickets.row.resolve',
    ]);
    final create = marks.find('list.tickets.create')!;
    expect(create.kind, 'link');
    expect(create.path, '/app/resources/tickets/new');
    expect(marks.find('list.tickets.search')!.kind, 'text');
    final resolve = marks.find('list.tickets.row.resolve')!;
    expect(resolve.kind, 'button');
    expect(resolve.commit, isTrue);
    expect(marks.find('list.tickets.row.menu')!.kind, 'custom');
  });

  testWidgets('listMarks: tabs, filters and header actions', (tester) async {
    final panel = _panel()
      ..ticketsTabs = [
        {'key': 'all', 'label': 'All'},
        {'key': 'mine', 'label': 'Mine'},
      ]
      ..ticketHeaderActions = [
        {'name': 'sync', 'label': 'Sync', 'custom': true},
      ]
      ..ticketsResourceExtras = {
        'filters': [
          {
            'name': 'status',
            'column': 'status',
            'label': 'Status',
            'options': [
              {'value': 'open', 'label': 'Open'},
            ],
          },
        ],
      };
    final marks = await _pump(tester, panel: panel);
    await _openTickets(tester);

    _expectMarks(marks, [
      'list.tickets.tab.all',
      'list.tickets.tab.mine',
      'list.tickets.filters',
      'list.tickets.header.sync',
    ]);
    final tab = marks.find('list.tickets.tab.mine')!;
    expect(tab.kind, 'button');
    expect(tab.commit, isFalse, reason: 'a tab is safe');
    expect(marks.find('list.tickets.header.sync')!.commit, isTrue);
  });

  testWidgets('listMarks: the search fill searches', (tester) async {
    final marks = await _pump(tester);
    await _openTickets(tester);
    final search = marks.find('list.tickets.search')!;
    expect(
      await search.write(
        const GuideStep(
          control: 'list.tickets.search',
          verb: 'fill',
          value: 'jam',
        ),
      ),
      '',
    );
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pumpAndSettle();
    final field = tester.widget<TextField>(
      find.byKey(const Key('list-search')),
    );
    expect(field.controller!.text, 'jam');
  });

  testWidgets('formMarks', (tester) async {
    final marks = await _pump(tester);
    await _openTickets(tester);
    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    expect(find.byType(ResourceForm), findsOneWidget);

    final subject = marks.find('form.tickets.subject')!;
    expect(subject.kind, 'text');
    expect(subject.private, isFalse);
    final priority = marks.find('form.tickets.priority')!;
    expect(priority.kind, 'select');
    expect(priority.choices, containsAll(['Low', 'High']));
    final save = marks.find('form.tickets.save')!;
    expect(save.kind, 'button');
    expect(save.commit, isTrue, reason: 'save is not safe');
    final cancel = marks.find('form.tickets.cancel')!;
    expect(cancel.commit, isFalse, reason: 'cancel is safe');
    expect(marks.find('form.tickets.pin')!.private, isTrue);

    // the list's marks are under the form: not reported
    expect(marks.find('list.tickets.create'), isNull);

    // do-it writes reach the form
    expect(
      await priority.write(
        const GuideStep(
          control: 'form.tickets.priority',
          verb: 'choose',
          value: 'High',
        ),
      ),
      '',
    );
    await tester.pumpAndSettle();
    expect(marks.find('form.tickets.priority')!.shownValue(), 'High');
    expect(find.text('High'), findsOneWidget);
  });

  testWidgets('a fill keeps to the field\'s limits', (tester) async {
    final marks = await _pump(tester);
    await _openTickets(tester);
    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();

    final code = marks.find('form.tickets.code')!;
    expect(
      await code.write(
        const GuideStep(
          control: 'form.tickets.code',
          verb: 'fill',
          value: 'ABCDEF',
        ),
      ),
      '',
    );
    expect(code.shownValue(), 'ABCD');

    final hours = marks.find('form.tickets.hours')!;
    expect(hours.kind, 'number');
    expect(
      await hours.write(
        const GuideStep(
          control: 'form.tickets.hours',
          verb: 'fill',
          value: 'two',
        ),
      ),
      'refused',
    );
    expect(hours.shownValue(), '');
    expect(
      await hours.write(
        const GuideStep(
          control: 'form.tickets.hours',
          verb: 'fill',
          value: '2.5',
        ),
      ),
      '',
    );
    expect(hours.shownValue(), '2.5');
  });

  testWidgets('viewMarks', (tester) async {
    final marks = await _pump(tester);
    await _openTickets(tester);
    await tester.tap(find.text('Cannot log in'));
    await tester.pumpAndSettle();
    expect(find.byType(RecordView), findsOneWidget);

    _expectMarks(marks, ['view.tickets.resolve', 'view.tickets.edit']);
    expect(marks.find('view.tickets.resolve')!.commit, isTrue);
  });

  testWidgets('noScopeNoChange: create still opens the form', (tester) async {
    await pumpApp(tester, _panel(), pages: _pages);
    await signIn(tester);
    await _openTickets(tester);

    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.byType(ResourceForm), findsOneWidget);
  });
}
