import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import 'api.dart';
import 'controller.dart';
import 'i18n.dart';

/// "Continue with Google", "Email me a code"…: the sign-in options the
/// server offers besides a password. [onChallenge] receives a two-factor
/// challenge when the account has it on.
class SignInOptions extends StatelessWidget {
  const SignInOptions(
      {super.key,
      required this.admin,
      required this.busy,
      required this.onChallenge});

  final AdminController admin;
  final bool busy;
  final ValueChanged<String> onChallenge;

  @override
  Widget build(BuildContext context) {
    // Social sign-in from a native app needs the provider's SDK; the app
    // calls AdminController.loginWithIdToken itself. Here: the web flow.
    final social = [
      for (final p in admin.socialProviders)
        if (kIsWeb && p['web'] == true) p
    ];
    final channels = admin.codeChannels;
    if (social.isEmpty && channels.isEmpty) return const SizedBox.shrink();
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      for (final p in social) ...[
        OutlinedButton.icon(
          key: Key('social-${p['name']}'),
          icon: Icon(_socialIcon('${p['name']}'), size: 20),
          label: Text('${p['label'] ?? p['name']}'),
          onPressed: busy ? null : () => admin.socialSignIn(p),
        ),
        const SizedBox(height: 8),
      ],
      if (channels.isNotEmpty) ...[
        OutlinedButton.icon(
          key: const Key('code-sign-in'),
          icon: Icon(
              channels.contains('email')
                  ? Icons.mail_outline
                  : Icons.sms_outlined,
              size: 20),
          label: Text(channels.length == 1 && channels.first == 'email'
              ? tr('Email me a sign-in code')
              : tr('Sign in with a code')),
          onPressed: busy
              ? null
              : () async {
                  final challenge = await Navigator.of(context).push<String>(
                      MaterialPageRoute(
                          builder: (_) => CodeSignInScreen(admin: admin)));
                  if (challenge != null) onChallenge(challenge);
                },
        ),
        const SizedBox(height: 8),
      ],
      if (admin.passwordSignIn)
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Row(children: [
            const Expanded(child: Divider()),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: Text(tr('or'),
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant)),
            ),
            const Expanded(child: Divider()),
          ]),
        ),
    ]);
  }

  static IconData _socialIcon(String name) => switch (name) {
        'apple' => Icons.apple,
        'google' => Icons.g_mobiledata,
        'facebook' => Icons.facebook,
        _ => Icons.login,
      };
}

String channelLabel(String channel) => switch (channel) {
      'sms' => tr('SMS'),
      'whatsapp' => tr('WhatsApp'),
      _ => tr('Email'),
    };

/// Sign in with a one-time code: the address, then the code.
class CodeSignInScreen extends StatefulWidget {
  const CodeSignInScreen({super.key, required this.admin});

  final AdminController admin;

  @override
  State<CodeSignInScreen> createState() => _CodeSignInScreenState();
}

class _CodeSignInScreenState extends State<CodeSignInScreen> {
  late String _channel = widget.admin.codeChannels.first;
  final _address = TextEditingController();
  final _code = TextEditingController();
  final _name = TextEditingController();
  bool _busy = false;
  bool _sent = false;
  String _masked = '';
  String? _error;
  DateTime? _retryAt;
  Timer? _tick;

  @override
  void dispose() {
    _address.dispose();
    _code.dispose();
    _name.dispose();
    _tick?.cancel();
    super.dispose();
  }

  int get _wait {
    final r = _retryAt;
    if (r == null) return 0;
    final s = r.difference(DateTime.now()).inSeconds;
    return s > 0 ? s + 1 : 0;
  }

  void _startTicking() {
    _tick?.cancel();
    _tick = Timer.periodic(const Duration(seconds: 1), (t) {
      if (!mounted || _wait == 0) t.cancel();
      if (mounted) setState(() {});
    });
  }

  Future<void> _send() async {
    final address = _address.text.trim();
    if (_busy || address.isEmpty) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final r = await widget.admin.sendSignInCode(_channel, address);
      _sent = true;
      _masked = '${r['masked'] ?? address}';
      _retryAt = DateTime.tryParse('${r['retry_at'] ?? ''}');
      _code.clear();
      _startTicking();
    } on ApiException catch (e) {
      _error = e.message;
      final retry = DateTime.tryParse('${e.body?['retry_at'] ?? ''}');
      if (retry != null) {
        _retryAt = retry;
        _startTicking();
      }
    } catch (_) {
      _error = tr('Could not reach the server. Please try again.');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _verify() async {
    final code = _code.text.trim();
    if (_busy || code.isEmpty) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final challenge = await widget.admin.loginWithCode(
          _channel, _address.text.trim(), code,
          name: _name.text.trim());
      if (mounted) Navigator.of(context).pop(challenge);
      return;
    } on ApiException catch (e) {
      _error = e.message;
    } catch (_) {
      _error = tr('Could not reach the server. Please try again.');
    }
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final channels = widget.admin.codeChannels;
    final phone = _channel != 'email';
    return Scaffold(
      appBar: AppBar(title: Text(tr('Sign in with a code'))),
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(20),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Card(
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (_error != null) ...[
                      Text(_error!,
                          key: const Key('code-error'),
                          style: TextStyle(color: theme.colorScheme.error)),
                      const SizedBox(height: 12),
                    ],
                    if (!_sent) ...[
                      if (channels.length > 1) ...[
                        SegmentedButton<String>(
                          key: const Key('code-channel'),
                          segments: [
                            for (final c in channels)
                              ButtonSegment(
                                  value: c, label: Text(channelLabel(c))),
                          ],
                          selected: {_channel},
                          onSelectionChanged: (v) =>
                              setState(() => _channel = v.first),
                        ),
                        const SizedBox(height: 16),
                      ],
                      TextField(
                        key: const Key('code-address'),
                        controller: _address,
                        autofocus: true,
                        keyboardType: phone
                            ? TextInputType.phone
                            : TextInputType.emailAddress,
                        autofillHints: [
                          phone
                              ? AutofillHints.telephoneNumber
                              : AutofillHints.email
                        ],
                        onSubmitted: (_) => _send(),
                        decoration: InputDecoration(
                          labelText:
                              phone ? tr('Phone number') : tr('Email address'),
                          helperText: phone
                              ? tr(
                                  'With the country code, e.g. +94 77 123 4567')
                              : null,
                          prefixIcon: Icon(phone
                              ? Icons.phone_outlined
                              : Icons.mail_outline),
                        ),
                      ),
                      const SizedBox(height: 16),
                      FilledButton(
                        key: const Key('code-send'),
                        onPressed: _busy || _wait > 0 ? null : _send,
                        child: Text(_wait > 0
                            ? tr('Try again in {s}s', {'s': '$_wait'})
                            : tr('Send code')),
                      ),
                    ] else ...[
                      Text(
                          tr('We sent a code to {to}.', {'to': _masked}) +
                              (_channel == 'email'
                                  ? ' ${tr('You can also open the link in the email.')}'
                                  : ''),
                          key: const Key('code-sent')),
                      const SizedBox(height: 16),
                      TextField(
                        key: const Key('code-input'),
                        controller: _code,
                        autofocus: true,
                        keyboardType: TextInputType.number,
                        autofillHints: const [AutofillHints.oneTimeCode],
                        onSubmitted: (_) => _verify(),
                        decoration: InputDecoration(
                            labelText: tr('Code'),
                            prefixIcon: const Icon(Icons.pin_outlined)),
                      ),
                      if (widget.admin.codeSignUp) ...[
                        const SizedBox(height: 12),
                        TextField(
                          key: const Key('code-name'),
                          controller: _name,
                          autofillHints: const [AutofillHints.name],
                          decoration: InputDecoration(
                              labelText: tr('Your name (new accounts)'),
                              prefixIcon: const Icon(Icons.person_outline)),
                        ),
                      ],
                      const SizedBox(height: 16),
                      FilledButton(
                        key: const Key('code-verify'),
                        onPressed: _busy ? null : _verify,
                        child: Text(tr('Sign in')),
                      ),
                      const SizedBox(height: 8),
                      TextButton(
                        key: const Key('code-resend'),
                        onPressed: _busy || _wait > 0 ? null : _send,
                        child: Text(_wait > 0
                            ? tr('Send a new code in {s}s', {'s': '$_wait'})
                            : tr('Send a new code')),
                      ),
                      TextButton(
                        key: const Key('code-change'),
                        onPressed: _busy
                            ? null
                            : () => setState(() {
                                  _sent = false;
                                  _error = null;
                                }),
                        child: Text(tr('Use a different address')),
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// Verifies the signed-in user's email: a code field (when the server
/// sends codes) and "send again". Used by the verify screen and the soft
/// verification banner.
class VerifyEmailForm extends StatefulWidget {
  const VerifyEmailForm({super.key, required this.admin, this.onVerified});

  final AdminController admin;
  final VoidCallback? onVerified;

  @override
  State<VerifyEmailForm> createState() => _VerifyEmailFormState();
}

class _VerifyEmailFormState extends State<VerifyEmailForm> {
  final _code = TextEditingController();
  bool _busy = false;
  String? _message;
  bool _isError = false;

  @override
  void dispose() {
    _code.dispose();
    super.dispose();
  }

  Future<void> _run(Future<void> Function() fn) async {
    setState(() {
      _busy = true;
      _message = null;
    });
    try {
      await fn();
    } on ApiException catch (e) {
      _message = e.message;
      _isError = true;
    } catch (_) {
      _message = tr('Could not reach the server.');
      _isError = true;
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _verify() => _run(() async {
        final code = _code.text.trim();
        if (code.isEmpty) return;
        await widget.admin.verifyEmailCode(code);
        widget.onVerified?.call();
      });

  Future<void> _resend() => _run(() async {
        final verified = await widget.admin.api.resendVerification();
        if (verified) {
          widget.admin.emailVerified = true;
          await widget.admin.refresh();
          widget.onVerified?.call();
          return;
        }
        _isError = false;
        _message = widget.admin.verifyByCode
            ? tr('A new code was sent to your email address.')
            : tr('A new verification link was sent to your email address.');
      });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final byCode = widget.admin.verifyByCode;
    return Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(byCode
              ? tr(
                  'Enter the code we emailed you, or open the link in the email, to verify your address.')
              : tr(
                  'Before you continue, open the link we emailed you to verify your address.')),
          if (_message != null) ...[
            const SizedBox(height: 12),
            Text(_message!,
                key: const Key('verify-message'),
                style: TextStyle(
                    color: _isError
                        ? theme.colorScheme.error
                        : theme.colorScheme.primary)),
          ],
          const SizedBox(height: 16),
          if (byCode) ...[
            TextField(
              key: const Key('verify-code'),
              controller: _code,
              keyboardType: TextInputType.number,
              autofillHints: const [AutofillHints.oneTimeCode],
              onSubmitted: (_) => _verify(),
              decoration: InputDecoration(
                  labelText: tr('Code'),
                  prefixIcon: const Icon(Icons.pin_outlined)),
            ),
            const SizedBox(height: 12),
            FilledButton(
              key: const Key('verify-submit'),
              onPressed: _busy ? null : _verify,
              child: Text(tr('Verify')),
            ),
          ] else
            FilledButton(
              key: const Key('verify-continue'),
              onPressed: _busy ? null : widget.admin.refresh,
              child: Text(tr('I have verified it')),
            ),
          const SizedBox(height: 8),
          OutlinedButton(
            key: const Key('verify-resend'),
            onPressed: _busy ? null : _resend,
            child: Text(
                byCode ? tr('Send a new code') : tr('Send the link again')),
          ),
        ]);
  }
}

/// The soft-verification banner: shown in the signed-in layout while the
/// email address is not verified.
class VerifyEmailBanner extends StatelessWidget {
  const VerifyEmailBanner({super.key, required this.admin});

  final AdminController admin;

  @override
  Widget build(BuildContext context) {
    if (admin.emailVerified || admin.verificationPolicy != 'soft') {
      return const SizedBox.shrink();
    }
    final scheme = Theme.of(context).colorScheme;
    return Material(
      key: const Key('verify-banner'),
      color: scheme.tertiaryContainer,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        child: Row(children: [
          Icon(Icons.mark_email_unread_outlined,
              size: 20, color: scheme.onTertiaryContainer),
          const SizedBox(width: 10),
          Expanded(
            child: Text(tr('Please verify your email address.'),
                style: TextStyle(color: scheme.onTertiaryContainer)),
          ),
          TextButton(
            key: const Key('verify-banner-open'),
            onPressed: () => showDialog<void>(
              context: context,
              builder: (ctx) => AlertDialog(
                title: Text(tr('Verify your email')),
                content: SizedBox(
                  width: 380,
                  child: VerifyEmailForm(
                      admin: admin, onVerified: () => Navigator.of(ctx).pop()),
                ),
              ),
            ),
            child: Text(tr('Verify')),
          ),
        ]),
      ),
    );
  }
}
