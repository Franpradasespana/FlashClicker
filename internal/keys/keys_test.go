package keys

import "testing"

const (
	f6, a, lctrl, rctrl, lshift, lalt = 64, 30, 29, 97, 42, 56
)

func feed(t *Tracker, src string, code, v int) Event {
	e, _ := t.Feed(src, code, v)
	return e
}

func TestPlainKeyDownUpAndRepeat(t *testing.T) {
	var tr Tracker
	if e := feed(&tr, "kb", f6, 1); e.Combo != "KEY_F6" || !e.Down {
		t.Fatal(e)
	}
	if _, ok := tr.Feed("kb", f6, 2); ok {
		t.Fatal("la repetición no debe dar evento")
	}
	if e := feed(&tr, "kb", f6, 0); e.Down || e.Key != "KEY_F6" {
		t.Fatal(e)
	}
}

func TestModifiersFixedOrder(t *testing.T) {
	var tr Tracker
	feed(&tr, "kb", lshift, 1)
	feed(&tr, "kb", rctrl, 1)
	if e := feed(&tr, "kb", f6, 1); e.Combo != "Ctrl+Shift+KEY_F6" {
		t.Fatal(e)
	}
	feed(&tr, "kb", lshift, 0)
	if e := feed(&tr, "kb", f6, 1); e.Combo != "Ctrl+KEY_F6" {
		t.Fatal(e)
	}
	feed(&tr, "kb", rctrl, 0)
	if e := feed(&tr, "kb", f6, 1); e.Combo != "KEY_F6" {
		t.Fatal(e)
	}
}

func TestModifierAloneGivesNothing(t *testing.T) {
	var tr Tracker
	if _, ok := tr.Feed("kb", lctrl, 1); ok {
		t.Fatal()
	}
	if _, ok := tr.Feed("kb", lctrl, 0); ok {
		t.Fatal()
	}
}

func TestOtherKeyboardAndForget(t *testing.T) {
	var tr Tracker
	feed(&tr, "kb1", lalt, 1)
	if e := feed(&tr, "kb2", a, 1); e.Combo != "Alt+KEY_A" {
		t.Fatal(e)
	}
	tr.Forget("kb1")
	if e := feed(&tr, "kb2", a, 1); e.Combo != "KEY_A" {
		t.Fatal(e)
	}
}

func TestNames(t *testing.T) {
	for code, want := range map[int]string{64: "KEY_F6", 30: "KEY_A", 2: "KEY_1", 88: "KEY_F12",
		194: "KEY_F24", 57: "KEY_SPACE", 999: "KEY_999"} {
		if Name(code) != want {
			t.Fatal(code, Name(code))
		}
	}
	if Pretty("Ctrl+Alt+KEY_F6") != "Ctrl+Alt+F6" || Pretty("KEY_F7") != "F7" ||
		MainKey("Ctrl+KEY_F6") != "KEY_F6" {
		t.Fatal()
	}
}
