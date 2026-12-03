// Package keys pone nombre a las teclas (con los códigos de Linux, también
// en Windows, para que la configuración sirva en los dos) y sigue las
// combinaciones con Ctrl/Alt/Shift/Super.
package keys

import (
	"strconv"
	"strings"
)

// Modificadores por código de tecla de Linux (izquierda y derecha cuentan igual).
var Modifiers = map[int]string{
	29: "Ctrl", 97: "Ctrl", 56: "Alt", 100: "Alt",
	42: "Shift", 54: "Shift", 125: "Super", 126: "Super",
}

var modifierOrder = []string{"Ctrl", "Alt", "Shift", "Super"}

var names = map[int]string{
	1: "ESC", 14: "BACKSPACE", 15: "TAB", 28: "ENTER", 57: "SPACE", 58: "CAPSLOCK",
	69: "NUMLOCK", 70: "SCROLLLOCK", 99: "SYSRQ", 102: "HOME", 103: "UP", 104: "PAGEUP",
	105: "LEFT", 106: "RIGHT", 107: "END", 108: "DOWN", 109: "PAGEDOWN", 110: "INSERT",
	111: "DELETE", 119: "PAUSE", 127: "COMPOSE", 12: "MINUS", 13: "EQUAL", 26: "LEFTBRACE",
	27: "RIGHTBRACE", 39: "SEMICOLON", 40: "APOSTROPHE", 41: "GRAVE", 43: "BACKSLASH",
	51: "COMMA", 52: "DOT", 53: "SLASH", 86: "102ND",
	55: "KPASTERISK", 74: "KPMINUS", 78: "KPPLUS", 83: "KPDOT", 96: "KPENTER", 98: "KPSLASH",
	71: "KP7", 72: "KP8", 73: "KP9", 75: "KP4", 76: "KP5", 77: "KP6",
	79: "KP1", 80: "KP2", 81: "KP3", 82: "KP0", 87: "F11", 88: "F12",
	29: "LEFTCTRL", 97: "RIGHTCTRL", 56: "LEFTALT", 100: "RIGHTALT",
	42: "LEFTSHIFT", 54: "RIGHTSHIFT", 125: "LEFTMETA", 126: "RIGHTMETA",
}

func init() {
	for i, c := range "1234567890" {
		names[2+i] = string(c)
	}
	for _, row := range []struct {
		keys  string
		start int
	}{{"QWERTYUIOP", 16}, {"ASDFGHJKL", 30}, {"ZXCVBNM", 44}} {
		for i, c := range row.keys {
			names[row.start+i] = string(c)
		}
	}
	for i := 0; i < 10; i++ {
		names[59+i] = "F" + strconv.Itoa(i+1) // F1-F10
	}
	for i := 0; i < 12; i++ {
		names[183+i] = "F" + strconv.Itoa(i+13) // F13-F24
	}
}

const (
	KeyEsc = 1
	KeyA   = 30
	KeyF1  = 59
)

// Name: 64 -> "KEY_F6".
func Name(code int) string {
	if n, ok := names[code]; ok {
		return "KEY_" + n
	}
	return "KEY_" + strconv.Itoa(code)
}

// Combo une modificadores y tecla en orden fijo: "Ctrl+Shift+KEY_F6".
func Combo(mods map[string]bool, key string) string {
	parts := []string{}
	for _, m := range modifierOrder {
		if mods[m] {
			parts = append(parts, m)
		}
	}
	return strings.Join(append(parts, key), "+")
}

// MainKey: "Ctrl+KEY_F6" -> "KEY_F6".
func MainKey(combo string) string {
	parts := strings.Split(combo, "+")
	return parts[len(parts)-1]
}

// Pretty: "Ctrl+KEY_F6" -> "Ctrl+F6".
func Pretty(combo string) string {
	parts := strings.Split(combo, "+")
	parts[len(parts)-1] = strings.TrimPrefix(parts[len(parts)-1], "KEY_")
	return strings.Join(parts, "+")
}

// Event es una tecla normal pulsada (Down, con su combinación) o soltada.
type Event struct {
	Combo string // solo al pulsar: "Ctrl+KEY_F6"
	Key   string // "KEY_F6"
	Down  bool
}

// Tracker sigue los modificadores pulsados en todos los teclados.
type Tracker struct {
	held map[string]map[int]bool
}

// Feed procesa una tecla (value 1 = pulsada, 0 = soltada, 2 = repetición).
func (t *Tracker) Feed(source string, code, value int) (Event, bool) {
	if t.held == nil {
		t.held = map[string]map[int]bool{}
	}
	if _, isMod := Modifiers[code]; isMod {
		if t.held[source] == nil {
			t.held[source] = map[int]bool{}
		}
		if value == 1 {
			t.held[source][code] = true
		} else if value == 0 {
			delete(t.held[source], code)
		}
		return Event{}, false
	}
	switch value {
	case 1:
		mods := map[string]bool{}
		for _, h := range t.held {
			for c := range h {
				mods[Modifiers[c]] = true
			}
		}
		return Event{Combo: Combo(mods, Name(code)), Key: Name(code), Down: true}, true
	case 0:
		return Event{Key: Name(code)}, true
	}
	return Event{}, false // repetición por mantenerla pulsada
}

// Forget olvida los modificadores de un teclado desconectado.
func (t *Tracker) Forget(source string) { delete(t.held, source) }
