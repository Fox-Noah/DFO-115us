"""Native 115US EQU and APD rendering for the approved set renovation."""
from pathlib import Path
import re
import sys
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from pvf_text import units

ROOT = Path(__file__).resolve().parents[5]
SCRIPT = ROOT / "script"
COMMON = "equipment/character/common/"
SET4 = "equipment/character/partset4/"


def tag(name, *values):
    return f"[{name}]\n" + "".join(f"\t{value}\n" for value in values)


def block(condition, actions, target="myself", radius=-1):
    return ("[if]\n" + condition + "[/if]\n[then]\n" +
            tag("target", target, radius) + actions + "[/then]\n")


def periodic(milliseconds=200):
    return tag("time", f"{milliseconds}\t1\t0")


def on_dash_hit():
    return attack() + tag("my attack state", "dash attack")


def on_dash_end():
    return tag("set my state", 1) + tag("my prev state", "dash")


def attack():
    return tag("attack success", 1)


def buff_stat(name, amount, mode="%"):
    return tag("stat by condition", name, mode, amount)


def stat_effect(stats, condition=None, milliseconds=0):
    return block(periodic() if condition is None else condition,
                 tag("equipment duration", milliseconds) +
                 "".join(buff_stat(*stat) for stat in stats))


def strength(amount):
    return (("physical attack", amount), ("magical attack", amount))


def defense(amount):
    return (("equipment physical defense rate", amount),
            ("equipment magical defense rate", amount))


def damage_reduction(amount):
    return (("physical damage reduce percent", amount), ("magical damage reduce percent", amount))


def three_attacks(amount):
    return (("equipment physical attack", amount), ("equipment magical attack", amount),
            ("separate attack", amount))


def resource_above(resource, comparison, amount):
    return tag("stat change", resource, comparison, "%", amount)


def restore(resource, amount, milliseconds=0):
    return tag("restore", resource, "%", f"{amount}\t{milliseconds}")


def enchant(element):
    return block(periodic(500), tag("duration", 1000) + tag("elemental weapon", element))


def extra_damage(element, percent, condition=None):
    return block(attack() if condition is None else condition,
                 tag("add absolute damage", element, "%", percent), "enemy")


def ailment(kind, milliseconds, parameters, chance=100):
    return (tag("probability", chance) + tag("duration", milliseconds) +
            tag("active status", kind, "\t".join(map(str, (150, *parameters)))))


def change_status(milliseconds, rows):
    names, flags, values = zip(*rows)
    return ("#PVF_File\n" + tag("type", "change status") + tag("duration", milliseconds) +
            tag("buff", 0) + tag("max overlap", 1) + tag("create limit count", 1) +
            tag("renewal appendage", 1) + tag("string data", *names) + "[/string data]\n" +
            tag("int data", "\t".join(map(str, flags))) + "[/int data]\n" +
            tag("float data", "\t".join(f"{value:.1f}" for value in values)) + "[/float data]\n")


def appendage(identity, milliseconds):
    return tag("duration", milliseconds) + tag("appendage", identity)


def fixed_buff(kind, milliseconds):
    return tag("equipment duration", milliseconds) + tag("buff", kind)


def status_marker(milliseconds):
    return ("#PVF_File\n" + tag("type", "dummy") + tag("duration", milliseconds) +
            tag("buff", 0) + tag("max overlap", 1) + tag("create limit count", 1) + tag("renewal appendage", 1))


def skill_attack_payload(amount, milliseconds):
    return ("#PVF_File\n" + tag("type", "skill attack bonus rate") + tag("duration", milliseconds) +
            tag("buff", 0) + tag("max overlap", 1) + tag("create limit count", 1) + tag("renewal appendage", 1) +
            tag("string data", "all", "`-1`", "`-1`") + "[/string data]\n" +
            tag("int data", amount) + "[/int data]\n")


def skill_attack_condition(identity, amount, selector, value):
    return block(periodic(500), tag("equipment duration", 0) + tag("skill attack bonus rate", identity, amount) +
                 tag("appendage control", "add condition skill attack bonus rate", "string", 3,
                     f"`{identity}`", selector, value))


def remaining_cooldown(target, amount, *, limit=None, mode="%", awakening=False):
    action = tag("specified remain skill cooltime change") + tag("target case", target)
    action += tag("cooltime condition", "<=", limit) if limit is not None else tag("cooltime condition", ">", 0)
    action += tag("change value", mode, amount)
    action += "" if awakening else tag("except awakening skill", 1)
    return action + "[/specified remain skill cooltime change]\n"


def description(field, text):
    return tag(field, "`" + r"\n".join(text.splitlines()).replace("%", "%%") + "`")


def equipment(source, text, effects, *, remove_buff=False, remove_fields=()):
    copy = description("basic explain", text)
    if "[detail explain]\n" in source:
        copy += description("detail explain", text)
    skip = {"basic explain", "detail explain", "if"}
    skip.update(field for field, _, _, _ in units(effects))
    if remove_buff:
        skip.update(("buff option", "buff basic explain", "buff detail explain"))
    skip.update(remove_fields)
    native = "".join(contents for field, contents, _, _ in units(source) if field not in skip)
    prefix = source[:source.index("[name]\n")]
    return prefix + native.replace("[grade]\n", copy + "[grade]\n", 1).rstrip("\n") + "\n" + effects


def set_tier(count, text, effects):
    return (tag("piece set ability", count) + effects +
            description("parameter basic explain", text) + description("parameter detail explain", text) +
            "[/piece set ability]\n")


class Changes:
    def __init__(self):
        self.before = {}
        self.after = {}

    def read(self, relative):
        path = SCRIPT / relative
        if relative not in self.before:
            self.before[relative] = path.read_bytes() if path.exists() else None
        raw = self.before[relative]
        return raw.decode("utf-8-sig").replace("\r\n", "\n") if raw is not None else ""

    def put(self, relative, source):
        self.read(relative)
        raw = self.before[relative]
        if raw and b"\r\n" in raw:
            source = source.replace("\n", "\r\n")
        bom = b"\xef\xbb\xbf" if raw and raw.startswith(b"\xef\xbb\xbf") else b""
        self.after[relative] = bom + source.encode("utf-8")

    def register_appendages(self, folder, payloads):
        registry = "list/appendage.lst"
        source = self.read(registry)
        registered = {int(identity): path.lower() for identity, path in
                      re.findall(r"(?m)^\t(\d+)\n\t([^\n]+)$", source)}
        for identity, body in payloads.items():
            relative = f"appendage/equipment/{folder}/{identity}.apd"
            if identity in registered:
                if registered[identity] != relative:
                    raise ValueError(f"APD {identity} is registered to {registered[identity]}")
            else:
                source = source.rstrip("\n") + f"\n\t{identity}\n\t{relative}\n"
            self.put(relative, body)
        self.put(registry, source)

    def apply(self, work):
        work.mkdir(parents=True, exist_ok=True)
        pending = {path: raw for path, raw in self.after.items() if raw != self.before[path]}
        with zipfile.ZipFile(work / "script-before.zip", "a", zipfile.ZIP_DEFLATED) as history:
            saved = set(history.namelist())
            for relative in sorted(pending):
                target = SCRIPT / relative
                original = self.before[relative]
                current = target.read_bytes() if target.exists() else None
                if current != original:
                    raise RuntimeError(f"Concurrent edit to {relative}")
                if original is not None and relative not in saved:
                    history.writestr(relative, original)
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(pending[relative])
        paths = work / "paths.txt"
        previous = set(paths.read_text(encoding="utf-8").splitlines()) if paths.exists() else set()
        paths.write_text("".join(f"{path}\n" for path in sorted(previous | pending.keys())), encoding="utf-8")
        print(f"{len(pending)} edited script entries; {len(previous | pending.keys())} paths for PVF.")
