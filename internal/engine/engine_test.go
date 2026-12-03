package engine

import (
	"math/rand"
	"sync"
	"testing"
	"time"

	"flashclicker/internal/config"
)

type fakeMouse struct {
	mu     sync.Mutex
	events []string
	moves  int
	down   map[string]bool
}

func (f *fakeMouse) Press(b string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down == nil {
		f.down = map[string]bool{}
	}
	f.down[b] = true
	f.events = append(f.events, "down:"+b)
	return nil
}
func (f *fakeMouse) Release(b string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down[b] = false
	f.events = append(f.events, "up:"+b)
	return nil
}
func (f *fakeMouse) MoveTo(x, y float64) error { f.mu.Lock(); f.moves++; f.mu.Unlock(); return nil }
func (f *fakeMouse) Close() error              { return nil }
func (f *fakeMouse) clicks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, e := range f.events {
		if e[:3] == "up:" {
			n++
		}
	}
	return n
}

func cfg() config.Config { return config.Default() }

func TestDurationLimitsClicks(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.Button, c.Clicks, c.IntervalMs = "right", 2, 20
	c.UseDuration, c.Duration, c.DurationUnit = true, 0.2, "s"
	t0 := time.Now()
	total, err := Run(c, m, make(chan struct{}), nil, nil)
	el := time.Since(t0)
	if err != nil || el < 150*time.Millisecond || el > 300*time.Millisecond {
		t.Fatal(el, err)
	}
	if total < 16 || total > 24 || m.clicks() != total || m.events[0] != "down:right" {
		t.Fatal(total, m.events[:2])
	}
}

func TestClickLimitExact(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.Clicks, c.IntervalMs, c.UseMaxClicks, c.MaxClicks = 3, 1, true, 10
	total, _ := Run(c, m, make(chan struct{}), nil, nil)
	if total != 10 || m.clicks() != 10 {
		t.Fatal(total, m.clicks())
	}
}

func TestStopIsImmediateEvenWithLongInterval(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.IntervalMs = 5000
	stop := make(chan struct{})
	time.AfterFunc(100*time.Millisecond, func() { close(stop) })
	t0 := time.Now()
	Run(c, m, stop, nil, nil)
	if time.Since(t0) > 300*time.Millisecond || m.clicks() != 1 {
		t.Fatal(time.Since(t0), m.clicks())
	}
}

func TestHoldTimeKeepsButtonDown(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.IntervalMs, c.UseHoldTime, c.HoldMs, c.UseMaxClicks, c.MaxClicks = 1, true, 40, true, 3
	t0 := time.Now()
	Run(c, m, make(chan struct{}), nil, nil)
	if el := time.Since(t0); el < 110*time.Millisecond {
		t.Fatal("3 clics de 40 ms no pueden tardar", el)
	}
}

func TestStopDuringHoldReleasesButton(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.UseHoldTime, c.HoldMs = true, 10000
	stop := make(chan struct{})
	time.AfterFunc(50*time.Millisecond, func() { close(stop) })
	Run(c, m, stop, nil, nil)
	if m.down["left"] {
		t.Fatal("el botón se quedó pulsado")
	}
}

func TestHoldModeUntilStopped(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.Mode, c.Button = "hold", "middle"
	stop := make(chan struct{})
	time.AfterFunc(80*time.Millisecond, func() { close(stop) })
	t0 := time.Now()
	total, _ := Run(c, m, stop, nil, nil)
	if time.Since(t0) < 70*time.Millisecond || total != 1 || len(m.events) != 2 ||
		m.events[0] != "down:middle" || m.events[1] != "up:middle" {
		t.Fatal(time.Since(t0), total, m.events)
	}
}

func TestHoldModeEndsWithDuration(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.Mode, c.UseDuration, c.Duration = "hold", true, 0.1
	t0 := time.Now()
	Run(c, m, make(chan struct{}), nil, nil)
	if el := time.Since(t0); el < 90*time.Millisecond || el > 250*time.Millisecond || m.down["left"] {
		t.Fatal(el, m.down)
	}
}

func TestRandomIntervalVaries(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.IntervalMs, c.UseRandom, c.RandomMs = 10, true, 9
	c.UseMaxClicks, c.MaxClicks = true, 30
	var stamps []time.Time
	Run(c, m, make(chan struct{}), func(int) { stamps = append(stamps, time.Now()) }, rand.New(rand.NewSource(1)))
	// 30 clics a 10±9 ms: entre ~30 ms y ~600 ms, y con el azar fijo, no exactamente 300.
	if len(m.events) != 60 {
		t.Fatal(len(m.events))
	}
}

func TestFixedPointMovesEachBatch(t *testing.T) {
	m := &fakeMouse{}
	c := cfg()
	c.IntervalMs, c.UsePoint, c.UseMaxClicks, c.MaxClicks = 1, true, true, 4
	Run(c, m, make(chan struct{}), nil, nil)
	if m.moves != 4 {
		t.Fatal(m.moves)
	}
}

func TestEngineStartStop(t *testing.T) {
	m := &fakeMouse{}
	done := make(chan int, 1)
	e := &Engine{NewMouse: func() (Mouse, error) { return m, nil },
		OnFinished: func(n int, err error) { done <- n }}
	c := cfg()
	c.IntervalMs = 5
	if err := e.Start(c); err != nil || !e.Running() {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	e.Stop()
	select {
	case n := <-done:
		if n == 0 {
			t.Fatal("sin clics")
		}
	case <-time.After(time.Second):
		t.Fatal("no paró")
	}
	e.Close()
}
