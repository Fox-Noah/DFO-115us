import 'package:material_ui/material_ui.dart';

import 'launcher_controller.dart';

class ModSettingsPanel extends StatefulWidget {
  const ModSettingsPanel({
    super.key,
    required this.client,
    required this.onClose,
  });

  final CoreClient client;
  final VoidCallback onClose;

  @override
  State<ModSettingsPanel> createState() => _ModSettingsPanelState();
}

class _ModSettingsPanelState extends State<ModSettingsPanel> {
  bool? _host;
  bool _chinese = false, _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _request('modSettings');
  }

  Future<void> _request(String method, [Map<String, dynamic>? args]) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final reply = await widget.client.call(method, args);
      final host = reply['hostEnabled'];
      final chinese = reply['chineseEnabled'];
      if (host is! bool || chinese is! bool) {
        throw StateError('无法读取模组开关状态');
      }
      if (!mounted) return;
      setState(() {
        _host = host;
        _chinese = chinese;
      });
    } catch (error) {
      if (mounted) setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _switch(String mod, bool enabled) =>
      _request('setModSwitch', {'mod': mod, 'enabled': enabled});

  @override
  Widget build(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.all(28),
      children: [
        Row(
          children: [
            const Expanded(
              child: Text(
                '模组管理',
                style: TextStyle(fontSize: 20, color: Color(0xffe3cfa9)),
              ),
            ),
            IconButton(
              tooltip: '关闭设置',
              onPressed: widget.onClose,
              icon: const Icon(Icons.close_rounded),
            ),
          ],
        ),
        const SizedBox(height: 16),
        if (_busy) const LinearProgressIndicator(),
        if (_host != null) ...[
          SwitchListTile(
            key: const Key('mod-host'),
            contentPadding: const EdgeInsets.symmetric(horizontal: 12),
            title: const Text('客户端插件框架'),
            value: _host!,
            onChanged: _busy ? null : (value) => _switch('host', value),
          ),
          const SizedBox(height: 4),
          SwitchListTile(
            key: const Key('mod-chinese'),
            contentPadding: const EdgeInsets.symmetric(horizontal: 12),
            title: const Text('中文输入支持'),
            value: _chinese,
            onChanged: _busy ? null : (value) => _switch('chinese', value),
          ),
        ],
        if (_error != null) ...[
          Text(_error!),
          if (_host == null)
            OutlinedButton(
              onPressed: _busy ? null : () => _request('modSettings'),
              child: const Text('重试'),
            ),
          if (_error!.contains('重置'))
            OutlinedButton(
              onPressed: _busy ? null : () => _request('resetModSettings'),
              child: const Text('重置为全部关闭'),
            ),
        ],
      ],
    );
  }
}
