import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:gofilament_admin/gofilament_admin.dart';
import 'package:http/http.dart' as http;
import 'package:url_launcher/url_launcher.dart';

import 'address.dart';
import 'printing.dart';

/// The admin as a desktop app.
///
/// ```dart
/// void main() => runApp(GoFilamentDesktop(
///       name: 'GoPOS',
///       panelPath: '/app',
///       hint: 'myshop.example.com',
///       pages: appPages,
///     ));
/// ```
///
/// It asks for the panel's address the first time and keeps it. Links open in
/// the browser. Receipts and labels print without a dialog and without
/// TraySpool installed, once people pick their printers on the `PrintersPage`.
class GoFilamentDesktop extends StatefulWidget {
  const GoFilamentDesktop({
    super.key,
    required this.name,
    this.panelPath = '/admin',
    this.hint = 'panel.example.com',
    this.version = '0.0.0',
    this.pages = const [],
    this.components = const AdminComponents(),
    this.linkFor,
    this.store,
    this.client,
    this.printing,
  });

  /// The app's name; also of the folder its own files are in.
  final String name;

  /// Where the panel is on its host.
  final String panelPath;

  /// An example address for the first screen.
  final String hint;

  /// The app's version, such as 1.2.0. The panel's update rules
  /// (`Panel.AppUpdate`) go by it; 0.0.0 is never told to update.
  final String version;
  final List<AdminPage> pages;
  final AdminComponents components;

  /// Changes a link before it opens in the browser.
  final Uri Function(Uri link)? linkFor;

  /// For tests.
  final SessionStore? store;
  final http.Client? client;
  final Printing Function(Uri panel)? printing;

  @override
  State<GoFilamentDesktop> createState() => _GoFilamentDesktopState();
}

class _GoFilamentDesktopState extends State<GoFilamentDesktop> {
  static const _key = 'desktop:address';

  late final SessionStore _store = widget.store ?? PrefsSessionStore();
  bool _loaded = false;
  AdminController? _admin;

  @override
  void initState() {
    super.initState();
    _store.read(_key).then((saved) {
      if (!mounted) return;
      final panel = panelAddress(saved ?? '', widget.panelPath);
      setState(() {
        _loaded = true;
        if (panel != null) _use(panel);
      });
    });
  }

  void _use(Uri panel) {
    linkBase = panel;
    openLink = _open;
    Printing.instance = widget.printing?.call(panel) ??
        builtInPrinting(
          panel: panel,
          dataDir: '${appDataDir(widget.name)}${Platform.pathSeparator}'
              'printing',
          version: widget.version,
        );
    _admin = AdminController(
      api: AdminApi(
          baseUrl: '$panel', store: widget.store, client: widget.client),
      pages: widget.pages,
      components: widget.components,
      appVersion: widget.version,
    );
  }

  Future<bool> _open(String url) async {
    var link = Uri.parse(absoluteLink(url));
    // a panel's records hold links people typed: nothing that starts a program
    const safe = {'http', 'https', 'mailto', 'tel', 'file', 'otpauth'};
    if (!safe.contains(link.scheme)) return false;
    if (link.scheme == 'file' && !_ownFile(link)) return false;
    link = widget.linkFor?.call(link) ?? link;
    try {
      return await launchUrl(link, mode: LaunchMode.externalApplication);
    } catch (_) {
      return false;
    }
  }

  // Only the pages printInBrowser wrote.
  static bool _ownFile(Uri link) =>
      link.host.isEmpty &&
      link.path.endsWith('/print.html') &&
      link.toFilePath().startsWith(Directory.systemTemp.path);

  Future<void> _connect(Uri panel) async {
    await _store.write(_key, '$panel');
    if (mounted) setState(() => _use(panel));
  }

  /// Back to the first screen.
  Future<void> _leave() async {
    await _store.remove(_key);
    if (!mounted) return;
    setState(() {
      _admin?.dispose();
      _admin = null;
    });
  }

  @override
  Widget build(BuildContext context) {
    final admin = _admin;
    if (admin == null) {
      return MaterialApp(
        title: widget.name,
        debugShowCheckedModeBanner: false,
        theme: ThemeData(colorSchemeSeed: const Color(0xFF16803C)),
        darkTheme: ThemeData(
            colorSchemeSeed: const Color(0xFF16803C),
            brightness: Brightness.dark),
        home: _loaded
            ? _AddressScreen(
                name: widget.name,
                hint: widget.hint,
                panelPath: widget.panelPath,
                client: widget.client,
                onConnect: _connect)
            : const Scaffold(),
      );
    }
    return Directionality(
      textDirection: TextDirection.ltr,
      child: Stack(children: [
        GoFilamentAdmin(key: ObjectKey(admin), controller: admin),
        ListenableBuilder(
          listenable: admin,
          builder: (context, _) => switch (admin.stage) {
            AdminStage.signedOut || AdminStage.failed => Positioned(
                left: 0,
                right: 0,
                bottom: 12,
                child: Center(
                  child: Theme(
                    data: ThemeData(
                        colorSchemeSeed: const Color(0xFF16803C),
                        brightness:
                            MediaQuery.platformBrightnessOf(context)),
                    child: Material(
                      type: MaterialType.transparency,
                      child: TextButton(
                        onPressed: _leave,
                        child: Text('${Uri.parse(admin.api.baseUrl).host}'
                            '  ·  Use another address'),
                      ),
                    ),
                  ),
                ),
              ),
            _ => const SizedBox.shrink(),
          },
        ),
      ]),
    );
  }
}

class _AddressScreen extends StatefulWidget {
  const _AddressScreen({
    required this.name,
    required this.hint,
    required this.panelPath,
    required this.client,
    required this.onConnect,
  });

  final String name, hint, panelPath;
  final http.Client? client;
  final Future<void> Function(Uri panel) onConnect;

  @override
  State<_AddressScreen> createState() => _AddressScreenState();
}

class _AddressScreenState extends State<_AddressScreen> {
  final _address = TextEditingController();
  String? _error;
  bool _busy = false;

  @override
  void dispose() {
    _address.dispose();
    super.dispose();
  }

  Future<void> _connect() async {
    if (_busy) return;
    final panel = panelAddress(_address.text, widget.panelPath);
    if (panel == null) {
      setState(() => _error = 'Type the address as in your browser, '
          'for example ${widget.hint}.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final boot = await AdminApi(
              baseUrl: '$panel',
              store: MemorySessionStore(),
              client: widget.client)
          .boot()
          .timeout(const Duration(seconds: 20));
      if (boot.isEmpty) throw const FormatException();
      await widget.onConnect(panel);
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _error = '${widget.name} did not answer at ${panel.host}. '
            'Check the address and your internet connection.';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final text = Theme.of(context).textTheme;
    return Scaffold(
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(widget.name, style: text.headlineMedium),
                const SizedBox(height: 8),
                Text('Type the address you open ${widget.name} at in your '
                    'browser. You do this once on this computer.'),
                const SizedBox(height: 24),
                TextField(
                  controller: _address,
                  autofocus: true,
                  autocorrect: false,
                  keyboardType: TextInputType.url,
                  onSubmitted: (_) => _connect(),
                  decoration: InputDecoration(
                    labelText: 'Address',
                    hintText: widget.hint,
                    errorText: _error,
                    errorMaxLines: 3,
                    border: const OutlineInputBorder(),
                  ),
                ),
                const SizedBox(height: 16),
                FilledButton(
                  onPressed: _busy ? null : _connect,
                  child: Text(_busy ? 'Connecting…' : 'Continue'),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
