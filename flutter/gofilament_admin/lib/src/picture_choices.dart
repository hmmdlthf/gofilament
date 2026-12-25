import 'package:flutter/material.dart';

import 'cells.dart' show imageFrom;


/// One choice of [PictureChoices].
class PictureChoice {
  const PictureChoice({
    required this.label,
    this.description = '',
    this.image = '',
    this.key,
  });

  final String label;
  final String description;

  /// The picture's URL. Empty: the card shows its name only.
  final String image;
  final Key? key;
}

/// Choices as cards with a square picture, a name and a line of text: at
/// least two next to each other, as many as four.
class PictureChoices extends StatelessWidget {
  const PictureChoices({
    super.key,
    required this.choices,
    required this.isSelected,
    required this.onTap,
  });

  final List<PictureChoice> choices;
  final bool Function(int index) isSelected;

  /// Null: the choices can't be changed.
  final ValueChanged<int>? onTap;

  static const double _gap = 10;
  static const double _minWidth = 125;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
        builder: (context, box) {
          final columns =
              ((box.maxWidth + _gap) / (_minWidth + _gap)).floor().clamp(2, 4);
          final width =
              ((box.maxWidth - _gap * (columns - 1)) / columns).floorToDouble();
          return Wrap(
            spacing: _gap,
            runSpacing: _gap,
            children: [
              for (var i = 0; i < choices.length; i++)
                SizedBox(width: width, child: _card(context, i)),
            ],
          );
        },
      );

  Widget _card(BuildContext context, int i) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final choice = choices[i];
    final selected = isSelected(i);
    final placeholder = ColoredBox(
      color: colors.surfaceContainerHighest.withValues(alpha: 0.5),
      child: Center(
        child: Icon(Icons.image_outlined, color: colors.onSurfaceVariant),
      ),
    );
    return Semantics(
      button: true,
      selected: selected,
      enabled: onTap != null,
      child: Material(
        color: selected
            ? colors.primary.withValues(alpha: 0.08)
            : Colors.transparent,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(12),
          side: BorderSide(
            color: selected ? colors.primary : theme.dividerColor,
            width: selected ? 2 : 1,
          ),
        ),
        child: InkWell(
          key: choice.key,
          onTap: onTap == null ? null : () => onTap!(i),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            mainAxisSize: MainAxisSize.min,
            children: [
              AspectRatio(
                aspectRatio: 1,
                child: Stack(
                  fit: StackFit.expand,
                  children: [
                    if (choice.image.isEmpty)
                      placeholder
                    else
                      Image(
                        image: imageFrom(choice.image),
                        fit: BoxFit.cover,
                        excludeFromSemantics: true,
                        errorBuilder: (_, __, ___) => placeholder,
                      ),
                    if (selected)
                      PositionedDirectional(
                        top: 6,
                        end: 6,
                        child: CircleAvatar(
                          radius: 11,
                          backgroundColor: colors.primary,
                          child: Icon(
                            Icons.check,
                            size: 15,
                            color: colors.onPrimary,
                          ),
                        ),
                      ),
                  ],
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(9, 7, 9, 9),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      choice.label,
                      style: theme.textTheme.labelLarge,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                    if (choice.description.isNotEmpty) ...[
                      const SizedBox(height: 2),
                      Text(
                        choice.description,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                        maxLines: 3,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
