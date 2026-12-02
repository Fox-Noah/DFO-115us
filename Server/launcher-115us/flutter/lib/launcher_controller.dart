import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';

enum UpdatePhase { ready, checking, loggingIn, resetting, error }

class AccountFailure implements Exception {
  AccountFailure(this.message, this.code, this.retryAfter);
  final String message, code;
  final int retryAfter;
  @override
  String toString() => message;
}

abstract class CoreClient {
  void Function(Map<String, dynamic>)? onState;
  Future<Map<String, dynamic>> call(
    String method, [
    Map<String, dynamic>? args,
  ]);
  void dispose();
}

/// Only an owned child's standard streams carry account requests. No localhost
/// listener, shell interpolation, credential arguments or credential logging.
class ProcessCoreClient extends CoreClient {
  Process? _process;
  Future<void>? _starting;
  int _sequence = 0;
  final _pending = <int, Completer<Map<String, dynamic>>>{};
  bool _disposed = false;
  Future<void> _start() => _starting ??= _launch();
  Future<void> _launch() async {
    final uiDirectory = File(Platform.resolvedExecutable).parent.path;
    final directory = Directory(uiDirectory).parent.path;
    final executable = '$directory${Platform.pathSeparator}DNF_Start.exe';
    if (!await File(executable).exists()) {
      throw StateError('缺少 115US 登录器核心，请从客户端目录启动 DNF_Start.exe。');
    }
    final process = await Process.start(executable, const [
      '--core-stdio',
    ], workingDirectory: directory);
    if (_disposed) {
      process.kill();
      throw StateError('登录器已关闭。');
    }
    _process = process;
    process.stdout
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .listen((line) {
          try {
            final reply = jsonDecode(line) as Map<String, dynamic>;
            final state = reply['state'];
            if (state is Map<String, dynamic>) onState?.call(state);
            final completer = _pending.remove(reply['id']);
            if (completer == null) return;
            if (reply['ok'] == true) {
              completer.complete(reply);
            } else {
              completer.completeError(
                AccountFailure(
                  reply['error'] as String? ?? '操作未完成。',
                  reply['errorCode'] as String? ?? '',
                  (reply['retryAfter'] as num?)?.toInt() ?? 0,
                ),
              );
            }
          } catch (_) {
            _failPending('核心通信中断，请重新打开登录器。');
          }
        }, onError: (_) => _failPending('核心通信中断。'));
    // Drain diagnostic output, but never persist it or expose paths/credentials.
    process.stderr.drain<void>();
    unawaited(
      process.exitCode.then((_) {
        _failPending('登录器核心已退出；请确认没有重复运行后重新打开。');
      }),
    );
  }

  void _failPending(String message) {
    for (final pending in _pending.values) {
      if (!pending.isCompleted) pending.completeError(StateError(message));
    }
    _pending.clear();
  }

  @override
  Future<Map<String, dynamic>> call(
    String method, [
    Map<String, dynamic>? args,
  ]) async {
    await _start();
    if (_disposed) throw StateError('登录器已关闭。');
    final id = ++_sequence;
    final response = Completer<Map<String, dynamic>>();
    _pending[id] = response;
    _process!.stdin.writeln(
      jsonEncode({'id': id, 'method': method, 'args': args ?? {}}),
    );
    await _process!.stdin.flush();
    return response.future;
  }

  @override
  void dispose() {
    _disposed = true;
    // EOF asks the host to cancel downloads and finish any atomic file commit.
    // Do not kill a helper that may be restoring a transaction.
    _process?.stdin.close();
    _failPending('登录器已关闭。');
  }
}

class LauncherController extends ChangeNotifier {
  LauncherController({CoreClient? client})
    : client = client ?? ProcessCoreClient() {
    this.client.onState = _receive;
  }
  final CoreClient client;
  UpdatePhase phase = UpdatePhase.ready;
  bool reducedEffects = false, canLogin = false, connected = false;
  bool gmAvailable = false;
  bool gmReady = false, gmStarting = false;
  /// GM 工作台的「启动服务 / 重启服务」正在跑启动器的开服链。
  bool serviceStarting = false;
  /// 服务端是否在线（与「客户端是否在跑」无关，GM 工作台靠它判断能不能连）。
  bool serviceReady = false;
  /// GM 后台阶段：idle / starting / ready / error，来自核心 state 推送。
  String gmPhase = 'idle', gmMessage = '';
  String gmError = '';
  Completer<void>? _gmWait;
  Timer? _gmTimer;
  double progress = 0; // 服务启动真实进度 0..1，来自核心上报的百分比
  String message = '正在连接登录器核心…', version = '';
  String launcherVersion = '';
  String clientVersion = '';
  bool antiCheatEnabled = false;
  static const antiCheatDisclosureVersion = 1;
  int antiCheatConsentVersion = 0;
  bool get needsAntiCheatConsent =>
      antiCheatEnabled && antiCheatConsentVersion != antiCheatDisclosureVersion;
  bool qqBindingEnabled = false;
  bool requireQQBinding = false;
  final _accountCooldowns = <String, DateTime>{};
  int accountCooldown(String account) {
    final remaining =
        _accountCooldowns[account.trim().toLowerCase()]
            ?.difference(DateTime.now())
            .inSeconds ??
        0;
    return remaining > 0 ? remaining : 0;
  }

  Future<Map<String, dynamic>> _accountCall(
    String method,
    String account,
    String password, [
    String newPassword = '',
  ]) async {
    final remaining = accountCooldown(account);
    if (remaining > 0) {
      throw AccountFailure(
        '请等待 $remaining 秒后重试',
        'account_cooldown',
        remaining,
      );
    }
    try {
      return await client.call(method, {
        'account': account.trim(),
        'password': password,
        'newPassword': newPassword,
      });
    } on AccountFailure catch (error) {
      if (error.retryAfter > 0) {
        _accountCooldowns[account.trim().toLowerCase()] = DateTime.now().add(
          Duration(seconds: error.retryAfter),
        );
      }
      if (error.code == 'qq_binding_required') requireQQBinding = true;
      if (!_disposed) notifyListeners();
      rethrow;
    }
  }

  Future<Map<String, dynamic>> accountSecurity(
    bool changing,
    String account,
    String password,
    String next,
  ) async {
    final reply = await _accountCall(
      changing ? 'changePassword' : 'bindingCode',
      account,
      password,
      next,
    );
    return Map<String, dynamic>.from(reply['accountResult'] as Map? ?? {});
  }

  String clientDirectory = '', account = '';
  bool rememberAccount = true, rememberPassword = false;
  bool diagnosticsEnabled = false, diagnosticBusy = false;
  int diagnosticConsentVersion = 0;
  String diagnosticType = 'auto';
  Map<String, dynamic> diagnostics = const {};
  String diagnosticError = '';

  List<Map<String, dynamic>> news = [];
  bool _disposed = false, resettingConfiguration = false;
  bool get busy =>
      resettingConfiguration ||
      {
        UpdatePhase.checking,
        UpdatePhase.loggingIn,
        UpdatePhase.resetting,
      }.contains(phase);
  String get status => switch (phase) {
    UpdatePhase.checking => message.isNotEmpty ? message : '正在启动服务',
    UpdatePhase.loggingIn => '正在进入游戏',
    UpdatePhase.resetting => '正在重置本机配置',
    UpdatePhase.error => '操作未完成',
    UpdatePhase.ready => canLogin ? '连接已就绪' : '准备就绪',
  };
  void _receive(Map<String, dynamic> state) {
    if (_disposed) return;    qqBindingEnabled = state["qqBindingEnabled"] == true;
    requireQQBinding = state["requireQQBinding"] == true;
    phase = switch (state['phase']) {
      'checking' => UpdatePhase.checking,
      'logging-in' => UpdatePhase.loggingIn,
      'resetting' => UpdatePhase.resetting,
      'error' => UpdatePhase.error,
      _ => UpdatePhase.ready,
    };
    canLogin = state['canLogin'] == true;
    final rawProgress = state['progress'];
    progress = rawProgress is num
        ? (rawProgress.clamp(0, 100) / 100.0)
        : 0;
    message = state['message'] as String? ?? '';
    version = state['version'] as String? ?? '';
    launcherVersion = state['launcherVersion'] as String? ?? '';
    clientVersion = state['clientVersion'] as String? ?? '';
    antiCheatEnabled = state['antiCheatEnabled'] == true;
    news = (state['news'] as List? ?? []).cast<Map<String, dynamic>>();
    final prefs = state['preferences'] as Map<String, dynamic>? ?? {};
    antiCheatConsentVersion = prefs['antiCheatConsentVersion'] as int? ?? 0;
    clientDirectory = prefs['clientDirectory'] as String? ?? '';
    account = prefs['account'] as String? ?? '';
    rememberAccount = prefs['rememberAccount'] != false;
    rememberPassword = prefs['rememberPassword'] == true;
    reducedEffects = prefs['reducedEffects'] == true;
    final diagnosticPrefs = prefs['diagnostics'] as Map<String, dynamic>? ?? {};
    diagnosticsEnabled = diagnosticPrefs['enabled'] == true;
    diagnosticConsentVersion = diagnosticPrefs['consentVersion'] as int? ?? 0;
    diagnosticType = diagnosticPrefs['problemType'] as String? ?? 'auto';
    diagnostics = state['diagnostics'] as Map<String, dynamic>? ?? const {};

    connected = true;
    gmAvailable = state['gmAvailable'] == true;
    serviceReady = state['serviceReady'] == true;
    gmPhase = state['gmPhase'] as String? ?? 'idle';
    gmMessage = state['gmMessage'] as String? ?? '';
    gmReady = state['gmReady'] == true;
    if (gmPhase == 'starting') {
      gmStarting = true;
    } else if (gmPhase == 'ready') {
      _finishGM(null, notify: false);
    } else if (gmPhase == 'error') {
      _finishGM(StateError(gmMessage.isEmpty ? 'GM 后台未能启动。' : gmMessage), notify: false);
    } else if (_gmWait == null) {
      // core 每 400ms 推一次 state；还在等后台就绪时不能让 idle 把状态打回 false，
      // 否则状态栏闪烁、防重入守卫失效，「启动服务」按钮也会被卡住。
      gmStarting = false;
    }
    notifyListeners();
  }

  Future<void> initialize() async {
    await client.call('initialize');
  }

  Future<void> _background(String method) async {
    try {
      await client.call(method);
    } catch (error) {
      if (!_disposed) {
        message = error.toString().replaceFirst('Bad state: ', '');
        phase = UpdatePhase.error;
        notifyListeners();
      }
    }
  }

  Future<bool> checkEnvironment() async {
    if (busy || !connected) return false;
    try {
      await _background('check');
      return false;
    } catch (error) {
      if (!_disposed) {
        message = error.toString().replaceFirst('Bad state: ', '');
        phase = UpdatePhase.error;
        notifyListeners();
      }
      return false;
    }
  }

  Future<void> save({
    String? directory,
    String? remembered,
    bool? remember,
    bool? effects,
    bool? diagnosticEnabled,
    int? diagnosticConsent,
    int? antiCheatConsent,
    String? problemType,
    bool? rememberPassword,
  }) async {
    await client.call('preferences', {
      'clientDirectory': directory ?? clientDirectory,
      'account': remembered ?? account,
      'rememberAccount': remember ?? rememberAccount,
      'rememberPassword': rememberPassword ?? this.rememberPassword,
      'reducedEffects': effects ?? reducedEffects,
      'antiCheatConsentVersion': antiCheatConsent ?? antiCheatConsentVersion,
      'diagnostics': {
        'enabled': diagnosticEnabled ?? diagnosticsEnabled,
        'consentVersion': diagnosticConsent ?? diagnosticConsentVersion,
        'problemType': problemType ?? diagnosticType,
      },
    });
  }

  /// Reads the password saved for this account on this Windows user. Empty when
  /// the user did not opt in, the account changed, or the vault entry is stale.
  Future<String> savedPassword(String account) async {
    if (!rememberPassword || account.trim().isEmpty) return '';
    final reply = await client.call('savedPassword', {
      'account': account.trim(),
    });
    return reply['savedPassword'] as String? ?? '';
  }

  void preferences({bool? effects}) {
    unawaited(
      save(effects: effects).catchError((Object error) {
        if (!_disposed) {
          message = error.toString().replaceFirst('Bad state: ', '');
          notifyListeners();
        }
      }),
    );
  }

  Future<Map<String, dynamic>?> diagnosticAction(
    String method, [
    Map<String, dynamic>? arguments,
  ]) async {
    if (diagnosticBusy) return null;
    diagnosticBusy = true;
    diagnosticError = '';
    notifyListeners();
    try {
      return await client.call(method, arguments);
    } catch (error) {
      diagnosticError = error.toString().replaceFirst('Bad state: ', '');
      return null;
    } finally {
      diagnosticBusy = false;
      if (!_disposed) notifyListeners();
    }
  }

  Future<void> diagnosticPreferences({
    bool? enabled,
    String? type,
    int? consent,
  }) async {
    if (diagnosticBusy) return;
    diagnosticBusy = true;
    diagnosticError = '';
    notifyListeners();
    try {
      await save(
        diagnosticEnabled: enabled,
        problemType: type,
        diagnosticConsent: consent,
      );
    } catch (error) {
      diagnosticError = error.toString().replaceFirst('Bad state: ', '');
    } finally {
      diagnosticBusy = false;
      if (!_disposed) notifyListeners();
    }
  }

  Future<void> submit(bool register, String account, String password) async {
    await _accountCall(register ? 'register' : 'login', account, password);
  }

  /// 确保 GM 后台可用：同一个启动过程只跑一次，重复调用共享同一个 Future。
  ///
  /// 核心拉起后台是异步的（首次读 PVF 物品目录约一分钟），这里靠 state 推送的
  /// gmPhase 完成等待；以前是「正在启动就直接返回」，调用方会立刻误报
  /// 「GM 后台尚未就绪」，这是「一进 GM 就说连不上」的根因。
  Future<void> ensureGMService() {
    if (gmReady) return Future<void>.value();
    final inflight = _gmWait;
    if (inflight != null) return inflight.future;
    if (!gmAvailable) {
      gmError = 'GM 只在主机可用，请确认启动器组件完整。';
      notifyListeners();
      return Future<void>.error(StateError(gmError));
    }
    final wait = Completer<void>();
    _gmWait = wait;
    gmStarting = true;
    gmError = '';
    notifyListeners();
    _gmTimer?.cancel();
    _gmTimer = Timer(const Duration(minutes: 4), () {
      _finishGM(StateError('GM 数据准备超时，请重新连接 GM。'));
    });
    client
        .call('gmStart')
        .then((reply) {
          if (reply['gmReady'] == true || reply['ready'] == true) {
            _finishGM(null);
          }
        })
        .catchError((Object error) => _finishGM(error));
    return wait.future;
  }

  void _finishGM(Object? error, {bool notify = true}) {
    _gmTimer?.cancel();
    _gmTimer = null;
    final wait = _gmWait;
    _gmWait = null;
    gmStarting = false;
    if (error == null) {
      gmReady = true;
      gmError = '';
    } else {
      // 后台没起来 / 已失联时必须清掉假就绪，否则 gmApi 会跳过 ensureGMService，
      // 直接拿死连接请求，永远报「请先连接 GM 后台」。
      gmReady = false;
      gmError = error is AccountFailure
          ? error.message
          : error.toString().replaceFirst('Bad state: ', '');
    }
    if (wait != null && !wait.isCompleted) {
      if (error == null) {
        wait.complete();
      } else {
        wait.completeError(StateError(gmError));
      }
    }
    if (notify && !_disposed) notifyListeners();
  }

  Future<void> stopGMService() async {
    if (!gmReady && !gmStarting) return;
    try {
      await client.call('gmStop');
    } catch (_) {}
    gmReady = false;
    gmStarting = false;
    gmPhase = 'idle';
    if (_gmWait != null) _finishGM(StateError('GM 后台已停止。'));
    if (!_disposed) notifyListeners();
  }

  /// 复用「开始游戏」的开服链：只把服务端拉起来，不登录、不启动客户端。
  /// 阶段与百分比由核心的 monitorReadiness 持续上报到 phase / message / progress。
  Future<bool> startService({bool restart = false}) =>
      _changeService(restart ? 'restartService' : 'startService');

  Future<bool> stopService() => _changeService('stopService');

  Future<bool> _changeService(String method) async {
    if (serviceStarting) return false;
    serviceStarting = true;
    gmError = '';
    notifyListeners();
    try {
      await client.call(method);
      return true;
    } on AccountFailure catch (error) {
      gmError = error.message;
      return false;
    } catch (error) {
      gmError = error.toString().replaceFirst('Bad state: ', '');
      return false;
    } finally {
      serviceStarting = false;
      if (!_disposed) notifyListeners();
    }
  }

  Future<bool> restartService() => startService(restart: true);

  Future<Map<String, dynamic>> gmApi(
    String path, {
    String method = 'GET',
    Map<String, dynamic>? query,
    Map<String, dynamic>? body,
  }) async {
    if (!gmReady) await ensureGMService();
    if (!gmReady) {
      throw StateError(gmError.isEmpty ? 'GM 数据还没准备好，请稍等片刻再试。' : gmError);
    }
    final reply = await client.call('gm', {
      'path': path,
      'method': method,
      'query': query ?? <String, dynamic>{},
      'body': body ?? <String, dynamic>{},
    });
    final result = reply['result'];
    if (result is Map<String, dynamic>) return result;
    if (result is Map) return Map<String, dynamic>.from(result);
    return <String, dynamic>{'value': result};
  }

  Future<Map<String, dynamic>> resetGameConfiguration() async {
    if (busy) throw StateError('当前操作完成后再重置游戏配置。');
    resettingConfiguration = true;
    notifyListeners();
    try {
      final result = await client.call('resetGameConfiguration', {
        'confirmed': true,
      });
      return result['configurationReset'] as Map<String, dynamic>;
    } finally {
      resettingConfiguration = false;
      if (!_disposed) notifyListeners();
    }
  }

  @override
  void dispose() {
    _disposed = true;
    client.dispose();
    super.dispose();
  }
}
