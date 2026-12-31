import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Plays TraySpool.
class FakeBridge {
  final sent = <Map<String, dynamic>>[];
  int connections = 0;
  bool running = true;

  /// Answers a print; null leaves it waiting, 'drop' ends the connection.
  String? Function(Map<String, dynamic> job) onPrint = (_) => 'done';
  List<Map<String, dynamic>> printers = [
    {'name': 'Till', 'suggestModel': 'epson-tm-t20iii'},
    {'name': 'Office', 'default': true},
  ];

  List<Map<String, dynamic>> get jobs =>
      [for (final m in sent) if (m['type'] == 'print') m];

  Future<PrintLink> open() async {
    if (!running) throw 'refused';
    connections++;
    final out = StreamController<String>();
    void say(Map<String, dynamic> m) {
      if (!out.isClosed) out.add(jsonEncode(m));
    }

    say({
      'type': 'hello',
      'version': '1',
      'features': ['models', 'labels', 'preview', 'styles'],
    });
    return PrintLink(
      messages: out.stream,
      close: out.close,
      send: (raw) {
        final m = jsonDecode(raw) as Map<String, dynamic>;
        sent.add(m);
        switch (m['type']) {
          case 'printers.list':
            say({'type': 'printers', 'printers': printers});
          case 'models.list':
            say({
              'type': 'models',
              'models': [
                {
                  'id': 'epson-tm-t20iii',
                  'vendor': 'Epson',
                  'name': 'TM-T20III',
                  'kind': 'receipt',
                  'dpi': 203,
                  'rolls': {'58': 420, '80': 576},
                },
                {
                  'id': 'tsc-te200',
                  'vendor': 'TSC',
                  'name': 'TE200',
                  'kind': 'label',
                  'dpi': 203,
                  'dots': 864,
                },
              ],
            });
          case 'printer.setup':
            if (m['model'] == 'tsc-te200') {
              return say({
                'type': 'error',
                'code': 'setup_error',
                'message': 'it is not a label printer',
              });
            }
            printers = [
              {
                'name': m['name'],
                'receipt': true,
                'model': m['model'],
                'rollMM': m['rollMM'],
                'roles': m['roles'],
              },
              printers.last,
            ];
            say({'type': 'printers', 'printers': printers});
          case 'preview':
            say({
              'type': 'preview',
              'id': m['id'],
              'sheets': [
                {
                  'png':
                      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
                  'widthMM': 80,
                  'heightMM': 100,
                },
              ],
            });
          case 'print':
            final answer = onPrint(m);
            if (answer == 'drop') {
              out.close();
            } else if (answer != null) {
              say({'type': 'job.status', 'id': m['id'], 'state': 'queued'});
              say({
                'type': 'job.status',
                'id': m['id'],
                'state': answer == 'done' ? 'done' : 'failed',
                if (answer != 'done') 'error': answer,
              });
            }
        }
      },
    );
  }
}

void main() {
  late FakeBridge bridge;
  late List<String> dialogs;
  late Printing printing;

  void start([Map<String, Object> prefs = const {'print.trayspool': true}]) {
    SharedPreferences.setMockInitialValues(prefs);
    bridge = FakeBridge();
    dialogs = [];
    printing = Printing(
        open: bridge.open,
        dialog: (html) async {
          dialogs.add(html);
          return true;
        });
  }

  setUp(start);

  final page = (PrintRoll(58, title: 'A <1>')
        ..text('Shop & "Co" </script>', const RollStyle(bold: true, size: 2))
        ..pair('Total', '10.00')
        ..next()
        ..next()
        ..text('Second', const RollStyle(align: 'center')))
      .html;

  test('a roll is a page and documents', () {
    expect(page, contains('<title>A &lt;1&gt;</title>'));
    expect(page, contains('size: 58mm 297mm'));
    expect(page, contains("Math.max(59,"));
    expect(page, contains("'@page { size: 58mm '"));
    expect('class="sheet" data-roll'.allMatches(page).length, 2);
    final docs = Printing.documentsOf(page);
    expect(docs, hasLength(2));
    expect(docs[0]['rollMM'], 58);
    expect(docs[0]['blocks'][0],
        {'type': 'text', 'text': 'Shop & "Co" </script>', 'bold': true, 'size': 2});
    expect((docs[1]['blocks'] as List).last, {'type': 'cut'});
    expect(Printing.documentsOf('<p>another page</p>'), isEmpty);
  });

  test('a device that does not use TraySpool gets the dialog, unasked',
      () async {
    start({});
    expect(await printing.printPage(page), PrintWay.dialog);
    expect(bridge.connections, 0);
    expect(dialogs, [page]);
  });

  test('prints each receipt once, on the printer of its role', () async {
    expect(await printing.printPage(page, role: 'kitchen'), PrintWay.printed);
    expect(await printing.printPage(page, openDrawer: true), PrintWay.printed);
    expect(dialogs, isEmpty);
    expect(bridge.connections, 1); // stays open
    final j = bridge.jobs;
    expect([for (final x in j) x['printer']['role']],
        ['kitchen', 'kitchen', 'receipt', 'receipt']);
    expect({for (final x in j) x['id']}, hasLength(4));
    bool drawer(Map<String, dynamic> x) =>
        (x['data']['blocks'] as List).any((b) => b['type'] == 'drawer');
    expect([for (final x in j) drawer(x)], [false, false, true, false]);
    await printing.setOpensDrawer(false);
    await printing.printPage(page, openDrawer: true);
    expect(drawer(bridge.jobs[4]), isFalse);
  });

  test('shows the dialog when TraySpool is not running', () async {
    bridge.running = false;
    expect(await printing.printPage(page), PrintWay.dialog);
    bridge.running = true; // started later
    expect(await printing.printPage(page), PrintWay.printed);
  });

  test('a page with nothing for TraySpool goes to the dialog', () async {
    expect(await printing.printPage('<p>A4</p>'), PrintWay.dialog);
    expect(bridge.jobs, isEmpty);
  });

  test('says why the printer refused, without a second print', () async {
    bridge.onPrint = (_) => 'printer "Till" is offline';
    await expectLater(
        printing.printPage(page),
        throwsA(isA<PrintException>().having(
            (e) => e.message, 'message', 'Printer "Till" is offline')));
    expect(dialogs, isEmpty);
  });

  test('a lost connection sends the same jobs again, never the dialog',
      () async {
    var drop = true;
    bridge.onPrint = (_) {
      if (!drop) return 'done';
      drop = false;
      return 'drop';
    };
    expect(await printing.printPage(page), PrintWay.printed);
    expect(bridge.connections, 2);
    expect({for (final x in bridge.jobs) x['id']}, hasLength(2));

    bridge.onPrint = (_) {
      bridge.running = false;
      return 'drop';
    };
    await expectLater(printing.printPage(page), throwsA(isA<PrintException>()));
    expect(dialogs, isEmpty);
  });

  testWidgets('a logo goes along as a picture; a broken one is left out',
      (tester) async {
    const png =
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==';
    String withLogo(String src) =>
        '<script type="application/json" id="print-documents">${jsonEncode([
          {
            'version': '1',
            'blocks': [
              {'type': 'image', 'src': src, 'maxHeightMM': 22},
              {'type': 'cut'},
            ],
          }
        ])}</script>';
    await tester.runAsync(() async {
      await printing.printPage(withLogo('data:image/png;base64,$png'));
      await printing.printPage(withLogo('data:image/png;base64,AAAA'));
    });
    final blocks = [
      for (final j in bridge.jobs) j['data']['blocks'] as List,
    ];
    expect(blocks[0][0]['image'], startsWith('iVBOR'));
    expect(blocks[0][0].containsKey('src'), isFalse);
    expect(blocks[1], [
      {'type': 'cut'},
    ]);
  });

  testWidgets('sets a printer up by its model', (tester) async {
    start({});
    tester.view.physicalSize = const Size(1000, 1600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
        MaterialApp(home: Scaffold(body: PrintersPage(printing: printing))));
    await tester.pumpAndSettle();
    bridge.running = false;
    await tester.tap(find.byKey(const Key('printers-connect')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('printers-error')), findsOneWidget);
    expect(await printing.isOn, isFalse);

    bridge.running = true;
    await tester.tap(find.byKey(const Key('printers-connect')));
    await tester.pumpAndSettle();
    expect(await printing.isOn, isTrue);
    expect(find.text('Looks like Epson TM-T20III'), findsOneWidget);

    await tester.tap(find.byKey(const Key('setup-Till')));
    await tester.pumpAndSettle();
    // the model it looks like is chosen, with its widest paper and a preview
    expect(find.text('80 × 100 mm'), findsOneWidget);
    await tester.tap(find.text('58 mm'));
    await tester.pumpAndSettle();
    expect(bridge.sent.last['type'], 'preview');
    expect(bridge.sent.last['rollMM'], 58);
    await tester.tap(find.byKey(const Key('printer-test')));
    await tester.pumpAndSettle();
    final setup = bridge.sent.firstWhere((m) => m['type'] == 'printer.setup');
    expect(setup, {
      'type': 'printer.setup',
      'name': 'Till',
      'model': 'epson-tm-t20iii',
      'rollMM': 58,
      'roles': ['kitchen', 'receipt'],
    });
    expect(bridge.jobs.single['printer'], {'name': 'Till'});
    expect(find.text('The test went to Till.'), findsOneWidget);

    // a refusal is shown
    await tester.tap(find.byKey(const Key('setup-Office')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('printer-model')), 'te200');
    await tester.pumpAndSettle();
    await tester.tap(find.text('TSC TE200').last);
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byKey(const Key('printer-save')));
    await tester.tap(find.byKey(const Key('printer-save')));
    await tester.pumpAndSettle();
    expect(find.text('It is not a label printer'), findsOneWidget);

    await tester.ensureVisible(find.byKey(const Key('printers-off')));
    await tester.tap(find.byKey(const Key('printers-off')));
    await tester.pumpAndSettle();
    expect(await printing.isOn, isFalse);
  });

  test('a roll in a right-to-left language turns around', () {
    final roll = PrintRoll(80, title: 'x', locale: 'ar', rtl: true)
      ..text('شكرا')
      ..pair('الإجمالي', '10.00');
    expect(roll.html, contains('<html lang="ar" dir="rtl">'));
    final blocks = roll.documents.single['blocks'] as List;
    expect(blocks[0]['align'], 'right');
    expect([for (final c in blocks[1]['columns']) c['text']],
        ['10.00', 'الإجمالي']);
    expect(blocks[1]['columns'][0]['align'], 'left');
  });

  test('a roll on a sheet prints through the dialog only', () {
    final paper = PrintPaper.fromJson(
        {'key': 'a5', 'label': 'A5', 'width_mm': 148, 'height_mm': 210})!;
    final sheet = PrintRoll(80, paper: paper)..text('Shop');
    // the same rule as golaravel's Paper.CSS
    expect(sheet.html, contains('@page { size: 148mm 210mm; margin: 11mm }'));
    expect(sheet.html, contains('max-width: 120mm'));
    expect(sheet.html, isNot(contains('<script')));
    expect(sheet.documents, isEmpty);

    final roll = PrintRoll(80,
        paper: PrintPaper.fromJson({'width_mm': 58, 'height_mm': 0}))
      ..text('Shop');
    expect(roll.widthMM, 58);
    expect(roll.documents, hasLength(1));
    expect(PrintPaper.fromJson({'width_mm': 0}), isNull);
    expect(PrintPaper.fromJson(null), isNull);
  });
}
