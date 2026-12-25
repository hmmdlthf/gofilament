import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'api.dart' show imageLinksKey;
import 'audio_player.dart';
import 'components.dart';
import 'controller.dart';
import 'format.dart';
import 'links.dart';
import 'theme.dart';

/// Renders one table cell according to its column type (text, money, date,
/// badge, toggle, icon, image, colour, audio).
///
/// [meta] is the row's `row_meta` entry: its `display[column]` (a computed
/// label) is shown in place of the raw value, and an audio column plays
/// `audio[column]` (`{url, mime}`).
Widget adminCell(
  BuildContext context,
  Map<String, dynamic> column,
  Map<String, dynamic> row, {
  void Function(String column, bool value)? onToggle,
  void Function(String message)? onNotice,
  String currency = '',
  AdminController? admin,
  Map<String, dynamic>? meta,
}) {
  final theme = Theme.of(context);
  final palette = AdminPalette.of(context);
  final dark = theme.brightness == Brightness.dark;
  final name = '${column['name']}';
  final value = valueAt(row, name);
  final displays = meta?['display'];
  final display =
      displays is Map && displays[name] != null ? '${displays[name]}' : null;
  final type = '${column['type']}';

  switch (type) {
    case 'audio':
      final sources = meta?['audio'];
      final source = sources is Map ? sources[name] : null;
      if (source is! Map || admin == null) return const SizedBox.shrink();
      final url = '${source['url'] ?? ''}';
      if (url.isEmpty) return const SizedBox.shrink();
      // at most 260 wide; narrower where the card or cell is narrower
      return ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 260),
        child: AudioPlayerTile(
          key: Key('cell-$name-${recordId(row)}'),
          url: url,
          mime: '${source['mime'] ?? ''}',
          api: admin.api,
        ),
      );
    case 'custom':
      final builder = admin?.components.cells['${column['component']}'];
      if (builder != null) {
        return builder(
          context,
          AdminCellContext(
            admin: admin,
            column: column,
            row: row,
            value: value,
          ),
        );
      }
      return Text(displayValue(value));
    case 'toggle':
      return Switch(
        key: Key('cell-$name-${recordId(row)}'),
        value: value == true,
        onChanged: column['editable'] == true && onToggle != null
            ? (v) => onToggle.call(name, v)
            : null,
      );
    case 'icon':
      if (value is bool || value == null) {
        final on = value == true;
        return Icon(
          on ? Icons.check_circle : Icons.remove_circle_outline,
          size: 18,
          color: on
              ? palette.color('success', dark ? 400 : 600)
              : theme.colorScheme.onSurfaceVariant,
        );
      }
      return Text(displayValue(value));
    case 'badge':
      final colors = column['colors'];
      final options = column['options'];
      // booleans are keyed "true" / "false"; a missing false is common in
      // JSON (omitempty), so treat null as false when the badge expects it
      final bool expectsBool =
          (colors is Map && colors.containsKey('false')) ||
          (options is Map && options.containsKey('false'));
      final text = value is bool
          ? '$value'
          : (value == null && expectsBool ? 'false' : displayValue(value));
      // a computed column (row_meta display) may have no raw value: show
      // its label in gray
      if (text.isEmpty && (display == null || display.isEmpty)) {
        return const SizedBox.shrink();
      }
      final role = colors is Map ? '${colors[text] ?? 'gray'}' : 'gray';
      final label = display ??
          (options is Map && options[text] != null ? '${options[text]}' : text);
      final color = palette.color(role, dark ? 300 : 700);
      return Container(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 3),
        decoration: BoxDecoration(
          color: palette.color(role, 500).withValues(alpha: dark ? 0.2 : 0.12),
          borderRadius: BorderRadius.circular(999),
        ),
        child: Text(
          label,
          style: TextStyle(
            color: color,
            fontSize: 12,
            fontWeight: FontWeight.w600,
          ),
        ),
      );
    case 'money' || 'datetime' when display != null:
      break;
    case 'money':
      final code = '${column['currency'] ?? ''}';
      return Text(
        formatMoney(value, code.isEmpty ? currency : code),
        style: const TextStyle(fontFeatures: [FontFeature.tabularFigures()]),
      );
    case 'datetime':
      final format = '${column['date_time_format'] ?? ''}';
      final dateOnly =
          format.isNotEmpty &&
          !format.contains('15') &&
          !format.contains('03') &&
          !format.contains('3:');
      return Text(dateOnly ? formatDateOnly(value) : formatDateTime(value));
    case 'image':
      final links = row[imageLinksKey];
      final url = links is Map && links[name] != null
          ? '${links[name]}'
          : displayValue(value);
      if (url.isEmpty) return const SizedBox.shrink();
      return ClipRRect(
        borderRadius: BorderRadius.circular(
          column['circular'] == true ? 999 : 6,
        ),
        child: Image(
          image: imageFrom(url),
          width: 34,
          height: 34,
          fit: BoxFit.cover,
          errorBuilder: (_, __, ___) =>
              const Icon(Icons.image_not_supported_outlined, size: 18),
        ),
      );
    case 'color':
      final c = parseColor(displayValue(value));
      return Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 14,
            height: 14,
            decoration: BoxDecoration(
              color: c,
              borderRadius: BorderRadius.circular(4),
            ),
          ),
          const SizedBox(width: 6),
          Text(displayValue(value)),
        ],
      );
  }

  var text = display ?? displayValue(value);
  final limit = (column['limit'] as num?)?.toInt() ?? 0;
  if (limit > 0 && text.length > limit) text = '${text.substring(0, limit)}…';
  final label = Text(
    text,
    maxLines: 1,
    overflow: TextOverflow.ellipsis,
    style: TextStyle(
      fontWeight: column['weight'] == 'bold' ? FontWeight.w600 : null,
    ),
  );
  if (column['copyable'] == true && text.isNotEmpty) {
    return InkWell(
      onTap: () {
        Clipboard.setData(ClipboardData(text: displayValue(value)));
        onNotice?.call('Copied');
      },
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(child: label),
          const SizedBox(width: 4),
          Icon(Icons.copy, size: 13, color: theme.colorScheme.onSurfaceVariant),
        ],
      ),
    );
  }
  return ConstrainedBox(
    constraints: const BoxConstraints(maxWidth: 360),
    child: label,
  );
}

/// The picture at [url]: an address, or the picture itself as a `data:` URI,
/// which not every platform can load as an address.
ImageProvider imageFrom(String url) {
  if (url.startsWith('data:')) {
    try {
      return MemoryImage(UriData.parse(url).contentAsBytes());
    } on FormatException {
      return MemoryImage(Uint8List(0));
    }
  }
  return NetworkImage(absoluteLink(url));
}

/// The picture of a list card on narrow screens: the row's image from an
/// image column (the link the server sent), or a placeholder so cards
/// line up. Circular columns draw a round picture.
Widget cardPicture(
  BuildContext context,
  Map<String, dynamic> column,
  Map<String, dynamic> row, {
  double size = 52,
  double? width,
  double? height,
  double radius = 8,
}) {
  final scheme = Theme.of(context).colorScheme;
  final name = '${column['name']}';
  final links = row[imageLinksKey];
  var url = links is Map && links[name] != null ? '${links[name]}' : '';
  if (url.isEmpty) {
    final v = valueAt(row, name);
    final first = v is List ? (v.isEmpty ? null : v.first) : v;
    final s = first == null ? '' : '$first';
    if (s.startsWith('http') || s.startsWith('/') || s.startsWith('data:')) {
      url = s;
    }
  }
  final circular = column['circular'] == true;
  final placeholder = Icon(
    Icons.image_outlined,
    color: scheme.onSurfaceVariant,
  );
  final box = SizedBox(
    key: Key('card-picture-${recordId(row)}'),
    width: width ?? size,
    height: height ?? size,
    child: ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: url.isEmpty
          ? placeholder
          : Image(
              image: imageFrom(url),
              fit: BoxFit.cover,
              errorBuilder: (_, __, ___) => placeholder,
            ),
    ),
  );
  return circular
      ? ClipOval(child: box)
      : ClipRRect(borderRadius: BorderRadius.circular(radius), child: box);
}
