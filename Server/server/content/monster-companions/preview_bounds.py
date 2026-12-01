"""Build inventory-only visual bounds through the canonical NPK metadata CLI.

Reads only the locked forms' idle ANI/ALS closure and IMG frame metadata.
No NPK/IMG is exported or modified. Linked frames retain their target bounds.
"""

import argparse
from concurrent.futures import ThreadPoolExecutor
import importlib.util
import json
import math
from pathlib import Path
import re
import subprocess

from compile_design import ROOT, SCRIPT, load, read
from production import ARMOR_ROOT, ARMOR_PARTS, BASE_CRE
from select_forms import block

HERE = Path(__file__).resolve().parent
DEFAULT_NPKUTIL = ROOT.parent / "通用工具区/NPK工具/npkutil/npkutil.exe"
DEFAULT_INDEX_TOOL = ROOT.parent / "通用工具区/NPK工具/npkindex-sync/npkindex_sync.py"


def cells(path, replacement=None):
    text = read(SCRIPT / path)
    atlas = [re.sub(r"/+", "/", "sprite/" + value.lower().replace("\\", "/"))
             for value in block(text, "IMAGE PATH").split()]
    if replacement:
        if len(atlas) != 1:
            raise ValueError(f"Part animation has multiple atlases: {path}")
        atlas = ["sprite/" + ARMOR_ROOT + replacement]
    for frame in re.split(r"(?im)^\[frame\d+\][ \t]*\n", text)[1:]:
        def values(tag, default):
            match = re.search(rf"(?im)^\[{tag}\][ \t]*\n([^\n]*)", frame)
            return list(map(float, match[1].split())) if match else default
        image = values("image ex", None)
        if image is None:
            raise ValueError(f"Missing frame image: {path}")
        pos = values("image pos", [0, 0])
        rate = values("image rate", [1, 1])
        rotation = values("image rotate", [0])[0]
        yield atlas[int(image[0])], int(image[1]), pos, rate, rotation


def main(work, npkutil, index_tool):
    work.mkdir(parents=True, exist_ok=True)
    forms = load(HERE / "roster.lock.json")["forms"]
    clips, wanted = [], set()
    for form in forms:
        idle = form["idle"]
        parts = [(idle["ani"], None), *((p, None) for p, _ in idle["layers"])]
        if len(idle["atlas"]) == 1 and idle["atlas"][0].startswith(ARMOR_ROOT):
            parts += [(idle["ani"], part) for part in ARMOR_PARTS.get(
                idle["atlas"][0].removeprefix(ARMOR_ROOT), ())]
        frame_cells = [cell for path, replacement in parts for cell in cells(path, replacement)]
        clips.append(frame_cells)
        wanted.update(cell[0] for cell in frame_cells)
    spec = importlib.util.spec_from_file_location("canonical_npk_index", index_tool)
    index = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(index)
    groups, _ = index.parse_etc(index.decode_etc((ROOT / "ImagePacks2/NpkIndex.etc").read_bytes()))
    locations = {name: [] for name in wanted}
    for pack, entries in groups.items():
        for entry in entries:
            name = bytes.fromhex(entry["path_hex"]).decode("latin1")
            if name in wanted:
                locations[name].append(pack)
    missing = sorted(name for name, packs in locations.items() if not packs)
    cache = work / "img-metadata"
    cache.mkdir(exist_ok=True)
    jobs = [(name, pack) for name, packs in sorted(locations.items()) for pack in packs]

    def inspect(job):
        import hashlib
        name, pack = job
        key = hashlib.sha256((name + "\n" + pack).encode()).hexdigest()[:24]
        output = cache / (key + ".json")
        # Cache is task material, keyed by actual container size and mtime.
        source = ROOT / "ImagePacks2" / pack
        stat = source.stat()
        stamp = [stat.st_size, stat.st_mtime_ns]
        saved = load(output) if output.exists() else None
        if saved is None or saved["source_stamp"] != stamp:
            process = subprocess.run([str(npkutil), "imginfo", str(source), name, "-json"],
                                     check=True, capture_output=True, encoding="utf-8")
            saved = {"source_stamp": stamp, "metadata": json.loads(process.stdout)}
            output.write_text(json.dumps(saved), encoding="utf-8")
        return job, saved["metadata"]["frames"]

    with ThreadPoolExecutor(max_workers=4) as pool:
        metadata = dict(pool.map(inspect, jobs))
    bounds = []
    for number, frame_cells in enumerate(clips):
        xs, ys = [], []
        for name, cell, pos, rate, rotation in frame_cells:
            for pack in locations[name]:
                frames = metadata[name, pack]
                record, visited = frames[cell], {cell}
                while record["kind"] == "link":
                    target = record.get("link_to", 0)
                    if target in visited:
                        raise ValueError(f"Cyclic frame link: {name}:{cell}")
                    visited.add(target)
                    record = frames[target]
                if record["w"] <= 0 or record["h"] <= 0:
                    continue
                x0, y0 = pos[0] + record["base_x"], pos[1] + record["base_y"]
                x1, y1 = x0 + record["w"], y0 + record["h"]
                # Native ANI rotation values are radians (e.g. 3.141593).
                theta = rotation
                for x, y in ((x0, y0), (x0, y1), (x1, y0), (x1, y1)):
                    x, y = x * rate[0], y * rate[1]
                    xs.append(x * math.cos(theta) - y * math.sin(theta))
                    ys.append(x * math.sin(theta) + y * math.cos(theta))
        # Missing assets cannot provide measured bounds. Leave that form's
        # native drawing untouched instead of inventing a size.
        bounds.append([math.floor(min(xs)), math.floor(min(ys)),
                       math.ceil(max(xs)), math.ceil(max(ys))] if xs else [0, 0, 0, 0])
    record = {"format": "monster-companion-preview-bounds-v1", "base_species": BASE_CRE,
              "bounds": bounds, "images": len(wanted), "metadata_entries": len(jobs), "missing_images": missing,
              "duplicate_images": {name: packs for name, packs in locations.items() if len(packs) > 1}}
    (HERE / "preview-bounds.json").write_text(json.dumps(record, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    header = ("// Generated by monster-companions/preview_bounds.py through npkutil.\n#pragma once\n\n"
              "namespace monster_companion_native {\n"
              "struct PreviewBounds { float left, top, right, bottom; };\n"
              "inline constexpr PreviewBounds PreviewRects[] = {\n")
    header += "".join("    {" + ", ".join(f"{v}.0f" for v in rect) + "},\n" for rect in bounds)
    header += "};\n}\n"
    (ROOT / "补丁合集/monster-companions/preview_catalog.h").write_text(header, encoding="utf-8")
    print(json.dumps({"forms": len(forms), "images": len(wanted), "metadata_entries": len(jobs),
                      "duplicates": len(record["duplicate_images"]), "missing_images": missing,
                      "skull_knight": bounds[386]}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("work", type=Path)
    parser.add_argument("--npkutil", type=Path, default=DEFAULT_NPKUTIL)
    parser.add_argument("--index-tool", type=Path, default=DEFAULT_INDEX_TOOL)
    args = parser.parse_args()
    main(args.work, args.npkutil, args.index_tool)
