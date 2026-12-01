"""Append the user's normal client session outcome to the fixed crash log."""
import datetime
import json
from pathlib import Path
import re


def record_client_exit(client_dir, session_dir, observer_exit):
    client_dir, session_dir = Path(client_dir), Path(session_dir)
    trace = (session_dir / 'client.log').read_text(encoding='utf-8', errors='replace')
    outcomes = re.findall(r'(?:SUMMARY|NORMAL_BEFORE_CLEANUP)\s+exit=(0x[0-9a-fA-F]+|[0-9]+)', trace)
    pids = re.findall(r'\bROOT_PID\s+([0-9]+)', trace)
    record = {'schema_version': 1, 'kind': 'client_exit' if outcomes else 'observer_exit',
              'utc': datetime.datetime.now(datetime.timezone.utc).isoformat(timespec='milliseconds').replace('+00:00', 'Z'),
              'session': str(session_dir.resolve()), 'observer_exit': observer_exit,
              'pid': int(pids[-1]) if pids else None}
    if outcomes:
        code = int(outcomes[-1], 0) if outcomes[-1].lower().startswith('0x') else int(outcomes[-1])
        record.update(exit_code=f'0x{code & 0xffffffff:08x}', abnormal_exit=code != 0)
    log = client_dir / '日志/客户端闪退.jsonl'
    log.parent.mkdir(parents=True, exist_ok=True)
    with log.open('a', encoding='utf-8', newline='\n') as stream:
        stream.write(json.dumps(record, ensure_ascii=False) + '\n')
    return record
