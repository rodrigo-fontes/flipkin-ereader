#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > voltar-ao-kindle.log 2>&1

# Dá tempo para o KUAL fechar antes de pedir a tela inicial.
sleep 1
timeout 5 lipc-set-prop com.lab126.appmgrd start app://com.lab126.booklet.home
printf 'Tela inicial solicitada: %s\n' "$(date)"
