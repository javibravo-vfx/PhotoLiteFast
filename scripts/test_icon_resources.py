"""Check that every Windows icon resource and ICO entry agrees."""
import struct
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SIZES = (16, 24, 32, 48, 64, 128, 256)


class IconResourcesTest(unittest.TestCase):
    def test_icon_group_and_ico(self):
        group = (ROOT / 'resources' / 'group.bin').read_bytes()
        ico = (ROOT / 'assets' / 'FotosLite.ico').read_bytes()
        self.assertEqual(struct.unpack_from('<HHH', group), (0, 1, len(SIZES)))
        self.assertEqual(struct.unpack_from('<HHH', ico), (0, 1, len(SIZES)))
        self.assertEqual(len(group), 6 + 14 * len(SIZES))
        expected_offset = 6 + 16 * len(SIZES)
        for index, size in enumerate(SIZES):
            with self.subTest(size=size):
                data = (ROOT / 'assets' / f'icon{size}.png').read_bytes()
                self.assertEqual(data[:8], b'\x89PNG\r\n\x1a\n')
                self.assertEqual(struct.unpack_from('>II', data, 16), (size, size))
                self.assertEqual(data[25], 6)  # RGBA
                dimension = size % 256
                self.assertEqual(
                    struct.unpack_from('<BBBBHHIH', group, 6 + 14 * index),
                    (dimension, dimension, 0, 0, 1, 32, len(data), index + 1),
                )
                self.assertEqual(
                    struct.unpack_from('<BBBBHHII', ico, 6 + 16 * index),
                    (dimension, dimension, 0, 0, 1, 32, len(data), expected_offset),
                )
                self.assertEqual(ico[expected_offset:expected_offset + len(data)], data)
                expected_offset += len(data)
        self.assertEqual(len(ico), expected_offset)


if __name__ == '__main__':
    unittest.main()
