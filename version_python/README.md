# FlashClicker

Autoclicker para Linux con interfaz gráfica (Python + GTK 4). Funciona en **X11 y en Wayland**
(GNOME, KDE…), porque hace los clics con un ratón virtual del kernel (`/dev/uinput`) y lee las
teclas directamente de los teclados (`/dev/input`), sin depender del servidor gráfico.

No usa librerías externas: solo Python 3 y GTK 4, que ya vienen con Ubuntu/GNOME. El ejecutable
ocupa unos 28 KB: un arranque compilado en C (`lanzador/arranque.c`, para que el gestor de
archivos lo abra con doble clic) seguido del código Python comprimido en zip.

## Qué permite

- Elegir botón **izquierdo, central o derecho**.
- **Velocidad**: N clics cada X milisegundos (muestra los clics por segundo resultantes).
  Con 2 clics cada tanda es un doble clic.
- **Cuándo parar**: casilla *Limitar el tiempo* (segundos, minutos u horas) y casilla *Limitar
  el número de clics*. Sin ninguna, sigue hasta que lo pares; con las dos, lo que llegue antes.
- **Tecla o combinación de inicio y de parada** globales (funcionan con la ventana en segundo
  plano): `F6`, `Ctrl+F6`, `Ctrl+Shift+Q`… Por defecto `F6` inicia y `F7` para. Pulsa el botón
  de la tecla y luego la combinación que quieras (`Esc` cancela). Los modificadores deben
  coincidir exactamente (`Ctrl+F6` no se dispara con `F6` sola, ni al revés), y mantener la tecla
  pulsada no repite. Si pones la misma en las dos, cada pulsación alterna marcha/paro.
- Recuerda la configuración en `~/.config/flashclicker/config.json`.

El clic se hace donde esté el puntero en ese momento.

## Uso

```bash
./build_linux.sh        # crea dist/FlashClicker (un solo fichero) y lo pone en el menú
```

Ábrelo desde el menú («FlashClicker») o con doble clic en `dist/FlashClicker`. Sin empaquetar:
`./flashclicker.sh`.

Si falta GTK 4 para Python (otras distribuciones): `sudo apt install python3-gi gir1.2-gtk-4.0`.
Para compilar el arranque hace falta `gcc`; sin él se genera un script que funciona desde el
menú pero no con doble clic.

### Permisos

La primera vez sale un aviso con el botón **Dar permiso**: pide tu contraseña con la ventana del
sistema (pkexec) e instala `/etc/udev/rules.d/70-flashclicker.rules`. Esa regla da acceso a
`/dev/uinput` y a los teclados al usuario que tiene la sesión abierta («uaccess»), y se aplica
al momento, sin cerrar sesión. Para quitarla:

```bash
sudo rm /etc/udev/rules.d/70-flashclicker.rules /etc/modules-load.d/flashclicker-uinput.conf
```

`./instalar_lanzador.sh --quitar` quita el acceso del menú.

## Pruebas

```bash
python3 -m unittest discover -s tests -v
```

## Estructura

| Fichero | Qué hace |
|---|---|
| `flashclicker/config.py` | Configuración, validación y guardado |
| `flashclicker/linux_input.py` | Ratón virtual (uinput) y lectura de teclados, en Python puro |
| `flashclicker/clicker.py` | Bucle de clics en un hilo |
| `flashclicker/hotkeys.py` | Teclas y combinaciones globales |
| `flashclicker/permisos.py` | Botón «Dar permiso» (pkexec + regla udev) |
| `flashclicker/gui.py` | Ventana (GTK 4) |
