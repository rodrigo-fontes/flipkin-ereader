#!/bin/sh
set -eu

# O log guarda nomes de propriedades e níveis, sem nomes ou endereços de fones.
umask 077
pasta=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
destino=$pasta/audio-oasis.log
{
    date
    for servico in com.lab126.audiomgrd com.lab126.btfd; do
        printf '\n%s\n' "$servico"
        timeout 3 lipc-probe -v "$servico" 2>/dev/null |
            awk '$NF ~ /^(speakerVolume|audioOutputConnected|audioCurrentOutput|BTstate|BTenable|btEnabled|BTconnectedDevName)$/ {
                if (tolower($1) ~ /^[rw]+$/ && tolower($2) ~ /^(int|str|hash)$/) print $1, $2, $NF
                else print $NF
            }'
    done
    for atributo in speakerVolume audioOutputConnected audioCurrentOutput; do
        valor=$(timeout 3 lipc-get-prop com.lab126.audiomgrd "$atributo" 2>/dev/null) || valor=
        case "$valor" in
            ''|*[!0-9]*) valor=indisponivel ;;
        esac
        printf '%s=%s\n' "$atributo" "$valor"
    done
    if command -v pactl >/dev/null 2>&1; then
        case "$(timeout 3 pactl get-default-sink 2>/dev/null)" in
            bluez_sink.*|bluez_output.*) printf 'pactl=bluetooth\n' ;;
            *) printf 'pactl=sem-rota-bluetooth\n' ;;
        esac
    else
        printf 'pactl=indisponivel\n'
    fi
} > "$destino"
