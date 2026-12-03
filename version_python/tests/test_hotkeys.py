import unittest

from flashclicker.hotkeys import ComboTracker, make_combo, pretty_key

F6, A, LCTRL, RCTRL, LSHIFT, LALT = 64, 30, 29, 97, 42, 56


class ComboTests(unittest.TestCase):
    def test_plain_key(self):
        t = ComboTracker()
        self.assertEqual(t.feed("kb", F6, 1), "KEY_F6")
        self.assertIsNone(t.feed("kb", F6, 2))  # mantenerla pulsada no repite
        self.assertIsNone(t.feed("kb", F6, 0))

    def test_modifiers_in_fixed_order(self):
        t = ComboTracker()
        t.feed("kb", LSHIFT, 1)
        t.feed("kb", RCTRL, 1)
        self.assertEqual(t.feed("kb", F6, 1), "Ctrl+Shift+KEY_F6")
        t.feed("kb", LSHIFT, 0)
        self.assertEqual(t.feed("kb", F6, 1), "Ctrl+KEY_F6")
        t.feed("kb", RCTRL, 0)
        self.assertEqual(t.feed("kb", F6, 1), "KEY_F6")

    def test_modifier_alone_is_not_a_hotkey(self):
        t = ComboTracker()
        self.assertIsNone(t.feed("kb", LCTRL, 1))
        self.assertIsNone(t.feed("kb", LCTRL, 0))

    def test_modifier_on_other_keyboard_counts(self):
        t = ComboTracker()
        t.feed("kb1", LALT, 1)
        self.assertEqual(t.feed("kb2", A, 1), "Alt+KEY_A")
        t.forget("kb1")  # se desconecta con Alt pulsado
        self.assertEqual(t.feed("kb2", A, 1), "KEY_A")

    def test_make_and_pretty(self):
        self.assertEqual(make_combo({"Super", "Alt"}, "KEY_X"), "Alt+Super+KEY_X")
        self.assertEqual(pretty_key("Ctrl+Alt+KEY_F6"), "Ctrl+Alt+F6")
        self.assertEqual(pretty_key("KEY_F7"), "F7")
        self.assertEqual(pretty_key("KEY_KPPLUS"), "KPPLUS")


if __name__ == "__main__":
    unittest.main()
