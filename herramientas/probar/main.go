//go:build linux

// Herramienta de diagnóstico (solo Linux): probar teclas, mover el puntero y ver permisos.
//
//	go run ./herramientas/probar perm
//	go run ./herramientas/probar keys 5000     # imprime las teclas durante 5 s
//	go run ./herramientas/probar move 0.5 0.5  # lleva el puntero al centro del escritorio
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"flashclicker/internal/keys"
	"flashclicker/internal/platform"
)

func main() {
	switch os.Args[1] {
	case "keys": // escucha teclas N segundos e imprime combinaciones
		var tr keys.Tracker
		platform.ListenKeys(func(code, value int, src string) {
			if code < 0 {
				tr.Forget(src)
				return
			}
			if ev, ok := tr.Feed(src, code, value); ok {
				fmt.Printf("%v %s %s\n", ev.Down, ev.Combo, ev.Key)
			}
		})
		d, _ := strconv.Atoi(os.Args[2])
		time.Sleep(time.Duration(d) * time.Millisecond)
	case "move": // mueve el puntero a varios puntos
		m, err := platform.NewMouse()
		if err != nil {
			fmt.Println("ERROR", err)
			os.Exit(1)
		}
		for i := 2; i+1 < len(os.Args); i += 2 {
			x, _ := strconv.ParseFloat(os.Args[i], 64)
			y, _ := strconv.ParseFloat(os.Args[i+1], 64)
			m.MoveTo(x, y)
			fmt.Println("movido", x, y)
			time.Sleep(300 * time.Millisecond)
		}
		m.Close()
	case "perm":
		fmt.Println("permisos:", platform.PermissionsOK(), "bandeja:", platform.TrayAvailable())
	}
}
