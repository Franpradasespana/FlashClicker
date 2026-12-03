"""Acceso directo a la entrada de Linux, sin librerías externas.

- VirtualMouse: ratón virtual en /dev/uinput (para hacer los clics).
- list_keyboards / Keyboard: lectura de teclas de /dev/input/event*.
"""

from __future__ import annotations

import fcntl
import glob
import os
import struct
import time
from pathlib import Path

# --- constantes de <linux/input-event-codes.h> ---
EV_SYN, EV_KEY, EV_REL = 0x00, 0x01, 0x02
SYN_REPORT = 0
REL_X, REL_Y, REL_WHEEL = 0x00, 0x01, 0x08
BTN_LEFT, BTN_RIGHT, BTN_MIDDLE = 0x110, 0x111, 0x112
KEY_ESC, KEY_A, KEY_F1 = 1, 30, 59
BUS_VIRTUAL = 0x06

# struct input_event { struct timeval time; __u16 type; __u16 code; __s32 value; }
EVENT = struct.Struct("llHHi")


# --- ioctl de <linux/uinput.h> ---
def _ioc(direction: int, nr: int, size: int) -> int:
    return (direction << 30) | (size << 16) | (ord("U") << 8) | nr


_IOC_NONE, _IOC_WRITE = 0, 1
# struct uinput_setup { struct input_id id (4 x u16); char name[80]; __u32 ff_effects_max; }
UINPUT_SETUP = struct.Struct("4H80sI")
UI_DEV_CREATE = _ioc(_IOC_NONE, 1, 0)
UI_DEV_DESTROY = _ioc(_IOC_NONE, 2, 0)
UI_DEV_SETUP = _ioc(_IOC_WRITE, 3, UINPUT_SETUP.size)
UI_SET_EVBIT = _ioc(_IOC_WRITE, 100, 4)
UI_SET_KEYBIT = _ioc(_IOC_WRITE, 101, 4)
UI_SET_RELBIT = _ioc(_IOC_WRITE, 102, 4)


class VirtualMouse:
    """Ratón virtual del kernel. Lanza PermissionError si no hay acceso a /dev/uinput."""

    def __init__(self, name: str) -> None:
        self._fd = os.open("/dev/uinput", os.O_WRONLY | os.O_NONBLOCK)
        try:
            fcntl.ioctl(self._fd, UI_SET_EVBIT, EV_KEY)
            for btn in (BTN_LEFT, BTN_RIGHT, BTN_MIDDLE):
                fcntl.ioctl(self._fd, UI_SET_KEYBIT, btn)
            fcntl.ioctl(self._fd, UI_SET_EVBIT, EV_REL)
            for rel in (REL_X, REL_Y, REL_WHEEL):
                fcntl.ioctl(self._fd, UI_SET_RELBIT, rel)
            setup = UINPUT_SETUP.pack(BUS_VIRTUAL, 0x1, 0x1, 1, name.encode()[:79], 0)
            fcntl.ioctl(self._fd, UI_DEV_SETUP, setup)
            fcntl.ioctl(self._fd, UI_DEV_CREATE)
        except OSError:
            os.close(self._fd)
            raise

    def _emit(self, etype: int, code: int, value: int) -> None:
        os.write(self._fd, EVENT.pack(0, 0, etype, code, value))

    def click(self, button_code: int) -> None:
        self._emit(EV_KEY, button_code, 1)
        self._emit(EV_SYN, SYN_REPORT, 0)
        self._emit(EV_KEY, button_code, 0)
        self._emit(EV_SYN, SYN_REPORT, 0)

    def close(self) -> None:
        if self._fd >= 0:
            try:
                fcntl.ioctl(self._fd, UI_DEV_DESTROY)
            finally:
                os.close(self._fd)
                self._fd = -1


# --- teclados ---
def _has_key(bitmask_hex: str, code: int) -> bool:
    """/sys/.../capabilities/key: palabras hex de 64 bits, la más alta primero."""
    words = bitmask_hex.split()
    bits = 64 if struct.calcsize("l") == 8 else 32
    idx = len(words) - 1 - code // bits
    return 0 <= idx < len(words) and bool(int(words[idx], 16) >> (code % bits) & 1)


class Keyboard:
    def __init__(self, path: str, name: str) -> None:
        self.path = path
        self.name = name
        self.fd = os.open(path, os.O_RDONLY | os.O_NONBLOCK)

    def read_key_events(self) -> list[tuple[int, int]]:
        """(código, valor) de cada tecla: valor 1 = pulsada, 0 = soltada, 2 = repetición."""
        try:
            data = os.read(self.fd, EVENT.size * 64)
        except BlockingIOError:
            return []
        keys = []
        for off in range(0, len(data) - EVENT.size + 1, EVENT.size):
            _, _, etype, code, value = EVENT.unpack_from(data, off)
            if etype == EV_KEY:
                keys.append((code, value))
        return keys

    def close(self) -> None:
        os.close(self.fd)


def list_keyboards(exclude_name: str = "") -> list[Keyboard]:
    """Abre los dispositivos que parecen teclados (tienen tecla A o F1)."""
    found = []
    for path in sorted(glob.glob("/dev/input/event*")):
        sysdev = Path("/sys/class/input") / os.path.basename(path) / "device"
        try:
            name = (sysdev / "name").read_text().strip()
            caps = (sysdev / "capabilities" / "key").read_text()
        except OSError:
            continue
        if name == exclude_name or not (_has_key(caps, KEY_A) or _has_key(caps, KEY_F1)):
            continue
        try:
            found.append(Keyboard(path, name))
        except OSError:
            continue
    return found


# --- nombres de teclas (mismo formato que el kernel: KEY_F6, KEY_A...) ---
_NAMES = {
    1: "ESC", 14: "BACKSPACE", 15: "TAB", 28: "ENTER", 29: "LEFTCTRL", 42: "LEFTSHIFT",
    54: "RIGHTSHIFT", 56: "LEFTALT", 57: "SPACE", 58: "CAPSLOCK", 69: "NUMLOCK",
    70: "SCROLLLOCK", 97: "RIGHTCTRL", 99: "SYSRQ", 100: "RIGHTALT", 102: "HOME",
    103: "UP", 104: "PAGEUP", 105: "LEFT", 106: "RIGHT", 107: "END", 108: "DOWN",
    109: "PAGEDOWN", 110: "INSERT", 111: "DELETE", 119: "PAUSE", 125: "LEFTMETA",
    126: "RIGHTMETA", 127: "COMPOSE", 12: "MINUS", 13: "EQUAL", 26: "LEFTBRACE",
    27: "RIGHTBRACE", 39: "SEMICOLON", 40: "APOSTROPHE", 41: "GRAVE", 43: "BACKSLASH",
    51: "COMMA", 52: "DOT", 53: "SLASH", 86: "102ND",
    55: "KPASTERISK", 74: "KPMINUS", 78: "KPPLUS", 83: "KPDOT", 96: "KPENTER", 98: "KPSLASH",
    71: "KP7", 72: "KP8", 73: "KP9", 75: "KP4", 76: "KP5", 77: "KP6",
    79: "KP1", 80: "KP2", 81: "KP3", 82: "KP0",
}
for _i, _c in enumerate("1234567890"):
    _NAMES[2 + _i] = _c
for _row, _start in (("QWERTYUIOP", 16), ("ASDFGHJKL", 30), ("ZXCVBNM", 44)):
    for _i, _c in enumerate(_row):
        _NAMES[_start + _i] = _c
for _i in range(10):
    _NAMES[59 + _i] = f"F{_i + 1}"                      # F1-F10
_NAMES.update({87: "F11", 88: "F12"})
for _i in range(12):
    _NAMES[183 + _i] = f"F{_i + 13}"                    # F13-F24


def key_name(code: int) -> str:
    return "KEY_" + _NAMES.get(code, str(code))


def wait_for_device(name: str, timeout: float = 1.0) -> None:
    """Espera a que el escritorio vea el dispositivo virtual recién creado."""
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        try:
            if f'Name="{name}"' in Path("/proc/bus/input/devices").read_text():
                time.sleep(0.15)
                return
        except OSError:
            return
        time.sleep(0.05)
