#!/usr/bin/env bash
# Lanza FlashClicker desde el código (sin empaquetar).
DIR="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
cd "$DIR" && exec /usr/bin/python3 -m flashclicker "$@"
