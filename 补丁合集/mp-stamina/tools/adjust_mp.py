#!/usr/bin/env python3
"""Apply a multiplier to current skill cast MP costs and pack the live PVF.

Examples: adjust_mp.py apply 0.7; adjust_mp.py resume <run-dir>;
adjust_mp.py restore <run-dir>. Never starts the game.
"""
from __future__ import annotations

import argparse
from datetime import datetime
from decimal import Decimal
import json
import os
from pathlib import Path
import subprocess
import sys
from uuid import uuid4

import scale_mp

ROOT = scale_mp.PROJECT_ROOT.resolve()
RUNS = ROOT / "任务区" / "技能MP调整"
SYNC = ROOT / "Server/server/work/dfo-lan/bin/pvf-sync.exe"


def save(path: Path, value: dict) -> None:
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def pack(run: Path) -> dict:
    env = os.environ.copy()
    env["PVF_PATH"] = str(ROOT / "Script.pvf")
    env["PVF_SKDAT"] = str(ROOT / "sk.dat")
    cmd = [str(SYNC), "sync-script", "script", "--paths", str(run / "paths.txt")]
    result = subprocess.run(cmd, cwd=ROOT, env=env, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, text=True, encoding="utf-8", errors="replace")
    (run / "pack.log").write_text(result.stdout, encoding="utf-8")
    complete = None
    for line in result.stdout.splitlines():
        try:
            item = json.loads(line)
        except json.JSONDecodeError:
            continue
        if item.get("kind") == "complete":
            complete = item
    if result.returncode or complete is None:
        raise RuntimeError(f"PVF 打包未完成，退出码 {result.returncode}；详见 {run / 'pack.log'}")
    if complete.get("missing", 0):
        raise RuntimeError(f"PVF 打包清单缺失 {complete['missing']} 项；详见 {run / 'pack.log'}")
    return complete


def execute(run: Path, action: str) -> None:
    run = run.resolve()
    recipe = scale_mp.read_recipe(run / "recipe.json", run / "paths.txt")
    if Path(recipe["root"]).resolve() != ROOT:
        raise ValueError("配方所属项目与当前项目不一致")
    operation_file = run / "operation.json"
    if action == "resume" and operation_file.exists():
        operation = json.loads(operation_file.read_text(encoding="utf-8"))["action"]
    else:
        operation = "restore" if action == "restore" else "apply"
    if operation not in ("apply", "restore"):
        raise ValueError("批次操作状态无效")
    save(operation_file, {"action": operation})
    result = scale_mp.deploy(ROOT / "script", recipe, operation)
    save(run / "source-result.json", result)
    print(f"源数据：{operation}，写入 {result['files_written']} 文件、{result['fields_written']} 字段；开始打包。", flush=True)
    packed = pack(run)
    save(run / "result.json", {"action": operation, "scale": recipe["scale"],
                               "source": result, "pack": packed})
    print("打包：修改 {modified}，新增 {added}，触达 {touched}，缺失 {missing}，耗时 {elapsedMs} ms。".format(**packed))
    print(f"批次：{run}")
    print("技能发动 MP：" + ("仅满级端点调整，首级不变。" if recipe.get("endpoints") == "upper" else "两端按当前值调整。")
          + ("包含维持 MP。" if "maintain mp" in recipe.get("fields", []) else "维持 MP 不变。")
          + "游戏效果由用户实机验收。")


def main() -> None:
    parser = argparse.ArgumentParser(description="全职业技能发动 MP 调整及现役 PVF 打包")
    sub = parser.add_subparsers(dest="action", required=True)
    apply = sub.add_parser("apply", help="按当前源数据乘倍率并打包")
    apply.add_argument("factor", type=Decimal, help="正倍率，例如 0.7 或 1.2")
    apply.add_argument("--upper-only", action="store_true", help="只改满级端点，首级端点保持")
    fields = apply.add_mutually_exclusive_group()
    fields.add_argument("--include-maintain", action="store_true", help="同时调整发动与维持MP")
    fields.add_argument("--maintain-only", action="store_true", help="只调整维持MP")
    apply.add_argument("--run-dir", type=Path, help="本次固定批次目录（必须尚未存在）")
    for action in ("resume", "restore"):
        cmd = sub.add_parser(action, help="续跑或恢复一个批次，并打包")
        cmd.add_argument("run_dir", type=Path, help="之前输出的批次目录")
    args = parser.parse_args()
    if args.action == "apply":
        if not args.factor.is_finite() or args.factor <= 0:
            parser.error("倍率必须为正的有限数")
        run = args.run_dir or RUNS / (datetime.now().strftime("%Y%m%d-%H%M%S-") + uuid4().hex[:8])
        run.mkdir(parents=True, exist_ok=False)
        print(f"批次：{run}", flush=True)
        selected = ("maintain mp",) if args.maintain_only else (("consume mp", "maintain mp") if args.include_maintain else ("consume mp",))
        recipe = scale_mp.build_recipe(ROOT, args.factor, "upper" if args.upper_only else "both", selected)
        save(run / "recipe.json", recipe)
        (run / "paths.txt").write_text("\n".join(e["file"] for e in recipe["changes"]) + "\n", encoding="utf-8")
        execute(run, "apply")
    else:
        execute(args.run_dir, args.action)


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    try:
        main()
    except (OSError, ValueError, RuntimeError) as exc:
        print(f"MP 调整未完成：{exc}", file=sys.stderr)
        sys.exit(1)
