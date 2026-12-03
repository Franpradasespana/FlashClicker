"""Interfaz gráfica de FlashClicker (GTK 4, la que ya trae el sistema)."""

from __future__ import annotations

import sys
import threading
from pathlib import Path

import gi

gi.require_version("Gtk", "4.0")
gi.require_version("Gdk", "4.0")
from gi.repository import Gdk, GLib, Gtk, Pango  # noqa: E402

from flashclicker import __version__, config, permisos  # noqa: E402
from flashclicker.clicker import Clicker  # noqa: E402
from flashclicker.config import MAX_CLICKS, MAX_INTERVAL_MS, MAX_TOTAL_CLICKS, Config  # noqa: E402
from flashclicker.hotkeys import HotkeyListener, pretty_key  # noqa: E402

APP_ID = "io.github.flashclicker"
UNITS = ["s", "min", "h"]
UNIT_LABELS = ["segundos", "minutos", "horas"]

PERMISOS_AYUDA = (
    "FlashClicker necesita permiso para hacer clics y leer las teclas de "
    "inicio/parada. Pulsa «Dar permiso» e introduce tu contraseña (solo la primera vez)."
)

CSS = b"""
.aviso { background: #fff3cd; color: #664d03; border-radius: 6px; padding: 8px; }
.aviso button { background: #ffe69c; color: #664d03; }
.gris { opacity: 0.6; }
.estado { font-weight: bold; }
.activo { color: #1a7f37; }
"""


def ui(func, *args):
    """Ejecuta `func` en el hilo de la interfaz (desde un hilo de fondo)."""
    GLib.idle_add(lambda: func(*args) and False)


def frame(title: str, child: Gtk.Widget) -> Gtk.Frame:
    f = Gtk.Frame(label=title)
    child.set_margin_top(6)
    child.set_margin_bottom(8)
    child.set_margin_start(10)
    child.set_margin_end(10)
    f.set_child(child)
    return f


def hbox(*widgets: Gtk.Widget, spacing: int = 6) -> Gtk.Box:
    box = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=spacing)
    for w in widgets:
        box.append(w)
    return box


class MainWindow(Gtk.ApplicationWindow):
    def __init__(self, app: Gtk.Application) -> None:
        super().__init__(application=app, title=f"FlashClicker {__version__}")
        self.set_resizable(False)
        self.cfg = config.load()
        self.clicker = Clicker(
            on_count=lambda n: ui(self._on_count, n),
            on_finished=lambda n: ui(self._on_finished, n),
        )
        self.listener: HotkeyListener | None = None
        self._capturing: str | None = None  # "start" | "stop"
        self._loading = True

        self._build()
        self._load_into_widgets()
        self._loading = False
        self._start_listener()
        self.connect("close-request", self._on_close)

    # ---------- construcción ----------
    def _build(self) -> None:
        root = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        for side in ("top", "bottom", "start", "end"):
            getattr(root, f"set_margin_{side}")(12)
        self.set_child(root)

        # Botón del ratón
        self.rb_left = Gtk.CheckButton(label="Izquierdo")
        self.rb_middle = Gtk.CheckButton(label="Central", group=self.rb_left)
        self.rb_right = Gtk.CheckButton(label="Derecho", group=self.rb_left)
        self.radio_button = {"left": self.rb_left, "middle": self.rb_middle,
                             "right": self.rb_right}
        self.box_btn = frame(
            "Botón", hbox(self.rb_left, self.rb_middle, self.rb_right, spacing=16)
        )
        root.append(self.box_btn)

        # Velocidad
        self.sp_clicks = Gtk.SpinButton.new_with_range(1, MAX_CLICKS, 1)
        self.sp_interval = Gtk.SpinButton.new_with_range(1, MAX_INTERVAL_MS, 10)
        self.lb_rate = Gtk.Label(hexpand=True, xalign=1)
        self.lb_rate.add_css_class("gris")
        speed = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
        speed.append(hbox(self.sp_clicks, Gtk.Label(label="clic(s) cada"), self.sp_interval,
                          Gtk.Label(label="ms"), self.lb_rate))
        dbl = Gtk.Label(label="Pon 2 clics para hacer doble clic.", xalign=0)
        dbl.add_css_class("gris")
        speed.append(dbl)
        self.box_speed = frame("Velocidad", speed)
        root.append(self.box_speed)

        # Cuándo parar
        self.cb_duration = Gtk.CheckButton(label="Limitar el tiempo")
        self.sp_duration = Gtk.SpinButton.new_with_range(0.1, 99999, 1)
        self.sp_duration.set_digits(1)
        self.dd_unit = Gtk.DropDown.new_from_strings(UNIT_LABELS)
        self.row_duration = hbox(Gtk.Label(label="Activo durante"), self.sp_duration, self.dd_unit)
        self.row_duration.set_margin_start(24)
        dur = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        dur.append(self.cb_duration)
        dur.append(self.row_duration)
        self.cb_max = Gtk.CheckButton(label="Limitar el número de clics")
        self.sp_max = Gtk.SpinButton.new_with_range(1, MAX_TOTAL_CLICKS, 10)
        self.row_max = hbox(Gtk.Label(label="Parar tras"), self.sp_max, Gtk.Label(label="clics"))
        self.row_max.set_margin_start(24)
        dur.append(self.cb_max)
        dur.append(self.row_max)
        hint = Gtk.Label(label="Sin marcar ninguna: hasta pulsar Parar. Con las dos: lo que llegue antes.",
                         xalign=0, wrap=True, max_width_chars=40)
        hint.add_css_class("gris")
        dur.append(hint)
        self.box_dur = frame("Cuándo parar", dur)
        root.append(self.box_dur)

        # Teclas
        self.bt_start_key = Gtk.Button(hexpand=True)
        self.bt_stop_key = Gtk.Button(hexpand=True)
        grid = Gtk.Grid(row_spacing=6, column_spacing=8)
        grid.attach(Gtk.Label(label="Iniciar:", xalign=0), 0, 0, 1, 1)
        grid.attach(self.bt_start_key, 1, 0, 1, 1)
        grid.attach(Gtk.Label(label="Parar:", xalign=0), 0, 1, 1, 1)
        grid.attach(self.bt_stop_key, 1, 1, 1, 1)
        self.lb_same_key = Gtk.Label(
            label="Misma tecla para las dos: cada pulsación alterna.", xalign=0
        )
        self.lb_same_key.add_css_class("gris")
        grid.attach(self.lb_same_key, 0, 2, 2, 1)
        for b in (self.bt_start_key, self.bt_stop_key):
            b.set_tooltip_text(
                "Pulsa aquí y luego la tecla o combinación que quieras, "
                "p. ej. F6 o Ctrl+F6 (Esc cancela)"
            )
        self.box_keys = frame("Teclas (funcionan aunque la ventana no tenga el foco)", grid)
        root.append(self.box_keys)

        # Aviso de permisos
        txt = Gtk.Label(label=PERMISOS_AYUDA, wrap=True, xalign=0, hexpand=True)
        txt.set_max_width_chars(40)
        self.bt_grant = Gtk.Button(label="Dar permiso", valign=Gtk.Align.CENTER)
        self.box_warn = hbox(txt, self.bt_grant, spacing=10)
        self.box_warn.add_css_class("aviso")
        self.box_warn.set_visible(False)
        root.append(self.box_warn)

        # Estado (su propia línea; su texto nunca ensancha la ventana) y botones
        self.lb_status = Gtk.Label(ellipsize=Pango.EllipsizeMode.END, max_width_chars=10)
        self.lb_status.add_css_class("estado")
        root.append(self.lb_status)
        self.bt_start = Gtk.Button(label="Iniciar", hexpand=True)
        self.bt_stop = Gtk.Button(label="Parar", hexpand=True)
        buttons = hbox(self.bt_start, self.bt_stop)
        buttons.set_homogeneous(True)
        root.append(buttons)

        self.settings_widgets = [self.box_btn, self.box_speed, self.box_dur, self.box_keys]

        for w in (self.sp_clicks, self.sp_interval, self.sp_duration, self.sp_max):
            w.connect("value-changed", self._changed)
        self.cb_duration.connect("toggled", self._changed)
        self.cb_max.connect("toggled", self._changed)
        for rb in self.radio_button.values():
            # Solo el que se marca: al cambiar, GTK avisa antes del que se desmarca.
            rb.connect("toggled", lambda w: w.get_active() and self._changed())
        self.dd_unit.connect("notify::selected", self._changed)
        self.bt_start_key.connect("clicked", lambda *_: self._begin_capture("start"))
        self.bt_stop_key.connect("clicked", lambda *_: self._begin_capture("stop"))
        self.bt_grant.connect("clicked", lambda *_: self._grant_permissions())
        self.bt_start.connect("clicked", lambda *_: self.start_clicking())
        self.bt_stop.connect("clicked", lambda *_: self.stop_clicking())

    def _load_into_widgets(self) -> None:
        c = self.cfg
        self.radio_button[c.button].set_active(True)
        self.sp_clicks.set_value(c.clicks)
        self.sp_interval.set_value(c.interval_ms)
        self.cb_duration.set_active(c.use_duration)
        self.cb_max.set_active(c.use_max_clicks)
        self.sp_max.set_value(c.max_clicks)
        self.sp_duration.set_value(c.duration)
        self.dd_unit.set_selected(UNITS.index(c.duration_unit))
        self._refresh()
        self._set_running(False)

    def _start_listener(self) -> None:
        self.box_warn.set_visible(not permisos.ok())
        if self.listener is None and permisos.have_keyboards():
            self.listener = HotkeyListener(lambda name: ui(self._on_hotkey, name))
            self.listener.start()

    def _alert(self, message: str, detail: str = "") -> None:
        Gtk.AlertDialog(message=message, detail=detail).show(self)

    # ---------- permisos ----------
    def _grant_permissions(self) -> None:
        """Pide la contraseña en segundo plano (la ventana sigue respondiendo)."""
        if not self.bt_grant.get_sensitive():
            return
        self.box_warn.set_visible(True)
        self.bt_grant.set_sensitive(False)
        self.bt_grant.set_label("Esperando…")
        threading.Thread(
            target=lambda: ui(self._on_granted, *permisos.grant()), daemon=True
        ).start()

    def _on_granted(self, done: bool, err: str) -> None:
        self.bt_grant.set_sensitive(True)
        self.bt_grant.set_label("Dar permiso")
        if not done:
            self._alert("No se pudo dar el permiso.", err)
        self._start_listener()

    # ---------- configuración ----------
    def _read_widgets(self) -> Config:
        return Config(
            button=next((b for b, rb in self.radio_button.items() if rb.get_active()), "left"),
            clicks=self.sp_clicks.get_value_as_int(),
            interval_ms=self.sp_interval.get_value_as_int(),
            use_duration=self.cb_duration.get_active(),
            use_max_clicks=self.cb_max.get_active(),
            max_clicks=self.sp_max.get_value_as_int(),
            duration=round(self.sp_duration.get_value(), 1),
            duration_unit=UNITS[self.dd_unit.get_selected()],
            start_key=self.cfg.start_key,
            stop_key=self.cfg.stop_key,
        ).normalized()

    def _changed(self, *_args) -> None:
        if self._loading:
            return
        self.cfg = self._read_widgets()
        self._refresh()
        config.save(self.cfg)

    def _refresh(self) -> None:
        self.row_duration.set_visible(self.cb_duration.get_active())
        self.row_max.set_visible(self.cb_max.get_active())
        rate = f"≈ {self.cfg.clicks_per_second():,.1f} clics/s".replace(",", ".")
        self.lb_rate.set_label(rate)
        if self._capturing != "start":
            self.bt_start_key.set_label(pretty_key(self.cfg.start_key))
        if self._capturing != "stop":
            self.bt_stop_key.set_label(pretty_key(self.cfg.stop_key))
        self.lb_same_key.set_visible(self.cfg.start_key == self.cfg.stop_key)

    # ---------- asignar teclas ----------
    def _begin_capture(self, which: str) -> None:
        if self.listener is None:
            self._grant_permissions()
            return
        self._capturing = which
        btn = self.bt_start_key if which == "start" else self.bt_stop_key
        btn.set_label("Pulsa la tecla o combinación…")
        self.listener.capture_next(lambda name: ui(self._on_captured, name))

    def _on_captured(self, name: str) -> None:
        which, self._capturing = self._capturing, None
        if name != "KEY_ESC" and which:
            setattr(self.cfg, f"{which}_key", name)
            config.save(self.cfg)
        self._refresh()

    # ---------- marcha / paro ----------
    def _on_hotkey(self, name: str) -> None:
        if self._capturing:
            return
        start, stop = self.cfg.start_key, self.cfg.stop_key
        if name == start and name == stop:
            self.stop_clicking() if self.clicker.running else self.start_clicking()
        elif name == start:
            self.start_clicking()
        elif name == stop:
            self.stop_clicking()

    def start_clicking(self) -> None:
        if self.clicker.running:
            return
        if not permisos.have_uinput():
            self._grant_permissions()
            return
        self.cfg = self._read_widgets()
        try:
            self.clicker.start(self.cfg)
        except OSError as exc:
            self.box_warn.set_visible(True)
            self._alert("No se pudo crear el ratón virtual.", str(exc))
            return
        self._set_running(True)

    def stop_clicking(self) -> None:
        self.clicker.stop()

    def _on_count(self, total: int) -> None:
        if self.clicker.running:
            self.lb_status.set_label(f"● Activo — {total} clics")

    def _on_finished(self, total: int) -> None:
        self._set_running(False, total)

    def _set_running(self, running: bool, total: int | None = None) -> None:
        for w in self.settings_widgets:
            w.set_sensitive(not running)
        self.bt_start.set_sensitive(not running)
        self.bt_stop.set_sensitive(running)
        if running:
            self.lb_status.set_label("● Activo — 0 clics")
            self.lb_status.add_css_class("activo")
        else:
            extra = f" — último: {total} clics" if total is not None else ""
            self.lb_status.set_label(f"Parado{extra}")
            self.lb_status.remove_css_class("activo")

    def _on_close(self, *_args) -> bool:
        config.save(self._read_widgets())
        self.clicker.close()
        if self.listener:
            self.listener.stop()
        return False  # dejar que se cierre


def _on_activate(app: Gtk.Application) -> None:
    win = app.get_active_window()
    if win is None:
        win = MainWindow(app)
    win.present()


def main() -> int:
    provider = Gtk.CssProvider()
    provider.load_from_data(CSS, len(CSS))
    display = Gdk.Display.get_default()
    if display is None:
        print("FlashClicker necesita un escritorio gráfico.", file=sys.stderr)
        return 1
    Gtk.StyleContext.add_provider_for_display(
        display, provider, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION
    )
    # Icono: el instalado en el tema (instalar_lanzador.sh) o, en modo código, assets/.
    assets = Path(__file__).resolve().parent.parent / "assets"
    if assets.is_dir():
        Gtk.IconTheme.get_for_display(display).add_search_path(str(assets))
    Gtk.Window.set_default_icon_name("flashclicker")

    app = Gtk.Application(application_id=APP_ID)
    app.connect("activate", _on_activate)
    return app.run(sys.argv[:1])
