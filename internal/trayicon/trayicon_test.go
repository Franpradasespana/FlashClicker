package trayicon

import (
	"bytes"
	"image/png"
	"testing"
)

func TestIconsDecodeAndDiffer(t *testing.T) {
	idle, act := base(), withDot(base())
	if bytes.Equal(idle.Pix, act.Pix) {
		t.Fatal("el icono activo debe llevar el punto")
	}
	if _, err := png.Decode(bytes.NewReader(Idle())); err != nil {
		t.Fatal(err) // en Linux es PNG
	}
}

func TestICOHeader(t *testing.T) {
	ico := toICO([]byte("PNGDATA"), 64, 64)
	if !bytes.Equal(ico[:6], []byte{0, 0, 1, 0, 1, 0}) || ico[6] != 64 || len(ico) != 22+7 {
		t.Fatal(ico[:8], len(ico))
	}
}
