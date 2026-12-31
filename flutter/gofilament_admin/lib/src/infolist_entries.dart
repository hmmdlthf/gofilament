import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:golaravel/golaravel.dart';

import 'api.dart';
import 'audio_player.dart';
import 'cells.dart';
import 'format.dart';
import 'i18n.dart';
import 'theme.dart';

/// Entry types drawn across the whole width of their grid.
const _wideTypes = {'section', 'repeatable', 'timeline', 'sources', 'audio'};

/// Below this width an infolist grid shows one column.
const _gridBreakpoint = 600.0;

List<Map<String, dynamic>> _maps(dynamic v) => (v is List ? v : const [])
    .whereType<Map>()
    .map((m) => Map<String, dynamic>.from(m))
    .toList();

/// Lays infolist [entries] out as cards in a grid of [columns] (one column
/// on narrow widths). Sections, repeatables, timelines, sources and players
/// take a whole row.
Widget infolistGrid(
  BuildContext context,
  List<Map<String, dynamic>> entries,
  AdminApi api, {
  int columns = 2,
}) {
  return LayoutBuilder(builder: (context, box) {
    final cols = box.maxWidth < _gridBreakpoint ? 1 : columns.clamp(1, 4);
    const gap = 12.0;
    final cell = (box.maxWidth - gap * (cols - 1)) / cols;
    return Wrap(spacing: gap, runSpacing: gap, children: [
      for (final e in entries)
        SizedBox(
          width: _wideTypes.contains(e['type']) ? box.maxWidth : cell,
          child: infolistEntry(context, e, api),
        ),
    ]);
  });
}

/// Draws one infolist entry by its `type`: text, badge, icon and image as
/// labelled cards; sections and repeatables as grids of their entries;
/// audio as a player; timeline, assignee and sources as the desk shows
/// them. Unknown types show their `value` as text.
Widget infolistEntry(
    BuildContext context, Map<String, dynamic> entry, AdminApi api) {
  final name = '${entry['name'] ?? ''}';
  return KeyedSubtree(
    key: Key('entry-$name'),
    child: switch ('${entry['type']}') {
      'section' => _section(context, entry, api),
      'repeatable' => _card(context, entry, _repeatable(context, entry, api)),
      'audio' => _card(
          context,
          entry,
          AudioPlayerTile(
            url: '${entry['url'] ?? ''}',
            mime: '${entry['mime'] ?? ''}',
            api: api,
          )),
      'timeline' => _card(context, entry, _timeline(context, entry)),
      'assignee' => _card(context, entry, _assignee(context, entry)),
      'sources' => _card(context, entry, _sources(context, entry, api)),
      'badge' || 'icon' => _card(context, entry, _asCell(context, entry)),
      'image' => _card(context, entry, _image(context, entry)),
      _ => _card(context, entry, _text(context, entry)),
    },
  );
}

Widget _card(BuildContext context, Map<String, dynamic> entry, Widget body) {
  final theme = Theme.of(context);
  final label = '${entry['label'] ?? ''}';
  return Card(
    margin: EdgeInsets.zero,
    elevation: 0,
    shape: RoundedRectangleBorder(
      side: BorderSide(color: theme.dividerColor),
      borderRadius: BorderRadius.circular(10),
    ),
    child: Padding(
      padding: const EdgeInsets.all(14),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        if (label.isNotEmpty) ...[
          Text(label,
              style: theme.textTheme.labelMedium
                  ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
          const SizedBox(height: 6),
        ],
        body,
      ]),
    ),
  );
}

FontWeight? _weight(dynamic w) => switch ('$w') {
      'bold' => FontWeight.bold,
      'semibold' => FontWeight.w600,
      'medium' => FontWeight.w500,
      _ => null,
    };

Widget _text(BuildContext context, Map<String, dynamic> entry) {
  final text = displayValue(entry['value']);
  final shown = entry['formatted'] == true && text.isNotEmpty
      ? SupportAnswerText(text, style: Theme.of(context).textTheme.bodyMedium)
      : Text(text.isEmpty ? '—' : text,
          style: TextStyle(fontWeight: _weight(entry['weight'])));
  if (entry['copyable'] != true || text.isEmpty) return shown;
  return Row(children: [
    Flexible(child: shown),
    IconButton(
      key: Key('entry-${entry['name']}-copy'),
      tooltip: tr('Copy'),
      visualDensity: VisualDensity.compact,
      iconSize: 16,
      icon: const Icon(Icons.copy),
      onPressed: () {
        Clipboard.setData(ClipboardData(text: text));
        ScaffoldMessenger.maybeOf(context)
            ?.showSnackBar(SnackBar(content: Text(tr('Copied'))));
      },
    ),
  ]);
}

/// Badge and icon entries draw like the list's cells of the same type.
Widget _asCell(BuildContext context, Map<String, dynamic> entry) {
  final value = entry['value'];
  final type = '${entry['type']}';
  final column = <String, dynamic>{
    'name': 'value',
    'type': type,
    if (type == 'badge' && entry['color'] != null)
      'colors': {displayValue(value): entry['color']},
  };
  final cell = adminCell(context, column, {
    'value': type == 'icon' && entry['boolean'] == true ? value == true : value
  });
  return Align(alignment: AlignmentDirectional.centerStart, child: cell);
}

Widget _image(BuildContext context, Map<String, dynamic> entry) {
  final url = '${entry['url'] ?? ''}';
  if (url.isEmpty) return const Text('—');
  final scheme = Theme.of(context).colorScheme;
  final circular = entry['circular'] == true;
  final large = entry['large'] == true;
  final picture = SizedBox(
    key: Key('entry-${entry['name']}-image'),
    width: large ? double.infinity : 96,
    height: large ? 360 : 96,
    child: Image(
        image: imageFrom(url),
        fit: large ? BoxFit.contain : BoxFit.cover,
        errorBuilder: (_, __, ___) => ColoredBox(
            color: scheme.surfaceContainerHighest,
            child: Icon(Icons.image_not_supported_outlined,
                color: scheme.onSurfaceVariant))),
  );
  return circular
      ? ClipOval(child: picture)
      : ClipRRect(borderRadius: BorderRadius.circular(8), child: picture);
}

Widget _section(
    BuildContext context, Map<String, dynamic> entry, AdminApi api) {
  final theme = Theme.of(context);
  final heading = '${entry['heading'] ?? entry['label'] ?? ''}';
  final columns = (entry['columns'] as num?)?.toInt() ?? 2;
  final description = '${entry['description'] ?? ''}';
  final entries = _maps(entry['entries']);
  return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
    if (heading.isNotEmpty)
      Padding(
        padding: const EdgeInsets.only(top: 4, bottom: 8),
        child: Text(heading, style: theme.textTheme.titleSmall),
      ),
    if (description.isNotEmpty)
      Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: SelectableText(description,
            style: theme.textTheme.bodyMedium
                ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
      ),
    infolistGrid(context, entries, api, columns: columns),
  ]);
}

Widget _repeatable(
    BuildContext context, Map<String, dynamic> entry, AdminApi api) {
  final items = (entry['items'] is List ? entry['items'] as List : const [])
      .map(_maps)
      .toList();
  if (items.isEmpty) return const Text('—');
  final columns = (entry['columns'] as num?)?.toInt() ?? 2;
  return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
    for (var i = 0; i < items.length; i++) ...[
      if (i > 0) const Divider(height: 20),
      infolistGrid(context, items[i], api, columns: columns),
    ],
  ]);
}

/// The ticks and their words for a timeline item's `state`.
const _ticks = <Object?, (SupportTick, String)>{
  'sent': (SupportTick.sent, 'Sent'),
  'delivered': (SupportTick.delivered, 'Delivered'),
  'read': (SupportTick.read, 'Seen'),
};

Widget _timeline(BuildContext context, Map<String, dynamic> entry) {
  final theme = Theme.of(context);
  final palette = AdminPalette.of(context);
  final items = _maps(entry['items']); // newest first, as the server sends
  if (items.isEmpty) {
    return Text(tr('Nothing yet'),
        style: TextStyle(color: theme.colorScheme.onSurfaceVariant));
  }
  return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
    for (final item in items)
      Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Padding(
            padding: const EdgeInsetsDirectional.only(top: 5, end: 10),
            child: Icon(Icons.circle,
                size: 10,
                color: palette.color('${item['color'] ?? 'gray'}', 500)),
          ),
          Expanded(
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text('${item['title'] ?? ''}',
                  style: const TextStyle(fontWeight: FontWeight.w600)),
              if ('${item['at'] ?? ''}'.isNotEmpty ||
                  _ticks[item['state']] != null)
                Row(mainAxisSize: MainAxisSize.min, children: [
                  if ('${item['at'] ?? ''}'.isNotEmpty)
                    Flexible(
                      child: Text(formatDateTime(item['at']),
                          style: theme.textTheme.bodySmall?.copyWith(
                              color: theme.colorScheme.onSurfaceVariant)),
                    ),
                  if (_ticks[item['state']] case (final tick, final label))
                    Padding(
                      padding: const EdgeInsetsDirectional.only(start: 4),
                      child: SupportTickMark(tick, label: tr(label)),
                    ),
                ]),
              if ('${item['body'] ?? ''}'.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 2),
                  // an assistant's answer has lists and bold words
                  child: item['formatted'] == true
                      ? SupportAnswerText('${item['body']}',
                          style: theme.textTheme.bodyMedium)
                      : Text('${item['body']}'),
                ),
            ]),
          ),
        ]),
      ),
  ]);
}

Widget _assignee(BuildContext context, Map<String, dynamic> entry) {
  final agent = '${entry['agent'] ?? ''}';
  if (entry['waiting'] == true || agent.isEmpty) return Text(tr('Waiting'));
  return Text(agent);
}

Widget _sources(
    BuildContext context, Map<String, dynamic> entry, AdminApi api) {
  final items = _maps(entry['items']);
  if (items.isEmpty) return const Text('—');
  return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
    for (final item in items)
      Padding(
        padding: const EdgeInsets.symmetric(vertical: 4),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('“${item['words'] ?? ''}”',
              style: const TextStyle(fontStyle: FontStyle.italic)),
          if ('${item['audio_url'] ?? ''}'.isNotEmpty)
            AudioPlayerTile(url: '${item['audio_url']}', api: api),
        ]),
      ),
  ]);
}
