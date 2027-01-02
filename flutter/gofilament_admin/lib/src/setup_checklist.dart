
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'api.dart';
import 'controller.dart';
import 'dashboard_widgets.dart';
import 'i18n.dart';
import 'icons.dart';
import 'links.dart';
import 'resource_form.dart';
import 'responsive.dart';

Map<String, dynamic> _map(Object? v) =>
    v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};

List<Map<String, dynamic>> _steps(Map<String, dynamic> state) => [
  if (state['steps'] is List)
    for (final s in (state['steps'] as List).whereType<Map>())
      Map<String, dynamic>.from(s),
];

int _int(Object? v) => v is num ? v.toInt() : 0;

/// The step a dashboard notice asked a checklist to open on, by page id.
final Map<String, String> _stepToOpen = {};

/// The bar and "3 of 5 done" of a checklist's [state].
class _Progress extends StatelessWidget {
  const _Progress({required this.state, required this.color});

  final Map<String, dynamic> state;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final percent = _int(state['percent']);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                tr('{n} of {total} done', {
                  'n': _int(state['done']),
                  'total': _int(state['total']),
                }),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ),
            Text(
              '$percent%',
              key: const Key('setup-percent'),
              style: theme.textTheme.titleSmall?.copyWith(
                fontWeight: FontWeight.w700,
                color: color,
              ),
            ),
          ],
        ),
        const SizedBox(height: 6),
        ClipRRect(
          borderRadius: BorderRadius.circular(99),
          child: LinearProgressIndicator(
            value: percent / 100,
            minHeight: 8,
            color: color,
            backgroundColor: color.withValues(alpha: 0.18),
          ),
        ),
      ],
    );
  }
}

/// The dashboard notice of a checklist (SetupChecklist.Widget in Go): how
/// complete the profile is and what is missing. Each missing thing opens its
/// step; the button opens the first of them.
class SetupNotice extends StatelessWidget {
  const SetupNotice({super.key, required this.dto, this.onOpen});

  final Map<String, dynamic> dto;
  final DashboardOpen? onOpen;

  void _open(String step) {
    final page = '${dto['page']}';
    _stepToOpen[page] = step;
    onOpen?.call('pages/$page');
  }

  @override
  Widget build(BuildContext context) {
    final state = _map(dto['setup']);
    final missing = [
      for (final s in _steps(state))
        if (s['done'] != true && s['optional'] != true) s,
    ];
    if (missing.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final color = dashboardColor(context, 'primary');
    final text = '${dto['text'] ?? ''}';
    final button = FilledButton(
      key: const Key('setup-continue'),
      onPressed: onOpen == null ? null : () => _open('${missing.first['key']}'),
      child: Text('${dto['button'] ?? tr('Continue')}'),
    );
    return Card(
      key: Key('widget-${dto['id']}'),
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: BorderSide(color: color.withValues(alpha: 0.45)),
      ),
      child: Padding(
        padding: const EdgeInsets.all(18),
        child: LayoutBuilder(
          builder: (context, c) {
            final narrow = c.maxWidth < 560;
            final title = Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '${dto['heading'] ?? ''}',
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                if (text.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    text,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            );
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              mainAxisSize: MainAxisSize.min,
              children: [
                if (narrow)
                  title
                else
                  Row(
                    children: [
                      Expanded(child: title),
                      const SizedBox(width: 16),
                      button,
                    ],
                  ),
                const SizedBox(height: 14),
                _Progress(state: state, color: color),
                const SizedBox(height: 14),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    for (final s in missing)
                      ActionChip(
                        key: Key('setup-missing-${s['key']}'),
                        avatar: Icon(
                          adminIcon(
                            '${s['icon'] ?? ''}',
                            fallback: Icons.radio_button_unchecked,
                          ),
                        ),
                        label: Text('${s['title']}'),
                        onPressed: onOpen == null
                            ? null
                            : () => _open('${s['key']}'),
                      ),
                  ],
                ),
                if (narrow) ...[const SizedBox(height: 14), button],
              ],
            );
          },
        ),
      ),
    );
  }
}

class _StepSource implements ResourceFormSource {
  _StepSource(this.api, this.id, this.step, this.onState);

  final AdminApi api;
  final String id, step;
  final ValueChanged<Map<String, dynamic>> onState;

  @override
  Future<FormPayload> load() => api.setupForm(id, step);

  @override
  Future<void> save(Map<String, dynamic> data) async =>
      onState(await api.saveSetup(id, step, data));

  @override
  Future<List<FieldOption>> options(String field, String query) =>
      api.setupOptions(id, step, field, query);

  @override
  Future<Map<String, dynamic>> upload(
    String field,
    String filename,
    Uint8List bytes, {
    UploadProgress? onProgress,
    Future<void>? cancel,
  }) => api.uploadSetup(
    id,
    step,
    field,
    filename,
    bytes,
    onProgress: onProgress,
    cancel: cancel,
  );
}

/// The screen of a Go `filament.SetupChecklist`: how complete the profile is
/// and one small form per step, saved before the next one opens. Any step can
/// be opened, changed or left for later.
///
/// ```dart
/// AdminPage(
///   id: 'shop-profile', // the id in Go
///   label: 'Shop profile',
///   serverControlled: true,
///   builder: (_, admin) =>
///       SetupChecklistPage(admin: admin, id: 'shop-profile'),
/// )
/// ```
class SetupChecklistPage extends StatefulWidget {
  const SetupChecklistPage({super.key, required this.admin, required this.id});

  final AdminController admin;
  final String id;

  @override
  State<SetupChecklistPage> createState() => _SetupChecklistPageState();
}

class _SetupChecklistPageState extends State<SetupChecklistPage> {
  Map<String, dynamic>? _state;
  String? _error;

  /// The step being filled in; null shows the finished message.
  String? _step;

  /// Cancels waiting for the user to come back from a step's own page.
  VoidCallback? _cancelResume;

  /// Counts openings, so a step opened again reads its values again.
  int _opened = 0;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _cancelResume?.call();
    super.dispose();
  }

  /// Opens the page a step is done on, and looks at the step again when the
  /// user comes back.
  Future<void> _openStepLink(String url) async {
    _cancelResume?.call();
    _cancelResume = whenAppResumes(() {
      _cancelResume = null;
      if (mounted) _check();
    });
    if (!await openLink(url)) {
      await Clipboard.setData(ClipboardData(text: absoluteLink(url)));
      if (mounted) {
        ScaffoldMessenger.maybeOf(context)
            ?.showSnackBar(SnackBar(content: Text(tr('Link copied'))));
      }
    }
  }

  /// Reads the steps again, and goes on when the open one is done now.
  Future<void> _check() async {
    try {
      final state = await widget.admin.api.setup(widget.id);
      if (!mounted) return;
      final key = _step;
      bool done(Map<String, dynamic>? from) =>
          from != null &&
          _steps(from).any((s) => s['key'] == key && s['done'] == true);
      final now = done(state) && !done(_state);
      setState(() => _state = state);
      final index = _steps(state).indexWhere((s) => s['key'] == key);
      if (now && index >= 0) _saved(index);
    } catch (_) {
      // the page stays as it was; "Check again" tries once more
    }
  }

  Future<void> _load() async {
    final wanted = _stepToOpen.remove(widget.id);
    setState(() => _error = null);
    try {
      final state = await widget.admin.api.setup(widget.id);
      if (!mounted) return;
      final steps = _steps(state);
      setState(() {
        _state = state;
        _step = steps.any((s) => s['key'] == wanted)
            ? wanted
            : _firstMissing(steps, 0);
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) {
        setState(() => _error = tr('Could not load this. Please try again.'));
      }
    }
  }

  /// The first required step still missing, looking from [from] on and then
  /// from the start; null when nothing required is missing.
  static String? _firstMissing(List<Map<String, dynamic>> steps, int from) {
    for (var i = 0; i < steps.length; i++) {
      final s = steps[(from + i) % steps.length];
      if (s['done'] != true && s['optional'] != true) return '${s['key']}';
    }
    return null;
  }

  void _open(String? step) => setState(() {
    _step = step;
    _opened++;
  });

  void _saved(int index) {
    final steps = _steps(_state!);
    // straight on to an optional step that comes next, else what is missing
    final next = index + 1 < steps.length ? steps[index + 1] : null;
    _open(
      next != null && next['done'] != true
          ? '${next['key']}'
          : _firstMissing(steps, index + 1),
    );
    // a logo or name shows around the page at once
    widget.admin.reload();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final state = _state;
    if (state == null) {
      return Center(
        child: _error == null
            ? const CircularProgressIndicator()
            : Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(_error!),
                  const SizedBox(height: 12),
                  OutlinedButton(
                    onPressed: _load,
                    child: Text(tr('Try again')),
                  ),
                ],
              ),
      );
    }
    final steps = _steps(state);
    final phone = AdminSizes.of(context).isPhone;
    final index = steps.indexWhere((s) => s['key'] == _step);
    final description = '${state['description'] ?? ''}';
    return SingleChildScrollView(
      padding: EdgeInsets.all(phone ? 16 : 24),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 960),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                '${state['label'] ?? ''}',
                style: theme.textTheme.headlineSmall?.copyWith(
                  fontWeight: FontWeight.w700,
                ),
              ),
              if (description.isNotEmpty) ...[
                const SizedBox(height: 4),
                Text(
                  description,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
              const SizedBox(height: 16),
              _Progress(
                state: state,
                color: dashboardColor(context, 'primary'),
              ),
              const SizedBox(height: 20),
              LayoutBuilder(
                builder: (context, c) {
                  final form = index < 0
                      ? _finished(theme)
                      : _form(theme, steps, index);
                  if (c.maxWidth < 720) {
                    return Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        form,
                        const SizedBox(height: 16),
                        _list(theme, steps),
                      ],
                    );
                  }
                  return Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      SizedBox(width: 270, child: _list(theme, steps)),
                      const SizedBox(width: 20),
                      Expanded(child: form),
                    ],
                  );
                },
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _list(ThemeData theme, List<Map<String, dynamic>> steps) => Card(
    margin: EdgeInsets.zero,
    clipBehavior: Clip.antiAlias,
    child: Column(
      children: [
        for (final s in steps)
          ListTile(
            key: Key('setup-step-${s['key']}'),
            selected: s['key'] == _step,
            selectedTileColor: theme.colorScheme.primary.withValues(
              alpha: 0.08,
            ),
            leading: s['done'] == true
                ? Icon(
                    Icons.check_circle,
                    color: dashboardColor(context, 'success'),
                    semanticLabel: tr('Done'),
                  )
                : Icon(
                    adminIcon(
                      '${s['icon'] ?? ''}',
                      fallback: Icons.radio_button_unchecked,
                    ),
                  ),
            title: Text('${s['title']}'),
            subtitle: s['done'] == true
                ? null
                : Text(
                    s['optional'] == true
                        ? tr('Optional')
                        : tr('Not filled in yet'),
                  ),
            onTap: () => _open('${s['key']}'),
          ),
      ],
    ),
  );

  Widget _form(ThemeData theme, List<Map<String, dynamic>> steps, int index) {
    final step = steps[index];
    final key = '${step['key']}';
    final description = '${step['description'] ?? ''}';
    final last = index == steps.length - 1;
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              tr('Step {n} of {total}', {
                'n': index + 1,
                'total': steps.length,
              }),
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 2),
            Text(
              '${step['title']}',
              style: theme.textTheme.titleLarge?.copyWith(
                fontWeight: FontWeight.w700,
              ),
            ),
            if (description.isNotEmpty) ...[
              const SizedBox(height: 4),
              Text(
                description,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
            ],
            const SizedBox(height: 18),
            if (step['link'] is Map)
              _linkStep(theme, steps, index)
            else
              ResourceForm.inline(
                key: ValueKey('setup-form-$key-$_opened'),
                admin: widget.admin,
                slug: '${widget.id}-$key',
                source: _StepSource(
                  widget.admin.api,
                  widget.id,
                  key,
                  (state) => _state = state,
                ),
                onSaved: () => _saved(index),
                footer: (context, save, saving) => Wrap(
                  alignment: WrapAlignment.end,
                  spacing: 10,
                  runSpacing: 8,
                  children: [
                    if (index > 0)
                      TextButton(
                        key: const Key('setup-back'),
                        onPressed: saving
                            ? null
                            : () => _open('${steps[index - 1]['key']}'),
                        child: Text(tr('Back')),
                      ),
                    if (!last)
                      TextButton(
                        key: const Key('setup-skip'),
                        onPressed: saving
                            ? null
                            : () => _open('${steps[index + 1]['key']}'),
                        child: Text(
                          step['done'] == true
                              ? tr('Next')
                              : tr('Do this later'),
                        ),
                      ),
                    FilledButton(
                      key: const Key('setup-save'),
                      onPressed: save,
                      child: saving
                          ? const SizedBox(
                              width: 18,
                              height: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : Text(last ? tr('Save') : tr('Save and continue')),
                    ),
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// A step that is done on a page of its own.
  Widget _linkStep(
    ThemeData theme,
    List<Map<String, dynamic>> steps,
    int index,
  ) {
    final step = steps[index];
    final link = _map(step['link']);
    final url = '${link['url'] ?? ''}';
    final done = step['done'] == true;
    final last = index == steps.length - 1;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: FilledButton.icon(
            key: const Key('setup-link'),
            onPressed: url.isEmpty ? null : () => _openStepLink(url),
            icon: const Icon(Icons.open_in_new, size: 18),
            label: Text('${link['label'] ?? ''}'),
          ),
        ),
        if (!done && url.isNotEmpty) ...[
          const SizedBox(height: 10),
          Text(
            tr('It opens in a new tab. Come back here when you are done.'),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        const SizedBox(height: 18),
        Wrap(
          alignment: WrapAlignment.end,
          spacing: 10,
          runSpacing: 8,
          children: [
            if (index > 0)
              TextButton(
                key: const Key('setup-back'),
                onPressed: () => _open('${steps[index - 1]['key']}'),
                child: Text(tr('Back')),
              ),
            if (!done)
              TextButton(
                key: const Key('setup-check'),
                onPressed: _check,
                child: Text(tr('Check again')),
              ),
            if (!last)
              TextButton(
                key: const Key('setup-skip'),
                onPressed: () => _open('${steps[index + 1]['key']}'),
                child: Text(done ? tr('Next') : tr('Do this later')),
              ),
          ],
        ),
      ],
    );
  }

  Widget _finished(ThemeData theme) => Card(
    key: const Key('setup-finished'),
    margin: EdgeInsets.zero,
    child: Padding(
      padding: const EdgeInsets.all(32),
      child: Column(
        children: [
          Icon(
            Icons.check_circle,
            size: 48,
            color: dashboardColor(context, 'success'),
          ),
          const SizedBox(height: 12),
          Text(
            tr('Everything is filled in'),
            textAlign: TextAlign.center,
            style: theme.textTheme.titleLarge?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            tr('You can change any of it here later.'),
            textAlign: TextAlign.center,
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    ),
  );
}
