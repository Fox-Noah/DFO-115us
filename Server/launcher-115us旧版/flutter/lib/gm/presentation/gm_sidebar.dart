import 'dart:ui' as ui;

import 'package:material_ui/material_ui.dart';

class GMNavigationItem {
  const GMNavigationItem(this.label, this.icon);

  final String label;
  final IconData icon;
}

const gmNavigationItems = <GMNavigationItem>[
  GMNavigationItem('角色属性', Icons.person_outline_rounded),
  GMNavigationItem('背包装备', Icons.inventory_2_outlined),
  GMNavigationItem('装备发放', Icons.shield_outlined),
  GMNavigationItem('物品发放', Icons.widgets_outlined),
  GMNavigationItem('时装搭配', Icons.checkroom_outlined),
  GMNavigationItem('VP技能', Icons.auto_awesome_outlined),
  GMNavigationItem('宠物发放', Icons.pets_outlined),
  GMNavigationItem('晶体仓库', Icons.diamond_outlined),
  GMNavigationItem('任务管理', Icons.task_alt_outlined),
  GMNavigationItem('副本难度', Icons.layers_outlined),
  GMNavigationItem('数据库', Icons.storage_outlined),
];

class GMSidebar extends StatelessWidget {
  const GMSidebar({
    super.key,
    required this.selectedIndex,
    required this.serviceReady,
    required this.gmReady,
    required this.busy,
    required this.onSelect,
    required this.onToggleService,
    required this.onConnectOrRefresh,
  });

  final int selectedIndex;
  final bool serviceReady;
  final bool gmReady;
  final bool busy;
  final ValueChanged<int> onSelect;
  final VoidCallback onToggleService;
  final VoidCallback onConnectOrRefresh;

  @override
  Widget build(BuildContext context) => ClipRect(
    child: BackdropFilter(
      filter: ui.ImageFilter.blur(sigmaX: 14, sigmaY: 14),
      child: Container(
        width: 216,
        decoration: const BoxDecoration(
          color: Color(0xc9161b24),
          border: Border(right: BorderSide(color: Color(0x24ffffff))),
        ),
        padding: const EdgeInsets.fromLTRB(12, 14, 12, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const Padding(
              padding: EdgeInsets.fromLTRB(12, 4, 8, 16),
              child: Row(
                children: [
                  Icon(Icons.tune_rounded, size: 19, color: Color(0xff9fb6e8)),
                  SizedBox(width: 9),
                  Text(
                    'GM 工作台',
                    style: TextStyle(
                      color: Color(0xffe8ebf0),
                      fontSize: 14,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ],
              ),
            ),
            const Divider(height: 1, color: Color(0x20ffffff)),
            const SizedBox(height: 12),
            Expanded(
              child: ListView.builder(
                padding: EdgeInsets.zero,
                itemCount: gmNavigationItems.length,
                itemBuilder: (context, index) => _NavigationButton(
                  item: gmNavigationItems[index],
                  selected: selectedIndex == index,
                  onPressed: () => onSelect(index),
                ),
              ),
            ),
            const Divider(height: 20, color: Color(0x20ffffff)),
            _ServiceButton(
              label: serviceReady ? '停止服务' : '启动服务',
              icon: serviceReady
                  ? Icons.stop_rounded
                  : Icons.play_arrow_rounded,
              primary: !serviceReady,
              enabled: !busy,
              onPressed: onToggleService,
            ),
            const SizedBox(height: 8),
            _ServiceButton(
              label: gmReady ? '刷新数据' : '连接 GM',
              icon: gmReady ? Icons.refresh_rounded : Icons.link_rounded,
              primary: false,
              enabled: !busy,
              onPressed: onConnectOrRefresh,
            ),
          ],
        ),
      ),
    ),
  );
}

class _NavigationButton extends StatelessWidget {
  const _NavigationButton({
    required this.item,
    required this.selected,
    required this.onPressed,
  });

  final GMNavigationItem item;
  final bool selected;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 4),
    child: Material(
      color: selected ? const Color(0x243e5c8c) : Colors.transparent,
      borderRadius: BorderRadius.circular(9),
      child: InkWell(
        key: Key('gm-nav-${gmNavigationItems.indexOf(item)}'),
        borderRadius: BorderRadius.circular(9),
        onTap: onPressed,
        child: SizedBox(
          height: 42,
          child: Row(
            children: [
              Container(
                width: 3,
                height: 22,
                decoration: BoxDecoration(
                  color: selected
                      ? const Color(0xff8eabeb)
                      : Colors.transparent,
                  borderRadius: BorderRadius.circular(3),
                ),
              ),
              const SizedBox(width: 10),
              Icon(
                item.icon,
                size: 18,
                color: selected
                    ? const Color(0xffc2d0ef)
                    : const Color(0xff8e98a7),
              ),
              const SizedBox(width: 11),
              Expanded(
                child: Text(
                  item.label,
                  style: TextStyle(
                    color: selected
                        ? const Color(0xffedf1f7)
                        : const Color(0xffb4bdca),
                    fontSize: 13,
                    fontWeight: selected ? FontWeight.w600 : FontWeight.w400,
                  ),
                ),
              ),
              const SizedBox(width: 8),
            ],
          ),
        ),
      ),
    ),
  );
}

class _ServiceButton extends StatelessWidget {
  const _ServiceButton({
    required this.label,
    required this.icon,
    required this.primary,
    required this.enabled,
    required this.onPressed,
  });

  final String label;
  final IconData icon;
  final bool primary;
  final bool enabled;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 38,
    child: FilledButton.tonalIcon(
      onPressed: enabled ? onPressed : null,
      icon: Icon(icon, size: 16),
      label: Text(label, style: const TextStyle(fontSize: 12)),
      style: FilledButton.styleFrom(
        backgroundColor: primary
            ? const Color(0xff344867)
            : const Color(0x18ffffff),
        foregroundColor: const Color(0xffe0e7f4),
        disabledBackgroundColor: const Color(0x10ffffff),
        disabledForegroundColor: const Color(0xff737c89),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
        padding: const EdgeInsets.symmetric(horizontal: 10),
        alignment: Alignment.centerLeft,
      ),
    ),
  );
}
