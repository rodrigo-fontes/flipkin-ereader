#!/bin/sh
set -eu

cd "$(dirname "$0")"
servico=com.lab126.winmgr
estado=orientacao-salva
leitor=orientacao-leitor

orientacao_do_leitor() {
    [ -r "$leitor" ] || return 1
    read -r valor < "$leitor" || return 1
    case "$valor" in
        U|D) printf '%s\n' "$valor" ;;
        *) return 1 ;;
    esac
}

case "${1-}" in
    guardar)
        orientacao=$(orientacao_do_leitor) ||
            orientacao=$(timeout 2 lipc-get-prop "$servico" accelerometer 2>/dev/null) || orientacao=
        case "$orientacao" in
            U|D) ;;
            *) orientacao=$(timeout 2 lipc-get-prop "$servico" orientation 2>/dev/null) || orientacao= ;;
        esac
        case "$orientacao" in
            U) acao=instalar-direita ;;
            D) acao=instalar ;;
            *) printf '%s\n' 'Sem leitura de retrato. Mantida a última posição.'; exit 0 ;;
        esac
        temporario=$(mktemp ./orientacao.XXXXXX)
        trap 'rm -f "$temporario"' EXIT
        printf '%s\n' "$orientacao" > "$temporario"
        mv -f "$temporario" "$estado"
        printf 'Orientação salva para o início do próximo boot: %s\n' "$orientacao"
        /bin/sh ./tela-intermediaria.sh "$acao"
        ;;
    aplicar)
        if orientacao=$(orientacao_do_leitor); then
            origem=leitor
        else
            # Uma posição deitada não define o retrato.
            evento=$(dmesg | awk '/orient interrupt happened,/{ ultimo=$0 } END { print ultimo }')
            case "$evento" in
                *'looking portrait upright') orientacao=U; origem=sensor ;;
                *'looking portrait upside-down') orientacao=D; origem=sensor ;;
                *)
                    orientacao=
                    if [ -r "$estado" ]; then read -r orientacao < "$estado" || orientacao=; fi
                    origem=posicao-salva
                    ;;
            esac
        fi
        # Ângulos da API nativa setAccOrientation do winmgr, em graus.
        case "$orientacao" in
            U) angulo=0 ;;
            D) angulo=180 ;;
            *) printf '%s\n' 'Sem orientação disponível. Seguindo o comportamento nativo.'; exit 0 ;;
        esac
        # O evento starting bootactions pode chegar antes do registro do winmgr no LIPC.
        tentativa=1
        while [ "$tentativa" -le 12 ]; do
            atual=$(timeout 1 lipc-get-prop "$servico" orientation 2>/dev/null) || atual=indisponivel
            if [ "$atual" != indisponivel ] && [ "$atual" != "$orientacao" ]; then
                if timeout 1 lipc-set-prop "$servico" setAccOrientation "$angulo"; then
                    atual=$(timeout 1 lipc-get-prop "$servico" orientation 2>/dev/null) || atual=indisponivel
                fi
            fi
            printf 'BootActions: pedido=%s, origem=%s, observado=%s, tentativa=%s\n' \
                "$orientacao" "$origem" "$atual" "$tentativa"
            [ "$atual" != "$orientacao" ] || exit 0
            [ "$tentativa" -lt 12 ] || break
            sleep 1
            tentativa=$((tentativa + 1))
        done
        exit 1
        ;;
    *) exit 2 ;;
esac
