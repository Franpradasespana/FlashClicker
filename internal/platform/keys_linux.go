package platform

import (
	"encoding/binary"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"flashclicker/internal/keys"
)

// hasKey lee /sys/.../capabilities/key: palabras hex, la más alta primero.
func hasKey(bitmask string, code int) bool {
	n := new(big.Int)
	words := strings.Fields(bitmask)
	for _, w := range words {
		v, ok := new(big.Int).SetString(w, 16)
		if !ok {
			return false
		}
		n.Lsh(n, 64).Or(n, v)
	}
	return n.Bit(code) == 1
}

// keyboardPaths devuelve los /dev/input/eventN que parecen teclados.
func keyboardPaths() []string {
	var out []string
	matches, _ := filepath.Glob("/dev/input/event*")
	for _, p := range matches {
		sys := filepath.Join("/sys/class/input", filepath.Base(p), "device")
		name, err1 := os.ReadFile(filepath.Join(sys, "name"))
		caps, err2 := os.ReadFile(filepath.Join(sys, "capabilities", "key"))
		if err1 != nil || err2 != nil {
			continue
		}
		n := strings.TrimSpace(string(name))
		if n == VirtualMouseName || n == VirtualPointerName {
			continue
		}
		if hasKey(string(caps), keys.KeyA) || hasKey(string(caps), keys.KeyF1) {
			out = append(out, p)
		}
	}
	return out
}

func openKeyboard(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

func canReadKeyboards() bool {
	for _, p := range keyboardPaths() {
		if f, err := openKeyboard(p); err == nil {
			f.Close()
			return true
		}
	}
	return false
}

// ListenKeys lee todos los teclados en segundo plano. Busca teclados nuevos
// cada 2 s (también los que pasan a ser legibles tras dar permiso).
func ListenKeys(h KeyHandler) {
	var mu sync.Mutex
	open := map[string]bool{}
	read := func(path string, f *os.File) {
		defer func() {
			f.Close()
			mu.Lock()
			delete(open, path)
			mu.Unlock()
			h(-1, 0, path) // aviso: teclado desconectado
		}()
		buf := make([]byte, 24*64)
		for {
			n, err := f.Read(buf)
			if err != nil {
				return
			}
			for off := 0; off+24 <= n; off += 24 {
				typ := binary.NativeEndian.Uint16(buf[off+16:])
				code := binary.NativeEndian.Uint16(buf[off+18:])
				value := int32(binary.NativeEndian.Uint32(buf[off+20:]))
				if typ == evKey {
					h(int(code), int(value), path)
				}
			}
		}
	}
	go func() {
		for {
			for _, p := range keyboardPaths() {
				mu.Lock()
				already := open[p]
				mu.Unlock()
				if already {
					continue
				}
				if f, err := openKeyboard(p); err == nil {
					mu.Lock()
					open[p] = true
					mu.Unlock()
					go read(p, f)
				}
			}
			time.Sleep(2 * time.Second)
		}
	}()
}
