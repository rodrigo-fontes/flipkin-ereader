#!/bin/sh
set -eu

cd "$(dirname "$0")"
estado_boot=$(/bin/sh ./estado-boot.sh)
if [ "${1-}" = restaurar ]; then
    exec > ajustar-layout.txt 2>&1
    if [ -s "$estado_boot/ativo" ] || [ -s "$estado_boot/pendente" ]; then
        /bin/sh ./arte-boot-reader.sh restaurar
    fi
    /bin/sh ./configurar-orientacao-boot.sh desativar
    printf '%s\n' 'Ajuste automático de orientação do FlipKin desativado.'
    /bin/sh ./tela-intermediaria.sh restaurar
    printf '%s\n' 'Tela intermediária do Kindle restaurada.'
    /bin/sh ./tela-bootactions.sh restaurar
    printf '%s\n' 'Tela de carregamento do Kindle restaurada.'
    /bin/sh ./tela-blanket.sh restaurar
    printf '%s\n' 'Fundo de reinício do Kindle restaurado.'
    /bin/sh ./substituir-reinicio.sh restaurar mensagem
    printf '%s\n' 'Mensagem de reinício do Kindle restaurada.'
    exit 0
fi
if [ "${1-}" = logo ]; then
    exec > ajustar-layout.txt 2>&1
    exec /bin/sh ./arte-boot-reader.sh instalar
fi
if [ "${1-}" = pagina-em-voo ]; then
    exec > ajustar-pagina-em-voo.txt 2>&1
    if [ -s "$estado_boot/ativo" ]; then
        exec /bin/sh ./arte-boot-reader.sh instalar
    fi
    /bin/sh ./tela-bootactions.sh instalar
    /bin/sh ./tela-intermediaria.sh instalar
    printf '%s\n' 'Tela intermediária e carregamento atualizados.'
    exit 0
fi
exec > ajustar-layout.txt 2>&1

/bin/sh ./tela-bootactions.sh instalar
printf '%s\n' 'Logo e ilustração de carregamento verificados.'
/bin/sh ./tela-blanket.sh instalar
printf '%s\n' 'Fundo da tela de reinício verificado.'
/bin/sh ./substituir-reinicio.sh instalar mensagem
printf '%s\n' 'Mensagem de reinício verificada.'
