#!/usr/bin/env python3
"""Prepare the existing maximum-grade safe as the native plain Gold Safe.

All NPK and IMG IO goes through npkutil. This only produces candidates and
target-entry recovery files; installation and index synchronization are explicit.
"""
import argparse
import hashlib
import json
import subprocess
import sys
from pathlib import Path

from PIL import Image

NPKUTIL = Path(r"D:\Game\DNF\通用工具区\NPK工具\npkutil\npkutil.exe")
BODY = "sprite/map/17.img"
GLOW = "sprite/map/17dodge.img"
GOLD = "sprite/map/gatestorage.img"


def run(*args):
    result = subprocess.run([str(NPKUTIL), *(str(x) for x in args)],
                            check=True, capture_output=True, text=True, encoding="utf-8")
    if result.stderr:
        print(result.stderr, file=sys.stderr)
    return result.stdout


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def entry_digest(pack, name):
    return json.loads(run("hash-entry", pack, name))["sha256"]


def replace(pack, name, img, output):
    result = json.loads(run("replace-entry", pack, name, img, "-out", output,
                            "-expected-npk-sha256", digest(pack),
                            "-expected-body-sha256", entry_digest(pack, name)))
    print(f"Replaced {name}; {len(result['index_changes'])} index offsets adjusted; "
          f"unrelated entries preserved={result['unrelated_entries_byte_equal']}.")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[2])
    parser.add_argument("--work", type=Path, required=True,
                        help="new task directory for candidates and original IMG entries")
    args = parser.parse_args()
    root = args.root.resolve()
    work = args.work.resolve()
    work.mkdir(parents=True, exist_ok=False)
    staging = work / "staging"
    staging.mkdir()
    pack = root / "ImagePacks2" / "sprite_map.npk"

    before_pack = digest(pack)
    for name, filename in [(BODY, "17.before.img"), (GLOW, "17dodge.before.img")]:
        run("extract-entry", pack, name, "-out", work / filename)

    # Client grade 72 is named Gold Safe and uses Storage.ani frame 4.
    source_info = json.loads(run("imginfo", pack, GOLD, "-json"))["frames"][4]
    body_info = json.loads(run("imginfo", pack, BODY, "-json"))
    glow_info = json.loads(run("imginfo", pack, GLOW, "-json"))
    if body_info["frame_count"] != 16 or glow_info["frame_count"] != 16:
        raise ValueError("the maximum-grade safe no longer has the expected 16 frames")
    gold_png = work / "gold.png"
    run("frame", pack, GOLD, 4, "-out", gold_png)
    gold = Image.open(gold_png).convert("RGBA")

    body_map = []
    for frame in body_info["frames"]:
        if frame["kind"] != "direct":
            raise ValueError("maximum-grade body contains a link frame")
        # ANI coordinates: Storage.ani (-60,-64), 17.ani (-87,-100).
        # Account for each IMG crop origin so their world placement coincides.
        x = -60 + source_info["base_x"] - (-87 + frame["base_x"])
        y = -64 + source_info["base_y"] - (-100 + frame["base_y"])
        if x < 0 or y < 0 or x + gold.width > frame["w"] or y + gold.height > frame["h"]:
            raise ValueError("Gold Safe does not fit the maximum-grade frame")
        canvas = Image.new("RGBA", (frame["w"], frame["h"]), (0, 0, 0, 0))
        canvas.alpha_composite(gold, (x, y))
        png = work / f"body-{frame['index']:02}.png"
        canvas.save(png)
        body_map.append({"target": frame["index"], "png": str(png)})
    (work / "body-map.json").write_text(json.dumps(body_map), encoding="utf-8")

    glow_map = []
    for frame in glow_info["frames"]:
        if frame["kind"] != "direct":
            raise ValueError("maximum-grade glow contains a link frame")
        png = work / f"glow-{frame['index']:02}.png"
        Image.new("RGBA", (frame["w"], frame["h"]), (0, 0, 0, 0)).save(png)
        glow_map.append({"target": frame["index"], "png": str(png)})
    (work / "glow-map.json").write_text(json.dumps(glow_map), encoding="utf-8")

    # Body is V4; convert it to V2 first, preserving frame geometry, then import
    # pixels. The glow is already V2. Each replace checks the exact input bytes.
    v2 = work / "17.v2.img"
    print(run("convert-v2", pack, BODY, "-out", v2).strip())
    converted_pack = work / "converted.npk"
    replace(pack, BODY, v2, converted_pack)
    body = work / "17.gold.img"
    print(run("import-frames", converted_pack, BODY, "-map", work / "body-map.json", "-out", body).strip())
    body_pack = work / "body.npk"
    replace(converted_pack, BODY, body, body_pack)
    glow = work / "17dodge.clear.img"
    print(run("import-frames", body_pack, GLOW, "-map", work / "glow-map.json", "-out", glow).strip())
    output = staging / "sprite_map.npk"
    replace(body_pack, GLOW, glow, output)
    if digest(pack) != before_pack:
        raise RuntimeError("active NPK changed during preparation; do not deploy")
    (work / "manifest.json").write_text(json.dumps({
        "active_pack": str(pack), "before_pack_sha256": before_pack,
        "candidate_pack": str(output), "candidate_pack_sha256": digest(output),
        "body_before": str(work / "17.before.img"),
        "glow_before": str(work / "17dodge.before.img"),
        "source": GOLD, "source_frame": 4,
    }, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"Prepared {output}; active pack was not changed.")


if __name__ == "__main__":
    main()
