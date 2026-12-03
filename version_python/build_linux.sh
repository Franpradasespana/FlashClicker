#!/usr/bin/env bash
# Empaqueta FlashClicker en un solo fichero ejecutable (dist/FlashClicker) y lo pone en el menú.
# Usa el Python y el GTK 4 que ya trae el sistema: no lleva nada más dentro.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"

if ! /usr/bin/python3 -c 'import gi; gi.require_version("Gtk", "4.0")' 2>/dev/null; then
    echo "Falta GTK 4 para Python. En Ubuntu/Debian: sudo apt install python3-gi gir1.2-gtk-4.0" >&2
    exit 1
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
cp -r flashclicker "$TMP/"
find "$TMP" -name __pycache__ -prune -exec rm -rf {} +
mkdir -p dist
/usr/bin/python3 -m zipapp "$TMP" -o "$TMP/app.pyz" -m flashclicker.gui:main -c

# Delante del zip, un arranque compilado: el gestor de archivos solo abre con doble
# clic programas compilados (un script lo abriría como texto).
if command -v cc >/dev/null; then
    cc -Os -s -o "$TMP/arranque" lanzador/arranque.c
    cat "$TMP/arranque" "$TMP/app.pyz" > dist/FlashClicker
else
    echo "Aviso: sin compilador de C (sudo apt install gcc): el doble clic no funcionará, el menú sí." >&2
    { echo '#!/usr/bin/python3'; cat "$TMP/app.pyz"; } > dist/FlashClicker
fi
chmod +x dist/FlashClicker

printf '\nListo. Ejecutable: %s (%s)\n' "$PWD/dist/FlashClicker" "$(du -h dist/FlashClicker | cut -f1)"
./instalar_lanzador.sh
