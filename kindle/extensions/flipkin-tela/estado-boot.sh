#!/bin/sh
set -eu
cd "$(dirname "$0")"

# Os marcadores contêm nomes relativos de backup. Mantenha cada conjunto
# no diretório original, mesmo depois de atualizar os arquivos do pacote.
tem_estado() {
    [ -e "$1/ativo" ] || [ -e "$1/pendente" ] || [ -e "$1/carregamento-pendente" ]
}

estado_boot=reader
if tem_estado wing; then
    if tem_estado reader; then
        printf '%s\n' 'Há dois conjuntos de marcadores de boot. Verifique os backups antes de prosseguir.' >&2
        exit 1
    fi
    estado_boot=wing
fi
printf '%s\n' "$estado_boot"
