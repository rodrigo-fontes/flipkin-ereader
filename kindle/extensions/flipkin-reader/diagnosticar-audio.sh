#!/bin/sh
set -eu

# O log guarda nomes de propriedades e níveis, sem nomes ou endereços de fones.
umask 077
export LC_ALL=C
pasta=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
destino=$pasta/audio-oasis.log
{
    date
    for servico in com.lab126.audiomgrd com.lab126.btfd; do
        printf '\n%s\n' "$servico"
        timeout 3 lipc-probe -v "$servico" 2>/dev/null |
            awk '$NF ~ /^(speakerVolume|audioOutputConnected|audioCurrentOutput|BTstate|BTenable|btEnabled|BTconnectedDevName|DiscoverA2DP|ListDiscovered|ListPaired|ListConnected|Bond|Connect|Disconnect|Unbond|PairUserConfirmation)$/ {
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
    nome=$(timeout 3 lipc-get-prop com.lab126.btfd BTconnectedDevName 2>/dev/null) && {
        if [ -n "$nome" ]; then echo 'btfd=conectado'; else echo 'btfd=sem-nome'; fi
    } || echo 'btfd=indisponivel'
    if command -v pactl >/dev/null 2>&1; then
        # Versões antigas do PulseAudio só expõem a saída padrão em "info".
        padrao=$(timeout 3 pactl get-default-sink 2>/dev/null) ||
            padrao=$(timeout 3 pactl info 2>/dev/null | awk '/^Default Sink: / {print $3}')
        case "$padrao" in
            bluez_sink.*|bluez_output.*) echo 'pactl=bluetooth' ;;
            '') echo 'pactl=sem-informacao' ;;
            *) echo 'pactl=outra-saida' ;;
        esac
        if saidas=$(timeout 3 pactl list sinks 2>/dev/null); then
            printf '%s\n' "$saidas" | awk '
                /^Sink #[0-9]+$/ {id=substr($2,2); bt=0; estado="desconhecido"}
                $1=="State:" && $2~/^(RUNNING|IDLE|SUSPENDED)$/ {estado=$2}
                $1=="Name:" && $2~/^bluez_(sink|output)\./ && id~/^[0-9]+$/ {
                    bt=1; total++; print "saida-bt=" id " estado=" estado
                }
                bt && $1=="Mute:" && $2~/^(yes|no)$/ {print "mudo=" $2}
                bt && $1=="Volume:" {
                    for(i=2;i<=NF;i++) if($i~/^[0-9]+%$/) print "volume-canal=" $i
                }
                END { print "saidas-bt=" total+0 }
            '
        else
            echo 'saidas-bt=indisponivel'
        fi
        if fluxos=$(timeout 3 pactl list short sink-inputs 2>/dev/null); then
            printf '%s\n' "$fluxos" | awk '
                $1~/^[0-9]+$/ && $2~/^[0-9]+$/ {n++; print "fluxo-na-saida=" $2}
                END {print "fluxos=" n+0}
            '
        else
            echo 'fluxos=indisponivel'
        fi
    else
        echo 'pactl=indisponivel'
    fi
} > "$destino"
