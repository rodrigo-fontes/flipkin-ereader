#!/bin/sh
set -eu

if [ "$#" -lt 1 ] || [ "$#" -gt 3 ]; then
    printf 'Uso: %s DIRETORIO_DE_SAIDA [--modo local|integrado]\n' "$0" >&2
    exit 2
fi
case "$1" in /*) destino=$1 ;; *) destino=$PWD/$1 ;; esac
api=${FLIPKIN_DEVICE_API:-}
modo=${FLIPKIN_PACKAGE_MODE:-}
if [ "$#" -ge 2 ]; then
    [ "$2" = "--modo" ] && [ "$#" -eq 3 ] || { printf 'Modo inválido.\n' >&2; exit 2; }
    modo=$3
fi
if [ -z "$modo" ]; then
    if [ -n "$api" ]; then
        modo=integrado
    else
        modo=local
    fi
fi
case "$modo" in local|integrado) ;; *) printf 'Modo inválido.\n' >&2; exit 2 ;; esac

cd "$(dirname "$0")"
extensao=../kindle/extensions/flipkin-reader
rm -f "$destino/leitor.modo" "$destino/leitor.sha256"

# Builds distribuídos devem informar a versão numérica e a API do ambiente.
versao=${FLIPKIN_READER_VERSION:-}
if [ -z "$versao" ]; then
    versao=$(git describe --tags --match 'v[0-9]*' --abbrev=0 2>/dev/null || :)
    versao=${versao#v}
fi
python3 - "$versao" "$api" "$modo" <<'PYBUILD'
import re
import sys
version, api, mode = sys.argv[1:]
if mode == "integrado" and not api:
    sys.exit("Pacote integrado exige FLIPKIN_DEVICE_API.")
if mode == "local" and api:
    sys.exit("Pacote local exige FLIPKIN_DEVICE_API vazio.")
if api and not version:
    sys.exit("Configure FLIPKIN_READER_VERSION para distribuir com API.")
if version and not re.fullmatch(r"[0-9]+(?:\.[0-9]+){0,3}", version):
    sys.exit("Versão do Reader inválida.")
if api and not re.fullmatch(r"https://[A-Za-z0-9.-]+(?::[0-9]+)?(?:/[A-Za-z0-9._/-]*)?", api):
    sys.exit("Endereço da API inválido.")
PYBUILD
mkdir -p "$destino"
flags="-s -w -X main.readerVersion=${versao:-0.0.0} -X main.oasisDeviceAPI=$api"
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -trimpath -ldflags="$flags" -o "$destino/leitor" .
python3 teste/gerar_epub.py "$destino/o-mapa-das-mares.epub"
go run . -epub "$destino/o-mapa-das-mares.epub" -data "$destino/posicoes" -preview "$destino/abertura-teste.png" </dev/null
for arquivo in config.xml menu.json testar-abertura.sh iniciar.sh configurar-entrada.sh diagnosticar-entrada.sh diagnosticar-audio.sh voltar-ao-kindle.sh flipkin-reader.conf pagina-em-voo-v2.png; do
    cp "$extensao/$arquivo" "$destino/$arquivo"
done
# O instalador de boot continua separado do menu do leitor, mas viaja
# no mesmo pacote. Cópias de segurança e marcadores do aparelho ficam fora.
telas=../kindle/extensions/flipkin-tela
mkdir -p "$destino/flipkin-tela/reader"
cp "$telas"/*.sh "$telas"/*.conf "$telas"/*.png "$telas"/*.svg "$telas"/*.raw.gz "$destino/flipkin-tela/"
cp "$telas"/reader/*.sh "$telas"/reader/*.png "$telas"/reader/*.svg "$telas"/reader/*.raw.gz "$destino/flipkin-tela/reader/"
mkdir -p "$destino/licencas-fontes"
cp recursos/fontes/*.txt recursos/OFL-inter.txt recursos/OFL-silkscreen.txt "$destino/licencas-fontes/"
mkdir -p "$destino/licencas-hifenizacao"
cp recursos/hyph-*.tex "$destino/licencas-hifenizacao/"
mkdir -p "$destino/licencas"
cp licencas/*.txt "$destino/licencas/"
chmod 755 "$destino/leitor"
python3 - "$destino/leitor" "$modo" <<'HASH'
import hashlib
from pathlib import Path
import sys

binary = Path(sys.argv[1])
digest = hashlib.sha256(binary.read_bytes()).hexdigest()
binary.with_name("leitor.modo").write_text(sys.argv[2] + "\n", encoding="ascii")
binary.with_name("leitor.sha256").write_text(digest + "\n", encoding="ascii")
HASH
