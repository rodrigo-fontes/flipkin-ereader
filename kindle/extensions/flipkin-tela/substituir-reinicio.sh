#!/bin/sh
set -eu

cd "$(dirname "$0")"
case "${2-reboot}" in
    reboot|preparar|carregar|localizado|mensagem) exec > "substituicao-${2-reboot}.txt" 2>&1 ;;
    *) exit 2 ;;
esac

case "${2-reboot}" in
    localizado)
        alvo=/var/local/blanket/low_level_screens/images/reboot.raw.gz
        arte=reader/reinicio.raw.gz
        ;;
    reboot)
        alvo=/opt/amazon/low_level_screens/reboot.png
        arte=reader/reinicio-reserva.png
        ;;
    preparar)
        alvo=/usr/share/blanket/splash/bg_logo.png
        arte=marca-firmware.png
        ;;
    carregar)
        alvo=/opt/amazon/low_level_screens/splash.png
        arte=marca-firmware.png
        ;;
    mensagem)
        alvo=/usr/share/locale/pt/LC_MESSAGES/blanket.mo
        arte=blanket-pt-reinicio.mo
        ;;
    *) exit 2 ;;
esac
pasta=${alvo%/*}
original=reinicio-originais/${pasta##*/}/${alvo##*/}
if [ "${2-}" = localizado ]; then
    original=rastreio-boot-assets/reboot.raw.gz
    checksum=$(cksum < "$original")
    case "$checksum" in
        '3038019679 27465') ;;
        *) printf '%s\n' 'A cópia original diverge do arquivo exportado antes do teste.'; exit 1 ;;
    esac
fi
if [ "${2-}" = mensagem ]; then
    original=reinicio-originais/locale-pt-blanket.mo
    if [ -L "$alvo" ] || [ ! -f "$alvo" ] ||
        [ "$(cksum < "$original")" != '1687346060 16719' ] ||
        [ "$(cksum < "$arte")" != '3458452284 16719' ]; then
        printf '%s\n' 'O catálogo original ou a tradução FlipKin diverge da versão verificada.'
        exit 1
    fi
fi
arte_anterior() {
    case "${2-}:$(cksum < "$alvo")" in
        'reboot:3387816083 18642'|'preparar:2037529236 19354'|'carregar:2037529236 19354'|'localizado:2795728915 16003'|\
        'mensagem:3084507169 16719'|'localizado:432955602 18177'|\
        'reboot:4061581371 11405'|'preparar:1628806932 16844'|'carregar:1628806932 16844') return 0 ;;
        *) return 1 ;;
    esac
}

temporario=$alvo.flipkin-tmp
case "${1-}" in
    instalar)
        imagem=$arte
        cmp -s "$alvo" "$original" || cmp -s "$alvo" "$imagem" ||
            arte_anterior "$@" ||
            cmp "$alvo" "$imagem"
        ;;
    restaurar)
        imagem=$original
        cmp -s "$alvo" "$imagem" || cmp -s "$alvo" "$arte" ||
            arte_anterior "$@" ||
            cmp "$alvo" "$arte"
        ;;
    *) exit 2 ;;
esac

test -s "$original"
case "${2-}" in
    localizado)
        gzip -t "$imagem"
        test "$(gzip -cd "$imagem" | wc -c)" -eq 2150400
        ;;
    mensagem) ;; # Os dois catálogos já foram verificados pelo checksum.
    *) test "$(od -An -tx1 -N29 "$imagem")" = "$(od -An -tx1 -N29 "$original")" ;;
esac

raiz_em_modo() {
    awk -v modo="$1" '$2 == "/" && $4 ~ ("(^|,)" modo "(,|$)") { ok = 1 } END { exit !ok }' /proc/mounts
}

restaurar_raiz() {
    for tentativa in 1 2 3; do
        sync
        mntroot ro || :
        if raiz_em_modo ro; then
            return 0
        fi
        sleep 1
    done
    printf '%s\n' 'Não foi possível confirmar a raiz em somente leitura.' >&2
    return 1
}

if ! cmp -s "$imagem" "$alvo"; then
    remontar() {
        rm -f "$temporario"
        restaurar_raiz
    }
    if [ "${2-}" != localizado ]; then
        trap remontar EXIT
        mntroot rw
        raiz_em_modo rw
    else
        trap 'rm -f "$temporario"' EXIT
    fi
    trap 'exit 1' HUP INT TERM
    cp -p "$alvo" "$temporario"
    cat "$imagem" > "$temporario"
    cmp "$imagem" "$temporario"
    mv -f "$temporario" "$alvo"
    sync
    cmp "$imagem" "$alvo"
    cksum "$alvo"
    if [ "${2-}" != localizado ]; then
        restaurar_raiz
    fi
    trap - EXIT HUP INT TERM
fi

cmp "$imagem" "$alvo"
printf 'Arquivo verificado em %s (%s).\n' "$alvo" "$1"
