#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > boot-configuracao.txt 2>&1

job=flipkin-abertura.conf
destino=/etc/upstart/$job
temporario=$destino.tmp
remontar=0

limpar() {
    if [ "$remontar" -eq 1 ]; then
        rm -f "$temporario"
        mntroot ro
    fi
}
trap limpar EXIT
trap 'exit 1' HUP INT TERM

case "${1-}" in
    ativar)
        test -f /etc/upstart/lab126_gui.conf
        test -f /etc/upstart/kppmainapp.conf
        command -v lipc-wait-event >/dev/null
        if [ -f "$destino" ]; then
            cmp "$job" "$destino"
        else
            mntroot rw
            remontar=1
            cp "$job" "$temporario"
            cmp "$job" "$temporario"
            mv "$temporario" "$destino"
            mntroot ro
            remontar=0
        fi
        touch boot-ativo
        rm -f boot-resultado.txt
        printf '%s\n' 'Abertura automatica ativada para o proximo boot.'
        ;;
    desativar)
        rm -f boot-ativo
        printf '%s\n' 'Abertura automatica desativada.'
        ;;
    *)
        exit 2
        ;;
esac
