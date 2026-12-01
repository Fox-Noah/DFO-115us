"""Bounded installer byte-span test using synthetic bytes, never DFO copies."""
import importlib.util
from pathlib import Path
import tempfile

source = Path(__file__).resolve().parents[1] / 'deploy.py'
spec = importlib.util.spec_from_file_location('tooltip90_deploy', source)
deploy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(deploy)

with tempfile.TemporaryDirectory(prefix='tooltip90-span-') as folder:
    path = Path(folder) / 'synthetic.bin'
    before = bytes(range(64)) + deploy.BEFORE + bytes(range(64, 128))
    path.write_bytes(before)
    deploy.patch_span(path, 64, deploy.BEFORE, deploy.AFTER)
    after = path.read_bytes()
    assert len(after) == len(before)
    assert after[:64] == before[:64] and after[76:] == before[76:]
    assert after[64:76] == deploy.AFTER
    try:
        deploy.patch_span(path, 64, deploy.BEFORE, deploy.AFTER)
    except RuntimeError:
        pass
    else:
        raise AssertionError('drift guard did not reject')
    assert path.read_bytes() == after
    deploy.patch_span(path, 64, deploy.AFTER, deploy.BEFORE)
    assert path.read_bytes() == before
print('PASS synthetic span: exact apply/revert, drift rejection, adjacent bytes preserved')
