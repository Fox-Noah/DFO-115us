#!/usr/bin/env python3
r"""把 补丁合集/client-host 的产物打成 schema 2 四层 mod 包。

包结构：
    client-host-<版本>.zip
      mod.json                 组织文件（根）
      README.md
      client/ChineseLocalization.dll     ← 落位成 <客户端>\ChineseLocalization.dll

现役 DNFLog 按显式 schema-1 开关调用本宿主；宿主只启动允许的中文输入插件。
配套 DNFLog 是底层现役转发组件，不能用旧 dinput8 代理推定自动加载。
"""

import hashlib
import json
import os
import sys
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
DIST = os.path.join(HERE, "dist")
DLL = os.path.join(DIST, "ChineseLocalization.dll")
STAGE = os.path.join(DIST, "staging")
README = os.path.join(HERE, "HOST-README.md")

MOD_ID = "qol.client-host"
VERSION = "1.2.0"


def sha256_of(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def main():
    if not os.path.isfile(DLL):
        print("FAIL: 先跑 build-host.cmd 生成 dist/ChineseLocalization.dll", file=sys.stderr)
        return 1
    size = os.path.getsize(DLL)
    digest = sha256_of(DLL)

    manifest = {
        "schema": 2,
        "id": MOD_ID,
        "version": VERSION,
        "name": "客户端插件框架",
        "author": "DFO 115us",
        "description": "由现役DNFLog转发入口启动。仅按schema 1显式清单启动中文输入支持；默认关闭，不扫描或递归加载DLL。",
        "permissions": ["client.file.write"],
        "layers": {
            "client": {
                "ops": [
                    {
                        "kind": "file.add",
                        "target": "ChineseLocalization.dll",
                        "source": "client/ChineseLocalization.dll",
                        "size": size,
                        "sha256": digest,
                        "note": (
                            "现役 DNFLog 仅在 hostEnabled=true 的有效清单下加载本文件并调用 StartLocalization；"
                            "插件从 <客户端>\\.115us-mods\\ 读。卸载即逐字节删除。"
                        ),
                    }
                ]
            }
        },
    }

    os.makedirs(os.path.join(STAGE, "client"), exist_ok=True)
    with open(os.path.join(STAGE, "mod.json"), "w", encoding="utf-8", newline="\n") as f:
        json.dump(manifest, f, ensure_ascii=False, indent=2)
        f.write("\n")
    with open(os.path.join(STAGE, "client", "ChineseLocalization.dll"), "wb") as f:
        f.write(open(DLL, "rb").read())
    if os.path.isfile(README):
        with open(os.path.join(STAGE, "README.md"), "wb") as f:
            f.write(open(README, "rb").read())

    out = os.path.join(DIST, "client-host-%s.zip" % VERSION)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        z.write(os.path.join(STAGE, "mod.json"), "mod.json")
        z.write(os.path.join(STAGE, "client", "ChineseLocalization.dll"),
                "client/ChineseLocalization.dll")
        if os.path.isfile(os.path.join(STAGE, "README.md")):
            z.write(os.path.join(STAGE, "README.md"), "README.md")

    print("mod     : %s" % MOD_ID)
    print("dll     : %s (%d bytes)" % (DLL, size))
    print("sha256  : %s" % digest)
    print("zip     : %s (%d bytes)" % (out, os.path.getsize(out)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
