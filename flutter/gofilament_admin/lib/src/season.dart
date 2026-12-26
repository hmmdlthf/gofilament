import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/scheduler.dart';

import 'api.dart';
import 'theme.dart';

/// How often an open panel asks whether it has a seasonal look.
Duration seasonPollInterval = const Duration(minutes: 5);

/// How long the decoration moves after it appears and after every change of
/// screen. Then it comes to rest, which spares the battery and old computers.
Duration seasonMotion = const Duration(seconds: 45);

/// A seasonal look (Go: `filament.Season`): a decoration on top of the
/// panel's theme for some days, such as snow at Christmas.
class AdminSeason {
  const AdminSeason({
    required this.key,
    this.name = '',
    this.description = '',
    this.effect = '',
    this.trim = '',
    this.colors = const [],
    this.until = '',
    this.off = false,
    this.canTurnOff = false,
  });

  /// Null for anything that isn't a season.
  static AdminSeason? from(Object? json) {
    if (json is! Map || '${json['key'] ?? ''}'.isEmpty) return null;
    final colors = json['colors'];
    return AdminSeason(
      key: '${json['key']}',
      name: '${json['name'] ?? ''}',
      description: '${json['description'] ?? ''}',
      effect: '${json['effect'] ?? ''}',
      trim: '${json['trim'] ?? ''}',
      colors: [
        if (colors is List)
          for (final c in colors)
            if (parseColor('$c') case final Color color) color,
      ],
      until: '${json['until'] ?? ''}',
      off: json['off'] == true,
      canTurnOff: json['can_turn_off'] == true,
    );
  }

  final String key, name, description;

  /// What drifts behind the page, and what hangs below the top bar. One this
  /// app doesn't know draws nothing.
  final String effect, trim;
  final List<Color> colors;

  /// The last day, `2026-12-28`.
  final String until;

  /// The account doesn't want it: nothing is drawn, for nobody.
  final bool off;

  /// The user may turn it off (and on) for the whole account.
  final bool canTurnOff;

  /// This look this year: what the user answered about it holds for no other.
  String get id => '$key@$until';
}

/// Which seasonal look the panel wears on this device: what the server says,
/// and what the user answered to it.
class SeasonController extends ChangeNotifier {
  SeasonController(this.api);

  final AdminApi api;

  static const _preference = 'season';

  /// The look the account was given, also when nobody wants to see it.
  AdminSeason? get given => _given;
  AdminSeason? _given;

  /// The device's last answer: `<id>=show` or `<id>=hide`. Null until read.
  String? _answer;

  /// The look came while the user was working: it waits for "Show it".
  bool _waits = false;
  bool _disposed = false;

  bool get hidden => _answer == '${_given?.id}=hide';

  /// The look to draw now.
  AdminSeason? get worn {
    final s = _given;
    return s == null || s.off || _answer == null || hidden || _waits ? null : s;
  }

  /// The look to tell the user about: one they haven't answered yet.
  AdminSeason? get news {
    final s = _given;
    return s == null ||
            s.off ||
            _answer == null ||
            _answer!.startsWith('${s.id}=')
        ? null
        : s;
  }

  /// Whether [news] is not drawn yet.
  bool get waits => _waits;

  /// The schema's `season`: the panel is being drawn anyway, so the look
  /// shows at once.
  void useSchema(Object? json) => _use(AdminSeason.from(json), waits: false);

  void _use(AdminSeason? next, {required bool waits}) {
    if (_disposed) return;
    if (next?.id != _given?.id) _waits = waits && next != null;
    _given = next;
    if (_answer == null) unawaited(_readAnswer());
    notifyListeners();
  }

  Future<void> _readAnswer() async {
    String? saved;
    try {
      saved = await api.readPreference(_preference);
    } catch (_) {}
    if (_disposed || _answer != null) return;
    _answer = saved ?? '';
    if (_answer!.startsWith('${_given?.id}=')) _waits = false;
    notifyListeners();
  }

  /// Asks the server again. Offline, the look stays as it is.
  Future<void> refresh() async {
    try {
      final next = AdminSeason.from(await api.season());
      final answered =
          next != null && (_answer?.startsWith('${next.id}=') ?? false);
      _use(next, waits: !answered);
    } catch (_) {}
  }

  /// Shows or hides the look on this device.
  void show(bool visible) {
    final s = _given;
    if (s == null) return;
    _waits = false;
    _answer = '${s.id}=${visible ? 'show' : 'hide'}';
    api.writePreference(_preference, _answer!).catchError((_) {});
    notifyListeners();
  }

  /// Turns the look off, or on again, for everybody in the account.
  Future<void> turnOff(bool off) async {
    final s = _given;
    if (s == null) return;
    final next = AdminSeason.from(await api.turnOffSeason(s.key, off));
    if (!off) show(true);
    _use(next, waits: false);
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}

/// Draws [season]'s effect behind [child]. The decoration never covers the
/// child nor takes a tap.
class SeasonBackdrop extends StatelessWidget {
  const SeasonBackdrop({
    super.key,
    required this.season,
    required this.child,
    this.ground,
    this.scene,
    this.seed = 1,
  });

  final SeasonController season;
  final Widget child;

  /// The colour behind it (null: the page's), which decides whether snow is
  /// white or blue-grey.
  final Color? ground;

  /// What the page shows: another value sets things moving again.
  final Object? scene;
  final int seed;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: season,
    // the child keeps its place in the tree, and so its state
    child: KeyedSubtree(key: const ValueKey('content'), child: child),
    builder: (context, child) {
      final worn = season.worn;
      return Stack(
        fit: StackFit.expand,
        children: [
          if (worn != null && SeasonPainter.effects.contains(worn.effect))
            _Moving(
              key: const ValueKey('season-backdrop'),
              scene: (worn.id, scene),
              painter: (clock) => SeasonPainter(
                season: worn,
                clock: clock,
                seed: seed,
                ground: ground ?? Theme.of(context).scaffoldBackgroundColor,
              ),
            ),
          child!,
        ],
      );
    },
  );
}

/// What [season] hangs below the top bar. It takes its own height, so it
/// covers nothing.
class SeasonTrim extends StatelessWidget {
  const SeasonTrim({super.key, required this.season, this.scene});

  final SeasonController season;
  final Object? scene;

  static const height = 22.0;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: season,
    builder: (context, _) {
      final worn = season.worn;
      if (worn == null || !SeasonTrimPainter.trims.contains(worn.trim)) {
        return const SizedBox.shrink();
      }
      return SizedBox(
        key: const Key('season-trim'),
        height: height,
        width: double.infinity,
        child: _Moving(
          scene: (worn.id, scene),
          painter: (clock) => SeasonTrimPainter(
            season: worn,
            clock: clock,
            dark: Theme.of(context).brightness == Brightness.dark,
          ),
        ),
      );
    },
  );
}

/// A painting whose clock runs for [seasonMotion] after it appears and after
/// [scene] changes, starting and stopping softly. It stands still when the
/// device asks for less motion.
class _Moving extends StatefulWidget {
  const _Moving({super.key, required this.painter, this.scene});

  final CustomPainter Function(ValueListenable<double> clock) painter;
  final Object? scene;

  @override
  State<_Moving> createState() => _MovingState();
}

class _MovingState extends State<_Moving> with SingleTickerProviderStateMixin {
  /// Seconds the decoration has moved.
  final _clock = ValueNotifier<double>(0);
  late final Ticker _ticker = createTicker(_tick);
  Duration _last = Duration.zero, _drawn = Duration.zero;
  double _pending = 0;

  static const _frame = Duration(milliseconds: 33);

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _start();
  }

  @override
  void didUpdateWidget(_Moving old) {
    super.didUpdateWidget(old);
    if (old.scene != widget.scene) _start();
  }

  void _start() {
    _ticker.stop();
    if (MediaQuery.disableAnimationsOf(context)) return;
    _last = _drawn = Duration.zero;
    _ticker.start();
  }

  void _tick(Duration now) {
    final left = (seasonMotion - now).inMilliseconds / 1000;
    final speed = math.min(now.inMilliseconds / 1000, left / 4).clamp(0.0, 1.0);
    _pending += (now - _last).inMicroseconds / 1e6 * speed;
    _last = now;
    if (left <= 0) _ticker.stop();
    if (left > 0 && now - _drawn < _frame) return; // 30 pictures a second
    _drawn = now;
    _clock.value += _pending;
    _pending = 0;
  }

  @override
  void dispose() {
    _ticker.dispose();
    _clock.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => IgnorePointer(
    child: ExcludeSemantics(
      child: RepaintBoundary(
        child: CustomPaint(
          size: Size.infinite,
          painter: widget.painter(_clock),
        ),
      ),
    ),
  );
}

/// The things that drift behind the page.
class SeasonPainter extends CustomPainter {
  SeasonPainter({
    required this.season,
    required this.clock,
    required this.ground,
    this.seed = 1,
  }) : super(repaint: clock);

  final AdminSeason season;
  final ValueListenable<double> clock;
  final Color ground;
  final int seed;

  static const effects = [
    'snow',
    'confetti',
    'lanterns',
    'stars',
    'sparks',
    'hearts',
  ];

  bool get _dark => ground.computeLuminance() < 0.3;

  @override
  void paint(Canvas canvas, Size size) {
    if (size.isEmpty) return;
    canvas.clipRect(Offset.zero & size);
    if (season.effect == 'snow') _drift(canvas, size);
    final random = math.Random(seed);
    // one thing for every so many square pixels
    final room = switch (season.effect) {
      'snow' => 7500,
      'confetti' => 20000,
      'lanterns' => 60000,
      _ => 24000,
    };
    final count = (size.width * size.height / room).round().clamp(5, 140);
    for (var i = 0; i < count; i++) {
      _one(canvas, size, _Thing(random), i);
    }
  }

  Color _color(int i, double alpha) {
    final colors = season.colors;
    final color = colors.isEmpty ? Colors.amber : colors[i % colors.length];
    return color.withValues(alpha: alpha);
  }

  void _one(Canvas canvas, Size size, _Thing t, int i) {
    final now = clock.value;
    final strong = _dark ? 1.0 : 0.8;
    // where it is on its way, 0 to 1, over and over
    double way(double seconds) =>
        (t.y + now / (seconds * (0.7 + 0.6 * t.a))) % 1;
    final sway = math.sin(now * (0.4 + t.a * 0.5) + t.b * 6.3);
    final paint = Paint();
    switch (season.effect) {
      case 'snow':
        final r = 1.4 + 3.2 * t.a * t.a;
        final at = Offset(
          t.x * size.width + sway * 14,
          way(26) * (size.height + 20) - 10,
        );
        final color = _dark
            ? Colors.white.withValues(alpha: 0.25 + 0.4 * t.b)
            : const Color(0xFF7FA6CF).withValues(alpha: 0.3 + 0.3 * t.b);
        if (r > 3.1) {
          _flake(
            canvas,
            at,
            r * 2,
            now * 0.2 * (t.b - 0.5) + t.b * 6,
            color.withValues(alpha: color.a * 0.8),
          );
        } else {
          canvas.drawCircle(at, r, paint..color = color);
        }
      case 'confetti':
        canvas.save();
        canvas.translate(
          t.x * size.width + sway * 18,
          way(20) * (size.height + 20) - 10,
        );
        canvas.rotate(t.b * 6.3 + now * (t.a - 0.5) * 2);
        // turning over in the air
        canvas.scale(1, 0.35 + 0.65 * math.cos(now * 1.4 + t.a * 6.3).abs());
        canvas.drawRRect(
          RRect.fromRectAndRadius(
            Rect.fromCenter(center: Offset.zero, width: 5 + 4 * t.b, height: 9),
            const Radius.circular(1.5),
          ),
          paint..color = _color(i, 0.45 * strong),
        );
        canvas.restore();
      case 'lanterns':
        final at = Offset(
          t.x * size.width + sway * 10,
          size.height + 30 - way(70) * (size.height + 60),
        );
        _lantern(canvas, at, 9 + 7 * t.a, _color(i, 0.42 * strong));
      case 'stars':
        final at = Offset(t.x * size.width, t.y * size.height);
        final light = 0.5 + 0.5 * math.sin(now * (0.6 + t.a) + t.b * 6.3);
        _star(
          canvas,
          at,
          3 + 5 * t.a,
          _color(i, (0.15 + 0.45 * light) * strong),
        );
      case 'sparks':
        final up = way(12);
        final at = Offset(
          t.x * size.width + sway * 12 * up,
          size.height + 8 - up * size.height * (0.35 + 0.45 * t.b),
        );
        final light = (1 - up) * strong;
        canvas.drawCircle(
          at,
          5 + 3 * t.a,
          paint..color = _color(i, 0.16 * light),
        );
        canvas.drawCircle(
          at,
          1.5 + 1.4 * t.a,
          paint..color = _color(i, 0.8 * light),
        );
      case 'hearts':
        final up = way(34);
        final at = Offset(
          t.x * size.width + sway * 14,
          size.height + 20 - up * (size.height + 40),
        );
        _heart(canvas, at, 7 + 8 * t.a, _color(i, 0.34 * strong));
    }
  }

  /// Snow that settled along the bottom.
  void _drift(Canvas canvas, Size size) {
    for (final (height, wave, alpha) in [
      (38.0, 310.0, 0.55),
      (22.0, 190.0, 0.9),
    ]) {
      final path = Path()..moveTo(0, size.height);
      for (var x = 0.0; x <= size.width + 8; x += 8) {
        final hill =
            0.62 +
            0.25 * math.sin((x + seed * 90) / wave * 6.28) +
            0.13 * math.sin(x / (wave * 0.37) * 6.28);
        path.lineTo(x, size.height - height * hill);
      }
      path
        ..lineTo(size.width + 8, size.height)
        ..close();
      canvas.drawPath(
        path,
        Paint()
          ..color = (_dark ? const Color(0xFFDCE8F5) : const Color(0xFFD9E6F3))
              .withValues(alpha: _dark ? alpha * 0.22 : alpha),
      );
    }
  }

  @override
  bool shouldRepaint(SeasonPainter old) =>
      old.season.id != season.id ||
      old.ground != ground ||
      old.seed != seed ||
      old.clock != clock;
}

/// The random numbers of one thing. Drawn in a fixed order, so a thing keeps
/// its place in every picture.
class _Thing {
  _Thing(math.Random random)
    : x = random.nextDouble(),
      y = random.nextDouble(),
      a = random.nextDouble(),
      b = random.nextDouble();

  final double x, y, a, b;
}

/// A string along the top with things hanging from it.
class SeasonTrimPainter extends CustomPainter {
  SeasonTrimPainter({
    required this.season,
    required this.clock,
    required this.dark,
  }) : super(repaint: clock);

  final AdminSeason season;
  final ValueListenable<double> clock;
  final bool dark;

  static const trims = [
    'lights',
    'bunting',
    'lanterns',
    'stars',
    'lamps',
    'hearts',
  ];

  @override
  void paint(Canvas canvas, Size size) {
    if (size.isEmpty) return;
    canvas.clipRect(Offset.zero & size);
    final flags = season.trim == 'bunting';
    // whole bows, so both ends are at the bar
    final bows = math.max(1, (size.width / 132).round());
    final bow = size.width / bows;
    double sag(double x) {
      final t = (x % bow) / bow;
      return 1 + 4 * 6 * t * (1 - t);
    }

    final cord = Path()..moveTo(0, sag(0));
    for (var x = 6.0; x < size.width + 6; x += 6) {
      cord.lineTo(x, sag(x));
    }
    canvas.drawPath(
      cord,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1.2
        ..color = dark ? const Color(0x99CBD5E1) : const Color(0x99475569),
    );

    final each = flags ? 5 : 4;
    final step = bow / each;
    for (var i = 0; i < bows * each; i++) {
      final at = Offset((i + 0.5) * step, 0);
      _hang(canvas, at.translate(0, sag(at.dx)), i);
    }
  }

  void _hang(Canvas canvas, Offset at, int i) {
    final colors = season.colors;
    final color = colors.isEmpty ? Colors.amber : colors[i % colors.length];
    // each has its own rhythm
    final light = 0.5 + 0.5 * math.sin(clock.value * 1.6 + i * 2.4);
    final paint = Paint()..color = color;
    switch (season.trim) {
      case 'lights':
        final bulb = at.translate(0, 6);
        canvas.drawCircle(
          bulb,
          5 + 3 * light,
          Paint()..color = color.withValues(alpha: 0.12 + 0.16 * light),
        );
        canvas.drawRect(
          Rect.fromCenter(center: at.translate(0, 1), width: 3, height: 3),
          Paint()
            ..color = dark ? const Color(0xFFCBD5E1) : const Color(0xFF475569),
        );
        canvas.drawOval(
          Rect.fromCenter(center: bulb, width: 6, height: 8.5),
          paint..color = Color.lerp(color, Colors.white, 0.25 * light)!,
        );
      case 'bunting':
        canvas.drawPath(
          Path()
            ..moveTo(at.dx - 7, at.dy)
            ..lineTo(at.dx + 7, at.dy)
            ..lineTo(at.dx, at.dy + 13)
            ..close(),
          paint,
        );
      case 'lanterns':
        _lantern(
          canvas,
          at.translate(0, 6),
          5,
          Color.lerp(color, Colors.white, 0.15 * light)!,
        );
      case 'stars':
        if (i % 4 == 2) {
          _crescent(canvas, at.translate(0, 7), 6, paint);
        } else {
          _star(
            canvas,
            at.translate(0, 6),
            5 + light,
            color.withValues(alpha: 0.7 + 0.3 * light),
          );
        }
      case 'lamps':
        _lamp(canvas, at.translate(0, 10), color, light);
      case 'hearts':
        _heart(canvas, at.translate(0, 6.5), 9, color);
    }
  }

  @override
  bool shouldRepaint(SeasonTrimPainter old) =>
      old.season.id != season.id || old.dark != dark || old.clock != clock;
}

/// A snowflake of six arms.
void _flake(Canvas canvas, Offset at, double r, double turn, Color color) {
  final paint = Paint()
    ..color = color
    ..strokeWidth = 1.1
    ..strokeCap = StrokeCap.round;
  for (var i = 0; i < 6; i++) {
    final a = turn + i * math.pi / 3;
    final arm = Offset(math.cos(a), math.sin(a));
    canvas.drawLine(at, at + arm * r, paint);
    for (final side in [-0.6, 0.6]) {
      canvas.drawLine(
        at + arm * r * 0.55,
        at +
            arm * r * 0.55 +
            Offset(math.cos(a + side), math.sin(a + side)) * r * 0.35,
        paint,
      );
    }
  }
}

/// A star of four long points.
void _star(Canvas canvas, Offset at, double r, Color color) {
  final path = Path();
  for (var i = 0; i < 8; i++) {
    final a = i * math.pi / 4 - math.pi / 2;
    final p = at + Offset(math.cos(a), math.sin(a)) * (i.isEven ? r : r * 0.32);
    i == 0 ? path.moveTo(p.dx, p.dy) : path.lineTo(p.dx, p.dy);
  }
  canvas.drawPath(path..close(), Paint()..color = color);
}

void _crescent(Canvas canvas, Offset at, double r, Paint paint) {
  canvas.drawPath(
    Path.combine(
      PathOperation.difference,
      Path()..addOval(Rect.fromCircle(center: at, radius: r)),
      Path()..addOval(
        Rect.fromCircle(
          center: at.translate(r * 0.45, -r * 0.2),
          radius: r * 0.82,
        ),
      ),
    ),
    paint,
  );
}

/// A paper lantern with eight sides, as at Vesak, and its tails.
void _lantern(Canvas canvas, Offset at, double r, Color color) {
  final body = Path()
    ..moveTo(at.dx - r * 0.45, at.dy - r)
    ..lineTo(at.dx + r * 0.45, at.dy - r)
    ..lineTo(at.dx + r, at.dy - r * 0.4)
    ..lineTo(at.dx + r, at.dy + r * 0.4)
    ..lineTo(at.dx + r * 0.45, at.dy + r)
    ..lineTo(at.dx - r * 0.45, at.dy + r)
    ..lineTo(at.dx - r, at.dy + r * 0.4)
    ..lineTo(at.dx - r, at.dy - r * 0.4)
    ..close();
  canvas.drawPath(body, Paint()..color = color);
  canvas.drawCircle(
    at,
    r * 0.5,
    Paint()..color = Colors.white.withValues(alpha: 0.45 * color.a),
  );
  final tail = Paint()
    ..color = color
    ..strokeWidth = math.max(1, r * 0.16);
  for (final x in [-0.4, 0.0, 0.4]) {
    canvas.drawLine(
      at.translate(r * x, r),
      at.translate(r * x * 1.3, r * 1.9),
      tail,
    );
  }
}

/// A clay oil lamp with its flame.
void _lamp(Canvas canvas, Offset at, Color color, double light) {
  canvas.drawCircle(
    at.translate(0, -4),
    5 + 2 * light,
    Paint()
      ..color = const Color(0xFFFBBF24).withValues(alpha: 0.15 + 0.15 * light),
  );
  canvas.drawPath(
    Path()
      ..moveTo(at.dx, at.dy - 9 - light)
      ..quadraticBezierTo(at.dx + 4, at.dy - 3, at.dx, at.dy - 1)
      ..quadraticBezierTo(at.dx - 4, at.dy - 3, at.dx, at.dy - 9 - light),
    Paint()..color = const Color(0xFFFBBF24),
  );
  canvas.drawPath(
    Path()
      ..moveTo(at.dx - 7, at.dy - 1)
      ..lineTo(at.dx + 7, at.dy - 1)
      ..quadraticBezierTo(at.dx + 4, at.dy + 5, at.dx, at.dy + 5)
      ..quadraticBezierTo(at.dx - 4, at.dy + 5, at.dx - 7, at.dy - 1),
    Paint()..color = color,
  );
}

/// A heart [r] wide.
void _heart(Canvas canvas, Offset at, double r, Color color) {
  final x = at.dx, y = at.dy;
  canvas.drawPath(
    Path()
      ..moveTo(x, y + r * 0.5)
      ..cubicTo(
        x - r * 0.85,
        y - r * 0.1,
        x - r * 0.45,
        y - r * 0.75,
        x,
        y - r * 0.25,
      )
      ..cubicTo(
        x + r * 0.45,
        y - r * 0.75,
        x + r * 0.85,
        y - r * 0.1,
        x,
        y + r * 0.5,
      ),
    Paint()..color = color,
  );
}
