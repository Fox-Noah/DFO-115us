"""Create a portable, editable release folder without copying personal saves."""
from pathlib import Path
import argparse
import collections
import datetime
import json
import os
import posixpath
import re
import shutil
import sqlite3
import time

import build_release as base

PROJECT = base.PROJECT
WORKSPACE = PROJECT.parent
HOST_SKILLS = Path.home() / '.codex/skills'
DOC_TYPES = {'.md', '.txt', '.json', '.csv', '.py', '.pdf', '.equ', '.stk', '.skl', '.tbl'}
TEXT_TYPES = base.TEXT | {'.cs', '.csproj', '.props', '.targets', '.bat', '.xml', '.rst', '.sh', '.example'}
GENERAL_SKILLS = [
    'agent-execution-protocol', 'ai-task-cleanup', 'code-modification',
    'compile-env', 'design-manual', 'git-workflow', 'knowledge-management',
    'project-atlas', 'task-packaging', 'technical-writing', 'ui-motion-art',
    'workflow-design',
]
DNF_SKILLS = [
    'dnf-build-deploy', 'dnf-client-evidence', 'dnf-equipment-text-style',
    'dnf-forge', 'dnf-loot-pool-curation', 'dnf-pvf-operations',
    'dnf-resource-operations', 'dnf-runtime-control', 'dnf-ui-modification',
    'dnf115-git-workflow', 'dnf115-local-modification', 'dnf115-server-repair',
]

PUBLIC_README = '''# 115US 可修改源码整合包

这是可直接试运行、也可继续修改的客户端与服务端目录。确认试运行结果后，可以直接将整个文件夹压缩为 ZIP。发布准备没有启动游戏或服务端，也没有执行程序测试。

## 试运行

使用本目录的 `DNF_Start.exe` 正常启动。服务端与客户端路径都在本目录内，默认使用随包的空 SQLite 数据库；没有作者账号、角色、背包、邮件或历史进度。数据库在 `Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3`，保留表结构及必要的数据库迁移记录，玩家数据表均无记录。迁移记录只说明哪些结构升级已完成，不含玩家存档，不能一并清空。首次启动按现有服务端流程创建账号及初始状态。

## 继续修改

- 服务端 Go 源码：`Server/server/work/dfo-lan/`；正式构建入口：`Server/server/Build-Server.ps1`。
- 启动器源码：`Server/launcher-115us/`；客户端 DLL、字节补丁、字体和资源制作源：[补丁合集](补丁合集/README.md)。第三方依赖与许可证保留在所属模块。
- 内容作者、生成器与设计配置：`Server/server/content/`；先查[改版维护导航](知识区/18_改版维护导航.md)，再读对应模块 README。
- 修改方法和专业 SKILL：[方法入口](.agents/AGENTS.md)、[技能索引](.agents/skills/README.md)；项目当前规则、数值、历史裁定和待验事项见[知识索引](知识区/00_索引.md)，跨模块机制与教程见[通用知识区](通用知识区/知识库索引.md)。历史记录中的外部参照客户端、任务证据和作者工具安装位置不随包。
- 服务端离线 CLI：`Server/server/work/dfo-lan/bin/dfo-tool.exe`。从其源码根运行 `bin/dfo-tool.exe help` 查看命令；它支持 PVF 查询和服务端维护，不能替代 PVF 写回工具。
- PVF 查询、定向导出与写回 CLI：[工具说明](工具区/pvf-cli/README.md)。运行文件和对应核心源码均随包；框架依赖版本需要 .NET 10，重编译需要 .NET 10 SDK。

本包不含根 `script/` 明文解包区。运行数据是根 `Script.pvf` 与 `sk.dat`；按目标条目使用 CLI 查询、定向导出、修改并写回，不需要先全量解包。旧文档中“先读 script”的要求只适用于拥有该本地制作树的工作区；本包按这一说明操作。不要导出整个 PVF 或一级根目录。部分既有内容生成器以 `script/` 为输入，使用前只准备它实际涉及的条目，并完成相应写回；不要假定空数据库或缺少制作树会自动重放全部改版。

构建 Go 服务端需 Go 1.26 或项目兼容版本；客户端组件按模块说明准备 Visual Studio C++ Build Tools。便携 Python 随包提供；Go 模块按 `go.mod`/`go.sum` 获取，编译缓存及作者本机工具安装不随包。构建、部署与用户实际游玩结果分别记录；本包不代表已通过新的实机验收。

发布目录不包含个人数据库原件、WAL/SHM、日志、会话、凭据、Git 元数据、编译缓存与任务临时目录。运行 DLL、客户端资源、原生启动器、Python 启动桥和必要静态协议样本均保留。可选客户端插件默认关闭，服务端 mod 总开关保持关闭。
'''

PUBLIC_AGENT = base.PUBLIC_AGENT + '''
## 发布目录的操作约定

本目录是独立发布副本，先读发布说明.md，再按知识区/18_改版维护导航.md定位作者、生成器和消费者。方法与专业SKILL位于.agents/skills/，共享机制位于通用知识区/，不依赖作者机器的用户目录。不要自动初始化Git、拉取上游或覆盖当前源码。

发布包没有根script解包树。数据分析使用随包PVF CLI的全局搜索与定向条目读取；修改只导出当前实际需要的条目，写回现役Script.pvf，禁止整包或一级根目录全量导出。旧文档的本机路径和“先读script”规则按发布说明调整；当前目标与使用者明确指令优先。

保护使用者自己的数据库；本次空库仅属于首次发布初始化，不是每次启动或更新都清空。修改期间动态维护知识区所属正文与维护索引，正式源码仍归所属模块。

不自行启动客户端或服务端作测试、验收或就绪确认；由使用者正常启动。程序检查遵循随包code-modification技能的工程交付约定，不例行执行测试、vet或lint。构建部署、文件回读、实际游戏行为分别说明。
'''


def walk_files(root, skip=()):
    excluded = set(base.POLICY['exclude_directories']) | set(skip)
    for current, dirs, names in os.walk(root, followlinks=False):
        folder = Path(current)
        dirs[:] = sorted(n for n in dirs if n not in excluded and not (folder / n).is_symlink())
        for name in sorted(names):
            p = folder / name
            if not p.is_symlink():
                yield p


def release_files():
    result = {}
    for path in base.items():
        relative = path.relative_to(PROJECT).as_posix()
        if path.name.endswith(('~', '.db', '.db-wal', '.db-shm', '.sqlite', '.sqlite-wal', '.sqlite-shm')):
            continue
        result[relative] = path
    for origin, target in [(PROJECT / '知识区', '知识区'), (WORKSPACE / '通用知识区', '通用知识区')]:
        for path in walk_files(origin, {'backup-in-service-20261011', 'work', 'output', 'inputs', 'before', 'after'}):
            # Project history contributes prose, not captured player state or
            # old source/output trees embedded in evidence archives.
            allowed = {'.md'} if target == '知识区' else DOC_TYPES
            if path.suffix.lower() in allowed and path.stat().st_size < 32 * 1024 * 1024:
                result[target + '/' + path.relative_to(origin).as_posix()] = path
    for name in GENERAL_SKILLS + DNF_SKILLS:
        candidates = [PROJECT / '.agents/skills' / name, WORKSPACE / '.agents/skills' / name, HOST_SKILLS / name]
        origin = next((p.resolve() for p in candidates if (p / 'SKILL.md').is_file()), None)
        if origin is None:
            raise RuntimeError('Required skill unavailable: ' + name)
        for path in walk_files(origin, {'tests', 'test', 'out', 'build', 'dist'}):
            if path.suffix.lower() not in {'.pyc', '.log', '.zip', '.exe', '.dll', '.pdb'}:
                result['.agents/skills/' + name + '/' + path.relative_to(origin).as_posix()] = path
    result['.agents/workflows.md'] = PROJECT / '.agents/workflows.md'
    pvf = WORKSPACE / 'pvfUtility'
    for name in ['Pvf110.Cli.exe', 'Pvf110.Cli.dll', 'Pvf110.Core.dll', 'Pvf110.Cli.deps.json', 'Pvf110.Cli.runtimeconfig.json']:
        result['工具区/pvf-cli/' + name] = pvf / 'cli/Pvf110.Cli/bin/Release/net10.0' / name
    for folder in ['cli/Pvf110.Cli', 'SourceLibraries/Pvf110.Core']:
        origin = pvf / folder
        for path in walk_files(origin, {'bin', 'obj', 'out', '.backup'}):
            if path.suffix.lower() in {'.cs', '.csproj', '.md', '.json'} and '.bak' not in path.name:
                result['工具区/pvf-cli/source/' + path.relative_to(pvf).as_posix()] = path
    helper = 'SourceLibraries/PvfCode.Models/PvfCode/Models/Pvf/PvfAlgorithmHelper.cs'
    result['工具区/pvf-cli/source/' + helper] = pvf / helper
    return result


def portable(path, relative):
    if path.suffix.lower() not in TEXT_TYPES:
        return None
    raw = path.read_bytes()
    encoding = 'utf-8-sig' if raw.startswith(b'\xef\xbb\xbf') else 'utf-8'
    try:
        text = raw.decode(encoding)
    except UnicodeError:
        encoding = 'gb18030'
        try:
            text = raw.decode(encoding)
        except UnicodeError:
            return None
    # Embedded archive-format keys belong to the shipped PVF codec. Removing
    # them would break the editable Core source distribution.
    codec = relative == '工具区/pvf-cli/source/SourceLibraries/Pvf110.Core/Pvf110Crypto.cs'
    codec_keys = codec and len(base.PRIVATE_KEY.findall(text)) == 2 and all(
        marker in text for marker in ['private const string BuilderPrivateKeyPem', 'private const string FallbackBuilderPrivateKeyPem'])
    codec_keys = codec_keys or (
        relative == '工具区/pvf-cli/source/SourceLibraries/Pvf110.Core/Pvf110KeyMaterial.cs'
        and len(base.PRIVATE_KEY.findall(text)) == 1 and 'const string B115PrivateKeyPem' in text)
    codec_keys = codec_keys or (
        relative == '工具区/pvf-cli/source/SourceLibraries/Pvf110.Core/Pvf110Repack.cs'
        and len(base.PRIVATE_KEY.findall(text)) == 1 and 'private const string PemPrivateKey' in text)
    if base.TOKEN.search(text) or (base.PRIVATE_KEY.search(text) and not codec_keys):
        raise RuntimeError('Potential credential in publish input (value withheld): ' + relative)
    if path.suffix.lower() == '.md':
        mappings = [
            (str(Path.home() / '.codex/rules/evidence.md'), '.agents/skills/agent-execution-protocol/references/evidence.md'),
            (str(Path.home() / '.codex/AGENTS.md'), '.agents/AGENTS.md'),
            (str(Path.home() / 'Documents/AgentFramework/CORE.md'), '.agents/AGENTS.md'),
            (str(WORKSPACE / '.agents/AGENTS.md'), '.agents/AGENTS.md'),
            (str(WORKSPACE / 'AGENTS.md'), 'AGENTS.md'),
            (str(HOST_SKILLS), '.agents/skills'),
            (str(WORKSPACE / '.agents/skills'), '.agents/skills'),
            (str(PROJECT / '.agents/skills'), '.agents/skills'),
            (str(WORKSPACE / '通用知识区'), '通用知识区'),
            (str(WORKSPACE / 'pvfUtility/cli/Pvf110.Cli/bin/Release/net10.0'), '工具区/pvf-cli'),
            (str(PROJECT), ''),
        ]
        def fix_link(match):
            value = match.group(1).replace('\\', '/')
            if not re.match(r'^[a-zA-Z]+:', value) and not value.startswith(('#', '//')):
                local, separator, anchor = value.partition('#')
                value = os.path.abspath(path.parent / local).replace('\\', '/') + (separator + anchor if separator else '')
            for source, target in mappings:
                source = source.replace('\\', '/')
                if value.lower() == source.lower() or value.lower().startswith(source.lower() + '/'):
                    public = (target + value[len(source):]).lstrip('/')
                    return '](' + posixpath.relpath(public or '.', posixpath.dirname(relative) or '.') + ')'
            if value.startswith('../../通用知识区/') and relative.startswith('知识区/'):
                public = '通用知识区/' + value.split('../../通用知识区/', 1)[1]
                return '](' + posixpath.relpath(public, posixpath.dirname(relative)) + ')'
            if value.startswith('../../.agents/skills/') and relative.startswith('知识区/'):
                public = '.agents/skills/' + value.split('../../.agents/skills/', 1)[1]
                return '](' + posixpath.relpath(public, posixpath.dirname(relative)) + ')'
            return match.group(0)
        text = re.sub(r'\]\(([^)]+)\)', fix_link, text)
    for source, target in [
        (str(PROJECT), '.'),
        (str(HOST_SKILLS), '.agents/skills'),
        (str(WORKSPACE / '.agents/skills'), '.agents/skills'),
        (str(WORKSPACE / '通用知识区'), '通用知识区'),
        (str(WORKSPACE / 'pvfUtility/cli/Pvf110.Cli/bin/Release/net10.0'), '工具区/pvf-cli'),
    ]:
        for spelling in [source.replace('\\', '\\\\'), source.replace('\\', '/'), source]:
            text = text.replace(spelling, target)
    text = base.HOME.sub('%USERPROFILE%', text)
    return text.encode(encoding)


def fresh_database(target):
    # Schema and its migration ledger are one structural state. Preserve only
    # migration names/checksums; author timestamps, player rows, pages and WAL
    # are never copied.
    source = PROJECT / 'Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3'
    with sqlite3.connect(source.as_uri() + '?mode=ro', uri=True) as db:
        db.execute('PRAGMA query_only=ON')
        db.execute('BEGIN')
        schema = db.execute("SELECT type,name,sql FROM sqlite_master WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%' ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'index' THEN 1 WHEN 'view' THEN 2 ELSE 3 END, name").fetchall()
        migrations = db.execute('SELECT name,checksum FROM storage_migrations ORDER BY name').fetchall()
        version = db.execute('PRAGMA user_version').fetchone()[0]
        application_id = db.execute('PRAGMA application_id').fetchone()[0]
    if not migrations:
        raise RuntimeError('Source schema has no migration ledger; refusing an inconsistent empty save')
    with target.open('xb'):
        pass
    with sqlite3.connect(target) as db:
        for _, _, statement in schema:
            db.execute(statement)
        db.executemany('INSERT INTO storage_migrations(name,checksum) VALUES(?,?)', migrations)
        db.execute('PRAGMA user_version=' + str(version))
        db.execute('PRAGMA application_id=' + str(application_id))
        db.commit()
        tables = [name for kind, name, _ in schema if kind == 'table']
        rows = {name: db.execute('SELECT COUNT(*) FROM "' + name.replace('"', '""') + '"').fetchone()[0] for name in tables if name != 'storage_migrations'}
        if any(rows.values()):
            raise RuntimeError('Release database contains player rows')
        if db.execute('SELECT name,checksum FROM storage_migrations ORDER BY name').fetchall() != migrations:
            raise RuntimeError('Release migration ledger differs from its schema source')
    return {'tables': len(tables), 'rows': sum(rows.values()), 'player_tables': len(rows), 'migration_rows': len(migrations), 'schema_objects': len(schema)}


def additions():
    result = base.overlays()
    result['发布说明.md'] = PUBLIC_README.encode('utf-8')
    result['AGENTS.md'] = PUBLIC_AGENT.encode('utf-8')
    result['.agents/AGENTS.md'] = '''# 修改方法入口

先读项目根AGENTS.md、发布说明.md与知识区/18_改版维护导航.md。按当前目标读取skills中的专业方法；使用者的明确要求优先。源码、内容作者、补丁制作、运行文件、知识与任务证据分别归位，沿真实消费链修改，保护使用者存档及共享改动。

本包是可独立修改的目录，不依赖作者机器的通用框架或Codex安装路径。技能中提到的外部参照客户端、构建软件和宿主服务由接收者自行配置；没有Git元数据时不自动恢复上游或重建仓库。PVF使用随包工具区/pvf-cli，发布包没有根script树，操作约定以发布说明为准。

通用方法从skills/README.md选择；领域结论从知识区和通用知识区进入。游戏与服务端启动验收由使用者执行，维护Agent完成获授权的修改、构建、正常部署与文件回读。
'''.encode('utf-8')
    result['.agents/skills/README.md'] = ('# 随包 SKILL\n\n' + '\n'.join('- [' + name + '](' + name + '/SKILL.md)' for name in GENERAL_SKILLS + DNF_SKILLS) + '\n').encode('utf-8')
    result['.agents/START.md'] = result['.agents/AGENTS.md']
    result['工具区/pvf-cli/README.md'] = '''# PVF 命令行工具

当前Pvf110查询、定向导出与写回CLI，随包提供框架依赖的运行文件和对应CLI/Core源码。运行DLL需要.NET 10运行时，编译需要.NET 10 SDK。它不是游戏启动依赖。

从发布根目录执行：

```powershell
dotnet ./工具区/pvf-cli/Pvf110.Cli.dll help
```

实际读取或写回前，从发布根目录指定本包文件：

```powershell
$env:PVF_PATH = (Resolve-Path ./Script.pvf).Path
$env:PVF_SKDAT = (Resolve-Path ./sk.dat).Path
$env:PVF_CLIENT_EXE = (Resolve-Path ./DFO.exe).Path
$env:PVF_OUTPUT_DIR = Join-Path (Get-Location) '任务区/PVF'
```

用CLI的list/search定位目标，用decompile或明确清单的batch-decompile-script导出当前要改的条目，用write/batch-write/inject-int等按实际命令帮助写回，再部署CLI输出并回读。不得全量导出PVF或一级根目录；不创建运行归档的备份。路径、格式与选项先以CLI帮助及.agents/skills/dnf-pvf-operations为准。这里未附带作者的script解包树。

CLI源码为source/cli/Pvf110.Cli/Pvf110.Cli.csproj，引用同树SourceLibraries/Pvf110.Core及其实际需要的PvfAlgorithmHelper.cs；没有GUI依赖。既有服务端内置dfo-tool的pvfinspect等命令也可查询，但不提供同等写回能力。
'''.encode('utf-8')
    storage = 'Server/server/work/dfo-lan/runtime/storage/'
    result[storage + 'local.sqlite.json'] = result[storage + 'local.json']
    result['Server/launcher.settings.json'] = (json.dumps({'game': {'launch': 'native'}, 'onboarding': {'done': False}, 'update': {'enabled': False}, 'ui': {'variant': 'intuitive'}}, indent=2) + '\n').encode()
    result['.115us-mods/plugins.json'] = (json.dumps({'schema': 1, 'hostEnabled': False, 'recurse': False, 'autoDiscover': False, 'plugins': [{'name': '中文输入支持', 'path': 'ChineseInputProbe.dll', 'enabled': False, 'entrypoint': True}]}, ensure_ascii=False, indent=2) + '\n').encode('utf-8')
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, default=WORKSPACE / '115US-REALSE')
    args = parser.parse_args()
    target = args.output.resolve()
    if target == PROJECT or target.is_relative_to(PROJECT):
        raise RuntimeError('Release folder must be outside the live project')
    if target.exists():
        raise RuntimeError('Output exists; refusing to overwrite: ' + str(target))
    started = time.monotonic()
    sources = release_files()
    overlay = additions()
    required = set(base.POLICY['required_files']) | {'Server/server/work/dfo-lan/bin/dfo-tool.exe', '工具区/pvf-cli/Pvf110.Cli.dll'}
    missing = sorted(name for name in required if name not in sources and name not in overlay)
    if missing:
        raise RuntimeError('Missing release input: ' + ', '.join(missing))
    # Preflight text once; the same bytes are written after successful screening.
    text = {}
    screened_at = time.monotonic()
    print(json.dumps({'phase': 'prepare', 'inputs': len(sources)}, ensure_ascii=False), flush=True)
    for relative, path in sources.items():
        if not path.is_file():
            raise RuntimeError('Missing release input: ' + relative)
        if relative not in overlay:
            content = portable(path, relative)
            if content is not None:
                text[relative] = content
        if time.monotonic() - screened_at >= 20:
            print(json.dumps({'phase': 'prepare', 'text_files': len(text), 'current': relative}, ensure_ascii=False), flush=True)
            screened_at = time.monotonic()
    total_bytes = sum(len(text[n]) if n in text else p.stat().st_size for n, p in sources.items() if n not in overlay) + sum(map(len, overlay.values()))
    if shutil.disk_usage(target.parent).free < total_bytes + 1024 ** 3:
        raise RuntimeError('Insufficient space for release folder')
    print(json.dumps({'phase': 'copy', 'files': len(set(sources) | set(overlay)), 'bytes': total_bytes}, ensure_ascii=False), flush=True)
    target.mkdir()
    counts, sizes = collections.Counter(), collections.Counter()
    done = 0
    previous = time.monotonic()
    for relative, source in sources.items():
        if relative in overlay:
            continue
        destination = target / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        if relative in text:
            destination.write_bytes(text[relative])
        else:
            shutil.copy2(source, destination)
        if destination.stat().st_size != (len(text[relative]) if relative in text else source.stat().st_size):
            raise RuntimeError('Copy size mismatch: ' + relative)
        counts[relative.split('/')[0]] += 1
        sizes[relative.split('/')[0]] += destination.stat().st_size
        done += 1
        if time.monotonic() - previous >= 20:
            print(json.dumps({'copied': done, 'bytes': sum(sizes.values()), 'current': relative}, ensure_ascii=False), flush=True)
            previous = time.monotonic()
    for relative, content in overlay.items():
        destination = target / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(content)
        counts[relative.split('/')[0]] += 1
        sizes[relative.split('/')[0]] += len(content)
    db_relative = 'Server/server/work/dfo-lan/runtime/storage/dfolan.sqlite3'
    database = fresh_database(target / db_relative)
    counts['Server'] += 1
    sizes['Server'] += (target / db_relative).stat().st_size
    for name in required:
        if not (target / name).is_file():
            raise RuntimeError('Required output missing: ' + name)
    for name, content in overlay.items():
        if (target / name).read_bytes() != content:
            raise RuntimeError('Portable configuration readback differs: ' + name)
    forbidden = {'script', '任务区', '日志', 'out', '.git'}
    for item in target.iterdir():
        if item.name in forbidden:
            raise RuntimeError('Excluded output present: ' + item.name)
    report = {
        'format': 'editable-source-release-folder', 'created': datetime.datetime.now().isoformat(timespec='seconds'),
        'files': sum(counts.values()), 'bytes': sum(sizes.values()),
        'database': database, 'skills': GENERAL_SKILLS + DNF_SKILLS,
        'root_script_included': False, 'zip_created': False, 'runtime_started': False,
        'text_files_privacy_checked': len(text), 'elapsed_seconds': round(time.monotonic() - started, 2),
        'areas': {name: {'files': counts[name], 'bytes': sizes[name]} for name in sorted(counts)},
    }
    (target / '发布清单.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(report, ensure_ascii=False), flush=True)


if __name__ == '__main__':
    main()
