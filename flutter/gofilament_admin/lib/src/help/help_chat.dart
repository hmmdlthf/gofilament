// The help chat: GoLaravel's support chat at the panel's `/help` mount
// (schema `support.chat_url`), behind a floating button over the app.

import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
// Flutter 3.47 deprecates this library for package:material_ui.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:golaravel/golaravel.dart';
import 'package:http/http.dart' as http;

import '../controller.dart';
import '../i18n.dart';
import '../responsive.dart';

/// The help chat's state: its client and conversation, and whether its
/// window is open.
///
/// The client and conversation exist while the admin is signed in to a
/// panel with a help chat ([AdminController.helpChatUrl]). They are made
/// afresh when the signed-in user, the tenant or the language changes, so
/// the next person never sees the previous thread, and are disposed on
/// sign-out. Requests carry the admin API's credentials
/// ([AdminApi.authHeaders]: sign-in or delegation token, and tenant). A
/// refusal from the chat (a 401 included) is the chat's own error: it never
/// signs the admin out.
class HelpController extends ChangeNotifier {
  /// [httpClient] defaults to the admin API's client.
  HelpController({required this.admin, http.Client? httpClient})
      : _httpClient = httpClient {
    admin.addListener(_sync);
    _sync();
  }

  final AdminController admin;
  final http.Client? _httpClient;

  SupportClient? _client;
  SupportChatController? _chat;

  /// Who and where [_chat] was made for; null while there is none.
  Object? _session;

  bool _open = false;
  bool _collapsed = false;
  bool _disposed = false;

  /// Talks to the panel's help chat; null when there is no chat to show.
  SupportClient? get client => _client;

  /// The conversation, kept while the window closes and opens again.
  SupportChatController? get chat => _chat;

  /// Whether the chat window (or, on phones, its sheet) is shown.
  bool get open => _open;

  /// [open] as a listenable value (for `SupportGuide.chatOpen`).
  late final ValueListenable<bool> openState = _OpenState(this);

  /// The chat was open when a walkthrough hid it ([collapseForWalk]).
  bool get collapsedForWalk => _collapsed;

  /// The chat's language: the admin's when the chat speaks it, else
  /// English.
  String get language =>
      supportLanguages.contains(admin.locale) ? admin.locale : 'en';

  /// Opens the chat window. Does nothing when there is no chat.
  void show() {
    if (_client == null || _open) return;
    _open = true;
    _collapsed = false;
    notifyListeners();
  }

  /// Closes the chat window; the conversation is kept.
  void hide() {
    if (!_open) return;
    _open = false;
    notifyListeners();
  }

  /// Hides the chat for a walkthrough, remembering whether it was open.
  void collapseForWalk() {
    _collapsed = _open;
    hide();
  }

  /// After a walkthrough: reopens the chat if [collapseForWalk] hid it.
  void restoreAfterWalk() {
    if (!_collapsed) return;
    _collapsed = false;
    if (_client == null) return;
    _open = true;
    notifyListeners();
  }

  void _sync() {
    if (_disposed) return;
    final url = admin.stage == AdminStage.signedIn ? admin.helpChatUrl : null;
    final api = admin.api;
    final session = url == null
        ? null
        : (url, '${admin.user['id'] ?? ''}', api.tenant ?? '', language);
    if (session == _session) return;
    _session = session;
    _drop();
    if (url != null) {
      final client = SupportClient(
        baseUrl: url,
        headers: () async => api.authHeaders,
        client: _httpClient ?? api.httpClient,
      );
      _client = client;
      _chat = SupportChatController(client: client, language: language);
    }
    notifyListeners();
  }

  void _drop() {
    _chat?.dispose();
    _client?.close();
    _chat = null;
    _client = null;
    _open = false;
    _collapsed = false;
  }

  @override
  void dispose() {
    _disposed = true;
    admin.removeListener(_sync);
    _drop();
    super.dispose();
  }
}

/// [HelpController.open], heard through the controller.
class _OpenState implements ValueListenable<bool> {
  _OpenState(this.help);

  final HelpController help;

  @override
  bool get value => help.open;

  @override
  void addListener(VoidCallback listener) => help.addListener(listener);

  @override
  void removeListener(VoidCallback listener) => help.removeListener(listener);
}

/// The floating help button, bottom corner of the app. It opens the chat:
/// a window anchored above it on wide screens, a full-height sheet on
/// phones. Shows nothing while [help] has no chat.
///
/// Placed above the app's navigator (in `MaterialApp.builder`), it is given
/// that navigator's [navigatorKey] to put the phone sheet on; without one
/// it uses the nearest navigator.
class HelpButton extends StatelessWidget {
  const HelpButton({super.key, required this.help, this.navigatorKey});

  final HelpController help;
  final GlobalKey<NavigatorState>? navigatorKey;

  @override
  Widget build(BuildContext context) => _HelpHost(
      help: help,
      navigatorKey: navigatorKey,
      phone: AdminFormFactor.of(context) == AdminFormFactor.phone);
}

class _HelpHost extends StatefulWidget {
  const _HelpHost({required this.help, required this.phone, this.navigatorKey});

  final HelpController help;
  final bool phone;
  final GlobalKey<NavigatorState>? navigatorKey;

  @override
  State<_HelpHost> createState() => _HelpHostState();
}

class _HelpHostState extends State<_HelpHost> {
  /// The phone sheet while it is shown, the navigator it is on and the
  /// conversation it shows.
  Route<void>? _sheet;
  NavigatorState? _sheetNavigator;
  SupportChatController? _sheetChat;

  HelpController get help => widget.help;

  @override
  void initState() {
    super.initState();
    help.addListener(_changed);
    _syncSheetLater();
  }

  @override
  void didUpdateWidget(_HelpHost old) {
    super.didUpdateWidget(old);
    if (old.help != help) {
      old.help.removeListener(_changed);
      help.addListener(_changed);
    }
    _syncSheetLater();
  }

  @override
  void dispose() {
    help.removeListener(_changed);
    // The navigator can't change while the tree is being torn down.
    final sheet = _sheet, navigator = _sheetNavigator;
    _sheet = null;
    if (sheet != null && navigator != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (sheet.isActive) navigator.removeRoute(sheet);
      });
    }
    super.dispose();
  }

  void _changed() {
    setState(() {});
    _syncSheetLater();
  }

  void _syncSheetLater() =>
      WidgetsBinding.instance.addPostFrameCallback((_) => _syncSheet());

  /// Shows the phone sheet while the chat is open on a phone, and takes it
  /// away when it closes, the layout widens or the conversation changes.
  void _syncSheet() {
    if (!mounted) return;
    final want = widget.phone && help.open && help.chat != null;
    final sheet = _sheet;
    if (sheet != null && (!want || !identical(_sheetChat, help.chat))) {
      _sheet = null;
      _sheetChat = null;
      if (sheet.isActive) _sheetNavigator?.removeRoute(sheet);
    }
    if (want && _sheet == null) _showSheet();
  }

  void _showSheet() {
    final navigator =
        widget.navigatorKey?.currentState ?? Navigator.of(context);
    final route = ModalBottomSheetRoute<void>(
      isScrollControlled: true,
      useSafeArea: true,
      // the header has the close button
      showDragHandle: false,
      builder: (_) => _HelpSheet(help: help),
    );
    _sheet = route;
    _sheetNavigator = navigator;
    _sheetChat = help.chat;
    unawaited(navigator.push(route).whenComplete(() {
      // Dismissed by the person (dragged down, back): the chat is closed.
      if (!identical(_sheet, route)) return;
      _sheet = null;
      _sheetChat = null;
      help.hide();
    }));
  }

  @override
  Widget build(BuildContext context) {
    // On phones the open chat is a sheet that covers the button's corner
    // (its Send among it): the button waits for it to close.
    if (help.client == null || (widget.phone && help.open)) {
      return const SizedBox.shrink();
    }
    final media = MediaQuery.sizeOf(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        if (!widget.phone && help.open) ...[
          _HelpWindow(
            help: help,
            width: math.min(380, math.max(0, media.width - 32)),
            height: math.min(560, math.max(0, media.height - 120)),
          ),
          const SizedBox(height: 12),
        ],
        widget.phone
            ? FloatingActionButton.small(
                key: const Key('help-button'),
                heroTag: null,
                tooltip: tr('Help'),
                onPressed: help.show,
                child: const Icon(Icons.support_agent),
              )
            : FloatingActionButton(
                key: const Key('help-button'),
                heroTag: null,
                tooltip: help.open ? tr('Minimise') : tr('Help'),
                onPressed: help.open ? help.hide : help.show,
                child: Icon(help.open
                    ? Icons.keyboard_arrow_down
                    : Icons.support_agent),
              ),
      ],
    );
  }
}

/// The chat's title bar: minimise (wide screens only) and close.
class _HelpHeader extends StatelessWidget {
  const _HelpHeader({required this.help, required this.minimise});

  final HelpController help;
  final bool minimise;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsetsDirectional.fromSTEB(16, 4, 4, 4),
      child: Row(children: [
        Icon(Icons.support_agent, color: theme.colorScheme.primary),
        const SizedBox(width: 8),
        Expanded(child: Text(tr('Help'), style: theme.textTheme.titleMedium)),
        if (minimise)
          IconButton(
            key: const Key('help-minimise'),
            tooltip: tr('Minimise'),
            icon: const Icon(Icons.minimize),
            onPressed: help.hide,
          ),
        IconButton(
          key: const Key('help-close'),
          tooltip: tr('Close'),
          icon: const Icon(Icons.close),
          onPressed: () {
            // Closing leaves the thread; minimising keeps the window's place.
            help.chat?.closeThread();
            help.hide();
          },
        ),
      ]),
    );
  }
}

/// The chat itself, or nothing while the conversation is being replaced.
Widget _chatOf(HelpController help) {
  final client = help.client, chat = help.chat;
  if (client == null || chat == null) return const SizedBox.shrink();
  return SupportChat(
    key: ObjectKey(chat),
    client: client,
    controller: chat,
    language: help.language,
  );
}

/// Wide screens: the chat in a window anchored above the button.
class _HelpWindow extends StatelessWidget {
  const _HelpWindow(
      {required this.help, required this.width, required this.height});

  final HelpController help;
  final double width;
  final double height;

  @override
  Widget build(BuildContext context) => Material(
        key: const Key('help-window'),
        elevation: 8,
        borderRadius: BorderRadius.circular(12),
        clipBehavior: Clip.antiAlias,
        color: Theme.of(context).colorScheme.surface,
        child: SizedBox(
          width: width,
          height: height,
          child: Column(children: [
            _HelpHeader(help: help, minimise: true),
            const Divider(height: 1),
            Expanded(child: _chatOf(help)),
          ]),
        ),
      );
}

/// Phones: the chat in a full-height sheet.
class _HelpSheet extends StatelessWidget {
  const _HelpSheet({required this.help});

  final HelpController help;

  @override
  Widget build(BuildContext context) => SizedBox(
        key: const Key('help-sheet'),
        height: double.infinity,
        child: ListenableBuilder(
          listenable: help,
          builder: (context, _) => Column(children: [
            _HelpHeader(help: help, minimise: false),
            const Divider(height: 1),
            Expanded(child: _chatOf(help)),
          ]),
        ),
      );
}
