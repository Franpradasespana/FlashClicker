// Package engine contiene el bucle de clics, independiente del sistema operativo.
package engine

import (
	"math/rand"
	"sync"
	"time"

	"flashclicker/internal/config"
)

// Mouse es lo que cada sistema operativo sabe hacer con el ratón.
type Mouse interface {
	Press(button string) error
	Release(button string) error
	// MoveTo lleva el puntero a (nx, ny), coordenadas 0..1 sobre todo el escritorio.
	MoveTo(nx, ny float64) error
	Close() error
}

// Run hace clics según cfg hasta que se cierra stop, se agota la duración o
// se llega al límite de clics. Devuelve el total de clics hechos.
func Run(cfg config.Config, m Mouse, stop <-chan struct{}, onCount func(int), rnd *rand.Rand) (int, error) {
	cfg = cfg.Normalized()
	if onCount == nil {
		onCount = func(int) {}
	}
	if rnd == nil {
		rnd = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	start := time.Now()
	var deadline time.Time
	if d := cfg.DurationLimit(); d > 0 {
		deadline = start.Add(d)
	}
	expired := func() bool { return !deadline.IsZero() && !time.Now().Before(deadline) }
	// wait espera d (sin pasar del final); devuelve false si se pidió parar.
	wait := func(d time.Duration) bool {
		if !deadline.IsZero() {
			if rem := time.Until(deadline); rem < d {
				d = rem
			}
		}
		if d <= 0 {
			select {
			case <-stop:
				return false
			default:
				return true
			}
		}
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-stop:
			return false
		case <-t.C:
			return true
		}
	}

	if cfg.UsePoint {
		if err := m.MoveTo(cfg.PointX, cfg.PointY); err != nil {
			return 0, err
		}
	}

	// Mantener pulsado hasta parar.
	if cfg.Mode == "hold" {
		if err := m.Press(cfg.Button); err != nil {
			return 0, err
		}
		onCount(1)
		for !expired() && wait(time.Hour) {
		}
		return 1, m.Release(cfg.Button)
	}

	base := time.Duration(cfg.IntervalMs) * time.Millisecond
	hold := time.Duration(0)
	if cfg.UseHoldTime {
		hold = time.Duration(cfg.HoldMs) * time.Millisecond
	}
	limit := cfg.ClickLimit()
	total := 0
	next := start
	lastReport := time.Time{}

	for !expired() {
		select {
		case <-stop:
			onCount(total)
			return total, nil
		default:
		}
		if cfg.UsePoint && total > 0 {
			// Por si el usuario ha movido el ratón entre tanda y tanda.
			if err := m.MoveTo(cfg.PointX, cfg.PointY); err != nil {
				return total, err
			}
		}
		batch := cfg.Clicks
		if limit > 0 && batch > limit-total {
			batch = limit - total
		}
		for i := 0; i < batch; i++ {
			if err := m.Press(cfg.Button); err != nil {
				return total, err
			}
			stopped := hold > 0 && !wait(hold)
			if err := m.Release(cfg.Button); err != nil {
				return total, err
			}
			total++
			if stopped {
				onCount(total)
				return total, nil
			}
		}
		if now := time.Now(); now.Sub(lastReport) >= 100*time.Millisecond {
			onCount(total)
			lastReport = now
		}
		if limit > 0 && total >= limit {
			break
		}

		interval := base
		if cfg.UseRandom && cfg.RandomMs > 0 {
			interval += time.Duration(rnd.Intn(2*cfg.RandomMs+1)-cfg.RandomMs) * time.Millisecond
		}
		if interval < time.Millisecond {
			interval = time.Millisecond
		}
		next = next.Add(interval)
		if now := time.Now(); next.Before(now.Add(-base)) {
			next = now // vamos con retraso: no recuperar en ráfaga
		}
		if !wait(time.Until(next)) {
			break
		}
	}
	onCount(total)
	return total, nil
}

// Engine lanza y para Run en segundo plano y mantiene el ratón virtual abierto.
type Engine struct {
	NewMouse   func() (Mouse, error)
	OnCount    func(int)
	OnFinished func(total int, err error)

	mu      sync.Mutex
	mouse   Mouse
	stop    chan struct{}
	running bool
}

func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// Prepare crea ya el ratón virtual (crearlo tarda un poco: así el primer
// clic sale al instante). Si falla no pasa nada: Start lo reintenta.
func (e *Engine) Prepare() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mouse != nil {
		return nil
	}
	m, err := e.NewMouse()
	if err != nil {
		return err
	}
	e.mouse = m
	return nil
}

// Start empieza a clicar; devuelve error si no se puede crear el ratón virtual.
func (e *Engine) Start(cfg config.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil
	}
	if e.mouse == nil {
		m, err := e.NewMouse()
		if err != nil {
			return err
		}
		e.mouse = m
	}
	e.stop = make(chan struct{})
	e.running = true
	go func(m Mouse, stop chan struct{}) {
		total, err := Run(cfg, m, stop, e.OnCount, nil)
		e.mu.Lock()
		e.running = false
		e.mu.Unlock()
		if e.OnFinished != nil {
			e.OnFinished(total, err)
		}
	}(e.mouse, e.stop)
	return nil
}

func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running && e.stop != nil {
		select {
		case <-e.stop:
		default:
			close(e.stop)
		}
	}
}

// Close para y libera el ratón virtual.
func (e *Engine) Close() {
	e.Stop()
	for i := 0; i < 100 && e.Running(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mouse != nil {
		e.mouse.Close()
		e.mouse = nil
	}
}
