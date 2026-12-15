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
/// Returns null when nothing happened (cancelled, or no link). A failed run
/// throws the [ApiException] so each caller decides how to show it.
Future<RowActionDone?> runRowAction(
  BuildContext context, {
  required AdminController admin,
  required String slug,
  required String id,
  required Map<String, dynamic> action,
  Map<dynamic, dynamic>? links,
}) async {
  final name = '${action['name']}';
  if (action['link'] == true) {
    final url = links?[name]?.toString();
    if (url == null || url.isEmpty) return null;
    if (!await openLink(url)) {
      await Clipboard.setData(ClipboardData(text: url));
      return RowActionDone(message: tr('Link copied'));
    }
    return RowActionDone(refreshOnReturn: action['refresh_on_return'] == true);
  }
  if (action['has_form'] == true) {
    final done = await showResourceForm(
      context,
      admin: admin,
      slug: slug,
      id: id,
      action: action,
    );
    if (done != true) return null;
    return RowActionDone(
        message: '${action['label'] ?? 'Done'}', changed: true);
  }
  if (action['requires_confirmation'] == true) {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(
          '${action['modal_heading'] ?? '${action['label'] ?? name}?'}',
        ),
        content: Text(
          '${action['modal_description'] ?? 'Do you want to continue?'}',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(tr('Cancel')),
          ),
          FilledButton(
            key: const Key('confirm-action'),
            onPressed: () => Navigator.pop(ctx, true),
            child: Text('${action['label'] ?? 'Continue'}'),
          ),
        ],
      ),
    );
    if (ok != true) return null;
  }
  final message = await admin.api.runAction(slug, id, name);
  return RowActionDone(message: message, changed: true);
}
