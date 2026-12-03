import unittest

from flashclicker import linux_input as li


class LinuxInputTests(unittest.TestCase):
    def test_ioctl_numbers_match_kernel_headers(self):
        self.assertEqual(li.UI_SET_EVBIT, 0x40045564)
        self.assertEqual(li.UI_SET_KEYBIT, 0x40045565)
        self.assertEqual(li.UI_SET_RELBIT, 0x40045566)
        self.assertEqual(li.UI_DEV_CREATE, 0x5501)
        self.assertEqual(li.UI_DEV_DESTROY, 0x5502)
        self.assertEqual(li.UI_DEV_SETUP, 0x405C5503)
        self.assertEqual(li.EVENT.size, 24)

    def test_has_key_reads_sysfs_bitmask(self):
        # Palabra baja con los bits 30 (A) y 59 (F1) activos; la alta, BTN_LEFT (0x110 = 272)
        low = (1 << 30) | (1 << 59)
        words = ["0", "0", "10000", "0", "0", "0", format(low, "x")]  # 272 = 4*64 + 16: 5.ª palabra por el final
        caps = " ".join(words)
        self.assertTrue(li._has_key(caps, li.KEY_A))
        self.assertTrue(li._has_key(caps, li.KEY_F1))
        self.assertTrue(li._has_key(caps, li.BTN_LEFT))
        self.assertFalse(li._has_key(caps, li.KEY_ESC))
        self.assertFalse(li._has_key("0", 500))

    def test_key_names(self):
        self.assertEqual(li.key_name(64), "KEY_F6")
        self.assertEqual(li.key_name(30), "KEY_A")
        self.assertEqual(li.key_name(2), "KEY_1")
        self.assertEqual(li.key_name(88), "KEY_F12")
        self.assertEqual(li.key_name(194), "KEY_F24")
        self.assertEqual(li.key_name(999), "KEY_999")


if __name__ == "__main__":
    unittest.main()
