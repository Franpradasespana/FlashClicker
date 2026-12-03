#!/usr/bin/env bash
# Compila FlashClicker para Linux (dist/flashclicker) y Windows (dist/FlashClicker.exe),
# y pone el de Linux en el menú de aplicaciones.
#   ./build.sh           los dos
#   ./build.sh linux     solo Linux
#   ./build.sh windows   solo Windows
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
export PATH="$HOME/.local/go/bin:$HOME/go/bin:/usr/local/go/bin:$PATH"
VERSION=$(sed -n 's/^const Version = "\(.*\)"/\1/p' main.go)
QUE="${1:-todo}"
mkdir -p dist

if [ "$QUE" != windows ]; then
    # Sin Vulkan (usa OpenGL). X11 solo si están sus cabeceras; sin ellas, solo Wayland.
    TAGS=novulkan
    if ! pkg-config --exists xkbcommon-x11 x11-xcb 2>/dev/null; then
        TAGS="$TAGS,nox11"
        echo "Aviso: sin cabeceras de X11 -> el ejecutable de Linux solo funcionará en Wayland." >&2
        echo "       Para X11 también: sudo apt install libxkbcommon-x11-dev libx11-xcb-dev" >&2
    fi
    go build -tags "$TAGS" -trimpath -ldflags "-s -w" -o dist/flashclicker .
    echo "Linux:   dist/flashclicker ($(du -h dist/flashclicker | cut -f1))"
    ./instalar_lanzador.sh
fi

if [ "$QUE" != linux ]; then
    go run gioui.org/cmd/gogio@latest -target windows -arch amd64 \
        -icon assets/flashclicker.png -name FlashClicker -appid io.github.flashclicker \
        -version "$VERSION.0" -ldflags "-s -w" -o dist/FlashClicker.exe .
    rm -f ./*.syso  # intermedio que deja gogio
    echo "Windows: dist/FlashClicker.exe ($(du -h dist/FlashClicker.exe | cut -f1))"
fi
