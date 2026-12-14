#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > orientacao-tela.txt 2>&1

servico=com.lab126.winmgr
mostrar() {
    printf 'Orientação da interface: '
    lipc-get-prop "$servico" orientation
    if [ -r /sys/class/graphics/fb0/rotate ]; then
        printf 'Rotação do framebuffer: '
        cat /sys/class/graphics/fb0/rotate
    fi
}

printf '%s\n' 'Antes do ajuste:'
mostrar
# A rotina de desligamento da Amazon usa 0 para passar à posição U.
lipc-set-prop "$servico" setAccOrientation 0
for tentativa in 1 2 3 4; do
    if [ "$(lipc-get-prop "$servico" orientation)" = U ]; then
        printf '%s\n' 'Depois do ajuste:'
        mostrar
        exit 0
    fi
    sleep 1
done
printf '%s\n' 'A interface não confirmou a posição U.'
mostrar
exit 1
