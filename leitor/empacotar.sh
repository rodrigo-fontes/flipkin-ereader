#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
    printf 'Uso: %s DIRETORIO_DE_SAIDA\n' "$0" >&2
    exit 2
fi
case "$1" in /*) destino=$1 ;; *) destino=$PWD/$1 ;; esac

cd "$(dirname "$0")"
extensao=../kindle/extensions/flipkin-reader
mkdir -p "$destino"

GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$destino/leitor" .
python3 teste/gerar_epub.py "$destino/o-mapa-das-mares.epub"
go run . -epub "$destino/o-mapa-das-mares.epub" -data "$destino/posicoes" -preview "$destino/abertura-teste.png" </dev/null
for arquivo in config.xml menu.json testar-abertura.sh iniciar.sh configurar-entrada.sh diagnosticar-entrada.sh diagnosticar-audio.sh voltar-ao-kindle.sh flipkin-reader.conf pagina-em-voo-v2.png; do
    cp "$extensao/$arquivo" "$destino/$arquivo"
done
# O instalador de boot continua separado do menu do leitor, mas viaja
# no mesmo pacote. Cópias de segurança e marcadores do aparelho ficam fora.
telas=../kindle/extensions/flipkin-tela
mkdir -p "$destino/flipkin-tela/wing"
cp "$telas"/*.sh "$telas"/*.conf "$telas"/*.png "$telas"/*.svg "$telas"/*.raw.gz "$destino/flipkin-tela/"
cp "$telas"/wing/*.sh "$telas"/wing/*.png "$telas"/wing/*.svg "$telas"/wing/*.raw.gz "$destino/flipkin-tela/wing/"
mkdir -p "$destino/licencas-fontes"
cp recursos/fontes/*.txt "$destino/licencas-fontes/"
chmod 755 "$destino/leitor"
