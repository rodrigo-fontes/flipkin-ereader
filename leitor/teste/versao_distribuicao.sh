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

# Valida os arquivos distribuídos sem executar a instalação no firmware.
tela=$pacote/flipkin-tela
[ -f "$tela/arte-boot-reader.sh" ]
[ ! -e "$tela/arte-boot-wing.sh" ]
[ ! -e "$tela/wing" ]
for script in "$pacote/iniciar.sh" "$tela"/*.sh "$tela"/reader/*.sh; do
    sh -n "$script"
done
for arte in ../kindle/extensions/flipkin-tela/reader/*; do
    [ -f "$arte" ] || continue
    cmp "$arte" "$tela/reader/${arte##*/}"
done
estado() {
    sh "$tela/estado-boot.sh"
}
[ "$(estado)" = reader ]
mkdir -p "$tela/wing/backup.anterior"
printf 'original\n' > "$tela/wing/backup.anterior/prova"
[ "$(estado)" = reader ]
printf 'backup.anterior\n' > "$tela/wing/ativo"
[ "$(estado)" = wing ]
[ "$(cat "$tela/$(estado)/$(cat "$tela/wing/ativo")/prova")" = original ]
mv "$tela/wing/ativo" "$tela/wing/pendente"
[ "$(estado)" = wing ]
mv "$tela/wing/pendente" "$tela/wing/carregamento-pendente"
[ "$(estado)" = wing ]
printf 'backup.novo\n' > "$tela/reader/ativo"
if estado 2>/dev/null; then
    printf '%s\n' 'O instalador aceitou marcadores conflitantes.' >&2
    exit 1
fi
[ "$(cat "$tela/wing/backup.anterior/prova")" = original ]

# Exercita só o envio da pendência ao instalador, com substituto local.
mkdir "$pacote/flipkin-reader"
pasta=$pacote/flipkin-reader
destino_log=$pacote/prova.log
sed -n '/^atualizar_carregamento() {$/,/^}$/p' "$pacote/iniciar.sh" > "$pacote/prova.sh"
. "$pacote/prova.sh"
printf 'horizontal-v1\n' > "$tela/wing/carregamento-pendente"
printf '%s\n' 'exit 1' > "$tela/arte-boot-reader.sh"
atualizar_carregamento 2>/dev/null
[ -f "$tela/wing/carregamento-pendente" ]
mv "$tela/reader/ativo" "$pacote/marcador"
atualizar_carregamento
[ -f "$tela/wing/carregamento-falhou" ]
[ ! -e "$tela/reader/carregamento-falhou" ]
