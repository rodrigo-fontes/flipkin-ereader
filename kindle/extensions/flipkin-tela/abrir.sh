#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > resultado.txt 2>&1

if eips -g abertura.png; then
    printf '%s\n' 'eips concluiu o desenho da abertura FlipKin'
else
    status=$?
    printf 'eips falhou (%s)\n' "$status"
    exit "$status"
fi
