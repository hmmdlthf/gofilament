import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';

import 'components.dart';
import 'i18n.dart';

/// The strokes drawn on an [InkPad].
class InkController extends ChangeNotifier {
  final List<List<Offset>> _strokes = [];
  Size _size = Size.zero;

  bool get isEmpty => _strokes.isEmpty;

  void clear() {
    _strokes.clear();
    notifyListeners();
  }

  void _start(Offset at) {
    _strokes.add([at]);
    notifyListeners();
  }

  void _move(Offset at) {
    if (_strokes.isEmpty) return;
    _strokes.last.add(at);
    notifyListeners();
  }

  /// The drawing as a PNG in black on white, whatever the app's theme; null
  /// while nothing is drawn.
  Future<Uint8List?> png() async {
    if (isEmpty || _size.isEmpty) return null;
    final recorder = ui.PictureRecorder();
    final canvas = Canvas(recorder)..scale(2);
    canvas.drawRect(Offset.zero & _size, Paint()..color = Colors.white);
    _draw(canvas, _strokes, Colors.black);
    final image = await recorder.endRecording().toImage(
      (_size.width * 2).round(),
      (_size.height * 2).round(),
    );
    final data = await image.toByteData(format: ui.ImageByteFormat.png);
    image.dispose();
    return data?.buffer.asUint8List();
  }
}

void _draw(Canvas canvas, List<List<Offset>> strokes, Color color) {
  final line = Paint()
    ..color = color
    ..strokeWidth = 3
    ..strokeCap = StrokeCap.round
    ..strokeJoin = StrokeJoin.round
    ..style = PaintingStyle.stroke;
  for (final s in strokes) {
    if (s.length == 1) {
      canvas.drawCircle(s.first, 1.5, Paint()..color = color);
      continue;
    }
    final path = Path()..moveTo(s.first.dx, s.first.dy);
    for (final p in s.skip(1)) {
      path.lineTo(p.dx, p.dy);
    }
    canvas.drawPath(path, line);
  }
}

/// A box to sign in with a finger, a pen or the mouse.
class InkPad extends StatelessWidget {
  const InkPad({
    super.key,
    required this.controller,
    this.height = 180,
    this.enabled = true,
    this.onEnd,
  });

  final InkController controller;
  final double height;
  final bool enabled;

  /// Called after every stroke.
  final VoidCallback? onEnd;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      height: height,
      decoration: BoxDecoration(
        color: scheme.surface,
        border: Border.all(color: scheme.outline),
        borderRadius: BorderRadius.circular(8),
      ),
      clipBehavior: Clip.antiAlias,
      child: LayoutBuilder(
        builder: (context, box) {
          controller._size = box.biggest;
          final paint = CustomPaint(
            size: box.biggest,
            painter: _InkPainter(controller, scheme.onSurface),
          );
          if (!enabled) return paint;
          return RawGestureDetector(
            behavior: HitTestBehavior.opaque,
            gestures: {
              _InkGesture: GestureRecognizerFactoryWithHandlers<_InkGesture>(
                _InkGesture.new,
                (g) => g
                  ..dragStartBehavior = DragStartBehavior.down
                  ..onStart = ((d) => controller._start(d.localPosition))
                  ..onUpdate = ((d) => controller._move(d.localPosition))
                  ..onEnd = ((_) => onEnd?.call()),
              ),
            },
            child: paint,
          );
        },
      ),
    );
  }
}

/// Takes the finger at once, so that the page around the box doesn't scroll.
class _InkGesture extends PanGestureRecognizer {
  @override
  void addAllowedPointer(PointerDownEvent event) {
    super.addAllowedPointer(event);
    resolve(GestureDisposition.accepted);
  }
}

class _InkPainter extends CustomPainter {
  _InkPainter(this.controller, this.color) : super(repaint: controller);

  final InkController controller;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) =>
      _draw(canvas, controller._strokes, color);

  @override
  bool shouldRepaint(_InkPainter old) =>
      old.controller != controller || old.color != color;
}

/// The built-in component of `forms.Signature` in Go. Its value is a data:
/// URL of a PNG, or '' while nobody signed.
Widget signatureField(BuildContext context, AdminFieldContext field) =>
    _SignatureField(field: field);

class _SignatureField extends StatefulWidget {
  const _SignatureField({required this.field});

  final AdminFieldContext field;

  @override
  State<_SignatureField> createState() => _SignatureFieldState();
}

class _SignatureFieldState extends State<_SignatureField> {
  final _ink = InkController();

  @override
  void dispose() {
    _ink.dispose();
    super.dispose();
  }

  Future<void> _keep() async {
    final png = await _ink.png();
    if (!mounted) return;
    widget.field.onChanged(
      png == null ? '' : 'data:image/png;base64,${base64Encode(png)}',
    );
  }

  void _clear() {
    _ink.clear();
    widget.field.onChanged('');
  }

  @override
  Widget build(BuildContext context) {
    final f = widget.field;
    final theme = Theme.of(context);
    final value = f.value is String ? f.value as String : '';
    // a signature that came with the record is shown until it is cleared
    final saved = _ink.isEmpty && value.startsWith('data:image/png;base64,')
        ? base64Decode(value.substring(value.indexOf(',') + 1))
        : null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(f.label, style: theme.textTheme.bodyMedium),
        const SizedBox(height: 6),
        Semantics(
          label: f.label,
          hint: tr('Sign in the box with your finger, a pen or the mouse'),
          child: saved != null
              ? Container(
                  height: 180,
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: Colors.white,
                    border: Border.all(color: theme.colorScheme.outline),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Image.memory(saved, fit: BoxFit.contain),
                )
              : InkPad(
                  controller: _ink,
                  enabled: f.enabled,
                  onEnd: () => unawaited(_keep()),
                ),
        ),
        Row(
          children: [
            Expanded(
              child: Text(
                f.errorText ??
                    f.helperText ??
                    tr('Sign in the box with your finger, a pen or the mouse'),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: f.errorText != null
                      ? theme.colorScheme.error
                      : theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ),
            TextButton(
              onPressed: f.enabled && value.isNotEmpty ? _clear : null,
              child: Text(tr('Clear')),
            ),
          ],
        ),
      ],
    );
  }
}
