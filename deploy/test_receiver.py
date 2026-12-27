import hashlib
import io
from pathlib import Path
import tempfile
import sys
import unittest
from unittest.mock import patch
import zipfile
import receiver as deploy


class Deployment(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.live = Path(temp.name)
        # NTFS cannot atomically replace an existing directory symlink with os.replace.
        # Only the test double emulates this POSIX operation on Windows. CI uses real rename(2).
        if sys.platform == 'win32':
            def windows_point(link, target):
                assert link.parent == self.live and link.name in ('current', 'previous')
                if link.is_symlink():
                    link.unlink()
                link.symlink_to(target, target_is_directory=True)
            self.enterContext(patch.object(deploy, 'point', windows_point))
        self.old = self.live/'baseline'
        self.old.mkdir()
        (self.old/'football').write_bytes(b'old')
        (self.live/'current').symlink_to(self.old, target_is_directory=True)
        self.new = self.live/'candidate'
        self.new.mkdir()
        self.archive = self.live/'release.zip'
        with zipfile.ZipFile(self.archive, 'w') as z:
            for name in deploy.REQUIRED:
                z.writestr(name, b'\x7fELF' if name == 'football' else b'v1')

    def test_good_release(self):
        data = self.archive.read_bytes()
        deploy.receive(io.BytesIO(data), self.live/'copy.zip', hashlib.sha256(data).hexdigest())
        deploy.unpack(self.archive, self.new, 'v1')
        deploy.activate(self.live, self.new, 1, lambda: None)
        self.assertTrue((self.live/'current').samefile(self.new))
        self.assertTrue((self.live/'previous').samefile(self.old))

    def test_restart_failure(self):
        attempts = []
        def restart():
            attempts.append((self.live/'current').resolve())
            if len(attempts) == 1:
                raise RuntimeError('unhealthy')
        with self.assertRaises(RuntimeError):
            deploy.activate(self.live, self.new, 1, restart)
        self.assertEqual(attempts, [self.new.resolve(), self.old.resolve()])

    def test_active_page_requires_script(self):
        with zipfile.ZipFile(self.archive, 'w') as z:
            for name in deploy.REQUIRED:
                data = b'\x7fELF' if name == 'football' else b'v1'
                if name == 'public/download/index.html':
                    data = b'<script defer src="site.js"></script>'
                z.writestr(name, data)
        with self.assertRaisesRegex(ValueError, 'site.js'):
            deploy.unpack(self.archive, self.new, 'v1')

    def test_schema_stop(self):
        with self.assertRaisesRegex(ValueError, 'migration'):
            deploy.unpack(self.archive, self.new, 'older')
        self.assertTrue((self.live/'current').samefile(self.old))

    def test_corrupt(self):
        with self.assertRaisesRegex(ValueError, 'checksum'):
            deploy.receive(io.BytesIO(b'bad'), self.live/'bad.zip', '0'*64)

    def test_stale(self):
        (self.old/'run').write_text('100')
        with self.assertRaisesRegex(RuntimeError, 'stale'):
            deploy.activate(self.live, self.new, 10, self.fail)

    def test_bad_path(self):
        with zipfile.ZipFile(self.archive, 'a') as z:
            z.writestr('public/play/../../../oops', b'bad')
        with self.assertRaisesRegex(ValueError, 'path'):
            deploy.unpack(self.archive, self.new, 'v1')
        self.assertFalse((self.live/'oops').exists())
