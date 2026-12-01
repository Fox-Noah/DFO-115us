"""The local GUI client session uses the upstream native host and keeps its gateway."""
import json
import os
import pathlib
import subprocess
import sys


def main():
    tools = pathlib.Path(__file__).resolve().parent
    module = tools.parent / 'dfo-lan'
    out = pathlib.Path(sys.argv[1]).resolve()
    if len(sys.argv) < 3 or sys.argv[2] != 'interactive':
        raise RuntimeError('This helper requires an explicit interactive client session.')
    client = pathlib.Path(os.environ['DFO_CLIENT_DIR']).resolve()
    native = pathlib.Path(os.environ.get('DFO_NATIVE_LAUNCHER', module / 'bin' / 'dfolauncher.exe'))
    account = os.environ.get('DFO_ACCOUNT', 'probe')
    run_file = out / 'run.json'
    # 网关端口：优先本次会话的 run.json（dfolauncher 写入的 server-only 记录），
    # 其次启动器传入的 DFO_GATEWAY_PORT，最后回退默认 7001（旧版会话没有该键）。
    gateway_port = 0
    try:
        if run_file.is_file():
            gateway_port = int(json.loads(run_file.read_text(encoding='utf-8')).get('gateway_port') or 0)
    except (OSError, ValueError):
        gateway_port = 0
    if gateway_port <= 0:
        try:
            gateway_port = int(os.environ.get('DFO_GATEWAY_PORT') or 0)
        except ValueError:
            gateway_port = 0
    if gateway_port <= 0:
        gateway_port = 7001
    payload = '3?127.0.0.1?%d?%s?00000000000000000000000000000000?0?0?30?0?0?0' % (gateway_port, account)
    flags = getattr(subprocess, 'CREATE_NO_WINDOW', 0)
    host = subprocess.Popen([str(native), '--host-client', str(client), str(out / 'client.log'),
                             '55', 'interactive-ui', str(out / 'breakpoints.txt'), payload],
                            stdin=subprocess.DEVNULL, creationflags=flags)
    state = json.loads(run_file.read_text(encoding='utf-8'))
    state['probe_pid'] = host.pid
    run_file.write_text(json.dumps(state), encoding='utf-8')
    watcher = tools / 'session_watch.py'
    if watcher.is_file():
        with (out / 'session-watch.out').open('ab') as stdout, (out / 'session-watch.err').open('ab') as stderr:
            subprocess.Popen([sys.executable, str(watcher), str(out)], stdout=stdout, stderr=stderr,
                             stdin=subprocess.DEVNULL, creationflags=flags)
    code = host.wait()
    (out / 'probe.json').write_text(json.dumps({'probe_pid': host.pid, 'probe_returncode': code,
                                             'client_dir': str(client), 'payload': payload}), encoding='utf-8')
    from client_crash_log import record_client_exit
    record_client_exit(client, out, code)
    return code


if __name__ == '__main__':
    try:
        sys.exit(main())
    except Exception as exc:
        print('ERROR:', exc, file=sys.stderr)
        sys.exit(1)
