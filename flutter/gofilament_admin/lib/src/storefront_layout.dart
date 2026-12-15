import 'package:flutter/material.dart';

import 'account_hub.dart';
import 'controller.dart';
import 'delegation.dart';
import 'help/marks.dart';
import 'i18n.dart';
import 'login.dart';
import 'responsive.dart';
import 'shell.dart' show NavEntry;
import 'sign_in_options.dart';

/// The signed-in layout of a panel drawn like a shop (Panel.Layout
/// "storefront"): an announcement line, a header with the logo, the site's
/// links, search, cart and account; the panel's pages as tabs (bottom
/// navigation on phones); and the site's footer.
class StorefrontLayout extends StatelessWidget {
  const StorefrontLayout({
    super.key,
    required this.admin,
    required this.entries,
    required this.current,
    required this.onSelect,
    required this.title,
    required this.child,
  });

  final AdminController admin;

  /// The panel's pages (resources, custom pages, maps).
  final List<NavEntry> entries;
  final String current;
  final ValueChanged<String> onSelect;
  final String title;
  final Widget child;

  Map<String, dynamic> get _nav => admin.storefront;

  List<Map<String, dynamic>> _links(String key) {
    final l = _nav[key];
    return l is List
        ? [
            for (final v in l)
              if (v is Map) Map<String, dynamic>.from(v)
          ]
        : const [];
  }

  void _open(String url) {
    if (url.isNotEmpty) admin.leaveTo(url);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final phone = AdminFormFactor.of(context) == AdminFormFactor.phone;
    final announcement = '${_nav['announcement'] ?? ''}';
    final tabs = entries;
    final selected = tabs.indexWhere((e) => e.id == current);

    Widget? bottom;
    if (phone && tabs.isNotEmpty) {
      // at most four tabs plus the account
      final shown = tabs.take(4).toList();
      final index = shown.indexWhere((e) => e.id == current);
      // each destination's tap, as its walkthrough mark hands it over
      final taps = <VoidCallback>[
        for (final e in shown) () => onSelect(e.id),
      ];
      Widget destination(int i) {
        final e = shown[i];
        final item = NavigationDestination(icon: Icon(e.icon), label: e.label);
        final mark = navMark(e.id);
        if (mark == null) return item;
        return guideLink(
          key: mark.key,
          path: '${admin.panelPath}${mark.location}',
          label: e.label,
          onTap: taps[i],
          builder: (_, onTap) {
            taps[i] = onTap;
            return item;
          },
        );
      }

      bottom = NavigationBar(
        key: const Key('storefront-bottom-nav'),
        selectedIndex: index < 0 ? shown.length : index,
        onDestinationSelected: (i) => i == shown.length
            ? showAccountHub(context, admin)
            : taps[i](),
        destinations: [
          for (var i = 0; i < shown.length; i++) destination(i),
          NavigationDestination(
              icon: const Icon(Icons.person_outline), label: tr('Account')),
        ],
      );
    }

    return Scaffold(
      bottomNavigationBar: bottom,
      body: SafeArea(
        child: Column(children: [
          if (announcement.isNotEmpty)
            Container(
              key: const Key('storefront-announcement'),
              width: double.infinity,
              color: theme.colorScheme.primary,
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
              child: Text(announcement,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodySmall
                      ?.copyWith(color: theme.colorScheme.onPrimary)),
            ),
          DelegationBanner(admin: admin),
          _Header(admin: admin, nav: _nav, links: _links('links'), open: _open),
          VerifyEmailBanner(admin: admin),
          if (!phone && tabs.length > 1)
            Material(
              color: theme.colorScheme.surface,
              child: Align(
                alignment: AlignmentDirectional.centerStart,
                child: SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  child: Row(children: [
                    for (final (i, e) in tabs.indexed)
                      Padding(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 4, vertical: 6),
                        child: ChoiceChip(
                          key: Key('storefront-tab-${e.id}'),
                          avatar: Icon(e.icon, size: 18),
                          label: Text(e.label),
                          selected: i == selected,
                          showCheckmark: false,
                          onSelected: (_) => onSelect(e.id),
                        ),
                      ),
                  ]),
                ),
              ),
            ),
          const Divider(height: 1),
          Expanded(
            child: phone
                ? child
                : Column(children: [
                    Expanded(child: child),
                    _Footer(
                        admin: admin,
                        links: _links('footer_links'),
                        text: '${_nav['footer_text'] ?? ''}',
                        open: _open),
                  ]),
          ),
        ]),
      ),
    );
  }
}

class _Header extends StatelessWidget {
  const _Header(
      {required this.admin,
      required this.nav,
      required this.links,
      required this.open});

  final AdminController admin;
  final Map<String, dynamic> nav;
  final List<Map<String, dynamic>> links;
  final ValueChanged<String> open;

  Future<void> _search(BuildContext context) async {
    final url = '${nav['search_url'] ?? ''}';
    final q = await showDialog<String>(
      context: context,
      builder: (ctx) {
        final c = TextEditingController();
        return AlertDialog(
          title: Text(tr('Search')),
          content: TextField(
            key: const Key('storefront-search-input'),
            controller: c,
            autofocus: true,
            onSubmitted: (v) => Navigator.of(ctx).pop(v),
            decoration: const InputDecoration(prefixIcon: Icon(Icons.search)),
          ),
          actions: [
            FilledButton(
                onPressed: () => Navigator.of(ctx).pop(c.text),
                child: Text(tr('Search'))),
          ],
        );
      },
    );
    if (q == null || q.trim().isEmpty) return;
    final sep = url.contains('?') ? '&' : '?';
    open('$url${sep}q=${Uri.encodeQueryComponent(q.trim())}');
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final phone = AdminFormFactor.of(context) == AdminFormFactor.phone;
    final home = '${nav['home_url'] ?? ''}';
    final cart = '${nav['cart_url'] ?? ''}';
    final count = (nav['cart_count'] as num?)?.toInt() ?? 0;
    return Material(
      color: theme.colorScheme.surface,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        child: Row(children: [
          InkWell(
            key: const Key('storefront-home'),
            borderRadius: BorderRadius.circular(8),
            onTap: home.isEmpty ? null : () => open(home),
            child: Padding(
              padding: const EdgeInsets.all(4),
              child: Row(mainAxisSize: MainAxisSize.min, children: [
                BrandMark(admin: admin, size: 32),
                const SizedBox(width: 10),
                Text(admin.brandName,
                    style: theme.textTheme.titleMedium
                        ?.copyWith(fontWeight: FontWeight.w700)),
              ]),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: phone
                ? const SizedBox.shrink()
                : SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: Row(children: [
                      for (final l in links)
                        TextButton(
                            onPressed: () => open('${l['url'] ?? ''}'),
                            child: Text('${l['label'] ?? ''}')),
                    ]),
                  ),
          ),
          if ('${nav['search_url'] ?? ''}'.isNotEmpty)
            IconButton(
                key: const Key('storefront-search'),
                tooltip: tr('Search'),
                icon: const Icon(Icons.search),
                onPressed: () => _search(context)),
          if (cart.isNotEmpty)
            IconButton(
              key: const Key('storefront-cart'),
              tooltip: tr('Cart'),
              icon: Badge(
                isLabelVisible: count > 0,
                label: Text('$count'),
                child: const Icon(Icons.shopping_bag_outlined),
              ),
              onPressed: () => open(cart),
            ),
          if (!phone)
            IconButton(
              key: const Key('storefront-account'),
              tooltip: tr('Account'),
              icon: UserAvatar(admin: admin, radius: 15),
              onPressed: () => showAccountHub(context, admin),
            ),
        ]),
      ),
    );
  }
}

class _Footer extends StatelessWidget {
  const _Footer(
      {required this.admin,
      required this.links,
      required this.text,
      required this.open});

  final AdminController admin;
  final List<Map<String, dynamic>> links;
  final String text;
  final ValueChanged<String> open;

  @override
  Widget build(BuildContext context) {
    if (links.isEmpty && text.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    return Container(
      key: const Key('storefront-footer'),
      width: double.infinity,
      decoration: BoxDecoration(
        color: theme.colorScheme.surface,
        border: Border(top: BorderSide(color: theme.dividerColor)),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      child: Wrap(
        crossAxisAlignment: WrapCrossAlignment.center,
        spacing: 4,
        children: [
          if (text.isNotEmpty)
            Padding(
              padding: const EdgeInsetsDirectional.only(end: 12),
              child: Text(text,
                  style: theme.textTheme.bodySmall?.copyWith(color: muted)),
            ),
          for (final l in links)
            TextButton(
              onPressed: () => open('${l['url'] ?? ''}'),
              child: Text('${l['label'] ?? ''}',
                  style: theme.textTheme.bodySmall?.copyWith(color: muted)),
            ),
        ],
      ),
    );
  }
}
