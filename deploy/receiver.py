#!/usr/bin/python3 -I
"""Forced SSH command. Runs as football-deploy, never as root or the game user."""
import hashlib
import http.client
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import time
import zipfile

LIVE = Path('/srv/football-web/live')
SCHEMA = Path('/etc/football-deploy-schema')
MAX_ZIP = 200 * 1024**2
MAX_TREE = 500 * 1024**2
REQUIRED = ('football', 'schema', 'admin/index.html', 'public/download/index.html',
            'public/download/site.css', 'public/download/match.svg',
            'public/play/index.html', 'public/play/index.js', 'public/play/index.wasm', 'public/play/index.pck')


def receive(stream, archive, expected):
    digest = hashlib.sha256()
    size = 0
    with archive.open('xb') as out:
        while chunk := stream.read(1024**2):
            size += len(chunk)
            if size > MAX_ZIP:
                raise ValueError('release too large')
            digest.update(chunk)
            out.write(chunk)
    if digest.hexdigest() != expected:
        raise ValueError('release checksum mismatch')


def unpack(archive, stage, schema):
    with zipfile.ZipFile(archive) as z:
        if len(z.infolist()) > 5000 or sum(i.file_size for i in z.infolist()) > MAX_TREE:
            raise ValueError('release exceeds limits')
        for item in z.infolist():
            parts = item.filename.rstrip('/').split('/')
            if (any(not re.fullmatch(r'[a-zA-Z0-9_@-][a-zA-Z0-9_.@-]*', p) for p in parts)
                    or stat.S_ISLNK(item.external_attr >> 16)):
                raise ValueError('invalid release path')
            if item.is_dir():
                continue
            if not (item.filename in ('football', 'schema') or parts[0] == 'admin' or
                    parts[:2] in (['public', 'play'], ['public', 'download'])):
                raise ValueError('unexpected release content')
            target = stage.joinpath(*parts)
            target.parent.mkdir(parents=True, exist_ok=True)
            with z.open(item) as src, target.open('xb') as dst:
                shutil.copyfileobj(src, dst)
    for name in REQUIRED:
        if not (stage/name).is_file() or not (stage/name).stat().st_size:
            raise ValueError('missing ' + name)
    # The default public site is static, even when a new game version is being staged.
    page = (stage/'public/download/index.html').read_text(encoding='utf-8')
    script = stage/'public/download/site.js'
    if '<script' in page.lower() and (not script.is_file() or not script.stat().st_size):
        raise ValueError('active download page requires site.js')
    if not schema or (stage/'schema').read_text().strip() != schema:
        raise ValueError('operator must verify schema and offline migration first')
    with (stage/'football').open('rb') as binary:
        if binary.read(4) != b'\x7fELF':
            raise ValueError('not a Linux binary')
    (stage/'football').chmod(0o755)


def healthy():
    connection = http.client.HTTPConnection('127.0.0.1', 28186, timeout=2)
    try:
        connection.request('GET', '/v1/wallet')
        return connection.getresponse().status == 401
    except (OSError, http.client.HTTPException):
        return False
    finally:
        connection.close()


def restart():
    subprocess.run(['/usr/bin/sudo', '-n', '/usr/local/libexec/football-restart'],
                   check=True, timeout=100, stdin=subprocess.DEVNULL)
    for _ in range(25):
        if healthy():
            time.sleep(1)
            if healthy():
                return
        time.sleep(1)
    raise RuntimeError('football health check failed')


def point(link, target):
    tmp = link.with_name('.next-' + str(os.getpid()))
    tmp.symlink_to(target, target_is_directory=True)
    os.replace(tmp, link)


def activate(live, release, run, restart_service):
    current = live/'current'
    old = current.resolve(strict=True)
    if not current.is_symlink() or not (old/'football').is_file():
        raise RuntimeError('existing managed release required')
    if (old/'run').exists() and int((old/'run').read_text()) >= run:
        raise RuntimeError('stale release')
    (release/'run').write_text(str(run))
    point(live/'previous', old)
    point(current, release)
    try:
        restart_service()
    except BaseException:
        point(current, old)
        restart_service()
        raise


def main():
    import fcntl
    import pwd
    if pwd.getpwuid(os.getuid()).pw_name != 'football-deploy':
        raise RuntimeError('must use the restricted deployment user')
    command = re.fullmatch(r'deploy ([a-f0-9]{40}) ([1-9][0-9]{0,12}) ([a-f0-9]{64})', os.environ.get('SSH_ORIGINAL_COMMAND', ''))
    if not command:
        raise ValueError('expected release command')
    sha, run, digest = command.groups()
    os.umask(0o022)
    with (LIVE/'.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        if not healthy() or not (LIVE/'current').is_symlink():
            raise RuntimeError('existing site not active or layout mismatch')
        if shutil.disk_usage(LIVE).free < MAX_TREE + MAX_ZIP + 512*1024**2:
            raise RuntimeError('insufficient free space; review old releases')
        with tempfile.TemporaryDirectory(dir=LIVE) as tmp:
            archive = Path(tmp)/'release.zip'
            stage = Path(tmp)/'stage'
            stage.mkdir()
            receive(sys.stdin.buffer, archive, digest)
            unpack(archive, stage, SCHEMA.read_text().strip())
            release = LIVE/'releases'/f'{run}-{sha[:12]}-{time.time_ns()}'
            stage.rename(release)
            activate(LIVE, release, int(run), restart)
        print('Deployed', sha)


if __name__ == '__main__':
    main()
