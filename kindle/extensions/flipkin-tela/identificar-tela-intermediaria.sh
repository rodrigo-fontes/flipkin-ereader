#!/bin/sh
set -eu

cd "$(dirname "$0")"
saida=tela-intermediaria
mkdir -p "$saida"
exec > "$saida/relatorio.txt" 2>&1

disco=/dev/mmcblk2
compatible=/proc/device-tree/compatible
if [ ! -r "$compatible" ]; then
    compatible=/sys/firmware/devicetree/base/compatible
fi
[ -r "$compatible" ] && [ -b "$disco" ] || exit 1
tr '\000' '\n' < "$compatible" | tee "$saida/placa.txt"
grep -Fxq 'fsl,imx7d-zelda' "$saida/placa.txt" || {
    printf '%s\n' 'A placa não corresponde à configuração Zelda da Amazon.'
    exit 1
}

grep -n -E 'prepare_hibernate_splash|hibernate.*splash' /etc/upstart/* /etc/init.d/* 2>/dev/null || :
if [ -f /usr/sbin/prepare_hibernate_splash ]; then
    cp /usr/sbin/prepare_hibernate_splash "$saida/prepare_hibernate_splash"
fi

printf '\n%s\n' '=== Fundo localizado do initramfs (/mnt/wfm/images) ==='
montou_wfm=0
desmontar_wfm() {
    if [ "$montou_wfm" = 1 ]; then umount /mnt/wfm; fi
}
if ! awk '$2 == "/mnt/wfm" { ok = 1 } END { exit !ok }' /proc/mounts; then
    if mount -t vfat -o ro /dev/mmcblk2p4 /mnt/wfm; then
        montou_wfm=1
        trap desmontar_wfm EXIT
    fi
fi
awk '$2 == "/mnt/wfm" {print $1, $2, $3, $4}' /proc/mounts
if [ -d /mnt/wfm/images ]; then
    ls -l /mnt/wfm/images
    for imagem in splash.raw.gz reboot.raw.gz; do
        arquivo=/mnt/wfm/images/$imagem
        [ -f "$arquivo" ] || continue
        cksum "$arquivo"
        cp "$arquivo" "$saida/wfm-$imagem"
    done
fi
desmontar_wfm
trap - EXIT

# Fonte oficial: include/configs/mx7d_zelda.h, configuração CONFIG_FALCON.
# Lê o cabeçalho em 0x10100000 e o BMP compactado em 0x10b00000.
# Só as propriedades da imagem são exportadas do cabeçalho.
cabecalho=$(dd if="$disco" bs=4096 skip=65792 count=1 2>/dev/null |
    tr '\000\015' '\n\n' | grep -aE '^img_(len|x|y|w|h)=[0-9]+$' || :)
printf '%s\n' "$cabecalho" | tee "$saida/propriedades.txt"
assinatura=$(dd if="$disco" bs=512 skip=546816 count=1 2>/dev/null | od -An -tx1 -N3 | tr -d ' \n')
printf 'Assinatura na posição da imagem: %s\n' "$assinatura"
[ "$assinatura" = 1f8b08 ] || exit 0

capturar_regiao() {
    # Termina antes do primeiro bloco reservado à imagem de bateria crítica.
    dd if="$disco" bs=4096 skip=68352 count=512 2>/dev/null > "$saida/regiao-imagem.bin"
    cksum "$saida/regiao-imagem.bin"
}

bytes=$(printf '%s\n' "$cabecalho" | sed -n 's/^img_len=\([0-9][0-9]*\)$/\1/p')
case "$bytes" in
    ''|*[!0-9]*|0*) printf '%s\n' 'Tamanho da imagem ausente ou inválido.'; capturar_regiao; exit 0 ;;
esac
if [ "${#bytes}" -gt 7 ] || [ "$bytes" -gt 2097152 ]; then
    printf '%s\n' 'O tamanho ultrapassa a área reservada antes da imagem de bateria crítica.'
    capturar_regiao
    exit 0
fi

temporario=$saida/imagem.bmp.gz.tmp
trap 'rm -f "$temporario"' EXIT
blocos=$(((bytes + 511) / 512))
dd if="$disco" bs=512 skip=546816 count="$blocos" 2>/dev/null | head -c "$bytes" > "$temporario"
if [ "$(wc -c < "$temporario")" -ne "$bytes" ] || ! gzip -t "$temporario"; then
    capturar_regiao
    exit 0
fi
mv -f "$temporario" "$saida/imagem.bmp.gz"
cksum "$saida/imagem.bmp.gz"
