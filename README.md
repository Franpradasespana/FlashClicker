<p align="center">
  <img src="assets/iconos/128.png" width="96" alt="Icono de FlashClicker">
</p>

<h1 align="center">FlashClicker</h1>

<p align="center">
  Autoclicker rápido y ligero para <b>Linux</b> (X11 y Wayland) y <b>Windows</b>.<br>
  Un solo ejecutable, sin instalar nada, con teclas globales y bandeja del sistema.
</p>

<p align="center">
  <img src="docs/captura.png" width="800" alt="Ventana de FlashClicker">
</p>

## Ventajas

- **Funciona en Wayland.** La mayoría de autoclickers de Linux solo funcionan en X11 y en
  Ubuntu, Fedora y otras distribuciones actuales no hacen nada. FlashClicker usa un ratón
  virtual del kernel, así que funciona igual en Wayland que en X11.
- **Un solo ejecutable, sin dependencias.** Unos 12 MB en Linux y 11 MB en Windows. No hace falta
  instalar Python, .NET, Java ni librerías: se copia y se abre.
- **Rápido y preciso.** Hasta 1.000 tandas de clics por segundo, con un ritmo constante aunque el
  equipo vaya cargado (no se acumulan ráfagas). Pararlo es instantáneo, incluso con intervalos largos.
- **Funciona en segundo plano.** Se controla con teclas globales sin tener que volver a la
  ventana, y se queda en la bandeja del sistema junto al reloj.
- **Varios monitores.** El punto fijo se elige sobre una captura de todo el escritorio y cae en
  el píxel exacto, también en el segundo monitor.
- **Sin sorpresas.** Código abierto, sin conexión a Internet, sin anuncios ni telemetría. Solo se
  abre una copia: abrirlo otra vez muestra la ventana que ya estaba.
- **Recuerda tu configuración** entre usos.

## Funcionalidades

| | |
|---|---|
| **Botón** | Izquierdo, central o derecho |
| **Tipo de clic** | Clics repetidos, o *mantener pulsado hasta parar* (para arrastrar o mantener una acción) |
| **Velocidad** | N clics cada X milisegundos, con los clics por segundo calculados. 2 clics = doble clic |
| **Intervalo aleatorio** | Varía cada intervalo ± X ms para que el ritmo no sea perfecto (parece más humano) |
| **Mantener cada clic** | Deja el botón pulsado X ms en cada clic (algunos juegos no registran clics demasiado rápidos) |
| **Dónde** | Donde esté el ratón, o siempre en un **punto fijo** elegido con un clic sobre una captura de la pantalla |
| **Cuándo parar** | Tras un tiempo (segundos, minutos u horas), tras N clics, lo que llegue antes, o hasta pararlo a mano |
| **Teclas globales** | Iniciar y parar con cualquier tecla o combinación (`F6`, `Ctrl+F6`, `Ctrl+Shift+Q`…). La misma tecla para las dos alterna marcha y paro |
| **Mantener para clicar** | Opción de clicar solo mientras se mantiene pulsada la tecla de iniciar |
| **Bandeja del sistema** | Al cerrar la ventana (o minimizarla, en Windows) sigue junto al reloj. El icono lleva un punto verde mientras clica. Menú: Mostrar, Iniciar/Parar, Salir |

La configuración se guarda en `~/.config/flashclicker/config.json` (Windows:
`%AppData%\flashclicker\config.json`).

## Compilar

Necesita Go 1.24+ y, para Linux, las cabeceras de Wayland/EGL (en Ubuntu ya suelen estar).

```bash
./build.sh           # dist/flashclicker (Linux) y dist/FlashClicker.exe (Windows) + menú
./build.sh linux     # solo Linux
./build.sh windows   # solo Windows (se compila desde Linux, sin cgo)
```

Para que el ejecutable de Linux funcione también en sesiones X11:
`sudo apt install libxkbcommon-x11-dev libx11-xcb-dev` (sin ellas, solo Wayland).

## Linux: permisos

En Wayland ningún programa puede clicar ni leer el teclado de otras ventanas por las vías
normales, así que FlashClicker usa un ratón virtual del kernel (`/dev/uinput`) y lee los
teclados directamente (`/dev/input`). La primera vez sale un aviso con **Dar permiso**: pide la
contraseña (pkexec) e instala `/etc/udev/rules.d/70-flashclicker.rules`, que da ese acceso al
usuario con la sesión abierta («uaccess»). Se aplica al momento. Para quitarlo:

```bash
sudo rm /etc/udev/rules.d/70-flashclicker.rules /etc/modules-load.d/flashclicker-uinput.conf
```

El punto fijo usa un segundo dispositivo virtual de tipo «puntero absoluto», que el escritorio
reparte sobre todos los monitores. La captura para elegirlo se pide al portal del escritorio;
Ubuntu muestra su herramienta de captura y hay que pulsar «Capturar».

La bandeja en GNOME necesita la extensión *AppIndicator* (viene activada en Ubuntu).

## Windows

No necesita permisos. Clics con `SendInput`, teclas consultando su estado cada 8 ms, captura
con GDI. Con escalado de pantalla (125 %, 150 %…) trabaja en píxeles reales.

## Pruebas

```bash
go test ./internal/...
go test -tags render,novulkan,nox11 -run TestRender . -args -out /tmp   # capturas de la ventana
go test -tags render,novulkan,nox11 -run TestCapturaReadme .          # rehace docs/captura.png
go run -tags novulkan,nox11 ./herramientas/probar keys 5000             # ver las teclas (Linux)
```

## Estructura

| Ruta | Qué hace |
|---|---|
| `main.go` | Arranque, una sola copia, bandeja |
| `ui.go` | Ventana principal |
| `picker.go` | Ventana para elegir el punto sobre la captura |
| `internal/config` | Configuración y guardado |
| `internal/engine` | Bucle de clics (común a todos los sistemas) |
| `internal/keys` | Nombres de teclas y combinaciones |
| `internal/platform` | Ratón, teclas, permisos y captura de Linux y Windows |
| `internal/trayicon` | Iconos de la bandeja |
| `version_python/` | Versión anterior en Python + GTK (Linux), como referencia |
