#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > tela-bootactions.txt 2>&1

pasta=/app/EinkBootActions/res
backup=reinicio-originais/bootactions
logo=kindle_smile_logo.svg
arvore=Kindle_TreeKid.svg
marca=bootactions-flipkin-reader.svg
ilustracao=bootactions-pagina-em-voo.svg

falhar() {
    printf '%s\n' "$1" >&2
    exit 1
}

raiz_em_modo() {
    awk -v modo="$1" '$2 == "/" && $4 ~ ("(^|,)" modo "(,|$)") { ok = 1 } END { exit !ok }' /proc/mounts
}

[ -e /var/local/decanter/ENABLE_KPP_BOOT ] || falhar 'BootActions não está habilitado neste Kindle.'
[ "$(cksum < "$backup/$logo")" = '3957993443 9607' ] &&
    [ "$(cksum < "$backup/$arvore")" = '498085067 480668' ] ||
    falhar 'Os SVGs originais divergem dos backups verificados.'
[ "$(cksum < "$marca")" = '3082091225 5721' ] &&
    [ "$(cksum < "$ilustracao")" = '231532908 70226' ] ||
    falhar 'Os SVGs FlipKin divergem das artes verificadas.'

case "${1-}" in
    instalar) novo_logo=$marca; nova_arvore=$ilustracao ;;
    restaurar) novo_logo=$backup/$logo; nova_arvore=$backup/$arvore ;;
    *) falhar 'Escolha instalar ou restaurar.' ;;
esac

for nome in "$logo" "$arvore"; do
    [ -f "$pasta/$nome" ] && [ ! -L "$pasta/$nome" ] || falhar 'Um dos SVGs não é um arquivo regular.'
done
cmp -s "$pasta/$logo" "$backup/$logo" || cmp -s "$pasta/$logo" "$marca" ||
    case "$(cksum < "$pasta/$logo")" in
        '2036247427 3029'|'3580151663 3960'|'1013604764 3981'|'1872130295 3960') : ;;
        *) falhar 'O logo instalado tem conteúdo desconhecido.' ;;
    esac
cmp -s "$pasta/$arvore" "$backup/$arvore" || cmp -s "$pasta/$arvore" "$ilustracao" ||
    falhar 'A ilustração instalada tem conteúdo desconhecido.'

if ! cmp -s "$novo_logo" "$pasta/$logo" || ! cmp -s "$nova_arvore" "$pasta/$arvore"; then
    trava=/tmp/flipkin-bootactions.lock
    mkdir "$trava" || falhar 'Já existe uma operação de BootActions em andamento.'
    temporario=
    restaurar=0

    limpar() {
        resultado=$?
        trap - EXIT HUP INT TERM
        manter_temporario=0
        if [ "$restaurar" = 1 ]; then
            if ! mv -f "$temporario/logo.original" "$pasta/$logo"; then
                manter_temporario=1
            fi
            if ! mv -f "$temporario/arvore.original" "$pasta/$arvore"; then
                manter_temporario=1
            fi
            if [ "$manter_temporario" = 0 ]; then
                printf '%s\n' 'A troca falhou e os dois SVGs anteriores foram restaurados.' >&2
            else
                printf 'A restauração foi parcial. Arquivos temporários em %s.\n' "$temporario" >&2
                resultado=1
            fi
        fi
        if [ -n "$temporario" ] && [ "$manter_temporario" = 0 ]; then
            rm -f "$temporario/logo.original" "$temporario/arvore.original" \
                "$temporario/logo.novo" "$temporario/arvore.nova"
            rmdir "$temporario" || resultado=1
        fi
        rmdir "$trava" || resultado=1
        for tentativa in 1 2 3; do
            sync
            mntroot ro || :
            if raiz_em_modo ro; then
                if [ "$resultado" = 0 ]; then
                    printf 'SVGs de BootActions verificados (%s).\n' "$1"
                fi
                exit "$resultado"
            fi
            sleep 1
        done
        falhar 'Não foi possível confirmar a raiz em somente leitura.'
    }

    trap 'limpar "$1"' EXIT
    trap 'exit 1' HUP INT TERM
    mntroot rw
    raiz_em_modo rw
    temporario=$(mktemp -d "$pasta/.flipkin.XXXXXX")
    cp -p "$pasta/$logo" "$temporario/logo.original"
    cp -p "$pasta/$arvore" "$temporario/arvore.original"
    cp -p "$temporario/logo.original" "$temporario/logo.novo"
    cp -p "$temporario/arvore.original" "$temporario/arvore.nova"
    cat "$novo_logo" > "$temporario/logo.novo"
    cat "$nova_arvore" > "$temporario/arvore.nova"
    cmp "$novo_logo" "$temporario/logo.novo"
    cmp "$nova_arvore" "$temporario/arvore.nova"
    cmp "$pasta/$logo" "$temporario/logo.original"
    cmp "$pasta/$arvore" "$temporario/arvore.original"
    restaurar=1
    mv -f "$temporario/logo.novo" "$pasta/$logo"
    mv -f "$temporario/arvore.nova" "$pasta/$arvore"
    cmp "$novo_logo" "$pasta/$logo"
    cmp "$nova_arvore" "$pasta/$arvore"
    restaurar=0
else
    printf 'SVGs de BootActions já verificados (%s).\n' "$1"
fi
cksum "$pasta/$logo" "$pasta/$arvore"
