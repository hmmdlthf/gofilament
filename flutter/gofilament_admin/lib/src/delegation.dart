import 'package:flutter/material.dart';

import 'controller.dart';
import 'i18n.dart';

/// "Pat for Acme Partners · role Support · until 2 Dec 2026 15:04".
String delegationSummary(Map<String, dynamic> d) {
  final until = DateTime.tryParse('${d['expires_at'] ?? ''}')?.toLocal();
  final when = until == null
      ? ''
      : ' · ${tr('until {time}', {'time': _formatTime(until)})}';
  return tr('{name} for {partner} · role {role}', {
        'name': '${d['user_name'] ?? ''}',
        'partner': '${d['on_behalf_of'] ?? ''}',
        'role': '${d['role'] ?? ''}',
      }) +
      when;
}

String _formatTime(DateTime t) {
  const months = [
    'Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', //
    'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'
  ];
  String two(int v) => v.toString().padLeft(2, '0');
  return '${t.day} ${months[t.month - 1]} ${t.year} ${two(t.hour)}:${two(t.minute)}';
}

/// Shown when the app is opened from an access link: the delegate sees
/// whose account it is and the access they have, and confirms.
class DelegationConfirmScreen extends StatefulWidget {
  const DelegationConfirmScreen({super.key, required this.admin});

  final AdminController admin;

  @override
  State<DelegationConfirmScreen> createState() =>
      _DelegationConfirmScreenState();
}

class _DelegationConfirmScreenState extends State<DelegationConfirmScreen> {
  bool _busy = false;

  Future<void> _run(Future<void> Function() action) async {
    setState(() => _busy = true);
    try {
      await action();
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final d = widget.admin.delegation ?? const <String, dynamic>{};
    final account = '${d['tenant_name'] ?? ''}'.isNotEmpty
        ? '${d['tenant_name']}'
        : widget.admin.brandName;
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 440),
          child: Card(
            margin: const EdgeInsets.all(24),
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Icon(Icons.admin_panel_settings_outlined,
                      size: 44, color: theme.colorScheme.primary),
                  const SizedBox(height: 12),
                  Text(tr('Open {account}?', {'account': account}),
                      key: const Key('delegation-confirm-title'),
                      textAlign: TextAlign.center,
                      style: theme.textTheme.titleLarge
                          ?.copyWith(fontWeight: FontWeight.w700)),
                  const SizedBox(height: 12),
                  Text(delegationSummary(d),
                      key: const Key('delegation-confirm-summary'),
                      textAlign: TextAlign.center),
                  const SizedBox(height: 8),
                  Text(tr('You will act in this account with the access it gave you. Every action is recorded.'),
                      textAlign: TextAlign.center,
                      style: theme.textTheme.bodySmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant)),
                  const SizedBox(height: 20),
                  FilledButton(
                    key: const Key('delegation-confirm-open'),
                    onPressed: _busy
                        ? null
                        : () => _run(widget.admin.confirmDelegation),
                    child: Text(tr('Open')),
                  ),
                  const SizedBox(height: 8),
                  TextButton(
                    key: const Key('delegation-confirm-cancel'),
                    onPressed:
                        _busy ? null : () => _run(widget.admin.endDelegation),
                    child: Text(tr('Cancel')),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// The bar on every page of a delegated session: who is acting, for whom,
/// and *End session*.
class DelegationBanner extends StatelessWidget {
  const DelegationBanner({super.key, required this.admin});

  final AdminController admin;

  @override
  Widget build(BuildContext context) {
    final d = admin.delegation;
    if (d == null) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final fg = theme.colorScheme.onTertiaryContainer;
    return Material(
      key: const Key('delegation-banner'),
      color: theme.colorScheme.tertiaryContainer,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        child: Row(children: [
          Icon(Icons.admin_panel_settings_outlined, size: 18, color: fg),
          const SizedBox(width: 8),
          Expanded(
            child: Text(tr('Acting as {who}', {'who': delegationSummary(d)}),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodySmall?.copyWith(color: fg)),
          ),
          TextButton(
            key: const Key('delegation-end'),
            onPressed: admin.endDelegation,
            child: Text(tr('End session')),
          ),
        ]),
      ),
    );
  }
}
