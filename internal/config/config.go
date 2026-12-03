// Package config guarda la configuración de FlashClicker en
// <carpeta de configuración del usuario>/flashclicker/config.json.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	MaxClicksPerBatch = 100
	MaxIntervalMs     = 3_600_000
	MaxTotalClicks    = 100_000_000
	MaxHoldMs         = 60_000
)

var (
	Buttons       = []string{"left", "middle", "right"}
	DurationUnits = map[string]time.Duration{"s": time.Second, "min": time.Minute, "h": time.Hour}
)

type Config struct {
	Button string `json:"button"` // left | middle | right
	Mode   string `json:"mode"`   // clicks | hold (mantener pulsado hasta parar)

	Clicks      int  `json:"clicks"`      // clics en cada tanda (2 = doble clic)
	IntervalMs  int  `json:"interval_ms"` // cada cuántos ms una tanda
	UseRandom   bool `json:"use_random"`  // variar el intervalo ± RandomMs
	RandomMs    int  `json:"random_ms"`
	UseHoldTime bool `json:"use_hold_time"` // mantener cada clic HoldMs
	HoldMs      int  `json:"hold_ms"`

	UsePoint   bool    `json:"use_point"` // clicar en un punto fijo
	PointX     float64 `json:"point_x"`   // 0..1 sobre todo el escritorio
	PointY     float64 `json:"point_y"`
	PointLabel string  `json:"point_label"` // p. ej. "2304, 540"

	UseDuration  bool    `json:"use_duration"`
	Duration     float64 `json:"duration"`
	DurationUnit string  `json:"duration_unit"`
	UseMaxClicks bool    `json:"use_max_clicks"`
	MaxClicks    int     `json:"max_clicks"`

	StartKey    string `json:"start_key"` // "KEY_F6", "Ctrl+Shift+KEY_F6"...
	StopKey     string `json:"stop_key"`
	HoldToClick bool   `json:"hold_to_click"` // clicar solo mientras se mantiene StartKey

	TrayOnClose bool `json:"tray_on_close"` // al cerrar la ventana, seguir en la bandeja
}

func Default() Config {
	return Config{
		Button: "left", Mode: "clicks",
		Clicks: 1, IntervalMs: 100, RandomMs: 20, HoldMs: 50,
		Duration: 10, DurationUnit: "s", MaxClicks: 100,
		StartKey: "KEY_F6", StopKey: "KEY_F7",
		TrayOnClose: true,
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if v < lo || v != v { // v != v: NaN
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Normalized devuelve una copia con todos los valores dentro de rango.
func (c Config) Normalized() Config {
	d := Default()
	valid := false
	for _, b := range Buttons {
		valid = valid || b == c.Button
	}
	if !valid {
		c.Button = d.Button
	}
	if c.Mode != "clicks" && c.Mode != "hold" {
		c.Mode = d.Mode
	}
	c.Clicks = clamp(c.Clicks, 1, MaxClicksPerBatch)
	c.IntervalMs = clamp(c.IntervalMs, 1, MaxIntervalMs)
	c.RandomMs = clamp(c.RandomMs, 0, MaxIntervalMs)
	c.HoldMs = clamp(c.HoldMs, 0, MaxHoldMs)
	c.PointX = clampF(c.PointX, 0, 1)
	c.PointY = clampF(c.PointY, 0, 1)
	if _, ok := DurationUnits[c.DurationUnit]; !ok {
		c.DurationUnit = d.DurationUnit
	}
	c.Duration = clampF(c.Duration, 0.1, 1e6)
	c.MaxClicks = clamp(c.MaxClicks, 1, MaxTotalClicks)
	if c.StartKey == "" {
		c.StartKey = d.StartKey
	}
	if c.StopKey == "" {
		c.StopKey = d.StopKey
	}
	return c
}

// DurationLimit es el tiempo tras el que se para (0 = sin límite).
func (c Config) DurationLimit() time.Duration {
	if !c.UseDuration {
		return 0
	}
	return time.Duration(c.Duration * float64(DurationUnits[c.DurationUnit]))
}

// ClickLimit es el total de clics tras el que se para (0 = sin límite).
func (c Config) ClickLimit() int {
	if !c.UseMaxClicks {
		return 0
	}
	return c.MaxClicks
}

func (c Config) ClicksPerSecond() float64 {
	return float64(c.Clicks) * 1000 / float64(c.IntervalMs)
}

func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "flashclicker", "config.json")
}

// Load lee la configuración; si falta o está dañada, devuelve la de por defecto.
func Load(path string) Config {
	c := Default()
	data, err := os.ReadFile(path)
	if err == nil {
		if json.Unmarshal(data, &c) != nil {
			c = Default()
		}
	}
	return c.Normalized()
}

func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c.Normalized(), "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
