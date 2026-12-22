#!/bin/sh
set -eu

if [ "$#" -ne 1 ]; then
    printf 'Uso: %s DIRETORIO_DE_SAIDA\n' "$0" >&2
    exit 2
fi
case "$1" in /*) destino=$1 ;; *) destino=$PWD/$1 ;; esac

cd "$(dirname "$0")"
extensao=../kindle/extensions/flipkin-reader

# O modo local precisa ser explícito, para não distribuir um Reader sem integração por engano.
modo=${FLIPKIN_READER_PACKAGE_MODE:-integrado}
versao=${FLIPKIN_READER_VERSION:-}
api=${FLIPKIN_DEVICE_API:-}
if [ -z "$versao" ]; then
    versao=$(git describe --tags --match 'v[0-9]*' --abbrev=0 2>/dev/null || :)
    versao=${versao#v}
fi
python3 - "$modo" "$versao" "$api" <<'PYBUILD'
import re
import sys
mode, version, api = sys.argv[1:]
if mode not in ("integrado", "local"):
    sys.exit("FLIPKIN_READER_PACKAGE_MODE deve ser integrado ou local.")
if mode == "integrado" and not api:
    sys.exit("Configure FLIPKIN_DEVICE_API ou solicite explicitamente FLIPKIN_READER_PACKAGE_MODE=local.")
if mode == "local" and api:
    sys.exit("Um pacote local não aceita FLIPKIN_DEVICE_API.")
if mode == "integrado" and not version:
    sys.exit("Configure FLIPKIN_READER_VERSION para distribuir com API.")
if version and not re.fullmatch(r"[0-9]+(?:\.[0-9]+){0,3}", version):
    sys.exit("Versão do Reader inválida.")
if api and not re.fullmatch(r"https://[A-Za-z0-9.-]+(?::[0-9]+)?(?:/[A-Za-z0-9._/-]*)?", api):
    sys.exit("Endereço da API inválido.")
PYBUILD
mkdir -p "$destino"
# Remova o estado pronto antes de reconstruir no mesmo diretório.
rm -f "$destino/leitor.modo" "$destino/leitor.sha256"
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
mkdir -p "$destino/flipkin-tela/wing"
cp "$telas"/*.sh "$telas"/*.conf "$telas"/*.png "$telas"/*.svg "$telas"/*.raw.gz "$destino/flipkin-tela/"
cp "$telas"/wing/*.sh "$telas"/wing/*.png "$telas"/wing/*.svg "$telas"/wing/*.raw.gz "$destino/flipkin-tela/wing/"
mkdir -p "$destino/licencas"
cp "$extensao"/licencas/*.txt "$destino/licencas/"
mkdir -p "$destino/licencas-fontes"
cp recursos/fontes/*.txt "$destino/licencas-fontes/"
mkdir -p "$destino/licencas-hifenizacao"
cp recursos/hyph-*.tex "$destino/licencas-hifenizacao/"
cp licencas/pdf-viewer.txt licencas/go-mono.txt "$destino/licencas/"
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
