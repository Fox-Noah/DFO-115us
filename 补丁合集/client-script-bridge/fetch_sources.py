"""Fetch pinned primary-source dependencies with bounded extraction."""
from pathlib import Path
import hashlib, json, tarfile, urllib.request

ROOT=Path(__file__).resolve().parent
VENDOR=ROOT/'vendor'
PACKAGES=[('lua-5.1.5','https://www.lua.org/ftp/lua-5.1.5.tar.gz','2640fc56a795f29d28ef15e13c34a47e223960b0240e8cb0a82d9b0738695333'),
          ('minhook-1.3.4','https://codeload.github.com/TsudaKageyu/minhook/tar.gz/refs/tags/v1.3.4','1aebeae4ca898330c507860acc2fca2eb335fe446a3a2b8444c3bf8b2660a14e')]
VENDOR.mkdir(exist_ok=True)
receipts=[]
for name,url,expected in PACKAGES:
    archive=VENDOR/(name+'.tar.gz')
    if not archive.exists():
        with urllib.request.urlopen(url,timeout=60) as response: data=response.read(4*1024*1024+1)
        if len(data)>4*1024*1024: raise ValueError('dependency exceeds expected source size')
        archive.write_bytes(data)
    digest=hashlib.sha256(archive.read_bytes()).hexdigest()
    if expected and digest!=expected: raise ValueError('primary-source checksum mismatch '+name)
    destination=VENDOR/name
    if not destination.exists():
        destination.mkdir()
        with tarfile.open(archive) as package:
            for member in package.getmembers():
                parts=Path(member.name).parts[1:]
                if not parts: continue
                target=destination.joinpath(*parts).resolve()
                if not target.is_relative_to(destination.resolve()) or not (member.isfile() or member.isdir()):
                    raise ValueError('unsafe dependency member')
                if member.isdir(): target.mkdir(parents=True,exist_ok=True)
                else:
                    target.parent.mkdir(parents=True,exist_ok=True)
                    with package.extractfile(member) as source: target.write_bytes(source.read())
    receipts.append(dict(name=name,url=url,sha256=digest,bytes=archive.stat().st_size))
(VENDOR/'sources.json').write_text(json.dumps(receipts,indent=2)+'\n',encoding='utf8')
print(json.dumps(receipts))
