import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:dnf115us_launcher/main.dart';

class FakeCoreClient extends CoreClient {
  FakeCoreClient({required this.host});

  final bool host;
  final methods = <String>[];
  bool modHost = false, modChinese = false;

  @override
  Future<Map<String, dynamic>> call(
    String method, [
    Map<String, dynamic>? args,
  ]) async {
    methods.add(method);
    if (method == 'initialize') {
      onState?.call({
        'phase': 'ready',
        'canLogin': true,
        'message': '连接已就绪',
        'launcherVersion': 'test',
        'clientVersion': host ? '主机' : '客机',
        'gmAvailable': host,
        'news': <Map<String, dynamic>>[],
        'diagnostics': <String, dynamic>{},
        'preferences': <String, dynamic>{
          'clientDirectory': 'E:/DFO',
          'account': '',
          'rememberAccount': true,
          'rememberPassword': false,
          'reducedEffects': true,
          'diagnostics': <String, dynamic>{},
        },
      });
    }
    if (method == 'gmStart') return {'ready': true};
    if (method == 'gm') {
      if (args?['path'] == '/api/gm/status') {
        return {'result': {'online': false, 'write_ready': true}};
      }
      if (args?['path'] == '/api/overview') {
        return {'result': {'accounts': <Map<String, dynamic>>[]}};
      }
    }
    if (method == 'setModSwitch') {
      if (args!['mod'] == 'host') {
        modHost = args['enabled'] == true;
        if (!modHost) modChinese = false;
      } else {
        modChinese = args['enabled'] == true;
        if (modChinese) modHost = true;
      }
    }
    if (method == 'modSettings' || method == 'setModSwitch') {
      return {'hostEnabled': modHost, 'chineseEnabled': modChinese};
    }
    return <String, dynamic>{};
  }

  @override
  void dispose() {}
}

void main() {
  testWidgets('主机显示 GM，客机共用同一登录页且不显示 GM', (tester) async {
    tester.view.physicalSize = const Size(1000, 620);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final hostClient = FakeCoreClient(host: true);
    final host = LauncherController(client: hostClient);
    await tester.pumpWidget(LauncherPreview(controller: host));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('page-switch-GM工作台')), findsOneWidget);
    expect(find.byKey(const Key('primary')), findsOneWidget);
    expect(
      find.descendant(
        of: find.byKey(const Key('primary')),
        matching: find.text('开始游戏'),
      ),
      findsOneWidget,
    );
    expect(find.text('账号注册'), findsOneWidget);
    expect(find.text('修改密码'), findsOneWidget);
    await tester.tap(find.byKey(const Key('page-switch-GM工作台')));
    await tester.pumpAndSettle();
    expect(hostClient.methods, contains('gmStart'));
    expect(hostClient.methods, isNot(contains('startService')));
    expect(find.text('启动服务'), findsOneWidget);

    await tester.pumpWidget(const SizedBox.shrink());
    host.dispose();

    final guestClient = FakeCoreClient(host: false);
    final guest = LauncherController(client: guestClient);
    await tester.pumpWidget(LauncherPreview(controller: guest));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('page-switch-GM工作台')), findsNothing);
    expect(find.byKey(const Key('primary')), findsOneWidget);
    expect(find.text('账号注册'), findsOneWidget);
    expect(find.text('修改密码'), findsOneWidget);

    await tester.tap(find.byKey(const Key('settings')));
    await tester.pumpAndSettle();
    expect(find.text('自动更新'), findsNothing);
    expect(find.text('检查更新'), findsNothing);
    expect(find.text('检查连接环境'), findsOneWidget);

    await tester.pumpWidget(const SizedBox.shrink());
    guest.dispose();
  });

  testWidgets('客机设置侧栏的模组开关同步框架依赖', (tester) async {
    tester.view.physicalSize = const Size(1000, 620);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final client = FakeCoreClient(host: false);
    final model = LauncherController(client: client);
    await tester.pumpWidget(LauncherPreview(controller: model));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('settings')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('mod-settings-nav')));
    await tester.pumpAndSettle();
    final framework = find.byKey(const Key('mod-host'));
    final chinese = find.byKey(const Key('mod-chinese'));
    expect(tester.widget<SwitchListTile>(chinese).value, isFalse);
    await tester.tap(chinese);
    await tester.pumpAndSettle();
    expect(tester.widget<SwitchListTile>(framework).value, isTrue);
    expect(tester.widget<SwitchListTile>(chinese).value, isTrue);
    await tester.tap(framework);
    await tester.pumpAndSettle();
    expect(tester.widget<SwitchListTile>(framework).value, isFalse);
    expect(tester.widget<SwitchListTile>(chinese).value, isFalse);

    await tester.pumpWidget(const SizedBox.shrink());
    model.dispose();
  });

  test('登录和注册都经过唯一账号 API', () async {
    final client = FakeCoreClient(host: false);
    final model = LauncherController(client: client);
    await model.initialize();
    await model.submit(false, 'guest', 'secret');
    await model.submit(true, 'new-user', 'secret');

    expect(client.methods, <String>['initialize', 'login', 'register']);
    model.dispose();
  });
}
