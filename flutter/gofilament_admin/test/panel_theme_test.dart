import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

import 'admin_test.dart' show pumpApp, signIn;
import 'fake_panel.dart';

const _theme = {
  'background_color': '#F3F8FB',
  'surface_color': '#FFFFFF',
  'text_color': '#0F2A3D',
  'sidebar_color': '#0B3550',
  'sidebar_text_color': '#E6F2F9',
  'topbar_color': '#0F5F59',
  'topbar_text_color': '#FFFFFF',
  'dark_surface_color': '#0D2638',
  'dark_sidebar_color': '#05131E',
  'dark_sidebar_text_color': '#D5E7F2',
};

Color? _barColor(WidgetTester tester, Finder bar) =>
    ((tester.widget<Container>(bar)).decoration as BoxDecoration).color;

/// The colour a text is drawn in.
Color? _textColor(WidgetTester tester, Finder text) =>
    tester.widget<RichText>(text).text.style?.color;

Finder _paragraph(Finder in_, String text) => find.descendant(
  of: find.descendant(of: in_, matching: find.text(text)),
  matching: find.byType(RichText),
);

void main() {
  testWidgets('the side menu and top bar have their own colours', (
    tester,
  ) async {
    final panel = FakePanel()..brandExtra = {..._theme};
    await pumpApp(tester, panel);
    await signIn(tester);

    final sidebar = find.byKey(const Key('sidebar-expanded'));
    expect(_barColor(tester, sidebar), const Color(0xFF0B3550));
    expect(
      _textColor(tester, _paragraph(sidebar, 'Dashboard')),
      const Color(0xFFE6F2F9),
    );
    expect(
      _textColor(tester, _paragraph(sidebar, 'Acme Stores')),
      const Color(0xFFE6F2F9),
    );
    final title = find.byKey(const Key('topbar-title'));
    expect(
      _textColor(
        tester,
        find.descendant(of: title, matching: find.byType(RichText)),
      ),
      Colors.white,
    );

    // what opens from the bar looks like the page
    await tester.tap(find.byKey(const Key('account-menu')));
    await tester.pumpAndSettle();
    final hub = Theme.of(tester.element(find.text('Sign out')));
    expect(hub.colorScheme.surface, Colors.white);
    expect(hub.colorScheme.onSurface, const Color(0xFF0F2A3D));
  });

  testWidgets('the drawer of a phone has the side menu colours', (
    tester,
  ) async {
    final panel = FakePanel()..brandExtra = {..._theme};
    await pumpApp(tester, panel, size: const Size(390, 800));
    await signIn(tester);
    await tester.tap(find.byTooltip('Menu'));
    await tester.pumpAndSettle();
    final drawer = find.byType(Drawer);
    expect(
      tester.widget<Drawer>(drawer).backgroundColor,
      const Color(0xFF0B3550),
    );
    expect(
      _textColor(tester, _paragraph(drawer, 'Dashboard')),
      const Color(0xFFE6F2F9),
    );
  });

  testWidgets('a change that can change the panel shows at once', (
    tester,
  ) async {
    final panel = FakePanel()..itemsRefreshPanel = true;
    final api = panel.api();
    tester.view.physicalSize = const Size(1400, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(GoFilamentAdmin(api: api));
    await tester.pumpAndSettle();
    await signIn(tester);
    final sidebar = find.byKey(const Key('sidebar-expanded'));
    Brightness brightness() => Theme.of(tester.element(sidebar)).brightness;
    expect(_barColor(tester, sidebar), Colors.white);

    panel.brandExtra = {..._theme, 'theme_mode': 'dark'};
    await api.runAction('items', '1', 'archive');
    await tester.pumpAndSettle();
    expect(_barColor(tester, sidebar), const Color(0xFF05131E));
    expect(brightness(), Brightness.dark);

    // a theme that fixes no mode gives the user's own choice back
    panel.brandExtra = {..._theme};
    await api.runAction('items', '1', 'archive');
    await tester.pumpAndSettle();
    expect(_barColor(tester, sidebar), const Color(0xFF0B3550));
    expect(brightness(), Brightness.light);

    // other resources don't
    panel
      ..itemsRefreshPanel = false
      ..brandExtra = {};
    await api.runAction('items', '1', 'archive');
    await api.runAction('items', '1', 'archive');
    await tester.pumpAndSettle();
    expect(
      _barColor(tester, sidebar),
      Colors.white,
      reason: 'the first of the two still refreshed',
    );
  });

  testWidgets('a deep brand colour shows on dark dashboard cards', (
    tester,
  ) async {
    final palette = AdminPalette.fromJson({
      'primary': {'200': '#A7D7B8', '300': '#7FC097', '400': '#2F7D4F'},
    });
    late Color shown, light;
    Widget at(Brightness b, void Function(Color) set) => MaterialApp(
      key: ValueKey(b),
      theme: buildAdminTheme(
        palette,
        b,
        style: const AdminBrandStyle(darkSurface: Color(0xFF1B261E)),
      ),
      home: Builder(
        builder: (context) {
          set(dashboardColor(context, 'primary'));
          return const SizedBox();
        },
      ),
    );
    await tester.pumpWidget(at(Brightness.dark, (c) => shown = c));
    expect(shown, const Color(0xFF7FC097));
    await tester.pumpWidget(at(Brightness.light, (c) => light = c));
    expect(light, palette.color('primary', 600));
  });

  test('a theme in dark mode keeps buttons and links readable', () {
    final palette = AdminPalette.fromJson({
      'primary': {
        '200': '#bbf7d0',
        '300': '#86efac',
        '400': '#4ade80',
        '500': '#166534',
        '600': '#14532d',
      },
    });
    final style = AdminBrandStyle.fromBrand(_theme);
    final dark = buildAdminTheme(palette, Brightness.dark, style: style);
    expect(dark.colorScheme.primary, const Color(0xFF4ADE80));
    expect(dark.colorScheme.onPrimary, const Color(0xFF111827));
    final light = buildAdminTheme(palette, Brightness.light, style: style);
    expect(light.colorScheme.primary, const Color(0xFF14532D));
    expect(light.colorScheme.onPrimary, Colors.white);
    // without a theme nothing moves
    final plain = buildAdminTheme(palette, Brightness.dark);
    expect(plain.colorScheme.primary, const Color(0xFF166534));
    expect(plain.colorScheme.onPrimary, Colors.white);
    expect(plain.extension<AdminBars>()!.sidebar, isNull);
  });

  testWidgets('a colour is typed, picked or cleared', (tester) async {
    final text = TextEditingController();
    addTearDown(text.dispose);
    final form = GlobalKey<FormState>();
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: Form(
            key: form,
            child: ColorInput(
              controller: text,
              enabled: true,
              decoration: const InputDecoration(labelText: 'Side menu'),
              onChanged: () {},
            ),
          ),
        ),
      ),
    );
    expect(form.currentState!.validate(), isTrue, reason: 'may be empty');
    await tester.enterText(find.byType(TextFormField), '#12');
    expect(form.currentState!.validate(), isFalse);
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Clear'));
    await tester.pumpAndSettle();
    expect(text.text, '');

    await tester.tap(find.byTooltip('Pick a colour'));
    await tester.pumpAndSettle();
    await tester.drag(find.byType(Slider).first, const Offset(40, 0));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('color-choose')));
    await tester.pumpAndSettle();
    expect(text.text, matches(RegExp(r'^#[0-9A-F]{6}$')));
    expect(form.currentState!.validate(), isTrue);
  });

  test('a picture may be sent in place', () {
    const gif = 'R0lGODlhAQABAAAAACw=';
    final image = imageFrom('data:image/gif;base64,$gif');
    expect((image as MemoryImage).bytes, base64Decode(gif));
    expect(imageFrom('https://x.test/a.png'), isA<NetworkImage>());
  });
}
