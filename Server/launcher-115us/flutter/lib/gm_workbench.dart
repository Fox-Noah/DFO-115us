import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';

import 'launcher_controller.dart';

const gmInk = Color(0xffe8eaee);
const gmMuted = Color(0xff8b93a1);
const gmGold = Color(0xff3574f0);
const gmViolet = Color(0xff6fc3ff);
const gmGreen = Color(0xff5fbf77);
const gmDanger = Color(0xffef6a6a);
const gmBg = Color(0xff0b0d10);
const gmPanelColor = Color(0xff14171c);
const gmSurface = Color(0xff101318);
const gmBorder = Color(0xff23262d);

// 工作台通用控件高度；顶栏控件也固定 30px。
const gmControlHeight = 30.0;
// 仅搜索输入框使用更高高度，其他控件保持不变。
const gmSearchHeight = 40.0;

// 与 GmTool90Lite 的原生 select / .fdrop-menu 保持一致
const gmSelectBg = Color(0xff12151a);
const gmSelectBorder = Color(0xff2a2f38);
const gmMenuBg = Color(0xff12161c);
const gmMenuBorder = Color(0xff2c3440);
const gmMenuText = Color(0xffc6ccd4);
const gmMenuHover = Color(0xff1a2029);
const gmMenuSelected = Color(0xff1b2433);
const gmCaret = Color(0xff7f8894);

class RefDropdownItem<T> {
  const RefDropdownItem({required this.value, required this.label});
  final T value;
  final String label;
}

/// 按 GmTool90Lite 的 .fdrop-menu / .fopt 样式实现的可控下拉。
class RefDropdown<T> extends StatefulWidget {
  const RefDropdown({
    super.key,
    required this.value,
    required this.items,
    required this.onChanged,
    this.hint,
    this.width = double.infinity,
    this.height = gmControlHeight,
    this.fontSize = 12,
  });

  final T? value;
  final List<RefDropdownItem<T>> items;
  final ValueChanged<T?>? onChanged;
  final String? hint;
  final double width;
  final double height;
  final double fontSize;

  @override
  State<RefDropdown<T>> createState() => _RefDropdownState<T>();
}

class _RefDropdownState<T> extends State<RefDropdown<T>> {
  OverlayEntry? _entry;
  Object? _hover;

  @override
  void dispose() {
    _close();
    super.dispose();
  }

  void _close() {
    _entry?.remove();
    _entry = null;
    _hover = null;
  }

  void _open() {
    if (widget.items.isEmpty || widget.onChanged == null) return;
    if (_entry != null) {
      _close();
      return;
    }
    final box = context.findRenderObject() as RenderBox?;
    if (box == null || !box.hasSize) return;
    final origin = box.localToGlobal(Offset.zero);
    final menuWidth = box.size.width < 172
        ? 172.0
        : (box.size.width > 280 ? 280.0 : box.size.width);

    _entry = OverlayEntry(
      builder: (context) => Stack(
        children: [
          Positioned.fill(
            child: GestureDetector(
              behavior: HitTestBehavior.translucent,
              onTap: _close,
            ),
          ),
          Positioned(
            left: origin.dx,
            top: origin.dy + box.size.height + 4,
            width: menuWidth,
            child: Material(
              color: Colors.transparent,
              child: Container(
                padding: const EdgeInsets.all(4),
                constraints: const BoxConstraints(maxHeight: 340),
                decoration: BoxDecoration(
                  color: gmMenuBg,
                  border: Border.all(color: gmMenuBorder),
                  borderRadius: BorderRadius.circular(8),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x9e000000),
                      blurRadius: 32,
                      offset: Offset(0, 14),
                    ),
                  ],
                ),
                child: ListView.builder(
                  shrinkWrap: true,
                  padding: EdgeInsets.zero,
                  itemCount: widget.items.length,
                  itemBuilder: (context, index) {
                    final item = widget.items[index];
                    final selected = item.value == widget.value;
                    final hovered = _hover == item.value;
                    return MouseRegion(
                      onEnter: (_) {
                        _hover = item.value;
                        _entry?.markNeedsBuild();
                      },
                      onExit: (_) {
                        if (_hover == item.value) {
                          _hover = null;
                          _entry?.markNeedsBuild();
                        }
                      },
                      child: GestureDetector(
                        onTap: () {
                          _close();
                          widget.onChanged?.call(item.value);
                        },
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
                          decoration: BoxDecoration(
                            color: selected
                                ? gmMenuSelected
                                : (hovered ? gmMenuHover : Colors.transparent),
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Text(
                            item.label,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: selected ? Colors.white : gmMenuText,
                              fontSize: widget.fontSize + 0.5,
                            ),
                          ),
                        ),
                      ),
                    );
                  },
                ),
              ),
            ),
          ),
        ],
      ),
    );
    Overlay.of(context).insert(_entry!);
  }

  @override
  Widget build(BuildContext context) {
    final selectedItems = widget.items.where((e) => e.value == widget.value).toList();
    final label = selectedItems.isEmpty ? widget.hint : selectedItems.first.label;
    return GestureDetector(
      onTap: _open,
      child: Container(
        width: widget.width,
        height: widget.height,
        padding: const EdgeInsets.symmetric(horizontal: 10),
        alignment: Alignment.centerLeft,
        decoration: BoxDecoration(
          color: gmSelectBg,
          border: Border.all(color: gmSelectBorder),
          borderRadius: BorderRadius.circular(6),
        ),
        child: Row(
          children: [
            Expanded(
              child: Text(
                label ?? '',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: selectedItems.isEmpty ? gmCaret : gmMenuText,
                  fontSize: widget.fontSize,
                ),
              ),
            ),
            const Icon(Icons.keyboard_arrow_down, size: 14, color: gmCaret),
          ],
        ),
      ),
    );
  }
}

class GMWorkbench extends StatefulWidget {
  const GMWorkbench({super.key, required this.controller, this.onTargetsChanged});
  final LauncherController controller;
  final VoidCallback? onTargetsChanged;

  @override
  GMWorkbenchState createState() => GMWorkbenchState();
}

class GMWorkbenchState extends State<GMWorkbench> {
  // 与网页版 GM 的 data-gm-tab 顺序一致；左侧导航布局保持不变。
  static const _pages = [
    '角色属性', '背包装备', '装备发放', '物品发放', '时装搭配',
    'VP技能', '宠物发放', '晶体仓库', '任务管理', '副本难度', '数据库',
  ];

  // 与参考工作台的筛选下拉保持同序，params 直接用中文部位名。
  static const _slotFilters = [
    '全部部位', '武器', '上衣', '头肩', '下装', '鞋', '腰带', '项链',
    '手镯', '戒指', '辅助装备', '魔法石', '耳环', '称号', '其它装备',
  ];
  static const _rarityFilters = [
    '全部品级', '普通', '高级', '稀有', '神器', '史诗', '勇者', '传说', '神话', '太初',
  ];
  static const _questStatusFilters = ['全部', '进行中', '可提交', '已完成', '尚未接受'];

  int page = 0;
  bool busy = false, gridView = false;
  bool gmOnline = false;
  int levelMax = 115;
  bool catalogGridView = false;
  String catalogSlot = '全部部位';
  String catalogRarity = '全部品级';
  final catalogMinLevel = TextEditingController();
  final catalogMaxLevel = TextEditingController();
  String questStatus = '全部';
  final Set<int> selectedMailIds = <int>{};
  bool _lastServiceReady = false;
  String status = '正在连接 GM 后台…', target = '请选择角色', balances = '';
  String revision = '', catalogPageInfo = '';
  int? accountId, roleId;
  int catalogOffset = 0;

  List<Map<String, dynamic>> accounts = const [];
  List<Map<String, dynamic>> characters = const [];
  List<Map<String, dynamic>> inventory = const [];
  List<Map<String, dynamic>> catalog = const [];
  List<Map<String, dynamic>> quests = const [];
  List<Map<String, dynamic>> mail = const [];
  List<Map<String, dynamic>> materials = const [];
  Map<String, dynamic>? selectedItem;
  Map<String, dynamic>? selectedCatalog;
  // 与参考 ClientArt 同源：GM 后端从客户端 ImagePacks2 解出的真实物品贴图。
  final Map<int, Uint8List> itemArt = {};
  final Map<int, int> itemRarity = {};
  Map<String, dynamic>? selectedMaterial;
  final Set<int> selectedQuestIds = <int>{};
  Map<String, dynamic> vpView = const {};
  List<Map<String, dynamic>> vpIntensions = const [];
  List<Map<String, dynamic>> vpOptions = const [];

  // 时装工作室 / 试衣间 / 时装图鉴（与网页版 GM 同名同序）
  static const avatarParts = [
    ('hair', '头部'), ('hat', '帽子'), ('face', '脸部'), ('breast', '胸部'),
    ('coat', '上衣'), ('waist', '腰带'), ('pants', '下装'), ('shoes', '鞋子'),
    ('skin', '皮肤'), ('weapon', '武器装扮'), ('aurora', '光环'),
  ];
  static const avatarBackgrounds = [gmPanelColor, Color(0xff08090b), Color(0xffd8dbe2), Color(0xffb6a895), Color(0xff17243a)];
  String avatarPart = 'hair';
  String avatarMode = 'single';
  String previewJob = '';
  int avatarPage = 1, avatarTotal = 0;
  List<Map<String, dynamic>> avatarRows = const [];
  List<Map<String, dynamic>> avatarSets = const [];
  List<Map<String, dynamic>> tryOn = const [];
  Map<String, dynamic>? appearance;
  final Map<String, Uint8List> appearancePng = {};
  Timer? appearanceTimer;
  int appearanceElapsed = 0;
  bool appearancePlaying = true, avatarFocus = false;
  double avatarZoom = 1;
  int avatarBackground = 0;
  String avatarShareCode = '';
  final avatarQuery = TextEditingController();
  final shareCodeInput = TextEditingController();

  final reason = TextEditingController(text: 'GM调整');
  final search = TextEditingController();
  final catalogSearch = TextEditingController();
  final questSearch = TextEditingController();
  final mailText = TextEditingController(text: 'GM发放');
  final level = TextEditingController(text: '115');
  final gold = TextEditingController(text: '0');
  final cera = TextEditingController(text: '0');
  final coin = TextEditingController(text: '0');
  final sp = TextEditingController(text: '0');
  final spAlt = TextEditingController(text: '0');
  final vpPoints = TextEditingController(text: '5');
  final vpPointsAlt = TextEditingController(text: '0');
  final editCount = TextEditingController(text: '1');
  final editUpgrade = TextEditingController(text: '0');
  final editAmplify = TextEditingController(text: '0');
  final editAmpValue = TextEditingController(text: '0');
  final editForge = TextEditingController(text: '0');
  final grantCount = TextEditingController(text: '1');
  final catalogId = TextEditingController();
  final grantUpgrade = TextEditingController(text: '0');
  final grantAmplify = TextEditingController(text: '0');
  final grantAmpValue = TextEditingController(text: '0');
  final grantForge = TextEditingController(text: '0');
  final materialCount = TextEditingController(text: '0');
  final mailGold = TextEditingController(text: '0');
  String containerFilter = '全部容器';
  String grantDestination = '角色背包';
  String output = '';

  LauncherController get model => widget.controller;

  List<Map<String, dynamic>> get gmAccounts => accounts;
  List<Map<String, dynamic>> get gmCharacters => characters;
  String? get gmAccountValue => accountId?.toString();
  String? get gmRoleValue => roleId?.toString();

  Future<void> loadAccountFromTopBar(String? value) async {
    final id = int.tryParse(value ?? '');
    if (id != null) await _loadCharacters(id);
  }

  Future<void> loadRoleFromTopBar(String? value) async {
    final row = characters.cast<Map<String, dynamic>?>().firstWhere(
      (e) => e?['id']?.toString() == value,
      orElse: () => null,
    );
    if (row != null) await _selectCharacter(row);
  }

  void _targetsChanged() {
    if (!mounted) return;
    widget.onTargetsChanged?.call();
  }

  @override
  void initState() {
    super.initState();
    vpIntensions = _emptyVPRows(3);
    vpOptions = _emptyVPRows(5);
    // 服务端就绪后自动接 GM：不需要玩家再点一次「连接」。
    _lastServiceReady = model.serviceReady;
    model.addListener(_onModelChanged);
    unawaited(_start());
  }

  /// 只在「服务端由未就绪变为就绪」的那一次自动连接，
  /// 避免失败后每 400ms 重试、反复拉起 GM 后台。
  void _onModelChanged() {
    if (!mounted) return;
    final rising = model.serviceReady && !_lastServiceReady;
    _lastServiceReady = model.serviceReady;
    if (rising && !model.gmReady && !model.gmStarting && !busy) {
      unawaited(_connectGM());
    }
  }

  @override
  void dispose() {
    model.removeListener(_onModelChanged);
    appearanceTimer?.cancel();
    for (final controller in <TextEditingController>[
      reason, search, catalogSearch, questSearch, mailText, level, gold, cera,
      coin, sp, spAlt, vpPoints, vpPointsAlt, editCount, editUpgrade, editAmplify, editAmpValue,
      editForge, grantCount, catalogId, grantUpgrade, grantAmplify,
      grantAmpValue, grantForge, catalogMinLevel, catalogMaxLevel,
      materialCount, mailGold, avatarQuery, shareCodeInput,
    ]) {
      controller.dispose();
    }
    super.dispose();
  }

  Future<void> _start() async {
    if (!model.gmAvailable) {
      if (mounted) setState(() => status = 'GM 只在主机（开服方）可用；客机请让主机操作。');
      return;
    }
    // GM 依赖运行中的游戏服务端（在线桥）。服务没起来就别拉后台，
    // 否则会先跑一个维护模式的 GM，还会和开服抢存档租约。
    if (!model.serviceReady) {
      if (mounted) {
        setState(() => status = '游戏服务未启动：点左下角「启动服务」，服务就绪后 GM 会自动连接。');
      }
      return;
    }
    await _connectGM();
  }

  /// 连接 GM 后台：首次要读 PVF 物品目录（约一分钟），之后同会话内秒进。
  Future<void> _connectGM() async {
    if (model.gmReady) {
      await _loadAccounts();
      return;
    }
    if (mounted) setState(() => status = '正在准备 GM 数据，首次读取物品目录约一分钟…');
    try {
      await model.ensureGMService();
    } catch (error) {
      if (mounted) {
        setState(() => status = error.toString().replaceFirst('Bad state: ', ''));
      }
      return;
    }
    if (!mounted) return;
    if (!model.gmReady) {
      setState(() => status = model.gmError.isEmpty ? 'GM 数据未就绪，请稍后重试。' : model.gmError);
      return;
    }
    await _loadAccounts();
  }

  Future<Map<String, dynamic>> _api(
    String path, {
    String method = 'GET',
    Map<String, dynamic>? query,
    Map<String, dynamic>? body,
  }) =>
      model.gmApi(path, method: method, query: query, body: body);

  Future<void> _run(Future<void> Function() action) async {
    if (busy) return;
    setState(() => busy = true);
    try {
      await action();
    } catch (error) {
      setState(() => status = error.toString().replaceFirst('Bad state: ', ''));
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  void _notify(String message) {
    if (mounted) setState(() => status = message);
  }

  Future<void> _loadAccounts() => _run(() async {
    // status 决定「在线 GM」还是「维护 GM」，也用来提示配套服务端是否支持在线写。
    final status0 = await _api('/api/gm/status');
    final online = status0['online'] == true;
    final writeReady = status0['write_ready'] == true;
    final maxLevel = (status0['level_max'] as num?)?.toInt() ?? 115;
    final data = await _api('/api/overview');
    final rows = (data['accounts'] as List? ?? [])
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
    setState(() {
      accounts = rows;
      characters = const [];
      inventory = const [];
      accountId = roleId = null;
      target = '请选择角色';
      balances = '';
      gmOnline = online;
      levelMax = maxLevel.clamp(2, 255);
      final currentLevel = int.tryParse(level.text) ?? 115;
      if (currentLevel > levelMax) level.text = '$levelMax';
      status = rows.isEmpty
          ? '暂无账号，请先进入游戏创建角色。'
          : !writeReady
          ? 'GM 已连接，但当前服务端没有在线写入通道：请用配套启动器重启服务。'
          : '${online ? '在线 GM 已就绪 · 可发物品、金币/点券与等级' : '维护 GM · 修改前自动备份'} · 已读取 ${rows.length} 个账号。';
    });
    _targetsChanged();
  });

  Future<void> _loadCharacters(int id) => _run(() async {
    final data = await _api('/api/characters', query: {'account': id});
    final rows = (data['characters'] as List? ?? [])
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
    setState(() {
      accountId = id;
      roleId = null;
      characters = rows;
      final cera = data['cera'] ?? 0;
      balances = '账号点券：$cera';
      target = rows.isEmpty ? '该账号暂无角色' : '已选择账号 #$id';
    });
    // 选账号直接落到该账号第一个角色；core 版方法避免和 _run 的 busy 重入打架。
    if (rows.isNotEmpty) await _selectCharacterCore(rows.first);
    _targetsChanged();
  });

  Future<void> _selectCharacter(Map<String, dynamic> row) =>
      _run(() => _selectCharacterCore(row));

  Future<void> _selectCharacterCore(Map<String, dynamic> row) async {
    roleId = (row['id'] as num?)?.toInt();
    setState(() {
      target = '${row['name'] ?? '角色'} · Lv.${row['level'] ?? 0}';
      inventory = const [];
      selectedItem = null;
    });
    _targetsChanged();
    final data = await _api('/api/character', query: {'id': roleId});
    final character = (data['character'] as Map?) ?? const {};
    setState(() {
      balances = '金币：${character['gold'] ?? 0}\n点券：${data['cera'] ?? 0}';
    });
    await _snapshotCore();
  }

  Future<void> _snapshotCore() async {
    if (roleId == null || accountId == null) return;
    final data = await _api('/api/gm/snapshot', query: {
      'account': accountId,
      'character': roleId,
    });
    final rows = (data['items'] as List? ?? [])
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
    setState(() {
      inventory = rows;
      revision = data['revision']?.toString() ?? '';
      gold.text = '${data['gold'] ?? 0}';
      cera.text = '${data['cera'] ?? 0}';
      coin.text = '${data['coin'] ?? 0}';
      final points = data['skill_points'];
      if (points is List && points.length >= 2) {
        sp.text = '${points[0] ?? 0}';
        spAlt.text = '${points[1] ?? 0}';
      }
      status = '已读取 ${rows.length} 个物品。';
    });
  }

  Future<void> _snapshot() => _run(_snapshotCore);

  Future<bool> _confirm(String description) async {
    final result = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: gmPanelColor,
        title: const Text('确认修改', style: TextStyle(color: gmInk)),
        content: Text(description, style: const TextStyle(color: gmInk)),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消', style: TextStyle(color: gmMuted)),
          ),
          TextButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('确认执行', style: TextStyle(color: gmInk)),
          ),
        ],
      ),
    );
    return result == true;
  }

  Map<String, dynamic> _baseBody() => {
    'account': accountId,
    'character': roleId,
    'reason': reason.text.trim(),
    'grant_id': 'gm-flutter-${DateTime.now().microsecondsSinceEpoch}',
    if (revision.isNotEmpty) 'revision': revision,
  };

  Future<void> _command(String action, Map<String, dynamic> values, String description) async {
    if (accountId == null || roleId == null) throw StateError('请先选择账号和角色。');
    if (!await _confirm(description)) return;
    final body = _baseBody()..addAll(values)..['action'] = action;
    await _api('/api/gm/command', method: 'POST', body: body);
    _notify('操作已保存。');
    await _snapshot();
  }

  Future<void> _setLevel() async {
    if (accountId == null || roleId == null) throw StateError('请先选择账号和角色。');
    final value = int.tryParse(level.text) ?? 0;
    if (value < 2 || value > levelMax) throw StateError('目标等级需要在 2–$levelMax 之间。');
    if (!await _confirm('将角色等级设为 $value（不赠送技能点）？')) return;
    await _api('/api/gm/level', method: 'POST', body: {
      ..._baseBody(), 'level': value,
    });
    _notify('等级已设为 $value。');
    await _snapshot();
  }

  Future<void> _currency(String action, String field, String label) async {
    final value = int.tryParse(field) ?? 0;
    await _command(action, {'value': value}, '将$label设为 $value？');
  }

  Future<void> _setSp() async {
    await _command('sp_set', {
      'value': int.tryParse(sp.text) ?? 0,
      'secondary': int.tryParse(spAlt.text) ?? 0,
    }, '设置两套天赋页的 SP？');
  }

  Future<void> _editSelected() async {
    final row = selectedItem;
    if (row == null) throw StateError('请先选择物品。');
    final values = <String, dynamic>{
      'container': row['container'],
      'slot': row['slot'],
      'template': row['template'],
      'amount': int.tryParse(editCount.text) ?? 1,
    };
    if (row['equipment'] != null) {
      values['equipment'] = {
        'upgrade': int.tryParse(editUpgrade.text) ?? 0,
        'amplify': int.tryParse(editAmplify.text) ?? 0,
        'amplify_value': int.tryParse(editAmpValue.text) ?? 0,
        'refine': int.tryParse(editForge.text) ?? 0,
      };
    }
    await _command('item_edit', values, '修改 ${row['name'] ?? '物品'}？');
  }

  Future<void> _deleteSelected() async {
    final row = selectedItem;
    if (row == null) throw StateError('请先选择物品。');
    await _command('item_delete', {
      'container': row['container'],
      'slot': row['slot'],
      'template': row['template'],
    }, '删除 ${row['name'] ?? '物品'}？已穿戴物品需先卸下。');
  }

  Future<void> _loadCatalog(String mode) => _run(() async {
    final query = <String, dynamic>{
      'limit': 100,
      'offset': catalogOffset,
      'q': catalogSearch.text.trim(),
    };
    if (mode == 'equipment') {
      query['kind'] = 'equipment';
      if (catalogSlot != '全部部位') query['slot'] = catalogSlot;
    }
    if (mode == 'stackable') query['kind'] = 'stackable';
    if (mode == 'pet') query['raw_type'] = '[creature]';
    if (mode == 'avatar') {
      query['kind'] = 'equipment';
      query['slot'] = '时装';
    }
    final rarityIndex = _rarityFilters.indexOf(catalogRarity);
    if (rarityIndex > 0) query['rarity'] = rarityIndex - 1;
    final minLevel = int.tryParse(catalogMinLevel.text) ?? 0;
    final maxLevel = int.tryParse(catalogMaxLevel.text) ?? 0;
    if (minLevel > 0) query['level_min'] = minLevel;
    if (maxLevel > 0) query['level_max'] = maxLevel;
    final data = await _api('/api/items', query: query);
    setState(() {
      catalog = (data['items'] as List? ?? [])
          .whereType<Map>()
          .map((e) => Map<String, dynamic>.from(e))
          .toList();
      selectedCatalog = null;
      catalogPageInfo = '第 ${catalogOffset ~/ 100 + 1} 页 · ${data['count'] ?? catalog.length} 条';
    });
    await _loadItemArt(catalog);
  });

  /// 参考工作台的 ItemBoard/GridIcons 走同一条客户端贴图链路。
  /// 图标只是展示信息，取图失败时保留占位图形，不影响发放。
  Future<void> _loadItemArt(List<Map<String, dynamic>> rows) async {
    final ids = <int>[];
    for (final row in rows) {
      final id = (row['id'] as num?)?.toInt() ?? 0;
      if (id > 1 && !itemArt.containsKey(id) && !ids.contains(id)) ids.add(id);
    }
    if (ids.isEmpty) return;
    try {
      final data = await _api('/api/icon', query: {'ids': ids.take(120).join(',')});
      final fetched = (data['icons'] as Map?) ?? const {};
      final next = <int, Uint8List>{};
      final rarity = <int, int>{};
      for (final id in ids) {
        final row = fetched[id.toString()];
        if (row is! Map) continue;
        final png = row['png'];
        if (png is String && png.isNotEmpty) {
          try {
            next[id] = base64Decode(png);
          } catch (_) {}
        }
        final value = row['rarity'];
        if (value is num) rarity[id] = value.toInt();
      }
      if (!mounted) return;
      setState(() {
        itemArt.addAll(next);
        itemRarity.addAll(rarity);
      });
    } catch (_) {
      // 图标不可用时继续用占位图标，目录/发放照常工作。
    }
  }

  Widget _itemArtWidget(Map<String, dynamic> row, {double size = 22}) {
    final id = (row['id'] as num?)?.toInt() ?? 0;
    final bytes = itemArt[id];
    if (bytes != null) {
      return Image.memory(bytes, width: size, height: size, fit: BoxFit.contain,
          errorBuilder: (_, _, _) => Icon(Icons.auto_awesome_outlined, color: gmViolet, size: size));
    }
    return Icon(Icons.auto_awesome_outlined, color: gmViolet, size: size);
  }

  /// ClientArt.Rarity 的客户端品级色，参考工作台按此给物品名上色。
  Color _itemNameColor(Map<String, dynamic> row) {
    const palette = [
      Color(0xffe5edf5), Color(0xff68d5ed), Color(0xffb982ff), Color(0xfff873ed),
      Color(0xffffc247), Color(0xffff7373), Color(0xffff8338), Color(0xfff4be68),
      Color(0xff68dcc5),
    ];
    final id = (row['id'] as num?)?.toInt() ?? 0;
    final rarity = itemRarity[id] ?? -1;
    return rarity >= 0 && rarity < palette.length ? palette[rarity] : gmInk;
  }

  /// 与参考工作台一致：以底部「物品编号」输入框为准发放，列表点选只用来回填编号。
  Future<void> _grantFromFields(String mode) async {
    final id = int.tryParse(catalogId.text) ?? 0;
    if (id < 2) throw StateError('请先搜索并选择物品，或输入有效物品编号。');
    final count = int.tryParse(grantCount.text) ?? 1;
    final values = <String, dynamic>{
      'template': id,
      'amount': count,
      'mail': grantDestination == '游戏邮箱',
      'message': 'GM发放',
    };
    if (mode == 'equipment') {
      values['equipment'] = {
        'upgrade': int.tryParse(grantUpgrade.text) ?? 0,
        'amplify': int.tryParse(grantAmplify.text) ?? 0,
        'amplify_value': int.tryParse(grantAmpValue.text) ?? 0,
        'refine': int.tryParse(grantForge.text) ?? 0,
      };
    }
    await _command('item_grant', values, '发放物品 #$id ×$count → $grantDestination');
  }

  Future<void> _loadVP() => _run(() async {
    if (roleId == null) throw StateError('请先选择角色。');
    final data = await _api('/api/gm/vp', query: {'account': accountId, 'character': roleId});
    final allocation = data['allocation'];
    final rawIntensions = allocation is Map ? allocation['intensions'] : null;
    final rawOptions = allocation is Map ? allocation['options'] : null;
    setState(() {
      vpView = data;
      vpIntensions = _normalizeVPRows(rawIntensions, 3);
      vpOptions = _normalizeVPRows(rawOptions, 5);
      vpPoints.text = '${data['points'] ?? data['remaining'] ?? 0}';
      vpPointsAlt.text = '${data['points_alt'] ?? 0}';
    });
    _notify(data['unlocked'] == true ? 'VP 已解锁，剩余 ${data['remaining'] ?? 0} 点。' : '角色尚未解锁 VP。');
  });

  List<Map<String, dynamic>> _emptyVPRows(int count) => List.generate(
    count,
    (_) => <String, dynamic>{'id': 0, 'choice': 3, 'status': 1, 'empty': 1},
  );

  List<Map<String, dynamic>> _normalizeVPRows(Object? raw, int count) {
    final rows = raw is List ? raw : const <Object?>[];
    return List.generate(count, (index) {
      final item = index < rows.length && rows[index] is Map
          ? Map<String, dynamic>.from(rows[index] as Map)
          : <String, dynamic>{};
      final id = (item['ID'] ?? item['id'] ?? 0) as Object?;
      final choice = (item['Choice'] ?? item['choice'] ?? 3) as Object?;
      return <String, dynamic>{
        'id': id is num ? id.toInt() : int.tryParse('$id') ?? 0,
        'choice': choice is num ? choice.toInt() : int.tryParse('$choice') ?? 3,
        'status': 1,
        'empty': 0,
      };
    });
  }

  Map<String, dynamic> _vpPayload(Map<String, dynamic> row) => <String, dynamic>{
    'ID': row['id'] ?? 0,
    'Choice': row['choice'] ?? 3,
    'Status': 1,
    'Empty': 0,
  };

  List<RefDropdownItem<String>> _vpMenuItems(String kind) {
    final candidates = vpView['candidates'];
    final rows = candidates is List ? candidates : const <Object?>[];
    final seen = <String>{};
    final items = <RefDropdownItem<String>>[
      const RefDropdownItem<String>(value: '0:3', label: '未配置'),
    ];
    seen.add('0:3');
    for (final candidate in rows) {
      if (candidate is! Map) continue;
      final id = candidate['id'];
      if (id is! num) continue;
      final name = '${candidate['name'] ?? candidate['path'] ?? '技能 ${id.toInt()}'}';
      final variants = candidate[kind];
      if (variants is! List) continue;
      for (final choice in variants) {
        if (choice is! num) continue;
        final key = '${id.toInt()}:${choice.toInt()}';
        if (!seen.add(key)) continue;
        items.add(RefDropdownItem<String>(
          value: key,
          label: '$name · ${kind == 'enhance' ? '强化' : '进化'} ${choice.toInt()}',
        ));
      }
    }
    return items;
  }

  Future<void> _saveVP() async {
    if (vpView['unlocked'] != true) throw StateError('角色尚未解锁 VP。');
    final preset = (vpView['allocation'] is Map ? vpView['allocation']['preset'] : 0) ?? 0;
    await _command('vp_set', {
      'vp': {
        'preset': preset is num ? preset.toInt() : 0,
        'intensions': vpIntensions.map(_vpPayload).toList(),
        'options': vpOptions.map(_vpPayload).toList(),
      },
    }, '保存当前 VP 进化与强化配置？');
    await _loadVP();
  }

  Future<void> _resetVP() async {
    if (vpView['unlocked'] != true) throw StateError('请先读取已三觉角色的VP配置。');
    final allocation = vpView['allocation'];
    final preset = (allocation is Map ? allocation['preset'] : 0) ?? 0;
    await _command('vp_set', {
      'vp': {
        'preset': preset is num ? preset.toInt() : 0,
        'intensions': _emptyVPRows(3).map(_vpPayload).toList(),
        'options': _emptyVPRows(5).map(_vpPayload).toList(),
      },
    }, '重置当前角色的VP技能进化和强化配置');
    await _loadVP();
  }

  Future<void> _setVPPoints() async {
    if (vpView['unlocked'] != true) throw StateError('请先读取已三觉角色的VP配置。');
    final value = int.tryParse(vpPoints.text) ?? 0;
    final secondary = int.tryParse(vpPointsAlt.text) ?? 0;
    if (value < 0 || value > 65535 || secondary < 0 || secondary > 65535) {
      throw StateError('VP点数需要在 0–65535 之间。');
    }
    await _command('vp_points_set', {
      'value': value,
      'secondary': secondary,
    }, '把当前天赋页 VP 点数设为 $value、备用页设为 $secondary？');
    await _loadVP();
  }

  Future<void> _loadQuests() => _run(() async {
    if (roleId == null) throw StateError('请先选择角色。');
    final query = <String, dynamic>{
      'account': accountId, 'character': roleId, 'q': questSearch.text.trim(),
    };
    if (questStatus == '进行中') query['status'] = 'accepted';
    if (questStatus == '可提交') query['status'] = 'ready';
    if (questStatus == '已完成') query['status'] = 'completed';
    if (questStatus == '尚未接受') query['status'] = 'available';
    final data = await _api('/api/gm/quests', query: query);
    final rows = (data['quests'] as List? ?? [])
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList();
    final visibleIds = rows.map((row) => (row['id'] as num?)?.toInt()).whereType<int>().toSet();
    setState(() {
      quests = rows;
      selectedQuestIds.removeWhere((id) => !visibleIds.contains(id));
    });
  });

  Future<void> _questAction(String action) async {
    final ids = selectedQuestIds.toList()..sort();
    if (ids.isEmpty) throw StateError('请先勾选要处理的任务。');
    await _command(action, {'ids': ids}, '批量处理 ${ids.length} 个任务？');
    setState(() => selectedQuestIds.clear());
    await _loadQuests();
  }

  Future<void> _loadMail() => _run(() async {
    if (roleId == null) throw StateError('请先选择角色。');
    final data = await _api('/api/gm/mailbox', query: {'account': accountId, 'character': roleId});
    setState(() => mail = (data['mail'] as List? ?? [])
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList());
  });

  Future<void> _sendMail() async {
    final value = int.tryParse(mailGold.text) ?? 0;
    await _command('mail_send', {
      'value': value,
      'message': mailText.text.trim(),
    }, '发送金币附件 $value 的邮件？');
    await _loadMail();
  }

  Future<void> _deleteMail() async {
    final ids = selectedMailIds.toList()..sort();
    if (ids.isEmpty) throw StateError('请选择邮件。');
    await _command('mail_delete', {
      'mail_ids': ids,
    }, '删除 ${ids.length} 封邮件及其中尚未领取的附件');
    setState(() => selectedMailIds.clear());
    await _loadMail();
  }

  Future<void> _loadMaterials() => _run(() async {
    if (roleId == null) throw StateError('请先选择角色。');
    final data = await _api('/api/gm/materials', query: {'account': accountId, 'character': roleId});
    setState(() => materials = (data['materials'] as List? ?? [])
        .whereType<Map>()
        .map((e) => Map<String, dynamic>.from(e))
        .toList());
  });

  Future<void> _setMaterial() async {
    final row = selectedMaterial;
    if (row == null) throw StateError('请先选择材料。');
    final value = int.tryParse(materialCount.text) ?? 0;
    await _command('material_set', {
      'template': row['template'], 'value': value,
    }, '将 ${row['name'] ?? row['template']} 设为 $value？');
    await _loadMaterials();
  }

  Future<void> _history() => _run(() async {
    if (accountId == null) throw StateError('请先选择账号。');
    final data = await _api('/api/history', query: {'account': accountId});
    setState(() => output = _pretty(data));
  });

  Future<void> _backup() => _run(() async {
    final data = await _api('/api/gm/backup', method: 'POST', body: <String, dynamic>{});
    setState(() => output = _pretty(data));
  });

  Future<void> _backups() => _run(() async {
    final data = await _api('/api/gm/backups');
    setState(() => output = _pretty(data));
  });

  String _pretty(Object value) {
    const encoder = JsonEncoder.withIndent('  ');
    return encoder.convert(value);
  }

  List<Map<String, dynamic>> get filteredInventory {
    var rows = inventory;
    final query = search.text.trim().toLowerCase();
    if (containerFilter != '全部容器') {
      rows = rows.where((row) => _containerLabel(row['container']) == containerFilter).toList();
    }
    if (query.isNotEmpty) {
      rows = rows.where((row) =>
          '${row['name'] ?? ''} ${row['template'] ?? ''}'.toLowerCase().contains(query)).toList();
    }
    return rows;
  }

  String _containerLabel(Object? value) => switch (value?.toString()) {
    'items' => '普通背包',
    'equipment' => '穿戴装备',
    'worn' => '已穿戴',
    'special:1' => '时装栏',
    'pet_items' => '宠物消耗品',
    'special:7' => '宠物栏',
    _ => '其它',
  };

  @override
  Widget build(BuildContext context) => Container(
    color: gmBg,
    child: Padding(
      padding: const EdgeInsets.only(top: 78),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SizedBox(width: 196, child: _sidebar()),
          Expanded(
            child: Column(
              children: [
                _pageHead(),
                Expanded(
                  child: SingleChildScrollView(
                    padding: const EdgeInsets.fromLTRB(22, 0, 22, 20),
                    child: _pageBody(),
                  ),
                ),
                _statusBar(),
              ],
            ),
          ),
        ],
      ),
    ),
  );

  Widget _sidebar() => Container(
    decoration: const BoxDecoration(
      color: Color(0xff0e1116),
      border: Border(right: BorderSide(color: gmBorder)),
    ),
    padding: const EdgeInsets.fromLTRB(10, 14, 10, 12),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const Padding(
          padding: EdgeInsets.fromLTRB(12, 0, 0, 8),
          child: Text('功能菜单', style: TextStyle(color: Color(0xff6b7480), fontSize: 11, letterSpacing: 1.2)),
        ),
        Expanded(
          child: ListView.builder(
            itemCount: _pages.length,
            itemBuilder: (context, index) => _navButton(index),
          ),
        ),
        const Divider(color: gmBorder, height: 1),
        const SizedBox(height: 12),
        model.gmReady
            ? gmButton('重启服务', () async {
                if (model.gmStarting || model.serviceStarting) return;
                // GM 后台可以跨服务重启继续用：在线桥是每次写操作现读描述符的，
                // 所以重启只动服务端，不重复准备一分钟的物品目录。
                if (!await model.restartService()) {
                  _notify(model.gmError.isEmpty ? '重启服务未完成。' : model.gmError);
                  return;
                }
                await _connectGM();
              })
            : gmButton('启动服务', () async {
                if (model.gmStarting || model.serviceStarting) return;
                if (!await model.startService()) {
                  _notify(model.gmError.isEmpty ? '服务未启动。' : model.gmError);
                  return;
                }
                await _connectGM();
              }),
        const SizedBox(height: 8),
        gmButton('刷新数据', _snapshot),
        const SizedBox(height: 10),
        const Text(
          '账号 / 角色选择会记在本机，下次打开自动恢复。',
          style: TextStyle(color: Color(0xff5f6873), fontSize: 11, height: 1.5),
        ),
      ],
    ),
  );

  Widget _navButton(int index) {
    final active = page == index;
    return Container(
      margin: const EdgeInsets.only(bottom: 2),
      child: OutlinedButton(
        key: Key('gm-nav-$index'),
        style: OutlinedButton.styleFrom(
          backgroundColor: active ? const Color(0xff1b2433) : Colors.transparent,
          foregroundColor: active ? gmInk : const Color(0xffa3acb8),
          side: BorderSide(color: active ? const Color(0xff2b3a52) : Colors.transparent),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
          alignment: Alignment.centerLeft,
        ),
        onPressed: () {
          setState(() => page = index);
          if (index == 4 && roleId != null) {
            unawaited(_loadAvatarCatalog());
            unawaited(_refreshAppearance());
          }
        },
        child: Row(
          children: [
            Container(
              width: 6,
              height: 6,
              decoration: BoxDecoration(
                color: active ? gmGold : const Color(0xff3a4250),
                borderRadius: BorderRadius.circular(2),
                boxShadow: active ? [BoxShadow(color: gmGold.withValues(alpha: 0.18), blurRadius: 0, spreadRadius: 3)] : null,
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Text(
                _pages[index],
                style: TextStyle(fontSize: 14, fontWeight: active ? FontWeight.w600 : FontWeight.normal),
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _pageHead() {
    const hints = [
      '账号、角色与游戏资产',
      '查看所有容器，编辑数量与装备打造',
      '按部位、等级与品质查找装备',
      '查找消耗品、材料和其他物品',
      '时装工作室 · 试衣间 · 时装图鉴',
      '管理 115 级技能进化与强化',
      '按类型查找并邮寄宠物',
      '调整账号共享的晶体与材料',
      '查询任务进度，管理已接受任务',
      '全服副本规则与实时执行',
      '账号数据维护与清空',
    ];
    return Container(
      padding: const EdgeInsets.fromLTRB(22, 14, 22, 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(_pages[page], style: const TextStyle(color: gmInk, fontSize: 20, fontWeight: FontWeight.w700)),
              const SizedBox(height: 2),
              Text('${hints[page]} · $target', style: const TextStyle(color: gmMuted, fontSize: 12)),
            ],
          ),
        ],
      ),
    );
  }

  Widget _pageBody() => switch (page) {
    0 => _propertiesPage(),
    1 => _inventoryPage(),
    2 => _catalogPage('equipment', '装备发放'),
    3 => _catalogPage('stackable', '物品发放'),
    4 => _avatarPage(),
    5 => _vpPage(),
    6 => _catalogPage('pet', '宠物发放'),
    7 => _materialsPage(),
    8 => _questsPage(),
    9 => _difficultyPage(),
    _ => _databasePage(),
  };

  // ---------------- 时装搭配：工作室 / 试衣间 / 时装图鉴 ----------------

  Future<void> _loadAvatarCatalog() => _run(() async {
    if (roleId == null) throw StateError('请先选择角色。');
    final data = await _api('/api/avatar/catalog', query: {
      'avatar_part': avatarPart, 'page': avatarPage, 'q': avatarQuery.text.trim(),
      'preview_job': previewJob,
    });
    setState(() {
      avatarRows = (data['items'] as List? ?? [])
          .whereType<Map>()
          .map((e) => Map<String, dynamic>.from(e))
          .toList();
      avatarTotal = (data['total'] as num?)?.toInt() ?? 0;
    });
    await _loadItemArt(avatarRows);
  });

  Future<void> _loadAvatarSets() => _run(() async {
    if (roleId == null) throw StateError('请先选择角色。');
    final data = await _api('/api/avatar/sets', query: {
      'page': avatarPage, 'q': avatarQuery.text.trim(), 'preview_job': previewJob,
    });
    setState(() {
      avatarSets = (data['sets'] as List? ?? [])
          .whereType<Map>()
          .map((e) => Map<String, dynamic>.from(e))
          .toList();
      avatarTotal = (data['total'] as num?)?.toInt() ?? 0;
    });
    await _loadItemArt(avatarSets.map((s) => {
      'id': (s['icon'] as num?)?.toInt() ?? 0,
    }).toList());
  });

  void _avatarReload() {
    if (avatarMode == 'sets') {
      unawaited(_loadAvatarSets());
    } else {
      unawaited(_loadAvatarCatalog());
    }
  }

  Future<void> _refreshAppearance() async {
    if (roleId == null) return;
    try {
      final data = await _api('/api/appearance/preview', query: {
        'account': accountId,
        'character': roleId,
        'job': previewJob,
        'action': 'rest',
        'items': tryOn.map((e) => e['id']).join(','),
      });
      if (!mounted) return;
      setState(() {
        appearance = data;
        appearanceElapsed = 0;
      });
      _startAppearanceTimer();
    } catch (error) {
      if (mounted) setState(() => status = '预览暂不可用：${error.toString().replaceFirst('Bad state: ', '')}');
    }
  }

  void _startAppearanceTimer() {
    appearanceTimer?.cancel();
    const tick = 50;
    appearanceTimer = Timer.periodic(const Duration(milliseconds: tick), (_) {
      if (!mounted || !appearancePlaying || appearance == null) return;
      setState(() => appearanceElapsed += tick);
    });
  }

  Map<String, dynamic>? _avatarFrame(Map<String, dynamic> layer) {
    final frames = (layer['frames'] as List?) ?? const [];
    if (frames.isEmpty) return null;
    final start = (layer['start_ms'] as num?)?.toInt() ?? 0;
    final cycle = ((layer['cycle_ms'] as num?)?.toInt() ?? 1000).clamp(1, 600000);
    var at = (appearanceElapsed - start) % cycle;
    if (at < 0) at += cycle;
    for (final raw in frames) {
      if (raw is! Map) continue;
      final delay = (raw['delay'] as num?)?.toInt() ?? 100;
      if (at < delay) return Map<String, dynamic>.from(raw);
      at -= delay;
    }
    return Map<String, dynamic>.from(frames.last as Map);
  }

  Uint8List? _avatarPng(String png) {
    final cached = appearancePng[png];
    if (cached != null) return cached;
    try {
      final bytes = base64Decode(png);
      if (appearancePng.length > 600) appearancePng.clear();
      appearancePng[png] = bytes;
      return bytes;
    } catch (_) {
      return null;
    }
  }

  void _toggleTryOn(Map<String, dynamic> item) {
    final id = (item['id'] as num?)?.toInt() ?? 0;
    final part = (item['part'] as String?) ?? '';
    setState(() {
      final existing = tryOn.where((e) => (e['id'] as num?)?.toInt() == id).toList();
      if (existing.isNotEmpty) {
        tryOn = tryOn.where((e) => (e['id'] as num?)?.toInt() != id).toList();
      } else {
        tryOn = [...tryOn.where((e) => (e['part'] as String?) != part), Map<String, dynamic>.from(item)];
      }
    });
    unawaited(_refreshAppearance());
  }

  Future<void> _avatarShareMake() => _run(() async {
    final data = await _api('/api/avatar/share', query: {'ids': tryOn.map((e) => e['id']).join(',')});
    setState(() {
      avatarShareCode = (data['code'] as String?) ?? '';
      shareCodeInput.text = avatarShareCode;
    });
  });

  Future<void> _avatarShareApply() => _run(() async {
    final code = shareCodeInput.text.trim();
    if (code.isEmpty) throw StateError('请先填入搭配分享码。');
    final data = await _api('/api/avatar/share/apply', query: {'code': code});
    final items = (data['items'] as List? ?? []).whereType<Map>().map((e) => Map<String, dynamic>.from(e)).toList();
    setState(() => tryOn = items);
    await _refreshAppearance();
  });

  Future<void> _avatarDraftSave() async {
    try {
      await File('gm_avatar_draft.json').writeAsString(jsonEncode(tryOn));
      if (mounted) setState(() => status = '搭配草稿已保存到 gm_avatar_draft.json');
    } catch (error) {
      if (mounted) setState(() => status = '草稿保存失败：$error');
    }
  }

  Future<void> _avatarDraftLoad() async {
    try {
      final file = File('gm_avatar_draft.json');
      if (!await file.exists()) throw StateError('还没有保存过搭配草稿。');
      final raw = jsonDecode(await file.readAsString());
      if (raw is! List) throw StateError('搭配草稿格式无效。');
      setState(() => tryOn = raw.whereType<Map>().map((e) => Map<String, dynamic>.from(e)).toList());
      await _refreshAppearance();
    } catch (error) {
      if (mounted) setState(() => status = '草稿载入失败：$error');
    }
  }

  Future<void> _avatarSendMail() async {
    if (roleId == null || tryOn.isEmpty) throw StateError('请先选择角色并试穿至少一件时装。');
    for (final item in tryOn) {
      final id = (item['id'] as num?)?.toInt() ?? 0;
      if (id < 2) continue;
      await _command('item_grant', {
        'template': id, 'amount': 1, 'mail': true, 'message': 'GM时装搭配',
      }, '邮件发送时装 #$id');
    }
  }

  Widget _avatarPage() {
    if (roleId == null) return _gmEmpty('请先在顶部选择账号和角色。');
    final studio = _avatarStudio();
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      _gmCard(
        title: '时装工作室',
        desc: '试衣间逐层合成客户端贴图；图鉴的单件与套装都来自当前 DFO 客户端 PVF。',
        actions: [
          gmButton('专注预览', () async {
            setState(() => avatarFocus = !avatarFocus);
          }),
          gmButton('载入草稿', _avatarDraftLoad),
          gmButton('保存草稿', _avatarDraftSave),
          gmButton('重置', () async {
            setState(() {
              tryOn = const [];
              appearance = null;
              avatarShareCode = '';
              appearancePng.clear();
            });
            await _refreshAppearance();
          }),
        ],
        children: [const SizedBox(height: 0)],
      ),
      Expanded(
        child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          if (!avatarFocus) SizedBox(width: 320, child: studio),
          const SizedBox(width: 12),
          Expanded(child: _avatarCatalog()),
        ]),
      ),
    ]);
  }

  Widget _avatarStudio() {
    final res = appearance;
    return Container(
      margin: const EdgeInsets.only(bottom: 16),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: gmPanelColor, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(10)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Expanded(child: Text('试衣间 ${tryOn.length} / ${avatarParts.length}', style: const TextStyle(color: gmInk, fontSize: 15, fontWeight: FontWeight.w600))),
        ]),
        const SizedBox(height: 4),
        const Text('点击右侧时装试穿，同部位自动替换', style: TextStyle(color: gmMuted, fontSize: 12)),
        const SizedBox(height: 10),
        Expanded(
          child: Container(
            decoration: BoxDecoration(color: avatarBackgrounds[avatarBackground], border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
            alignment: Alignment.center,
            child: res == null
                ? const Text('正在合成…', style: TextStyle(color: gmMuted))
                : Transform.scale(
                    scale: avatarZoom,
                    child: SizedBox(
                      width: ((res['width'] as num?)?.toInt() ?? 100).toDouble(),
                      height: ((res['height'] as num?)?.toInt() ?? 100).toDouble(),
                      child: Stack(children: _avatarLayers(res)),
                    ),
                  ),
          ),
        ),
        const SizedBox(height: 8),
        SizedBox(
          height: 92,
          child: ListView(children: [
            for (final item in tryOn)
              ListTile(
                dense: true,
                leading: _itemArtWidget(item, size: 20),
                title: Text('${item['name'] ?? ''} #${item['id'] ?? ''}', style: const TextStyle(color: gmInk, fontSize: 12), overflow: TextOverflow.ellipsis),
                trailing: IconButton(icon: const Icon(Icons.close, color: gmMuted, size: 16), onPressed: () => _toggleTryOn(item)),
              ),
          ]),
        ),
        Wrap(spacing: 4, runSpacing: 4, children: [
          gmButton(appearancePlaying ? '暂停' : '播放', () async {
            setState(() => appearancePlaying = !appearancePlaying);
          }),
          gmButton('缩小', () async => setState(() => avatarZoom = (avatarZoom - 0.25).clamp(0.5, 4))),
          gmButton('适应', () async => setState(() => avatarZoom = 1)),
          gmButton('放大', () async => setState(() => avatarZoom = (avatarZoom + 0.25).clamp(0.5, 4))),
          gmButton('背景', () async => setState(() => avatarBackground = (avatarBackground + 1) % avatarBackgrounds.length)),
        ]),
        const SizedBox(height: 10),
        TextField(controller: shareCodeInput, style: const TextStyle(color: gmInk, fontSize: 12), decoration: const InputDecoration(hintText: '搭配分享码', isDense: true)),
        const SizedBox(height: 6),
        Wrap(spacing: 4, runSpacing: 4, children: [
          gmButton('生成', _avatarShareMake),
          gmButton('载入搭配', _avatarShareApply),
          gmButton('邮件发送搭配（${tryOn.length} 件）', _avatarSendMail),
        ]),
      ]),
    );
  }

  List<Widget> _avatarLayers(Map<String, dynamic> res) {
    final layers = (res['layers'] as List? ?? []).whereType<Map>().toList();
    final originX = (res['origin_x'] as num?)?.toInt() ?? 0;
    final originY = (res['origin_y'] as num?)?.toInt() ?? 0;
    layers.sort((a, b) => ((a['z'] as num?)?.toInt() ?? 0).compareTo((b['z'] as num?)?.toInt() ?? 0));
    final out = <Widget>[];
    for (final layer in layers) {
      final frame = _avatarFrame(Map<String, dynamic>.from(layer));
      if (frame == null) continue;
      final png = frame['png'] as String? ?? '';
      if (png.isEmpty) continue;
      final bytes = _avatarPng(png);
      if (bytes == null) continue;
      out.add(Positioned(
        left: (originX + ((frame['x'] as num?)?.toInt() ?? 0)).toDouble(),
        top: (originY + ((frame['y'] as num?)?.toInt() ?? 0)).toDouble(),
        width: (frame['w'] as num?)?.toDouble() ?? 0,
        height: (frame['h'] as num?)?.toDouble() ?? 0,
        child: Image.memory(bytes, fit: BoxFit.contain, gaplessPlayback: true),
      ));
    }
    return out;
  }

  Widget _avatarCatalog() {
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      _gmCard(
        title: '时装图鉴',
        desc: '${avatarMode == 'sets' ? '套装' : avatarPartLabel(avatarPart)} · 共 $avatarTotal 件',
        children: [
          Wrap(spacing: 6, runSpacing: 6, children: [
            for (final entry in avatarParts)
              SizedBox(
                height: 30,
                child: OutlinedButton(
                  onPressed: avatarMode == 'single'
                      ? () async {
                          setState(() {
                            avatarPart = entry.$1;
                            avatarPage = 1;
                          });
                          _avatarReload();
                        }
                      : null,
                  child: Text(entry.$2, style: const TextStyle(fontSize: 12)),
                ),
              ),
            SizedBox(
              height: 30,
              child: OutlinedButton(
                onPressed: () async {
                  setState(() {
                    avatarMode = avatarMode == 'single' ? 'sets' : 'single';
                    avatarPage = 1;
                  });
                  _avatarReload();
                },
                child: Text(avatarMode == 'single' ? '套装' : '单件', style: const TextStyle(fontSize: 12)),
              ),
            ),
          ]),
          const SizedBox(height: 10),
          Row(children: [
            Expanded(child: SizedBox(height: gmSearchHeight, child: TextField(controller: avatarQuery, style: const TextStyle(color: gmInk), decoration: const InputDecoration(hintText: '物品名称或 ID（回车搜索）', isDense: true), onSubmitted: (_) { setState(() => avatarPage = 1); _avatarReload(); }))),
            const SizedBox(width: 8),
            gmButton('搜索', () async { setState(() => avatarPage = 1); _avatarReload(); }),
            gmButton('重置', () async { avatarQuery.clear(); setState(() => avatarPage = 1); _avatarReload(); }),
          ]),
        ],
      ),
      Expanded(child: avatarMode == 'sets' ? _avatarSetGrid() : _avatarItemGrid()),
      Row(children: [
        gmButton('上一页', () async { if (avatarPage > 1) { setState(() => avatarPage--); _avatarReload(); } }),
        Text('第 $avatarPage 页', style: const TextStyle(color: gmMuted, fontSize: 12)),
        gmButton('下一页', () async { setState(() => avatarPage++); _avatarReload(); }),
      ]),
    ]);
  }

  Widget _avatarItemGrid() {
    if (avatarRows.isEmpty) return _gmEmpty('当前部位没有符合条件的时装。', compact: true);
    return GridView.builder(
      gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(maxCrossAxisExtent: 130, mainAxisExtent: 118, crossAxisSpacing: 8, mainAxisSpacing: 8),
      itemCount: avatarRows.length,
      itemBuilder: (context, index) {
        final row = avatarRows[index];
        final id = (row['id'] as num?)?.toInt() ?? 0;
        final selected = tryOn.any((e) => (e['id'] as num?)?.toInt() == id);
        return Container(
          decoration: BoxDecoration(color: selected ? gmSurface : gmPanelColor, border: Border.all(color: selected ? gmGold : gmBorder), borderRadius: BorderRadius.circular(8)),
          child: InkWell(
            onTap: () => _toggleTryOn({
              'id': id, 'name': row['name'] ?? '', 'part': row['part'] ?? avatarPart, 'type': row['type'] ?? '',
            }),
            child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
              _itemArtWidget(row, size: 38),
              const SizedBox(height: 6),
              Text('${row['name'] ?? ''}', maxLines: 2, textAlign: TextAlign.center, overflow: TextOverflow.ellipsis, style: TextStyle(color: _itemNameColor(row), fontSize: 12)),
              Text('#$id', style: const TextStyle(color: gmMuted, fontSize: 10)),
              Text(selected ? '取消试穿' : '试穿', style: TextStyle(color: selected ? gmDanger : gmGreen, fontSize: 11)),
            ]),
          ),
        );
      },
    );
  }

  Widget _avatarSetGrid() {
    if (avatarSets.isEmpty) return _gmEmpty('没有符合条件的套装。', compact: true);
    return GridView.builder(
      gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(maxCrossAxisExtent: 210, mainAxisExtent: 132, crossAxisSpacing: 8, mainAxisSpacing: 8),
      itemCount: avatarSets.length,
      itemBuilder: (context, index) {
        final set = avatarSets[index];
        final items = (set['items'] as List? ?? []).whereType<Map>().toList();
        final icon = (set['icon'] as num?)?.toInt() ?? 0;
        return Container(
          decoration: BoxDecoration(color: gmPanelColor, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
          child: InkWell(
            onTap: () async {
              setState(() => tryOn = items.map((e) => Map<String, dynamic>.from(e)).toList());
              await _refreshAppearance();
            },
            child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
              _itemArtWidget({'id': icon}, size: 34),
              const SizedBox(height: 4),
              Text('${set['name'] ?? ''}', maxLines: 2, textAlign: TextAlign.center, overflow: TextOverflow.ellipsis, style: const TextStyle(color: gmInk, fontSize: 12)),
              Text('${set['source'] ?? ''} · ${items.length} 件', style: const TextStyle(color: gmMuted, fontSize: 10)),
              const Text('整套试穿', style: TextStyle(color: gmGreen, fontSize: 11)),
            ]),
          ),
        );
      },
    );
  }

  Widget _difficultyPage() => _gmCard(
    title: '副本难度',
    desc: '网页版 GM 的副本难度是服务端 DLL 实时规则，当前 DFO GM 后端尚未接入该通道。',
    children: [
      const Text('可用能力：角色属性、背包装备、装备/物品/宠物发放、时装搭配、晶体仓库、任务管理。', style: TextStyle(color: gmMuted, fontSize: 12)),
      const SizedBox(height: 8),
      const Text('副本难度需要游戏服务端提供规则存储与 DLL 注入接口；在接口就绪前这里不会写入任何存档或规则文件。', style: TextStyle(color: gmMuted, fontSize: 12)),
    ],
  );

  // ---------------- 数据库维护 ----------------

  Future<bool> _confirmDanger(String description) async {
    final result = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: gmPanelColor,
        title: const Text('危险操作 · 清空账号数据', style: TextStyle(color: Colors.redAccent)),
        content: Text(description, style: const TextStyle(color: gmInk)),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消', style: TextStyle(color: gmMuted)),
          ),
          TextButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('确认清空', style: TextStyle(color: Colors.redAccent)),
          ),
        ],
      ),
    );
    return result ?? false;
  }

  Future<void> _clearAccounts() => _run(() async {
    if (!await _confirmDanger(
      '这会删除存档中的全部账号、角色及其所有数据，清空后需要重新新建账号。操作前会自动备份一次存档；此操作不可撤销。',
    )) return;
    final data = await _api('/api/gm/database/clear-accounts', method: 'POST', body: {
      'confirm': true,
      'reason': reason.text.trim(),
    });
    if (mounted) {
      setState(() {
        accounts = const [];
        characters = const [];
        inventory = const [];
        quests = const [];
        mail = const [];
        materials = const [];
        vpView = const {};
        vpIntensions = const [];
        vpOptions = const [];
        selectedItem = null;
        accountId = roleId = null;
        target = '请选择角色';
        balances = '';
      });
    }
    _notify('已清空 ${data['cleared'] ?? 0} 个账号及其全部数据，请重新新建账号。');
  });

  Widget _databasePage() => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      _gmCard(
        title: '清空账号数据',
        desc: '删除存档中所有账号和角色，清空后需要重新新建账号。',
        children: [
          const Text(
            '注意：该操作会删除账号、角色、背包、任务、仓库与邮件等全部玩家数据；执行前会自动备份存档。',
            style: TextStyle(color: Colors.redAccent, fontSize: 12),
          ),
          const SizedBox(height: 14),
          _dangerButton('清空账号数据', _clearAccounts),
        ],
      ),
      _gmCard(
        title: '说明',
        desc: '当前账号数量：${accounts.length}',
        children: [
          const Text('清空只删除数据行，不删除存档文件本身；数据库结构会保留，服务端重启后可以立即新建账号。', style: TextStyle(color: gmMuted, fontSize: 12)),
          const SizedBox(height: 6),
          const Text('如果游戏客户端还停留在已删除的角色上，请先退出并重新进入游戏。', style: TextStyle(color: gmMuted, fontSize: 12)),
        ],
      ),
    ],
  );

  String avatarPartLabel(String part) {
    final found = avatarParts.where((e) => e.$1 == part).map((e) => e.$2).toList();
    return found.isEmpty ? '时装' : found.first;
  }

  Widget _propertiesPage() {
    if (roleId == null) return _gmEmpty('请先在顶部选择账号和角色。');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _gmGrid([
          _gmCard(
            title: '角色等级',
            desc: '按输入的数值调整当前角色等级。',
            children: [
              _gmNow(level.text, '目标等级'),
              _gmField('等级', SizedBox(height: gmControlHeight, child: _textFieldOnly(level))),
              const SizedBox(height: 10),
              Row(children: [gmButton('保存等级', _setLevel)]),
            ],
          ),
          _gmCard(
            title: '角色金币',
            desc: '设置当前角色的金币余额。',
            children: [
              _gmNow(gold.text, '当前金币'),
              _gmField('金币', SizedBox(height: gmControlHeight, child: _textFieldOnly(gold))),
              const SizedBox(height: 10),
              Row(children: [gmButton('保存金币', () => _currency('gold_set', gold.text, '金币'))]),
            ],
          ),
          _gmCard(
            title: '账号点券',
            desc: '同一账号下的角色共享余额。',
            children: [
              _gmNow(cera.text, '当前点券'),
              _gmField('点券', SizedBox(height: gmControlHeight, child: _textFieldOnly(cera))),
              const SizedBox(height: 10),
              Row(children: [gmButton('保存点券', () => _currency('cera_set', cera.text, '账号点券'))]),
            ],
          ),
          _gmCard(
            title: '复活币',
            desc: '调整当前角色的复活币数量。',
            children: [
              _gmNow(coin.text, '当前数量'),
              _gmField('数量', SizedBox(height: gmControlHeight, child: _textFieldOnly(coin))),
              const SizedBox(height: 10),
              Row(children: [gmButton('保存复活币', () => _currency('coin_set', coin.text, '复活币'))]),
            ],
          ),
          _gmCard(
            title: '技能点 SP',
            desc: '两套天赋分别保存。',
            children: [
              Row(children: [
                Expanded(child: _textField('普通 SP', sp)),
                const SizedBox(width: 10),
                Expanded(child: _textField('双天赋 SP', spAlt)),
              ]),
              const SizedBox(height: 10),
              Row(children: [gmButton('保存 SP', _setSp)]),
            ],
          ),
          _gmCard(
            title: '技能进化 VP',
            desc: '115 版本的技能进化与强化配置。',
            children: [
              const Text('05 进化槽 / 03 强化槽', style: TextStyle(color: gmGold, fontSize: 13)),
              const SizedBox(height: 10),
              Row(children: [gmButton('打开 VP 配置', () async => setState(() => page = 5))]),
            ],
          ),
        ]),
      ],
    );
  }

  Widget _inventoryPage() => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      _gmCard(
        title: '背包与装备',
        desc: '所有容器统一检索，点选后可编辑数量与打造。',
        actions: [
          gmButton('刷新', _snapshot),
          const SizedBox(width: 8),
          gmButton(gridView ? '列表' : '网格', () async => setState(() => gridView = !gridView)),
        ],
        children: [
          Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            SizedBox(width: 260, child: _searchFieldWithLabel('搜索名称或编号', search)),
            const SizedBox(width: 12),
            _stringDropdown('容器', const ['全部容器', '普通背包', '穿戴装备', '时装栏', '宠物栏'], containerFilter,
                (value) => setState(() => containerFilter = value ?? '全部容器'), width: 150),
          ]),
          const SizedBox(height: 12),
          SizedBox(
            height: 430,
            child: Container(
              decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
              padding: const EdgeInsets.all(6),
              child: gridView ? _itemGrid() : _itemTable(),
            ),
          ),
          const SizedBox(height: 8),
          const Text('点物品选中；编辑后立即写入存档，在线角色需重新选角才可见。',
              style: TextStyle(color: gmMuted, fontSize: 12)),
        ],
      ),
      Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(child: _inventoryEditor()),
          const SizedBox(width: 14),
          Expanded(child: _equippedSummary()),
        ],
      ),
    ],
  );

  void _selectInventoryRow(Map<String, dynamic> row) {
    selectedItem = row;
    editCount.text = '${row['amount'] ?? 1}';
    final equipment = row['equipment'];
    if (equipment is Map) {
      editUpgrade.text = '${equipment['upgrade'] ?? 0}';
      editAmplify.text = '${equipment['amplify'] ?? 0}';
      editAmpValue.text = '${equipment['amplify_value'] ?? 0}';
      editForge.text = '${equipment['refine'] ?? 0}';
    }
  }

  Widget _itemTable() {
    final rows = filteredInventory;
    if (rows.isEmpty) return _gmEmpty('没有符合条件的物品。', compact: true);
    return ListView.builder(
      itemCount: rows.length,
      itemBuilder: (context, index) {
        final row = rows[index];
        final selected = identical(selectedItem, row);
        return _gmTableRow(
          [
            Text('${row['name'] ?? ''}', style: const TextStyle(color: gmInk, fontSize: 13), overflow: TextOverflow.ellipsis),
            Text(_containerLabel(row['container']), style: const TextStyle(color: gmMuted, fontSize: 12)),
            Text('${row['slot']}', style: const TextStyle(color: gmMuted, fontSize: 12)),
            Text('#${row['template']}', style: const TextStyle(color: gmMuted, fontSize: 12)),
            Text('×${row['amount'] ?? 1}', style: const TextStyle(color: gmInk, fontSize: 13)),
          ],
          flex: const [4, 2, 1, 2, 1],
          selected: selected,
          stripe: index.isOdd,
          onTap: () => setState(() => _selectInventoryRow(row)),
        );
      },
    );
  }

  Widget _itemGrid() {
    final rows = filteredInventory;
    if (rows.isEmpty) return _gmEmpty('没有符合条件的物品。', compact: true);
    return GridView.builder(
      gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
        crossAxisCount: 6,
        crossAxisSpacing: 8,
        mainAxisSpacing: 8,
        mainAxisExtent: 86,
      ),
      itemCount: rows.length,
      itemBuilder: (context, index) {
        final row = rows[index];
        final selected = identical(selectedItem, row);
        return InkWell(
          onTap: () => setState(() => _selectInventoryRow(row)),
          child: Container(
            decoration: BoxDecoration(
              color: selected ? const Color(0xff1b2433) : gmSurface,
              border: Border.all(color: selected ? gmGold : gmBorder),
              borderRadius: BorderRadius.circular(7),
            ),
            padding: const EdgeInsets.all(7),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(Icons.inventory_2_outlined, color: gmViolet, size: 24),
                const SizedBox(height: 5),
                Text('${row['name'] ?? ''}', maxLines: 2, overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: gmInk, fontSize: 11)),
                const Spacer(),
                Text('#${row['template']} ×${row['amount'] ?? 1}',
                    style: const TextStyle(color: gmMuted, fontSize: 10)),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _inventoryEditor() => _gmCard(
    title: '选中物品',
    desc: selectedItem == null ? '点击左侧物品后在此编辑。' : '按容器槽位修改，带 revision 防重放。',
    actions: selectedItem == null
        ? []
        : [
            gmButton('保存', _editSelected),
            const SizedBox(width: 8),
            gmButton('删除', _deleteSelected),
          ],
    children: [
      _gmSelectedSummary(),
      const SizedBox(height: 12),
      Row(children: [
        Expanded(child: _textField('数量', editCount)),
        const SizedBox(width: 10),
        Expanded(child: _textField('强化', editUpgrade)),
      ]),
      const SizedBox(height: 10),
      Row(children: [
        Expanded(child: _textField('红字类型', editAmplify)),
        const SizedBox(width: 10),
        Expanded(child: _textField('红字数值', editAmpValue)),
        const SizedBox(width: 10),
        Expanded(child: _textField('锻造', editForge)),
      ]),
      const SizedBox(height: 8),
      const Text('红字：1 体力 / 2 精神 / 3 力量 / 4 智力', style: TextStyle(color: gmMuted, fontSize: 11)),
    ],
  );

  Widget _gmSelectedSummary() {
    final row = selectedItem;
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
      child: Row(
        children: [
          Container(
            width: 42,
            height: 42,
            decoration: BoxDecoration(color: const Color(0xff0d1013), border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(7)),
            child: const Icon(Icons.inventory_2_outlined, color: gmViolet, size: 22),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(row?['name'] ?? '尚未选择物品', style: const TextStyle(color: gmInk, fontSize: 13, fontWeight: FontWeight.w600)),
                const SizedBox(height: 4),
                Text(row == null ? '点击物品卡片查看并编辑'
                    : '${_containerLabel(row['container'])} / 槽位 ${row['slot']} / #${row['template']}',
                    style: const TextStyle(color: gmMuted, fontSize: 11)),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _equippedSummary() {
    final rows = inventory.where((row) =>
        _containerLabel(row['container']) == '穿戴装备' || _containerLabel(row['container']) == '时装栏').toList();
    return _gmCard(
      title: '已装备 / 时装栏',
      desc: '共 ${rows.length} 件，来自当前角色的存档快照。',
      children: [
        SizedBox(
          height: 210,
          child: rows.isEmpty
              ? _gmEmpty('没有已装备物品。', compact: true)
              : ListView.builder(
                  itemCount: rows.length,
                  itemBuilder: (context, index) {
                    final row = rows[index];
                    return _gmTableRow(
                      [
                        Text('${row['name'] ?? ''}', style: const TextStyle(color: gmInk, fontSize: 12), overflow: TextOverflow.ellipsis),
                        Text(_containerLabel(row['container']), style: const TextStyle(color: gmMuted, fontSize: 11)),
                        Text('#${row['template']}', style: const TextStyle(color: gmMuted, fontSize: 11)),
                      ],
                      flex: const [4, 2, 2],
                      stripe: index.isOdd,
                    );
                  },
                ),
        ),
      ],
    );
  }

  Widget _catalogPage(String mode, String title) => _gmCard(
    title: title,
    desc: '输入中文名、英文名或物品编号查询；点列表行回填底部编号。',
    actions: [
      gmButton(catalogGridView ? '列表' : '网格', () async => setState(() => catalogGridView = !catalogGridView)),
      const SizedBox(width: 8),
      gmButton('上一页', () async {
        catalogOffset = catalogOffset >= 100 ? catalogOffset - 100 : 0;
        await _loadCatalog(mode);
      }),
      const SizedBox(width: 8),
      gmButton('下一页', () async {
        catalogOffset += 100;
        await _loadCatalog(mode);
      }),
    ],
    children: [
      Row(crossAxisAlignment: CrossAxisAlignment.center, children: [
        Expanded(child: _searchField('搜索名称或物品编号', catalogSearch)),
        const SizedBox(width: 10),
        gmButton('搜索', () async {
          catalogOffset = 0;
          await _loadCatalog(mode);
        }),
        const SizedBox(width: 10),
        Text(catalogPageInfo, style: const TextStyle(color: gmGold, fontSize: 12)),
      ]),
      const SizedBox(height: 10),
      Row(crossAxisAlignment: CrossAxisAlignment.center, children: [
        if (mode == 'equipment') ...[
          SizedBox(width: 130, child: _compactDropdown<String>(
            value: catalogSlot,
            items: _slotFilters.map((v) => RefDropdownItem<String>(value: v, label: v)).toList(),
            onChanged: (v) => setState(() => catalogSlot = v ?? '全部部位'),
          )),
          const SizedBox(width: 8),
        ],
        SizedBox(width: 120, child: _compactDropdown<String>(
          value: catalogRarity,
          items: _rarityFilters.map((v) => RefDropdownItem<String>(value: v, label: v)).toList(),
          onChanged: (v) => setState(() => catalogRarity = v ?? '全部品级'),
        )),
        const SizedBox(width: 12),
        const Text('等级', style: TextStyle(color: gmMuted, fontSize: 12)),
        const SizedBox(width: 8),
        SizedBox(width: 62, child: _inlineField('', catalogMinLevel)),
        const SizedBox(width: 8),
        SizedBox(width: 62, child: _inlineField('', catalogMaxLevel)),
        const Spacer(),
        gmButton('筛选', () async {
          catalogOffset = 0;
          await _loadCatalog(mode);
        }),
      ]),
      const SizedBox(height: 10),
      SizedBox(
        height: 360,
        child: Container(
          decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
          padding: const EdgeInsets.all(4),
          child: catalogGridView ? _catalogGrid() : _catalogTable(),
        ),
      ),
      const SizedBox(height: 12),
      Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
              SizedBox(width: 145, child: _textField('物品编号', catalogId)),
              const SizedBox(width: 10),
              SizedBox(width: 90, child: _textField('数量', grantCount)),
              const SizedBox(width: 10),
              SizedBox(width: 140, child: _stringDropdown('发放位置', const ['角色背包', '游戏邮箱'], grantDestination,
                  (value) => setState(() => grantDestination = value ?? '角色背包'), width: 140)),
              const SizedBox(width: 10),
              gmButton('确认发放', () => _grantFromFields(mode)),
            ]),
            if (mode == 'equipment') ...[
              const SizedBox(height: 10),
              Row(children: [
                Expanded(child: _textField('强化/增幅等级', grantUpgrade)),
                const SizedBox(width: 10),
                Expanded(child: _textField('红字类型 0–4', grantAmplify)),
                const SizedBox(width: 10),
                Expanded(child: _textField('红字数值', grantAmpValue)),
                const SizedBox(width: 10),
                Expanded(child: _textField('锻造（武器）', grantForge)),
              ]),
            ] else ...[
              const SizedBox(height: 8),
              Text(mode == 'avatar'
                  ? '按115原生时装栏发放；游戏内选择属性、穿戴。'
                  : '物品编号和数量会通过当前PVF及背包规则校验。',
                  style: const TextStyle(color: gmMuted, fontSize: 12)),
            ],
          ],
        ),
      ),
    ],
  );

  void _selectCatalogRow(Map<String, dynamic> row) {
    selectedCatalog = row;
    catalogId.text = '${row['id'] ?? ''}';
  }

  Widget _catalogTable() => ListView.builder(
    itemCount: catalog.length,
    itemBuilder: (context, index) {
      final row = catalog[index];
      final selected = identical(selectedCatalog, row);
      return _gmTableRow(
        [
          Text('#${row['id']}', style: const TextStyle(color: gmMuted, fontSize: 12)),
          Row(children: [
            _itemArtWidget(row, size: 16),
            const SizedBox(width: 8),
            Expanded(child: Text('${row['name'] ?? ''}', style: TextStyle(color: _itemNameColor(row), fontSize: 13), overflow: TextOverflow.ellipsis)),
          ]),
          Text('${row['type_label'] ?? row['type'] ?? ''}', style: const TextStyle(color: gmMuted, fontSize: 12)),
          Text('Lv.${row['level'] ?? 0}', style: const TextStyle(color: gmMuted, fontSize: 12)),
          Text('${row['rarity_label'] ?? ''}', style: const TextStyle(color: gmGold, fontSize: 12)),
        ],
        flex: const [2, 5, 3, 1, 2],
        selected: selected,
        stripe: index.isOdd,
        onTap: () => setState(() => _selectCatalogRow(row)),
      );
    },
  );

  Widget _catalogGrid() {
    if (catalog.isEmpty) return _gmEmpty('没有符合条件的物品。', compact: true);
    return GridView.builder(
      gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
        crossAxisCount: 6, crossAxisSpacing: 8, mainAxisSpacing: 8, mainAxisExtent: 92,
      ),
      itemCount: catalog.length,
      itemBuilder: (context, index) {
        final row = catalog[index];
        final selected = identical(selectedCatalog, row);
        return InkWell(
          onTap: () => setState(() => _selectCatalogRow(row)),
          child: Container(
            decoration: BoxDecoration(
              color: selected ? const Color(0xff1b2433) : gmSurface,
              border: Border.all(color: selected ? gmGold : gmBorder),
              borderRadius: BorderRadius.circular(7),
            ),
            padding: const EdgeInsets.all(7),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Icon(Icons.auto_awesome_outlined, color: gmViolet, size: 22),
                const SizedBox(height: 5),
                Text('${row['name'] ?? ''}', maxLines: 2, overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: gmInk, fontSize: 11)),
                const Spacer(),
                Text('#${row['id']}', style: const TextStyle(color: gmMuted, fontSize: 10)),
              ],
            ),
          ),
        );
      },
    );
  }

  Widget _vpPage() => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      _gmCard(
        title: '技能进化 VP',
        desc: '第三次觉醒后可用；保存会同步 VP 余额，重置保留 SP 与已学技能。',
        children: [
          Text(
            vpView.isEmpty
                ? '选择角色后读取 VP 配置'
                : vpView['unlocked'] == true
                    ? '已解锁 · 当前剩余 VP：${vpView['remaining'] ?? 0} / 5'
                    : '尚未第三次觉醒，不能编辑VP配置',
            style: const TextStyle(color: gmGold, fontSize: 13, fontWeight: FontWeight.w600),
          ),
        ],
      ),
      _gmCard(
        title: 'VP 点数',
        desc: '直接调整存档里的 VP 余额；保存 VP 配置会按进化槽重新计算点数。',
        children: [
          Row(crossAxisAlignment: CrossAxisAlignment.center, children: [
            _textField('当前天赋页', vpPoints, width: 140),
            const SizedBox(width: 12),
            _textField('备用天赋页', vpPointsAlt, width: 140),
            const SizedBox(width: 12),
            gmButton('设置 VP 点数', _setVPPoints),
          ]),
        ],
      ),
      Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(child: _gmCard(title: '技能进化', desc: '5 个槽位 · 每个进化消耗 1 点 VP', children: [
            SizedBox(height: 400, child: _vpSlots(vpOptions, 'evolve')),
          ])),
          const SizedBox(width: 14),
          Expanded(child: _gmCard(title: '技能强化', desc: '3 个槽位 · 配置技能强化效果', children: [
            SizedBox(height: 400, child: _vpSlots(vpIntensions, 'enhance')),
          ])),
        ],
      ),
      Row(children: [
        gmButton('保存 VP 配置', _saveVP),
        const SizedBox(width: 10),
        gmButton('重新读取', _loadVP),
        const SizedBox(width: 10),
        gmButton('重置 VP 配置', _resetVP),
      ]),
    ],
  );

  Widget _vpSlots(List<Map<String, dynamic>> rows, String kind) => ListView.builder(
    itemCount: rows.length,
    itemBuilder: (context, index) {
      final row = rows[index];
      final key = '${row['id'] ?? 0}:${row['choice'] ?? 3}';
      final items = _vpMenuItems(kind);
      if (!items.any((item) => item.value == key)) {
        items.insert(0, RefDropdownItem<String>(
          value: key,
          label: '当前 #${row['id'] ?? 0} · ${row['choice'] ?? 3}',
        ));
      }
      return Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: Row(crossAxisAlignment: CrossAxisAlignment.center, children: [
          SizedBox(width: 58, child: Text('槽位 ${index + 1}', style: const TextStyle(color: gmMuted, fontSize: 12))),
          Expanded(
            child: _compactDropdown<String>(
              value: key,
              items: items,
              onChanged: (value) {
                if (value == null) return;
                final parts = value.split(':');
                setState(() {
                  row['id'] = int.tryParse(parts.first) ?? 0;
                  row['choice'] = int.tryParse(parts.last) ?? 3;
                });
              },
            ),
          ),
        ]),
      );
    },
  );

  Widget _materialsPage() => _gmCard(
    title: '晶体仓库',
    desc: '材料为账号共享；点行选中后设置数量。',
    actions: [gmButton('刷新', _loadMaterials)],
    children: [
      SizedBox(
        height: 470,
        child: Container(
          decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
          padding: const EdgeInsets.all(4),
          child: ListView.builder(
            itemCount: materials.length,
            itemBuilder: (context, index) {
              final row = materials[index];
              return _gmTableRow(
                [
                  Text('#${row['template']}', style: const TextStyle(color: gmMuted, fontSize: 12)),
                  Text('${row['name'] ?? ''}', style: const TextStyle(color: gmInk, fontSize: 13), overflow: TextOverflow.ellipsis),
                  Text('${row['space'] ?? ''} / ${row['slot'] ?? ''}', style: const TextStyle(color: gmMuted, fontSize: 12)),
                  Text('×${row['amount'] ?? 0}', style: const TextStyle(color: gmInk, fontSize: 13)),
                ],
                flex: const [2, 4, 3, 1],
                selected: identical(selectedMaterial, row),
                stripe: index.isOdd,
                onTap: () => setState(() {
                  selectedMaterial = row;
                  materialCount.text = '${row['amount'] ?? 0}';
                }),
              );
            },
          ),
        ),
      ),
      const SizedBox(height: 12),
      Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
        Expanded(child: _textField('设为数量（账号共享）', materialCount)),
        const SizedBox(width: 10),
        gmButton('设置数量', _setMaterial),
      ]),
    ],
  );

  Widget _questsPage() => _gmCard(
    title: '任务管理',
    desc: '点行多选；标记可交不会补提交材料，跳过不会发技能点或觉醒奖励。',
    actions: [
      gmButton('标记可交', () => _questAction('quest_ready')),
      const SizedBox(width: 8),
      gmButton('完成 / 跳过', () => _questAction('quest_complete')),
      const SizedBox(width: 8),
      gmButton('放弃选中任务', () => _questAction('quest_abandon')),
    ],
    children: [
      Row(crossAxisAlignment: CrossAxisAlignment.center, children: [
        Expanded(child: _searchField('搜索任务名称或编号', questSearch)),
        const SizedBox(width: 10),
        SizedBox(width: 130, child: _compactDropdown<String>(
          value: questStatus,
          items: _questStatusFilters.map((v) => RefDropdownItem<String>(value: v, label: v)).toList(),
          onChanged: (v) => setState(() => questStatus = v ?? '全部'),
        )),
        const SizedBox(width: 10),
        gmButton('查找任务', _loadQuests),
      ]),
      const SizedBox(height: 12),
      SizedBox(
        height: 510,
        child: Container(
          decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
          padding: const EdgeInsets.all(4),
          child: ListView.builder(
            itemCount: quests.length,
            itemBuilder: (context, index) {
              final row = quests[index];
              final id = (row['id'] as num?)?.toInt() ?? 0;
              final selected = selectedQuestIds.contains(id);
              return _gmTableRow(
                [
                  Text('#$id', style: const TextStyle(color: gmMuted, fontSize: 12)),
                  Row(children: [
                    Icon(selected ? Icons.check_box : Icons.check_box_outline_blank, color: selected ? gmGold : gmMuted, size: 16),
                    const SizedBox(width: 8),
                    Expanded(child: Text('${row['name'] ?? ''}', style: const TextStyle(color: gmInk, fontSize: 13), overflow: TextOverflow.ellipsis)),
                  ]),
                  Text('Lv.${row['level'] ?? 0}', style: const TextStyle(color: gmMuted, fontSize: 12)),
                  Text('${row['status'] ?? ''}', style: const TextStyle(color: gmGreen, fontSize: 12)),
                  Text('${row['progress'] ?? 0}', style: const TextStyle(color: gmMuted, fontSize: 12)),
                  Text('${row['kind'] ?? ''}', style: const TextStyle(color: gmMuted, fontSize: 12)),
                ],
                flex: const [2, 5, 1, 2, 2, 2],
                selected: selected,
                stripe: index.isOdd,
                onTap: () => setState(() {
                  if (!selectedQuestIds.add(id)) selectedQuestIds.remove(id);
                }),
              );
            },
          ),
        ),
      ),
    ],
  );

  Widget _mailPage() => _gmCard(
    title: '邮件管理',
    desc: '点行多选邮件；物品和装备请在发放页选择「游戏邮箱」。',
    actions: [
      gmButton('刷新游戏邮箱', _loadMail),
      const SizedBox(width: 8),
      gmButton('删除选中邮件', _deleteMail),
    ],
    children: [
      SizedBox(
        height: 430,
        child: Container(
          decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
          padding: const EdgeInsets.all(4),
          child: ListView.builder(
            itemCount: mail.length,
            itemBuilder: (context, index) {
              final row = mail[index];
              final id = (row['id'] as num?)?.toInt() ?? 0;
              final selected = selectedMailIds.contains(id);
              return _gmTableRow(
                [
                  Text('#$id', style: const TextStyle(color: gmMuted, fontSize: 12)),
                  Text('${row['sender'] ?? ''}', style: const TextStyle(color: gmInk, fontSize: 13), overflow: TextOverflow.ellipsis),
                  Text('${row['text'] ?? ''}', style: const TextStyle(color: gmMuted, fontSize: 12), overflow: TextOverflow.ellipsis),
                  Text('${row['attachments'] ?? ''}', style: const TextStyle(color: gmInk, fontSize: 12), overflow: TextOverflow.ellipsis),
                  Text('${row['status'] ?? ''}', style: const TextStyle(color: gmMuted, fontSize: 12)),
                  Text('${row['expires_at'] ?? ''}', style: const TextStyle(color: gmMuted, fontSize: 11)),
                ],
                flex: const [2, 3, 5, 3, 2, 3],
                selected: selected,
                stripe: index.isOdd,
                onTap: () => setState(() {
                  if (!selectedMailIds.add(id)) selectedMailIds.remove(id);
                }),
              );
            },
          ),
        ),
      ),
      const SizedBox(height: 12),
      Row(crossAxisAlignment: CrossAxisAlignment.center, children: [
        Expanded(child: _inlineField('正文', mailText)),
        const SizedBox(width: 10),
        SizedBox(width: 140, child: _inlineField('金币附件', mailGold)),
        const SizedBox(width: 10),
        gmButton('发送金币 / 文本邮件', _sendMail),
      ]),
    ],
  );

  Widget _auditPage() => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      _gmGrid([
        _gmCard(
          title: '操作记录',
          desc: '查看当前账号的修改记录与操作原因。',
          children: [
            const Text('发放、调整、删除均可追溯', style: TextStyle(color: gmMuted, fontSize: 12)),
            const SizedBox(height: 10),
            gmButton('查看操作记录', _history),
          ],
        ),
        _gmCard(
          title: '存档备份',
          desc: '修改前会自动创建备份，也可手动保存。',
          children: [
            const Text('备份覆盖当前版本完整存档', style: TextStyle(color: gmMuted, fontSize: 12)),
            const SizedBox(height: 10),
            gmButton('立即备份', _backup),
          ],
        ),
        _gmCard(
          title: '备份列表',
          desc: '核对已生成的备份时间和保存位置。',
          children: [
            const Text('备份文件与玩家存档分开保存', style: TextStyle(color: gmMuted, fontSize: 12)),
            const SizedBox(height: 10),
            gmButton('查看备份列表', _backups),
          ],
        ),
      ]),
      _gmCard(
        title: '操作结果',
        desc: '最近一次读取或写入的返回内容。',
        children: [
          Container(
            constraints: const BoxConstraints(minHeight: 300),
            width: double.infinity,
            decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
            padding: const EdgeInsets.all(14),
            child: SelectableText(
              output.isEmpty ? '暂无输出。' : output,
              style: const TextStyle(color: gmInk, fontSize: 12, fontFamily: 'Consolas', height: 1.5),
            ),
          ),
        ],
      ),
    ],
  );

  Widget _statusBar() {
    // 服务启动中直接复用启动器页面的阶段文案与真实百分比：
    // model.message / model.progress 由核心 monitorReadiness 每 400ms 上报。
    final starting = model.serviceStarting || model.busy;
    final ratio = model.progress.clamp(0.0, 1.0);
    final percent = (ratio * 100).round();
    final showPercent = starting && percent > 0;
    // 首帧还没收到核心阶段时先显示「正在启动服务」，避免用到上一条残留文案。
    final stage = (model.busy || percent > 0) && model.message.isNotEmpty
        ? model.message
        : '正在启动服务';
    final label = starting
        ? '$stage${showPercent ? ' $percent%' : '…'}'
        : (model.gmStarting
              ? (model.gmMessage.isEmpty ? '正在准备 GM 数据…' : model.gmMessage)
              : (busy ? '正在处理…' : status));
    final working = starting || busy || model.gmStarting;
    final tint = working ? gmGold : gmGreen;
    return Container(
      height: 36,
      decoration: const BoxDecoration(
        color: gmSurface,
        border: Border(top: BorderSide(color: gmBorder)),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 22),
      child: Row(
        children: [
          Icon(working ? Icons.hourglass_top : Icons.check_circle_outline, size: 14, color: tint),
          const SizedBox(width: 8),
          Expanded(
            child: Text(label, overflow: TextOverflow.ellipsis, style: const TextStyle(color: gmInk, fontSize: 12)),
          ),
          if (showPercent) ...[
            SizedBox(
              width: 120,
              child: ClipRRect(
                borderRadius: BorderRadius.circular(2),
                child: LinearProgressIndicator(
                  value: ratio,
                  minHeight: 4,
                  backgroundColor: const Color(0xff20262f),
                  valueColor: const AlwaysStoppedAnimation<Color>(gmGold),
                ),
              ),
            ),
            const SizedBox(width: 10),
          ],
          if (model.gmReady) ...[
            Text(
              gmOnline ? '在线' : '维护',
              style: TextStyle(color: gmOnline ? gmGreen : gmGold, fontSize: 11),
            ),
            const SizedBox(width: 10),
          ],
          if (balances.isNotEmpty)
            Text(balances.replaceAll('\n', ' · '), style: const TextStyle(color: gmMuted, fontSize: 11)),
        ],
      ),
    );
  }

  Widget _gmGrid(List<Widget> cards) => LayoutBuilder(
    builder: (context, constraints) {
      final cols = (constraints.maxWidth / 320).floor().clamp(1, 4);
      final width = (constraints.maxWidth - 14 * (cols - 1)) / cols;
      return Wrap(
        spacing: 14,
        runSpacing: 14,
        children: cards.map((card) => SizedBox(width: width, child: card)).toList(),
      );
    },
  );

  Widget _gmCard({
    required String title,
    String? desc,
    List<Widget> actions = const [],
    required List<Widget> children,
    EdgeInsetsGeometry padding = const EdgeInsets.all(16),
  }) => Container(
    margin: const EdgeInsets.only(bottom: 16),
    decoration: BoxDecoration(
      color: gmPanelColor,
      border: Border.all(color: gmBorder),
      borderRadius: BorderRadius.circular(10),
    ),
    padding: padding,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(child: Text(title, style: const TextStyle(color: gmInk, fontSize: 15, fontWeight: FontWeight.w600))),
            for (final action in actions) action,
          ],
        ),
        if (desc != null) ...[
          const SizedBox(height: 4),
          Text(desc, style: const TextStyle(color: gmMuted, fontSize: 12)),
        ],
        const SizedBox(height: 12),
        ...children,
      ],
    ),
  );

  Widget _gmField(String label, Widget control) => Row(
    crossAxisAlignment: CrossAxisAlignment.center,
    children: [
      SizedBox(width: 68, child: Text(label, style: const TextStyle(color: gmMuted, fontSize: 12))),
      Expanded(child: control),
    ],
  );

  Widget _gmNow(String value, String tag) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 2),
    child: RichText(
      text: TextSpan(
        children: [
          TextSpan(text: value, style: const TextStyle(color: gmInk, fontSize: 18, fontWeight: FontWeight.w600)),
          TextSpan(text: '  $tag', style: const TextStyle(color: gmMuted, fontSize: 11)),
        ],
      ),
    ),
  );

  Widget _gmEmpty(String text, {bool compact = false}) => Container(
    height: compact ? 120 : 260,
    alignment: Alignment.center,
    decoration: BoxDecoration(color: gmSurface, border: Border.all(color: gmBorder), borderRadius: BorderRadius.circular(8)),
    child: Text(text, style: const TextStyle(color: Color(0xff5c6570), fontSize: 13)),
  );

  Widget _gmTableRow(
    List<Widget> cells, {
    required List<int> flex,
    bool header = false,
    bool selected = false,
    bool stripe = false,
    VoidCallback? onTap,
  }) => InkWell(
    onTap: onTap,
    child: Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 7),
      decoration: BoxDecoration(
        color: selected ? const Color(0xff1b2433) : (stripe ? const Color(0xff14171c) : Colors.transparent),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Row(
        children: [
          for (var i = 0; i < cells.length; i++)
            Expanded(
              flex: i < flex.length ? flex[i] : 1,
              child: header
                  ? DefaultTextStyle(
                      style: const TextStyle(color: gmMuted, fontSize: 12, fontWeight: FontWeight.w500),
                      child: cells[i],
                    )
                  : cells[i],
            ),
        ],
      ),
    ),
  );

  InputDecoration _inputDecoration({String? hint}) => InputDecoration(
    hintText: hint,
    hintStyle: const TextStyle(color: Color(0xff6b7480), fontSize: 12),
    filled: true,
    fillColor: gmSurface,
    isDense: true,
    contentPadding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
    border: OutlineInputBorder(
      borderRadius: BorderRadius.circular(6),
      borderSide: const BorderSide(color: Color(0xff2a2f38)),
    ),
    focusedBorder: OutlineInputBorder(
      borderRadius: BorderRadius.circular(6),
      borderSide: const BorderSide(color: gmGold),
    ),
  );

  Widget _textFieldOnly(TextEditingController controller) => TextField(
    controller: controller,
    style: const TextStyle(color: gmInk, fontSize: 13),
    decoration: _inputDecoration(),
  );

  /// 仅搜索输入框使用 40px 高度，其他输入框保持 30px。
  Widget _searchFieldOnly(String hint, TextEditingController controller) => TextField(
    controller: controller,
    style: const TextStyle(color: gmInk, fontSize: 12),
    decoration: _inputDecoration(hint: hint).copyWith(
      contentPadding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
    ),
  );

  Widget _searchField(String hint, TextEditingController controller) => SizedBox(
    height: gmSearchHeight,
    child: _searchFieldOnly(hint, controller),
  );

  Widget _searchFieldWithLabel(String label, TextEditingController controller, {double width = 150}) => SizedBox(
    width: width,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: const TextStyle(color: gmMuted, fontSize: 12)),
        const SizedBox(height: 4),
        _searchField(label, controller),
      ],
    ),
  );

  Widget _inlineField(String hint, TextEditingController controller) => SizedBox(
    height: gmControlHeight,
    child: TextField(
      controller: controller,
      style: const TextStyle(color: gmInk, fontSize: 12),
      decoration: _inputDecoration(hint: hint),
    ),
  );

  Widget _textField(String label, TextEditingController controller, {double width = 150}) => SizedBox(
    width: width,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: const TextStyle(color: gmMuted, fontSize: 12)),
        const SizedBox(height: 4),
        SizedBox(height: gmControlHeight, child: _textFieldOnly(controller)),
      ],
    ),
  );

  Widget _compactDropdown<T>({
    required T? value,
    required List<RefDropdownItem<T>> items,
    ValueChanged<T?>? onChanged,
    String? hint,
    double width = double.infinity,
    double height = gmControlHeight,
    double fontSize = 12,
  }) => RefDropdown<T>(
    value: value,
    items: items,
    onChanged: onChanged,
    hint: hint,
    width: width,
    height: height,
    fontSize: fontSize,
  );

  Widget _stringDropdown(String label, List<String> values, String value, ValueChanged<String?> changed,
      {double width = 150}) => SizedBox(
    width: width,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: const TextStyle(color: gmMuted, fontSize: 12)),
        const SizedBox(height: 4),
        _compactDropdown<String>(
          value: value,
          items: values.map((item) => RefDropdownItem<String>(value: item, label: item)).toList(),
          onChanged: changed,
        ),
      ],
    ),
  );
}

Widget gmButton(String label, Future<void> Function() action) => SizedBox(
  height: gmControlHeight,
  child: FilledButton(
    style: FilledButton.styleFrom(
      backgroundColor: Colors.transparent,
      foregroundColor: gmInk,
      side: const BorderSide(color: Color(0xff2a2f38)),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(6)),
      padding: const EdgeInsets.symmetric(horizontal: 10),
      minimumSize: const Size(0, gmControlHeight),
      maximumSize: const Size(double.infinity, gmControlHeight),
      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
    ),
    onPressed: () => unawaited(action()),
    child: Text(label, style: const TextStyle(fontSize: 12), overflow: TextOverflow.ellipsis),
  ),
);

Widget _dangerButton(String label, Future<void> Function() action) => SizedBox(
  height: gmControlHeight,
  child: FilledButton(
    style: FilledButton.styleFrom(
      backgroundColor: Colors.transparent,
      foregroundColor: Colors.redAccent,
      side: const BorderSide(color: Colors.redAccent),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(6)),
      padding: const EdgeInsets.symmetric(horizontal: 10),
      minimumSize: const Size(0, gmControlHeight),
      maximumSize: const Size(double.infinity, gmControlHeight),
      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
    ),
    onPressed: () => unawaited(action()),
    child: Text(label, style: const TextStyle(fontSize: 12), overflow: TextOverflow.ellipsis),
  ),
);
