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
/// location) whose tap, given to [builder], is the app's own navigation
/// ([onTap]) whether walkthroughs are on or not. With a walkthrough
/// navigator (set by `SupportGuide`), the link's own tap runs after it, so
/// the walk sees the press; it opens [path] only if [onTap] did not get
/// there (`AdminGuideNavigator.open` leaves the screen it is on). A walk's
/// "Take me there" opens [path] through the navigator.
Widget guideLink({
  required String key,
  required String path,
  required VoidCallback onTap,
  required Widget Function(BuildContext context, VoidCallback onTap) builder,
  String? label,
}) => GuideTarget.link(
  key: key,
  path: path,
  label: label,
  builder: (context, done) {
    if (GuideMarksScope.of(context)?.navigator == null) {
      return builder(context, onTap);
    }
    return builder(context, () {
      onTap();
      done();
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
