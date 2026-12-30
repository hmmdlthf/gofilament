import 'package:flutter/material.dart';
import 'i18n.dart';

import 'api.dart';
import 'browser_tabs.dart';
import 'chart.dart';
import 'components.dart';
import 'controller.dart';
import 'dashboard_widgets.dart';
import 'setup_checklist.dart';
import 'workflow_map.dart';

/// The panel dashboard: the widgets registered on the server.
class DashboardPage extends StatefulWidget {
  const DashboardPage({super.key, required this.admin, this.onOpen});

  final AdminController admin;

  /// Opens a panel URL from a stat card, table row, quick action or banner.
  final DashboardOpen? onOpen;

  @override
  State<DashboardPage> createState() => _DashboardPageState();
}

class _DashboardPageState extends State<DashboardPage>
    with RefreshOnReturn<DashboardPage> {
  @override
  AdminController get tabAdmin => widget.admin;

  @override
  void refreshOnReturn() => _load();

  List<Map<String, dynamic>>? _widgets;
  List<Map<String, dynamic>> _filters = const [];
  String? _error;
  bool _choosing = false;
  int _asked = 0;

  static List<Map<String, dynamic>> _maps(dynamic v) => (v is List ? v : [])
      .whereType<Map>()
      .map((m) => Map<String, dynamic>.from(m))
      .toList();

  @override
  void initState() {
    super.initState();
    final initial = widget.admin.schema['widgets'];
    // The schema's widgets are for the choices that the server starts with.
    if (initial is List && widget.admin.dashboardChoices.isEmpty) {
      _widgets = _maps(initial);
      _filters = _maps(widget.admin.schema['dashboard_filters']);
    }
    _load();
  }

  Future<void> _load() async {
    final asked = ++_asked;
    try {
      final d = await widget.admin.api.dashboard(
        Map.of(widget.admin.dashboardChoices),
      );
      // only the answer to the latest choice counts
      if (mounted && asked == _asked) {
        setState(() {
          _widgets = d.widgets;
          _filters = d.filters;
          _error = null;
        });
      }
    } on ApiException catch (e) {
      if (mounted && _widgets == null) setState(() => _error = e.message);
    } catch (_) {
      if (mounted && _widgets == null) {
        setState(() => _error = tr('Could not load the dashboard.'));
      }
    } finally {
      if (mounted && asked == _asked) setState(() => _choosing = false);
    }
  }

  void _choose(String name, String value) {
    widget.admin.dashboardChoices[name] = value;
    setState(() {
      _choosing = true;
      for (final f in _filters) {
        if (f['name'] == name) f['value'] = value;
      }
    });
    _load();
  }

  /// Widgets in their `sort` order (stable for equal values).
  static List<Map<String, dynamic>> _sorted(List<Map<String, dynamic>> ws) {
    final indexed = [for (var i = 0; i < ws.length; i++) (i, ws[i])];
    int sortOf(Map<String, dynamic> w) =>
        w['sort'] is num ? (w['sort'] as num).toInt() : 0;
    indexed.sort((a, b) {
      final c = sortOf(a.$2).compareTo(sortOf(b.$2));
      return c != 0 ? c : a.$1.compareTo(b.$1);
    });
    return [for (final e in indexed) e.$2];
  }

  Widget _widget(Map<String, dynamic> w) {
    final open = widget.onOpen;
    switch ('${w['type'] ?? ''}') {
      case 'chart':
        return AdminChartCard(
            key: ValueKey('chart-card-${w['id']}'),
            admin: widget.admin,
            dto: w);
      case 'table':
        return DashboardTable(dto: w, onOpen: open);
      case 'breakdown':
        return DashboardBreakdown(dto: w, onOpen: open);
      case 'progress':
        return DashboardProgress(dto: w);
      case 'quick_actions':
        return DashboardQuickActions(dto: w, onOpen: open);
      case 'banner':
        return DashboardBanner(dto: w, onOpen: open);
      case 'setup':
        return SetupNotice(dto: w, onOpen: open);
      case 'share':
        return DashboardShare(dto: w);
      case 'custom':
        return _CustomWidget(admin: widget.admin, dto: w);
    }
    if (w['stats'] is List) {
      return DashboardStatsRow(
          stats: (w['stats'] as List).whereType<Map>().toList(), onOpen: open);
    }
    return const SizedBox.shrink();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    if (_widgets == null) {
      return Center(
          child: _error == null
              ? const CircularProgressIndicator()
              : Text(_error!));
    }
    final name = '${widget.admin.user['name'] ?? ''}'.split(' ').first;

    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          Text(
              name.isEmpty
                  ? tr('Welcome')
                  : tr('Welcome back, {name}', {'name': name}),
              style: theme.textTheme.headlineSmall
                  ?.copyWith(fontWeight: FontWeight.w700)),
          const SizedBox(height: 4),
          Text(tr('Here is how things stand right now.'),
              style: theme.textTheme.bodyMedium
                  ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
          const SizedBox(height: 20),
          if (_filters.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(bottom: 16),
              child: DashboardFilters(filters: _filters, onChoose: _choose),
            ),
          for (final m in widget.admin.workflowMaps)
            if (m['on_dashboard'] == true && widget.onOpen != null)
              Padding(
                padding: const EdgeInsets.only(bottom: 20),
                child: WorkflowMapPage(
                    key: ValueKey('dashboard-map-${m['id']}'),
                    admin: widget.admin,
                    id: '${m['id']}',
                    onOpen: widget.onOpen!,
                    card: true),
              ),
          // Figures of the last choice must not pass for those of the new one.
          AnimatedOpacity(
            key: const Key('dashboard-widgets'),
            opacity: _choosing ? 0.4 : 1,
            duration: const Duration(milliseconds: 150),
            child: DashboardGrid(
              widgets: _sorted(_widgets!),
              builder: (w) => _widget(w),
            ),
          ),
          if (_widgets!.isEmpty &&
              !widget.admin.workflowMaps.any((m) => m['on_dashboard'] == true))
            Padding(
              padding: const EdgeInsets.only(top: 40),
              child: Center(
                child: Text(tr('Nothing to show yet.'),
                    style:
                        TextStyle(color: theme.colorScheme.onSurfaceVariant)),
              ),
            ),
        ],
      ),
    );
  }
}

/// A dashboard widget drawn by an app component (filament.FlutterWidget).
class _CustomWidget extends StatelessWidget {
  const _CustomWidget({required this.admin, required this.dto});

  final AdminController admin;
  final Map<String, dynamic> dto;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final heading = '${dto['heading'] ?? ''}';
    final builder = admin.components.widgets['${dto['component']}'];
    final Widget body;
    if (dto['error'] != null) {
      body = Text('${dto['error']}',
          style: TextStyle(color: theme.colorScheme.error));
    } else if (builder == null) {
      body = Text(tr('This widget is not available in this app.'),
          style: TextStyle(color: theme.colorScheme.onSurfaceVariant));
    } else {
      body = builder(context, AdminWidgetContext(admin: admin, widget: dto));
    }
    return Card(
      key: Key('widget-${dto['id']}'),
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (heading.isNotEmpty) ...[
              Text(heading,
                  style: theme.textTheme.titleMedium
                      ?.copyWith(fontWeight: FontWeight.w600)),
              const SizedBox(height: 12),
            ],
            body,
          ],
        ),
      ),
    );
  }
}
