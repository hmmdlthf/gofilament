import 'dart:js_interop';

import 'package:flutter/material.dart';
import 'package:web/web.dart' as web;

/// An HTML page in a frame, drawn [width] pixels wide and made smaller to fit.
Widget htmlFrame(String html, {required double width}) =>
    _HtmlFrame(html: html, width: width);

class _HtmlFrame extends StatefulWidget {
  const _HtmlFrame({required this.html, required this.width});

  final String html;
  final double width;

  @override
  State<_HtmlFrame> createState() => _HtmlFrameState();
}

class _HtmlFrameState extends State<_HtmlFrame> {
  web.HTMLIFrameElement? _frame;
  Size _size = Size.zero;

  @override
  void didUpdateWidget(_HtmlFrame old) {
    super.didUpdateWidget(old);
    if (old.html != widget.html) _frame?.srcdoc = widget.html.toJS;
    _fit();
  }

  void _fit() {
    final f = _frame;
    if (f == null || _size.isEmpty) return;
    final scale = _size.width < widget.width ? _size.width / widget.width : 1.0;
    f.style
      ..width = '${widget.width}px'
      ..height = '${_size.height / scale}px'
      ..left = '${(_size.width - widget.width * scale) / 2}px'
      ..transform = 'scale($scale)';
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) {
      _size = box.biggest;
      _fit();
      return HtmlElementView.fromTagName(
        tagName: 'div',
        onElementCreated: (el) {
          final f = web.HTMLIFrameElement()
            // the page's scripts run, but can't reach the app
            ..setAttribute('sandbox', 'allow-scripts')
            ..srcdoc = widget.html.toJS;
          f.style
            ..position = 'absolute'
            ..top = '0'
            ..border = '0'
            ..background = '#fff'
            ..transformOrigin = '0 0';
          (el as web.HTMLElement)
            ..style.overflow = 'hidden'
            ..style.position = 'relative'
            ..append(f);
          _frame = f;
          _fit();
        },
      );
    },
  );
}
