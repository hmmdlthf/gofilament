import 'dart:async';
import 'i18n.dart';

import 'package:flutter/material.dart';
import 'responsive.dart';
import 'package:flutter/services.dart';
import 'package:golaravel/golaravel.dart';

import 'api.dart';
import 'history.dart';
import 'color_input.dart';
import 'components.dart';
import 'controller.dart';
import 'files.dart';
import 'form_editors.dart';
import 'help/guide_bridge.dart';
import 'format.dart';
import 'icons.dart';
import 'picture_choices.dart';
import 'relations.dart';
import 'signature.dart';

/// Opens the create / edit / view form of a resource. Resolves to true when a
/// record was saved. Its route carries its location as an
/// [AdminRouteLocation] (`/resources/<slug>/new`, `/resources/<slug>/<id>`
/// read-only, `/resources/<slug>/<id>/edit`), so walkthroughs see it; a
/// relation or action form's carries none.
Future<bool?> showResourceForm(
  BuildContext context, {
  required AdminController admin,
  required String slug,
  String? id,
  bool readOnly = false,
  String? relation,
  String? parentId,
  String? title,
  Map<String, dynamic>? action,
  VoidCallback? onView,
  ValueChanged<String>? onCreated,
  ValueChanged<String>? onActionDone,
  Map<String, String> fill = const {},
}) {
  // over the whole window, so in its sizes
  final wide = AdminFormFactor.ofWindow(context) != AdminFormFactor.phone;
  final theme = Theme.of(windowContext(context));
  final form = ResourceForm(
      admin: admin,
      slug: slug,
      id: id,
      readOnly: readOnly,
      relation: relation,
      parentId: parentId,
      title: title,
      action: action,
      onView: onView,
      onCreated: onCreated,
      onActionDone: onActionDone,
      fill: fill);
  // The form's location for walkthroughs; relation and action forms have
  // none (their dialog keeps the page's).
  final String? location = relation != null || action != null
      ? null
      : (id == null
          ? '/resources/$slug/new'
          : (readOnly ? '/resources/$slug/$id' : '/resources/$slug/$id/edit'));
  return showDialog<bool>(
    context: context,
    barrierDismissible: false,
    routeSettings: RouteSettings(
        arguments: location == null ? null : AdminRouteLocation(location)),
    builder: (ctx) => Theme(
      data: theme,
      child: wide
          ? Dialog(
              // With a help chat, the help button's column (16 + 56 + a gap)
              // stays free on both sides, so a tall form's Save is never
              // under the button.
              insetPadding: EdgeInsets.symmetric(
                  horizontal: admin.helpChatUrl == null ? 24 : 88,
                  vertical: 24),
              clipBehavior: Clip.antiAlias,
              child: ConstrainedBox(
                  constraints:
                      const BoxConstraints(maxWidth: 880, maxHeight: 820),
                  child: form),
            )
          : Dialog.fullscreen(child: form),
    ),
  );
}

/// Opens the form that creates a missing option of select [field] on
/// resource [slug] (the field's `create_option`). [prefill] goes into the
/// form's first text field, e.g. what the user typed in the picker. Returns
/// the new option, or null when cancelled.
Future<FieldOption?> showCreateOptionForm(
  BuildContext context, {
  required AdminController admin,
  required String slug,
  required String field,
  String? title,
  String? prefill,
}) async {
  final form = ResourceForm(
      admin: admin,
      slug: slug,
      createOptionField: field,
      title: title,
      prefill: prefill);
  final result = await showDialog<Object?>(
    context: context,
    barrierDismissible: false,
    builder: (ctx) => Dialog(
      insetPadding: const EdgeInsets.all(24),
      clipBehavior: Clip.antiAlias,
      child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 560, maxHeight: 640),
          child: form),
    ),
  );
  return result is FieldOption ? result : null;
}

/// Where a [ResourceForm] that isn't a resource's own reads and writes: a
/// step of a setup checklist, say.
abstract class ResourceFormSource {
  Future<FormPayload> load();
  Future<void> save(Map<String, dynamic> data);
  Future<List<FieldOption>> options(String field, String query);
  Future<Map<String, dynamic>> upload(
      String field, String filename, Uint8List bytes,
      {UploadProgress? onProgress, Future<void>? cancel});
}

/// The buttons under a [ResourceForm] inside a page. [save] is null while the
/// form can't be saved: loading, saving, or read only.
typedef ResourceFormFooter = Widget Function(
    BuildContext context, VoidCallback? save, bool saving);

/// A form rendered from the server's description of the resource form.
class ResourceForm extends StatefulWidget {
  const ResourceForm(
      {super.key,
      required this.admin,
      required this.slug,
      this.id,
      this.readOnly = false,
      this.relation,
      this.parentId,
      this.title,
      this.action,
      this.createOptionField,
      this.prefill,
      this.onView,
      this.onCreated,
      this.onActionDone,
      this.fill = const {}})
      : source = null,
        footer = null,
        onSaved = null;

  /// A form that sits in a page instead of a dialog, and reads and writes
  /// through [source]. [slug] only names it for walkthroughs.
  const ResourceForm.inline(
      {super.key,
      required this.admin,
      required this.slug,
      required ResourceFormSource this.source,
      required ResourceFormFooter this.footer,
      this.onSaved})
      : id = null,
        readOnly = false,
        relation = null,
        parentId = null,
        title = null,
        action = null,
        createOptionField = null,
        prefill = null,
        onView = null,
        onCreated = null,
        onActionDone = null,
        fill = const {};

  final ResourceFormSource? source;
  final ResourceFormFooter? footer;

  /// Told after an inline form was saved.
  final VoidCallback? onSaved;

  final AdminController admin;
  final String slug;

  /// Record id (the related row's id when [relation] is set).
  final String? id;
  final bool readOnly;

  /// When set, the form edits a row of this relation of record [parentId]
  /// instead of a record of the resource itself.
  final String? relation;
  final String? parentId;

  /// Singular name shown in the title; defaults to the resource model name.
  final String? title;

  /// When set, the form collects the input of this row action (its metadata
  /// from the schema) and runs it on record [id] instead of saving.
  final Map<String, dynamic>? action;

  /// When set, the form creates a missing option of this select field of
  /// the resource (see [showCreateOptionForm]) and closes with the new
  /// [FieldOption].
  final String? createOptionField;

  /// Values for a new record, by field, such as those of a create link.
  final Map<String, String> fill;

  /// Text for the first text field of a new record (create option).
  final String? prefill;

  /// When set, an edit form shows View in its toolbar: it closes the form,
  /// then calls this to open the record's view page.
  final VoidCallback? onView;

  /// Told the new record's id, just before the form closes.
  final ValueChanged<String>? onCreated;

  /// Gets what the server said when an action was done, before the form
  /// closes.
  final ValueChanged<String>? onActionDone;

  @override
  State<ResourceForm> createState() => _ResourceFormState();
}

class _ResourceFormState extends State<ResourceForm> {
  final _formKey = GlobalKey<FormState>();
  final Map<String, TextEditingController> _text = {};
  final Map<String, dynamic> _values = {};
  final Map<String, String> _labels = {};
  final List<Map<String, dynamic>> _fields = [];

  FormPayload? _payload;
  String? _loadError;
  String? _saveError;

  /// Errors the server reported per field (422 `errors`), keyed by field
  /// name, or `<repeater>.<row>.<field>` inside repeater rows. Shown on the
  /// fields themselves and cleared as a field is edited.
  Map<String, String> _fieldErrors = const {};

  /// The version the form was loaded with (see FormPayload.version), and
  /// whether the last save hit a newer change.
  String? _version;
  bool _conflict = false;
  bool _saving = false;

  /// The field button that is running, as `<field>.<action>`.
  String? _runningAction;

  /// What the last field button said, shown under it: the form is a dialog,
  /// so a snack bar would sit behind it. [before] holds the values it
  /// replaced, for Undo.
  ({
    String field,
    String text,
    bool error,
    Map<String, dynamic>? before,
  })? _notice;

  /// Set when this form created a record and turned into its edit form
  /// (the resource's after_create is "edit").
  String? _createdId;

  /// The record (or related row) being edited.
  String? get _id => widget.id ?? _createdId;

  bool get _isInline => widget.source != null;
  bool get _isEdit => _id != null || _isInline;
  bool get _isRelation => widget.relation != null && widget.parentId != null;
  bool get _isAction => widget.action != null;
  bool get _isCreateOption => widget.createOptionField != null;

  Future<List<FieldOption>> _searchOptions(String field, String query) =>
      _isInline
          ? widget.source!.options(field, query)
          : _isRelation
          ? widget.admin.api.relationOptions(
              widget.slug, widget.parentId!, widget.relation!, field, query)
          : widget.admin.api.options(widget.slug, field, query);
  bool get _locked =>
      !_isAction &&
      (widget.readOnly || (_isEdit && _payload?.abilities['update'] != true));

  static const _textTypes = {
    'text',
    'email',
    'password',
    'number',
    'tel',
    'url',
    'textarea',
    'markdown',
    'code',
    'rich_text',
    'tags',
    'color',
    'time',
  };

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    for (final c in _text.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final api = widget.admin.api;
      final payload = _isInline
          ? await widget.source!.load()
          : _isCreateOption
          ? await api.createOptionForm(widget.slug, widget.createOptionField!)
          : _isAction
              ? (_isRelation
                  ? await api.relationActionForm(widget.slug, widget.parentId!,
                      widget.relation!, widget.id!, '${widget.action!['name']}')
                  : await api.actionForm(widget.slug, widget.id ?? '',
                      '${widget.action!['name']}'))
              : _isRelation
                  ? await api.relationForm(
                      widget.slug, widget.parentId!, widget.relation!,
                      childId: _id)
                  : await api.form(widget.slug, id: _id, fill: widget.fill);
      _collectFields(payload.schema);
      for (final f in _fields) {
        final name = '${f['name']}';
        final type = '${f['type']}';
        var value = payload.state.containsKey(name)
            ? payload.state[name]
            : (payload.isEdit ? null : f['default']);
        if (type == 'toggle') {
          value = value == true || value == 'true' || value == 1;
        }
        if (type == 'checkbox_list') {
          value = value is List ? value.map((e) => '$e').toList() : <String>[];
        }
        if (type == 'tags' && value is List) value = value.join(', ');
        if (type == 'repeater') {
          value = value is List
              ? value
                  .whereType<Map>()
                  .map((m) => Map<String, dynamic>.from(m))
                  .toList()
              : <Map<String, dynamic>>[];
        }

        if (type == 'key_value') {
          value = value is Map
              ? Map<String, dynamic>.from(value)
              : <String, dynamic>{};
        }
        if (type == 'password') value = null; // never prefilled
        if (_textTypes.contains(type)) {
          _text[name] = TextEditingController(text: displayValue(value));
        } else if (type == 'select' || type == 'radio') {
          _values[name] = value == null ? null : displayValue(value);
        } else {
          _values[name] = value;
        }
      }
      _labels.addAll(payload.optionLabels);
      final prefill = widget.prefill?.trim() ?? '';
      if (prefill.isNotEmpty) {
        final first = _fields.where((f) => '${f['type']}' == 'text');
        if (first.isNotEmpty) {
          _text['${first.first['name']}']?.text = prefill;
        }
      }
      _version = payload.version;
      if (mounted) setState(() => _payload = payload);
    } on ApiException catch (e) {
      if (mounted) setState(() => _loadError = e.message);
    } catch (_) {
      if (mounted) {
        setState(() =>
            _loadError = tr('Could not load the form. Please try again.'));
      }
    }
  }

  void _collectFields(List<dynamic> nodes) {
    for (final n in nodes.whereType<Map>()) {
      if (n['kind'] == 'field' && n['name'] != null) {
        _fields.add(Map<String, dynamic>.from(n));
      }
      if (n['kind'] == 'repeater' && n['name'] != null) {
        _fields.add({...Map<String, dynamic>.from(n), 'type': 'repeater'});
      }
      if (n['children'] is List && n['kind'] != 'repeater') {
        _collectFields(n['children'] as List);
      }
    }
  }

  Map<String, dynamic> _collect() {
    final data = <String, dynamic>{};
    final hidden =
        _payload == null ? const <String>{} : _hiddenFields(_payload!.schema);
    for (final f in _fields) {
      final name = '${f['name']}';
      final type = '${f['type']}';
      if (hidden.contains(name)) continue;
      if (f['disabled'] == true ||
          (_isAction && const {'file', 'image'}.contains(type))) {
        continue;
      }
      if (const {'custom', 'repeater', 'key_value', 'file', 'image'}
          .contains(type)) {
        data[name] = _values[name];
      } else if (_textTypes.contains(type)) {
        final text = _text[name]?.text ?? '';
        if (type == 'password' && text.isEmpty) continue; // unchanged
        if (type == 'number') {
          data[name] = text.trim().isEmpty
              ? ''
              : (num.tryParse(text.trim()) ?? text.trim());
        } else {
          data[name] = type == 'textarea' ||
                  type == 'markdown' ||
                  type == 'code' ||
                  type == 'rich_text'
              ? text
              : text.trim();
        }
      } else {
        data[name] = _values[name] ?? (type == 'toggle' ? false : '');
      }
    }
    return data;
  }

  Future<void> _save() async {
    if (_saving || !(_formKey.currentState?.validate() ?? false)) return;
    setState(() {
      _saving = true;
      _saveError = null;
      _fieldErrors = const {};
    });
    try {
      final data = _collect();
      if (_isInline) {
        await widget.source!.save(data);
        if (mounted) widget.onSaved?.call();
        return;
      }
      if (_isCreateOption) {
        final option = await widget.admin.api
            .createOption(widget.slug, widget.createOptionField!, data);
        if (mounted) Navigator.of(context).pop(option);
        return;
      }
      if (_isAction) {
        final String message;
        if (_isRelation) {
          message = await widget.admin.api.runRelationRowAction(
              widget.slug,
              widget.parentId!,
              widget.relation!,
              widget.id!,
              '${widget.action!['name']}',
              data);
        } else {
          message = await widget.admin.api.runAction(
              widget.slug, widget.id ?? '', '${widget.action!['name']}', data);
        }
        widget.onActionDone?.call(message);
        if (mounted) Navigator.of(context).pop(true);
        return;
      }
      if (_isEdit) {
        if (_isRelation) {
          await widget.admin.api.relationUpdate(
              widget.slug,
              widget.parentId!,
              widget.relation!,
              _id!,
              {...data, if (_version != null) '_version': _version});
        } else {
          await widget.admin.api.update(widget.slug, _id!,
              {...data, if (_version != null) '_version': _version});
        }
      } else {
        if (_isRelation) {
          await widget.admin.api.relationCreate(
              widget.slug, widget.parentId!, widget.relation!, data);
        } else {
          final id = await widget.admin.api.create(widget.slug, data);
          if (id != null) {
            if (widget.admin.resourceMeta(widget.slug)['after_create'] ==
                'edit') {
              if (mounted) _reopenAsEdit(id);
              return;
            }
            widget.onCreated?.call(id);
          }
        }
      }
      if (mounted) Navigator.of(context).pop(true);
    } on ApiException catch (e) {
      if (mounted) {
        final errs = e.body?['errors'];
        setState(() {
          _fieldErrors = errs is Map
              ? {
                  for (final en in errs.entries)
                    if (en.value != null) '${en.key}': '${en.value}'
                }
              : const {};
          _saveError = _fieldErrors.isEmpty
              ? e.message
              : (_fieldErrors.length == 1
                  ? tr('Please correct the field marked in red.')
                  : tr('Please correct the {n} fields marked in red.',
                      {'n': _fieldErrors.length}));
          _conflict = e.isConflict;
          // Saving again overwrites the other change on purpose.
          if (e.isConflict && e.body?['version'] != null) {
            _version = '${e.body!['version']}';
          }
        });
        if (_fieldErrors.isNotEmpty) _revealFirstError();
      }
    } catch (_) {
      if (mounted) {
        setState(() => _saveError = tr('Could not save. Please try again.'));
      }
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  /// The label of an error key: the field's label, or "Items, row 2: SKU"
  /// inside a repeater.
  String _errorLabel(String key) {
    String labelOf(Map<String, dynamic>? f, String name) =>
        '${f?['label'] ?? humanize(name)}';
    Map<String, dynamic>? fieldNamed(List<dynamic>? nodes, String name) {
      for (final raw in (nodes ?? const []).whereType<Map>()) {
        final n = Map<String, dynamic>.from(raw);
        if (n['name'] == name &&
            (n['kind'] == 'field' || n['kind'] == 'repeater')) {
          return n;
        }
        if (n['kind'] != 'repeater') {
          final found = fieldNamed(n['children'] as List?, name);
          if (found != null) return found;
        }
      }
      return null;
    }

    final parts = key.split('.');
    final top = fieldNamed(_payload?.schema, parts.first);
    if (parts.length >= 3 && int.tryParse(parts[1]) != null) {
      final child =
          fieldNamed(top?['children'] as List?, parts.sublist(2).join('.'));
      return tr('{list}, row {row}: {field}', {
        'list': labelOf(top, parts.first),
        'row': int.parse(parts[1]) + 1,
        'field': labelOf(child, parts.sublist(2).join('.')),
      });
    }
    return labelOf(top, key);
  }

  /// Scrolls the first field with a server error into view.
  void _revealFirstError() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || _fieldErrors.isEmpty) return;
      final first = _fieldErrors.keys.first;
      final wanted = {
        Key('field-$first'),
        Key('field-${first.split('.').first}'),
      };
      Element? hit;
      void visit(Element e) {
        if (hit != null) return;
        if (wanted.contains(e.widget.key)) {
          hit = e;
          return;
        }
        e.visitChildElements(visit);
      }

      context.visitChildElements(visit);
      final target = hit;
      if (target != null) {
        Scrollable.ensureVisible(target,
            alignment: 0.2, duration: const Duration(milliseconds: 250));
      }
    });
  }

  /// Drops the server error of [name] once the user changes the field.
  void _clearError(String name) {
    if (!_fieldErrors.containsKey(name)) return;
    setState(() => _fieldErrors = {..._fieldErrors}..remove(name));
  }

  /// Turns the create form into the edit form of the record it created, so
  /// its relations can be filled in at once.
  void _reopenAsEdit(String id) {
    for (final c in _text.values) {
      c.dispose();
    }
    setState(() {
      _text.clear();
      _values.clear();
      _labels.clear();
      _fields.clear();
      _notice = null;
      _createdId = id;
      _payload = null;
      _version = null;
    });
    ScaffoldMessenger.maybeOf(context)
      ?..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(tr('Created'))));
    _load();
  }

  /// Closing after this form created a record still reports a save, so the
  /// list behind it reloads.
  void _close() => Navigator.of(context).pop(_createdId != null);

  // ------------------------------------------------------------------ build

  /// What went wrong with the last save.
  Widget _errorBox(ThemeData theme) => Container(
                key: const Key('form-error'),
                margin: const EdgeInsets.only(bottom: 16),
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: theme.colorScheme.error.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(_saveError!,
                          style: TextStyle(color: theme.colorScheme.error)),
                      for (final en in _fieldErrors.entries)
                        Padding(
                          padding: const EdgeInsets.only(top: 4),
                          child: Text('• ${_errorLabel(en.key)}: ${en.value}',
                              key: Key('form-error-${en.key}'),
                              style: TextStyle(color: theme.colorScheme.error)),
                        ),
                      if (_conflict)
                        Padding(
                          padding: const EdgeInsets.only(top: 8),
                          child: Wrap(spacing: 8, children: [
                            OutlinedButton(
                              key: const Key('conflict-reload'),
                              onPressed: () {
                                setState(() {
                                  _conflict = false;
                                  _saveError = null;
                                  _payload = null;
                                });
                                _load();
                              },
                              child: Text(tr('Reload')),
                            ),
                            FilledButton(
                              key: const Key('conflict-overwrite'),
                              style: FilledButton.styleFrom(
                                  backgroundColor: theme.colorScheme.error),
                              onPressed: _saving ? null : _save,
                              child: Text(tr('Overwrite')),
                            ),
                          ]),
                        ),
                    ]),
              );

  /// The form as part of a page: no dialog title, and the page scrolls.
  Widget _buildInline(BuildContext context) {
    final ready = _payload != null;
    return Form(
      key: _formKey,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          if (_loadError != null)
            Padding(
                padding: const EdgeInsets.symmetric(vertical: 24),
                child: Text(_loadError!))
          else if (!ready)
            const Padding(
                padding: EdgeInsets.all(40),
                child: Center(child: CircularProgressIndicator()))
          else ...[
            if (_saveError != null) _errorBox(Theme.of(context)),
            ..._nodes(context, _payload!.schema, 1),
          ],
          widget.footer!(
              context, !ready || _locked || _saving ? null : _save, _saving),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (_isInline) return _buildInline(context);
    final phone = AdminSizes.of(context).isPhone;
    final theme = Theme.of(context);
    final model = widget.title ??
        '${widget.admin.resource(widget.slug)?['model_name'] ?? ''}';
    final title = _isCreateOption
        ? (widget.title ?? tr('Create'))
        : _isAction
            ? '${widget.action!['modal_heading'] ?? widget.action!['label'] ?? ''}'
            : (widget.readOnly
                ? model
                : (_isEdit
                    ? tr('Edit {name}', {'name': model})
                    : tr('New {name}', {'name': model})));

    Widget body;
    if (_loadError != null) {
      body = Center(
          child: Padding(
              padding: const EdgeInsets.all(24), child: Text(_loadError!)));
    } else if (_payload == null) {
      body = const Center(
          child: Padding(
              padding: EdgeInsets.all(40), child: CircularProgressIndicator()));
    } else {
      body = Form(
        key: _formKey,
        child: ListView(
          padding: EdgeInsets.all(phone ? 16 : 20),
          shrinkWrap: true,
          children: [
            if (_saveError != null) _errorBox(theme),
            ..._nodes(context, _payload!.schema, 1),
            if (!_isRelation && !_isAction && _isEdit)
              RelationPanels(
                  admin: widget.admin,
                  slug: widget.slug,
                  key: ValueKey('relations-$_id'),
                  parentId: _id!,
                  readOnly: _locked),
          ],
        ),
      );
    }

    final cancelText = _locked ? tr('Close') : tr('Cancel');
    final cancel = GuideTarget.button(
      key: 'form.${widget.slug}.cancel',
      label: cancelText,
      safe: true,
      onPressed: _close,
      builder: (_, onPressed) => OutlinedButton(
        onPressed: onPressed,
        child: Text(cancelText),
      ),
    );
    final saveText = _isAction
        ? '${widget.action!['label'] ?? tr('Run')}'
        : (_isEdit ? tr('Save changes') : tr('Create'));
    final save = !_locked && _payload != null
        ? GuideTarget.button(
            key: 'form.${widget.slug}.save',
            label: saveText,
            onPressed: _saving ? null : _save,
            builder: (_, onPressed) => FilledButton(
              key: const Key('form-save'),
              onPressed: onPressed,
              child: _saving
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2))
                  : Text(saveText),
            ),
          )
        : null;

    // a back gesture after this form created a record still reports it
    return PopScope(
      canPop: _createdId == null,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _close();
      },
      child: Material(
        color: theme.colorScheme.surface,
        child: SafeArea(
          // full-screen on a phone: keep clear of the status bar and home bar
          top: phone,
          bottom: phone,
          left: phone,
          right: phone,
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Padding(
              padding: phone
                  ? const EdgeInsetsDirectional.fromSTEB(16, 6, 4, 6)
                  : const EdgeInsetsDirectional.fromSTEB(20, 12, 8, 12),
              child: Row(children: [
                Expanded(
                  child: Text(title.trim(),
                      maxLines: phone ? 1 : 2,
                      overflow: TextOverflow.ellipsis,
                      style: (phone
                              ? theme.textTheme.titleMedium
                                  ?.copyWith(fontSize: 17)
                              : theme.textTheme.titleLarge)
                          ?.copyWith(fontWeight: FontWeight.w700)),
                ),
                if (_isEdit &&
                    !_isRelation &&
                    !_isAction &&
                    widget.admin.can(widget.slug, 'history'))
                  IconButton(
                    key: const Key('form-history'),
                    tooltip: tr('History'),
                    icon: const Icon(Icons.history),
                    onPressed: () => showRecordHistory(context,
                        api: widget.admin.api, slug: widget.slug, id: _id!),
                  ),
                if (_isEdit &&
                    !_isRelation &&
                    !_isAction &&
                    widget.onView != null)
                  IconButton(
                    key: const Key('form-view'),
                    tooltip: tr('View'),
                    icon: const Icon(Icons.visibility_outlined),
                    onPressed: () {
                      _close();
                      widget.onView!();
                    },
                  ),
                IconButton(
                  key: const Key('form-close'),
                  tooltip: tr('Close'),
                  icon: const Icon(Icons.close),
                  onPressed: _close,
                ),
              ]),
            ),
            if (_isAction &&
                '${widget.action!['modal_description'] ?? ''}'.isNotEmpty)
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 12),
                child: Text('${widget.action!['modal_description']}',
                    style: theme.textTheme.bodyMedium
                        ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
              ),
            const Divider(),
            Flexible(child: body),
            const Divider(),
            Padding(
              padding: EdgeInsets.all(phone ? 12 : 14),
              child: phone
                  ? Row(children: [
                      Expanded(child: cancel),
                      if (save != null) ...[
                        const SizedBox(width: 10),
                        Expanded(flex: 2, child: save),
                      ],
                    ])
                  : Row(mainAxisAlignment: MainAxisAlignment.end, children: [
                      cancel,
                      if (save != null) ...[const SizedBox(width: 10), save],
                    ]),
            ),
          ]),
        ),
      ),
    );
  }

  /// Whether a node's `visible_when` condition (forms.VisibleWhen) holds for
  /// the values being edited.
  bool _visible(Map<String, dynamic> node) {
    if (_isEdit && node['hidden_on_edit'] == true) return false;
    final cond = node['visible_when'];
    if (cond is! Map) return true;
    final field = '${cond['field']}';
    final want = (cond['values'] as List? ?? const []).map((v) => '$v').toSet();
    final value =
        _values.containsKey(field) ? _values[field] : _text[field]?.text;
    final have = value is List ? value.map((v) => '$v') : ['${value ?? ''}'];
    return have.any(want.contains);
  }

  /// Names of the fields under hidden `visible_when` nodes, left out of saves.
  Set<String> _hiddenFields(List<dynamic> nodes, [bool hidden = false]) {
    final out = <String>{};
    for (final raw in nodes.whereType<Map>()) {
      final node = Map<String, dynamic>.from(raw);
      final h = hidden || !_visible(node);
      if (h && node['kind'] == 'field' && node['name'] != null) {
        out.add('${node['name']}');
      }
      if (node['children'] is List) {
        out.addAll(_hiddenFields(node['children'] as List, h));
      }
    }
    return out;
  }

  /// Lays [nodes] out in a grid of [columns] columns (one column on narrow screens).
  List<Widget> _nodes(BuildContext context, List<dynamic> nodes, int columns) {
    final items = <(int, Widget)>[];
    for (final raw in nodes.whereType<Map>()) {
      final node = Map<String, dynamic>.from(raw);
      if (!_visible(node)) continue;
      final widget = _node(context, node);
      if (widget == null) continue;
      final span = (node['column_span'] as num?)?.toInt() ?? 1;
      final full = node['kind'] != 'field' ||
          const {'textarea', 'markdown', 'rich_text', 'code'}
              .contains(node['type']);
      items.add((full ? columns : span.clamp(1, columns), widget));
    }
    if (columns <= 1) {
      return [
        for (final (_, w) in items)
          Padding(padding: const EdgeInsets.only(bottom: 14), child: w)
      ];
    }
    return [
      LayoutBuilder(builder: (context, c) {
        final cols = c.maxWidth < 520 ? 1 : columns;
        const gap = 14.0;
        final unit = (c.maxWidth - gap * (cols - 1)) / cols;
        return Wrap(spacing: gap, runSpacing: 14, children: [
          for (final (span, w) in items)
            SizedBox(
                width: cols == 1
                    ? c.maxWidth
                    : unit * span.clamp(1, cols) +
                        gap * (span.clamp(1, cols) - 1),
                child: w),
        ]);
      }),
      const SizedBox(height: 14),
    ];
  }

  Widget? _node(BuildContext context, Map<String, dynamic> node) {
    final theme = Theme.of(context);
    final children =
        node['children'] is List ? node['children'] as List : const [];

    Widget titled(String? heading, String? description, List<Widget> content) {
      return Container(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 2),
        decoration: BoxDecoration(
          border: Border.all(color: theme.dividerColor),
          borderRadius: BorderRadius.circular(12),
        ),
        child:
            Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          if (heading != null && heading.isNotEmpty)
            Text(heading,
                style: theme.textTheme.titleSmall
                    ?.copyWith(fontWeight: FontWeight.w700)),
          if (description != null && description.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 2),
              child: Text(description,
                  style: theme.textTheme.bodySmall
                      ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
            ),
          if ((heading ?? '').isNotEmpty || (description ?? '').isNotEmpty)
            const SizedBox(height: 14),
          ...content,
        ]),
      );
    }

    switch ('${node['kind']}') {
      case 'field':
        final editor = _field(context, node);
        return editor == null
            ? null
            : _withActions(context, node, _mark(node, editor));
      case 'section':
        return titled(
            node['heading'] as String?,
            node['description'] as String?,
            _nodes(context, children, (node['columns'] as num?)?.toInt() ?? 1));
      case 'fieldset':
        return titled(
            node['heading'] as String?, null, _nodes(context, children, 1));
      case 'grid':
        return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: _nodes(context, children,
                ((node['columns'] as num?)?.toInt() ?? 2).clamp(1, 6)));
      case 'split':
        return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: _nodes(context, children, children.length.clamp(1, 3)));
      case 'tabs':
      case 'wizard':
        final steps = children.whereType<Map>().toList();
        return FormSteps(
          wizard: node['kind'] == 'wizard',
          labels: [for (final s in steps) '${s['label'] ?? s['name'] ?? ''}'],
          children: [
            for (final s in steps)
              Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                mainAxisSize: MainAxisSize.min,
                children: [
                  if ((s['description'] as String?)?.isNotEmpty == true)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: Text('${s['description']}',
                          style: theme.textTheme.bodySmall),
                    ),
                  ..._nodes(
                      context,
                      s['children'] is List ? s['children'] as List : const [],
                      1),
                ],
              ),
          ],
        );
      case 'repeater':
        final name = '${node['name']}';
        return _mark(
            node,
            RepeaterEditor(
          fileEditor: _isAction
              ? null
              : (field, value, enabled, onChanged) => _fileEditor(field, value,
                  enabled: enabled,
                  required: field['required'] == true && value == null,
                  onChanged: onChanged),
          selectEditor: _isAction ? null : _rowSelect,
          node: node,
          items: (_values[name] as List?)?.cast<Map<String, dynamic>>() ??
              const [],
          enabled: !_locked && node['disabled'] != true,
          errors: {
            for (final en in _fieldErrors.entries)
              if (en.key == name || en.key.startsWith('$name.'))
                en.key.substring(name.length).replaceFirst('.', ''): en.value
          },
          onChanged: (items) => _values[name] = items,
        ));
    }
    return null;
  }

  /// Field [f]'s [editor] with the field's buttons (forms.FieldAction) under
  /// it. Only a resource's own create and edit form has them.
  Widget _withActions(
    BuildContext context,
    Map<String, dynamic> f,
    Widget editor,
  ) {
    final actions = f['actions'];
    if (actions is! List ||
        actions.isEmpty ||
        _locked ||
        _isRelation ||
        _isAction ||
        _isCreateOption ||
        _isInline ||
        f['disabled'] == true) {
      return editor;
    }
    final name = '${f['name']}';
    final theme = Theme.of(context);
    final notice = _notice?.field == name ? _notice : null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        editor,
        const SizedBox(height: 6),
        Wrap(
          spacing: 8,
          runSpacing: 6,
          children: [
            for (final a in actions.whereType<Map>())
              Tooltip(
                message: '${a['lock']?['hint'] ?? a['tooltip'] ?? ''}',
                child: OutlinedButton.icon(
                  key: Key('field-action-$name-${a['name']}'),
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    // grey, but it still says why when pressed: phones have
                    // nothing to point with
                    foregroundColor:
                        a['lock'] is Map ? theme.disabledColor : null,
                  ),
                  onPressed: _runningAction != null || _saving
                      ? null
                      : a['lock'] is Map
                          ? () => _openLock(name, a)
                          : () => _runFieldAction(
                            name,
                            '${a['name']}',
                            '${a['confirm'] ?? ''}',
                          ),
                  icon: _runningAction == '$name.${a['name']}'
                      ? const SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Icon(
                          a['lock'] is Map
                              ? Icons.lock_outline
                              : adminIcon(
                                  '${a['icon'] ?? ''}',
                                  fallback: Icons.bolt_outlined,
                                ),
                          size: 18,
                        ),
                  label: Text('${a['label'] ?? humanize('${a['name']}')}'),
                ),
              ),
          ],
        ),
        if (notice != null)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    notice.text,
                    key: Key('field-notice-$name'),
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: notice.error
                          ? theme.colorScheme.error
                          : theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
                if (notice.before != null)
                  TextButton(
                    key: Key('field-undo-$name'),
                    onPressed: () {
                      _fill(notice.before!);
                      setState(() => _notice = null);
                    },
                    child: Text(tr('Undo')),
                  ),
              ],
            ),
          ),
      ],
    );
  }

  /// Says why button [a] of [field] is locked (forms.ActionLock), with what
  /// the user can do about it.
  Future<void> _openLock(String field, Map a) async {
    final lock = a['lock'] as Map;
    final button = '${lock['button'] ?? ''}';
    final help = '${lock['help'] ?? ''}';
    final go = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('${a['label'] ?? humanize('${a['name']}')}'),
        content: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Text(help.isEmpty ? '${lock['hint'] ?? ''}' : help),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(tr(button.isEmpty ? 'Close' : 'Cancel')),
          ),
          if (button.isNotEmpty)
            FilledButton(
              key: const Key('field-action-unlock'),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(button),
            ),
        ],
      ),
    );
    if (go != true || !mounted) return;
    final out = await _runFieldAction(field, '${a['name']}', '', unlock: true);
    if (out?.lock != null && mounted) setState(() => a['lock'] = out!.lock);
  }

  Future<FieldActionResult?> _runFieldAction(
    String field,
    String action,
    String confirm, {
    bool unlock = false,
  }) async {
    if (confirm.isNotEmpty) {
      final go = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          content: Text(confirm),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx, false),
              child: Text(tr('Cancel')),
            ),
            FilledButton(
              key: const Key('field-action-confirm'),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(tr('Continue')),
            ),
          ],
        ),
      );
      if (go != true || !mounted) return null;
    }
    setState(() {
      _runningAction = '$field.$action';
      _notice = null;
    });
    void say(
      String text, {
      bool error = false,
      Map<String, dynamic>? before,
    }) {
      if (!mounted) return;
      setState(() =>
          _notice = (field: field, text: text, error: error, before: before));
    }

    try {
      final out = await widget.admin.api.runFieldAction(
        widget.slug,
        field,
        action,
        _collect(),
        id: _id,
        unlock: unlock,
      );
      if (!mounted) return null;
      setState(() => _runningAction = null);
      _madeFiles.addAll(out.files);
      final before = _fill(out.set);
      if (before.isNotEmpty) {
        say(
          out.message.isEmpty ? tr('Filled in. Save to keep it.') : out.message,
          before: before,
        );
      } else if (out.message.isNotEmpty) {
        say(out.message);
      }
      if (out.copy != null && out.copy!.texts.isNotEmpty) {
        await showDialog<void>(
          context: context,
          builder: (_) => CopyTextsDialog(texts: out.copy!),
        );
      }
      return out;
    } on ApiException catch (e) {
      say(e.message, error: true);
    } catch (_) {
      say(tr('Something went wrong. Please try again.'), error: true);
    } finally {
      if (mounted) setState(() => _runningAction = null);
    }
    return null;
  }

  /// Puts [values] into the form's fields and returns what they replaced.
  /// Names the form doesn't have, and disabled fields, are left out.
  Map<String, dynamic> _fill(Map<String, dynamic> values) {
    final before = <String, dynamic>{};
    setState(() {
      for (final f in _fields) {
        final name = '${f['name']}';
        if (!values.containsKey(name) || f['disabled'] == true) continue;
        final type = '${f['type']}';
        final value = values[name];
        final text = _text[name];
        if (text != null) {
          before[name] = text.text;
          text.text = displayValue(value);
        } else {
          before[name] = _values[name];
          _values[name] = switch (type) {
            'select' || 'radio' => value == null ? null : displayValue(value),
            'toggle' => value == true,
            'checkbox_list' =>
              value is List ? value.map((e) => '$e').toList() : <String>[],
            _ => value,
          };
        }
      }
      if (before.keys.any(_fieldErrors.containsKey)) {
        _fieldErrors = {..._fieldErrors}
          ..removeWhere((k, _) => before.containsKey(k));
      }
    });
    return before;
  }

  /// The options of field [name] as picture cards.
  Widget _pictures(
    String name,
    List<FieldOption> options, {
    required bool Function(FieldOption) isSelected,
    required ValueChanged<FieldOption>? onTap,
  }) =>
      Padding(
        padding: const EdgeInsets.only(top: 6),
        child: PictureChoices(
          choices: [
            for (final o in options)
              PictureChoice(
                key: Key('option-$name-${o.value}'),
                label: o.label,
                description: o.description ?? '',
                image: o.image ?? '',
              ),
          ],
          isSelected: (i) => isSelected(options[i]),
          onTap: onTap == null ? null : (i) => onTap(options[i]),
        ),
      );

  /// The picker of select [f] in a repeater's row.
  Widget _rowSelect(
    Map<String, dynamic> f,
    dynamic value,
    bool enabled,
    String? errorText,
    ValueChanged<dynamic> onChanged,
  ) {
    final name = '${f['name']}';
    final label = '${f['label'] ?? humanize(name)}';
    final required = f['required'] == true;
    final current = value == null ? null : displayValue(value);
    return _SelectInput(
      search: (q) => _searchOptions(name, q),
      field: f,
      value: current,
      valueLabel: _labels['$name:$current'],
      enabled: enabled,
      decoration: InputDecoration(
        labelText: required ? '$label *' : label,
        enabled: enabled,
        errorText: errorText,
        errorMaxLines: 3,
      ),
      validator: (v) => required && (v == null || v.isEmpty)
          ? '$label is required'
          : null,
      onChanged: (v, label) {
        if (label != null) _labels['$name:$v'] = label;
        onChanged(v);
      },
    );
  }

  /// Field [f]'s [editor] marked for walkthroughs as
  /// `form.<slug>.<name>`: a text-like field as `text`, `number` or
  /// `textarea` (a password as private), a toggle as a checkbox, a select
  /// or radio with its options as a choice. Any other editor, a select
  /// searched on the server and a field the user cannot change are marked
  /// for pointing only.
  Widget _mark(Map<String, dynamic> f, Widget editor) {
    final name = '${f['name']}';
    final type = '${f['type']}';
    final key = 'form.${widget.slug}.$name';
    final label = '${f['label'] ?? humanize(name)}';
    final text = _text[name];
    if (_locked || f['disabled'] == true) {
      return GuideTarget.custom(key: key, label: label, child: editor);
    }
    if (text != null && _textTypes.contains(type)) {
      return GuideTarget.text(
        key: key,
        controller: text,
        label: label,
        kind: switch (type) {
          'number' => 'number',
          'textarea' || 'markdown' || 'code' || 'rich_text' => 'textarea',
          _ => 'text',
        },
        private: type == 'password',
        // as typing does: the field's limits hold (a number the field
        // would not take is refused, a longer text is cut to max_length,
        // as pasting does) and its error clears
        onFill: (value) {
          if (type == 'number' && !RegExp(r'^[0-9.\-]*$').hasMatch(value)) {
            return false;
          }
          final max = (f['max_length'] as num?)?.toInt() ?? 0;
          final v = max > 0 && value.characters.length > max
              ? value.characters.take(max).toString()
              : value;
          text.value = TextEditingValue(
              text: v, selection: TextSelection.collapsed(offset: v.length));
          _clearError(name);
          return true;
        },
        child: editor,
      );
    }
    if (type == 'toggle') {
      return GuideTarget.checkbox(
        key: key,
        label: label,
        value: _values[name] == true,
        onChanged: (v) {
          setState(() => _values[name] = v);
          _clearError(name);
        },
        child: editor,
      );
    }
    if ((type == 'select' || type == 'radio') && f['remote'] != true) {
      final options =
          FieldOption.listFrom(f['options']).where((o) => o.value.isNotEmpty);
      final value = _values[name] as String?;
      final chosen = options.where((o) => o.value == value);
      return GuideTarget.choice(
        key: key,
        label: label,
        kind: type,
        choices: [for (final o in options) o.label],
        value: chosen.isEmpty ? null : chosen.first.label,
        onChoose: (choice) {
          final o = options.firstWhere((o) => o.label == choice);
          setState(() {
            _values[name] = o.value;
            _labels[name] = o.label;
          });
          _clearError(name);
        },
        child: editor,
      );
    }
    return GuideTarget.custom(key: key, label: label, child: editor);
  }

  /// The stored files the form was loaded with, from every file field
  /// (repeater rows included): the editors look files up by value.
  List<StoredFile> get _storedFiles =>
      [
        ..._madeFiles,
        for (final list in (_payload?.files ?? const {}).values) ...list,
      ];

  /// Files that buttons under fields made since the form was opened.
  final List<StoredFile> _madeFiles = [];

  /// A file field editor that uploads to this form's endpoint (the
  /// resource's, or the relation's).
  Widget _fileEditor(Map<String, dynamic> f, dynamic value,
      {Key? key,
      required bool enabled,
      required bool required,
      required ValueChanged<dynamic> onChanged}) {
    final name = '${f['name']}';
    final api = widget.admin.api;
    return FileFieldEditor(
      key: key,
      node: f,
      value: value,
      enabled: enabled,
      required: required,
      files: _storedFiles,
      upload: (filename, bytes, {onProgress, cancel}) => _isInline
          ? widget.source!.upload(name, filename, bytes,
              onProgress: onProgress, cancel: cancel)
          : _isRelation
          ? api.uploadRelation(widget.slug, widget.parentId!, widget.relation!,
              name, filename, bytes, onProgress: onProgress, cancel: cancel)
          : api.upload(widget.slug, name, filename, bytes,
              onProgress: onProgress, cancel: cancel),
      onChanged: onChanged,
    );
  }

  Widget _unsupported(BuildContext context, String label, String message) {
    final theme = Theme.of(context);
    return InputDecorator(
      decoration: InputDecoration(labelText: label, enabled: false),
      child: Text(message,
          style: theme.textTheme.bodySmall
              ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
    );
  }

  bool _required(Map<String, dynamic> f) =>
      f['required'] == true || (!_isEdit && f['required_on_create'] == true);

  Widget? _field(BuildContext context, Map<String, dynamic> f) {
    final name = '${f['name']}';
    final type = '${f['type']}';
    final label = '${f['label'] ?? humanize(name)}';
    final enabled = !_locked && f['disabled'] != true;
    final required = _required(f);
    final helper = f['helper_text'] as String?;

    InputDecoration decoration({Widget? suffixIcon}) => InputDecoration(
          labelText: required ? '$label *' : label,
          hintText: f['placeholder'] as String?,
          helperText: (helper == null || helper.isEmpty) ? null : helper,
          helperMaxLines: 2,
          prefixText: (f['prefix'] as String?)?.isNotEmpty == true
              ? '${f['prefix']} '
              : null,
          suffixText: (f['suffix'] as String?)?.isNotEmpty == true
              ? ' ${f['suffix']}'
              : null,
          suffixIcon: suffixIcon,
          enabled: enabled,
          errorText: _fieldErrors[name],
          errorMaxLines: 3,
        );

    String? requiredCheck(String? v) =>
        required && (v == null || v.trim().isEmpty)
            ? '$label is required'
            : null;

    if (type == 'hidden') return null;

    if (type == 'custom') {
      final builder = widget.admin.components.fields['${f['component']}'] ??
          (f['component'] == 'signature' ? signatureField : null);
      if (builder == null) {
        return _unsupported(
            context, label, tr('This field is not available in this app.'));
      }
      return FormField<dynamic>(
        key: Key('field-$name'),
        validator: (_) {
          final v = _values[name];
          final empty = v == null ||
              (v is String && v.trim().isEmpty) ||
              (v is List && v.isEmpty) ||
              (v is Map && v.isEmpty);
          return required && empty ? '$label is required' : null;
        },
        builder: (state) => builder(
          context,
          AdminFieldContext(
            admin: widget.admin,
            node: f,
            value: _values[name],
            enabled: enabled,
            required: required,
            errorText: state.errorText ?? _fieldErrors[name],
            onChanged: (v) {
              setState(() => _values[name] = v);
              _clearError(name);
              state.didChange(v);
            },
          ),
        ),
      );
    }

    if (type == 'color') {
      return ColorInput(
        key: Key('field-$name'),
        controller: _text[name]!,
        enabled: enabled,
        decoration: decoration(),
        onChanged: () => _clearError(name),
        validator: requiredCheck,
      );
    }

    if (_textTypes.contains(type)) {
      final multiline =
          const {'textarea', 'markdown', 'code', 'rich_text'}.contains(type);
      final maxLength = (f['max_length'] as num?)?.toInt() ?? 0;
      final minLength = (f['min_length'] as num?)?.toInt() ?? 0;
      return TextFormField(
        key: Key('field-$name'),
        controller: _text[name],
        enabled: enabled,
        obscureText: type == 'password',
        minLines: multiline ? ((f['rows'] as num?)?.toInt() ?? 3) : 1,
        maxLines: multiline ? 10 : 1,
        keyboardType: switch (type) {
          'email' => TextInputType.emailAddress,
          'number' =>
            const TextInputType.numberWithOptions(decimal: true, signed: true),
          'tel' => TextInputType.phone,
          'url' => TextInputType.url,
          _ => multiline ? TextInputType.multiline : TextInputType.text,
        },
        inputFormatters: [
          if (type == 'number')
            FilteringTextInputFormatter.allow(RegExp(r'[0-9.\-]')),
          if (maxLength > 0) LengthLimitingTextInputFormatter(maxLength),
        ],
        style: type == 'code' ? const TextStyle(fontFamily: 'monospace') : null,
        decoration: decoration(),
        onChanged: (_) => _clearError(name),
        validator: (v) {
          final missing =
              type == 'password' && _isEdit ? null : requiredCheck(v);
          if (missing != null) return missing;
          final text = v?.trim() ?? '';
          if (text.isEmpty) return null;
          if (minLength > 0 && text.length < minLength) {
            return '$label must be at least $minLength characters';
          }
          if (type == 'number' && num.tryParse(text) == null) {
            return '$label must be a number';
          }
          if (type == 'email' &&
              !RegExp(r'^[^@\s]+@[^@\s]+\.[^@\s]+$').hasMatch(text)) {
            return tr('Enter a valid email address');
          }
          return null;
        },
      );
    }

    switch (type) {
      case 'toggle':
        return SwitchListTile(
          key: Key('field-$name'),
          value: _values[name] == true,
          onChanged: enabled
              ? (v) {
                  setState(() => _values[name] = v);
                  _clearError(name);
                }
              : null,
          title: Text(required ? '$label *' : label),
          subtitle: _fieldErrors[name] != null
              ? Text(_fieldErrors[name]!,
                  style: TextStyle(color: Theme.of(context).colorScheme.error))
              : ((helper == null || helper.isEmpty) ? null : Text(helper)),
          contentPadding: EdgeInsets.zero,
          dense: true,
        );

      case 'radio'
          when FieldOption.listFrom(f['options'])
              .any((o) => (o.image ?? '').isNotEmpty):
        final options = FieldOption.listFrom(f['options']);
        return FormField<String>(
          key: Key('field-$name'),
          validator: (_) => requiredCheck(_values[name] as String?),
          builder: (state) => InputDecorator(
            decoration: decoration().copyWith(errorText: state.errorText),
            child: _pictures(
              name,
              options,
              isSelected: (o) => _values[name] == o.value,
              onTap: enabled
                  ? (o) {
                      setState(() => _values[name] = o.value);
                      _clearError(name);
                    }
                  : null,
            ),
          ),
        );

      case 'radio'
          when f['remote'] != true &&
              FieldOption.listFrom(f['options']).isNotEmpty:
        // Every choice in full: a label can be a whole question, and an option
        // a sentence, which a select cuts off on a phone.
        final theme = Theme.of(context);
        return FormField<String>(
          key: Key('field-$name'),
          validator: (_) => requiredCheck(_values[name] as String?),
          builder: (state) {
            final error = state.errorText ?? _fieldErrors[name];
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  required ? '$label *' : label,
                  style: theme.textTheme.titleSmall,
                ),
                if (helper != null && helper.isNotEmpty)
                  Text(helper, style: theme.textTheme.bodySmall),
                RadioGroup<String>(
                  groupValue: _values[name] as String?,
                  onChanged: (v) {
                    setState(() => _values[name] = v);
                    _clearError(name);
                  },
                  child: Column(
                    children: [
                      for (final o in FieldOption.listFrom(f['options']))
                        RadioListTile<String>(
                          key: Key('option-$name-${o.value}'),
                          value: o.value,
                          enabled: enabled,
                          title: Text(o.label),
                          subtitle: (o.description ?? '').isEmpty
                              ? null
                              : Text(o.description!),
                          contentPadding: EdgeInsets.zero,
                          dense: true,
                        ),
                    ],
                  ),
                ),
                if (error != null)
                  Text(
                    error,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: theme.colorScheme.error,
                    ),
                  ),
              ],
            );
          },
        );

      case 'select':
      case 'radio':
        final create = f['create_option'];
        return _SelectInput(
          key: Key('field-$name'),
          search: (q) => _searchOptions(name, q),
          createLabel: create is Map ? '${create['label'] ?? ''}' : null,
          onCreate: create is Map &&
                  type == 'select' &&
                  enabled &&
                  !_isRelation &&
                  !_isAction &&
                  !_isCreateOption &&
                  !_isInline
              ? (prefill) async {
                  final option = await showCreateOptionForm(context,
                      admin: widget.admin,
                      slug: widget.slug,
                      field: name,
                      title: '${create['label'] ?? ''}',
                      prefill: prefill);
                  if (option != null) {
                    // keep it in the field's list for later picks
                    final list = f['options'];
                    f['options'] = [
                      if (list is List) ...list,
                      {'value': option.value, 'label': option.label},
                    ];
                  }
                  return option;
                }
              : null,
          field: f,
          value: _values[name] as String?,
          valueLabel: _labels[name],
          enabled: enabled,
          decoration: decoration(),
          validator: requiredCheck,
          onChanged: (value, label) {
            setState(() {
              _values[name] = value;
              if (label != null) _labels[name] = label;
            });
            _clearError(name);
          },
        );

      case 'checkbox_list':
        final selected = (_values[name] as List?)?.cast<String>() ?? <String>[];
        final options = FieldOption.listFrom(f['options']);
        void pick(FieldOption o, bool on) {
          setState(() {
            final next = [...selected];
            on ? next.add(o.value) : next.remove(o.value);
            _values[name] = next;
          });
          _clearError(name);
        }
        return InputDecorator(
          decoration: decoration(),
          child: options.any((o) => (o.image ?? '').isNotEmpty)
              ? _pictures(
                  name,
                  options,
                  isSelected: (o) => selected.contains(o.value),
                  onTap: enabled
                      ? (o) => pick(o, !selected.contains(o.value))
                      : null,
                )
              : Wrap(spacing: 8, runSpacing: 4, children: [
                  for (final o in options)
                    FilterChip(
                      label: Text(o.label),
                      selected: selected.contains(o.value),
                      onSelected: enabled ? (on) => pick(o, on) : null,
                    ),
                ]),
        );

      case 'date':
      case 'datetime':
        final withTime = type == 'datetime';
        final current = _values[name];
        return FormField<String>(
          key: Key('field-$name'),
          initialValue: current == null ? '' : '$current',
          validator: (_) =>
              requiredCheck(_values[name] == null ? '' : '${_values[name]}'),
          builder: (state) => InkWell(
            onTap: enabled ? () => _pickDate(name, withTime, state) : null,
            child: InputDecorator(
              decoration: decoration(
                      suffixIcon:
                          const Icon(Icons.calendar_today_outlined, size: 18))
                  .copyWith(errorText: state.errorText),
              child: Text(_values[name] == null
                  ? ''
                  : formatDateTime(_values[name], withTime: withTime)),
            ),
          ),
        );
    }

    if ((type == 'file' || type == 'image') && !_isAction) {
      return _fileEditor(f, _values[name],
          enabled: enabled,
          required: required && !(_isEdit && _values[name] != null),
          onChanged: (v) => _values[name] = v);
    }

    if (type == 'key_value') {
      return KeyValueEditor(
        node: f,
        value: (_values[name] as Map?)?.cast<String, dynamic>() ?? const {},
        enabled: enabled,
        onChanged: (m) => _values[name] = m,
      );
    }

    return _unsupported(
        context, label, tr('This field type cannot be edited here yet.'));
  }

  Future<void> _pickDate(
      String name, bool withTime, FormFieldState<String> state) async {
    final initial = DateTime.tryParse('${_values[name] ?? ''}')?.toLocal() ??
        DateTime.now();
    final date = await showDatePicker(
        context: context,
        initialDate: initial,
        firstDate: DateTime(1900),
        lastDate: DateTime(2200));
    if (date == null || !mounted) return;
    var result = date;
    if (withTime) {
      final time = await showTimePicker(
          context: context, initialTime: TimeOfDay.fromDateTime(initial));
      if (time == null || !mounted) return;
      result =
          DateTime(date.year, date.month, date.day, time.hour, time.minute);
    }
    setState(() => _values[name] =
        withTime ? result.toUtc().toIso8601String() : formatDate(result));
    state.didChange('${_values[name]}');
  }
}

/// Select input: a dropdown for short lists, a searchable picker for long or
/// server-searched lists.
class _SelectInput extends StatelessWidget {
  const _SelectInput({
    super.key,
    required this.search,
    this.onCreate,
    this.createLabel,
    required this.field,
    required this.value,
    required this.valueLabel,
    required this.enabled,
    required this.decoration,
    required this.validator,
    required this.onChanged,
  });

  final Future<List<FieldOption>> Function(String query) search;

  /// Creates a missing option (the field's create_option), prefilled with
  /// the picker's search text; null when options cannot be created here.
  final Future<FieldOption?> Function(String prefill)? onCreate;
  final String? createLabel;
  final Map<String, dynamic> field;
  final String? value;
  final String? valueLabel;
  final bool enabled;
  final InputDecoration decoration;
  final String? Function(String?) validator;
  final void Function(String? value, String? label) onChanged;

  @override
  Widget build(BuildContext context) {
    final options = FieldOption.listFrom(field['options']);
    final remote = field['remote'] == true;
    final required = field['required'] == true;

    if (!remote &&
        options.length <= 12 &&
        field['searchable'] != true &&
        onCreate == null) {
      final known = options.any((o) => o.value == value);
      return DropdownButtonFormField<String>(
        initialValue: known ? value : null,
        isExpanded: true,
        decoration: decoration,
        validator: validator,
        items: [
          if (!required)
            const DropdownMenuItem<String>(value: '', child: Text('—')),
          for (final o in options)
            DropdownMenuItem<String>(
                value: o.value,
                child: Text(o.label, overflow: TextOverflow.ellipsis)),
        ],
        onChanged: enabled
            ? (v) => onChanged((v == null || v.isEmpty) ? null : v, null)
            : null,
      );
    }

    String display = '';
    if (value != null && value!.isNotEmpty) {
      final match = options.where((o) => o.value == value);
      display = match.isNotEmpty ? match.first.label : (valueLabel ?? value!);
    }

    return FormField<String>(
      initialValue: value,
      validator: (_) => validator(value),
      builder: (state) => InkWell(
        onTap: enabled
            ? () async {
                final picked = await showDialog<FieldOption>(
                  context: context,
                  builder: (_) => _OptionPicker(
                    title: '${field['label'] ?? ''}',
                    options: options,
                    search: remote ? search : null,
                    allowClear: !required,
                    onCreate: onCreate,
                    createLabel: createLabel,
                  ),
                );
                if (picked == null) return;
                onChanged(
                    picked.value.isEmpty ? null : picked.value, picked.label);
                state.didChange(picked.value);
              }
            : null,
        child: InputDecorator(
          decoration: decoration.copyWith(
              errorText: state.errorText,
              suffixIcon: const Icon(Icons.unfold_more, size: 18)),
          isEmpty: display.isEmpty,
          child: Text(display, maxLines: 1, overflow: TextOverflow.ellipsis),
        ),
      ),
    );
  }
}

class _OptionPicker extends StatefulWidget {
  const _OptionPicker(
      {required this.title,
      required this.options,
      required this.search,
      required this.allowClear,
      this.onCreate,
      this.createLabel});

  final String title;
  final List<FieldOption> options;
  final Future<List<FieldOption>> Function(String query)? search;
  final bool allowClear;
  final Future<FieldOption?> Function(String prefill)? onCreate;
  final String? createLabel;

  @override
  State<_OptionPicker> createState() => _OptionPickerState();
}

class _OptionPickerState extends State<_OptionPicker> {
  final _query = TextEditingController();
  Timer? _debounce;
  List<FieldOption> _results = const [];
  bool _loading = false;
  int _request = 0;

  @override
  void initState() {
    super.initState();
    _run('');
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _query.dispose();
    super.dispose();
  }

  Future<void> _run(String q) async {
    if (widget.search == null) {
      final needle = q.trim().toLowerCase();
      setState(() => _results = needle.isEmpty
          ? widget.options
          : widget.options
              .where((o) => o.label.toLowerCase().contains(needle))
              .toList());
      return;
    }
    final request = ++_request;
    setState(() => _loading = true);
    try {
      final found = await widget.search!(q.trim());
      if (mounted && request == _request) setState(() => _results = found);
    } catch (_) {
      if (mounted && request == _request) setState(() => _results = const []);
    } finally {
      if (mounted && request == _request) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Dialog(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 460, maxHeight: 560),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
            child: TextField(
              key: const Key('picker-search'),
              controller: _query,
              autofocus: true,
              decoration: InputDecoration(
                hintText: tr('Search {name}', {'name': widget.title}).trim(),
                prefixIcon: const Icon(Icons.search, size: 20),
              ),
              onChanged: (v) {
                _debounce?.cancel();
                _debounce = Timer(
                    Duration(milliseconds: widget.search == null ? 0 : 300),
                    () => _run(v));
              },
            ),
          ),
          if (_loading) const LinearProgressIndicator(minHeight: 2),
          Flexible(
            child: ListView(shrinkWrap: true, children: [
              if (widget.onCreate != null)
                ListTile(
                  key: const Key('option-create'),
                  dense: true,
                  leading: Icon(Icons.add_circle_outline,
                      size: 20, color: theme.colorScheme.primary),
                  title: Text(
                      _query.text.trim().isEmpty
                          ? ((widget.createLabel ?? '').isEmpty
                              ? tr('Create')
                              : widget.createLabel!)
                          : tr('Create "{text}"', {'text': _query.text.trim()}),
                      style: TextStyle(
                          color: theme.colorScheme.primary,
                          fontWeight: FontWeight.w600)),
                  onTap: () async {
                    final created = await widget.onCreate!(_query.text.trim());
                    if (created != null && context.mounted) {
                      Navigator.pop(context, created);
                    }
                  },
                ),
              if (widget.allowClear)
                ListTile(
                  dense: true,
                  leading: const Icon(Icons.clear, size: 18),
                  title: Text(tr('None')),
                  onTap: () => Navigator.pop(context, FieldOption('', '')),
                ),
              for (final o in _results)
                ListTile(
                  key: Key('option-${o.value}'),
                  dense: true,
                  title: Text(o.label),
                  subtitle: o.description == null ? null : Text(o.description!),
                  onTap: () => Navigator.pop(context, o),
                ),
              if (_results.isEmpty && !_loading)
                Padding(
                  padding: const EdgeInsets.all(20),
                  child: Text(tr('No matches'),
                      textAlign: TextAlign.center,
                      style:
                          TextStyle(color: theme.colorScheme.onSurfaceVariant)),
                ),
            ]),
          ),
          Align(
            alignment: AlignmentDirectional.centerEnd,
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: TextButton(
                  onPressed: () => Navigator.pop(context),
                  child: Text(tr('Cancel'))),
            ),
          ),
        ]),
      ),
    );
  }
}

/// Texts to choose from and copy, from a button under a form field.
class CopyTextsDialog extends StatefulWidget {
  const CopyTextsDialog({super.key, required this.texts});

  final CopyTexts texts;

  @override
  State<CopyTextsDialog> createState() => _CopyTextsDialogState();
}

class _CopyTextsDialogState extends State<CopyTextsDialog> {
  int _chosen = 0;
  bool _copied = false;
  bool _refused = false;

  void _choose(int i) => setState(() {
        _chosen = i;
        _copied = false;
      });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final texts = widget.texts.texts;
    final text = texts[_chosen];
    final pictures = texts.any((t) => t.image.isNotEmpty);
    return AlertDialog(
      title: Text(widget.texts.title),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: [
              if (widget.texts.help.isNotEmpty) ...[
                Text(widget.texts.help, style: theme.textTheme.bodyMedium),
                const SizedBox(height: 14),
              ],
              if (pictures) ...[
                PictureChoices(
                  choices: [
                    for (var i = 0; i < texts.length; i++)
                      PictureChoice(
                        key: Key('copy-text-$i'),
                        label: texts[i].label,
                        description: texts[i].description,
                        image: texts[i].image,
                      ),
                  ],
                  isSelected: (i) => i == _chosen,
                  onTap: _choose,
                ),
                const SizedBox(height: 12),
              ] else if (texts.length > 1) ...[
                Wrap(
                  spacing: 8,
                  runSpacing: 6,
                  children: [
                    for (var i = 0; i < texts.length; i++)
                      ChoiceChip(
                        key: Key('copy-text-$i'),
                        label: Text(texts[i].label),
                        selected: i == _chosen,
                        onSelected: (_) => _choose(i),
                      ),
                  ],
                ),
                const SizedBox(height: 10),
              ],
              if (!pictures && text.description.isNotEmpty) ...[
                Text(text.description, style: muted),
                const SizedBox(height: 10),
              ],
              Container(
                constraints: const BoxConstraints(maxHeight: 280),
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainerHighest.withValues(
                    alpha: 0.4,
                  ),
                  border: Border.all(color: theme.dividerColor),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: SingleChildScrollView(
                  key: ValueKey(_chosen),
                  primary: false,
                  padding: const EdgeInsets.all(12),
                  child: SelectableText(
                    text.text,
                    key: const Key('copy-text'),
                    style: theme.textTheme.bodySmall,
                  ),
                ),
              ),
              if (_refused) ...[
                const SizedBox(height: 10),
                Text(
                  tr('Could not copy. Select the text and copy it yourself.'),
                  style: TextStyle(color: theme.colorScheme.error),
                ),
              ],
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(tr('Close')),
        ),
        FilledButton.icon(
          key: const Key('copy-text-button'),
          onPressed: () async {
            var copied = true;
            try {
              await Clipboard.setData(ClipboardData(text: text.text));
            } catch (_) {
              copied = false; // a browser may refuse, as on plain http
            }
            if (mounted) {
              setState(() {
                _copied = copied;
                _refused = !copied;
              });
            }
          },
          icon: Icon(_copied ? Icons.check : Icons.copy_outlined, size: 18),
          label: Text(_copied ? tr('Copied') : tr('Copy')),
        ),
      ],
    );
  }
}
