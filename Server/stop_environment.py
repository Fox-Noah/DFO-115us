"""Compatibility entry for the upstream package-owned Go shutdown."""
import pathlib
import subprocess
import sys


def main():
    root = pathlib.Path(__file__).resolve().parent
    native = root / 'server' / 'work' / 'dfo-lan' / 'bin' / 'dfolauncher.exe'
    args = ['--dry-run'] if '--dry-run' in sys.argv[1:] else []
    return subprocess.run([str(native), 'stop', '--root', str(root), *args],
                          cwd=root, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0)).returncode


if __name__ == '__main__':
    sys.exit(main())
