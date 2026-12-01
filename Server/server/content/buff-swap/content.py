"""Plaintext authoring helpers; design.json owns the reviewed final bindings.

This module never rewrites the catalog. Historical metadata classifications
are hints for the one-off source review, not runtime eligibility rules.
"""
import io
import json
import re
from collections import defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / "script"
CONTENT = HERE.parent
TALENT = CONTENT / "talent-skills" / "design.json"
BURST = CONTENT / "buff-burst"
WORK = ROOT / "任务区" / "深渊之鳞与领主平衡_20261026"
BT = chr(96)
QUOTED = re.compile(BT + r"(?:\\.|[^" + BT + r"\\])*" + BT)

OUTPUT_WORDS = ("攻击力增加率", "基本攻击力", "技能攻击力", "攻击力增加", "所有攻击力",
                "攻击力", "伤害增加率", "独立攻击力", "力量增加量", "智力增加量")
MECHANISM_WORDS = ("魔法暴击率", "暴击率", "命中率", "移动速度", "攻击速度", "施放速度",
                   "生命值", "魔法值", "恢复", "防御力", "异常状态", "硬直", "僵直",
                   "机器人移动速度", "机器人生命值", "属性强化", "范围增加", "大小增加")
DURATION_WORDS = ("持续时间", "存在时间", "维持时间", "营火持续时间")
PROVEN_TIMERS = {("creatormage", 267): dict(selector="static", index=0, evidence="native-cast-timer"),
                 ("knight", 137): dict(selector="level", index=0, evidence="native-cast-timer")}
COOLDOWN_EVIDENCE = "[combat info]/[skill index cooltime reduce rate]"


def read(path):
    return io.open(path, encoding="utf-8-sig", errors="replace").read()


def ustrings(path):
    pairs = {}
    for line in io.open(path, "rb").read().decode("utf-16-le").splitlines():
        if ">" in line and not line.lstrip().startswith("//"):
            key, value = line.split(">", 1)
            pairs[key] = value
    return pairs


def text_cell(token, table):
    token = token.strip()
    ref = re.fullmatch(r"(?:\{S08\})?<12::([^>]+)>", token)
    if ref:
        return table.get(ref[1], token)
    if len(token) >= 2 and token[0] == token[-1] == BT:
        token = token[1:-1]
    return re.sub(BT + r"\\(.)", lambda m: m.group(1), token)


def tooltips(text, table):
    found = []
    for block in re.findall(r"\[tooltip data\](.*?)\[/tooltip data\]", text, re.S):
        match = QUOTED.search(block)
        if not match:
            continue
        template = text_cell(match.group(0), table)
        slots = list(re.finditer(r"<(?:quorum|int|float|decimal|integer)[^>]*>", template))
        args = re.findall(r"(?m)^\s*([a-z][a-z ]*?)\s*\n\s*(\d+)\s+([-\d.]+)",
                          block[match.end():])
        if len(slots) != len(args):
            continue
        for slot, (selector, index, scale) in zip(slots, args):
            prefix = template[:slot.start()].replace(chr(92) + "n", "\n").split("\n")[-1]
            label = re.sub(r"\[[^\]]*\]", "", prefix).strip(" :：-\t")
            found.append(dict(selector=selector, index=int(index), label=label,
                              scale=float(scale)))
    return found


def classify(label):
    if label in ("持续时间", "增益效果持续时间", "离开范围后增益效果持续时间", "念气珠持续时间"):
        return "duration"
    if any(w in label for w in OUTPUT_WORDS) and ("增加" in label or "提高" in label):
        return "output"
    if any(w in label for w in MECHANISM_WORDS) and not any(w in label for w in ("减少", "消耗", "恢复时间", "间隔", "持续时间")):
        return "mechanism"
    return ""


def table_cells(text):
    """Numeric bodies of every static/level table with its enclosing scope.

    Table bodies are contiguous number lines ending at the next bracketed tag,
    so this never needs to guess a closing tag name.
    """
    out = {"shared": {"static": [], "level": []}, "dungeon": {"static": [], "level": []}}
    scope = "shared"
    current = None
    for raw in text.splitlines():
        line = raw.strip()
        if line.startswith("[") and line.endswith("]") and not line[1:].lstrip("-").replace(" ", "").replace(".", "").isdigit():
            tag = line[1:-1]
            if tag == "dungeon":
                scope = "dungeon"
            elif tag == "pvp":
                scope = "pvp"
            elif tag in ("/dungeon", "/pvp"):
                scope = "shared"
            if tag in ("static data", "level info"):
                key = "static" if tag == "static data" else "level"
                current = None if scope == "pvp" else (scope, key)
            elif current is not None:
                current = None
            continue
        if current is None or not line:
            continue
        for token in line.split():
            out[current[0]][current[1]].append(token)
    sizes = {}
    for space, tables in out.items():
        static_cells = tables["static"]
        level_cells = tables["level"]
        width = 0
        if level_cells:
            try:
                width = int(float(level_cells[0]))
            except ValueError:
                width = 0
        sizes[space] = {"static": len(static_cells), "level": width}
    return sizes


def job_tokens(talent):
    tokens = {}
    for job in talent["jobs"]:
        source = read(SCRIPT / job["path"])
        match = re.search(r"(?m)^\[job\][ \t]*\n[ \t]*([^\n]+)", source)
        tokens[job["stem"]] = (match.group(1).strip().strip(BT) if match else "").strip("[]")
    return tokens


def dataup_channels():
    return json.loads(read(HERE / 'native-output-channels.json'))
