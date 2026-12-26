"""Back up a stopped local demo and exercise the candidate only on a copy."""
import json
import shutil
import sqlite3
import subprocess
import os
import http.client
import socket
import time
import sys
from pathlib import Path
from contextlib import closing

server = Path(__file__).resolve().parents[1] / 'server'
backup = server / ('backup-local-' + time.strftime('%Y%m%d-%H%M%S'))
candidate = server / 'football.exe'


def readonly(path):
    db = sqlite3.connect(path.as_uri() + '?mode=ro', uri=True, timeout=2)
    if db.execute('pragma integrity_check').fetchall() != [('ok',)]:
        raise ValueError('integrity check failed')
    return db


def check_rows(before, after):
    tables = before.execute("select name from sqlite_master where type='table' and name like 'game_%'").fetchall()
    for (table,) in tables:
        if not table.replace('_', '').isalnum():
            raise ValueError('unexpected table')
        cols = ','.join('"' + row[1].replace('"','""') + '"' for row in before.execute(f'pragma table_info("{table}")'))
        sql = f'SELECT {cols} FROM "{table}" ORDER BY rowid'
        if before.execute(sql).fetchall() != after.execute(sql).fetchall():
            raise ValueError('existing data changed: ' + table)
    print('original tables preserved:', len(tables))


def exercise(folder):
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        port = sock.getsockname()[1]
    env = dict(os.environ, CLUB_PORT=str(port), ADMIN_USERNAME='', ADMIN_PASSWORD='')
    proc = subprocess.Popen([candidate, '-demo'], cwd=folder, env=env)
    try:
        for _ in range(100):
            if proc.poll() is not None:
                raise RuntimeError('candidate exited')
            try:
                with socket.create_connection(('127.0.0.1', port), timeout=1):
                    break
            except OSError:
                time.sleep(.1)
        for endpoint in ('team', 'wallet', 'lineup'):
            with closing(http.client.HTTPConnection('127.0.0.1', port, timeout=3)) as conn:
                conn.request('GET', '/v1/' + endpoint)
                res = conn.getresponse()
                if res.status != 401 or not isinstance(json.load(res), dict):
                    raise RuntimeError(endpoint)
                print(endpoint, res.status, 'JSON')
    finally:
        if proc.poll() is None:
            proc.terminate()
        proc.wait(timeout=10)


if __name__ == '__main__' and len(sys.argv) == 2:
    import tempfile
    saved = Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory() as folder, closing(readonly(saved)) as before:
        path = Path(folder) / 'football-demo.db'
        shutil.copy2(saved, path)
        for _ in range(2):
            exercise(folder)
            with closing(readonly(path)) as after:
                check_rows(before, after)
elif __name__ == '__main__':
    backup.mkdir()
    print(backup.name)
    trial = backup / 'trial'
    trial.mkdir()
    shutil.copy2(server / 'football.exe', backup / 'football.exe')
    name = 'football-demo.db'
    with closing(readonly(server / name)) as src, closing(sqlite3.connect(backup / name)) as dest:
        src.backup(dest)
        check_rows(src, dest)
    shutil.copy2(backup / name, trial / name)
    with closing(readonly(backup / name)) as before:
        for _ in range(2):
            exercise(trial)
            with closing(readonly(trial / name)) as after:
                check_rows(before, after)
