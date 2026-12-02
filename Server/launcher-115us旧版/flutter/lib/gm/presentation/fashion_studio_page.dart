import 'package:material_ui/material_ui.dart';

import '../gm_palette.dart';

typedef FashionItemArtBuilder = Widget Function(
  Map<String, dynamic> item, {
  double size,
});
typedef FashionPreviewBuilder = Widget Function(
  Map<String, dynamic> appearance,
);
typedef FashionButtonBuilder = Widget Function(
  String label,
  Future<void> Function() action,
);

/// Complete fashion catalog and fitting room, independent of the selected role.
///
/// The selected role only supplies the rendered character preview and the mail
/// destination. Catalog browsing, search, fitting, sets, and drafts stay usable
/// before a role is selected.
class FashionStudioPage extends StatelessWidget {
  const FashionStudioPage({
    super.key,
    required this.parts,
    required this.part,
    required this.mode,
    required this.page,
    required this.total,
    required this.rows,
    required this.sets,
    required this.tryOn,
    required this.appearance,
    required this.hasCharacter,
    required this.focusCatalog,
    required this.playing,
    required this.zoom,
    required this.background,
    required this.backgrounds,
    required this.query,
    required this.shareCode,
    required this.onPartChanged,
    required this.onModeChanged,
    required this.onSearch,
    required this.onResetSearch,
    required this.onPageChanged,
    required this.onToggleFocus,
    required this.onTogglePlaying,
    required this.onZoomChanged,
    required this.onBackgroundChanged,
    required this.onToggleTryOn,
    required this.onApplySet,
    required this.onLoadDraft,
    required this.onSaveDraft,
    required this.onReset,
    required this.onMakeShare,
    required this.onApplyShare,
    required this.onSendMail,
    required this.itemArtBuilder,
    required this.previewBuilder,
    required this.buttonBuilder,
  });

  final List<(String, String)> parts;
  final String part;
  final String mode;
  final int page;
  final int total;
  final List<Map<String, dynamic>> rows;
  final List<Map<String, dynamic>> sets;
  final List<Map<String, dynamic>> tryOn;
  final Map<String, dynamic>? appearance;
  final bool hasCharacter;
  final bool focusCatalog;
  final bool playing;
  final double zoom;
  final int background;
  final List<Color> backgrounds;
  final TextEditingController query;
  final TextEditingController shareCode;
  final ValueChanged<String> onPartChanged;
  final VoidCallback onModeChanged;
  final VoidCallback onSearch;
  final VoidCallback onResetSearch;
  final ValueChanged<int> onPageChanged;
  final VoidCallback onToggleFocus;
  final VoidCallback onTogglePlaying;
  final ValueChanged<double> onZoomChanged;
  final VoidCallback onBackgroundChanged;
  final ValueChanged<Map<String, dynamic>> onToggleTryOn;
  final ValueChanged<List<Map<String, dynamic>>> onApplySet;
  final Future<void> Function() onLoadDraft;
  final Future<void> Function() onSaveDraft;
  final Future<void> Function() onReset;
  final Future<void> Function() onMakeShare;
  final Future<void> Function() onApplyShare;
  final Future<void> Function() onSendMail;
  final FashionItemArtBuilder itemArtBuilder;
  final FashionPreviewBuilder previewBuilder;
  final FashionButtonBuilder buttonBuilder;

  String _partLabel(String key) {
    for (final entry in parts) {
      if (entry.$1 == key) return entry.$2;
    }
    return '时装';
  }

  Widget _card({required String title, required Widget child}) => Container(
    decoration: BoxDecoration(
      color: gmPanelColor,
      border: Border.all(color: gmBorder),
      borderRadius: BorderRadius.circular(10),
    ),
    padding: const EdgeInsets.all(14),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          title,
          style: const TextStyle(
            color: gmInk,
            fontSize: 14,
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(height: 10),
        child,
      ],
    ),
  );

  Widget _searchField() => SizedBox(
    height: 40,
    child: TextField(
      controller: query,
      style: const TextStyle(color: gmInk, fontSize: 12),
      decoration: const InputDecoration(
        hintText: '物品名称或 ID',
        isDense: true,
        filled: true,
        fillColor: gmSurface,
        contentPadding: EdgeInsets.symmetric(horizontal: 11, vertical: 8),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.all(Radius.circular(7)),
        ),
      ),
      onSubmitted: (_) => onSearch(),
    ),
  );

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(20, 0, 20, 14),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _studioToolbar(),
        const SizedBox(height: 12),
        Expanded(
          child: LayoutBuilder(
            builder: (context, constraints) {
              final studioWidth = (constraints.maxWidth * 0.29).clamp(
                310.0,
                370.0,
              );
              return Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (!focusCatalog) ...[
                    SizedBox(width: studioWidth, child: _fittingRoom()),
                    const SizedBox(width: 12),
                  ],
                  Expanded(child: _catalog()),
                ],
              );
            },
          ),
        ),
      ],
    ),
  );

  Widget _studioToolbar() => Wrap(
    alignment: WrapAlignment.spaceBetween,
    crossAxisAlignment: WrapCrossAlignment.center,
    runSpacing: 8,
    spacing: 8,
    children: [
      const Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '时装工作室',
            style: TextStyle(
              color: gmInk,
              fontSize: 17,
              fontWeight: FontWeight.w600,
            ),
          ),
          SizedBox(height: 3),
          Text(
            '图鉴来自当前 DFO 客户端 PVF',
            style: TextStyle(color: gmMuted, fontSize: 11),
          ),
        ],
      ),
      Wrap(
        spacing: 6,
        runSpacing: 6,
        children: [
          buttonBuilder(
            focusCatalog ? '显示试衣间' : '专注图鉴',
            () async => onToggleFocus(),
          ),
          buttonBuilder('载入草稿', onLoadDraft),
          buttonBuilder('保存草稿', onSaveDraft),
          buttonBuilder('重置', onReset),
        ],
      ),
    ],
  );

  Widget _fittingRoom() => _card(
    title: '试衣间  ${tryOn.length} / ${parts.length}',
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Expanded(
          child: Container(
            decoration: BoxDecoration(
              color:
                  backgrounds[background
                      .clamp(0, backgrounds.length - 1)
                      .toInt()],
              border: Border.all(color: gmBorder),
              borderRadius: BorderRadius.circular(8),
            ),
            alignment: Alignment.center,
            child: appearance == null
                ? _previewPlaceholder()
                : Transform.scale(
                    scale: zoom,
                    child: previewBuilder(appearance!),
                  ),
          ),
        ),
        const SizedBox(height: 8),
        SizedBox(
          height: 88,
          child: tryOn.isEmpty
              ? const Center(
                  child: Text(
                    '从图鉴选择时装开始搭配',
                    style: TextStyle(color: gmMuted, fontSize: 12),
                  ),
                )
              : ListView.builder(
                  itemCount: tryOn.length,
                  itemBuilder: (context, index) {
                    final item = tryOn[index];
                    return ListTile(
                      dense: true,
                      visualDensity: VisualDensity.compact,
                      contentPadding: const EdgeInsets.symmetric(horizontal: 4),
                      leading: itemArtBuilder(item, size: 20),
                      title: Text(
                        '${item['name'] ?? ''}  #${item['id'] ?? ''}',
                        style: const TextStyle(color: gmInk, fontSize: 11),
                        overflow: TextOverflow.ellipsis,
                      ),
                      trailing: IconButton(
                        tooltip: '移除试穿',
                        icon: const Icon(Icons.close, color: gmMuted, size: 16),
                        onPressed: () => onToggleTryOn(item),
                      ),
                    );
                  },
                ),
        ),
        Wrap(
          spacing: 4,
          runSpacing: 4,
          children: [
            buttonBuilder(playing ? '暂停' : '播放', () async => onTogglePlaying()),
            buttonBuilder(
              '缩小',
              () async =>
                  onZoomChanged((zoom - 0.25).clamp(0.5, 4.0).toDouble()),
            ),
            buttonBuilder('适应', () async => onZoomChanged(1)),
            buttonBuilder(
              '放大',
              () async =>
                  onZoomChanged((zoom + 0.25).clamp(0.5, 4.0).toDouble()),
            ),
            buttonBuilder('背景', () async => onBackgroundChanged()),
          ],
        ),
        const SizedBox(height: 8),
        SizedBox(
          height: 34,
          child: TextField(
            controller: shareCode,
            style: const TextStyle(color: gmInk, fontSize: 12),
            decoration: const InputDecoration(
              hintText: '搭配分享码',
              filled: true,
              fillColor: gmSurface,
              isDense: true,
              contentPadding: EdgeInsets.symmetric(horizontal: 10, vertical: 7),
              border: OutlineInputBorder(
                borderRadius: BorderRadius.all(Radius.circular(7)),
              ),
            ),
          ),
        ),
        const SizedBox(height: 6),
        Wrap(
          spacing: 4,
          runSpacing: 4,
          children: [
            buttonBuilder('生成', onMakeShare),
            buttonBuilder('载入搭配', onApplyShare),
            buttonBuilder('邮件发送搭配（${tryOn.length} 件）', onSendMail),
          ],
        ),
      ],
    ),
  );

  Widget _previewPlaceholder() => Column(
    mainAxisSize: MainAxisSize.min,
    children: [
      Icon(
        Icons.person_outline_rounded,
        size: 46,
        color: gmMuted.withValues(alpha: 0.75),
      ),
      const SizedBox(height: 8),
      Text(
        hasCharacter ? '角色预览加载中' : '选择角色后显示试穿效果',
        style: const TextStyle(color: gmMuted, fontSize: 12),
      ),
    ],
  );

  Widget _catalog() => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      _card(
        title: '时装图鉴',
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final entry in parts) _partButton(entry.$1, entry.$2),
                OutlinedButton(
                  onPressed: onModeChanged,
                  child: Text(
                    mode == 'single' ? '套装' : '单件',
                    style: const TextStyle(fontSize: 12),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(child: _searchField()),
                const SizedBox(width: 8),
                buttonBuilder('搜索', () async => onSearch()),
                buttonBuilder('重置', () async => onResetSearch()),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              '${mode == 'sets' ? '套装' : _partLabel(part)}  ·  共 $total 件',
              style: const TextStyle(color: gmMuted, fontSize: 11),
            ),
          ],
        ),
      ),
      const SizedBox(height: 2),
      Expanded(child: mode == 'sets' ? _setGrid() : _itemGrid()),
      const SizedBox(height: 8),
      Row(
        mainAxisAlignment: MainAxisAlignment.end,
        children: [
          buttonBuilder('上一页', () async {
            if (page > 1) onPageChanged(page - 1);
          }),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Text(
              '第 $page 页',
              style: const TextStyle(color: gmMuted, fontSize: 12),
            ),
          ),
          buttonBuilder('下一页', () async {
            onPageChanged(page + 1);
          }),
        ],
      ),
    ],
  );

  Widget _partButton(String value, String label) => SizedBox(
    height: 30,
    child: OutlinedButton(
      onPressed: mode == 'single' ? () => onPartChanged(value) : null,
      style: OutlinedButton.styleFrom(
        foregroundColor: part == value && mode == 'single' ? gmInk : gmMuted,
        side: BorderSide(
          color: part == value && mode == 'single' ? gmGold : gmBorder,
        ),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(7)),
        padding: const EdgeInsets.symmetric(horizontal: 10),
      ),
      child: Text(label, style: const TextStyle(fontSize: 11)),
    ),
  );

  Widget _itemGrid() {
    if (rows.isEmpty) return _empty('当前部位没有符合条件的时装。');
    return GridView.builder(
      padding: const EdgeInsets.only(bottom: 2),
      gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
        maxCrossAxisExtent: 150,
        mainAxisExtent: 128,
        crossAxisSpacing: 8,
        mainAxisSpacing: 8,
      ),
      itemCount: rows.length,
      itemBuilder: (context, index) {
        final row = rows[index];
        final id = (row['id'] as num?)?.toInt() ?? 0;
        final selected = tryOn.any(
          (item) => (item['id'] as num?)?.toInt() == id,
        );
        return Container(
          decoration: BoxDecoration(
            color: selected ? const Color(0xff1a2029) : gmPanelColor,
            border: Border.all(color: selected ? gmGold : gmBorder),
            borderRadius: BorderRadius.circular(9),
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(9),
            onTap: () => onToggleTryOn({
              'id': id,
              'name': row['name'] ?? '',
              'part': row['part'] ?? part,
              'type': row['type'] ?? '',
            }),
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  itemArtBuilder(row, size: 38),
                  const SizedBox(height: 6),
                  Text(
                    '${row['name'] ?? ''}',
                    maxLines: 2,
                    textAlign: TextAlign.center,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: gmInk, fontSize: 11),
                  ),
                  Text(
                    '#$id',
                    style: const TextStyle(color: gmMuted, fontSize: 10),
                  ),
                  Text(
                    selected ? '取消试穿' : '试穿',
                    style: TextStyle(
                      color: selected ? gmDanger : gmGreen,
                      fontSize: 10,
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }

  Widget _setGrid() {
    if (sets.isEmpty) return _empty('没有符合条件的套装。');
    return GridView.builder(
      padding: const EdgeInsets.only(bottom: 2),
      gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
        maxCrossAxisExtent: 230,
        mainAxisExtent: 138,
        crossAxisSpacing: 8,
        mainAxisSpacing: 8,
      ),
      itemCount: sets.length,
      itemBuilder: (context, index) {
        final set = sets[index];
        final items = (set['items'] as List? ?? const [])
            .whereType<Map>()
            .map((item) => Map<String, dynamic>.from(item))
            .toList();
        return Container(
          decoration: BoxDecoration(
            color: gmPanelColor,
            border: Border.all(color: gmBorder),
            borderRadius: BorderRadius.circular(9),
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(9),
            onTap: () => onApplySet(items),
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                itemArtBuilder({'id': set['icon'] ?? 0}, size: 36),
                const SizedBox(height: 5),
                Text(
                  '${set['name'] ?? ''}',
                  maxLines: 2,
                  textAlign: TextAlign.center,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: gmInk, fontSize: 11),
                ),
                Text(
                  '${set['source'] ?? ''} · ${items.length} 件',
                  style: const TextStyle(color: gmMuted, fontSize: 10),
                ),
                const Text(
                  '整套试穿',
                  style: TextStyle(color: gmGreen, fontSize: 10),
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _empty(String message) => Container(
    alignment: Alignment.center,
    decoration: BoxDecoration(
      color: gmSurface,
      border: Border.all(color: gmBorder),
      borderRadius: BorderRadius.circular(8),
    ),
    child: Text(message, style: const TextStyle(color: gmMuted, fontSize: 12)),
  );
}
