import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'fake_panel.dart';

const _voice = '/app/api/resources/tickets/1/audio/voice?index=0';

/// A controller signed in to [panel] with its schema loaded.
Future<AdminController> _admin(FakePanel panel) async {
  final api = panel.api()..token = 'token-1';
  return AdminController(api: api)..schema = await api.schema();
}

/// Records what the player was asked to play.
class _FakeBackend {
  final played = <(Uint8List, String)>[];
  bool fail = false;

  Future<AudioPlayback> call(Uint8List bytes, String mime) async {
    if (fail) throw Exception('format not supported');
    played.add((bytes, mime));
    return _FakePlayback();
  }
}

/// Records the URLs the player was asked to stream.
class _FakeUrlBackend {
  final played = <(String, String)>[];
  bool fail = false;

  Future<AudioPlayback> call(String url, String mime) async {
    if (fail) throw Exception('format not supported');
    played.add((url, mime));
    return _FakePlayback();
  }
}

class _FakePlayback implements AudioPlayback {
  @override
  Stream<void> get onComplete => const Stream.empty();
  @override
  Future<void> pause() async {}
  @override
  Future<void> resume() async {}
  @override
  Future<void> dispose() async {}
}

/// Pumps a list stand-in whose button pushes the record view; the route's
/// result lands in [popped].
Future<void> _openView(WidgetTester tester, AdminController admin,
    {String id = '1',
    void Function(Object?)? popped,
    VoidCallback? onEdit}) async {
  tester.view.physicalSize = const Size(1400, 1000);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(MaterialApp(
    home: Builder(
      builder: (ctx) => Scaffold(
        body: Center(
          child: FilledButton(
            key: const Key('open-view'),
            onPressed: () async {
              final result = await Navigator.of(ctx).push(MaterialPageRoute(
                  builder: (_) => RecordView(
                      admin: admin, slug: 'tickets', id: id, onEdit: onEdit)));
              popped?.call(result);
            },
            child: const Text('The list'),
          ),
        ),
      ),
    ),
  ));
  await tester.tap(find.byKey(const Key('open-view')));
  await tester.pumpAndSettle();
}

int _recordFetches(FakePanel panel, [String id = '1']) => panel.requests
    .where((r) =>
        r.method == 'GET' && r.url.path == '/app/api/resources/tickets/$id')
    .length;

bool _audioFetched(FakePanel panel) =>
    panel.requests.any((r) => r.url.path.contains('/audio/'));

const _refreshFailed = 'Could not refresh. Please try again.';

/// Tickets with a plain `resolve` row action that succeeds; after it runs
/// every reload of the list and of record 1 fails.
FakePanel _reloadPanel() {
  final panel = FakePanel()
    ..withTickets = true
    ..ticketActions = [
      {'name': 'resolve', 'label': 'Resolve', 'custom': true},
    ]
    ..ticketRowActions = ['resolve']
    ..ticketRow = {
      'update': false,
      'delete': false,
      'actions': ['resolve'],
    };
  panel.extraRoutes['POST /resources/tickets/1/actions/resolve'] = (_) {
    for (final route in [
      'GET /resources/tickets',
      'GET /resources/tickets/1'
    ]) {
      panel.extraRoutes[route] = (_) => {'error': 'Server unavailable'};
      panel.extraStatus[route] = 500;
    }
    return {'success': true, 'message': 'Resolved'};
  };
  return panel;
}

void _errorNoticeShown(WidgetTester tester, Type within) {
  expect(find.text(_refreshFailed), findsOneWidget);
  final bar = tester.widget<SnackBar>(find.ancestor(
      of: find.text(_refreshFailed), matching: find.byType(SnackBar)));
  final scheme = Theme.of(tester.element(find.byType(within))).colorScheme;
  expect(bar.backgroundColor, scheme.error);
}

void main() {
  late _FakeBackend backend;
  late _FakeUrlBackend urlBackend;
  setUp(() {
    backend = _FakeBackend();
    urlBackend = _FakeUrlBackend();
    AudioPlayerTile.backend = backend.call;
    AudioPlayerTile.urlBackend = urlBackend.call;
  });
  tearDown(() {
    AudioPlayerTile.backend = playWithAudioplayers;
    AudioPlayerTile.urlBackend = playUrlWithAudioplayers;
  });

  testWidgets('view draws each entry type', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketInfolist = [
        {
          'name': 'subject',
          'type': 'text',
          'label': 'Subject',
          'value': 'Cannot log in',
          'weight': 'bold',
          'copyable': true
        },
        {
          'name': 'status',
          'type': 'badge',
          'label': 'Status',
          'value': 'Open',
          'color': 'success'
        },
        {
          'name': 'urgent',
          'type': 'icon',
          'label': 'Urgent',
          'value': true,
          'boolean': true
        },
        {
          'name': 'avatar',
          'type': 'image',
          'label': 'Avatar',
          'url': 'https://example.test/a.png',
          'circular': true
        },
        {
          'name': 'design',
          'type': 'image',
          'label': 'Design',
          'url': 'https://example.test/d.png',
          'large': true
        },
        {
          'name': 'caller',
          'type': 'section',
          'label': '',
          'heading': 'Caller',
          'columns': 2,
          'entries': [
            {
              'name': 'phone',
              'type': 'text',
              'label': 'Phone',
              'value': '+254 700 000'
            },
          ],
        },
        {
          'name': 'lines',
          'type': 'repeatable',
          'label': 'Lines',
          'columns': 2,
          'items': [
            [
              {'name': 'sku', 'type': 'text', 'label': 'SKU', 'value': 'A-1'}
            ],
            [
              {'name': 'sku', 'type': 'text', 'label': 'SKU', 'value': 'B-2'}
            ],
          ],
        },
        {
          'name': 'voice',
          'type': 'audio',
          'label': 'Voice note',
          'url': _voice,
          'mime': 'audio/ogg'
        },
        {
          'name': 'timeline',
          'type': 'timeline',
          'label': 'Timeline',
          'items': [
            {
              'at': '2026-12-15T10:00:00Z',
              'title': 'Handed over',
              'body': 'To Sam',
              'color': 'info'
            },
            {'at': '2026-12-14T09:00:00Z', 'title': 'Opened', 'body': ''},
          ],
        },
        {'name': 'agent', 'type': 'assignee', 'label': 'Agent', 'agent': 'Sam'},
        {
          'name': 'queue',
          'type': 'assignee',
          'label': 'Queue',
          'waiting': true
        },
        {
          'name': 'sources',
          'type': 'sources',
          'label': 'Sources',
          'items': [
            {
              'words': 'I need my money back',
              'audio_url': '/app/api/resources/tickets/1/audio/sources?index=0'
            },
            {'words': 'typed in chat'},
          ],
        },
      ];
    final admin = await _admin(panel);
    await _openView(tester, admin, onEdit: () {});

    expect(find.text('Subject'), findsOneWidget);
    expect(find.text('Cannot log in'), findsOneWidget);
    expect(find.byKey(const Key('entry-subject-copy')), findsOneWidget);
    expect(find.text('Open'), findsOneWidget);
    expect(find.byIcon(Icons.check_circle), findsOneWidget);
    expect(find.byKey(const Key('entry-avatar-image')), findsOneWidget);
    expect(tester.getSize(find.byKey(const Key('entry-design-image'))).width,
        greaterThan(200));
    expect(find.text('Caller'), findsOneWidget);
    expect(find.text('+254 700 000'), findsOneWidget);
    expect(find.text('A-1'), findsOneWidget);
    expect(find.text('B-2'), findsOneWidget);
    expect(find.byType(AudioPlayerTile), findsNWidgets(2)); // audio + source
    // newest first, as sent
    final handed = tester.getTopLeft(find.text('Handed over'));
    final opened = tester.getTopLeft(find.text('Opened'));
    expect(handed.dy, lessThan(opened.dy));
    expect(find.text('To Sam'), findsOneWidget);
    // the card's label says what it is; the body is just the agent
    expect(find.text('Sam'), findsOneWidget);
    expect(find.textContaining('Assigned to:'), findsNothing);
    expect(find.text('Waiting'), findsOneWidget);
    expect(find.textContaining('I need my money back'), findsOneWidget);
    expect(find.textContaining('typed in chat'), findsOneWidget);

    // app bar: Edit (row.update), the row action, no Delete (row.delete off)
    expect(find.byKey(const Key('view-edit')), findsOneWidget);
    expect(find.byKey(const Key('view-action-assign')), findsOneWidget);
    expect(find.byKey(const Key('view-delete')), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a formatted text shows bold words, not stars', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketInfolist = [
        {
          'name': 'body',
          'type': 'text',
          'label': 'Text',
          'value': '# Terms\n**Pay** on time',
          'formatted': true
        }
      ];
    await _openView(tester, await _admin(panel));
    expect(find.textContaining('Terms', findRichText: true), findsWidgets);
    expect(find.textContaining('**', findRichText: true), findsNothing);
    expect(find.textContaining('#', findRichText: true), findsNothing);
  });

  testWidgets('timeline shows Nothing yet when empty', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketInfolist = [
        {
          'name': 'timeline',
          'type': 'timeline',
          'label': 'Timeline',
          'items': []
        },
      ];
    await _openView(tester, await _admin(panel));
    expect(find.text('Timeline'), findsOneWidget);
    expect(find.text('Nothing yet'), findsOneWidget);
  });

  testWidgets('an open conversation refreshes its messages and ticks', (
    tester,
  ) async {
    List<Map<String, dynamic>> entries(String state) => [
      {
        'name': 'messages',
        'type': 'timeline',
        'label': 'Conversation',
        'items': [
          {
            'at': '2026-12-15T10:00:00Z',
            'title': 'Bo',
            'body': 'On it',
            'state': state,
          },
          {'title': 'Cara', 'body': 'Where is my order?'},
        ],
      },
    ];
    final panel = FakePanel()
      ..withTickets = true
      ..ticketPoll = '5s'
      ..ticketInfolist = entries('sent');
    await _openView(tester, await _admin(panel));
    expect(find.byIcon(Icons.done), findsOneWidget);

    panel.ticketInfolist = entries('delivered');
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();
    expect(find.byIcon(Icons.done), findsNothing);
    expect(find.byIcon(Icons.done_all), findsOneWidget);
    expect(find.byTooltip('Delivered'), findsOneWidget);

    // not on screen: nothing is fetched, so nothing counts as seen
    panel.ticketInfolist = entries('read');
    final context = tester.element(find.byType(RecordView));
    showDialog<void>(
      context: context,
      builder: (_) => const AlertDialog(title: Text('Up')),
    );
    await tester.pump(const Duration(seconds: 11));
    await tester.pumpAndSettle();
    expect(find.byTooltip('Delivered'), findsOneWidget);
    Navigator.of(tester.element(find.text('Up'))).pop();
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();
    expect(find.byTooltip('Seen'), findsOneWidget);

    await tester.pumpWidget(const SizedBox()); // stops the timer
  });

  testWidgets('unknown type shows its value', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketInfolist = [
        {'name': 'mood', 'type': 'sentiment', 'label': 'Mood', 'value': 'Calm'},
      ];
    await _openView(tester, await _admin(panel));
    expect(find.text('Mood'), findsOneWidget);
    expect(find.text('Calm'), findsOneWidget);
  });

  testWidgets('view with no visible entries shows No details', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..ticketInfolist = [];
    await _openView(tester, await _admin(panel), onEdit: () {});
    expect(find.text('No details'), findsOneWidget);
    expect(find.text('Ticket'), findsOneWidget); // the title
    expect(find.byKey(const Key('view-action-assign')), findsOneWidget);
    expect(find.byKey(const Key('view-edit')), findsOneWidget);
  });

  testWidgets('row action runs and the view reloads', (tester) async {
    final panel = FakePanel()..withTickets = true;
    panel.ticketInfolist = [
      {'name': 'agent', 'type': 'assignee', 'label': 'Agent', 'waiting': true},
    ];
    panel.extraRoutes['POST /resources/tickets/1/actions/assign'] = (_) {
      panel.ticketInfolist = [
        {'name': 'agent', 'type': 'assignee', 'label': 'Agent', 'agent': 'Sam'},
      ];
      return {'success': true, 'message': 'Assigned to you'};
    };
    await _openView(tester, await _admin(panel));
    expect(find.text('Waiting'), findsOneWidget);
    final before = _recordFetches(panel);

    await tester.tap(find.byKey(const Key('view-action-assign')));
    await tester.pumpAndSettle();

    expect(find.text('Assigned to you'), findsOneWidget); // the run message
    expect(_recordFetches(panel), before + 1);
    expect(find.text('Sam'), findsOneWidget);
    expect(find.byType(RecordView), findsOneWidget);
  });

  testWidgets('409 shows a notice and reloads', (tester) async {
    final panel = FakePanel()..withTickets = true;
    panel.extraRoutes['POST /resources/tickets/1/actions/assign'] =
        (_) => {'message': 'Someone else took this ticket'};
    panel.extraStatus['POST /resources/tickets/1/actions/assign'] = 409;
    Object? result;
    await _openView(tester, await _admin(panel), popped: (r) => result = r);
    final before = _recordFetches(panel);

    await tester.tap(find.byKey(const Key('view-action-assign')));
    await tester.pumpAndSettle();

    expect(find.text('Someone else took this ticket'), findsOneWidget);
    final bar = tester.widget<SnackBar>(find.byType(SnackBar));
    final scheme =
        Theme.of(tester.element(find.byType(RecordView))).colorScheme;
    expect(bar.backgroundColor, isNot(scheme.error)); // a notice, not an error
    expect(_recordFetches(panel), before + 1);
    expect(find.byType(RecordView), findsOneWidget);

    // the record changed under the user: the list reloads on the way back
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(result, isTrue);
  });

  testWidgets('view of a 404 record returns to the list', (tester) async {
    final panel = FakePanel()..withTickets = true;
    Object? result;
    await _openView(tester, await _admin(panel),
        id: '99', popped: (r) => result = r);

    expect(find.byType(RecordView), findsNothing);
    expect(find.byKey(const Key('open-view')), findsOneWidget);
    expect(find.text('This record is no longer available'), findsOneWidget);
    expect(result, isTrue); // the list refreshes
  });

  testWidgets('player fetches nothing until play', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..audioMime = 'audio/ogg; codecs=opus';
    panel.ticketInfolist = [
      {
        'name': 'voice',
        'type': 'audio',
        'label': 'Voice note',
        'url': _voice,
        'mime': 'audio/ogg'
      },
    ];
    await _openView(tester, await _admin(panel));
    expect(find.text('Voice note'), findsOneWidget);
    expect(_audioFetched(panel), isFalse);
    expect(backend.played, isEmpty);

    await tester.tap(find.byKey(const Key('audio-play-$_voice')));
    await tester.pumpAndSettle();

    final fetches = panel.requests.where((r) => r.url.path.contains('/audio/'));
    expect(fetches, hasLength(1));
    expect(fetches.first.headers['Authorization'], 'Bearer token-1');
    expect(backend.played, hasLength(1));
    expect(backend.played.first.$1, Uint8List.fromList([1, 2, 3, 4]));
    expect(backend.played.first.$2, 'audio/ogg; codecs=opus');
    expect(urlBackend.played, isEmpty);
    expect(find.byKey(const Key('audio-pause-$_voice')), findsOneWidget);
  });

  testWidgets('Download of a linked recording opens its URL', (tester) async {
    final opened = <String>[];
    final previous = openLink;
    openLink = (url) async {
      opened.add(url);
      return true;
    };
    addTearDown(() => openLink = previous);
    urlBackend.fail = true;
    final panel = FakePanel()
      ..withTickets = true
      ..audioLink = 'https://cdn.example.com/a.mp3';
    final api = panel.api()..token = 'token-1';
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: AudioPlayerTile(url: _voice, label: 'Voice note', api: api),
      ),
    ));
    await tester.tap(find.byKey(const Key('audio-play-$_voice')));
    await tester.pumpAndSettle();
    expect(find.text("Can't play this recording here"), findsOneWidget);

    await tester.tap(find.byKey(const Key('audio-download-$_voice')));
    await tester.pumpAndSettle();
    expect(opened, ['https://cdn.example.com/a.mp3']);
    expect(find.text('Could not download the recording.'), findsNothing);
  });

  testWidgets('player streams a recording the server links to', (tester) async {
    final panel = FakePanel()
      ..withTickets = true
      ..audioLink = 'https://cdn.example.com/a.mp3';
    final api = panel.api()..token = 'token-1';
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: AudioPlayerTile(
            url: _voice, label: 'Voice note', mime: 'audio/mpeg', api: api),
      ),
    ));
    expect(_audioFetched(panel), isFalse);
    expect(urlBackend.played, isEmpty);

    await tester.tap(find.byKey(const Key('audio-play-$_voice')));
    await tester.pumpAndSettle();

    final fetches = panel.requests.where((r) => r.url.path.contains('/audio/'));
    expect(fetches, hasLength(1));
    expect(fetches.single.url.queryParameters['link'], '1');
    expect(fetches.single.url.queryParameters['index'], '0');
    expect(
        urlBackend.played, [('https://cdn.example.com/a.mp3', 'audio/mpeg')]);
    expect(backend.played, isEmpty);
    expect(find.byKey(const Key('audio-pause-$_voice')), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('player shows a message when the fetch fails', (tester) async {
    final panel = FakePanel()..withTickets = true;
    final api = panel.api()..token = 'token-1';
    const gone = '/app/api/resources/tickets/99/audio/voice?index=0';
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: Column(children: [
          AudioPlayerTile(url: gone, label: 'Voice note', api: api),
          AudioPlayerTile(url: _voice, label: 'Second', api: api),
        ]),
      ),
    ));

    // a 404 (record reassigned): a message and Download, no throw
    await tester.tap(find.byKey(const Key('audio-play-$gone')));
    await tester.pumpAndSettle();
    expect(find.text("Can't play this recording here"), findsOneWidget);
    expect(find.byKey(const Key('audio-download-$gone')), findsOneWidget);
    expect(backend.played, isEmpty);

    // fetched, but the platform can't play it (webm on Safari)
    backend.fail = true;
    await tester.tap(find.byKey(const Key('audio-play-$_voice')));
    await tester.pumpAndSettle();
    expect(find.text("Can't play this recording here"), findsNWidgets(2));
    expect(find.byKey(const Key('audio-download-$_voice')), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  group('reload after an action fails', () {
    testWidgets('list: a failed reload after a row action keeps the rows',
        (tester) async {
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final admin = await _admin(_reloadPanel());
      await tester.pumpWidget(MaterialApp(
        home: Scaffold(body: ResourceListPage(admin: admin, slug: 'tickets')),
      ));
      await tester.pumpAndSettle();
      expect(find.text('Cannot log in'), findsOneWidget);

      await tester.tap(find.byKey(const Key('row-action-resolve-1')));
      await tester.pumpAndSettle();

      _errorNoticeShown(tester, ResourceListPage);
      expect(find.text('Cannot log in'), findsOneWidget);
      expect(find.text('Refund please'), findsOneWidget);
      expect(find.text('Server unavailable'), findsNothing);
    });

    testWidgets('list: a failed reload after the view closes keeps the rows',
        (tester) async {
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final admin = await _admin(_reloadPanel());
      await tester.pumpWidget(MaterialApp(
        home: Scaffold(body: ResourceListPage(admin: admin, slug: 'tickets')),
      ));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Cannot log in'));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('view-action-resolve')));
      await tester.pumpAndSettle();
      expect(find.byType(RecordView), findsOneWidget);

      await tester.pageBack(); // closes with changes: the list reloads
      await tester.pumpAndSettle();
      expect(find.byType(RecordView), findsNothing);
      expect(find.text('Cannot log in'), findsOneWidget);
      expect(find.text('Refund please'), findsOneWidget);
      expect(find.text('Server unavailable'), findsNothing);
    });

    testWidgets('record view: a failed reload after an action keeps the record',
        (tester) async {
      tester.view.physicalSize = const Size(1400, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final admin = await _admin(_reloadPanel()
        ..ticketInfolist = [
          {
            'name': 'subject',
            'type': 'text',
            'label': 'Subject',
            'value': 'Cannot log in'
          },
        ]);
      await tester.pumpWidget(MaterialApp(
        home: RecordView(admin: admin, slug: 'tickets', id: '1'),
      ));
      await tester.pumpAndSettle();
      expect(find.text('Cannot log in'), findsOneWidget);

      await tester.tap(find.byKey(const Key('view-action-resolve')));
      await tester.pumpAndSettle();

      _errorNoticeShown(tester, RecordView);
      expect(find.text('Cannot log in'), findsOneWidget);
      expect(find.byKey(const Key('view-action-resolve')), findsOneWidget);
    });
  });

  testWidgets('after_create view: a new record opens its view page', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1400, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final panel = FakePanel()
      ..withTickets = true
      ..ticketsMetaExtras = {
        'has_form': true,
        'after_create': 'view',
        'abilities': {'create': true},
      }
      ..ticketInfolist = [
        {
          'name': 'steps',
          'type': 'section',
          'heading': 'Connect your domain',
          'description': '1. Sign in\n2. Add the records',
          'columns': 1,
          'entries': [
            {
              'name': 'host',
              'type': 'text',
              'label': 'Name',
              'value': '_v.shop',
            },
          ],
        },
      ];
    final admin = await _admin(panel);
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ResourceListPage(admin: admin, slug: 'tickets'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('list-create')));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const Key('field-subject')),
      'shop.example.lk',
    );
    await tester.tap(find.byKey(const Key('form-save')));
    await tester.pumpAndSettle();

    expect(tester.widget<RecordView>(find.byType(RecordView)).id, '77');
    expect(find.text('Connect your domain'), findsOneWidget);
    expect(find.text('1. Sign in\n2. Add the records'), findsOneWidget);
    expect(find.text('_v.shop'), findsOneWidget);
  });
}
