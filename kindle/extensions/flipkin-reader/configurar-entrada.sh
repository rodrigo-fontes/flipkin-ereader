#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec 3>&1
exec > entrada-automatica.log 2>&1

job=flipkin-reader.conf
destino=/etc/upstart/$job
temporario=$destino.tmp
remontar=0

limpar() {
    if [ "$remontar" -eq 1 ]; then
        rm -f "$temporario"
        mntroot ro
    fi
}
trap limpar EXIT
trap 'exit 1' HUP INT TERM

case "${1-}" in
    ativar)
        grep -Eq 'Kindle 5\.16\.2\.1\.1([^0-9]|$)' /etc/prettyversion.txt
        test -x leitor
        command -v eips >/dev/null
        test -s o-mapa-das-mares.epub
        test -f /etc/upstart/lab126_gui.conf
        test -f /etc/upstart/kppmainapp.conf
        command -v initctl >/dev/null
        if ! cmp -s "$job" "$destino"; then
            if [ -e "$destino" ]; then
                # Revisões antigas de flipkin-reader.conf, compatíveis com 5.16.2.1.1.
                # 644 bytes é o job legado. As revisões de 1494 e 1547 bytes
                # são as versões de a901282 e 55b197c, respectivamente.
                # 2800 bytes é a revisão anterior à proteção de entrada.
                case "$(cksum < "$destino")" in
                    '4197131068 644'|'830234657 1494'|'2123852965 1547'|'395439865 2800') ;;
                    *)
                        printf 'Configuração instalada desconhecida. Atualização interrompida.\n' >&2
                        exit 1
                        ;;
                esac
            fi
            mntroot rw
            remontar=1
            cp "$job" "$temporario"
            cmp "$job" "$temporario"
            mv "$temporario" "$destino"
            mntroot ro
            remontar=0
        fi
        touch automatico
        sync
        aviso='Entrada automática habilitada para o próximo boot.'
        if ! grep -Eq '^[[:space:]]*export FLIPKIN_AUTOMATICO_COM_SENHA=1[[:space:]]*$' "$destino"; then
            if [ ! -x /var/local/system ]; then
                aviso='Não foi possível verificar o bloqueio do Kindle. Abra o Reader manualmente após o desbloqueio.'
            elif [ -e /var/local/system/userpasswdenabled ] || [ -L /var/local/system/userpasswdenabled ]; then
                aviso='Com a senha do Kindle ativa, o Reader não abrirá automaticamente. Desbloqueie o Kindle e abra o Reader manualmente.'
            fi
        fi
        printf '%s\n' "$aviso"
        printf '%s\n' "$aviso" >&3 || :
        exec 3>&-
        initctl reload-configuration
        if ! initctl status "${job%.conf}" | grep -q ' start/'; then
            timeout 8 initctl start "${job%.conf}"
        fi
        ;;
    desativar)
        rm -f automatico
        sync
        printf 'Entrada automática desabilitada para o próximo boot.\n'
        ;;
    *) exit 2 ;;
esac
