"""Version parsing and release notes regression tests."""
import struct
import unittest

from scripts.build_resources import parse_version, version_info
from scripts.release_notes import notes


class VersionTests(unittest.TestCase):
    def test_stable(self):
        for version, expected in [
            ('0.36.0', (0, 36, 0, 0)),
            ('0.36.1', (0, 36, 1, 0)),
            ('1.0.0', (1, 0, 0, 0)),
            ('0.37.0-beta.1', (0, 37, 0, 0)),
        ]:
            with self.subTest(version=version):
                self.assertEqual(parse_version(version), (version, expected))
                resource = version_info(version, expected)
                self.assertIn((version + '\0').encode('utf-16le'), resource)
                file_version = '.'.join(map(str, expected))
                self.assertIn((file_version + '\0').encode('utf-16le'), resource)
                fixed = struct.unpack_from('<13I', resource, resource.index(b'\xbd\x04\xef\xfe'))
                self.assertEqual(fixed[2:6], ((expected[0] << 16) | expected[1], expected[2] << 16,
                                             (expected[0] << 16) | expected[1], expected[2] << 16))
                self.assertEqual(fixed[7], 2 if '-' in version else 0)

    def test_invalid(self):
        for version in ('35.0', '0.036.0', '0.36.00', '0.65536.0', 'v0.36.0',
                        '0.36.0-beta.01', '0.36.0-', '0.36.0-beta..1'):
            with self.subTest(version=version), self.assertRaises(ValueError):
                parse_version(version)

    def test_notes(self):
        for heading, tag in [('V0.36.0', 'v0.36.0'), ('V0.36.1', 'v0.36.1'),
                             ('V0.37.0-beta.1', 'v0.37.0-beta.1'), ('V35', 'v35.0')]:
            with self.subTest(tag=tag):
                self.assertIn('- Change', notes(heading + ' — Title\n- Change\n\n', tag))
        with self.assertRaises(ValueError):
            notes('V0.36 — Title\n- Change\n', 'v0.36.0')
