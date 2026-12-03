import threading
import time
import unittest

from flashclicker.clicker import Clicker, run_clicks
from flashclicker.config import Config


class FakeBackend:
    def __init__(self):
        self.clicks = []
        self.closed = False

    def click(self, button):
        self.clicks.append(button)

    def close(self):
        self.closed = True


class RunClicksTests(unittest.TestCase):
    def test_duration_limits_clicks(self):
        b = FakeBackend()
        cfg = Config(button="right", clicks=2, interval_ms=20, use_duration=True,
                     duration=0.2, duration_unit="s")
        t0 = time.monotonic()
        total = run_clicks(cfg, b, threading.Event())
        elapsed = time.monotonic() - t0
        self.assertAlmostEqual(elapsed, 0.2, delta=0.08)
        # 0,2 s / 20 ms = 10 tandas de 2 clics (margen por el planificador)
        self.assertTrue(16 <= total <= 24, total)
        self.assertEqual(len(b.clicks), total)
        self.assertEqual(set(b.clicks), {"right"})

    def test_stop_event_ends_infinite_run(self):
        b = FakeBackend()
        stop = threading.Event()
        threading.Timer(0.15, stop.set).start()
        t0 = time.monotonic()
        run_clicks(Config(interval_ms=1000), b, stop)
        # Para enseguida aunque el intervalo sea de 1 s
        self.assertLess(time.monotonic() - t0, 0.4)
        self.assertEqual(len(b.clicks), 1)

    def test_reports_final_count(self):
        seen = []
        run_clicks(Config(interval_ms=10, use_duration=True, duration=0.05), FakeBackend(),
                   threading.Event(), on_count=seen.append)
        self.assertTrue(seen and seen[-1] >= 3)


    def test_click_limit_stops_exactly(self):
        b = FakeBackend()
        cfg = Config(clicks=3, interval_ms=1, use_max_clicks=True, max_clicks=10)
        self.assertEqual(run_clicks(cfg, b, threading.Event()), 10)
        self.assertEqual(len(b.clicks), 10)  # la última tanda solo hace 1

    def test_middle_button(self):
        b = FakeBackend()
        run_clicks(Config(button="middle", use_max_clicks=True, max_clicks=2), b, threading.Event())
        self.assertEqual(b.clicks, ["middle", "middle"])


class ClickerTests(unittest.TestCase):
    def test_start_stop_and_finished_callback(self):
        b = FakeBackend()
        done = threading.Event()
        result = []
        c = Clicker(backend_factory=lambda: b,
                    on_finished=lambda n: (result.append(n), done.set()))
        self.assertTrue(c.start(Config(interval_ms=5)))
        self.assertFalse(c.start(Config()))  # ya está en marcha
        time.sleep(0.05)
        c.stop()
        self.assertTrue(done.wait(1))
        self.assertGreater(result[0], 0)
        c.close()
        self.assertTrue(b.closed)


if __name__ == "__main__":
    unittest.main()
