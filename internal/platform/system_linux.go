package platform

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

// ---------- permisos ----------

// Regla udev con «uaccess»: el sistema da acceso a /dev/uinput y a los
// teclados al usuario con la sesión abierta. Se aplica al momento.
const udevRule = `# FlashClicker: ratón virtual y lectura de teclas para el usuario de la sesión
KERNEL=="uinput", SUBSYSTEM=="misc", OPTIONS+="static_node=uinput", TAG+="uaccess"
SUBSYSTEM=="input", KERNEL=="event*", ENV{ID_INPUT_KEYBOARD}=="1", TAG+="uaccess"
`

const grantScript = `set -e
cat > /etc/udev/rules.d/70-flashclicker.rules <<'EOF'
` + udevRule + `EOF
echo uinput > /etc/modules-load.d/flashclicker-uinput.conf
modprobe uinput || true
udevadm control --reload-rules
udevadm trigger --subsystem-match=misc --sysname-match=uinput
udevadm trigger --subsystem-match=input --action=change
udevadm settle --timeout=5 || true
`

func haveUinput() bool { return unix.Access("/dev/uinput", unix.R_OK|unix.W_OK) == nil }

func PermissionsOK() bool { return haveUinput() && canReadKeyboards() }

func NeedsPermissionGrant() bool { return true }

// GrantPermissions pide la contraseña con la ventana del sistema (pkexec).
func GrantPermissions() error {
	if _, err := exec.LookPath("pkexec"); err != nil {
		return errors.New("no se encuentra pkexec en el sistema")
	}
	out, err := exec.Command("pkexec", "/bin/sh", "-c", grantScript).CombinedOutput()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127) {
			return errors.New("cancelado: no se introdujo la contraseña")
		}
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	for i := 0; i < 20 && !PermissionsOK(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !PermissionsOK() {
		return errors.New("se instaló la regla pero el permiso aún no se ve; prueba a reiniciar el equipo")
	}
	return nil
}

// ---------- bandeja ----------

// TrayAvailable: en GNOME hace falta la extensión de AppIndicator (viene en Ubuntu).
func TrayAvailable() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	var has bool
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0,
		"org.kde.StatusNotifierWatcher").Store(&has)
	return err == nil && has
}

// ---------- captura de pantalla ----------

// Screenshot captura todo el escritorio con el portal del sistema. Primero
// sin preguntar; si el sistema no lo permite, con su herramienta de captura
// (el usuario pulsa «Capturar»).
func Screenshot() (image.Image, error) {
	img, err := portalScreenshot(false)
	if err == nil {
		return img, nil
	}
	return portalScreenshot(true)
}

func portalScreenshot(interactive bool) (image.Image, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	tok := make([]byte, 8)
	rand.Read(tok)
	token := "flashclicker" + hex.EncodeToString(tok)
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	handle := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + token)

	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(handle),
		dbus.WithMatchInterface("org.freedesktop.portal.Request"),
		dbus.WithMatchMember("Response")); err != nil {
		return nil, err
	}
	signals := make(chan *dbus.Signal, 4)
	conn.Signal(signals)

	obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	opts := map[string]dbus.Variant{
		"interactive":  dbus.MakeVariant(interactive),
		"handle_token": dbus.MakeVariant(token),
	}
	if call := obj.Call("org.freedesktop.portal.Screenshot.Screenshot", 0, "", opts); call.Err != nil {
		return nil, fmt.Errorf("el sistema no permite capturas: %w", call.Err)
	}

	timeout := time.After(10 * time.Second)
	if interactive {
		timeout = time.After(3 * time.Minute)
	}
	for {
		select {
		case <-timeout:
			return nil, errors.New("la captura de pantalla no respondió")
		case s := <-signals:
			if s.Path != handle || len(s.Body) < 2 {
				continue
			}
			code, _ := s.Body[0].(uint32)
			results, _ := s.Body[1].(map[string]dbus.Variant)
			if code != 0 {
				return nil, errors.New("captura cancelada")
			}
			uri, _ := results["uri"].Value().(string)
			u, err := url.Parse(uri)
			if err != nil || u.Path == "" {
				return nil, errors.New("la captura no devolvió ninguna imagen")
			}
			f, err := os.Open(u.Path)
			if err != nil {
				return nil, err
			}
			img, _, err := image.Decode(f)
			f.Close()
			os.Remove(u.Path) // la captura la hemos pedido nosotros: no dejar el fichero
			return img, err
		}
	}
}
