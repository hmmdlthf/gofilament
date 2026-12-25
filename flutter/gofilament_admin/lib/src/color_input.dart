import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'i18n.dart';
import 'theme.dart';

/// The field of a colour (Go: `forms.ColorPicker`): its code as text, with a
/// sample that opens a picker. It may be empty.
class ColorInput extends StatelessWidget {
  const ColorInput({
    super.key,
    required this.controller,
    required this.enabled,
    required this.decoration,
    required this.onChanged,
    this.validator,
  });

  final TextEditingController controller;
  final bool enabled;
  final InputDecoration decoration;
  final VoidCallback onChanged;
  final String? Function(String?)? validator;

  Future<void> _pick(BuildContext context) async {
    final chosen = await showDialog<String>(
      context: context,
      builder: (_) => ColorDialog(
        title: decoration.labelText ?? '',
        initial: parseColor(controller.text),
      ),
    );
    if (chosen == null) return;
    controller.text = chosen;
    onChanged();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return ValueListenableBuilder(
      valueListenable: controller,
      builder: (context, value, _) {
        final color = parseColor(value.text);
        return TextFormField(
          controller: controller,
          enabled: enabled,
          inputFormatters: [
            FilteringTextInputFormatter.allow(RegExp('[#0-9a-fA-F]')),
            LengthLimitingTextInputFormatter(7),
          ],
          decoration: decoration.copyWith(
            hintText: decoration.hintText ?? '#4F46E5',
            prefixIcon: Padding(
              padding: const EdgeInsets.all(6),
              child: Tooltip(
                message: tr('Pick a colour'),
                child: InkWell(
                  borderRadius: BorderRadius.circular(6),
                  onTap: enabled ? () => _pick(context) : null,
                  child: Container(
                    width: 26,
                    height: 26,
                    decoration: BoxDecoration(
                      color: color,
                      borderRadius: BorderRadius.circular(6),
                      border: Border.all(color: scheme.outline),
                    ),
                    child: color == null
                        ? Icon(
                            Icons.colorize_outlined,
                            size: 16,
                            color: scheme.onSurfaceVariant,
                          )
                        : null,
                  ),
                ),
              ),
            ),
            suffixIcon: value.text.isEmpty || !enabled
                ? null
                : IconButton(
                    tooltip: tr('Clear'),
                    icon: const Icon(Icons.close, size: 16),
                    onPressed: () {
                      controller.clear();
                      onChanged();
                    },
                  ),
          ),
          onChanged: (_) => onChanged(),
          validator: (v) {
            final missing = validator?.call(v);
            if (missing != null) return missing;
            final text = v?.trim() ?? '';
            return text.isNotEmpty && parseColor(text) == null
                ? tr('Give a colour like #4F46E5')
                : null;
          },
        );
      },
    );
  }
}

/// Writes [color] as `#RRGGBB`.
String colorCode(Color color) =>
    '#${(color.toARGB32() & 0xFFFFFF).toRadixString(16).padLeft(6, '0').toUpperCase()}';

/// Picks a colour by hue, strength and lightness; pops its code.
class ColorDialog extends StatefulWidget {
  const ColorDialog({super.key, required this.title, this.initial});

  final String title;
  final Color? initial;

  @override
  State<ColorDialog> createState() => _ColorDialogState();
}

class _ColorDialogState extends State<ColorDialog> {
  static const _samples = [
    0xFFB91C1C,
    0xFFC2410C,
    0xFFA16207,
    0xFF4D7C0F,
    0xFF166534,
    0xFF0F766E,
    0xFF0369A1,
    0xFF1D4ED8,
    0xFF4F46E5,
    0xFF7E22CE,
    0xFFBE185D,
    0xFF1F2937,
    0xFF64748B,
    0xFFF1F5F9,
    0xFFFFFFFF,
    0xFF000000,
  ];

  late HSLColor _color = HSLColor.fromColor(
    widget.initial ?? const Color(0xFF4F46E5),
  );

  Widget _slider(
    String label,
    double value,
    double max,
    List<Color> track,
    ValueChanged<double> onChanged,
  ) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Text(label, style: Theme.of(context).textTheme.labelMedium),
      SizedBox(
        height: 36,
        child: Stack(
          alignment: Alignment.center,
          children: [
            Container(
              height: 12,
              margin: const EdgeInsets.symmetric(horizontal: 12),
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(6),
                gradient: LinearGradient(colors: track),
                border: Border.all(
                  color: Theme.of(context).colorScheme.outline,
                ),
              ),
            ),
            SliderTheme(
              data: SliderThemeData(
                trackHeight: 0,
                activeTrackColor: Colors.transparent,
                inactiveTrackColor: Colors.transparent,
                thumbColor: _color.toColor(),
                overlayShape: SliderComponentShape.noOverlay,
              ),
              child: Slider(
                value: value.clamp(0, max),
                max: max,
                semanticFormatterCallback: (v) => '${(v / max * 100).round()}%',
                onChanged: onChanged,
              ),
            ),
          ],
        ),
      ),
    ],
  );

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final color = _color.toColor();
    void set(HSLColor c) => setState(() => _color = c);
    return AlertDialog(
      title: Text(widget.title),
      content: SizedBox(
        width: 320,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(
                height: 56,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: color,
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: scheme.outline),
                ),
                child: Text(
                  colorCode(color),
                  style: TextStyle(
                    color: inkOn(color),
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              const SizedBox(height: 12),
              _slider(tr('Colour'), _color.hue, 360, [
                for (var h = 0; h <= 360; h += 60)
                  HSLColor.fromAHSL(1, h.toDouble() % 360, 0.9, 0.5).toColor(),
              ], (v) => set(_color.withHue(v % 360))),
              _slider(tr('Strength'), _color.saturation, 1, [
                _color.withSaturation(0).toColor(),
                _color.withSaturation(1).toColor(),
              ], (v) => set(_color.withSaturation(v))),
              _slider(tr('Lightness'), _color.lightness, 1, [
                Colors.black,
                _color.withLightness(0.5).toColor(),
                Colors.white,
              ], (v) => set(_color.withLightness(v))),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final s in _samples)
                    InkWell(
                      borderRadius: BorderRadius.circular(6),
                      onTap: () => set(HSLColor.fromColor(Color(s))),
                      child: Container(
                        width: 32,
                        height: 32,
                        decoration: BoxDecoration(
                          color: Color(s),
                          borderRadius: BorderRadius.circular(6),
                          border: Border.all(color: scheme.outline),
                        ),
                      ),
                    ),
                ],
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(tr('Cancel')),
        ),
        FilledButton(
          key: const Key('color-choose'),
          onPressed: () => Navigator.of(context).pop(colorCode(color)),
          child: Text(tr('Choose')),
        ),
      ],
    );
  }
}
