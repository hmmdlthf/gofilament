import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'controller.dart';
import 'i18n.dart';
import 'links.dart';
import 'resource_form.dart';

/// How a row action ended (see [runRowAction]).
class RowActionDone {
  const RowActionDone({
    this.message,
    this.changed = false,
    this.refreshOnReturn = false,
  });

  /// What to tell the user; null when there is nothing to say.
  final String? message;

  /// The record may have changed: reload it.
  final bool changed;

  /// A link opened outside the app; reload when the app is back in front.
  final bool refreshOnReturn;
}

/// Runs custom row action [action] on record [id] of resource [slug], the
/// way the list and the record view share: a link action opens its URL from
/// [links] (copied when it can't be opened), a form action opens its form,
/// an action that asks first shows its confirmation, and any other runs.
///
/// A link to a screen of this panel (its URL starts with the panel's
/// `schema['path']`) goes to [onOpenUrl] when given, which returns false when
/// the app has no screen for it; the link then opens as any other.
///
/// Returns null when nothing happened (cancelled, or no link). A failed run
/// throws the [ApiException] so each caller decides how to show it.
Future<RowActionDone?> runRowAction(
  BuildContext context, {
  required AdminController admin,
  required String slug,
  required String id,
  required Map<String, dynamic> action,
  Map<dynamic, dynamic>? links,
  bool Function(String url)? onOpenUrl,
}) async {
  final name = '${action['name']}';
  if (action['link'] == true) {
    final url = links?[name]?.toString();
    if (url == null || url.isEmpty) return null;
    if (onOpenUrl != null && isPanelUrl(admin, url) && onOpenUrl(url)) {
      return const RowActionDone();
    }
    if (!await openLink(url)) {
      await Clipboard.setData(ClipboardData(text: url));
      return RowActionDone(message: tr('Link copied'));
    }
    return RowActionDone(refreshOnReturn: action['refresh_on_return'] == true);
  }
  if (action['has_form'] == true) {
    String? message;
    final done = await showResourceForm(
      context,
      admin: admin,
      slug: slug,
      id: id,
      action: action,
      onActionDone: (m) => message = m,
    );
    if (done != true) return null;
    return RowActionDone(
        message: message ?? '${action['label'] ?? tr('Done')}',
        changed: true);
  }
  if (action['requires_confirmation'] == true) {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(
          '${action['modal_heading'] ?? '${action['label'] ?? name}?'}',
        ),
        content: Text(
          '${action['modal_description'] ?? tr('Do you want to continue?')}',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(tr('Cancel')),
          ),
          FilledButton(
            key: const Key('confirm-action'),
            onPressed: () => Navigator.pop(ctx, true),
            child: Text('${action['label'] ?? tr('Continue')}'),
          ),
        ],
      ),
    );
    if (ok != true) return null;
  }
  final message = await admin.api.runAction(slug, id, name);
  return RowActionDone(message: message, changed: true);
}

/// Whether [url] points into this panel: it starts with the panel's path
/// (`schema['path']`, e.g. `/admin`) followed by `/`, `?` or nothing. A panel
/// served at the root has no such prefix, so its links stay external.
bool isPanelUrl(AdminController admin, String url) {
  var base = '${admin.schema['path'] ?? ''}';
  while (base.endsWith('/')) {
    base = base.substring(0, base.length - 1);
  }
  if (base.isEmpty || !url.startsWith(base)) return false;
  final rest = url.substring(base.length);
  return rest.isEmpty || rest.startsWith('/') || rest.startsWith('?');
}
