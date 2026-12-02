#!/usr/bin/env python3
"""Start the launcher with Vite hot reload."""

from __future__ import annotations

import argparse
import os
import shutil
import signal
import subprocess
import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parent


def find_command(*names: str) -> str | None:
    for name in names:
        path = shutil.which(name)
        if path:
            return path
    return None


def npm_argv(npm: str, args: list[str]) -> tuple[list[str] | str, bool]:
    if os.name == "nt" and npm.lower().endswith((".cmd", ".bat")):
        return subprocess.list2cmdline([npm, *args]), True
    return [npm, *args], False


def run_npm(npm: str, args: list[str]) -> int:
    command, use_shell = npm_argv(npm, args)
    return subprocess.run(command, cwd=ROOT, shell=use_shell, check=False).returncode


def stop_process_tree(process: subprocess.Popen[bytes]) -> None:
    if process.poll() is not None:
        return
    if os.name == "nt":
        taskkill = find_command("taskkill.exe", "taskkill")
        if taskkill:
            subprocess.run(
                [taskkill, "/PID", str(process.pid), "/T", "/F"],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                check=False,
            )
        else:
            process.terminate()
    else:
        try:
            os.killpg(process.pid, signal.SIGTERM)
        except ProcessLookupError:
            pass


def start_dev_server(npm: str, args: list[str]) -> int:
    command, use_shell = npm_argv(npm, args)
    options: dict[str, object] = {"cwd": ROOT, "shell": use_shell}
    if os.name == "nt":
        options["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    else:
        options["start_new_session"] = True

    process = subprocess.Popen(command, **options)
    try:
        return process.wait()
    except KeyboardInterrupt:
        print("\nStopping the launcher development process...", flush=True)
        stop_process_tree(process)
        try:
            return process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            process.kill()
            return process.wait()


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Run the 115US launcher with Vue/Vite hot reload."
    )
    parser.add_argument(
        "--web",
        action="store_true",
        help="run the browser preview only; omit the Tauri desktop shell",
    )
    options = parser.parse_args()

    node = find_command("node.exe", "node")
    npm = find_command("npm.cmd", "npm")
    if not node or not npm:
        print("Node.js and npm are required. Install them, then run this command again.", file=sys.stderr)
        return 2

    if not options.web and not find_command("cargo.exe", "cargo"):
        print("Rust/Cargo is required for desktop mode. Use --web for the browser preview.", file=sys.stderr)
        return 2

    if not (ROOT / "node_modules" / ".bin" / "vite").exists():
        install_command = ["ci"] if (ROOT / "package-lock.json").exists() else ["install"]
        print("Installing frontend dependencies...", flush=True)
        result = run_npm(npm, install_command)
        if result != 0:
            return result

    if options.web:
        command = ["run", "dev", "--", "--host", "127.0.0.1"]
        print("Starting browser preview with hot reload at http://127.0.0.1:1420", flush=True)
    else:
        command = ["run", "tauri", "--", "dev"]
        print("Starting the Tauri desktop launcher with Vite hot reload...", flush=True)

    return start_dev_server(npm, command)


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except KeyboardInterrupt:
        raise SystemExit(130)
