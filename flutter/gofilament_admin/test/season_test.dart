import 'dart:convert';
import 'dart:ui' show PictureRecorder;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show openItems, pumpApp, signIn;
import 'fake_panel.dart';

Map<String, dynamic> christmas({
  bool off = false,
  bool canTurnOff = true,
  String until = '2026-12-28',
}) => {
  'key': 'christmas',
  'name': 'Christmas',
  'description': 'Falling snow and a string of lights',
  'effect': 'snow',
  'trim': 'lights',
  'colors': ['#DC2626', '#16A34A'],
  'until': until,
  'off': off,
  'can_turn_off': canTurnOff,
};

/// A panel that serves [FakePanel.season] on its season routes.
FakePanel seasonPanel([Map<String, dynamic>? now]) {
  final panel = FakePanel()
    ..hasSeasons = true
    ..season = now;
  panel.extraRoutes['GET /season'] = (_) => {'season': panel.season};
  panel.extraRoutes['POST /season'] = (req) {
    final body = json.decode(req.body) as Map;
    panel.season = {...panel.season!, 'off': body['off']};
    return {'season': panel.season};
  };
  return panel;
}

final _notice = find.byKey(const Key('season-notice'));
final _trim = find.byKey(const Key('season-trim'));
final _backdrop = find.byKey(const ValueKey('season-backdrop'));

Future<void> _openHub(WidgetTester tester) async {
  await tester.tap(find.byKey(const Key('account-menu')));
  await tester.pumpAndSettle();
}

/// Lets the panel ask the server again.
Future<void> _poll(WidgetTester tester) async {
  await tester.pump(seasonPollInterval);
  await tester.pumpAndSettle();
}

/// A canvas to paint on for nobody.
class Recording {
  final canvas = Canvas(PictureRecorder());
}

void main() {
  testWidgets(
    'a look is there at sign-in, and the message goes once answered',
    (tester) async {
      final panel = seasonPanel(christmas());
      await pumpApp(tester, panel);
      expect(_trim, findsNothing); // not on the sign-in screen
      await signIn(tester);

      expect(_trim, findsOneWidget);
      expect(_backdrop, findsNWidgets(2)); // the page and the side menu
      expect(find.text('A seasonal look for you: Christmas'), findsOneWidget);
      expect(find.textContaining('until Dec 28'), findsOneWidget);
      await tester.tap(find.text('Keep it'));
      await tester.pumpAndSettle();
      expect(_notice, findsNothing);
      expect(_trim, findsOneWidget);

      // taps still reach the page
      await openItems(tester);
      expect(find.text('Rings'), findsOneWidget);
      await _poll(tester);
      expect(_notice, findsNothing);
    },
  );

  testWidgets('a look that comes while working waits for "Show it"', (
    tester,
  ) async {
    final panel = seasonPanel();
    await pumpApp(tester, panel);
    await signIn(tester);
    await openItems(tester);
    expect(_notice, findsNothing);
    final schemas = panel.requests
        .where((r) => r.url.path.endsWith('/schema'))
        .length;

    panel.season = christmas();
    await _poll(tester);
    expect(_notice, findsOneWidget);
    expect(_trim, findsNothing);
    await tester.tap(find.text('Show it'));
    await tester.pumpAndSettle();
    expect(_trim, findsOneWidget);
    expect(find.text('Rings'), findsOneWidget); // still on the same screen
    expect(
      panel.requests.where((r) => r.url.path.endsWith('/schema')).length,
      schemas,
    );

    // and it ends by itself
    panel.season = null;
    await _poll(tester);
    expect(_trim, findsNothing);
    expect(_backdrop, findsNothing);
    expect(find.text('Rings'), findsOneWidget);
  });

  testWidgets('one user hides it, and can bring it back in the account menu', (
    tester,
  ) async {
    final panel = seasonPanel(christmas(canTurnOff: false));
    await pumpApp(tester, panel);
    await signIn(tester);
    expect(find.text('Turn off for everyone'), findsNothing);
    await tester.tap(find.text('Hide for me'));
    await tester.pumpAndSettle();
    expect(_trim, findsNothing);
    expect(_notice, findsNothing);
    expect(
      panel.requests.where(
        (r) => r.method == 'POST' && r.url.path.endsWith('/season'),
      ),
      isEmpty,
    );

    await _openHub(tester);
    expect(find.byKey(const Key('season-everyone')), findsNothing);
    await tester.tap(find.byKey(const Key('season-mine')));
    await tester.pumpAndSettle();
    expect(_trim, findsOneWidget);

    // next year's is asked about again
    panel.season = christmas(until: '2027-12-28');
    await _poll(tester);
    expect(find.text('Seasonal look: Christmas'), findsOneWidget);
    await tester.tapAt(const Offset(5, 5));
    await tester.pumpAndSettle();
    expect(_notice, findsOneWidget);
  });

  testWidgets('who may turns it off for everyone, and on again', (
    tester,
  ) async {
    final panel = seasonPanel(christmas());
    await pumpApp(tester, panel);
    await signIn(tester);
    await tester.tap(find.text('Turn off for everyone'));
    await tester.pumpAndSettle();
    expect(panel.season!['off'], isTrue);
    expect(_trim, findsNothing);
    expect(_notice, findsNothing);

    await _openHub(tester);
    await tester.tap(find.byKey(const Key('season-everyone')));
    await tester.pumpAndSettle();
    expect(panel.season!['off'], isFalse);
    expect(_trim, findsOneWidget);
  });

  testWidgets('a failure to turn it off is told and changes nothing', (
    tester,
  ) async {
    final panel = seasonPanel(christmas());
    panel.extraRoutes['POST /season'] = (_) => throw Exception('offline');
    await pumpApp(tester, panel);
    await signIn(tester);
    await tester.tap(find.text('Turn off for everyone'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('Could not reach the server'), findsOneWidget);
    expect(_trim, findsOneWidget);
  });

  testWidgets('somebody else\'s switch-off holds here, without a card', (
    tester,
  ) async {
    await pumpApp(tester, seasonPanel(christmas(off: true, canTurnOff: false)));
    await signIn(tester);
    expect(_trim, findsNothing);
    expect(_notice, findsNothing);
    await _openHub(tester);
    expect(find.textContaining('Seasonal look'), findsNothing);
  });

  testWidgets('a phone has it on the page and in the drawer', (tester) async {
    await pumpApp(tester, seasonPanel(christmas()), size: const Size(390, 800));
    await signIn(tester);
    expect(tester.takeException(), isNull); // the message fits
    expect(_trim, findsOneWidget);
    expect(_backdrop, findsOneWidget);
    await tester.tap(find.byTooltip('Menu'));
    await tester.pumpAndSettle();
    expect(_backdrop, findsNWidgets(2));
  });

  testWidgets('it comes to rest, and stands still when asked to', (
    tester,
  ) async {
    final api = seasonPanel(christmas()).api();
    final season = SeasonController(api)..useSchema(christmas());
    addTearDown(season.dispose);
    Widget app(bool still) => MaterialApp(
      home: MediaQuery(
        data: MediaQueryData(disableAnimations: still),
        child: SeasonBackdrop(season: season, child: const Text('page')),
      ),
    );
    await tester.pumpWidget(app(false));
    await tester.pump();
    await tester.pump();
    expect(tester.binding.hasScheduledFrame, isTrue);
    await tester.pumpAndSettle(const Duration(seconds: 1));
    expect(tester.binding.hasScheduledFrame, isFalse);

    await tester.pumpWidget(const SizedBox());
    await tester.pumpWidget(app(true));
    await tester.pump();
    expect(_backdrop, findsOneWidget);
    expect(tester.binding.hasScheduledFrame, isFalse);
  });

  testWidgets('every effect and trim can be drawn, unknown ones draw nothing', (
    tester,
  ) async {
    for (final effect in [...SeasonPainter.effects, 'lasers']) {
      for (final size in const [Size(1200, 700), Size(3, 3)]) {
        final recorder = Recording();
        SeasonPainter(
          season: AdminSeason(key: 'x', effect: effect),
          clock: ValueNotifier<double>(12),
          ground: Colors.white,
        ).paint(recorder.canvas, size);
      }
    }
    for (final trim in SeasonTrimPainter.trims) {
      SeasonTrimPainter(
        season: AdminSeason(key: 'x', trim: trim, colors: const [Colors.red]),
        clock: ValueNotifier<double>(3),
        dark: true,
      ).paint(Recording().canvas, const Size(900, 22));
    }
    final season = SeasonController(seasonPanel().api())
      ..useSchema({'key': 'x', 'effect': 'lasers', 'trim': 'ropes'});
    addTearDown(season.dispose);
    await tester.pumpWidget(
      MaterialApp(
        home: Column(
          children: [
            SeasonTrim(season: season),
            Expanded(
              child: SeasonBackdrop(season: season, child: const Text('page')),
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(season.worn, isNotNull);
    expect(_trim, findsNothing);
    expect(_backdrop, findsNothing);
  });
}
