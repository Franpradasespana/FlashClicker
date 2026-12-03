import tempfile
import unittest
from pathlib import Path

from flashclicker import config
from flashclicker.config import Config


class ConfigTests(unittest.TestCase):
    def test_roundtrip(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "c.json"
            cfg = Config(button="right", clicks=3, interval_ms=25, use_duration=True,
                         duration=2.5, duration_unit="min", start_key="KEY_F8", stop_key="KEY_F9")
            config.save(cfg, p)
            self.assertEqual(config.load(p), cfg)

    def test_missing_or_broken_file_gives_defaults(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "c.json"
            self.assertEqual(config.load(p), Config())
            p.write_text("{no json")
            self.assertEqual(config.load(p), Config())

    def test_normalized_clamps(self):
        c = Config(button="side", clicks=0, interval_ms=-5, duration_unit="days").normalized()
        self.assertEqual((c.button, c.clicks, c.interval_ms, c.duration_unit), ("left", 1, 1, "s"))

    def test_duration_seconds(self):
        self.assertIsNone(Config(use_duration=False).duration_seconds())
        self.assertEqual(Config(use_duration=True, duration=2, duration_unit="min").duration_seconds(), 120)

    def test_clicks_per_second(self):
        self.assertEqual(Config(clicks=2, interval_ms=100).clicks_per_second(), 20)


if __name__ == "__main__":
    unittest.main()
