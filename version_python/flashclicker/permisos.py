"""Permisos de teclado y ratón virtual, concedidos desde la propia aplicación.

Instala una regla de udev con la etiqueta «uaccess»: el sistema da acceso a
/dev/uinput y a los teclados al usuario que tiene la sesión abierta en ese
momento. Se aplica al instante, sin cerrar sesión ni tocar grupos.
La contraseña la pide la ventana estándar del sistema (pkexec / polkit).
"""

from __future__ import annotations

import os
import shutil
import subprocess

RULE_PATH = "/etc/udev/rules.d/70-flashclicker.rules"
MODULES_PATH = "/etc/modules-load.d/flashclicker-uinput.conf"

# Tiene que ir antes de 73-seat-late.rules, que es la que aplica «uaccess».
RULE = (
    "# FlashClicker: ratón virtual y lectura de teclas para el usuario de la sesión\n"
    'KERNEL=="uinput", SUBSYSTEM=="misc", OPTIONS+="static_node=uinput", TAG+="uaccess"\n'
    'SUBSYSTEM=="input", KERNEL=="event*", ENV{ID_INPUT_KEYBOARD}=="1", TAG+="uaccess"\n'
)

SCRIPT = f"""set -e
printf '%s' '{RULE}' > {RULE_PATH}
echo uinput > {MODULES_PATH}
modprobe uinput || true
udevadm control --reload-rules
udevadm trigger --subsystem-match=misc --sysname-match=uinput
udevadm trigger --subsystem-match=input --action=change
udevadm settle --timeout=5 || true
"""

UNDO_SCRIPT = f"""rm -f {RULE_PATH} {MODULES_PATH}
udevadm control --reload-rules
udevadm trigger --subsystem-match=misc --sysname-match=uinput
udevadm trigger --subsystem-match=input --action=change
"""


def have_uinput() -> bool:
    return os.access("/dev/uinput", os.R_OK | os.W_OK)


def have_keyboards() -> bool:
    from flashclicker.hotkeys import can_read_keyboards

    try:
        return can_read_keyboards()
    except Exception:
        return False


def ok() -> bool:
    return have_uinput() and have_keyboards()


def pkexec_available() -> bool:
    return shutil.which("pkexec") is not None


def _run_as_root(script: str) -> tuple[bool, str]:
    if not pkexec_available():
        return False, "No se encuentra pkexec en el sistema."
    try:
        res = subprocess.run(
            ["pkexec", "/bin/sh", "-c", script],
            capture_output=True, text=True, timeout=300,
        )
    except (OSError, subprocess.TimeoutExpired) as exc:
        return False, str(exc)
    if res.returncode in (126, 127):
        return False, "Cancelado: no se introdujo la contraseña."
    if res.returncode != 0:
        return False, (res.stderr or res.stdout).strip() or f"código {res.returncode}"
    return True, ""


def grant() -> tuple[bool, str]:
    """Pide la contraseña y concede los permisos. Devuelve (ok, mensaje de error)."""
    done, err = _run_as_root(SCRIPT)
    if not done:
        return False, err
    if not ok():
        return False, "Se instaló la regla pero el permiso aún no se ve. Prueba a reiniciar el equipo."
    return True, ""


def revoke() -> tuple[bool, str]:
    return _run_as_root(UNDO_SCRIPT)
