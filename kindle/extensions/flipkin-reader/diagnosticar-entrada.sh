#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > diagnostico-entrada.log 2>&1

printf 'Data do diagnóstico: '
date '+%Y-%m-%d %H:%M:%S %z'
printf 'Tempo desde o boot (segundos): '
cat /proc/uptime
if [ -e automatico ]; then
    printf 'Ativação (segundos Unix): '
    stat -c '%Y' automatico
else
    printf 'O marcador automatico está ausente.\n'
fi
printf 'Agora (segundos Unix): '
date '+%s'

if [ -f /etc/upstart/flipkin-reader.conf ]; then
    if cmp -s flipkin-reader.conf /etc/upstart/flipkin-reader.conf; then
        printf 'Configuração instalada confere com a cópia USB.\n'
    else
        printf 'A configuração instalada diverge da cópia USB.\n'
    fi
else
    printf 'Configuração do leitor ausente no Upstart.\n'
fi
for job in flipkin-reader lab126_gui kppmainapp; do
    status "$job" || :
done
printf '\nOrientação atual:\n'
for propriedade in accelerometer orientation; do
    printf '%s: ' "$propriedade"
    timeout 2 lipc-get-prop com.lab126.winmgr "$propriedade" || :
done
for arquivo in /sys/class/graphics/fb0/rotate /sys/class/graphics/fb0/virtual_size; do
    [ -r "$arquivo" ] || continue
    printf '%s: ' "$arquivo"
    cat "$arquivo"
done
printf 'Arquivos de diagnóstico da sessão:\n'
for arquivo in /var/local/flipkin-boot/orientacao-salva \
    /var/local/flipkin-boot/orientacao-desligamento.txt \
    /var/local/flipkin-boot/orientacao-carregamento.txt \
    /var/local/flipkin-boot/tela-intermediaria-aplicacao.txt \
    /tmp/flipkin-reader-boot.log /tmp/flipkin-reader-iniciar.sh \
    /tmp/flipkin-reader-em-execucao/leitor.log /var/log/upstart/flipkin-reader.log leitor-automatico.log; do
    [ -r "$arquivo" ] || continue
    printf '\n%s\n' "$arquivo"
    [ "$arquivo" = /tmp/flipkin-reader-iniciar.sh ] || tail -n 30 "$arquivo"
done
printf '\nÚltimos eventos de orientação do sensor:\n'
dmesg | grep 'orient interrupt happened,' | tail -n 10 || :
