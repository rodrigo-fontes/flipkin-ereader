#!/bin/sh
# Confere o pacote real gerado para distribuição, sem acessar a API.
set -eu
cd "$(dirname "$0")/.."
pacote=$(mktemp -d)
trap 'rm -rf "$pacote"' EXIT

export FLIPKIN_DEVICE_API=https://example.invalid
: "${FLIPKIN_READER_VERSION:?Informe a versão a testar}"
sh empacotar.sh "$pacote" --modo integrado
[ "$(cat "$pacote/leitor.modo")" = integrado ]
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

# Testa só as funções de escolha e validação, sem ler nem escrever no Oasis.
(
    cd "$tela"
    sed -n -e '/^quadro_reinicio() {$/,/^}$/p' -e '/^fonte() {$/,/^}$/p' \
        -e '/^aceita_arquivo() {$/,/^}$/p' arte-boot-reader.sh > ./prova-arte.sh
    . ./prova-arte.sh
    arte=reader
    [ "$(quadro_reinicio pt_BR)" = reinicio ]
    [ "$(quadro_reinicio es-ES)" = reinicio ]
    [ "$(quadro_reinicio en_US)" = reinicio-en ]
    [ "$(quadro_reinicio LANG=en_GB.UTF-8)" = reinicio-en ]
    [ "$(fonte carregamento)" = reader/barra.png ]
    for lado in esquerda direita; do
        [ "$(fonte intermediaria)" = "reader/intermediaria-$lado.raw.gz" ]
        for reinicio in reinicio reinicio-en; do
            [ "$(fonte reinicio)" = "reader/$reinicio.png" ]
            [ "$(fonte reinicio-reserva)" = "reader/$reinicio-reserva.png" ]
            [ "$(fonte reinicio-wfm)" = "reader/$reinicio.raw.gz" ]
            for item in marca ave carregamento intermediaria local-esquerda local-direita local-script \
                marca-reserva carregamento-reserva reinicio reinicio-reserva reinicio-local reinicio-wfm; do
                arquivo=$(fonte "$item")
                aceita_arquivo "$item" "$(cksum < "$arquivo")"
                if aceita_arquivo "$item" '0 1'; then exit 1; fi
            done
        done
    done
    aceita_arquivo local-script '2449369883 2729'
    aceita_arquivo local-script '494604069 2767'
    aceita_arquivo carregamento '2026949655 23288'
    aceita_arquivo reinicio '3762045261 13456'
)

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
