#!/bin/sh
set -eu

cd "$(dirname "$0")"
compartilhado=/usr/share/blanket/bg_default.png
backup=rastreio-boot-assets/bg_reboot.png
modo=${2-reinicio}

case "$modo" in
    reinicio)
        exec > tela-blanket.txt 2>&1
        alvo=/usr/share/blanket/shutdown/bg_reboot.png
        arte=reinicio-blanket.png
        ;;
    carregamento)
        exec > tela-blanket-carregamento.txt 2>&1
        alvo=/usr/share/blanket/splash/bg_default.png
        arte=carregamento-pagina-em-voo.png
        ;;
    *) exit 2 ;;
esac

falhar() {
    printf '%s\n' "$1" >&2
    exit 1
}

estado() {
    if [ -L "$alvo" ] && [ "$(readlink "$alvo")" = "$compartilhado" ]; then
        printf '%s\n' original
    elif [ -L "$alvo" ] || [ ! -f "$alvo" ]; then
        printf '%s\n' desconhecido
    elif cmp -s "$alvo" "$arte"; then
        printf '%s\n' flipkin
    elif [ "$modo" = reinicio ]; then
        case "$(cksum < "$alvo")" in
            '1221758359 8568'|'1347861142 7507'|'4256019975 7184'|'158339899 9575'|'3200310260 9571') printf '%s\n' flipkin-anterior ;;
            *) printf '%s\n' desconhecido ;;
        esac
    else
        case "$(cksum < "$alvo")" in
            '4114673346 19876') printf '%s\n' flipkin-anterior ;;
            *) printf '%s\n' desconhecido ;;
        esac
    fi
}

case "${1-}" in
    instalar) esperado=flipkin ;;
    restaurar) esperado=original ;;
    *) falhar 'Escolha instalar ou restaurar.' ;;
esac

[ "$(cksum < "$backup")" = '3550773242 18645' ] && cmp -s "$backup" "$compartilhado" ||
    falhar 'O fundo original do Blanket diverge do backup.'
[ -s "$arte" ] && [ "$(od -An -tx1 -N29 "$arte")" = "$(od -An -tx1 -N29 "$backup")" ] ||
    falhar 'A imagem FlipKin diverge do formato do PNG original.'

atual=$(estado)
[ "$atual" != desconhecido ] || falhar 'O fundo de reinício tem um estado desconhecido.'
if [ "$atual" != "$esperado" ]; then
    temporario=
    limpar() {
        if [ -n "$temporario" ]; then
            rm -f "$temporario/bg_reboot.png" || :
            rmdir "$temporario" || :
        fi
        sync
        mntroot ro
    }

    mntroot rw
    trap limpar EXIT
    trap 'exit 1' HUP INT TERM
    temporario=$(mktemp -d "${alvo%/*}/.flipkin.XXXXXX")
    if [ "$esperado" = flipkin ]; then
        cp "$arte" "$temporario/bg_reboot.png"
        chmod 644 "$temporario/bg_reboot.png"
        cmp "$arte" "$temporario/bg_reboot.png"
    else
        ln -s "$compartilhado" "$temporario/bg_reboot.png"
    fi
    [ "$(estado)" = "$atual" ] || falhar 'O fundo de reinício mudou durante a operação.'
    mv -f "$temporario/bg_reboot.png" "$alvo"
    limpar
    trap - EXIT HUP INT TERM
fi

[ "$(estado)" = "$esperado" ] && cmp -s "$backup" "$compartilhado" ||
    falhar 'A verificação final do fundo de reinício falhou.'
cksum "$alvo" "$compartilhado"
printf 'Tela nativa de reinício verificada (%s).\n' "$esperado"
