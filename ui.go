package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"flashclicker/internal/config"
	"flashclicker/internal/engine"
	"flashclicker/internal/keys"
	"flashclicker/internal/platform"
)

var (
	colGrey   = color.NRGBA{0x6a, 0x6a, 0x6a, 0xff}
	colGreen  = color.NRGBA{0x1a, 0x7f, 0x37, 0xff}
	colRed    = color.NRGBA{0xb3, 0x26, 0x1e, 0xff}
	colWarnBg = color.NRGBA{0xff, 0xf3, 0xcd, 0xff}
	colWarnFg = color.NRGBA{0x66, 0x4d, 0x03, 0xff}
	colBorder = color.NRGBA{0xc8, 0xc8, 0xc8, 0xff}
	colLine   = color.NRGBA{0xe4, 0xe4, 0xe4, 0xff}
)

// UI es el estado de la aplicación; sobrevive aunque se cierre la ventana
// (la aplicación sigue en la bandeja).
type UI struct {
	th      *material.Theme
	cfgPath string
	eng     *engine.Engine
	tracker keys.Tracker
	trayOK  bool

	mu        sync.Mutex
	cfg       config.Config
	win       *app.Window
	keepAlive bool   // la ventana se cierra para volver a abrirse (elegir punto)
	capturing string // "start" | "stop" mientras se asigna una tecla
	status    string
	statusCol color.NRGBA
	permOK    bool
	granting  bool
	picking   bool

	// widgets (solo se usan desde el hilo de la ventana)
	wButton, wMode, wWhere, wUnit                                   widget.Enum
	edClicks, edInterval, edRandom, edHold, edDuration, edMaxClicks widget.Editor
	wRandom, wHoldTime, wDuration, wMaxClicks, wHoldToClick, wTray  widget.Bool
	bStartKey, bStopKey, bStart, bStop, bPick, bGrant               widget.Clickable
	list                                                            widget.List
}

func newUI(cfgPath string) *UI {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.TextSize = unit.Sp(15)
	u := &UI{th: th, cfgPath: cfgPath, cfg: config.Load(cfgPath)}
	u.list.Axis = layout.Vertical
	u.permOK = platform.PermissionsOK()
	u.eng = &engine.Engine{
		NewMouse: platform.NewMouse,
		OnCount: func(n int) {
			u.setStatus(fmt.Sprintf("● Clicando — %d clics", n), colGreen)
		},
		OnFinished: func(n int, err error) {
			if err != nil {
				u.setStatus("Error: "+err.Error(), colRed)
			} else {
				u.setStatus(fmt.Sprintf("Parado — último: %d clics", n), colGrey)
			}
			updateTray(false, "parado")
		},
	}
	u.status, u.statusCol = "Parado", colGrey
	u.loadWidgets()
	if u.permOK {
		go u.eng.Prepare()
	}
	return u
}

func (u *UI) loadWidgets() {
	c := u.cfg
	u.wButton.Value, u.wMode.Value, u.wUnit.Value = c.Button, c.Mode, c.DurationUnit
	u.wWhere.Value = "cursor"
	if c.UsePoint {
		u.wWhere.Value = "point"
	}
	for _, f := range []struct {
		ed    *widget.Editor
		v     string
		chars string
	}{
		{&u.edClicks, strconv.Itoa(c.Clicks), "0123456789"},
		{&u.edInterval, strconv.Itoa(c.IntervalMs), "0123456789"},
		{&u.edRandom, strconv.Itoa(c.RandomMs), "0123456789"},
		{&u.edHold, strconv.Itoa(c.HoldMs), "0123456789"},
		{&u.edDuration, strconv.FormatFloat(c.Duration, 'f', -1, 64), "0123456789.,"},
		{&u.edMaxClicks, strconv.Itoa(c.MaxClicks), "0123456789"},
	} {
		f.ed.SingleLine, f.ed.Filter, f.ed.MaxLen = true, f.chars, 9
		f.ed.SetText(f.v)
	}
	u.wRandom.Value, u.wHoldTime.Value = c.UseRandom, c.UseHoldTime
	u.wDuration.Value, u.wMaxClicks.Value = c.UseDuration, c.UseMaxClicks
	u.wHoldToClick.Value, u.wTray.Value = c.HoldToClick, c.TrayOnClose
}

// readWidgets: configuración según lo que hay en la ventana.
func (u *UI) readWidgets(c config.Config) config.Config {
	c.Button, c.Mode, c.DurationUnit = u.wButton.Value, u.wMode.Value, u.wUnit.Value
	c.UsePoint = u.wWhere.Value == "point"
	num := func(ed *widget.Editor, dst *int) {
		if v, err := strconv.Atoi(ed.Text()); err == nil {
			*dst = v
		}
	}
	num(&u.edClicks, &c.Clicks)
	num(&u.edInterval, &c.IntervalMs)
	num(&u.edRandom, &c.RandomMs)
	num(&u.edHold, &c.HoldMs)
	num(&u.edMaxClicks, &c.MaxClicks)
	if v, err := strconv.ParseFloat(strings.ReplaceAll(u.edDuration.Text(), ",", "."), 64); err == nil {
		c.Duration = v
	}
	c.UseRandom, c.UseHoldTime = u.wRandom.Value, u.wHoldTime.Value
	c.UseDuration, c.UseMaxClicks = u.wDuration.Value, u.wMaxClicks.Value
	c.HoldToClick, c.TrayOnClose = u.wHoldToClick.Value, u.wTray.Value
	return c.Normalized()
}

func (u *UI) config() config.Config {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.cfg
}

func (u *UI) setConfig(c config.Config) {
	u.mu.Lock()
	changed := c != u.cfg
	u.cfg = c
	u.mu.Unlock()
	if changed {
		config.Save(u.cfgPath, c)
	}
}

func (u *UI) setStatus(s string, col color.NRGBA) {
	u.mu.Lock()
	u.status, u.statusCol = s, col
	w := u.win
	u.mu.Unlock()
	if w != nil {
		w.Invalidate()
	}
}

func (u *UI) invalidate() {
	u.mu.Lock()
	w := u.win
	u.mu.Unlock()
	if w != nil {
		w.Invalidate()
	}
}

// ---------- marcha / paro ----------

func (u *UI) startClicking() {
	if u.eng.Running() {
		return
	}
	c := u.config()
	if c.UsePoint && c.PointLabel == "" {
		u.setStatus("Elige primero el punto fijo (o «Donde esté el ratón»)", colRed)
		return
	}
	if !platform.PermissionsOK() {
		u.grant()
		return
	}
	if err := u.eng.Start(c); err != nil {
		u.setStatus("Error: "+err.Error(), colRed)
		return
	}
	msg := "● Clicando — 0 clics"
	if c.Mode == "hold" {
		msg = "● Botón pulsado"
	}
	u.setStatus(msg, colGreen)
	updateTray(true, "clicando")
}

func (u *UI) stopClicking() { u.eng.Stop() }

// onKey recibe las teclas globales (desde otro hilo).
func (u *UI) onKey(code, value int, source string) {
	if code < 0 {
		u.tracker.Forget(source)
		return
	}
	ev, ok := u.tracker.Feed(source, code, value)
	if !ok {
		return
	}
	u.mu.Lock()
	capturing := u.capturing
	if capturing != "" && ev.Down {
		if ev.Key != "KEY_ESC" {
			if capturing == "start" {
				u.cfg.StartKey = ev.Combo
			} else {
				u.cfg.StopKey = ev.Combo
			}
			config.Save(u.cfgPath, u.cfg)
		}
		u.capturing = ""
	}
	c := u.cfg
	u.mu.Unlock()
	if capturing != "" {
		u.invalidate()
		return
	}

	running := u.eng.Running()
	if !ev.Down {
		// Modo «solo mientras mantengo la tecla»: soltarla para.
		if c.HoldToClick && running && ev.Key == keys.MainKey(c.StartKey) {
			u.stopClicking()
		}
		return
	}
	switch {
	case c.HoldToClick && ev.Combo == c.StartKey:
		u.startClicking()
	case ev.Combo == c.StartKey && ev.Combo == c.StopKey:
		if running {
			u.stopClicking()
		} else {
			u.startClicking()
		}
	case ev.Combo == c.StartKey:
		u.startClicking()
	case ev.Combo == c.StopKey:
		u.stopClicking()
	}
}

func (u *UI) grant() {
	u.mu.Lock()
	if u.granting {
		u.mu.Unlock()
		return
	}
	u.granting = true
	u.mu.Unlock()
	u.setStatus("Esperando la contraseña…", colGrey)
	go func() {
		err := platform.GrantPermissions()
		u.mu.Lock()
		u.granting = false
		u.permOK = platform.PermissionsOK()
		u.mu.Unlock()
		if err != nil {
			u.setStatus("No se pudo dar el permiso: "+err.Error(), colRed)
		} else {
			u.setStatus("Permiso concedido", colGreen)
			u.eng.Prepare()
		}
	}()
}

func (u *UI) quit() {
	u.eng.Close()
	config.Save(u.cfgPath, u.config())
	os.Exit(0)
}

// ---------- ventana principal ----------

func (u *UI) showMain() {
	u.mu.Lock()
	if u.win != nil {
		w := u.win
		u.mu.Unlock()
		w.Perform(system.ActionRaise)
		return
	}
	if u.picking {
		u.mu.Unlock()
		return
	}
	w := new(app.Window)
	u.win = w
	u.mu.Unlock()
	w.Option(app.Title("FlashClicker"), app.Size(unit.Dp(800), unit.Dp(600)),
		app.MinSize(unit.Dp(720), unit.Dp(420)))
	go u.runMain(w)
}

// closeMain cierra la ventana sin salir (para elegir el punto o ir a la bandeja).
func (u *UI) closeMain() {
	u.mu.Lock()
	w := u.win
	u.keepAlive = true
	u.mu.Unlock()
	if w != nil {
		w.Perform(system.ActionClose)
	}
}

func (u *UI) runMain(w *app.Window) {
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			u.mu.Lock()
			u.win = nil
			keep := u.keepAlive || (u.cfg.TrayOnClose && u.trayOK)
			u.keepAlive = false
			u.capturing = ""
			u.mu.Unlock()
			if !keep {
				u.quit()
			}
			return
		case app.ConfigEvent:
			// Windows (y algunos escritorios X11) avisan al minimizar: a la bandeja.
			if e.Config.Mode == app.Minimized && u.trayOK && u.config().TrayOnClose {
				u.closeMain()
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			u.handle(gtx)
			u.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

// handle procesa clics de botones y cambios de la ventana.
func (u *UI) handle(gtx layout.Context) {
	if u.bStart.Clicked(gtx) {
		u.startClicking()
	}
	if u.bStop.Clicked(gtx) {
		u.stopClicking()
	}
	for which, b := range map[string]*widget.Clickable{"start": &u.bStartKey, "stop": &u.bStopKey} {
		if b.Clicked(gtx) {
			if !platform.PermissionsOK() {
				u.grant()
				continue
			}
			u.mu.Lock()
			u.capturing = which
			u.mu.Unlock()
		}
	}
	if u.bGrant.Clicked(gtx) {
		u.grant()
	}
	if u.bPick.Clicked(gtx) {
		u.pickPoint()
	}
	if !u.eng.Running() {
		u.setConfig(u.readWidgets(u.config()))
	}
}

func (u *UI) layout(gtx layout.Context) layout.Dimensions {
	paint.Fill(gtx.Ops, color.NRGBA{0xfa, 0xfa, 0xfa, 0xff})
	u.mu.Lock()
	c, status, statusCol, permOK := u.cfg, u.status, u.statusCol, u.permOK
	u.mu.Unlock()
	running := u.eng.Running()

	// Dos columnas para que la ventana sea más cuadrada.
	left := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return u.sectionButton(gtx) },
		func(gtx layout.Context) layout.Dimensions { return u.sectionSpeed(gtx, c) },
		func(gtx layout.Context) layout.Dimensions { return u.sectionWhere(gtx, c) },
	}
	right := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return u.sectionStop(gtx) },
		func(gtx layout.Context) layout.Dimensions { return u.sectionKeys(gtx, c) },
		func(gtx layout.Context) layout.Dimensions { return u.sectionTray(gtx) },
	}
	columns := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Start}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return vbox(gtx, left...) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Dp(1), gtx.Dp(440))
					paint.FillShape(gtx.Ops, colLine, clip.Rect{Max: size}.Op())
					return layout.Dimensions{Size: size}
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return vbox(gtx, right...) }),
		)
	}
	sections := []layout.Widget{columns}
	if !permOK && platform.NeedsPermissionGrant() {
		sections = append([]layout.Widget{u.permBanner}, sections...)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if running {
				gtx = gtx.Disabled()
			}
			return material.List(u.th, &u.list).Layout(gtx, len(sections),
				func(gtx layout.Context, i int) layout.Dimensions { return sections[i](gtx) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.bottomBar(gtx, running, status, statusCol)
		}),
	)
}

// ---------- piezas de la ventana ----------

func (u *UI) section(gtx layout.Context, title string, body layout.Widget) layout.Dimensions {
	return layout.Inset{Top: 10, Bottom: 6, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := material.Body1(u.th, title)
				l.Font.Weight = font.Bold
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2, Left: 4}.Layout(gtx, body)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
					paint.FillShape(gtx.Ops, colLine, clip.Rect{Max: size}.Op())
					return layout.Dimensions{Size: size}
				})
			}),
		)
	})
}

func vbox(gtx layout.Context, ws ...layout.Widget) layout.Dimensions {
	ch := make([]layout.FlexChild, len(ws))
	for i, w := range ws {
		ch[i] = layout.Rigid(w)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
}

func hbox(gtx layout.Context, ws ...layout.Widget) layout.Dimensions {
	ch := make([]layout.FlexChild, 0, 2*len(ws))
	for i, w := range ws {
		if i > 0 {
			ch = append(ch, layout.Rigid(layout.Spacer{Width: 8}.Layout))
		}
		ch = append(ch, layout.Rigid(w))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
}

func indent(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 30, Bottom: 4}.Layout(gtx, w)
	}
}

func (u *UI) label(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return material.Body2(u.th, s).Layout(gtx) }
}

func (u *UI) hint(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Caption(u.th, s)
		l.Color = colGrey
		return l.Layout(gtx)
	}
}

func (u *UI) radio(e *widget.Enum, key, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return material.RadioButton(u.th, e, key, label).Layout(gtx)
	}
}

func (u *UI) check(b *widget.Bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return material.CheckBox(u.th, b, label).Layout(gtx)
	}
}

// field es una casilla numérica con borde y ancho fijo.
func (u *UI) field(ed *widget.Editor, width unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(width), gtx.Dp(width)
		return widget.Border{Color: colBorder, CornerRadius: 4, Width: 1}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					e := material.Editor(u.th, ed, "")
					e.TextSize = unit.Sp(14)
					return e.Layout(gtx)
				})
			})
	}
}

func (u *UI) sectionButton(gtx layout.Context) layout.Dimensions {
	return u.section(gtx, "Botón y tipo de clic", func(gtx layout.Context) layout.Dimensions {
		return vbox(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.radio(&u.wButton, "left", "Izquierdo"),
					u.radio(&u.wButton, "middle", "Central"), u.radio(&u.wButton, "right", "Derecho"))
			},
			func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.radio(&u.wMode, "clicks", "Clics repetidos"),
					u.radio(&u.wMode, "hold", "Mantener pulsado hasta parar"))
			},
		)
	})
}

func (u *UI) sectionSpeed(gtx layout.Context, c config.Config) layout.Dimensions {
	return u.section(gtx, "Velocidad", func(gtx layout.Context) layout.Dimensions {
		if c.Mode == "hold" {
			return u.hint("En «Mantener pulsado» no hay clics repetidos: el botón se pulsa al iniciar y se suelta al parar.")(gtx)
		}
		rate := strings.ReplaceAll(fmt.Sprintf("≈ %.1f clics/s", c.ClicksPerSecond()), ".", ",")
		rows := []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.field(&u.edClicks, 52), u.label("clic(s) cada"),
					u.field(&u.edInterval, 80), u.label("ms"), u.hint(rate))
			},
			u.hint("Pon 2 clics para hacer doble clic."),
			u.check(&u.wRandom, "Intervalo aleatorio (parece más humano)"),
		}
		if c.UseRandom {
			rows = append(rows, indent(func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.label("Variar ±"), u.field(&u.edRandom, 70), u.label("ms"))
			}))
		}
		rows = append(rows, u.check(&u.wHoldTime, "Mantener pulsado cada clic"))
		if c.UseHoldTime {
			rows = append(rows, indent(func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.label("Durante"), u.field(&u.edHold, 70), u.label("ms"))
			}))
		}
		return vbox(gtx, rows...)
	})
}

func (u *UI) sectionWhere(gtx layout.Context, c config.Config) layout.Dimensions {
	return u.section(gtx, "Dónde", func(gtx layout.Context) layout.Dimensions {
		rows := []layout.Widget{
			u.radio(&u.wWhere, "cursor", "Donde esté el ratón"),
			u.radio(&u.wWhere, "point", "En un punto fijo de la pantalla"),
		}
		if c.UsePoint {
			txt := "Aún no has elegido ningún punto"
			if c.PointLabel != "" {
				txt = "Punto: " + c.PointLabel
			}
			rows = append(rows, indent(func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.label(txt), func(gtx layout.Context) layout.Dimensions {
					return material.Button(u.th, &u.bPick, "Elegir punto…").Layout(gtx)
				})
			}))
		}
		return vbox(gtx, rows...)
	})
}

func (u *UI) sectionStop(gtx layout.Context) layout.Dimensions {
	return u.section(gtx, "Cuándo parar", func(gtx layout.Context) layout.Dimensions {
		rows := []layout.Widget{u.check(&u.wDuration, "Limitar el tiempo")}
		if u.wDuration.Value {
			rows = append(rows, indent(func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.label("Durante"), u.field(&u.edDuration, 70),
					u.radio(&u.wUnit, "s", "seg"), u.radio(&u.wUnit, "min", "min"), u.radio(&u.wUnit, "h", "h"))
			}))
		}
		rows = append(rows, u.check(&u.wMaxClicks, "Limitar el número de clics"))
		if u.wMaxClicks.Value {
			rows = append(rows, indent(func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, u.label("Parar tras"), u.field(&u.edMaxClicks, 100), u.label("clics"))
			}))
		}
		rows = append(rows, u.hint("Sin marcar ninguna: hasta pulsar Parar. Con las dos: lo que llegue antes."))
		return vbox(gtx, rows...)
	})
}

func (u *UI) sectionKeys(gtx layout.Context, c config.Config) layout.Dimensions {
	u.mu.Lock()
	capturing := u.capturing
	u.mu.Unlock()
	keyBtn := func(b *widget.Clickable, which, combo string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			txt := keys.Pretty(combo)
			if capturing == which {
				txt = "Pulsa la tecla o combinación…"
			}
			gtx.Constraints.Min.X = min(gtx.Dp(240), gtx.Constraints.Max.X)
			btn := material.Button(u.th, b, txt)
			btn.Background = color.NRGBA{0xe8, 0xe8, 0xe8, 0xff}
			btn.Color = color.NRGBA{0x20, 0x20, 0x20, 0xff}
			return btn.Layout(gtx)
		}
	}
	return u.section(gtx, "Teclas", func(gtx layout.Context) layout.Dimensions {
		rows := []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(60)
					return u.label("Iniciar:")(gtx)
				}, keyBtn(&u.bStartKey, "start", c.StartKey))
			},
			layout.Spacer{Height: 4}.Layout,
			func(gtx layout.Context) layout.Dimensions {
				return hbox(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(60)
					return u.label("Parar:")(gtx)
				}, keyBtn(&u.bStopKey, "stop", c.StopKey))
			},
			u.hint("Funcionan aunque la ventana esté en segundo plano. Pulsa el botón y luego la tecla o combinación (p. ej. F6 o Ctrl+F6); Esc cancela."),
			u.check(&u.wHoldToClick, "Clicar solo mientras mantengo pulsada la tecla de iniciar"),
		}
		if c.StartKey == c.StopKey && !c.HoldToClick {
			rows = append(rows, u.hint("Misma tecla para las dos: cada pulsación alterna."))
		}
		return vbox(gtx, rows...)
	})
}

func (u *UI) sectionTray(gtx layout.Context) layout.Dimensions {
	return u.section(gtx, "Bandeja del sistema", func(gtx layout.Context) layout.Dimensions {
		if !u.trayOK {
			return u.hint("Tu escritorio no muestra iconos en la bandeja (en GNOME hace falta la extensión AppIndicator).")(gtx)
		}
		return vbox(gtx,
			u.check(&u.wTray, "Al cerrar (o minimizar) la ventana, seguir junto al reloj"),
			u.hint("Para salir del todo: icono de FlashClicker → Salir."),
		)
	})
}

func (u *UI) permBanner(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Top: 10, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(6)).Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, colWarnBg)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := material.Body2(u.th, "FlashClicker necesita permiso para hacer clics y leer las teclas de inicio/parada. Pulsa «Dar permiso» e introduce tu contraseña (solo la primera vez).")
							l.Color = colWarnFg
							return l.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Width: 10}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							b := material.Button(u.th, &u.bGrant, "Dar permiso")
							b.Background = color.NRGBA{0xff, 0xe6, 0x9c, 0xff}
							b.Color = colWarnFg
							return b.Layout(gtx)
						}),
					)
				})
			})
	})
}

func (u *UI) bottomBar(gtx layout.Context, running bool, status string, col color.NRGBA) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
	paint.FillShape(gtx.Ops, colBorder, clip.Rect{Max: size}.Op())
	return layout.Inset{Top: 8, Bottom: 12, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// Estado en su propia línea, recortado si es largo: la ventana no cambia de tamaño.
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := material.Body1(u.th, status)
				l.Font.Weight = font.Bold
				l.Color = col
				l.Alignment = text.Middle
				l.MaxLines = 1
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return l.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				btn := func(b *widget.Clickable, txt string, enabled bool) layout.FlexChild {
					return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if !enabled {
							gtx = gtx.Disabled()
						}
						return material.Button(u.th, b, txt).Layout(gtx)
					})
				}
				return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx,
					btn(&u.bStart, "Iniciar", !running),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					btn(&u.bStop, "Parar", running),
				)
			}),
		)
	})
}

// ---------- elegir punto ----------

func (u *UI) pickPoint() {
	u.mu.Lock()
	if u.picking {
		u.mu.Unlock()
		return
	}
	u.picking = true
	u.mu.Unlock()
	u.closeMain() // que la ventana no salga en la captura
	go func() {
		time.Sleep(600 * time.Millisecond)
		img, err := platform.Screenshot()
		done := func() {
			u.mu.Lock()
			u.picking = false
			u.mu.Unlock()
			u.showMain()
		}
		if err != nil {
			u.setStatus("No se pudo capturar la pantalla: "+err.Error(), colRed)
			done()
			return
		}
		runPicker(u.th, img, func(nx, ny float64, label string) {
			u.mu.Lock()
			u.cfg.PointX, u.cfg.PointY, u.cfg.PointLabel = nx, ny, label
			c := u.cfg
			u.mu.Unlock()
			config.Save(u.cfgPath, c)
			u.setStatus("Punto elegido: "+label, colGreen)
		}, done)
	}()
}
