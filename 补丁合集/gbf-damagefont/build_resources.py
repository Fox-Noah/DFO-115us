"""Build the destruction glyph extension with the workspace NPK mainline."""
from pathlib import Path
import argparse
import hashlib
import json
import os
import shutil
import subprocess
from PIL import Image

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
NPKUTIL = Path('D:/Game/DNF/通用工具区/NPK工具/npkutil/npkutil.exe')
INDEX_TOOL = Path('D:/Game/DNF/通用工具区/NPK工具/npkindex-sync/npkindex_sync.py')
ENTRY = 'sprite/common/etc/damagefontskin/gbf/numbers.img'


def run(*args):
    result = subprocess.run([str(a) for a in args], check=True, capture_output=True, encoding='utf8')
    if result.stdout: print(result.stdout.strip(), flush=True)
    return result.stdout


def digest(path):
    with path.open('rb') as stream: return hashlib.file_digest(stream,'sha256').hexdigest()


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--work',type=Path,required=True)
    args=parser.parse_args();work=args.work.resolve();work.mkdir(parents=True,exist_ok=True)
    sources=HERE/'assets/destruction'
    glyphs=work/'glyphs';glyphs.mkdir(exist_ok=True)
    images=[]
    for number in range(10):
        source=Image.open(sources/f'damage98_l_{number}.png').convert('RGBA')
        canvas=Image.new('RGBA',(52,96))
        canvas.alpha_composite(source,(13 if number==1 else 0,0))
        path=glyphs/f'{number}.png';canvas.resize((26,48),Image.Resampling.LANCZOS).save(path)
        images.append(path)
    path=glyphs/'critical.png'
    Image.open(sources/'text_critical98.png').convert('RGBA').resize((86,20),Image.Resampling.LANCZOS).save(path)
    images.append(path)
    source=Image.open(sources/'damage98_l_attention.png').convert('RGBA')
    canvas=Image.new('RGBA',(52,96));canvas.alpha_composite(source)
    path=glyphs/'attention.png';canvas.resize((26,48),Image.Resampling.LANCZOS).save(path);images.append(path)
    package=ROOT/'ImagePacks2/sprite_common_etc_damagefontskin_gbf.NPK'
    info=json.loads(subprocess.check_output([str(NPKUTIL),'imginfo',str(package),ENTRY,'-json'],encoding='utf8'))
    # Native indices 0..84 are the current five-color/cap font. Append rather
    # than replace those consumers; subsequent rebuilds update only 85..96.
    count=info.get('frames',info.get('frame_count',info.get('frameCount')))
    if isinstance(count,list):count=len(count)
    if count not in (85,97):raise RuntimeError(f'expected 85/97 native font frames, got {count}')
    map_path=work/'frames.json'
    if count==85:
        mapping=[dict(png=str(p),base_x=0,base_y=0) for p in images]
        command='append-frames'
    else:
        mapping=[dict(target=85+n,png=str(p)) for n,p in enumerate(images)]
        command='import-frames'
    map_path.write_text(json.dumps(mapping,ensure_ascii=False,indent=2),encoding='utf8')
    before=work/'before-gbf.NPK'
    if not before.exists():shutil.copyfile(package,before)
    body=run(NPKUTIL,'hash-entry',package,ENTRY)
    entry_hash=json.loads(body)['sha256']
    run(NPKUTIL,command,package,ENTRY,'-map',map_path,'-out',work/'numbers.img')
    run(NPKUTIL,'replace-entry',package,ENTRY,work/'numbers.img','-out',work/'gbf.NPK',
        '-expected-npk-sha256',digest(package),'-expected-body-sha256',entry_hash)
    os.replace(work/'gbf.NPK',package)
    index=ROOT/'ImagePacks2/NpkIndex.etc';index_hash=digest(index)
    import sys
    run(sys.executable,INDEX_TOOL,'sync','--root',package.parent,'--packs',package.name,
        '--expect-sha256',index_hash,'--out',work/'NpkIndex.etc','--backup',work/'before-NpkIndex.etc','--report',work/'index-plan.json')
    run(sys.executable,INDEX_TOOL,'apply','--index',index,'--candidate',work/'NpkIndex.etc',
        '--backup',work/'before-NpkIndex.etc','--report',work/'index-plan.json','--expect-sha256',index_hash)


if __name__=='__main__':main()
