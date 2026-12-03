package platform

import (
	"errors"
	"image"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"flashclicker/internal/engine"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")

	pSendInput                     = user32.NewProc("SendInput")
	pSetCursorPos                  = user32.NewProc("SetCursorPos")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pGetAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pGetDC                         = user32.NewProc("GetDC")
	pReleaseDC                     = user32.NewProc("ReleaseDC")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pGetDIBits              = gdi32.NewProc("GetDIBits")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
)

// Coordenadas en píxeles reales en todo el programa (pantallas con escala 125 %, 150 %...).
func init() {
	const perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	if pSetProcessDpiAwarenessContext.Find() == nil {
		if r, _, _ := pSetProcessDpiAwarenessContext.Call(perMonitorAwareV2); r != 0 {
			return
		}
	}
	if pSetProcessDPIAware.Find() == nil {
		pSetProcessDPIAware.Call()
	}
}

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
)

func metric(i int) int {
	r, _, _ := pGetSystemMetrics.Call(uintptr(i))
	return int(int32(r))
}

// virtualScreen: rectángulo que abarca todos los monitores.
func virtualScreen() (x, y, w, h int) {
	return metric(smXVirtualScreen), metric(smYVirtualScreen),
		metric(smCXVirtualScreen), metric(smCYVirtualScreen)
}

// ---------- ratón ----------

type mouseInput struct {
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

type input struct {
	typ uint32
	mi  mouseInput
}

var buttonFlags = map[string][2]uint32{
	"left":   {0x0002, 0x0004},
	"right":  {0x0008, 0x0010},
	"middle": {0x0020, 0x0040},
}

type winMouse struct{}

func NewMouse() (engine.Mouse, error) { return winMouse{}, nil }

func send(flags uint32) error {
	in := input{typ: 0, mi: mouseInput{flags: flags}}
	r, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if r == 0 {
		return err
	}
	return nil
}

func (winMouse) Press(b string) error   { return send(buttonFlags[b][0]) }
func (winMouse) Release(b string) error { return send(buttonFlags[b][1]) }
func (winMouse) Close() error           { return nil }

func (winMouse) MoveTo(nx, ny float64) error {
	x, y, w, h := virtualScreen()
	px := x + min(int(nx*float64(w)), w-1)
	py := y + min(int(ny*float64(h)), h-1)
	if r, _, err := pSetCursorPos.Call(uintptr(px), uintptr(py)); r == 0 {
		return err
	}
	return nil
}

// ---------- teclas ----------

// Teclas virtuales de Windows -> códigos de tecla de Linux (los de la configuración).
var vkToLinux = map[int]int{
	0x1B: 1, 0x08: 14, 0x09: 15, 0x0D: 28, 0x20: 57, 0x14: 58, 0x90: 69, 0x91: 70,
	0x2C: 99, 0x24: 102, 0x26: 103, 0x21: 104, 0x25: 105, 0x27: 106, 0x23: 107,
	0x28: 108, 0x22: 109, 0x2D: 110, 0x2E: 111, 0x13: 119, 0x5D: 127,
	0xA2: 29, 0xA3: 97, 0xA4: 56, 0xA5: 100, 0xA0: 42, 0xA1: 54, 0x5B: 125, 0x5C: 126,
	0xBD: 12, 0xBB: 13, 0xDB: 26, 0xDD: 27, 0xBA: 39, 0xDE: 40, 0xC0: 41, 0xDC: 43,
	0xBC: 51, 0xBE: 52, 0xBF: 53, 0xE2: 86,
	0x6A: 55, 0x6D: 74, 0x6B: 78, 0x6E: 83, 0x6F: 98,
	0x67: 71, 0x68: 72, 0x69: 73, 0x64: 75, 0x65: 76, 0x66: 77, 0x61: 79, 0x62: 80, 0x63: 81, 0x60: 82,
}

func init() {
	for i, c := range "1234567890" {
		vkToLinux[int(c)] = 2 + i
	}
	for _, row := range []struct {
		keys  string
		start int
	}{{"QWERTYUIOP", 16}, {"ASDFGHJKL", 30}, {"ZXCVBNM", 44}} {
		for i, c := range row.keys {
			vkToLinux[int(c)] = row.start + i
		}
	}
	for i := 0; i < 10; i++ {
		vkToLinux[0x70+i] = 59 + i // F1-F10
	}
	vkToLinux[0x7A], vkToLinux[0x7B] = 87, 88 // F11, F12
	for i := 0; i < 12; i++ {
		vkToLinux[0x7C+i] = 183 + i // F13-F24
	}
}

// ListenKeys consulta el estado de las teclas cada 8 ms (funciona aunque la
// ventana no tenga el foco y sin permisos especiales).
func ListenKeys(h KeyHandler) {
	go func() {
		down := map[int]bool{}
		t := time.NewTicker(8 * time.Millisecond)
		for range t.C {
			for vk, code := range vkToLinux {
				r, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
				now := r&0x8000 != 0
				if now != down[vk] {
					down[vk] = now
					v := 0
					if now {
						v = 1
					}
					h(code, v, "win")
				}
			}
		}
	}()
}

// ---------- permisos y bandeja ----------

func PermissionsOK() bool        { return true }
func NeedsPermissionGrant() bool { return false }
func GrantPermissions() error    { return nil }
func TrayAvailable() bool        { return true }

// ---------- captura de pantalla ----------

type bitmapInfoHeader struct {
	size                   uint32
	width, height          int32
	planes, bitCount       uint16
	compression, sizeImage uint32
	xPels, yPels           int32
	clrUsed, clrImportant  uint32
}

var shotMu sync.Mutex

// Screenshot captura todos los monitores (GDI).
func Screenshot() (image.Image, error) {
	shotMu.Lock()
	defer shotMu.Unlock()
	x, y, w, h := virtualScreen()
	if w <= 0 || h <= 0 {
		return nil, errors.New("no se encuentra la pantalla")
	}
	screen, _, _ := pGetDC.Call(0)
	if screen == 0 {
		return nil, errors.New("GetDC falló")
	}
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bmp, _, _ := pCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	if bmp == 0 {
		return nil, errors.New("CreateCompatibleBitmap falló")
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mem, bmp)
	const srcCopy, captureBlt = 0x00CC0020, 0x40000000
	r, _, _ := pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(x), uintptr(y), srcCopy|captureBlt)
	pSelectObject.Call(mem, old)
	if r == 0 {
		return nil, errors.New("BitBlt falló")
	}
	hdr := bitmapInfoHeader{width: int32(w), height: -int32(h), planes: 1, bitCount: 32}
	hdr.size = uint32(unsafe.Sizeof(hdr))
	buf := make([]byte, w*h*4)
	if r, _, _ := pGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&hdr)), 0); r == 0 {
		return nil, errors.New("GetDIBits falló")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(buf); i += 4 { // BGRA -> RGBA
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], 255
	}
	return img, nil
}
