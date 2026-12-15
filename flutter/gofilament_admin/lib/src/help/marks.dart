// Walkthrough marks on the admin's own controls. The names are stable:
//
//   nav.dashboard, nav.resources.<slug>, nav.pages.<id>
//   list.<slug>.create, .search, .filters, .tab.<key>, .header.<action>,
//     .row.menu, .row.<action>
//   form.<slug>.<field>, form.<slug>.save, form.<slug>.cancel
//   view.<slug>.<action>
//
// Only navigation, search, filters, tabs and cancel are safe; password
// and obscured fields are private.

import 'package:flutter/widgets.dart';
import 'package:golaravel/golaravel.dart';

/// A [GuideTarget.link] to [path] (the panel's path and a screen's
/// location) that keeps working without walkthroughs: [builder] gets the
/// link's tap, which opens [path] through the walkthrough navigator, when
/// `SupportGuide` set one, and [onTap] (the app's own navigation)
/// otherwise. [beforeOpen] runs before the navigator opens [path] (e.g. to
/// close the drawer the link sits in).
Widget guideLink({
  required String key,
  required String path,
  required VoidCallback onTap,
  required Widget Function(BuildContext context, VoidCallback onTap) builder,
  void Function(BuildContext context)? beforeOpen,
  String? label,
}) => GuideTarget.link(
  key: key,
  path: path,
  label: label,
  builder: (context, open) {
    if (GuideMarksScope.of(context)?.navigator == null) {
      return builder(context, onTap);
    }
    return builder(context, () {
      beforeOpen?.call(context);
      open();
    });
  },
);

/// The walkthrough mark of navigation entry [id] (`dashboard`,
/// `resource:<slug>`, `page:<id>`) and the screen location it opens:
/// `nav.dashboard` and `/`, `nav.resources.<slug>` and
/// `/resources/<slug>`, `nav.pages.<id>` and `/pages/<id>`. Null for an
/// entry with no mark (workflow maps).
({String key, String location})? navMark(String id) => switch (id) {
  'dashboard' => (key: 'nav.dashboard', location: '/'),
  _ when id.startsWith('resource:') => (
    key: 'nav.resources.${id.substring(9)}',
    location: '/resources/${id.substring(9)}',
  ),
  _ when id.startsWith('page:') => (
    key: 'nav.pages.${id.substring(5)}',
    location: '/pages/${id.substring(5)}',
  ),
  _ => null,
};
