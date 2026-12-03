"""Configuración del autoclicker y su guardado en ~/.config/flashclicker/config.json."""

from __future__ import annotations

import json
import os
from dataclasses import asdict, dataclass, fields
from pathlib import Path

BUTTONS = ("left", "middle", "right")
DURATION_UNITS = {"s": 1.0, "min": 60.0, "h": 3600.0}

MAX_CLICKS = 100
MAX_INTERVAL_MS = 3_600_000
MAX_TOTAL_CLICKS = 100_000_000


def config_path() -> Path:
    base = os.environ.get("XDG_CONFIG_HOME") or str(Path.home() / ".config")
    return Path(base) / "flashclicker" / "config.json"


@dataclass
class Config:
    button: str = "left"
    clicks: int = 1                 # clics que se hacen en cada tanda
    interval_ms: int = 100          # cada cuántos milisegundos se hace una tanda
    use_duration: bool = False      # False = hasta que se pare a mano
    duration: float = 10.0
    duration_unit: str = "s"
    use_max_clicks: bool = False    # parar al llegar a `max_clicks` clics
    max_clicks: int = 100
    start_key: str = "KEY_F6"
    stop_key: str = "KEY_F7"

    def normalized(self) -> "Config":
        """Devuelve una copia con todos los valores dentro de rango."""
        c = Config(**asdict(self))
        c.button = c.button if c.button in BUTTONS else "left"
        c.clicks = min(max(int(c.clicks), 1), MAX_CLICKS)
        c.interval_ms = min(max(int(c.interval_ms), 1), MAX_INTERVAL_MS)
        c.use_duration = bool(c.use_duration)
        c.duration_unit = c.duration_unit if c.duration_unit in DURATION_UNITS else "s"
        c.duration = max(float(c.duration), 0.001)
        c.use_max_clicks = bool(c.use_max_clicks)
        c.max_clicks = min(max(int(c.max_clicks), 1), MAX_TOTAL_CLICKS)
        c.start_key = str(c.start_key or "KEY_F6")
        c.stop_key = str(c.stop_key or "KEY_F7")
        return c

    def duration_seconds(self) -> float | None:
        """Duración total en segundos, o None si es «para siempre»."""
        if not self.use_duration:
            return None
        return self.duration * DURATION_UNITS[self.duration_unit]

    def click_limit(self) -> int | None:
        """Total de clics tras el que se para, o None si no hay límite."""
        return self.max_clicks if self.use_max_clicks else None

    def clicks_per_second(self) -> float:
        return self.clicks * 1000.0 / self.interval_ms


def load(path: Path | None = None) -> Config:
    path = path or config_path()
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return Config()
    known = {f.name for f in fields(Config)}
    try:
        return Config(**{k: v for k, v in data.items() if k in known}).normalized()
    except (TypeError, ValueError):
        return Config()


def save(cfg: Config, path: Path | None = None) -> None:
    path = path or config_path()
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(asdict(cfg.normalized()), indent=2), encoding="utf-8")
    tmp.replace(path)
