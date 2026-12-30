import 'dart:async';

import 'package:flutter/material.dart';
import 'package:golaravel/golaravel.dart';

import 'api.dart';
import 'browser_tabs.dart';
import 'controller.dart';
import 'i18n.dart';
import 'icons.dart';
import 'infolist_entries.dart';
import 'relations.dart';
import 'resource_list.dart' show parsePollInterval;
import 'row_actions.dart';
import 'theme.dart';

/// One record as its resource's infolist describes it: the entries, the
/// record's relations below them, and in the app bar Edit, the row actions
/// and Delete as the user may use them.
///
/// The route pops with `true` when the list should refresh: the record was
/// deleted, or it is no longer available to the user.
class RecordView extends StatefulWidget {
  const RecordView({
    required this.admin,
    required this.slug,
    required this.id,
    this.onEdit,
    this.onOpenUrl,
    super.key,
  });

  final AdminController admin;
  final String slug;
  final String id;

  /// Opens the record's edit form; the view reloads when it returns.
  final FutureOr<void> Function()? onEdit;

  /// Opens a panel URL in the app (the shell's opener); false when the app
  /// has no screen for it. A row link action into the panel uses it, and the
  /// view closes so the opened screen shows.
  final bool Function(String url)? onOpenUrl;

  @override
  State<RecordView> createState() => _RecordViewState();
}

class _RecordViewState extends State<RecordView>
    with RefreshOnReturn<RecordView> {
  @override
  AdminController get tabAdmin => widget.admin;

  @override
  void refreshOnReturn() => _load();

  RecordAnswer? _record;
  String? _error;
  bool _changed = false;
  int _generation = 0;
  String _poll = '';
  Timer? _pollTimer;
  bool _polling = false;

  AdminApi get _api => widget.admin.api;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    super.dispose();
  }

  void _show(RecordAnswer record) {
    setState(() {
      _record = record;
      _error = null;
    });
    if (record.poll == _poll) return;
    _poll = record.poll;
    _pollTimer?.cancel();
    final every = parsePollInterval(_poll);
    _pollTimer =
        every == null ? null : Timer.periodic(every, (_) => _pollRound());
  }

  /// One background refresh. Skipped while a dialog or page is above this one
  /// or the app is not in front, so what it fetches was really on screen. A
  /// failure is silent: the next round tries again.
  Future<void> _pollRound() async {
    if (!mounted || _polling) return;
    if (!screenInFront(context)) return;
    final life = WidgetsBinding.instance.lifecycleState;
    if (life != null && life != AppLifecycleState.resumed) return;
    final generation = _generation;
    _polling = true;
    try {
      final record =
          await _api.record(widget.slug, widget.id, background: true);
      // a load the user started since then wins: drop this answer
      if (mounted && generation == _generation) _show(record);
    } catch (_) {
      // silent: no notice every round
    } finally {
      _polling = false;
    }
  }

  Future<void> _load() async {
    final generation = ++_generation;
    try {
      final record = await _api.record(widget.slug, widget.id);
      if (!mounted || generation != _generation) return;
      _show(record);
    } on ApiException catch (e) {
      if (!mounted || generation != _generation) return;
      if (e.status == 404) {
        _gone();
        return;
      }
      if (_record != null) return _refreshFailed();
      setState(() => _error = e.message);
    } catch (_) {
      if (!mounted || generation != _generation) return;
      if (_record != null) return _refreshFailed();
      setState(
          () => _error = tr('Could not load the record. Please try again.'));
    }
  }

  /// A reload (after an action or an edit) failed: the record on screen
  /// stays (it is only stale) and an error notice says so.
  void _refreshFailed() =>
      _toast(tr('Could not refresh. Please try again.'), error: true);

  /// The record was taken, moved or deleted: say so and go back to the list,
  /// which refreshes.
  void _gone() {
    ScaffoldMessenger.maybeOf(context)?.showSnackBar(
        SnackBar(content: Text(tr('This record is no longer available'))));
    Navigator.of(context).pop(true);
  }

  void _toast(String message, {bool error = false}) {
    if (!mounted) return;
    final scheme = Theme.of(context).colorScheme;
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(
        content: Text(message),
        backgroundColor: error ? scheme.error : null,
      ));
  }

  /// The row actions this record allows, as the resource's table defines
  /// them. A link action to this very page (e.g. the desk's Reply, which on
  /// the web opens the ticket) is left out: here it would only reopen it.
  List<Map<String, dynamic>> _actions(Map<String, dynamic> row) {
    final allowed = row['actions'];
    if (allowed is! List) return const [];
    final table = widget.admin.resourceMeta(widget.slug)['table'];
    final defined = table is Map ? table['actions'] : null;
    if (defined is! List) return const [];
    final links = row['links'];
    return defined
        .whereType<Map>()
        .map((a) => Map<String, dynamic>.from(a))
        .where((a) => a['custom'] == true && allowed.contains(a['name']))
        .where((a) =>
            a['link'] != true ||
            links is! Map ||
            !_isThisPage('${links[a['name']] ?? ''}'))
        .toList();
  }

  /// Whether panel URL [url] is this record's view page:
  /// `<panel>[/resources]/<slug>/<id>[/view]`.
  bool _isThisPage(String url) {
    if (!isPanelUrl(widget.admin, url)) return false;
    var base = '${widget.admin.schema['path'] ?? ''}';
    while (base.endsWith('/')) {
      base = base.substring(0, base.length - 1);
    }
    final parts = (Uri.tryParse(url.substring(base.length))?.pathSegments ??
            const <String>[])
        .where((p) => p.isNotEmpty)
        .toList();
    if (parts.isNotEmpty && parts[0] == 'resources') parts.removeAt(0);
    if (parts.length == 3 && parts[2] == 'view') parts.removeLast();
    return parts.length == 2 &&
        parts[0] == widget.slug &&
        parts[1] == widget.id;
  }

  Future<void> _run(Map<String, dynamic> action) async {
    final links = _record?.row['links'];
    try {
      final done = await runRowAction(
        context,
        admin: widget.admin,
        slug: widget.slug,
        id: widget.id,
        action: action,
        links: links is Map ? links : null,
        onOpenUrl: widget.onOpenUrl == null ? null : _openInApp,
      );
      if (done == null) return;
      if (done.message != null) _toast(done.message!);
      if (done.changed) {
        _changed = true;
        await _load();
      }
    } on ApiException catch (e) {
      if (e.isConflict) {
        // someone else got there first: a notice, then the current state,
        // and the list reloads when the view closes
        _changed = true;
        _toast(e.message);
        await _load();
        return;
      }
      if (e.status == 404) {
        if (mounted) _gone();
        return;
      }
      _toast(e.message, error: true);
    }
  }

  bool _openInApp(String url) {
    if (!widget.onOpenUrl!(url)) return false;
    // in the layout, opening a screen may have closed this page already
    if (mounted && ModalRoute.of(context)?.isActive != false) {
      Navigator.of(context).pop(_changed);
    }
    return true;
  }

  Future<void> _edit() async {
    await widget.onEdit?.call();
    if (mounted) await _load();
  }

  Future<void> _delete() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(tr('Delete this record?')),
        content: Text(tr('This cannot be undone.')),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(tr('Cancel')),
          ),
          FilledButton(
            key: const Key('confirm-delete'),
            style: FilledButton.styleFrom(
                backgroundColor: Theme.of(ctx).colorScheme.error),
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(tr('Delete')),
          ),
        ],
      ),
    );
    if (ok != true || !mounted) return;
    try {
      await _api.delete(widget.slug, widget.id);
      _toast(tr('Deleted'));
      if (mounted) Navigator.of(context).pop(true);
    } on ApiException catch (e) {
      _toast(e.message, error: true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final record = _record;
    final row = record?.row ?? const <String, dynamic>{};
    final title = '${widget.admin.resource(widget.slug)?['model_name'] ?? ''}';
    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, result) {
        if (!didPop) Navigator.of(context).pop(_changed);
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(title),
          actions: [
            if (record != null &&
                row['update'] == true &&
                widget.onEdit != null)
              _mark(
                'edit',
                tr('Edit'),
                _edit,
                (onPressed) => IconButton(
                  key: const Key('view-edit'),
                  tooltip: tr('Edit'),
                  icon: const Icon(Icons.edit_outlined),
                  onPressed: onPressed,
                ),
              ),
            if (record != null)
              for (final action in _actions(row))
                _mark(
                  '${action['name']}',
                  '${action['label'] ?? action['name']}',
                  () => _run(action),
                  (onPressed) => IconButton(
                    key: Key('view-action-${action['name']}'),
                    tooltip: '${action['label'] ?? action['name']}',
                    icon: Icon(
                      adminIcon(action['icon'] as String?,
                          fallback: Icons.play_circle_outline),
                      color: AdminPalette.of(context)
                          .color('${action['color'] ?? 'primary'}', 500),
                    ),
                    onPressed: onPressed,
                  ),
                ),
            if (record != null && row['delete'] == true)
              _mark(
                'delete',
                tr('Delete'),
                _delete,
                (onPressed) => IconButton(
                  key: const Key('view-delete'),
                  tooltip: tr('Delete'),
                  icon: const Icon(Icons.delete_outline),
                  onPressed: onPressed,
                ),
              ),
          ],
        ),
        body: _body(context, record),
      ),
    );
  }

  /// App bar action [name] marked for walkthroughs as
  /// `view.<slug>.<name>` (never safe); [build] gets the press to give the
  /// button.
  Widget _mark(String name, String label, VoidCallback onPressed,
          Widget Function(VoidCallback? onPressed) build) =>
      GuideTarget.button(
        key: 'view.${widget.slug}.$name',
        label: label,
        onPressed: onPressed,
        builder: (_, onPressed) => build(onPressed),
      );

  Widget _body(BuildContext context, RecordAnswer? record) {
    final error = _error;
    if (record == null && error != null) {
      return Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text(error),
          const SizedBox(height: 12),
          OutlinedButton(onPressed: _load, child: Text(tr('Retry'))),
        ]),
      );
    }
    if (record == null) {
      return const Center(child: CircularProgressIndicator());
    }
    final theme = Theme.of(context);
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        if (record.infolist.isEmpty)
          Text(tr('No details'),
              style: TextStyle(color: theme.colorScheme.onSurfaceVariant))
        else
          infolistGrid(context, record.infolist, _api),
        const SizedBox(height: 16),
        RelationPanels(
          key: ValueKey('relations-${widget.id}'),
          admin: widget.admin,
          slug: widget.slug,
          parentId: widget.id,
          readOnly: record.row['update'] != true,
        ),
      ],
    );
  }
}
