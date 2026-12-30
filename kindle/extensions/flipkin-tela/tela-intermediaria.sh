#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > tela-intermediaria-aplicacao.txt 2>&1

alvo=/mnt/wfm/images/splash.raw.gz
original=reinicio-originais/wfm-splash.raw.gz
arte=intermediaria-pagina-em-voo.raw.gz
arte_direita=intermediaria-botoes-direita.raw.gz

falhar() {
    printf '%s\n' "$1" >&2
    exit 1
}

case "${1-}" in
    instalar) imagem=$arte ;;
    instalar-direita) imagem=$arte_direita ;;
    restaurar) imagem=$original ;;
    *) falhar 'Escolha instalar ou restaurar.' ;;
esac

[ "$(cksum < "$original")" = '3126030626 32446' ] || falhar 'O backup do fundo original diverge.'
case "$(cksum < "$arte")" in
    '127774286 18362'|'104861565 32300'|'2464867470 25914'|'1299772278 34247'|'4016339532 15595'|'2303421520 30041') ;;
    *) falhar 'A arte FlipKin diverge da versão verificada.' ;;
esac
if [ "$imagem" = "$arte_direita" ]; then
    case "$(cksum < "$arte_direita")" in
        '52640958 18352'|'765318347 32224'|'1988713613 25675'|'2145574981 33965'|'4080805226 13990'|'1011885648 29651') ;;
        *) falhar 'A arte para botões à direita diverge.' ;;
    esac
fi
gzip -t "$imagem"
[ "$(gzip -dc "$imagem" | wc -c)" -eq 2150400 ] || falhar 'O tamanho do quadro descompactado diverge.'

trava=/tmp/flipkin-splash-wfm.lock
mkdir "$trava" || falhar 'Já há uma operação de imagem intermediária em andamento.'
temporario=
montou=0

limpar() {
    codigo=$?
    trap - EXIT HUP INT TERM
    if [ -n "$temporario" ]; then rm -f "$temporario" || codigo=1; fi
    if [ "$montou" = 1 ]; then
        sync
        umount /mnt/wfm || codigo=1
    fi
    rmdir "$trava" || codigo=1
    exit "$codigo"
}
trap limpar EXIT
trap 'exit 1' HUP INT TERM

if ! awk '$2 == "/mnt/wfm" { ok = 1 } END { exit !ok }' /proc/mounts; then
    mount -t vfat -o rw /dev/mmcblk2p4 /mnt/wfm
    montou=1
fi
awk '$1 == "/dev/mmcblk2p4" && $2 == "/mnt/wfm" && $3 == "vfat" && $4 ~ /(^|,)rw(,|$)/ { ok = 1 } END { exit !ok }' /proc/mounts ||
    falhar 'A montagem em /mnt/wfm diverge da encontrada no diagnóstico.'
[ -f "$alvo" ] && [ ! -L "$alvo" ] || falhar 'O fundo do initramfs não é um arquivo regular.'
cmp -s "$alvo" "$original" || cmp -s "$alvo" "$arte" ||
    case "$(cksum < "$alvo")" in
        '2280790960 24565'|'2145574981 33965'|'4080805226 13990'|'1011885648 29651'|'1299772278 34247'|'4016339532 15595'|'2303421520 30041'|'1988713613 25675'|'2524216984 24664'|'127774286 18362'|'52640958 18352'|'104861565 32300'|'765318347 32224'|'2464867470 25914') : ;;
        *) falhar 'O fundo instalado tem conteúdo desconhecido.' ;;
    esac

if ! cmp -s "$alvo" "$imagem"; then
    temporario=$(mktemp "${alvo%/*}/.flipkin-splash.XXXXXX")
    cp "$imagem" "$temporario"
    cmp "$imagem" "$temporario"
    mv -f "$temporario" "$alvo"
    sync
fi
cmp "$imagem" "$alvo"
cksum "$alvo"
printf 'Tela intermediária verificada (%s).\n' "$1"
