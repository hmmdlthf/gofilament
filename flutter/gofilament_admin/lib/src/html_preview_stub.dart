import 'package:flutter/material.dart';

import 'i18n.dart';

/// Non-web platforms have no browser to draw the page with.
Widget htmlFrame(String html, {required double width}) => Center(
  child: Padding(
    padding: const EdgeInsets.all(16),
    child: Text(tr('Open this screen in a browser to see the preview.')),
  ),
);
