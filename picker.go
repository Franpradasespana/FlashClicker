package main

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
)

// runPicker abre una ventana con la captura del escritorio: el usuario hace
// clic donde quiere los clics. onPick recibe la posición en 0..1 sobre todo
// el escritorio; onDone se llama siempre al cerrar.
func runPicker(th *material.Theme, img image.Image, onPick func(nx, ny float64, label string), onDone func()) {
	w := new(app.Window)
	w.Option(app.Title("FlashClicker — elige el punto"), app.Maximized.Option())
	imgOp := paint.NewImageOp(img)
	imgOp.Filter = paint.FilterLinear
	iw, ih := float32(img.Bounds().Dx()), float32(img.Bounds().Dy())
	tag := new(int)
	hover := f32.Point{X: -1}

	go func() {
		defer onDone()
		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				return
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				W, H := float32(gtx.Constraints.Max.X), float32(gtx.Constraints.Max.Y)
				top := float32(gtx.Dp(44)) // banda con las instrucciones
				scale := min(W/iw, (H-top)/ih)
				dw, dh := iw*scale, ih*scale
				ox, oy := (W-dw)/2, top+(H-top-dh)/2
				toImage := func(p f32.Point) (float64, float64, bool) {
					nx, ny := float64((p.X-ox)/dw), float64((p.Y-oy)/dh)
					return nx, ny, nx >= 0 && nx <= 1 && ny >= 0 && ny <= 1
				}

				// Eventos: ratón y Esc.
				for {
					ev, ok := gtx.Event(
						pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Move | pointer.Leave},
						key.Filter{Focus: tag, Name: key.NameEscape},
					)
					if !ok {
						break
					}
					switch ev := ev.(type) {
					case pointer.Event:
						if ev.Kind == pointer.Leave {
							hover = f32.Point{X: -1}
						} else {
							hover = ev.Position
						}
						if ev.Kind == pointer.Press && ev.Buttons == pointer.ButtonPrimary {
							if nx, ny, in := toImage(ev.Position); in {
								onPick(nx, ny, fmt.Sprintf("%d, %d", int(nx*float64(iw)), int(ny*float64(ih))))
								w.Perform(system.ActionClose)
							}
						}
					case key.Event:
						if ev.State == key.Press {
							w.Perform(system.ActionClose)
						}
					}
				}

				paint.Fill(gtx.Ops, color.NRGBA{0x20, 0x20, 0x20, 0xff})

				// Captura escalada.
				tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(f32.Pt(ox, oy))).Push(gtx.Ops)
				cl := clip.Rect{Max: image.Pt(int(iw), int(ih))}.Push(gtx.Ops)
				imgOp.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				cl.Pop()
				tr.Pop()

				// Cruz en la posición del ratón.
				if nx, ny, in := toImage(hover); in {
					red := color.NRGBA{0xff, 0x30, 0x30, 0xff}
					x, y := int(hover.X), int(hover.Y)
					paint.FillShape(gtx.Ops, red, clip.Rect{Min: image.Pt(int(ox), y), Max: image.Pt(int(ox+dw), y+1)}.Op())
					paint.FillShape(gtx.Ops, red, clip.Rect{Min: image.Pt(x, int(oy)), Max: image.Pt(x+1, int(oy+dh))}.Op())
					hint := fmt.Sprintf("%d, %d", int(nx*float64(iw)), int(ny*float64(ih)))
					st := op.Offset(image.Pt(x+8, y+8)).Push(gtx.Ops)
					l := material.Body2(th, hint)
					l.Color = red
					l.Font.Weight = font.Bold
					l.Layout(gtx)
					st.Pop()
				}

				// Instrucciones arriba.
				paint.FillShape(gtx.Ops, color.NRGBA{0x1f, 0x6f, 0xeb, 0xff}, clip.Rect{Max: image.Pt(int(W), int(top))}.Op())
				layout.Inset{Top: 10, Left: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := material.Body1(th, "Haz clic en el punto donde quieres que FlashClicker haga los clics  ·  Esc para cancelar")
					l.Color = color.NRGBA{0xff, 0xff, 0xff, 0xff}
					l.Font.Weight = font.Bold
					return l.Layout(gtx)
				})

				// Zona que recibe el ratón y el teclado.
				area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
				event.Op(gtx.Ops, tag)
				pointer.CursorCrosshair.Add(gtx.Ops)
				area.Pop()
				gtx.Execute(key.FocusCmd{Tag: tag})

				e.Frame(gtx.Ops)
			}
		}
	}()
}
