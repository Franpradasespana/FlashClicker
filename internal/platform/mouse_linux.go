package platform

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"flashclicker/internal/engine"
)

// Constantes de <linux/input-event-codes.h> y <linux/uinput.h>.
const (
	evSyn, evKey, evRel, evAbs = 0x00, 0x01, 0x02, 0x03
	relX, relY, relWheel       = 0x00, 0x01, 0x08
	absX, absY                 = 0x00, 0x01
	btnLeft, btnRight, btnMid  = 0x110, 0x111, 0x112
	busVirtual                 = 0x06
	absMax                     = 65535
)

func ioc(dir, nr, size uintptr) uintptr { return dir<<30 | size<<16 | 'U'<<8 | nr }

type uinputSetup struct {
	Bustype, Vendor, Product, Version uint16
	Name                              [80]byte
	FFEffectsMax                      uint32
}

type uinputAbsSetup struct {
	Code                                    uint16
	_                                       uint16
	Value, Min, Max, Fuzz, Flat, Resolution int32
}

var (
	uiDevCreate  = ioc(0, 1, 0)
	uiDevDestroy = ioc(0, 2, 0)
	uiDevSetup   = ioc(1, 3, unsafe.Sizeof(uinputSetup{}))
	uiAbsSetup   = ioc(1, 4, unsafe.Sizeof(uinputAbsSetup{}))
	uiSetEvBit   = ioc(1, 100, 4)
	uiSetKeyBit  = ioc(1, 101, 4)
	uiSetRelBit  = ioc(1, 102, 4)
	uiSetAbsBit  = ioc(1, 103, 4)
)

func ioctlPtr(fd int, req uintptr, p unsafe.Pointer) error {
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

func ioctlInt(fd int, req uintptr, v int) error {
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(v)); e != 0 {
		return e
	}
	return nil
}

// uinputDevice es un dispositivo de entrada virtual del kernel.
type uinputDevice struct {
	fd int
}

func newUinputDevice(name string, setup func(fd int) error) (*uinputDevice, error) {
	fd, err := unix.Open("/dev/uinput", unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("no se puede abrir /dev/uinput: %w", err)
	}
	fail := func(err error) (*uinputDevice, error) {
		unix.Close(fd)
		return nil, fmt.Errorf("no se puede crear «%s»: %w", name, err)
	}
	if err := setup(fd); err != nil {
		return fail(err)
	}
	s := uinputSetup{Bustype: busVirtual, Vendor: 1, Product: 1, Version: 1}
	copy(s.Name[:79], name)
	if err := ioctlPtr(fd, uiDevSetup, unsafe.Pointer(&s)); err != nil {
		return fail(err)
	}
	if err := ioctlPtr(fd, uiDevCreate, nil); err != nil {
		return fail(err)
	}
	waitForDevice(name)
	return &uinputDevice{fd: fd}, nil
}

// emit escribe eventos (tipo, código, valor) seguidos de un SYN_REPORT.
func (d *uinputDevice) emit(events ...[3]int) error {
	buf := make([]byte, 0, 24*(len(events)+1))
	for _, ev := range append(events, [3]int{evSyn, 0, 0}) {
		var b [24]byte // struct input_event: timeval (16) + tipo + código + valor
		binary.NativeEndian.PutUint16(b[16:], uint16(ev[0]))
		binary.NativeEndian.PutUint16(b[18:], uint16(ev[1]))
		binary.NativeEndian.PutUint32(b[20:], uint32(int32(ev[2])))
		buf = append(buf, b[:]...)
	}
	_, err := unix.Write(d.fd, buf)
	return err
}

func (d *uinputDevice) close() {
	ioctlPtr(d.fd, uiDevDestroy, nil)
	unix.Close(d.fd)
}

// waitForDevice espera a que el escritorio vea el dispositivo recién creado;
// si no, el primer clic se pierde.
func waitForDevice(name string) {
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		data, err := os.ReadFile("/proc/bus/input/devices")
		if err != nil {
			break
		}
		if strings.Contains(string(data), `Name="`+name+`"`) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(250 * time.Millisecond)
}

var buttonCodes = map[string]int{"left": btnLeft, "middle": btnMid, "right": btnRight}

// linuxMouse: un ratón relativo para los clics y, solo si hace falta, un
// puntero absoluto (como una tableta) para llevar el ratón a un punto fijo.
type linuxMouse struct {
	mu    sync.Mutex
	rel   *uinputDevice
	abs   *uinputDevice
	nudge bool
}

func NewMouse() (engine.Mouse, error) {
	rel, err := newUinputDevice(VirtualMouseName, func(fd int) error {
		for _, step := range []struct {
			req  uintptr
			vals []int
		}{
			{uiSetEvBit, []int{evKey, evRel}},
			{uiSetKeyBit, []int{btnLeft, btnRight, btnMid}},
			{uiSetRelBit, []int{relX, relY, relWheel}},
		} {
			for _, v := range step.vals {
				if err := ioctlInt(fd, step.req, v); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// El puntero absoluto (para el punto fijo) se crea ya: crearlo al primer
	// clic retrasaría ese clic medio segundo.
	abs, err := newAbsPointer()
	if err != nil {
		rel.close()
		return nil, err
	}
	return &linuxMouse{rel: rel, abs: abs}, nil
}

func (m *linuxMouse) button(b string, down bool) error {
	v := 0
	if down {
		v = 1
	}
	return m.rel.emit([3]int{evKey, buttonCodes[b], v})
}

func (m *linuxMouse) Press(b string) error   { return m.button(b, true) }
func (m *linuxMouse) Release(b string) error { return m.button(b, false) }

func newAbsPointer() (*uinputDevice, error) {
	return newUinputDevice(VirtualPointerName, func(fd int) error {
		if err := ioctlInt(fd, uiSetEvBit, evKey); err != nil {
			return err
		}
		if err := ioctlInt(fd, uiSetKeyBit, btnLeft); err != nil {
			return err
		}
		if err := ioctlInt(fd, uiSetEvBit, evAbs); err != nil {
			return err
		}
		for _, a := range []uint16{absX, absY} {
			if err := ioctlInt(fd, uiSetAbsBit, int(a)); err != nil {
				return err
			}
			s := uinputAbsSetup{Code: a, Max: absMax}
			if err := ioctlPtr(fd, uiAbsSetup, unsafe.Pointer(&s)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (m *linuxMouse) MoveTo(nx, ny float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	x, y := int(nx*absMax+0.5), int(ny*absMax+0.5)
	// El kernel descarta una posición igual a la anterior: si el usuario ha movido
	// el ratón entre medias, el puntero no volvería. Alternamos un paso de 1/65535
	// (invisible) para que siempre sea una posición nueva.
	m.nudge = !m.nudge
	if m.nudge {
		if x < absMax {
			x++
		} else {
			x--
		}
	}
	return m.abs.emit([3]int{evAbs, absX, x}, [3]int{evAbs, absY, y})
}

func (m *linuxMouse) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rel.close()
	m.abs.close()
	return nil
}
