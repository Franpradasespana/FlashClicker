// FlashClicker: autoclicker para Linux (X11 y Wayland) y Windows.
package main

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"fyne.io/systray"
	"gioui.org/app"

	"flashclicker/internal/config"
	"flashclicker/internal/platform"
	"flashclicker/internal/trayicon"
)

const Version = "2.0.0"

func main() {
	app.ID = "io.github.flashclicker"

	// Una sola copia: si ya está abierta, se le pide que muestre su ventana.
	ln, ok := singleInstance()
	if !ok {
		return
	}

	u := newUI(config.Path())
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			c.Close()
			if strings.TrimSpace(line) == "show" {
				u.showMain()
			}
		}
	}()

	u.trayOK = platform.TrayAvailable()
	if u.trayOK {
		go runTray(u)
	}
	platform.ListenKeys(u.onKey)
	u.showMain()
	app.Main()
}

// singleInstance devuelve el socket de esta copia, o false si ya había otra
// abierta (y le ha pedido que se muestre).
func singleInstance() (net.Listener, bool) {
	addr := "@flashclicker-" + strconv.Itoa(os.Getuid()) // Linux: socket abstracto
	if runtime.GOOS == "windows" {
		user := os.Getenv("USERNAME")
		addr = filepath.Join(os.TempDir(), "flashclicker-"+user+".sock")
	}
	ln, err := net.Listen("unix", addr)
	if err == nil {
		return ln, true
	}
	if c, err := net.Dial("unix", addr); err == nil {
		c.Write([]byte("show\n"))
		c.Close()
		return nil, false
	}
	// Socket huérfano de una copia que se cerró mal (Windows).
	os.Remove(addr)
	ln, err = net.Listen("unix", addr)
	if err != nil {
		return dummyListener{}, true // seguir sin protección antes que no abrir
	}
	return ln, true
}

type dummyListener struct{ net.Listener }

func (dummyListener) Accept() (net.Conn, error) { select {} }

// ---------- bandeja del sistema ----------

var trayToggle *systray.MenuItem

func runTray(u *UI) {
	runtime.LockOSThread() // en Windows la bandeja necesita su propio hilo
	// El icono se da ANTES de arrancar: en Linux, si se da mientras la librería
	// publica el icono en el bus, se pierde y la bandeja queda vacía.
	systray.SetIcon(trayicon.Idle())
	systray.SetTitle("FlashClicker")
	systray.SetTooltip("FlashClicker — parado")
	systray.Run(func() {
		show := systray.AddMenuItem("Mostrar FlashClicker", "Abrir la ventana")
		trayToggle = systray.AddMenuItem("Iniciar", "Empezar a clicar")
		systray.AddSeparator()
		quit := systray.AddMenuItem("Salir", "Cerrar FlashClicker del todo")
		systray.SetOnTapped(u.showMain)
		// Y otra vez al rato, por si acaso.
		time.AfterFunc(time.Second, func() {
			running := u.eng.Running()
			status := "parado"
			if running {
				status = "clicando"
			}
			systray.SetTitle("FlashClicker")
			updateTray(running, status)
		})
		for {
			select {
			case <-show.ClickedCh:
				u.showMain()
			case <-trayToggle.ClickedCh:
				if u.eng.Running() {
					u.stopClicking()
				} else {
					u.startClicking()
				}
			case <-quit.ClickedCh:
				u.quit()
			}
		}
	}, nil)
}

// updateTray refleja en el icono si está clicando.
func updateTray(running bool, status string) {
	if trayToggle == nil {
		return
	}
	if running {
		systray.SetIcon(trayicon.Active())
		trayToggle.SetTitle("Parar")
	} else {
		systray.SetIcon(trayicon.Idle())
		trayToggle.SetTitle("Iniciar")
	}
	systray.SetTooltip("FlashClicker — " + status)
}
