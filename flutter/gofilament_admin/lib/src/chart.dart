import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'i18n.dart';

import 'api.dart';
import 'controller.dart';
import 'dashboard_widgets.dart' show formatWidgetValue;
import 'theme.dart';

/// A chart widget of the dashboard (widgets.ChartWidget in Go): line and bar
/// charts for every dataset, pie / doughnut (and polar area, radar, drawn as
/// doughnut) for the first one. Period filters reload the data from
/// `/api/widgets/<id>/data`.
class AdminChartCard extends StatefulWidget {
  const AdminChartCard({super.key, required this.admin, required this.dto});

  final AdminController admin;
  final Map<String, dynamic> dto;

  @override
  State<AdminChartCard> createState() => _AdminChartCardState();
}

class _AdminChartCardState extends State<AdminChartCard> {
  late Map<String, dynamic> _data = _asMap(widget.dto['data']);
  late String _filter = '${widget.dto['default_filter'] ?? ''}';
  bool _loading = false;

  /// The label index (or slice) under the pointer; its values are shown
  /// under the heading.
  int? _selected;

  static Map<String, dynamic> _asMap(dynamic v) =>
      v is Map ? Map<String, dynamic>.from(v) : const {};

  /// The dashboard has loaded again, maybe for another choice above it. Its
  /// data is for the default period, so another one is asked for again.
  @override
  void didUpdateWidget(AdminChartCard old) {
    super.didUpdateWidget(old);
    if (identical(old.dto, widget.dto)) return;
    if (_filter == '${widget.dto['default_filter'] ?? ''}') {
      _asked++;
      _data = _asMap(widget.dto['data']);
      _selected = null;
      _loading = false;
    } else {
      _select(_filter);
    }
  }

  int _asked = 0;

  Future<void> _select(String filter) async {
    final asked = ++_asked;
    setState(() {
      _filter = filter;
      _loading = true;
    });
    try {
      final d =
          await widget.admin.api.get('/widgets/${widget.dto['id']}/data', {
        ...AdminApi.dashboardQuery(widget.admin.dashboardChoices),
        'filter': filter,
      });
      if (mounted && asked == _asked) {
        setState(() {
          _data = _asMap(d);
          _selected = null;
        });
      }
    } catch (_) {
      // keep the previous data
    } finally {
      if (mounted && asked == _asked) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final filters = widget.dto['filters'] is Map
        ? Map<String, dynamic>.from(widget.dto['filters'] as Map)
        : const <String, dynamic>{};
    final order = widget.dto['filter_order'] is List
        ? (widget.dto['filter_order'] as List)
            .map((e) => '$e')
            .where(filters.containsKey)
            .toList()
        : <String>[];
    final keys = order.isNotEmpty ? order : (filters.keys.toList()..sort());
    final type = '${widget.dto['chart_type'] ?? 'line'}';
    final format = '${widget.dto['value_format'] ?? ''}';
    final currency = '${widget.dto['currency'] ?? ''}';
    final description = '${widget.dto['description'] ?? ''}';
    final height = ((widget.dto['max_height'] as num?)?.toDouble() ?? 240)
        .clamp(160.0, 420.0);
    String fmt(double v) =>
        formatWidgetValue(v, format.isEmpty ? 'number' : format,
            currency: currency);
    final labels =
        (_data['labels'] is List ? _data['labels'] as List : const [])
            .map((e) => '$e')
            .toList();
    final datasets =
        (_data['datasets'] is List ? _data['datasets'] as List : const [])
            .whereType<Map>()
            .map((d) => _Dataset(
                  '${d['label'] ?? ''}',
                  (d['data'] is List ? d['data'] as List : const [])
                      .map((v) => v is num ? v.toDouble() : 0.0)
                      .toList(),
                  _color(d['borderColor']) ?? _color(d['backgroundColor']),
                  '${d['type'] ?? ''}',
                ))
            .toList();

    final sel = _selected;
    String? readout;
    if (sel != null && sel < labels.length) {
      if (_isRound(type)) {
        final vals = datasets.isEmpty ? <double>[] : datasets.first.values;
        final total = vals.fold<double>(0, (a, b) => a + (b > 0 ? b : 0));
        final v = sel < vals.length ? vals[sel] : 0.0;
        readout = '${labels[sel]}: ${fmt(v)}'
            '${total > 0 ? ' (${(v / total * 100).toStringAsFixed(1)}%)' : ''}';
      } else {
        readout = [
          labels[sel],
          for (final d in datasets)
            if (sel < d.values.length)
              '${d.label.isEmpty ? '' : '${d.label} '}${fmt(d.values[sel])}',
        ].join(' · ');
      }
    }

    return Card(
      key: Key('chart-${widget.dto['id']}'),
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(children: [
              Expanded(
                child: Text('${widget.dto['heading'] ?? ''}',
                    style: theme.textTheme.titleMedium
                        ?.copyWith(fontWeight: FontWeight.w600)),
              ),
              if (_loading)
                const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2)),
            ]),
            if (description.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 2),
                child: Text(description,
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
              ),
            if (keys.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Wrap(spacing: 6, children: [
                  for (final k in keys)
                    ChoiceChip(
                      key: Key('chart-filter-$k'),
                      label: Text('${filters[k]}'),
                      selected: _filter == k,
                      onSelected: (_) => _select(k),
                    ),
                ]),
              ),
            const SizedBox(height: 8),
            SizedBox(
              height: 18,
              child: readout == null
                  ? null
                  : Text(readout,
                      key: Key('chart-readout-${widget.dto['id']}'),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall
                          ?.copyWith(fontWeight: FontWeight.w600)),
            ),
            const SizedBox(height: 8),
            if (datasets.isEmpty || labels.isEmpty)
              Text(tr('No data yet.'),
                  style: TextStyle(color: theme.colorScheme.onSurfaceVariant))
            else
              SizedBox(
                height: height,
                child: LayoutBuilder(builder: (context, box) {
                  void pick(Offset p) {
                    final i = _ChartPainter.indexAt(
                        type, labels, datasets, Size(box.maxWidth, height), p);
                    if (i != _selected) setState(() => _selected = i);
                  }

                  return MouseRegion(
                    onHover: (e) => pick(e.localPosition),
                    onExit: (_) => setState(() => _selected = null),
                    child: GestureDetector(
                      key: Key('chart-canvas-${widget.dto['id']}'),
                      onTapDown: (d) => pick(d.localPosition),
                      onHorizontalDragUpdate: (d) => pick(d.localPosition),
                      child: CustomPaint(
                        size: Size.infinite,
                        painter: _ChartPainter(
                          type: type,
                          labels: labels,
                          datasets: datasets,
                          selected: _selected,
                          axisLabel: (v) => format == 'percent'
                              ? '${_ChartPainter.short(v)}%'
                              : _ChartPainter.short(v),
                          palette: [
                            theme.colorScheme.primary,
                            theme.colorScheme.tertiary,
                            theme.colorScheme.secondary,
                            Colors.orange,
                            Colors.teal,
                            Colors.pink,
                          ],
                          textStyle:
                              theme.textTheme.bodySmall ?? const TextStyle(),
                          grid: theme.dividerColor,
                        ),
                      ),
                    ),
                  );
                }),
              ),
            if (datasets.length > 1 || _isRound(type))
              Padding(
                padding: const EdgeInsets.only(top: 10),
                child: Wrap(spacing: 12, runSpacing: 4, children: [
                  for (var i = 0;
                      i < (_isRound(type) ? labels.length : datasets.length);
                      i++)
                    Row(mainAxisSize: MainAxisSize.min, children: [
                      Container(
                          width: 10,
                          height: 10,
                          color: _colorAt(theme, datasets, type, i)),
                      const SizedBox(width: 4),
                      Text(_isRound(type) ? labels[i] : datasets[i].label,
                          style: theme.textTheme.bodySmall),
                    ]),
                ]),
              ),
          ],
        ),
      ),
    );
  }

  Color _colorAt(ThemeData theme, List<_Dataset> ds, String type, int i) {
    final palette = [
      theme.colorScheme.primary,
      theme.colorScheme.tertiary,
      theme.colorScheme.secondary,
      Colors.orange,
      Colors.teal,
      Colors.pink,
    ];
    if (!_isRound(type) && ds[i].color != null) return ds[i].color!;
    return palette[i % palette.length];
  }
}

Color? _color(dynamic v) => v is String ? parseColor(v) : null;

bool _isRound(String type) =>
    const {'pie', 'doughnut', 'polarArea', 'radar'}.contains(type);

class _Dataset {
  _Dataset(this.label, this.values, this.color, [this.kind = '']);
  final String label;
  final List<double> values;
  final Color? color;

  /// "bar" or "line" to mix series on one chart; "" follows the chart type.
  final String kind;
}

class _ChartPainter extends CustomPainter {
  _ChartPainter({
    required this.type,
    required this.labels,
    required this.datasets,
    required this.palette,
    required this.textStyle,
    required this.grid,
    this.selected,
    String Function(double)? axisLabel,
  }) : axisLabel = axisLabel ?? short;

  final String type;
  final List<String> labels;
  final List<_Dataset> datasets;
  final int? selected;
  final String Function(double) axisLabel;

  static const _left = 44.0, _bottom = 22.0;

  /// The label index under [p] (axes) or the slice under it (round charts).
  static int? indexAt(String type, List<String> labels, List<_Dataset> datasets,
      Size size, Offset p) {
    if (labels.isEmpty) return null;
    if (_isRound(type)) {
      final c = size.center(Offset.zero);
      final radius = math.min(size.width, size.height) / 2;
      final d = p - c;
      if (d.distance > radius || datasets.isEmpty) return null;
      final values = datasets.first.values;
      final total = values.fold<double>(0, (a, b) => a + (b > 0 ? b : 0));
      if (total <= 0) return null;
      var angle = math.atan2(d.dy, d.dx) + math.pi / 2;
      if (angle < 0) angle += 2 * math.pi;
      var start = 0.0;
      for (var i = 0; i < values.length; i++) {
        if (values[i] <= 0) continue;
        final sweep = values[i] / total * 2 * math.pi;
        if (angle >= start && angle < start + sweep) return i;
        start += sweep;
      }
      return null;
    }
    final width = size.width - _left;
    if (p.dx < _left || width <= 0) return null;
    final i = ((p.dx - _left) / (width / labels.length)).floor();
    return i.clamp(0, labels.length - 1);
  }

  final List<Color> palette;
  final TextStyle textStyle;
  final Color grid;

  Color _color(int i) => datasets[i].color ?? palette[i % palette.length];

  @override
  void paint(Canvas canvas, Size size) {
    if (_isRound(type)) {
      _paintRound(canvas, size);
    } else {
      _paintAxes(canvas, size);
    }
  }

  void _paintRound(Canvas canvas, Size size) {
    final values = datasets.first.values;
    final total = values.fold<double>(0, (a, b) => a + (b > 0 ? b : 0));
    if (total <= 0) return;
    final radius = math.min(size.width, size.height) / 2;
    final rect =
        Rect.fromCircle(center: size.center(Offset.zero), radius: radius);
    var start = -math.pi / 2;
    final stroke = type == 'pie' ? null : radius * 0.35;
    for (var i = 0; i < values.length; i++) {
      if (values[i] <= 0) continue;
      final sweep = values[i] / total * 2 * math.pi;
      final paint = Paint()..color = palette[i % palette.length];
      if (stroke == null) {
        canvas.drawArc(rect, start, sweep, true, paint);
      } else {
        paint
          ..style = PaintingStyle.stroke
          ..strokeWidth = stroke;
        canvas.drawArc(rect.deflate(stroke / 2), start, sweep, false, paint);
      }
      start += sweep;
    }
  }

  void _paintAxes(Canvas canvas, Size size) {
    const left = _left, bottom = _bottom;
    final plot = Rect.fromLTRB(left, 4, size.width, size.height - bottom);
    var maxV = 0.0, minV = 0.0;
    for (final d in datasets) {
      for (final v in d.values) {
        maxV = math.max(maxV, v);
        minV = math.min(minV, v);
      }
    }
    if (maxV == minV) maxV = minV + 1;
    double y(double v) =>
        plot.bottom - (v - minV) / (maxV - minV) * plot.height;

    final gridPaint = Paint()
      ..color = grid
      ..strokeWidth = 1;
    for (var i = 0; i <= 4; i++) {
      final v = minV + (maxV - minV) * i / 4;
      final yy = y(v);
      canvas.drawLine(Offset(plot.left, yy), Offset(plot.right, yy), gridPaint);
      _text(canvas, axisLabel(v), Offset(0, yy - 7), left - 6, TextAlign.right);
    }

    final n = labels.length;
    final step = plot.width / math.max(n, 1);
    // eight labels at most, and fewer where a phone has no room for them
    final every = math.max(1, math.max((n / 8).ceil(), (56 / step).ceil()));
    for (var i = 0; i < n; i += every) {
      _below(canvas, labels[i], plot.left + step * (i + 0.5), plot,
          step * every);
    }

    if (selected != null && selected! < n) {
      canvas.drawRect(
          Rect.fromLTWH(
              plot.left + step * selected!, plot.top, step, plot.height),
          Paint()..color = grid.withValues(alpha: 0.35));
    }
    bool isBar(_Dataset d) => d.kind.isEmpty ? type == 'bar' : d.kind == 'bar';
    final bars = [
      for (var d = 0; d < datasets.length; d++)
        if (isBar(datasets[d])) d
    ];
    if (bars.isNotEmpty) {
      final groupW = step * 0.8;
      final barW = groupW / bars.length;
      for (var b = 0; b < bars.length; b++) {
        final d = bars[b];
        final paint = Paint()..color = _color(d);
        for (var i = 0; i < math.min(n, datasets[d].values.length); i++) {
          final x = plot.left + step * i + step * 0.1 + barW * b;
          final v = datasets[d].values[i];
          canvas.drawRect(
              Rect.fromLTRB(x, math.min(y(v), y(0)), x + barW * 0.9,
                  math.max(y(v), y(0))),
              paint);
        }
      }
    }
    for (var d = 0; d < datasets.length; d++) {
      if (isBar(datasets[d])) continue;
      final paint = Paint()
        ..color = _color(d)
        ..strokeWidth = 2
        ..style = PaintingStyle.stroke;
      final path = Path();
      for (var i = 0; i < math.min(n, datasets[d].values.length); i++) {
        final p =
            Offset(plot.left + step * i + step / 2, y(datasets[d].values[i]));
        if (i == 0) {
          path.moveTo(p.dx, p.dy);
        } else {
          path.lineTo(p.dx, p.dy);
        }
        canvas.drawCircle(p, 2.5, Paint()..color = _color(d));
      }
      canvas.drawPath(path, paint);
    }
  }

  static String short(double v) {
    final a = v.abs();
    if (a >= 1e6) return '${(v / 1e6).toStringAsFixed(1)}M';
    if (a >= 1e3) return '${(v / 1e3).toStringAsFixed(1)}k';
    return v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toStringAsFixed(1);
  }

  void _text(
      Canvas canvas, String s, Offset at, double width, TextAlign align) {
    final tp = TextPainter(
      text: TextSpan(text: s, style: textStyle.copyWith(fontSize: 10)),
      textAlign: align,
      textDirection: TextDirection.ltr,
      maxLines: 1,
      ellipsis: '…',
    )..layout(minWidth: width, maxWidth: width);
    tp.paint(canvas, at);
  }

  /// A label under the middle of its bar or point, within the chart.
  void _below(Canvas canvas, String s, double middle, Rect plot, double width) {
    final tp = TextPainter(
      text: TextSpan(text: s, style: textStyle.copyWith(fontSize: 10)),
      textDirection: RegExp(r'[\u0590-\u08FF]').hasMatch(s)
          ? TextDirection.rtl
          : TextDirection.ltr,
      maxLines: 1,
      ellipsis: '…',
    )..layout(maxWidth: width);
    final x = math.min(middle - tp.width / 2, plot.right - tp.width);
    tp.paint(canvas, Offset(math.max(0, x), plot.bottom + 4));
  }

  @override
  bool shouldRepaint(_ChartPainter old) =>
      old.type != type ||
      old.labels != labels ||
      old.datasets != datasets ||
      old.selected != selected;
}
