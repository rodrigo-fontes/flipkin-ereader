#!/bin/sh
set -eu

# O log guarda nomes de propriedades e níveis, sem nomes ou endereços de fones.
umask 077
export LC_ALL=C
pasta=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
destino=$pasta/audio-oasis.log

capacidade_bluez() {
    if ! command -v dbus-send >/dev/null 2>&1; then
        echo 'bluez=sem-dbus-send'
        return
    fi
    dono=$(timeout 3 dbus-send --system --print-reply --dest=org.freedesktop.DBus \
        /org/freedesktop/DBus org.freedesktop.DBus.NameHasOwner string:org.bluez 2>/dev/null) || {
        echo 'bluez=barramento-indisponivel'
        return
    }
    if ! printf '%s\n' "$dono" | awk '$1=="boolean" && $2=="true" { ok=1 } END { exit !ok }'; then
        echo 'bluez=sem-servico'
        return
    fi
    if objetos=$(timeout 3 dbus-send --system --print-reply --dest=org.bluez \
        / org.freedesktop.DBus.ObjectManager.GetManagedObjects 2>/dev/null); then
        # GetManagedObjects inclui nomes e endereços. Grave somente contagens.
        printf '%s\n' "$objetos" | awk '
            $1=="string" && $2=="\"org.bluez.Adapter1\"" { adaptadores++ }
            $1=="string" && $2=="\"org.bluez.Device1\"" { dispositivos++ }
            END { print "bluez-object-manager=sim"; print "bluez-adapter1=" adaptadores+0; print "bluez-device1=" dispositivos+0 }'
        return
    fi
    if timeout 3 dbus-send --system --print-reply --dest=org.bluez \
        / org.bluez.Manager.DefaultAdapter >/dev/null 2>&1; then
        echo 'bluez-legacy-manager=sim'
    else
        echo 'bluez=interface-nao-identificada'
    fi
}

relatar_socket() {
    estado=nao
    if [ -n "$2" ] && [ -S "$2" ]; then estado=sim; fi
    printf '%s=%s\n' "$1" "$estado"
}

sockets_pulse() {
    servidor=${PULSE_SERVER:-}
    socket=
    case "$servidor" in
        unix:/*) socket=${servidor#unix:}; socket=${socket%% *} ;;
        /*) socket=${servidor%% *} ;;
    esac
    relatar_socket pulse-env-socket "$socket"
    socket=
    if [ -n "${XDG_RUNTIME_DIR:-}" ]; then socket=$XDG_RUNTIME_DIR/pulse/native; fi
    relatar_socket pulse-xdg-socket "$socket"
    relatar_socket pulse-system-socket /var/run/pulse/native
}

capacidade_pulse() {
    if placas=$(timeout 3 pactl list cards 2>/dev/null); then
        printf '%s\n' "$placas" | awk '
            /^Card #[0-9]+$/ { bluetooth=0 }
            $1=="Name:" && $2~/^bluez_card\./ { bluetooth=1; total++ }
            bluetooth && $1=="Active" && $2=="Profile:" {
                perfil=tolower($3)
                if (perfil ~ /^a2dp[-_](sink|output)([-_][a-z0-9_-]+)?$/ || perfil=="a2dp") a2dp++
                else if (perfil ~ /^(hfp|hsp|headset|handsfree)/) chamada++
                else if (perfil=="off") desligado++
                else desconhecido++
            }
            END {
                print "cartoes-bt=" total+0
                print "perfis-a2dp=" a2dp+0
                print "perfis-chamada=" chamada+0
                print "perfis-off=" desligado+0
                print "perfis-desconhecidos=" desconhecido+0
            }'
    else
        echo 'cartoes-bt=indisponivel'
    fi
}
{
    date
    capacidade_bluez
    sockets_pulse
    for programa in paplay pacat gst-launch-0.10 gst-launch-1.0; do
        if command -v "$programa" >/dev/null 2>&1; then
            printf '%s=disponivel\n' "$programa"
        else
            printf '%s=ausente\n' "$programa"
        fi
    done
    for processo in btfd bsa_server audiomgrd playermgr; do
        estado=nao-detectado
        if command -v pidof >/dev/null 2>&1 && timeout 3 pidof "$processo" >/dev/null 2>&1; then
            estado=detectado
        fi
        printf 'processo-%s=%s\n' "$processo" "$estado"
    done
    for servico in com.lab126.audiomgrd com.lab126.btfd com.lab126.playermgr; do
        printf '\n%s\n' "$servico"
        timeout 3 lipc-probe -v "$servico" 2>/dev/null |
            awk '$NF ~ /^(speakerVolume|audioOutputConnected|audioCurrentOutput|BTstate|BTenable|btEnabled|BTconnectedDevName|DiscoverA2DP|ListDiscovered|ListPaired|ListConnected|Bond|Connect|Disconnect|Unbond|PairUserConfirmation|Open|Close|Play|Stop|Pause|Seek|InPlayback|Position|Duration|gstLogLevel)$/ {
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
    valor=$(timeout 3 lipc-get-prop com.lab126.playermgr InPlayback 2>/dev/null) || valor=
    case "$valor" in ''|*[!0-9]*) valor=indisponivel ;; esac
    printf 'playermgr-InPlayback=%s\n' "$valor"
    nome=$(timeout 3 lipc-get-prop com.lab126.btfd BTconnectedDevName 2>/dev/null) && {
        if [ -n "$nome" ]; then echo 'btfd=conectado'; else echo 'btfd=sem-nome'; fi
    } || echo 'btfd=indisponivel'
    if command -v pactl >/dev/null 2>&1; then
        capacidade_pulse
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
