import 'package:flutter/material.dart';

import 'controller.dart';
import 'i18n.dart';

/// Says that the panel is drawn from what this device kept (Go:
/// Panel.Offline), until the server answers again.
class OfflineBanner extends StatefulWidget {
  const OfflineBanner({super.key, required this.admin});

  final AdminController admin;

  @override
  State<OfflineBanner> createState() => _OfflineBannerState();
}

class _OfflineBannerState extends State<OfflineBanner> {
  bool _busy = false;

  Future<void> _retry() async {
    setState(() => _busy = true);
    await widget.admin.reconnect();
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    if (!widget.admin.isOffline) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final fg = theme.colorScheme.onTertiaryContainer;
    return Material(
      key: const Key('offline-banner'),
      color: theme.colorScheme.tertiaryContainer,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        child: Row(children: [
          Icon(Icons.cloud_off_outlined, size: 18, color: fg),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
                tr('No connection to the server. Some screens will not load until it is back.'),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodySmall?.copyWith(color: fg)),
          ),
          TextButton(
            key: const Key('offline-retry'),
            onPressed: _busy ? null : _retry,
            child: Text(tr('Try again')),
          ),
        ]),
      ),
    );
  }
}
