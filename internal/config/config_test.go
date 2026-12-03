package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	c := Default()
	c.Button, c.Mode, c.Clicks, c.IntervalMs = "middle", "hold", 3, 25
	c.UsePoint, c.PointX, c.PointY, c.PointLabel = true, 0.6, 0.5, "2304, 540"
	c.StartKey, c.HoldToClick = "Ctrl+KEY_F8", true
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	if got := Load(p); got != c {
		t.Fatalf("got %+v\nwant %+v", got, c)
	}
}

func TestMissingOrBrokenGivesDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if Load(p) != Default() {
		t.Fatal("missing file")
	}
	os.WriteFile(p, []byte("{no json"), 0o644)
	if Load(p) != Default() {
		t.Fatal("broken file")
	}
}

// La configuración de la versión en Python (sin los campos nuevos) sigue valiendo.
func TestReadsOldPythonConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(p, []byte(`{"button":"right","clicks":2,"interval_ms":50,"use_duration":true,
		"duration":2.5,"duration_unit":"min","start_key":"KEY_F8","stop_key":"KEY_F9"}`), 0o644)
	c := Load(p)
	if c.Button != "right" || c.Clicks != 2 || c.IntervalMs != 50 || c.StartKey != "KEY_F8" ||
		c.Mode != "clicks" || !c.TrayOnClose || c.DurationLimit() != 150*time.Second {
		t.Fatalf("%+v", c)
	}
}

func TestNormalizedClamps(t *testing.T) {
	c := Config{Button: "side", Mode: "x", Clicks: 0, IntervalMs: -5, DurationUnit: "days",
		PointX: 7, PointY: -1, MaxClicks: 0}.Normalized()
	if c.Button != "left" || c.Mode != "clicks" || c.Clicks != 1 || c.IntervalMs != 1 ||
		c.DurationUnit != "s" || c.PointX != 1 || c.PointY != 0 || c.MaxClicks != 1 ||
		c.StartKey != "KEY_F6" {
		t.Fatalf("%+v", c)
	}
}

func TestLimits(t *testing.T) {
	c := Default()
	if c.DurationLimit() != 0 || c.ClickLimit() != 0 {
		t.Fatal("sin límites por defecto")
	}
	c.UseDuration, c.Duration, c.DurationUnit = true, 2, "min"
	c.UseMaxClicks, c.MaxClicks = true, 7
	if c.DurationLimit() != 2*time.Minute || c.ClickLimit() != 7 {
		t.Fatal(c.DurationLimit(), c.ClickLimit())
	}
	c.Clicks, c.IntervalMs = 2, 100
	if c.ClicksPerSecond() != 20 {
		t.Fatal(c.ClicksPerSecond())
	}
}
