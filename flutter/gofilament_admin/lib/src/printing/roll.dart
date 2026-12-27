import 'dart:convert';

/// How a line of a [PrintRoll] looks.
class RollStyle {
  const RollStyle({
    this.align = 'left',
    this.bold = false,
    this.size = 1,
    this.invert = false,
    this.strike = false,
  });

  /// `left`, `center` or `right`.
  final String align;
  final bool bold;

  /// 1, 2 (large) or 3 (huge).
  final int size;

  /// White on a black bar.
  final bool invert;

  /// Crossed out.
  final bool strike;
}

/// A receipt built in the app, for what must print without a server. The Dart
/// side of golaravel's `pkg/printing`: [html] is the page for the browser's
/// print dialog, and it holds the [documents] TraySpool prints without one.
///
/// ```dart
/// final roll = PrintRoll(80, title: 'INV-7')
///   ..text('Corner Shop', const RollStyle(align: 'center', bold: true, size: 2))
///   ..divider()
///   ..pair('Total', '1,250.00', const RollStyle(bold: true));
/// await Printing.instance.printPage(roll.html);
/// ```
class PrintRoll {
  /// Paper [widthMM] wide: 58, or 80 for anything else.
  /// In a language written from right to left ([rtl]) the labels go on the
  /// right and the amounts on the left.
  PrintRoll(int widthMM, {this.title = '', this.locale = '', this.rtl = false})
    : widthMM = widthMM == 58 ? 58 : 80;

  final int widthMM;
  final String title;
  final String locale;
  final bool rtl;
  final List<List<Map<String, dynamic>>> _sheets = [[]];

  void _add(Map<String, dynamic> b, [RollStyle s = const RollStyle()]) =>
      _sheets.last.add({
        ...b,
        if (s.align != 'left') 'align': s.align,
        if (s.bold) 'bold': true,
        if (s.size > 1) 'size': s.size,
        if (s.invert) 'invert': true,
        if (s.strike) 'strike': true,
      });

  /// A paragraph; an empty one adds nothing.
  void text(String s, [RollStyle style = const RollStyle()]) {
    if (s.isNotEmpty) _add({'type': 'text', 'text': s}, style);
  }

  /// A paragraph set in from the left.
  void indent(String s, [RollStyle style = const RollStyle()]) {
    if (s.isNotEmpty) text('\u00a0\u00a0$s', style);
  }

  /// A label on the left and a value on the right.
  void pair(String label, String value,
          [RollStyle style = const RollStyle()]) =>
      _add({
        'type': 'row',
        'columns': [
          {'text': label, 'width': 3},
          {'text': value, 'width': 2, 'align': 'right'},
        ],
      }, style);

  void divider() => _add({'type': 'divider'});

  void space([int lines = 1]) => _add({'type': 'space', 'lines': lines});

  /// Cuts the paper and starts another receipt.
  void next() {
    if (_sheets.last.isNotEmpty) _sheets.add([]);
  }

  /// One TraySpool document for each receipt.
  List<Map<String, dynamic>> get documents => [
        for (final s in _sheets)
          if (s.isNotEmpty)
            {
              'version': '1',
              'rollMM': widthMM,
              'blocks': [
                for (final b in s) rtl ? _mirrored(b) : b,
                {'type': 'cut'},
              ],
            },
      ];

  static Map<String, dynamic> _mirrored(Map<String, dynamic> b) {
    String turn(Object? align) => switch (align) {
      'right' => 'left',
      'center' => 'center',
      _ => 'right',
    };
    return switch (b['type']) {
      'text' => {...b, 'align': turn(b['align'])},
      'row' => {
        ...b,
        'columns': [
          for (final c in (b['columns'] as List).reversed)
            {...c as Map<String, dynamic>, 'align': turn(c['align'])},
        ],
      },
      _ => b,
    };
  }

  /// The page for the browser's print dialog.
  String get html {
    final narrow = widthMM == 58;
    final out = StringBuffer(
        '<!doctype html><html${locale.isEmpty ? '' : ' lang="${_esc(locale)}"'}${rtl ? ' dir="rtl"' : ''}><head><meta charset="utf-8"><title>${_esc(title)}</title><style>\n'
        '@page { size: ${widthMM}mm 297mm; margin: 0 }\n'
        'body { margin: 0; color: #000; font: ${narrow ? 11 : 12}px/1.35 ui-monospace, Menlo, Consolas, monospace }\n'
        '.sheet { width: ${narrow ? 48 : 72}mm; margin: 0 4mm; padding: 4mm 0; break-after: page; page-break-after: always }\n'
        '$_css${rtl ? _rtlCss : ''}</style></head><body>');
    for (final s in _sheets) {
      if (s.isEmpty) continue;
      out.write('<div class="sheet" data-roll>');
      for (final b in s) {
        _block(out, b);
      }
      out.write('</div>');
    }
    // "<" cannot end the element the documents are in
    final docs = jsonEncode(documents).replaceAll('<', r'\u003c');
    out.write(
        '<script type="application/json" id="print-documents">$docs</script>'
        '${_fitScript.replaceAll('MM+1', '${widthMM + 1}').replaceAll('MMmm', '${widthMM}mm')}</body></html>');
    return out.toString();
  }

  static String _esc(String s) => const HtmlEscape().convert(s);

  static void _block(StringBuffer out, Map<String, dynamic> b) {
    final cls = [
      if (b['align'] != null) b['align'],
      if (b['bold'] == true) 'bold',
      if (b['size'] != null) 's${b['size']}',
      if (b['invert'] == true) 'invert',
      if (b['strike'] == true) 'strike',
    ];
    switch (b['type']) {
      case 'text':
        out.write(
            '<div class="${['text', ...cls].join(' ')}">${_esc(b['text'])}</div>');
      case 'row':
        out.write(cls.isEmpty ? '<table>' : '<table class="${cls.join(' ')}">');
        out.write(
            '<colgroup><col style="width:60%"><col style="width:40%"></colgroup><tr>');
        for (final c in b['columns'] as List) {
          out.write(
              '${c['align'] == 'right' ? '<td class="right">' : '<td>'}${_esc(c['text'])}</td>');
        }
        out.write('</tr></table>');
      case 'divider':
        out.write('<hr>');
      case 'space':
        out.write(
            '<div style="height:${((b['lines'] as int) * 1.35).toStringAsFixed(2)}em"></div>');
    }
  }

  static const _css =
      '.sheet:last-of-type { break-after: auto; page-break-after: auto }\n'
      '.text { white-space: pre-wrap; overflow-wrap: anywhere }\n'
      '.center { text-align: center } .right { text-align: right } .bold { font-weight: 700 }\n'
      '.s2 { font-size: 1.7em; line-height: 1.2 } .s3 { font-size: 2.5em; line-height: 1.15 }\n'
      '.invert { background: #000; color: #fff; print-color-adjust: exact; -webkit-print-color-adjust: exact }\n'
      '.strike { text-decoration: line-through }\n'
      'table { width: 100%; border-collapse: collapse; table-layout: fixed } '
      'td { vertical-align: top; padding: 1px 0; overflow-wrap: anywhere; white-space: pre-wrap }\n'
      'hr { border: 0; border-top: 1px dashed #000; margin: 6px 0 }\n';

  static const _rtlCss =
      '.text, td { unicode-bidi: plaintext; text-align: right } .center { text-align: center } .right { text-align: left }\n';

  // The page's length is the content's, which only the browser knows: the same
  // as RollScript in golaravel's pkg/printing, which says why.
  static const _fitScript = r'''
<script>(function () {
  function fit() {
    var px = 96 / 25.4, longest = 0, parts = document.querySelectorAll('[data-roll]');
    for (var i = 0; i < parts.length; i++) longest = Math.max(longest, parts[i].getBoundingClientRect().height);
    var length = Math.max(MM+1, Math.ceil(longest / px) + 2);
    var style = document.getElementById('roll') || document.head.appendChild(document.createElement('style'));
    style.id = 'roll';
    style.textContent = '@page { size: MMmm ' + length + 'mm; margin: 0 }';
  }
  if (document.readyState === 'complete') fit(); else window.addEventListener('load', fit);
  window.addEventListener('beforeprint', fit);
})();</script>''';
}
