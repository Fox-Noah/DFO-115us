#!/usr/bin/env python3
"""Remove the equipment-buff property while keeping other script payloads.

Run from the 115US workspace with --discover or with one or more --paths-file
search results. Output is an explicit PVF sync list, a before-value archive,
and a concise processing report in the chosen task directory.
"""
from __future__ import annotations

import argparse
import json
import re
import subprocess
import zipfile
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
SCRIPT = ROOT / "script"
NL = r"\r?\n"
H = r"[ \t]*"
NUMBER = r"[+-]?(?:\d+(?:\.\d+)?|\.\d+)"
REMOVED = "__REMOVED_EQUIPMENT_BUFF__"

SCALAR = re.compile(
    rf"(?im)^{H}\[equipment buff(?: rate)?\]{H}{NL}{H}{NUMBER}{H}(?:{NL}|$)"
)
CONDITIONAL = re.compile(
    rf"(?im)^{H}\[(?:stat by condition|unique stat by condition)\]{H}{NL}"
    rf"(?:{H}\d+{H}{NL})?{H}equipment buff{H}{NL}"
    rf"{H}%{H}{NL}{H}{NUMBER}{H}(?:{NL}|$)"
)
APD_DATA = re.compile(
    rf"(?ims)(^\[(string|int|float) data\]{H}{NL}).*?(^\[/\2 data\])"
)
APD_SHOW = re.compile(
    rf"(?im)^\[(?:force show buff detail|buff detail str)\]{H}{NL}[^\r\n]*(?:{NL}|$)"
)
MATRIX = re.compile(
    r"(?is)(\[equipment buff info\]\s*)(.*?)(\s*\[/equipment buff info\])"
)
EFFECT = re.compile(
    rf"(?im)^\[effect\]{H}{NL}\[name\]{H}{NL}"
    rf"{H}(?:equipment_buff|increase_equipment_buff_rate){H}{NL}"
    rf"\[param\]{H}{NL}[^\[]*?\[/param\]{H}{NL}\[/effect\]{H}(?:{NL}|$)"
)
DICTIONARY = re.compile(
    rf"(?ims)^\[group\]{H}{NL}\[name\]{H}{NL}{H}`增益量`{H}{NL}.*?^\[/group\]{H}(?:{NL}|$)"
)
BACKTICKS = re.compile(r"`[^`]*`", re.S)
COLOR = re.compile(r"<tst::[^>]+>", re.I)
EMPTY_IF_THEN = re.compile(
    rf"(?im)^\[if\]{H}{NL}(?:(?!\[/?if\])[^\r\n]*(?:{NL}))*?"
    rf"\[/if\]{H}{NL}\[then\]{H}{NL}\[target\]{H}{NL}"
    rf"{H}[^\r\n]+{NL}{H}-?\d+{H}{NL}\[equipment duration\]{H}{NL}"
    rf"{H}{NUMBER}{H}{NL}{REMOVED}{NL}\[/then\]{H}(?:{NL}|$)"
)
EMPTY_BUFF = re.compile(
    rf"(?im)^\[buff option\]{H}{NL}"
    rf"(?=(?:(?:{REMOVED}{NL})|(?:\[buff parameter (?:basic|detail) explain\]{H}{NL}{H}``{H}{NL}))*{REMOVED}{NL})"
    rf"(?:(?:{REMOVED}{NL})|(?:\[buff parameter (?:basic|detail) explain\]{H}{NL}{H}``{H}{NL}))*"
    rf"\[/buff option\]{H}(?:{NL}|$)"
)

# These are old test-configuration descriptions that contain another value on
# the same display line. Remove only the equipment-buff part.
INLINE = (
    ("Title 增益量 2%% ", "Title "),
    ("光环 增益量 4%% ", "光环 "),
    ("称号增益量2%%， ", "称号"),
    ("光环增益量2%%", "光环"),
    ("宠物增益量7%%， ", "宠物"),
    ("增益量5%%、 ", ""),
)


def remove_display(value: str, counts: Counter, exceptions: Counter) -> str:
    if "增益量" not in value:
        return value
    content = value[1:-1]
    for before, after in INLINE:
        content = content.replace(before, after)
    parts = content.split(r"\n")
    kept = []
    pending_color = ""
    removed = False
    for part in parts:
        if "增益量" not in part:
            if pending_color and part:
                part = pending_color + part
                pending_color = ""
            kept.append(part)
            continue
        if "EXP增益量" in part:
            exceptions["非装备属性的EXP增益量"] += 1
            kept.append(part)
            continue
        if "按照增益量数值" in part:
            exceptions["增益量转换攻击的实际消费者和影响未证实"] += 1
        # Preserve color state for the next displayed text, with no visible text.
        pending_color += "".join(COLOR.findall(part))
        counts["display_segments"] += 1
        removed = True
    if removed:
        while kept and not kept[0]:
            kept.pop(0)
        while kept and not kept[-1]:
            kept.pop()
    return "`" + r"\n".join(kept) + "`"


def zero_matrix(match: re.Match, counts: Counter) -> str:
    body = match.group(2)
    tokens = list(re.finditer(r"\S+", body))
    values = [m.group() for m in tokens]
    if len(values) < 3 or not all(v.isdigit() for v in values):
        raise ValueError("unsupported equipment buff info row")
    width = int(values[1])
    if width < 1 or (len(values) - 3) % (width + 1):
        raise ValueError("unexpected equipment buff info dimensions")
    chunks, last = [], 0
    for i, token in enumerate(tokens):
        chunks.append(body[last:token.start()])
        chunks.append("0" if i >= 3 and (i - 3) % (width + 1) else token.group())
        last = token.end()
    chunks.append(body[last:])
    body = "".join(chunks)
    counts["growth_matrices"] += 1
    return match.group(1) + body + match.group(3)


def transform(path: Path, text: str, counts: Counter, exceptions: Counter) -> str:
    if path.suffix.lower() == ".apd" and re.search(
        rf"(?im)^\[string data\]{H}{NL}{H}equipment buff{H}{NL}\[/string data\]", text
    ):
        if not re.search(rf"(?im)^\[type\]{H}{NL}{H}change status{H}\r?$", text):
            exceptions["非标准APD类型"] += 1
            return text
        text = re.sub(rf"(?im)(^\[type\]{H}{NL}{H})change status{H}(\r?)$", r"\1dummy\2", text)
        text, n = APD_DATA.subn(lambda m: m.group(1) + m.group(3), text)
        if n != 3:
            raise ValueError(f"unexpected APD data structure: {path}")
        text = APD_SHOW.sub("", text)
        counts["dummy_apd"] += 1
    else:
        def marker(match: re.Match) -> str:
            return REMOVED + ("\r\n" if "\r\n" in match.group() else "\n")

        text, n = SCALAR.subn(marker, text)
        counts["scalar_fields"] += n
        text, n = CONDITIONAL.subn(marker, text)
        counts["conditional_fields"] += n
        text = MATRIX.sub(lambda m: zero_matrix(m, counts), text)
        text, n = EFFECT.subn("", text)
        counts["activity_effects"] += n
        if path.as_posix().lower().endswith("/etc/itemdictionary/equipoptiondictionary.etc"):
            text, n = DICTIONARY.subn("", text)
            counts["dictionary_groups"] += n
        text = BACKTICKS.sub(lambda m: remove_display(m.group(), counts, exceptions), text)
        text, n = EMPTY_IF_THEN.subn(marker, text)
        counts["empty_condition_pairs"] += n
        text, n = EMPTY_BUFF.subn("", text)
        counts["empty_buff_options"] += n
        text = re.sub(rf"(?m)^{REMOVED}(?:\r?\n|$)", "", text)
    return text


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--paths-file", action="append", type=Path, default=[])
    parser.add_argument("--discover", action="store_true")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    if not args.paths_file and not args.discover:
        parser.error("provide --discover or at least one --paths-file")
    paths = set()
    for file in args.paths_file:
        paths.update(line.strip() for line in file.read_text(encoding="utf-8-sig").splitlines() if line.strip())
    if args.discover:
        proc = subprocess.run(
            ["rg", "-l", "-i", r"\[equipment buff(?: rate| info)?\]|equipment buff|增益量|\bequipment_buff\b|\bincrease_equipment_buff_rate\b", str(SCRIPT)],
            stdout=subprocess.PIPE, check=False,
        )
        if proc.returncode not in (0, 1):
            raise RuntimeError(f"rg failed: {proc.returncode}")
        paths.update(proc.stdout.decode("utf-8-sig").splitlines())
    args.output.mkdir(parents=True, exist_ok=True)
    before_zip = args.output / "改动前脚本条目.zip"
    path_list = args.output / "pvf改动路径.txt"
    report_path = args.output / "处理结果.json"
    counts, exceptions = Counter(), Counter()
    changes = []
    for name in sorted(paths, key=str.casefold):
        path = Path(name).resolve()
        rel = path.relative_to(SCRIPT)
        before = path.read_bytes()
        bom = before.startswith(b"\xef\xbb\xbf")
        current = before.decode("utf-8-sig")
        after_text = transform(path, current, counts, exceptions)
        after = (b"\xef\xbb\xbf" if bom else b"") + after_text.encode("utf-8")
        if before != after:
            changes.append((path, rel, before, after))
    if before_zip.exists() or path_list.exists() or report_path.exists():
        raise FileExistsError("task output already exists; choose a new output directory")
    with zipfile.ZipFile(before_zip, "x", zipfile.ZIP_DEFLATED) as archive:
        for _, rel, before, _ in changes:
            archive.writestr(rel.as_posix(), before)
    for path, _, before, after in changes:
        if path.read_bytes() != before:
            raise RuntimeError(f"changed concurrently before write: {path}")
        path.write_bytes(after)
    path_list.write_text("".join(rel.as_posix() + "\n" for _, rel, _, _ in changes), encoding="utf-8")
    report = {
        "candidate_files": len(paths),
        "modified_files": len(changes),
        "file_types": dict(Counter(rel.suffix.lower() for _, rel, _, _ in changes)),
        "removed": dict(counts),
        "exceptions": dict(exceptions),
        "before_values": str(before_zip),
        "pvf_paths": str(path_list),
    }
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(report, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
