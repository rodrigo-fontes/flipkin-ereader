#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > reinicio-diagnostico.txt 2>&1

for pasta in /usr/share/blanket/splash /opt/amazon/low_level_screens; do
    [ -d "$pasta" ] || continue
    printf '\n%s\n' "$pasta"
    find "$pasta" -type f -name '*.png' -print
done

# Exporta candidatos que podem ser comparados com a tela fotografada.
for pasta in /usr/share/blanket/splash /opt/amazon/low_level_screens; do
    [ -d "$pasta" ] || continue
    for imagem in "$pasta"/*reboot*.png "$pasta"/*restart*.png "$pasta"/bg*default*.png "$pasta"/bg_logo.png "$pasta"/splash.png "$pasta"/splash_bar.png; do
        [ -f "$imagem" ] || continue
        destino="reinicio-originais/${pasta##*/}"
        mkdir -p "$destino"
        if [ ! -e "$destino/${imagem##*/}" ]; then
            cp "$imagem" "$destino/"
        fi
    done
done
