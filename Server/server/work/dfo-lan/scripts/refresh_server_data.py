"""Stream a refresh from the running gateway owned by this Server package."""
import argparse
import json
import pathlib
import sys
import urllib.error
import urllib.parse
import urllib.request

sys.stdout.reconfigure(encoding='utf-8')

from launch_local import _process_image

MODULE = pathlib.Path(__file__).resolve().parent.parent


def refresh(args):
    metadata = json.loads((MODULE / 'runtime' / 'equipment-refresh.json').read_text(encoding='utf-8-sig'))
    expected = pathlib.Path(args.server_binary).resolve()
    actual = _process_image(int(metadata['pid']))
    recorded = pathlib.Path(metadata['executable']).resolve()
    if actual is None or actual != expected or recorded != expected:
        raise RuntimeError('装备更新端点不属于当前配置的服务端；请通过启动器重新启动环境。')
    endpoint = metadata['endpoint']
    url = urllib.parse.urlsplit(endpoint)
    if url.scheme != 'http' or url.hostname != '127.0.0.1' or not url.port or url.path != '/data/refresh':
        raise RuntimeError('当前服务端的更新地址无效。')
    # The gateway keeps the open save and all live role state. This request only
    # replaces its current equipment view, using its normal client PVF binding.
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    request = urllib.request.Request(endpoint, data=b'', method='POST')
    request.add_header('Accept', 'application/x-ndjson')
    complete = False
    with opener.open(request, timeout=600) as response:
        for raw in response:
            message = json.loads(raw.decode('utf-8'))
            kind = message.get('kind')
            if kind not in ('progress', 'complete', 'error'):
                raise RuntimeError('当前服务端返回未知更新结果。')
            print(json.dumps(message, ensure_ascii=False), flush=True)
            if kind == 'error':
                return 1
            if kind == 'complete':
                if not isinstance(message.get('result'), dict):
                    raise RuntimeError('装备更新没有返回实际统计。')
                complete = True
    if not complete:
        raise RuntimeError('服务端连接结束，但装备更新尚未完成。')
    return 0


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--storage-config', required=True)
    parser.add_argument('--client-dir', required=True)
    parser.add_argument('--server-binary', required=True)
    args = parser.parse_args()
    try:
        return refresh(args)
    except (OSError, ValueError, KeyError, RuntimeError, urllib.error.URLError) as exc:
        print(json.dumps({'kind': 'error', 'error': str(exc)}, ensure_ascii=False), flush=True)
        return 1


if __name__ == '__main__':
    sys.exit(main())
