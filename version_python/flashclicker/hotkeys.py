"""Teclas globales leídas directamente de los teclados (/dev/input/event*).

Así funcionan aunque la ventana no tenga el foco y también en Wayland, donde
las aplicaciones no pueden escuchar el teclado de otras ventanas.
"""

from __future__ import annotations

import select
import threading
import time
from typing import Callable

from flashclicker.clicker import VIRTUAL_MOUSE_NAME
from flashclicker.linux_input import Keyboard, key_name, list_keyboards

RESCAN_SECONDS = 2.0

# Teclas modificadoras (izquierda y derecha cuentan igual).
MODIFIERS = {29: "Ctrl", 97: "Ctrl", 56: "Alt", 100: "Alt",
             42: "Shift", 54: "Shift", 125: "Super", 126: "Super"}
MODIFIER_ORDER = ("Ctrl", "Alt", "Shift", "Super")


def make_combo(mods: set[str], key: str) -> str:
    """{"Shift","Ctrl"}, "KEY_F6" -> "Ctrl+Shift+KEY_F6" (orden fijo)."""
    return "+".join([m for m in MODIFIER_ORDER if m in mods] + [key])


def pretty_key(combo: str) -> str:
    """Ctrl+KEY_F6 -> Ctrl+F6, KEY_F6 -> F6."""
    parts = combo.split("+")
    key = parts[-1]
    parts[-1] = key[4:] if key.startswith("KEY_") else key
    return "+".join(parts)


class ComboTracker:
    """Sigue qué modificadores están pulsados (en todos los teclados) y
    devuelve la combinación completa cuando se pulsa una tecla normal."""

    def __init__(self) -> None:
        self._held: dict[str, set[int]] = {}

    def feed(self, source: str, code: int, value: int) -> str | None:
        if code in MODIFIERS:
            held = self._held.setdefault(source, set())
            if value == 1:
                held.add(code)
            elif value == 0:
                held.discard(code)
            return None
        if value != 1:  # soltar o repetición por mantenerla pulsada
            return None
        mods = {MODIFIERS[c] for held in self._held.values() for c in held}
        return make_combo(mods, key_name(code))

    def forget(self, source: str) -> None:
        """Teclado desconectado: olvidar sus modificadores."""
        self._held.pop(source, None)


def can_read_keyboards() -> bool:
    kbs = list_keyboards(VIRTUAL_MOUSE_NAME)
    for kb in kbs:
        kb.close()
    return bool(kbs)


class HotkeyListener:
    """Avisa por `on_key(combinación)` de cada tecla o combinación pulsada
    (p. ej. "KEY_F6" o "Ctrl+Shift+KEY_F6") en cualquier teclado.

    Con `capture_next(cb)` la siguiente tecla pulsada se entrega a `cb` en lugar
    de a `on_key` (para asignar teclas desde la interfaz).
    """

    def __init__(self, on_key: Callable[[str], None]) -> None:
        self._on_key = on_key
        self._capture: Callable[[str], None] | None = None
        self._lock = threading.Lock()
        self._stop = threading.Event()
        self._thread = threading.Thread(
            target=self._loop, name="flashclicker-hotkeys", daemon=True
        )
        self._devices: dict[int, Keyboard] = {}
        self._tracker = ComboTracker()

    def start(self) -> None:
        self._thread.start()

    def stop(self) -> None:
        self._stop.set()
        self._thread.join(timeout=RESCAN_SECONDS + 1)
        for dev in self._devices.values():
            dev.close()
        self._devices.clear()

    def capture_next(self, cb: Callable[[str], None] | None) -> None:
        with self._lock:
            self._capture = cb

    def _rescan(self) -> None:
        known = {d.path for d in self._devices.values()}
        for dev in list_keyboards(VIRTUAL_MOUSE_NAME):
            if dev.path in known:
                dev.close()
            else:
                self._devices[dev.fd] = dev

    def _loop(self) -> None:
        last_scan = 0.0
        while not self._stop.is_set():
            if time.monotonic() - last_scan > RESCAN_SECONDS:
                self._rescan()
                last_scan = time.monotonic()
            if not self._devices:
                self._stop.wait(RESCAN_SECONDS)
                continue
            try:
                ready, _, _ = select.select(list(self._devices), [], [], 0.5)
            except (OSError, ValueError):
                ready = []
            for fd in ready:
                dev = self._devices.get(fd)
                if dev is None:
                    continue
                try:
                    events = dev.read_key_events()
                except OSError:  # teclado desconectado
                    dev.close()
                    self._devices.pop(fd, None)
                    self._tracker.forget(dev.path)
                    continue
                for code, value in events:
                    combo = self._tracker.feed(dev.path, code, value)
                    if combo:
                        self._dispatch(combo)

    def _dispatch(self, name: str) -> None:
        with self._lock:
            cb, self._capture = self._capture, None
        (cb or self._on_key)(name)
