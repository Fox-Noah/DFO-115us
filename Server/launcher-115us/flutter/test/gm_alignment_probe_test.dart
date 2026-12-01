import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'package:dnf115us_launcher/gm_workbench.dart';
import 'package:dnf115us_launcher/launcher_controller.dart';

/// 只记录调用的核心客户端，用于验证 GM 工作台确实走了启动器的开服链。
class _RecordingClient implements CoreClient {
  final List<String> calls = <String>[];
  String failure = '';

  @override
  void Function(Map<String, dynamic>)? onState;

  @override
  Future<Map<String, dynamic>> call(
    String method, [
    Map<String, dynamic>? args,
  ]) async {
    calls.add(method);
    if (failure.isNotEmpty) {
      throw AccountFailure(failure, '', 0);
    }
    return <String, dynamic>{'ok': true};
  }

  @override
  void dispose() {}
}

void main() {
  testWidgets('gmButton matches gmControlHeight', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: Center(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.center,
              children: [
                SizedBox(
                  width: 200,
                  height: gmControlHeight,
                  child: TextField(
                    decoration: const InputDecoration(
                      isDense: true,
                      hintText: 'search',
                    ),
                  ),
                ),
                const SizedBox(width: 10),
                gmButton('搜索', () async {}),
              ],
            ),
          ),
        ),
      ),
    );

    final field = find.byType(TextField);
    final button = find.byType(FilledButton);
    expect(field, findsOneWidget);
    expect(button, findsOneWidget);
    expect(tester.getSize(field).height, gmControlHeight);
    expect(tester.getSize(button).height, gmControlHeight);
  });

  testWidgets('compact dropdown stays within gmControlHeight', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: Center(
            child: Container(
              width: 150,
              height: gmControlHeight,
              padding: const EdgeInsets.symmetric(horizontal: 10),
              alignment: Alignment.centerLeft,
              decoration: BoxDecoration(border: Border.all(color: Colors.grey)),
              child: DropdownButton<String>(
                value: 'all',
                isExpanded: true,
                isDense: true,
                underline: const SizedBox.shrink(),
                icon: const Icon(Icons.expand_more, size: 15),
                items: const [
                  DropdownMenuItem<String>(
                    value: 'all',
                    child: Text('全部容器'),
                  ),
                ],
                onChanged: (_) {},
                padding: EdgeInsets.zero,
              ),
            ),
          ),
        ),
      ),
    );

    final dropdown = find.byType(DropdownButton<String>);
    expect(dropdown, findsOneWidget);
    expect(tester.getSize(dropdown).height, lessThanOrEqualTo(gmControlHeight));
  });

  test('only search field height is raised', () {
    expect(gmControlHeight, 30);
    expect(gmSearchHeight, 40);
  });

  test('GM 启动服务复用启动器开服链', () async {
    final client = _RecordingClient();
    final model = LauncherController(client: client);

    expect(await model.startService(), isTrue);
    expect(client.calls, ['startService']);
    expect(model.serviceStarting, isFalse);
    expect(model.gmError, isEmpty);

    expect(await model.restartService(), isTrue);
    expect(client.calls.last, 'restartService');
  });

  test('启动服务失败时回到 GM 页显示原因', () async {
    final client = _RecordingClient()..failure = '只有主机可以启动服务。';
    final model = LauncherController(client: client);

    expect(await model.startService(), isFalse);
    expect(model.gmError, '只有主机可以启动服务。');
    expect(model.serviceStarting, isFalse);
  });

  test('并发连接 GM 只拉起一次后台，且都等到就绪', () async {
    final client = _RecordingClient();
    final model = LauncherController(client: client)..gmAvailable = true;

    final first = model.ensureGMService();
    final second = model.ensureGMService();
    await Future<void>.delayed(Duration.zero);
    expect(client.calls.where((call) => call == 'gmStart').length, 1);

    // 核心异步拉起成功后推送状态；两个等待方都应完成，而不是立刻报「尚未就绪」。
    client.onState?.call(<String, dynamic>{
      'phase': 'ready',
      'gmPhase': 'ready',
      'gmMessage': '在线 GM 已就绪',
      'gmReady': true,
    });
    await Future.wait(<Future<void>>[first, second]);
    expect(model.gmReady, isTrue);
    expect(model.gmStarting, isFalse);
  });

  test('GM 后台启动失败时把原因抛给调用方', () async {
    final client = _RecordingClient();
    final model = LauncherController(client: client)..gmAvailable = true;

    final wait = model.ensureGMService();
    await Future<void>.delayed(Duration.zero);
    client.onState?.call(<String, dynamic>{
      'gmPhase': 'error',
      'gmMessage': '未找到 GM 后台，请重新部署启动器。',
      'gmReady': false,
    });
    await expectLater(wait, throwsA(isA<StateError>()));
    expect(model.gmError, '未找到 GM 后台，请重新部署启动器。');
    expect(model.gmStarting, isFalse);
  });
}
