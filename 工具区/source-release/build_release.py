"""Plan or write the portable source distribution without staging the client assets."""
from pathlib import Path
import argparse
import collections
import datetime
import json
import os
import re
import stat
import sys
import zipfile

PROJECT = Path(__file__).resolve().parents[2]
POLICY = json.loads((Path(__file__).with_name('policy.json')).read_text(encoding='utf-8'))
TEXT = {'.md', '.py', '.go', '.ps1', '.cmd', '.json', '.yaml', '.yml', '.toml', '.ini', '.cpp', '.h', '.c', '.txt', '.sql', '.conf', '.pem', '.key'}
TOKEN = re.compile(r'\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{30,}|glpat-[A-Za-z0-9_-]{15,}|sk-(?:proj-|or-v1-)?[A-Za-z0-9_-]{30,}|AKIA[A-Z0-9]{16})\b')
PRIVATE_KEY = re.compile(r'-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----\s+[A-Za-z0-9+/=\r\n]{64,}-----END (?:RSA |EC |OPENSSH )?PRIVATE KEY-----')
HOME = re.compile(r'(?i)[a-z]:[\\/]+Users[\\/]+[^\\/\s\x22\x27]+')

PUBLIC_AGENT = '''# 源码维护入口

先读发布说明.md；客户端补丁的正式源在补丁合集/，服务端在Server/server/work/dfo-lan/，启动器在Server/launcher-115us/，内容作者在Server/server/content/。

保留现有存档与项目配置，只改当前目标涉及的内容。源码、必要第三方依赖与静态运行样本应保留；编译缓存、个人存档、会话、日志、凭据不进入后续发布。

构建按各模块README与正式入口执行。服务端使用Server/server/Build-Server.ps1，客户端组件从补丁合集各模块构建，再按实际消费者部署。不要运行早期已不适用于当前客户端的旧字节补丁。

## 构建与验证

源码构建、文件回读和真实游戏运行分别记录。任何游戏内效果需要由使用者正常启动并确认；维护脚本不自动代替玩家进行启动或游玩。
'''


def under(relative, prefix):
    return relative == prefix or relative.startswith(prefix + '/')


def excluded(path, directory=False):
    rel = path.relative_to(PROJECT).as_posix()
    parts = path.relative_to(PROJECT).parts
    if parts[0] in POLICY['exclude_top_level']:
        return True
    if any(part in POLICY['exclude_directories'] for part in parts):
        return True
    if any(under(rel, prefix) for prefix in ['Server/server/work/dfo-lan/runtime', 'Server/server/runtime', 'Server/runtime']):
        return True  # Session state; explicit fixtures and fresh storage templates are added below.
    if len(parts) >= 3 and parts[0] == '补丁合集' and parts[2] in {'build', 'dist'}:
        return True  # Module outputs only; vendor/build contains real project inputs.
    if any(under(rel, prefix) for prefix in ['Server/launcher-115us/build', 'Server/launcher/build']):
        return True
    if any(under(rel, prefix) for prefix in POLICY['exclude_prefixes']):
        return True
    if directory:
        return False
    if path.name in POLICY['exclude_names'] or rel in POLICY['exclude_files']:
        return True
    if path.name.startswith('.env') and not path.name.endswith(('.example', '.sample', '.template')):
        return True
    if path.name in {'id_rsa', 'id_ed25519', '.pypirc', '.npmrc', 'credentials.json', 'secrets.json'} or path.suffix.lower() in {'.pfx', '.p12'}:
        return True
    if path.suffix.lower() in POLICY['exclude_extensions']:
        return True
    if parts[0] in {'Server', '补丁合集', '工具区'}:
        if path.suffix.lower() in {'.pdb', '.ilk'}:
            return True
        if path.suffix.lower() in {'.obj', '.exp'}:
            with path.open('rb') as stream:
                header = stream.read(4)
            if header[:2] in {b'\x64\x86', b'\x4c\x01', b'\x64\xaa'} or header == b'\x00\x00\xff\xff':
                return True  # Actual COFF objects; native game .obj scripts are retained.
    if path.name.endswith(('.local.json', '.sqlite3', '.sqlite3-wal', '.sqlite3-shm', '.admin-guard')):
        return True
    if any(marker in path.name for marker in ['.bak-', '.prev-', '.previous-', '.previous.']):
        return True
    if rel.startswith('Server/tools/') and path.parent == PROJECT / 'Server/tools' and path.suffix == '.zip':
        return True
    if path.suffix.lower() == '.exe' and path.parent == PROJECT / 'Server/server/work/dfo-lan':
        return True  # Rebuildable Go command outputs; the deployed bin/ programs remain.
    return False


def items():
    def linked(path):
        info = path.lstat()
        return stat.S_ISLNK(info.st_mode) or bool(getattr(info, 'st_file_attributes', 0) & 0x400)
    for current, directories, files in os.walk(PROJECT):
        base = Path(current)
        directories[:] = sorted(name for name in directories if not excluded(base / name, True)
                                  and not linked(base / name))
        for name in sorted(files):
            path = base / name
            if not excluded(path):
                yield path


def portable_text(path, raw):
    if path.suffix.lower() not in TEXT:
        return None
    encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf-8'
    try:
        text = raw.decode(encoding)
    except UnicodeError:
        try:
            encoding = 'gb18030'
            text = raw.decode(encoding)
        except UnicodeError:
            return None
    for pattern in [TOKEN, PRIVATE_KEY]:
        if pattern.search(text):
            raise RuntimeError('Potential credential in publish input (value withheld): ' + str(path.relative_to(PROJECT)))
    # These are author-machine references, not protocol values or business rules.
    text = HOME.sub('%USERPROFILE%', text)
    if path.suffix.lower() == '.md':
        text = text.replace('AGENTS.md#实施与判据', 'AGENTS.md#构建与验证')
    for prefix in [str(PROJECT) + '\\', str(PROJECT).replace('\\', '/') + '/', str(PROJECT).replace('\\', '\\\\') + '\\\\']:
        text = text.replace(prefix, '')
    text = text.replace(str(PROJECT).replace('\\', '/'), '.').replace(str(PROJECT), '.')
    return text.encode(encoding)


def overlays():
    module = 'Server/server/work/dfo-lan/runtime/'
    result = {
        'AGENTS.md': PUBLIC_AGENT.encode('utf-8'),
        'Server/server/launcher.local.json': (json.dumps({'client_dir': '../..', 'server_binary': 'work/dfo-lan/bin/wireprobe-pvf.exe', 'gateway_port': 7001}, indent=2) + '\n').encode(),
        module + 'storage/local.json': (json.dumps({'driver': 'sqlite', 'sqlite_path': 'dfolan.sqlite3', 'sqlite_busy_timeout_ms': 5000, 'max_connections': 4}, indent=2) + '\n').encode(),
        module + 'storage/local.example.json': (json.dumps({'driver': 'sqlite', 'sqlite_path': 'dfolan.sqlite3', 'sqlite_busy_timeout_ms': 5000, 'max_connections': 4}, indent=2) + '\n').encode(),
        'Server/.agents/mod-policy.json': (PROJECT / 'Server/.agents/mod-policy.json').read_bytes(),
    }
    public_roles = {
        '补丁合集/AGENTS.md': '''# 客户端补丁维护

先读项目根AGENTS与本目录README。各种客户端补丁按模块直接维护，源码、补丁定义、vendor、生成头和构建入口保留；构建输出、日志与个人状态不进入后续发布。游戏数据中的.obj脚本和vendor/build工程文件不能按编译垃圾裁掉。

EXE字节修改必须核对目标位置和原字节，记录精确before与恢复方式，不留整EXE或PVF备份。内容作者在Server/server/content/，向本合集对应模块生成头文件；运行DLL按真正加载位置部署，源码位置不代替运行位置。

当前可选mod为客户端插件框架和中文输入支持，默认关闭，通过明确清单控制顺序与依赖，不扫描加载其他目录。启动与游玩由使用者正常执行，源码构建和游戏效果分别说明。
''',
        'Server/AGENTS.md': '''# 服务端源码维护

先读项目根AGENTS与发布说明。服务端主体为server/work/dfo-lan/，启动器源码为launcher-115us/；客户端补丁在项目根补丁合集/。服务端拥有状态、事务与持久化，客户端上报为请求。

保留现有存档及共享改动；SQLite角色状态按当前消费者保留BLOB字节类型。使用server/Build-Server.ps1正式构建。源码、配置、运行依赖与会话数据分开管理；发布不包含个人数据库、日志、凭据与编译缓存。正常运行所需的Python桥、原生宿主及必要静态样本应保留。
''',
        'Server/server/AGENTS.md': '''# 服务端实现与配置

正式Go源码在work/dfo-lan/，内容作者在content/；遵循项目根AGENTS和发布说明。按当前reader、状态所有者、事务和持久化契约实现，保留现有存档；客户端补丁源码由根补丁合集维护。

通过Build-Server.ps1构建并部署到当前配置指向的正常位置。个人存档、会话和缓存不随源码包发布，必要静态样本与启动桥保持完整。修改后的实际游戏行为由使用者正常启动确认。
''',
    }
    result.update({name: text.encode('utf-8') for name, text in public_roles.items()})
    for name in POLICY['runtime_fixtures']:
        path = PROJECT / module / name
        if not path.is_file():
            raise RuntimeError('Missing runtime fixture: ' + str(path))
        result[module + name] = path.read_bytes()
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--plan', action='store_true', help='Only inspect the current file set and write the fixed plan.')
    parser.add_argument('--zip', action='store_true', help='Write the full source distribution ZIP.')
    parser.add_argument('--output', type=Path)
    parser.add_argument('--report', type=Path, default=PROJECT / '任务区/客户端补丁归位_20261101/发布清单.json')
    args = parser.parse_args()
    if args.plan and args.zip:
        parser.error('Choose --plan or --zip.')
    output = (args.output or PROJECT / '任务区/客户端补丁归位_20261101/115US-源码整合包.zip').resolve()
    if args.zip and output.exists():
        raise RuntimeError('Output already exists; choose an explicit new output or remove the old deliverable deliberately.')
    if args.zip and not output.is_relative_to(PROJECT / '任务区') and not output.is_relative_to(PROJECT / '发布产物'):
        raise RuntimeError('ZIP output must be under 任务区 or 发布产物 so it cannot include itself.')
    additions = overlays()
    missing = [name for name in POLICY['required_files'] if not (PROJECT / name).is_file()]
    if missing:
        raise RuntimeError('Required source/runtime inputs missing: ' + ', '.join(missing))
    counts = collections.Counter()
    sizes = collections.Counter()
    total = 0
    file_count = 0
    text_count = 0
    private_state_excluded = all(excluded(PROJECT / name) for name in [
        'Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3',
        'Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3-wal',
        'Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3-shm',
        'DNF_Start.log', 'delete/placeholder', '任务区/placeholder', '.agents/placeholder',
    ])
    if not private_state_excluded:
        raise RuntimeError('The publication policy would expose local state.')
    archive = None
    try:
        if args.zip:
            output.parent.mkdir(parents=True, exist_ok=True)
            archive = zipfile.ZipFile(output, 'x', zipfile.ZIP_DEFLATED, compresslevel=1, allowZip64=True)
        for path in items():
            relative = path.relative_to(PROJECT).as_posix()
            if relative in additions:
                continue
            stat = path.stat()
            raw = None
            if path.suffix.lower() in TEXT and stat.st_size <= 64 * 1024 * 1024:
                raw = portable_text(path, path.read_bytes())
                text_count += 1
            size = len(raw) if raw is not None else stat.st_size
            bucket = relative.split('/')[0]
            counts[bucket] += 1
            sizes[bucket] += size
            total += size
            file_count += 1
            if archive is not None:
                if raw is None:
                    archive.write(path, relative)
                else:
                    archive.writestr(relative, raw)
            if file_count % 50000 == 0:
                print('files=%d bytes=%d' % (file_count, total), flush=True)
        for relative, raw in additions.items():
            bucket = relative.split('/')[0]
            counts[bucket] += 1
            sizes[bucket] += len(raw)
            total += len(raw)
            file_count += 1
            if archive is not None:
                archive.writestr(relative, raw)
    finally:
        if archive is not None:
            archive.close()
    if args.zip:
        with zipfile.ZipFile(output) as finished:
            names = set(finished.namelist())
            if len(names) != file_count or any(name not in names for name in POLICY['required_files']):
                raise RuntimeError('Archive entries do not match the source distribution plan.')
            for name, raw in additions.items():
                if finished.read(name) != raw:
                    raise RuntimeError('Portable template readback differs: ' + name)
    report = {
        'format': POLICY['format'], 'zip_created': bool(args.zip), 'zip': str(output.relative_to(PROJECT)) if args.zip else None,
        'files': file_count, 'uncompressed_bytes': total, 'text_files_privacy_checked': text_count,
        'credentials_detected': False, 'personal_saves_and_sessions_excluded': private_state_excluded,
        'local_agents_excluded': True, 'public_agent_generated': True,
        'server_source_included': True, 'client_patch_source_included': True,
        'runtime_started': False,
        'areas': {name: {'files': counts[name], 'bytes': sizes[name]} for name in sorted(counts)},
        'required_inputs': POLICY['required_files'], 'portable_templates': list(additions),
    }
    args.report.parent.mkdir(parents=True, exist_ok=True)
    args.report.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps({key: report[key] for key in ['format', 'zip_created', 'files', 'uncompressed_bytes', 'text_files_privacy_checked', 'credentials_detected', 'personal_saves_and_sessions_excluded']}, ensure_ascii=False), flush=True)


if __name__ == '__main__':
    main()
