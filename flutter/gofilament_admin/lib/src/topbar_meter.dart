import 'dart:async';

import 'package:flutter/material.dart';

import 'api.dart';
import 'i18n.dart';
import 'icons.dart';
import 'theme.dart';

/// How often the top bar's meter is read again.
Duration meterPollInterval = const Duration(seconds: 60);

/// A number the panel keeps in the top bar (Panel.TopbarMeter), such as the
/// credits left. Pressing it shows the details and the panel's links.
class TopbarMeter extends StatefulWidget {
  const TopbarMeter({
    super.key,
    required this.api,
    required this.onOpen,
    this.compact = false,
  });
  final AdminApi api;

  /// Opens a panel URL.
  final void Function(String url) onOpen;

  /// Icon only, the number in the tooltip (phones).
  final bool compact;

  @override
  State<TopbarMeter> createState() => _TopbarMeterState();
}

class _TopbarMeterState extends State<TopbarMeter> {
  Map<String, dynamic> _meter = const {};
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _refresh();
    _timer = Timer.periodic(meterPollInterval, (_) => _refresh());
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _refresh() async {
    try {
      final meter = await widget.api.topbarMeter();
      if (mounted) setState(() => _meter = meter);
    } catch (_) {}
  }

  Color? _color(ThemeData theme) {
    final color = switch (_meter['color']) {
      'danger' => theme.colorScheme.error,
      'warning' =>
        theme.brightness == Brightness.dark
            ? const Color(0xFFFBBF24)
            : const Color(0xFFB45309),
      _ => null,
    };
    // on a coloured top bar the warning may not show; its text still does
    return color != null && colorContrast(color, theme.colorScheme.surface) < 3
        ? null
        : color;
  }

  Future<void> _open() async {
    await _refresh();
    if (!mounted || _meter.isEmpty) return;
    final page = AdminBarTheme.pageTheme(context);
    final url = await showDialog<String>(
      context: context,
      builder: (_) => Theme(data: page, child: _MeterDialog(meter: _meter)),
    );
    if (url != null) widget.onOpen(url);
  }

  @override
  Widget build(BuildContext context) {
    if (_meter.isEmpty) return const SizedBox.shrink();
    final color = _color(Theme.of(context));
    final label = _text(_meter['label']);
    final value = _text(_meter['value']);
    final icon = Icon(
      adminIcon('${_meter['icon'] ?? ''}'),
      size: 20,
      color: color,
    );
    if (widget.compact) {
      return IconButton(
        key: const Key('topbar-meter'),
        tooltip: '$label: $value',
        onPressed: _open,
        icon: icon,
      );
    }
    return Tooltip(
      message: label,
      child: TextButton.icon(
        key: const Key('topbar-meter'),
        onPressed: _open,
        icon: icon,
        label: Text(
          value,
          style: TextStyle(
            color: color ?? Theme.of(context).colorScheme.onSurface,
            fontWeight: FontWeight.w600,
            fontFeatures: const [FontFeature.tabularFigures()],
          ),
        ),
      ),
    );
  }
}

class _MeterDialog extends StatelessWidget {
  const _MeterDialog({required this.meter});
  final Map<String, dynamic> meter;

  static List<Map> _maps(dynamic v) =>
      v is List ? v.whereType<Map>().toList() : const [];

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final percent = meter['percent'];
    final note = '${meter['note'] ?? ''}';
    final links = _maps(meter['links']);
    return AlertDialog(
      key: const Key('meter-dialog'),
      title: Text(_text(meter['label'])),
      content: SizedBox(
        width: 340,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                _text(meter['value']),
                style: theme.textTheme.headlineMedium,
              ),
              if (percent is num) ...[
                const SizedBox(height: 12),
                LinearProgressIndicator(
                  value: percent / 100,
                  minHeight: 6,
                  borderRadius: BorderRadius.circular(3),
                ),
              ],
              const SizedBox(height: 12),
              for (final row in _maps(meter['rows']))
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 4),
                  child: Row(
                    children: [
                      Expanded(child: Text(_text(row['label']))),
                      const SizedBox(width: 12),
                      Text(
                        '${row['value'] ?? ''}',
                        style: const TextStyle(fontWeight: FontWeight.w600),
                      ),
                    ],
                  ),
                ),
              if (note.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    note,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
      actions: [
        for (final (i, link) in links.indexed)
          i == links.length - 1
              ? FilledButton(
                  key: Key('meter-link-$i'),
                  onPressed: () => Navigator.pop(context, '${link['url']}'),
                  child: Text(_text(link['label'])),
                )
              : TextButton(
                  key: Key('meter-link-$i'),
                  onPressed: () => Navigator.pop(context, '${link['url']}'),
                  child: Text(_text(link['label'])),
                ),
      ],
    );
  }
}

/// Text from the server, in the reader's language when the app knows it.
String _text(Object? value) => tr(value?.toString() ?? '');
