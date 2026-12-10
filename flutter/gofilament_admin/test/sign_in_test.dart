import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show signIn;
import 'fake_panel.dart';

Future<void> _boot(WidgetTester tester, FakePanel panel,
    {Size size = const Size(1400, 1000)}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(GoFilamentAdmin(api: panel.api()));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('signs in with an emailed code', (tester) async {
    final panel = FakePanel()
      ..signInOptions = {
        'password': true,
        'code': true,
        'channels': ['email', 'sms'],
        'code_signup': true,
        'social': [],
        'verification': 'soft',
      };
    await _boot(tester, panel);

    await tester.tap(find.byKey(const Key('code-sign-in')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('code-channel')), findsOneWidget);

    await tester.enterText(find.byKey(const Key('code-address')), 'bad');
    await tester.tap(find.byKey(const Key('code-send')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('code-error')), findsOneWidget);

    await tester.enterText(
        find.byKey(const Key('code-address')), 'cy@example.com');
    await tester.tap(find.byKey(const Key('code-send')));
    await tester.pumpAndSettle();
    expect(panel.codesSent['cy@example.com'], 'email');
    expect(find.byKey(const Key('code-sent')), findsOneWidget);
    expect(find.byKey(const Key('code-name')), findsOneWidget);

    await tester.enterText(find.byKey(const Key('code-input')), '000000');
    await tester.tap(find.byKey(const Key('code-verify')));
    await tester.pumpAndSettle();
    expect(find.text('The code is not valid or has expired.'), findsOneWidget);

    await tester.enterText(find.byKey(const Key('code-input')), '424242');
    await tester.enterText(find.byKey(const Key('code-name')), 'Cy');
    await tester.tap(find.byKey(const Key('code-verify')));
    await tester.pumpAndSettle();
    expect(find.byType(AdminShell), findsOneWidget);
    expect(find.byType(CodeSignInScreen), findsNothing);
  });

  testWidgets('a code sign-in can still need the two-factor step',
      (tester) async {
    final panel = FakePanel()
      ..twoFactorLogin = true
      ..signInOptions = {
        'code': true,
        'channels': ['sms'],
      };
    await _boot(tester, panel);
    await tester.tap(find.byKey(const Key('code-sign-in')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('code-channel')), findsNothing);
    await tester.enterText(
        find.byKey(const Key('code-address')), '+94771234567');
    await tester.tap(find.byKey(const Key('code-send')));
    await tester.pumpAndSettle();
    expect(panel.codesSent['+94771234567'], 'sms');
    await tester.enterText(find.byKey(const Key('code-input')), '424242');
    await tester.tap(find.byKey(const Key('code-verify')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('login-code')), findsOneWidget);
    await tester.enterText(find.byKey(const Key('login-code')), '123456');
    await tester.tap(find.byKey(const Key('login-code-submit')));
    await tester.pumpAndSettle();
    expect(find.byType(AdminShell), findsOneWidget);
  });

  testWidgets('codes only: no password fields', (tester) async {
    final panel = FakePanel()
      ..signInOptions = {
        'password': false,
        'code': true,
        'channels': ['email'],
      };
    await _boot(tester, panel);
    expect(find.byKey(const Key('login-password')), findsNothing);
    expect(find.text('Email me a sign-in code'), findsOneWidget);
  });

  testWidgets('soft verification: banner and code', (tester) async {
    final panel = FakePanel()
      ..emailUnverified = true
      ..signInOptions = {'verification': 'soft', 'verify_code': true};
    await _boot(tester, panel);
    await signIn(tester);
    expect(find.byType(AdminShell), findsOneWidget);
    expect(find.byKey(const Key('verify-banner')), findsOneWidget);

    await tester.tap(find.byKey(const Key('verify-banner-open')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('verify-code')), '1');
    await tester.tap(find.byKey(const Key('verify-submit')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('verify-message')), findsOneWidget);

    await tester.enterText(find.byKey(const Key('verify-code')), '777777');
    await tester.tap(find.byKey(const Key('verify-submit')));
    await tester.pumpAndSettle();
    expect(panel.emailUnverified, isFalse);
    expect(find.byKey(const Key('verify-banner')), findsNothing);
    expect(find.byType(AlertDialog), findsNothing);
  });

  testWidgets('required verification: code on the verify screen',
      (tester) async {
    final panel = FakePanel()
      ..emailUnverified = true
      ..signInOptions = {'verification': 'required', 'verify_code': true};
    await _boot(tester, panel);
    await signIn(tester);
    expect(find.byType(VerifyEmailScreen), findsOneWidget);
    await tester.enterText(find.byKey(const Key('verify-code')), '777777');
    await tester.tap(find.byKey(const Key('verify-submit')));
    await tester.pumpAndSettle();
    expect(find.byType(AdminShell), findsOneWidget);
  });

  testWidgets('storefront layout: header, tabs, cart and footer',
      (tester) async {
    final panel = FakePanel()
      ..layout = 'storefront'
      ..brandExtra = {'radius': 2, 'button_shape': 'pill'}
      ..storefront = {
        'home_url': '/shop',
        'cart_url': '/shop/cart',
        'cart_count': 3,
        'search_url': '/shop/search',
        'announcement': 'Free delivery',
        'links': [
          {'label': 'Tools', 'url': '/shop/c/tools'}
        ],
        'footer_links': [
          {'label': 'Privacy', 'url': '/shop/privacy'}
        ],
        'footer_text': '© Shop',
      };
    await _boot(tester, panel);
    await signIn(tester);
    expect(find.byType(StorefrontLayout), findsOneWidget);
    expect(find.text('Free delivery'), findsOneWidget);
    expect(find.text('Tools'), findsOneWidget);
    expect(
        find.descendant(
            of: find.byKey(const Key('storefront-cart')),
            matching: find.text('3')),
        findsOneWidget);
    expect(find.byKey(const Key('storefront-footer')), findsOneWidget);
    expect(
        find.byKey(const Key('storefront-tab-resource:items')), findsOneWidget);

    // brand tokens reach the theme
    final ctx = tester.element(find.byType(StorefrontLayout));
    final card = Theme.of(ctx).cardTheme.shape as RoundedRectangleBorder;
    expect(card.borderRadius, BorderRadius.circular(2));
  });

  testWidgets('storefront layout on a phone: bottom navigation',
      (tester) async {
    final panel = FakePanel()
      ..layout = 'storefront'
      ..storefront = {'home_url': '/shop', 'cart_url': '/shop/cart'};
    await _boot(tester, panel, size: const Size(400, 800));
    await signIn(tester);
    expect(find.byKey(const Key('storefront-bottom-nav')), findsOneWidget);
    expect(find.byKey(const Key('storefront-footer')), findsNothing);
  });

  testWidgets('brand dark colours and heading font file', (tester) async {
    final panel = FakePanel()
      ..brandExtra = {
        'theme_mode': 'dark',
        'dark_background_color': '#0d0f12',
        'dark_surface_color': '#15181d',
        'dark_text_color': '#f2f4f7',
        'heading_font': 'Shop Serif',
        'heading_font_url': '/shop/assets/serif.ttf',
      };
    await _boot(tester, panel);
    await signIn(tester);
    final ctx = tester.element(find.byType(AdminShell));
    final theme = Theme.of(ctx);
    expect(theme.brightness, Brightness.dark);
    expect(theme.scaffoldBackgroundColor, const Color(0xFF0D0F12));
    expect(theme.colorScheme.surface, const Color(0xFF15181D));
    expect(theme.colorScheme.onSurface, const Color(0xFFF2F4F7));
    expect(theme.textTheme.headlineSmall?.fontFamily, 'Shop Serif');
    expect(panel.requests.where((r) => r.url.path == '/shop/assets/serif.ttf'),
        hasLength(1));
  });
}
