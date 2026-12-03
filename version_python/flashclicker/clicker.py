"""Motor de clics.

Los clics se envían con un ratón virtual de /dev/uinput, así que funcionan
igual en X11 que en Wayland (GNOME, KDE...). El clic se hace donde esté el
puntero en ese momento.
"""

from __future__ import annotations

import threading
import time
from typing import Callable, Protocol

from flashclicker.config import Config

VIRTUAL_MOUSE_NAME = "FlashClicker virtual mouse"


class ClickBackend(Protocol):
    def click(self, button: str) -> None: ...
    def close(self) -> None: ...


class UInputBackend:
    """Ratón virtual del kernel (necesita permiso de escritura en /dev/uinput)."""

    def __init__(self) -> None:
        from flashclicker.linux_input import VirtualMouse, wait_for_device

        self._mouse = VirtualMouse(VIRTUAL_MOUSE_NAME)
        wait_for_device(VIRTUAL_MOUSE_NAME)

    def click(self, button: str) -> None:
        from flashclicker.linux_input import BTN_LEFT, BTN_MIDDLE, BTN_RIGHT

        code = {"right": BTN_RIGHT, "middle": BTN_MIDDLE}.get(button, BTN_LEFT)
        self._mouse.click(code)

    def close(self) -> None:
        self._mouse.close()


def run_clicks(
    cfg: Config,
    backend: ClickBackend,
    stop: threading.Event,
    on_count: Callable[[int], None] | None = None,
    clock: Callable[[], float] = time.monotonic,
) -> int:
    """Hace tandas de `cfg.clicks` clics cada `cfg.interval_ms` ms.

    Termina cuando se activa `stop`, se agota la duración o se llega al
    límite de clics (lo que pase antes).
    Devuelve el número total de clics hechos.
    """
    cfg = cfg.normalized()
    interval = cfg.interval_ms / 1000.0
    duration = cfg.duration_seconds()
    limit = cfg.click_limit()
    start = clock()
    end = start + duration if duration is not None else None
    next_tick = start
    total = 0
    last_report = start

    while not stop.is_set():
        now = clock()
        if end is not None and now >= end:
            break
        batch = cfg.clicks if limit is None else min(cfg.clicks, limit - total)
        for _ in range(batch):
            backend.click(cfg.button)
        total += batch
        if limit is not None and total >= limit:
            break

        if on_count and now - last_report >= 0.1:
            on_count(total)
            last_report = now

        next_tick += interval
        now = clock()
        if next_tick < now - interval:
            # Vamos con retraso (sistema cargado): no intentamos recuperar en ráfaga.
            next_tick = now
        wait_until = next_tick if end is None else min(next_tick, end)
        wait = wait_until - now
        if wait > 0:
            stop.wait(wait)

    if on_count:
        on_count(total)
    return total


class Clicker:
    """Lanza y para el bucle de clics en un hilo aparte."""

    def __init__(
        self,
        backend_factory: Callable[[], ClickBackend] = UInputBackend,
        on_count: Callable[[int], None] | None = None,
        on_finished: Callable[[int], None] | None = None,
    ) -> None:
        self._backend_factory = backend_factory
        self._backend: ClickBackend | None = None
        self._on_count = on_count
        self._on_finished = on_finished
        self._stop = threading.Event()
        self._thread: threading.Thread | None = None
        self._lock = threading.Lock()

    def ensure_backend(self) -> None:
        """Crea el ratón virtual (lanza PermissionError/OSError si no hay permiso)."""
        if self._backend is None:
            self._backend = self._backend_factory()

    @property
    def running(self) -> bool:
        return self._thread is not None and self._thread.is_alive()

    def start(self, cfg: Config) -> bool:
        with self._lock:
            if self.running:
                return False
            self.ensure_backend()
            self._stop.clear()
            self._thread = threading.Thread(
                target=self._run, args=(cfg,), name="flashclicker-clicks", daemon=True
            )
            self._thread.start()
            return True

    def stop(self) -> None:
        self._stop.set()

    def _run(self, cfg: Config) -> None:
        total = 0
        try:
            assert self._backend is not None
            total = run_clicks(cfg, self._backend, self._stop, self._on_count)
        finally:
            if self._on_finished:
                self._on_finished(total)

    def close(self) -> None:
        self.stop()
        if self._thread is not None:
            self._thread.join(timeout=2)
        if self._backend is not None:
            self._backend.close()
            self._backend = None
