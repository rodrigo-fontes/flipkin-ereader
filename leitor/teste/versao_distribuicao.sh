#!/bin/sh
# Confere o pacote real gerado para distribuição, sem acessar a API.
set -eu
cd "$(dirname "$0")/.."
pacote=$(mktemp -d)
trap 'rm -rf "$pacote"' EXIT

export FLIPKIN_DEVICE_API=https://example.invalid
: "${FLIPKIN_READER_VERSION:?Informe a versão a testar}"
sh empacotar.sh "$pacote"
python3 - "$pacote/leitor" "$FLIPKIN_READER_VERSION" <<'PY'
from pathlib import Path
import re
import sys

binary, version = sys.argv[1:]
if not re.fullmatch(r"[0-9]+(?:\.[0-9]+){0,3}", version) or not version.strip("0."):
    sys.exit("Pacote de distribuição sem versão válida do Reader.")
# O linker Go grava o valor de -X como string terminada em zero.
data = Path(binary).read_bytes()
if version.encode("ascii") + b"\0" not in data:
    sys.exit("Versão esperada ausente do binário ARMv7.")
PY
