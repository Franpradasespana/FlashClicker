// Package trayicon genera los iconos de la bandeja: el normal y el «activo»
// (con un punto verde), en PNG (Linux) o ICO (Windows).
package trayicon

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"runtime"
)

//go:embed icon64.png
var basePNG []byte

// Idle es el icono normal; Active, el de «clicando».
func Idle() []byte   { return encode(base()) }
func Active() []byte { return encode(withDot(base())) }

// PNG del icono normal (para la ventana).
func PNG() []byte { return basePNG }

func base() *image.NRGBA {
	src, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		panic(err)
	}
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img
}

// withDot pinta un círculo verde con borde blanco abajo a la derecha.
func withDot(img *image.NRGBA) *image.NRGBA {
	b := img.Bounds()
	r := float64(b.Dx()) * 0.22
	cx, cy := float64(b.Max.X)-r-1, float64(b.Max.Y)-r-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := dx*dx + dy*dy
			switch {
			case d <= (r-3)*(r-3):
				img.Set(x, y, color.NRGBA{0x2e, 0xc2, 0x4f, 0xff})
			case d <= r*r:
				img.Set(x, y, color.NRGBA{0xff, 0xff, 0xff, 0xff})
			}
		}
	}
	return img
}

func encode(img image.Image) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, img)
	if runtime.GOOS != "windows" {
		return buf.Bytes()
	}
	return toICO(buf.Bytes(), img.Bounds().Dx(), img.Bounds().Dy())
}

// toICO envuelve un PNG en un fichero .ico (válido desde Windows Vista).
func toICO(pngData []byte, w, h int) []byte {
	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, 1}) // reservado, tipo icono, 1 imagen
	dim := func(v int) byte {
		if v >= 256 {
			return 0
		}
		return byte(v)
	}
	out.Write([]byte{dim(w), dim(h), 0, 0})
	binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})                        // planos, bits
	binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(pngData)), 6 + 16}) // tamaño, posición
	out.Write(pngData)
	return out.Bytes()
}
