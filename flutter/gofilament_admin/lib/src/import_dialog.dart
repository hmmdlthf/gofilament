import 'package:flutter/material.dart';
import 'i18n.dart';

import 'api.dart';
import 'export.dart';
import 'files.dart';

/// Imports a CSV, TSV or Excel file into a resource: the user picks the
/// file, matches its columns to fields, sees every row's problems, then
/// imports the valid rows. Returns the number of imported rows (null when
/// cancelled). With [after], the result has a button with that label which
/// closes the dialog and calls [onAfter]. With [help], that text comes
/// first, with a button for an empty file that has the right headings.
Future<int?> showImportDialog(BuildContext context,
    {required AdminApi api,
    required String slug,
    required String title,
    String? help,
    String? after,
    VoidCallback? onAfter}) async {
  final file = help == null
      ? await _pick()
      : await showDialog<PickedFile>(
          context: context,
          builder: (_) =>
              _ImportIntro(api: api, slug: slug, title: title, help: help));
  if (file == null || !context.mounted) return null;
  return showDialog<int>(
    context: context,
    builder: (_) => _ImportDialog(
        api: api,
        slug: slug,
        title: title,
        file: file,
        after: after,
        onAfter: onAfter),
  );
}

Future<PickedFile?> _pick() async {
  final picked =
      await adminPickFiles(extensions: const ['csv', 'tsv', 'txt', 'xlsx']);
  return picked.firstOrNull;
}

/// What can be imported, before a file is chosen.
class _ImportIntro extends StatefulWidget {
  const _ImportIntro(
      {required this.api,
      required this.slug,
      required this.title,
      required this.help});
  final AdminApi api;
  final String slug;
  final String title;
  final String help;

  @override
  State<_ImportIntro> createState() => _ImportIntroState();
}

class _ImportIntroState extends State<_ImportIntro> {
  String? _error;

  Future<void> _example() async {
    try {
      final f = await widget.api
          .downloadFile('/resources/${widget.slug}/import/example');
      await saveFile(f.name, f.bytes,
          'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = tr('Could not reach the server.'));
    }
  }

  // The picker opens from the tap itself: browsers refuse it otherwise.
  Future<void> _choose() async {
    final file = await _pick();
    if (file != null && mounted) Navigator.pop(context, file);
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text(tr('Import {name}', {'name': widget.title})),
        content: SizedBox(
          width: 480,
          child: SingleChildScrollView(
            child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(widget.help),
                  const SizedBox(height: 12),
                  TextButton.icon(
                      key: const Key('import-example'),
                      onPressed: _example,
                      icon: const Icon(Icons.download_outlined),
                      label: Text(tr('Get an empty file to fill in'))),
                  if (_error != null)
                    Text(_error!,
                        style: TextStyle(
                            color: Theme.of(context).colorScheme.error)),
                ]),
          ),
        ),
        actions: [
          TextButton(
              onPressed: () => Navigator.pop(context),
              child: Text(tr('Cancel'))),
          FilledButton(
              key: const Key('import-choose'),
              onPressed: _choose,
              child: Text(tr('Choose file'))),
        ],
      );
}

class _ImportDialog extends StatefulWidget {
  const _ImportDialog(
      {required this.api,
      required this.slug,
      required this.title,
      required this.file,
      this.after,
      this.onAfter});
  final AdminApi api;
  final String slug;
  final String title;
  final PickedFile file;
  final String? after;
  final VoidCallback? onAfter;

  @override
  State<_ImportDialog> createState() => _ImportDialogState();
}

class _ImportDialogState extends State<_ImportDialog> {
  Map<String, dynamic>? _preview;
  Map<String, String> _mapping = {};
  Map<String, dynamic>? _result;
  String? _error;
  bool _busy = true;

  @override
  void initState() {
    super.initState();
    _check();
  }

  Future<void> _check() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final pv = await widget.api.importFile(
          widget.slug, widget.file.name, widget.file.bytes,
          mapping: _preview == null ? null : _mapping, dryRun: true);
      final m = pv['mapping'];
      setState(() {
        _preview = pv;
        _mapping = m is Map
            ? m.map((k, v) => MapEntry('$k', '${v ?? ''}'))
            : <String, String>{};
      });
    } on ApiException catch (e) {
      final fileErr =
          e.body?['errors'] is Map ? e.body!['errors']['file'] : null;
      setState(() => _error = '${fileErr ?? e.message}');
    } catch (_) {
      setState(() => _error = tr('Could not reach the server.'));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _import() async {
    setState(() => _busy = true);
    try {
      final res = await widget.api.importFile(
          widget.slug, widget.file.name, widget.file.bytes,
          mapping: _mapping);
      setState(() => _result = res);
    } on ApiException catch (e) {
      setState(() => _error = e.message);
    } catch (_) {
      setState(() => _error = tr('Could not reach the server.'));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  List<Map<String, dynamic>> _list(String key, [Map<String, dynamic>? from]) {
    final raw = (from ?? _preview)?[key];
    return raw is List
        ? [
            for (final r in raw)
              if (r is Map) Map<String, dynamic>.from(r)
          ]
        : const [];
  }

  String _label(String name) {
    for (final f in _list('fields')) {
      if (f['name'] == name) return '${f['label']}';
    }
    return name;
  }

  String _describe(Map<String, dynamic> row) {
    if ('${row['message'] ?? ''}'.isNotEmpty) return '${row['message']}';
    final errs = row['errors'];
    if (errs is! Map) return '';
    return errs.entries
        .map((e) => '${e.key}'.isEmpty
            ? '${e.value}'
            : '${_label('${e.key}')}: ${e.value}')
        .join('; ');
  }

  Widget _body(BuildContext context) {
    final theme = Theme.of(context);
    if (_result != null) {
      final failed = _list('rows', _result);
      return Column(
          key: const Key('import-result'),
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(tr('{n} rows imported.', {'n': _result!['imported'] ?? 0}),
                style: const TextStyle(fontWeight: FontWeight.w600)),
            if ((_result!['failed'] as num? ?? 0) > 0) ...[
              const SizedBox(height: 8),
              Text(tr('{n} rows were skipped.', {'n': _result!['failed']}),
                  style: TextStyle(color: theme.colorScheme.error)),
              for (final r in failed)
                Text(
                    tr('Row {row}: {problem}',
                        {'row': r['row'], 'problem': _describe(r)}),
                    style: theme.textTheme.bodySmall),
            ],
          ]);
    }
    final pv = _preview;
    if (pv == null) {
      return _error != null
          ? Text(_error!, style: TextStyle(color: theme.colorScheme.error))
          : const Center(child: CircularProgressIndicator());
    }
    final headers = [for (final h in (pv['headers'] as List? ?? [])) '$h'];
    final fields = _list('fields');
    final rows = _list('rows');
    final problems = _list('problems');
    final cols = <String>[];
    for (final h in headers) {
      final f = _mapping[h] ?? '';
      if (f.isNotEmpty && !cols.contains(f)) cols.add(f);
    }

    return SingleChildScrollView(
      child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
                tr(
                    '{total} rows: {valid} ready to import, {invalid} with problems.',
                    {
                      'total': pv['total'],
                      'valid': pv['valid'],
                      'invalid': pv['invalid']
                    }),
                key: const Key('import-summary'),
                style: TextStyle(
                    fontWeight: FontWeight.w600,
                    color: (pv['invalid'] as num? ?? 0) > 0
                        ? theme.colorScheme.error
                        : null)),
            if (_error != null)
              Text(_error!, style: TextStyle(color: theme.colorScheme.error)),
            const SizedBox(height: 12),
            Text(tr('Columns'), style: theme.textTheme.titleSmall),
            for (final h in headers)
              Row(children: [
                Expanded(child: Text(h)),
                const Icon(Icons.arrow_forward, size: 16),
                const SizedBox(width: 8),
                Expanded(
                  child: DropdownButton<String>(
                    key: Key('import-map-$h'),
                    isExpanded: true,
                    value: _mapping[h] ?? '',
                    items: [
                      DropdownMenuItem(
                          value: '', child: Text(tr('Do not import'))),
                      if (fields.isEmpty && (_mapping[h] ?? '').isNotEmpty)
                        DropdownMenuItem(
                            value: _mapping[h], child: Text(_mapping[h]!)),
                      for (final f in fields)
                        DropdownMenuItem(
                            value: '${f['name']}',
                            child: Text(
                                '${f['label']}${f['required'] == true ? ' *' : ''}',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis)),
                    ],
                    onChanged: _busy
                        ? null
                        : (v) => setState(() => _mapping[h] = v ?? ''),
                  ),
                ),
              ]),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                  key: const Key('import-recheck'),
                  onPressed: _busy ? null : _check,
                  child: Text(tr('Check again'))),
            ),
            const SizedBox(height: 8),
            Text(tr('First {n} rows', {'n': rows.length}),
                style: theme.textTheme.titleSmall),
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: DataTable(
                columns: [
                  DataColumn(label: Text(tr('Row'))),
                  for (final c in cols) DataColumn(label: Text(_label(c))),
                  DataColumn(label: Text(tr('Problems'))),
                ],
                rows: [
                  for (final r in rows)
                    DataRow(
                        color: WidgetStatePropertyAll((r['errors'] is Map &&
                                (r['errors'] as Map).isNotEmpty)
                            ? theme.colorScheme.errorContainer
                            : null),
                        cells: [
                          DataCell(Text('${r['row']}')),
                          for (final c in cols)
                            DataCell(
                                Text('${(r['values'] as Map?)?[c] ?? ''}')),
                          DataCell(Text(_describe(r),
                              style:
                                  TextStyle(color: theme.colorScheme.error))),
                        ]),
                ],
              ),
            ),
            if (problems.length >
                rows.where((r) => r['errors'] != null).length) ...[
              const SizedBox(height: 8),
              Text(tr('Rows that will be skipped'),
                  style: theme.textTheme.titleSmall),
              for (final p in problems)
                Text(
                    tr('Row {row}: {problem}',
                        {'row': p['row'], 'problem': _describe(p)}),
                    style: theme.textTheme.bodySmall
                        ?.copyWith(color: theme.colorScheme.error)),
            ],
          ]),
    );
  }

  @override
  Widget build(BuildContext context) {
    final valid = (_preview?['valid'] as num?)?.toInt() ?? 0;
    return AlertDialog(
      title: Text(tr('Import {name}', {'name': widget.title})),
      content: SizedBox(width: 720, child: _body(context)),
      actions: _result != null
          ? [
              if (widget.after != null &&
                  (_result!['imported'] as num? ?? 0) > 0)
                FilledButton.tonal(
                    key: const Key('import-after'),
                    onPressed: () {
                      Navigator.pop(
                          context, (_result!['imported'] as num).toInt());
                      widget.onAfter?.call();
                    },
                    child: Text(widget.after!)),
              FilledButton(
                  key: const Key('import-done'),
                  onPressed: () => Navigator.pop(
                      context, (_result!['imported'] as num?)?.toInt() ?? 0),
                  child: Text(tr('Done'))),
            ]
          : [
              TextButton(
                  onPressed: () => Navigator.pop(context),
                  child: Text(tr('Cancel'))),
              FilledButton(
                key: const Key('import-run'),
                onPressed: _busy || valid == 0 ? null : _import,
                child: Text(tr('Import {n} rows', {'n': valid})),
              ),
            ],
    );
  }
}
