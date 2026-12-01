"""Build the explicit save worker, without adding repair code to the gateway."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile


def overlay(task):
    owner = Path(__file__).resolve().parent
    client = owner.parents[1]
    module = client / 'Server/server/work/dfo-lan'
    spec = json.loads((owner / 'parts.json').read_text(encoding='utf-8'))
    replace = {str(module / row['virtual']): str(owner / row['source']) for row in spec['parts']}
    main = module / 'cmd/wireprobe/main.go'
    source = main.read_text(encoding='utf-8')
    assert source.count('func main() {') == 1
    alternate = task / 'gateway_main.go'
    alternate.write_text(source.replace('func main() {', 'func unusedGatewayMain() {', 1), encoding='utf-8')
    replace[str(main)] = str(alternate)
    replace[str(module / 'cmd/wireprobe/zz_save_repair_main.go')] = str(owner / 'main.go')
    replace[str(module / 'cmd/wireprobe/zz_save_repair_reference.go')] = str(owner / 'reference.go')
    # Some recipients stored JSON as TEXT. Adapt reads in this tool's build;
    # do not rewrite every row or change the normal server's generated queries.
    for original in (module / 'internal/database/sqlcgensqlite').glob('*.go'):
        source = original.read_text(encoding='utf-8')
        fixed = source.replace('SELECT id,account_id,wire_id,name,profession,create_request,config_version,state,created_at',
                               'SELECT id,account_id,wire_id,name,profession,create_request,config_version,CAST(state AS BLOB),created_at')
        if source != fixed:
            adapted = task / ('read_' + original.name)
            adapted.write_text(fixed, encoding='utf-8')
            replace[str(original)] = str(adapted)
    path = task / 'overlay.json'
    path.write_text(json.dumps({'Replace': replace}, ensure_ascii=False, indent=2), encoding='utf-8')
    return owner, module, path


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--go', default='go')
    parser.add_argument('--test', action='store_true')
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='115us-save-repair-') as temporary:
        owner, module, patch = overlay(Path(temporary))
        command = [args.go, 'build', '-trimpath', '-overlay=' + str(patch), '-o', str(owner / 'native-stage.exe'), './cmd/wireprobe']
        if args.test:
            command = [args.go, 'test', '-overlay=' + str(patch), './internal/inventory', './internal/character', './internal/workflow', './internal/database', './cmd/wireprobe', '-run', 'Offline|SweepPet|SweepStack|CloneAvatarMigration|AvatarStandard|AvatarOwned|ReconcileTechnique|CompactSkill', '-count=1']
        subprocess.run(command, cwd=module, check=True)
        if not args.test:
            subprocess.run([args.go, 'build', '-trimpath', '-ldflags=-H=windowsgui', '-o', str(owner.parents[1] / '存档升级工具.exe'), '.'], cwd=owner / 'gui', check=True)


if __name__ == '__main__':
    main()
