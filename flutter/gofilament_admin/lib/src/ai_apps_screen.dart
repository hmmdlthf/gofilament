import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'api.dart';
import 'i18n.dart';

/// AI apps (Panel.MCP): the connector URL with how to add it to each AI
/// app, AI requests waiting for the user's approval, the user's connected
/// apps (disconnect) and personal tokens for apps that cannot sign in.
class AiAppsScreen extends StatefulWidget {
  const AiAppsScreen({super.key, required this.api, this.url});

  final AdminApi api;

  /// The connector URL from the schema (shown while loading).
  final String? url;

  @override
  State<AiAppsScreen> createState() => _AiAppsScreenState();
}

class _AiAppsScreenState extends State<AiAppsScreen> {
  Map<String, dynamic> _data = const {};
  List<Map<String, dynamic>> _requests = const [];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final data = await widget.api.aiConnector();
      final requests = await widget.api.aiRequests();
      if (!mounted) return;
      setState(() {
        _data = data;
        _requests = requests;
        _loading = false;
        _error = null;
      });
    } on ApiException catch (e) {
      if (mounted) {
        setState(() {
          _loading = false;
          _error = e.message;
        });
      }
    }
  }

  void _toast(String m) {
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(m)));
    }
  }

  String get _url => '${_data['url'] ?? widget.url ?? ''}';

  /// Areas the user's AI apps could use: [{key, label, change}].
  List<Map<String, dynamic>> get _areas {
    final a = _data['areas'];
    return a is List
        ? [
            for (final x in a)
              if (x is Map) Map<String, dynamic>.from(x)
          ]
        : const [];
  }

  /// Checkboxes for the areas, ticked unless in [off].
  Widget _areaBoxes(Set<String> off, void Function(void Function()) setLocal) =>
      Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (final a in _areas)
            CheckboxListTile(
              key: Key('ai-area-${a['key']}'),
              dense: true,
              contentPadding: EdgeInsets.zero,
              value: !off.contains('${a['key']}'),
              title: Text('${a['label']}'),
              subtitle: a['change'] == true ? Text(tr('See and change')) : null,
              onChanged: (v) => setLocal(() => v == true
                  ? off.remove('${a['key']}')
                  : off.add('${a['key']}')),
            ),
        ],
      );

  Future<void> _editAreas(Map<String, dynamic> c) async {
    final off = <String>{
      for (final k in (c['areas_off'] as List? ?? const [])) '$k'
    };
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setLocal) => AlertDialog(
          title: Text(tr('Where {app} may work', {'app': c['app']})),
          content: SingleChildScrollView(child: _areaBoxes(off, setLocal)),
          actions: [
            TextButton(
                onPressed: () => Navigator.pop(ctx, false),
                child: Text(tr('Cancel'))),
            FilledButton(
                key: const Key('ai-areas-save'),
                onPressed: () => Navigator.pop(ctx, true),
                child: Text(tr('Save'))),
          ],
        ),
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.setAiConnectionAreas('${c['id']}', off.toList()..sort());
      _toast(tr('Saved.'));
    } on ApiException catch (e) {
      _toast(e.message);
    }
    await _load();
  }

  List<Map<String, dynamic>> get _connections {
    final c = _data['connections'];
    return c is List
        ? [
            for (final x in c)
              if (x is Map) Map<String, dynamic>.from(x)
          ]
        : const [];
  }

  Future<void> _copy(String text, String done) async {
    await Clipboard.setData(ClipboardData(text: text));
    _toast(done);
  }

  Future<void> _decide(Map<String, dynamic> r, bool approve) async {
    try {
      await widget.api.decideAiRequest('${r['id']}', approve: approve);
      _toast(approve ? tr('Approved.') : tr('Rejected.'));
    } on ApiException catch (e) {
      _toast(e.message);
    }
    await _load();
  }

  Future<void> _disconnect(Map<String, dynamic> c) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(tr('Disconnect {app}?', {'app': c['app']})),
        content: Text(tr(
            'It can no longer use your account. You can connect it again later.')),
        actions: [
          TextButton(
              onPressed: () => Navigator.pop(ctx, false),
              child: Text(tr('Cancel'))),
          FilledButton(
              key: const Key('ai-disconnect-confirm'),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(tr('Disconnect'))),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await widget.api.revokeAiConnection('${c['id']}');
      _toast(tr('{app} was disconnected.', {'app': c['app']}));
    } on ApiException catch (e) {
      _toast(e.message);
    }
    await _load();
  }

  Future<void> _createToken() async {
    final label = TextEditingController();
    var write = false;
    var days = 30;
    final off = <String>{};
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setLocal) => AlertDialog(
          title: Text(tr('Personal token')),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              TextField(
                key: const Key('ai-token-label'),
                controller: label,
                decoration: InputDecoration(
                    labelText: tr('Name'), hintText: tr('Cursor on my laptop')),
              ),
              const SizedBox(height: 12),
              SwitchListTile(
                key: const Key('ai-token-write'),
                contentPadding: EdgeInsets.zero,
                title: Text(tr('Allow changes')),
                subtitle: Text(tr('Otherwise it can only see')),
                value: write,
                onChanged: (v) => setLocal(() => write = v),
              ),
              DropdownButtonFormField<int>(
                key: const Key('ai-token-days'),
                initialValue: days,
                decoration: InputDecoration(labelText: tr('Expires')),
                items: [
                  DropdownMenuItem(value: 30, child: Text(tr('In 30 days'))),
                  DropdownMenuItem(value: 90, child: Text(tr('In 90 days'))),
                  DropdownMenuItem(value: 365, child: Text(tr('In a year'))),
                  DropdownMenuItem(value: 0, child: Text(tr('Never'))),
                ],
                onChanged: (v) => setLocal(() => days = v ?? 30),
              ),
              if (_areas.isNotEmpty) ...[
                const SizedBox(height: 12),
                Text(tr('Where it may work')),
                _areaBoxes(off, setLocal),
              ],
            ],
          ),
          actions: [
            TextButton(
                onPressed: () => Navigator.pop(ctx, false),
                child: Text(tr('Cancel'))),
            FilledButton(
                key: const Key('ai-token-create'),
                onPressed: () => Navigator.pop(ctx, true),
                child: Text(tr('Create token'))),
          ],
        ),
      ),
    );
    if (ok != true) return;
    try {
      final res = await widget.api.createAiToken(
          label: label.text.trim(),
          scopes: ['read', if (write) 'write'],
          expiresInDays: days,
          areasOff: off.toList()..sort());
      final token = '${res['token']}';
      if (!mounted) return;
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text(tr('Copy your token now')),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(tr('It is not shown again. Treat it like a password.')),
              const SizedBox(height: 12),
              SelectableText(token,
                  key: const Key('ai-token-secret'),
                  style: const TextStyle(fontFamily: 'monospace')),
            ],
          ),
          actions: [
            TextButton(
                onPressed: () => _copy(token, tr('Copied.')),
                child: Text(tr('Copy'))),
            FilledButton(
                onPressed: () => Navigator.pop(ctx), child: Text(tr('Done'))),
          ],
        ),
      );
    } on ApiException catch (e) {
      _toast(e.message);
    }
    await _load();
  }

  static const _steps = [
    (
      'Claude',
      'Settings → Connectors → Add custom connector. Paste the URL, then sign in when asked.'
    ),
    (
      'ChatGPT',
      'Settings → Connectors → Create. Paste the URL and choose OAuth, then sign in.'
    ),
    (
      'Gemini',
      'Add a custom MCP server with the URL; it opens the sign-in page.'
    ),
    (
      'Claude Code',
      'Run claude mcp add --transport http with a name and the URL, then /mcp to sign in.'
    ),
    (
      'Cursor',
      'Create a personal token and send it as Authorization: Bearer with the URL.'
    ),
  ];

  String _access(Object? a) =>
      a is List && a.contains('write') ? tr('See and change') : tr('See only');

  String _when(Object? v) {
    final t = DateTime.tryParse('${v ?? ''}');
    if (t == null) return tr('never used');
    final l = t.toLocal();
    return tr('last used {time}', {
      'time':
          '${l.year}-${l.month.toString().padLeft(2, '0')}-${l.day.toString().padLeft(2, '0')} ${l.hour.toString().padLeft(2, '0')}:${l.minute.toString().padLeft(2, '0')}'
    });
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final heading = theme.textTheme.titleMedium;
    final disabled = _data['enabled'] == false
        ? '${_data['disabled_reason'] ?? tr('The AI connector is off.')}'
        : null;
    Widget section(String title) => Padding(
        padding: const EdgeInsets.only(top: 20, bottom: 8),
        child: Text(title, style: heading));

    return Scaffold(
      appBar: AppBar(title: Text(tr('AI apps'))),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _error != null
              ? Center(child: Text(_error!))
              : RefreshIndicator(
                  onRefresh: _load,
                  child: ListView(
                    padding: const EdgeInsets.all(16),
                    children: [
                      if (_data['ai_enabled'] == false)
                        Card(
                          key: const Key('ai-role-off'),
                          child: Padding(
                              padding: const EdgeInsets.all(12),
                              child: Text(tr(
                                  'AI is switched off for your role here: connected apps only see who you are. Ask an admin to turn it on.'))),
                        ),
                      if (disabled != null)
                        Card(
                          color: theme.colorScheme.errorContainer,
                          child: Padding(
                              padding: const EdgeInsets.all(12),
                              child: Text(disabled,
                                  key: const Key('ai-disabled'))),
                        ),
                      Text(tr(
                          'Add this URL as a connector in your AI app. You sign in and choose what it may do; it then works as you, with your access.')),
                      const SizedBox(height: 8),
                      Card(
                        child: ListTile(
                          title: SelectableText(_url,
                              key: const Key('ai-url'),
                              style: const TextStyle(fontFamily: 'monospace')),
                          trailing: IconButton(
                            key: const Key('ai-url-copy'),
                            tooltip: tr('Copy'),
                            icon: const Icon(Icons.copy_outlined),
                            onPressed: () => _copy(_url, tr('Copied.')),
                          ),
                        ),
                      ),
                      ExpansionTile(
                        key: const Key('ai-steps'),
                        tilePadding: EdgeInsets.zero,
                        title: Text(tr('How to add it')),
                        children: [
                          for (final s in _steps)
                            ListTile(
                              dense: true,
                              title: Text(s.$1),
                              subtitle: Text(tr(s.$2)),
                            ),
                        ],
                      ),
                      section(tr('AI requests waiting ({n})',
                          {'n': _requests.length})),
                      if (_requests.isEmpty)
                        Text(tr('Nothing is waiting for your approval.')),
                      for (final r in _requests)
                        Card(
                          key: Key('ai-request-${r['id']}'),
                          child: Padding(
                            padding: const EdgeInsets.all(12),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text('${r['summary']}',
                                    style: theme.textTheme.titleSmall),
                                Text('${r['app'] ?? ''} · ${r['tool']}',
                                    style: theme.textTheme.bodySmall),
                                const SizedBox(height: 8),
                                Row(
                                  mainAxisAlignment: MainAxisAlignment.end,
                                  children: [
                                    TextButton(
                                        key: Key('ai-reject-${r['id']}'),
                                        onPressed: () => _decide(r, false),
                                        child: Text(tr('Reject'))),
                                    const SizedBox(width: 8),
                                    FilledButton(
                                        key: Key('ai-approve-${r['id']}'),
                                        onPressed: () => _decide(r, true),
                                        child: Text(tr('Approve'))),
                                  ],
                                ),
                              ],
                            ),
                          ),
                        ),
                      section(tr('Connected apps')),
                      if (_connections.isEmpty)
                        Text(tr('No AI app is connected.')),
                      for (final c in _connections)
                        Card(
                          key: Key('ai-connection-${c['id']}'),
                          child: ListTile(
                            leading: Icon(c['static'] == true
                                ? Icons.key_outlined
                                : Icons.smart_toy_outlined),
                            title: Text('${c['app']}'),
                            subtitle: Text(
                                '${_access(c['access'])} · ${_when(c['last_used_at'])}'),
                            trailing: Wrap(children: [
                              if (_areas.isNotEmpty)
                                IconButton(
                                  key: Key('ai-areas-${c['id']}'),
                                  tooltip: tr('Where it may work'),
                                  icon: const Icon(Icons.tune_outlined),
                                  onPressed: () => _editAreas(c),
                                ),
                              TextButton(
                                key: Key('ai-disconnect-${c['id']}'),
                                onPressed: () => _disconnect(c),
                                child: Text(tr('Disconnect')),
                              ),
                            ]),
                          ),
                        ),
                      if (disabled == null) ...[
                        section(tr('Personal token')),
                        Text(tr(
                            'For apps that cannot sign in (Cursor, scripts). Treat it like a password.')),
                        const SizedBox(height: 8),
                        Align(
                          alignment: AlignmentDirectional.centerStart,
                          child: OutlinedButton.icon(
                            key: const Key('ai-token-new'),
                            icon: const Icon(Icons.add),
                            label: Text(tr('Create token')),
                            onPressed: _createToken,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
    );
  }
}
