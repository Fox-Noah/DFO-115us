import 'package:material_ui/material_ui.dart';

/// Window chrome shared by the launcher and GM workbench.
///
/// The drag regions deliberately exclude interactive controls so resizing,
/// dragging and caption-button clicks do not compete for the same hit area.
class LauncherWindowTitleBar extends StatelessWidget {
  const LauncherWindowTitleBar({
    super.key,
    required this.title,
    required this.onDrag,
    required this.onToggleMaximize,
    required this.onMinimize,
    required this.onClose,
    this.leadingControls,
    this.trailingActions,
  });

  final String title;
  final VoidCallback onDrag;
  final VoidCallback onToggleMaximize;
  final VoidCallback onMinimize;
  final VoidCallback onClose;
  final Widget? leadingControls;
  final Widget? trailingActions;

  Widget _dragRegion(Widget child) => GestureDetector(
    behavior: HitTestBehavior.opaque,
    onPanStart: (_) => onDrag(),
    onDoubleTap: onToggleMaximize,
    child: child,
  );

  Widget _captionButton(
    IconData icon,
    String label,
    VoidCallback onPressed, {
    bool close = false,
  }) => Tooltip(
    message: label,
    child: SizedBox(
      width: 46,
      height: 54,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onPressed,
          hoverColor: close ? const Color(0xffc42b1c) : const Color(0x20ffffff),
          child: Center(
            child: Icon(icon, size: 17, color: const Color(0xffe5e8ee)),
          ),
        ),
      ),
    ),
  );

  @override
  Widget build(BuildContext context) => Container(
    height: 54,
    decoration: const BoxDecoration(
      color: Color(0xf0141820),
      border: Border(bottom: BorderSide(color: Color(0x22ffffff))),
    ),
    child: Row(
      children: [
        const SizedBox(width: 16),
        _dragRegion(
          SizedBox(
            height: 54,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(
                  Icons.sports_martial_arts_rounded,
                  size: 20,
                  color: Color(0xff9fb6e8),
                ),
                const SizedBox(width: 9),
                Text(
                  title,
                  style: const TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    color: Color(0xffe8ebf0),
                  ),
                ),
              ],
            ),
          ),
        ),
        if (leadingControls != null) ...[
          const SizedBox(width: 20),
          Flexible(fit: FlexFit.loose, child: leadingControls!),
        ],
        Expanded(child: _dragRegion(const SizedBox.expand())),
        if (trailingActions != null) ...[
          trailingActions!,
          const SizedBox(width: 10),
        ],
        _captionButton(Icons.remove_rounded, '最小化', onMinimize),
        _captionButton(Icons.crop_square_rounded, '最大化或还原', onToggleMaximize),
        _captionButton(Icons.close_rounded, '关闭', onClose, close: true),
      ],
    ),
  );
}
