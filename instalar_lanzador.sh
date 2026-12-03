#!/usr/bin/env bash
# Pone FlashClicker en el menú de aplicaciones (solo para tu usuario), con su icono.
# Para quitarlo: ./instalar_lanzador.sh --quitar
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
DIR="$PWD"
ICONOS="${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor"
APPS="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
DESKTOP="$APPS/io.github.flashclicker.desktop"

if [ "${1:-}" = "--quitar" ]; then
    rm -f "$DESKTOP"
    find "$ICONOS" \( -name 'flashclicker.png' -o -name 'flashclicker.svg' \) -delete 2>/dev/null || true
    echo "Lanzador de FlashClicker quitado."
    exit 0
fi
[ -x dist/flashclicker ] || { echo "Compila primero: ./build.sh linux" >&2; exit 1; }

for s in 16 24 32 48 64 128 256 512; do
    install -Dm644 "assets/iconos/$s.png" "$ICONOS/${s}x${s}/apps/flashclicker.png"
done
install -Dm644 assets/flashclicker.svg "$ICONOS/scalable/apps/flashclicker.svg"

mkdir -p "$APPS"
cat > "$DESKTOP" <<DESK
[Desktop Entry]
Type=Application
Name=FlashClicker
Comment=Autoclicker: clic izquierdo, central o derecho con teclas de inicio y parada
Exec="$DIR/dist/flashclicker"
Path=$DIR
Icon=flashclicker
Terminal=false
Categories=Utility;
StartupWMClass=io.github.flashclicker
StartupNotify=true
DESK
chmod +x "$DESKTOP"
command -v update-desktop-database >/dev/null && update-desktop-database "$APPS" 2>/dev/null || true
command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -f -t "$ICONOS" >/dev/null 2>&1 || true
echo "FlashClicker en el menú de aplicaciones (abre: $DIR/dist/flashclicker)."
