#!/bin/sh
set -eu

cd "$(dirname "$0")"
estado_boot=$(/bin/sh ./estado-boot.sh)
exec > configurar-orientacao-boot.txt 2>&1

pasta=/var/local/flipkin-boot
upstart=/etc/upstart
guardar=flipkin-orientacao-guardar.conf
aplicar=flipkin-orientacao-aplicar.conf
remontar=0

raiz_em_modo() {
    awk -v modo="$1" '$2 == "/" && $4 ~ ("(^|,)" modo "(,|$)") { ok = 1 } END { exit !ok }' /proc/mounts
}

restaurar_raiz() {
    for tentativa in 1 2 3; do
        sync
        mntroot ro || :
        if raiz_em_modo ro; then
            remontar=0
            return 0
        fi
        sleep 1
    done
    printf '%s\n' 'Não foi possível confirmar a raiz em somente leitura.' >&2
    return 1
}

copiar() {
    cp "$1" "$2.flipkin-tmp"
    cmp "$1" "$2.flipkin-tmp"
    mv -f "$2.flipkin-tmp" "$2"
}

case "${1-}" in
    ativar)
        if [ -s "$estado_boot/pendente" ]; then
            printf '%s\n' 'Recupere as artes de boot antes de atualizar a orientação.' >&2
            exit 1
        fi
        if [ -e "$upstart/$guardar" ]; then cmp "$guardar" "$upstart/$guardar"; fi
        if [ -e "$upstart/$aplicar" ] && ! cmp -s "$aplicar" "$upstart/$aplicar"; then
            if [ "$(cksum < "$upstart/$aplicar")" != '335395352 301' ]; then
                printf '%s\n' 'O job de carregamento instalado tem conteúdo desconhecido.' >&2
                exit 1
            fi
        fi
        command -v timeout >/dev/null
        fonte_boot=orientacao-boot.sh
        fonte_intermediaria=tela-intermediaria.sh
        esquerda=intermediaria-pagina-em-voo.raw.gz
        direita=intermediaria-botoes-direita.raw.gz
        if [ -s "$estado_boot/ativo" ]; then
            if [ -r reader/ori.sh ]; then fonte_boot=reader/ori.sh; fi
            if [ -r reader/wfm.sh ]; then fonte_intermediaria=reader/wfm.sh; fi
            esquerda=reader/intermediaria-esquerda.raw.gz
            direita=reader/intermediaria-direita.raw.gz
        fi
        for arquivo in "$fonte_boot" "$fonte_intermediaria" "$esquerda" "$direita" reinicio-originais/wfm-splash.raw.gz; do
            if [ ! -r "$arquivo" ]; then
                printf 'Arquivo de orientação indisponível: %s\n' "$arquivo" >&2
                exit 1
            fi
        done
        mkdir -p "$pasta/reinicio-originais"
        copiar "$fonte_boot" "$pasta/orientacao-boot.sh"
        copiar "$fonte_intermediaria" "$pasta/tela-intermediaria.sh"
        copiar "$esquerda" "$pasta/intermediaria-pagina-em-voo.raw.gz"
        copiar "$direita" "$pasta/intermediaria-botoes-direita.raw.gz"
        copiar reinicio-originais/wfm-splash.raw.gz "$pasta/reinicio-originais/wfm-splash.raw.gz"
        if [ ! -f "$upstart/$guardar" ] || ! cmp -s "$aplicar" "$upstart/$aplicar"; then
            limpar() {
                if [ "$remontar" = 1 ]; then restaurar_raiz; fi
            }
            remontar=1
            trap limpar EXIT
            trap 'exit 1' HUP INT TERM
            mntroot rw
            raiz_em_modo rw
            for arquivo in "$guardar" "$aplicar"; do
                if ! cmp -s "$arquivo" "$upstart/$arquivo"; then copiar "$arquivo" "$upstart/$arquivo"; fi
            done
            restaurar_raiz
            trap - EXIT HUP INT TERM
        fi
        if [ -f orientacao-confirmada ]; then
            case "$(cat orientacao-confirmada)" in
                U|D) copiar orientacao-confirmada "$pasta/orientacao-leitor" ;;
                *) printf '%s\n' 'Orientação confirmada inválida.' >&2; exit 1 ;;
            esac
        fi
        timeout 10 /bin/sh "$pasta/orientacao-boot.sh" guardar > "$pasta/orientacao-desligamento.txt" 2>&1
        touch "$pasta/orientacao-ativa"
        if [ -f orientacao-confirmada ]; then rm -f orientacao-confirmada; fi
        sync
        printf '%s\n' 'Orientação automática ativada para os próximos reinícios normais.'
        ;;
    desativar)
        rm -f "$pasta/orientacao-ativa"
        sync
        printf '%s\n' 'Orientação automática do FlipKin desativada.'
        ;;
    *) exit 2 ;;
esac
