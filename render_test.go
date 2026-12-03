//go:build render

package main

// Genera capturas de la ventana sin abrirla:
//   go test -tags render,novulkan,nox11 -run TestRender . -args -out /tmp/carpeta
import (
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"flashclicker/internal/config"
)

var outDir = flag.String("out", ".", "carpeta de salida")

func render(t *testing.T, u *UI, name string, w, h int) {
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skip("sin GPU:", err)
	}
	defer win.Release()
	var ops op.Ops
	var r input.Router
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(w, h)), Source: r.Source()}
	u.layout(gtx)
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Create(filepath.Join(*outDir, name))
	png.Encode(f, img)
	f.Close()
}

func TestRender(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "c.json")
	u := newUI(cfgPath)
	render(t, u, "ui1_defecto.png", 800, 600)

	c := config.Default()
	c.UseRandom, c.UseHoldTime, c.UsePoint, c.PointLabel = true, true, true, "2304, 540"
	c.UseDuration, c.UseMaxClicks, c.HoldToClick, c.StartKey = true, true, true, "Ctrl+Shift+KEY_F6"
	u.cfg = c
	u.loadWidgets()
	u.permOK = false
	u.status, u.statusCol = "● Clicando — 123456789 clics", colGreen
	render(t, u, "ui2_todo.png", 800, 680)
}

// Captura para el README: go test -tags render,novulkan,nox11 -run TestCapturaReadme .
func TestCapturaReadme(t *testing.T) {
	u := newUI(filepath.Join(t.TempDir(), "c.json"))
	c := config.Default()
	c.Clicks, c.IntervalMs = 1, 50
	c.UseRandom, c.RandomMs = true, 15
	c.UsePoint, c.PointX, c.PointY, c.PointLabel = true, 0.5, 0.5, "960, 540"
	c.UseMaxClicks, c.MaxClicks = true, 500
	c.StartKey, c.StopKey = "Ctrl+KEY_F6", "KEY_F7"
	u.cfg = c
	u.loadWidgets()
	u.permOK, u.trayOK = true, true
	u.status, u.statusCol = "Parado — último: 500 clics", colGrey
	*outDir = "docs"
	render(t, u, "captura.png", 800, 560)
}
