import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:dnf115us_launcher/main.dart';

class FakeCoreClient extends CoreClient {
  FakeCoreClient({required this.host});

  final bool host;
  final methods = <String>[];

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

    expect(find.byKey(const Key('gm-tool')), findsOneWidget);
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
    final gmFlex = tester.widget<Expanded>(
      find
          .ancestor(
            of: find.byKey(const Key('gm-tool')),
            matching: find.byType(Expanded),
          )
          .first,
    );
    final gameFlex = tester.widget<Expanded>(
      find
          .ancestor(
            of: find.byKey(const Key('primary')),
            matching: find.byType(Expanded),
          )
          .first,
    );
    expect(gmFlex.flex, 2);
    expect(gameFlex.flex, 3);
    expect(
      tester.getCenter(find.byKey(const Key('gm-tool'))).dx,
      lessThan(tester.getCenter(find.byKey(const Key('primary'))).dx),
    );

    await tester.pumpWidget(const SizedBox.shrink());
    host.dispose();

    final guestClient = FakeCoreClient(host: false);
    final guest = LauncherController(client: guestClient);
    await tester.pumpWidget(LauncherPreview(controller: guest));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('gm-tool')), findsNothing);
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
