#!/bin/sh
set -eu

cd "$(dirname "$0")"
arte=${1:-abertura-teste.png}
case "$arte" in
    abertura-teste.png) exec > abertura.log 2>&1 ;;
    pagina-em-voo-v2.png) exec > pagina-em-voo-v2.log 2>&1 ;;
    *) exit 2 ;;
esac

printf 'Entrada KUAL: %s\n' "$(date)"
uname -smr
cat /etc/prettyversion.txt
cat /proc/bus/input/devices
for property in orientation accelerometer; do
    printf '%s: ' "$property"
    timeout 2 lipc-get-prop com.lab126.winmgr "$property" || :
done

# O menu precisa terminar de redesenhar antes da primeira atualização.
sleep 1
request_home() {
    timeout 5 lipc-set-prop com.lab126.appmgrd start app://com.lab126.booklet.home
    printf 'Retorno à interface solicitado: %s\n' "$(date)"
}
trap request_home EXIT
trap 'exit 1' HUP INT TERM

timeout 5 eips -i || :
timeout 10 eips -f -g "$PWD/$arte"
printf 'Quadro desenhado: %s\n' "$(date)"
sleep 8
