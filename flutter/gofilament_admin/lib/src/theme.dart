import 'package:flutter/material.dart';

import 'responsive.dart';

/// The panel's colour palettes (primary, gray, success, danger, warning, info,
/// accent, ...), each with the shades 50..950, as sent by the server.
@immutable
class AdminPalette extends ThemeExtension<AdminPalette> {
  const AdminPalette(this.roles);

  final Map<String, Map<int, Color>> roles;

  static const _fallback = <String, int>{
    'primary': 0xFF4F46E5,
    'accent': 0xFF7C3AED,
    'success': 0xFF059669,
    'danger': 0xFFE11D48,
    'warning': 0xFFD97706,
    'info': 0xFF2563EB,
    'gray': 0xFF64748B,
  };

  /// Parses the `theme.colors` object of the boot / schema payload.
  factory AdminPalette.fromJson(dynamic json) {
    final roles = <String, Map<int, Color>>{};
    if (json is Map) {
      json.forEach((role, shades) {
        if (shades is! Map) return;
        final parsed = <int, Color>{};
        shades.forEach((shade, hex) {
          final s = int.tryParse('$shade');
          final c = parseColor('$hex');
          if (s != null && c != null) parsed[s] = c;
        });
        if (parsed.isNotEmpty) roles['$role'] = parsed;
      });
    }
    return AdminPalette(roles);
  }

  /// The colour of [role] at [shade], falling back to the nearest shade and
  /// then to a built-in default so widgets never crash on a missing palette.
  Color color(String role, [int shade = 600]) {
    final shades = roles[role] ?? roles[_alias(role)];
    if (shades != null && shades.isNotEmpty) {
      if (shades.containsKey(shade)) return shades[shade]!;
      final keys = shades.keys.toList()
        ..sort((a, b) => (a - shade).abs().compareTo((b - shade).abs()));
      return shades[keys.first]!;
    }
    return Color(
        _fallback[role] ?? _fallback[_alias(role)] ?? _fallback['gray']!);
  }

  static String _alias(String role) {
    switch (role) {
      case 'secondary':
        return 'gray';
      case 'error':
        return 'danger';
      default:
        return role;
    }
  }

  @override
  AdminPalette copyWith({Map<String, Map<int, Color>>? roles}) =>
      AdminPalette(roles ?? this.roles);

  @override
  AdminPalette lerp(ThemeExtension<AdminPalette>? other, double t) =>
      t < 0.5 ? this : (other as AdminPalette? ?? this);

  static AdminPalette of(BuildContext context) =>
      Theme.of(context).extension<AdminPalette>() ?? const AdminPalette({});
}

/// Parses "#RRGGBB" / "#RRGGBBAA" / "RRGGBB".
Color? parseColor(String hex) {
  var h = hex.trim().replaceFirst('#', '');
  if (h.length == 3) h = h.split('').map((c) => '$c$c').join();
  if (h.length == 6) h = 'FF$h';
  if (h.length == 8 && hex.trim().replaceFirst('#', '').length == 8) {
    // CSS order is RRGGBBAA, Flutter wants AARRGGBB
    h = h.substring(6) + h.substring(0, 6);
  }
  final v = int.tryParse(h, radix: 16);
  return v == null || h.length != 8 ? null : Color(v);
}

/// Font sizes per layout: (bodyLarge, bodyMedium, bodySmall, titleLarge,
/// titleMedium, titleSmall, labelLarge, labelMedium, labelSmall).
const _fontSizes = <AdminFormFactor, List<double>>{
  AdminFormFactor.phone: [15, 14, 12, 19, 16, 14, 14, 12, 11],
  AdminFormFactor.tablet: [15, 14, 12.5, 20, 16, 14, 14, 12, 11],
  AdminFormFactor.desktop: [14, 13.5, 12, 20, 15, 13.5, 13.5, 12, 11],
};

TextTheme _sizedText(TextTheme t, AdminFormFactor f) {
  final s = _fontSizes[f]!;
  TextStyle? z(TextStyle? style, double size) =>
      style?.copyWith(fontSize: size);
  return t.copyWith(
    bodyLarge: z(t.bodyLarge, s[0]),
    bodyMedium: z(t.bodyMedium, s[1]),
    bodySmall: z(t.bodySmall, s[2]),
    titleLarge: z(t.titleLarge, s[3]),
    titleMedium: z(t.titleMedium, s[4]),
    titleSmall: z(t.titleSmall, s[5]),
    labelLarge: z(t.labelLarge, s[6]),
    labelMedium: z(t.labelMedium, s[7]),
    labelSmall: z(t.labelSmall, s[8]),
  );
}

/// Shape and surface tokens from the panel's brand (filament.Brand), so a
/// panel can look like the site it belongs to. Null fields keep the
/// defaults.
@immutable
class AdminBrandStyle {
  const AdminBrandStyle(
      {this.radius,
      this.buttonShape,
      this.background,
      this.surface,
      this.text,
      this.headingFont,
      this.darkBackground,
      this.darkSurface,
      this.darkText,
      this.sidebar,
      this.sidebarText,
      this.topbar,
      this.topbarText,
      this.darkSidebar,
      this.darkSidebarText,
      this.compact = false});

  /// Reads brand['radius'], ['button_shape'], ['background_color'],
  /// ['surface_color'], ['text_color'], their dark_ variants,
  /// ['heading_font'] and ['density'].
  factory AdminBrandStyle.fromBrand(Map<String, dynamic> brand) {
    final r = brand['radius'];
    return AdminBrandStyle(
      radius: r is num ? r.toDouble().clamp(0, 32).toDouble() : null,
      buttonShape: _str(brand['button_shape']),
      background: _hex(brand['background_color']),
      surface: _hex(brand['surface_color']),
      text: _hex(brand['text_color']),
      headingFont: _str(brand['heading_font']),
      darkBackground: _hex(brand['dark_background_color']),
      darkSurface: _hex(brand['dark_surface_color']),
      darkText: _hex(brand['dark_text_color']),
      sidebar: _hex(brand['sidebar_color']),
      sidebarText: _hex(brand['sidebar_text_color']),
      topbar: _hex(brand['topbar_color']),
      topbarText: _hex(brand['topbar_text_color']),
      darkSidebar: _hex(brand['dark_sidebar_color']),
      darkSidebarText: _hex(brand['dark_sidebar_text_color']),
      compact: brand['density'] == 'compact',
    );
  }

  final double? radius;

  /// 'pill', 'rounded' or 'square'.
  final String? buttonShape;
  final Color? background;
  final Color? surface;
  final Color? text;
  final String? headingFont;

  /// Dark-mode page, card and body text colours.
  final Color? darkBackground;
  final Color? darkSurface;
  final Color? darkText;

  /// The side menu's and top bar's own colours; null means the surface. In
  /// dark mode the top bar keeps the surface colour.
  final Color? sidebar;
  final Color? sidebarText;
  final Color? topbar;
  final Color? topbarText;
  final Color? darkSidebar;
  final Color? darkSidebarText;
  final bool compact;

  /// Whether the brand sets colours of its own beyond the palettes.
  bool get _coloured =>
      background != null ||
      surface != null ||
      sidebar != null ||
      topbar != null ||
      darkBackground != null ||
      darkSurface != null ||
      darkSidebar != null;

  static String? _str(Object? v) => v is String && v.isNotEmpty ? v : null;

  static Color? _hex(Object? v) {
    if (v is! String) return null;
    var h = v.trim().replaceFirst('#', '');
    if (h.length == 3) h = h.split('').map((c) => '$c$c').join();
    if (h.length != 6) return null;
    final n = int.tryParse(h, radix: 16);
    return n == null ? null : Color(0xFF000000 | n);
  }

  @override
  bool operator ==(Object other) =>
      other is AdminBrandStyle &&
      other.radius == radius &&
      other.buttonShape == buttonShape &&
      other.background == background &&
      other.surface == surface &&
      other.text == text &&
      other.headingFont == headingFont &&
      other.darkBackground == darkBackground &&
      other.darkSurface == darkSurface &&
      other.darkText == darkText &&
      other.sidebar == sidebar &&
      other.sidebarText == sidebarText &&
      other.topbar == topbar &&
      other.topbarText == topbarText &&
      other.darkSidebar == darkSidebar &&
      other.darkSidebarText == darkSidebarText &&
      other.compact == compact;

  @override
  int get hashCode => Object.hash(
      radius,
      buttonShape,
      background,
      surface,
      text,
      headingFont,
      darkBackground,
      darkSurface,
      darkText,
      sidebar,
      sidebarText,
      topbar,
      topbarText,
      darkSidebar,
      darkSidebarText,
      compact);
}

/// The WCAG contrast of two colours, from 1 (the same) to 21.
double colorContrast(Color a, Color b) {
  final x = a.computeLuminance(), y = b.computeLuminance();
  return (x > y ? x + 0.05 : y + 0.05) / (x > y ? y + 0.05 : x + 0.05);
}

/// White, or near-black where white is hard to read on [background].
Color inkOn(Color background) =>
    colorContrast(background, Colors.white) >= 3
        ? Colors.white
        : const Color(0xFF111827);

/// The colours of the side menu and the top bar, when the brand gives them
/// their own ([AdminBrandStyle.sidebar], [AdminBrandStyle.topbar]). The
/// theme below such a bar has the bar as its surface.
@immutable
class AdminBars extends ThemeExtension<AdminBars> {
  const AdminBars({this.sidebar, this.topbar});

  final ({Color color, Color text})? sidebar;
  final ({Color color, Color text})? topbar;

  @override
  AdminBars copyWith() => this;

  @override
  AdminBars lerp(ThemeExtension<AdminBars>? other, double t) =>
      t < 0.5 ? this : (other as AdminBars? ?? this);
}

/// Draws the side menu or the top bar ([bar]) in its own colours. Dialogs
/// opened from inside use [pageTheme] to look like the page.
class AdminBarTheme extends StatelessWidget {
  const AdminBarTheme.sidebar({super.key, required this.child})
      : _sidebar = true;
  const AdminBarTheme.topbar({super.key, required this.child})
      : _sidebar = false;

  final Widget child;
  final bool _sidebar;

  /// The theme of the page around the bar [context] is in.
  static ThemeData pageTheme(BuildContext context) =>
      context.getInheritedWidgetOfExactType<_PageTheme>()?.data ??
      Theme.of(context);

  @override
  Widget build(BuildContext context) {
    final page = Theme.of(context);
    final bars = page.extension<AdminBars>();
    final bar = _sidebar ? bars?.sidebar : bars?.topbar;
    return _PageTheme(
      data: page,
      child: bar == null
          ? child
          : Theme(
              data: _barTheme(page, bar.color, bar.text),
              // for text without a colour of its own
              child: DefaultTextStyle.merge(
                  style: TextStyle(color: bar.text), child: child),
            ),
    );
  }
}

class _PageTheme extends InheritedWidget {
  const _PageTheme({required this.data, required super.child});

  final ThemeData data;

  @override
  bool updateShouldNotify(_PageTheme old) => old.data != data;
}

/// [page] with everything drawn in [text] on [color]: any readable pair
/// works, whatever the primary colour.
ThemeData _barTheme(ThemeData page, Color color, Color text) {
  Color mix(double amount) =>
      Color.alphaBlend(text.withValues(alpha: amount), color);
  final line = mix(0.14);
  final palette = page.extension<AdminPalette>() ?? const AdminPalette({});
  return page.copyWith(
    colorScheme: page.colorScheme.copyWith(
      primary: text,
      onPrimary: color,
      surface: color,
      onSurface: text,
      onSurfaceVariant: mix(0.74),
      outline: line,
      outlineVariant: line,
      surfaceContainerLowest: color,
      surfaceContainerLow: mix(0.04),
      surfaceContainer: mix(0.06),
      surfaceContainerHigh: mix(0.08),
      surfaceContainerHighest: mix(0.12),
    ),
    textTheme: page.textTheme.apply(bodyColor: text, displayColor: text),
    iconTheme: page.iconTheme.copyWith(color: text),
    dividerColor: line,
    dividerTheme: page.dividerTheme.copyWith(color: line),
    hoverColor: text.withValues(alpha: 0.08),
    focusColor: text.withValues(alpha: 0.12),
    highlightColor: text.withValues(alpha: 0.08),
    splashColor: text.withValues(alpha: 0.1),
    extensions: [
      ...page.extensions.values.where((e) => e is! AdminPalette),
      // the selected entry is a wash of primary 500; the other shades stay,
      // for the brand mark
      palette.copyWith(roles: {
        ...palette.roles,
        'primary': {...?palette.roles['primary'], 500: text},
      }),
    ],
  );
}

/// The font for letters a theme's own font lacks: Arabic, shipped with this
/// package so that it also shows without the internet.
const List<String> adminFontFallback = ['packages/gofilament_admin/Tajawal'];

/// Builds the Material theme from the panel palettes, sized for
/// [formFactor] (see [AdminSizes]). [style] applies the brand's shape and
/// surface tokens (dark mode uses the dark_ colours when the brand has them).
ThemeData buildAdminTheme(AdminPalette palette, Brightness brightness,
    {String? fontFamily,
    AdminFormFactor formFactor = AdminFormFactor.desktop,
    AdminBrandStyle style = const AdminBrandStyle()}) {
  final sizes = AdminSizes.forFormFactor(formFactor);
  final font = (fontFamily == null || fontFamily.isEmpty) ? null : fontFamily;
  var baseText = _sizedText(
      ThemeData(
              useMaterial3: true,
              brightness: brightness,
              fontFamily: font,
              fontFamilyFallback: adminFontFallback)
          .textTheme,
      formFactor);
  final heading = style.headingFont;
  if (heading != null) {
    TextStyle? h(TextStyle? t) => t?.copyWith(fontFamily: heading);
    baseText = baseText.copyWith(
      displayLarge: h(baseText.displayLarge),
      displayMedium: h(baseText.displayMedium),
      displaySmall: h(baseText.displaySmall),
      headlineLarge: h(baseText.headlineLarge),
      headlineMedium: h(baseText.headlineMedium),
      headlineSmall: h(baseText.headlineSmall),
      titleLarge: h(baseText.titleLarge),
    );
  }
  // vertical padding that makes a single-line field sizes.controlHeight tall
  final fieldFont = _fontSizes[formFactor]![0];
  final fieldPad = ((sizes.controlHeight - fieldFont * 1.45) / 2)
      .clamp(6.0, 14.0)
      .toDouble();
  final dark = brightness == Brightness.dark;
  final accent = palette.color('accent', dark ? 500 : 600);

  final background = dark
      ? (style.darkBackground ?? palette.color('gray', 950))
      : (style.background ?? palette.color('gray', 50));
  final surface = dark
      ? (style.darkSurface ?? palette.color('gray', 900))
      : (style.surface ?? Colors.white);
  // a brand's primary may be too dark for its dark cards: use the first
  // shade that shows
  final primary = dark && style._coloured
      ? [500, 400, 300].map((s) => palette.color('primary', s)).firstWhere(
          (c) => colorContrast(c, surface) >= 4,
          orElse: () => palette.color('primary', 200))
      : palette.color('primary', dark ? 500 : 600);
  final onPrimary = style._coloured ? inkOn(primary) : Colors.white;
  final outline =
      dark ? palette.color('gray', 700) : palette.color('gray', 200);
  final text = dark
      ? (style.darkText ?? palette.color('gray', 50))
      : (style.text ?? palette.color('gray', 900));
  final muted = dark ? palette.color('gray', 400) : palette.color('gray', 500);

  final ownText = dark ? style.darkText : style.text;
  if (ownText != null) {
    baseText = baseText.apply(bodyColor: ownText, displayColor: ownText);
  }

  ({Color color, Color text})? bar(Color? color, Color? ink) =>
      color == null ? null : (color: color, text: ink ?? inkOn(color));
  final bars = AdminBars(
    sidebar: dark
        ? bar(style.darkSidebar, style.darkSidebarText)
        : bar(style.sidebar, style.sidebarText),
    topbar: dark ? null : bar(style.topbar, style.topbarText),
  );

  final scheme = ColorScheme.fromSeed(
          seedColor: palette.color('primary', 600), brightness: brightness)
      .copyWith(
    primary: primary,
    onPrimary: onPrimary,
    secondary: accent,
    onSecondary: Colors.white,
    error: palette.color('danger', dark ? 400 : 600),
    surface: surface,
    onSurface: text,
    onSurfaceVariant: muted,
    outline: outline,
    outlineVariant: outline,
    surfaceContainerLowest: surface,
    surfaceContainerLow:
        dark ? palette.color('gray', 900) : palette.color('gray', 50),
    surfaceContainer:
        dark ? palette.color('gray', 800) : palette.color('gray', 100),
    surfaceContainerHigh:
        dark ? palette.color('gray', 800) : palette.color('gray', 100),
    surfaceContainerHighest:
        dark ? palette.color('gray', 700) : palette.color('gray', 200),
  );

  final r = style.radius ?? sizes.radius;
  final radius = BorderRadius.circular(r);
  final buttonRadius = switch (style.buttonShape) {
    'pill' => BorderRadius.circular(999),
    'square' => BorderRadius.zero,
    _ => radius,
  };
  final cardRadius = BorderRadius.circular(style.radius ?? 14);
  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: scheme,
    fontFamily: font,
    fontFamilyFallback: adminFontFallback,
    textTheme: baseText,
    visualDensity:
        style.compact ? VisualDensity.compact : VisualDensity.standard,
    materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
    scaffoldBackgroundColor: background,
    dividerColor: outline,
    dividerTheme: DividerThemeData(color: outline, thickness: 1, space: 1),
    extensions: [palette, sizes, bars],
    appBarTheme: AppBarTheme(
      backgroundColor: surface,
      foregroundColor: text,
      elevation: 0,
      scrolledUnderElevation: 0,
      surfaceTintColor: Colors.transparent,
      toolbarHeight: sizes.topBarHeight,
      titleTextStyle: baseText.titleMedium
          ?.copyWith(fontWeight: FontWeight.w600, color: text),
    ),
    iconButtonTheme: IconButtonThemeData(
      style: IconButton.styleFrom(
        minimumSize: Size.square(sizes.iconButtonSize),
        fixedSize: Size.square(sizes.iconButtonSize),
        padding: EdgeInsets.zero,
        iconSize: sizes.iconSize,
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
      ),
    ),
    listTileTheme: ListTileThemeData(
      dense: formFactor == AdminFormFactor.desktop,
      contentPadding: EdgeInsets.symmetric(horizontal: sizes.pagePadding),
    ),
    floatingActionButtonTheme: FloatingActionButtonThemeData(
      backgroundColor: primary,
      foregroundColor: onPrimary,
      elevation: 2,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      showDragHandle: true,
      shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(24))),
    ),
    cardTheme: CardThemeData(
      color: surface,
      elevation: 0,
      margin: EdgeInsets.zero,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
          borderRadius: cardRadius, side: BorderSide(color: outline)),
    ),
    inputDecorationTheme: InputDecorationTheme(
      isDense: true,
      filled: true,
      fillColor: dark ? palette.color('gray', 950) : Colors.white,
      contentPadding: EdgeInsets.symmetric(horizontal: 12, vertical: fieldPad),
      prefixIconConstraints:
          BoxConstraints(minWidth: sizes.controlHeight, minHeight: 20),
      suffixIconConstraints:
          BoxConstraints(minWidth: sizes.controlHeight, minHeight: 20),
      hintStyle: TextStyle(color: muted, fontSize: fieldFont),
      border: OutlineInputBorder(
          borderRadius: radius, borderSide: BorderSide(color: outline)),
      enabledBorder: OutlineInputBorder(
          borderRadius: radius, borderSide: BorderSide(color: outline)),
      focusedBorder: OutlineInputBorder(
          borderRadius: radius,
          borderSide: BorderSide(color: primary, width: 1.6)),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        minimumSize: Size(0, sizes.controlHeight),
        padding: const EdgeInsets.symmetric(horizontal: 16),
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        shape: RoundedRectangleBorder(borderRadius: buttonRadius),
        textStyle: baseText.labelLarge?.copyWith(fontWeight: FontWeight.w600),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        minimumSize: Size(0, sizes.controlHeight),
        padding: const EdgeInsets.symmetric(horizontal: 16),
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        shape: RoundedRectangleBorder(borderRadius: buttonRadius),
        side: BorderSide(color: outline),
        textStyle: baseText.labelLarge?.copyWith(fontWeight: FontWeight.w600),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        minimumSize: Size(0, sizes.controlHeight),
        tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        shape: RoundedRectangleBorder(borderRadius: buttonRadius),
      ),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: surface,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
    ),
    dataTableTheme: DataTableThemeData(
      headingTextStyle: TextStyle(
          fontWeight: FontWeight.w600,
          fontSize: 12,
          color: muted,
          letterSpacing: 0.4),
      dataTextStyle:
          TextStyle(fontSize: _fontSizes[formFactor]![1], color: text),
      headingRowHeight: 44,
      dataRowMinHeight: 48,
      dataRowMaxHeight: 56,
      dividerThickness: 1,
    ),
    snackBarTheme: const SnackBarThemeData(behavior: SnackBarBehavior.floating),
  );
}
