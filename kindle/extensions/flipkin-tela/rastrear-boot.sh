#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > rastreio-boot.txt 2>&1

printf '%s\n' '=== Firmware e montagens ==='
uname -r
if [ -r /etc/prettyversion.txt ]; then cat /etc/prettyversion.txt; fi
awk '$2 == "/" || $2 == "/var/local" {print $1, $2, $3, $4}' /proc/mounts

printf '\n%s\n' '=== Recursos e hashes no firmware ==='
for pasta in /var/local/blanket /usr/share/blanket/shutdown \
             /usr/share/blanket/splash /opt/amazon/low_level_screens; do
    if [ -d "$pasta" ]; then
        ls -ld "$pasta"
        find -L "$pasta" -type f \( -iname '*splash*' -o -iname '*reboot*' \
            -o -iname '*restart*' -o -iname 'bg*.png' -o -iname '*.conf' \) \
            -exec cksum '{}' \;
    fi
done

printf '\n%s\n' '=== Recursos do Blanket para comparar com as fotos ==='
mkdir -p rastreio-boot-atual
for arquivo in /usr/share/blanket/shutdown/bg_reboot.png \
    /usr/share/blanket/splash/bg_default.png /usr/share/blanket/splash/bg_logo.png \
    /opt/amazon/low_level_screens/reboot.png /opt/amazon/low_level_screens/splash.png \
    /opt/amazon/low_level_screens/splash_bar.png; do
    [ -f "$arquivo" ] || continue
    cksum "$arquivo"
    rel=${arquivo#/}
    mkdir -p "rastreio-boot-atual/${rel%/*}"
    cp "$arquivo" "rastreio-boot-atual/$rel"
done

printf '\n%s\n' '=== Referências ao fundo, à barra e à mensagem ==='
find /usr/share/blanket -maxdepth 3 -type f -print
for pasta in /usr/share/blanket /opt/amazon/ebook/config /etc/upstart /etc/init.d; do
    [ -d "$pasta" ] || continue
    grep -r -I -n -E 'bg_default\.png|bg_reboot\.png|bg_logo\.png|splash_bar\.png|O seu Kindle está sendo reiniciado|Your Kindle is restarting' "$pasta" || :
done
cksum abertura.png marca-firmware.png

printf '\n%s\n' '=== Chamadas nos serviços de boot e desligamento ==='
for pasta in /etc/upstart /etc/init.d; do
    [ -d "$pasta" ] || continue
    grep -r -n -E 'low_level_screens|splash_bar|bg_reboot|bg_default|shutdown_showimage|/var/local/blanket|boot_splash|show_splash' "$pasta" || :
done

printf '\n%s\n' '=== Eventos de vídeo disponíveis no log ==='
for registro in /var/log/messages /var/log/messages.0; do
    [ -r "$registro" ] || continue
    grep -Ei 'shutdown_showimage|low_level_screens|splash_bar|blanket.*(shutdown|splash)|boot_splash' "$registro" | tail -n 35 || :
done

printf '\n%s\n' '=== Arquivos reais e vínculos ==='
for arquivo in /var/local/blanket/low_level_screens \
    /var/local/blanket/low_level_screens/images \
    /var/local/blanket/low_level_screens/images/* \
    /usr/share/blanket/shutdown/bg_reboot.png \
    /usr/share/blanket/splash/bg_default.png; do
    ls -lid "$arquivo" 2>/dev/null || :
    [ ! -L "$arquivo" ] || readlink -f "$arquivo"
done

printf '\n%s\n' '=== Implementação da renderização ==='
sed -n '160,245p' /etc/upstart/functions
sed -n '1,180p' /etc/upstart/shutdown_showimage
for pasta in /etc/upstart /etc/init /etc/init.d /opt/amazon/bin; do
    [ -d "$pasta" ] || continue
    grep -r -I -n -E 'f_display_splash|reboot\.raw|bootlogo|boot_logo|splash\.raw|splash_image' "$pasta" || :
done

printf '\n%s\n' '=== Partições e eventos iniciais de vídeo ==='
cat /proc/partitions
for pasta in /dev/disk/by-name /dev/block/by-name; do
    [ ! -d "$pasta" ] || ls -l "$pasta"
done
dmesg | grep -Ei 'u-boot|bootloader|splash|bootlogo|epdc|framebuffer|mmcblk2:' | sed "/Kernel command line:/d" | head -n 45 || :

printf '\n%s\n' '=== Exportação do fundo de reinício ==='
mkdir -p rastreio-boot-assets
for arquivo in /usr/share/blanket/shutdown/bg_reboot.png \
    /var/local/blanket/low_level_screens/images/reboot.raw.gz; do
    [ -f "$arquivo" ] || continue
    original="rastreio-boot-assets/${arquivo##*/}"
    [ -e "$original" ] || cp "$arquivo" "$original"
done

printf '\n%s\n' '=== Serviço de splash e etapa inicial de vídeo ==='
for pasta in /etc/upstart /etc/init /etc/init.d; do
    [ -d "$pasta" ] || continue
    for nome in splash splash.conf display.conf bootactions.conf; do
        arquivo=$pasta/$nome
        [ -r "$arquivo" ] || continue
        printf '\n--- %s ---\n' "$arquivo"
        sed -n '1,140p' "$arquivo"
    done
    grep -r -I -n -E 'blanket.*splash|splash.*blanket|f_display_image|f_display_splash_bar|splash-progress|boot.?progress|boot.?logo' "$pasta" || :
done

printf '\n%s\n' '=== Recursos que podem ser usados antes da interface ==='
for pasta in /boot /etc /opt/amazon /usr/share/blanket /usr/bin /usr/sbin /mnt/wfm; do
    [ -d "$pasta" ] || continue
    find "$pasta" \( -iname '*splash*' -o -iname '*bootlogo*' -o -iname '*boot_logo*' -o -iname '*initramfs*' \) -print
done
if command -v strings >/dev/null 2>&1; then
    for arquivo in /usr/bin/blanket /usr/sbin/blanket /opt/amazon/bin/blanket /usr/bin/splash /opt/amazon/bin/splash; do
        [ -f "$arquivo" ] || continue
        printf '\n--- %s ---\n' "$arquivo"
        strings "$arquivo" | grep -Ei 'bg_default|bg_logo|splash[_/]|reboot\.png|reboot\.raw|Your Kindle is restarting' | head -n 40 || :
    done
fi

printf '\n%s\n' '=== Módulos e catálogos de tradução do Blanket ==='
exportado=rastreio-boot-atual
for arquivo in /usr/lib/blanket/splash.so /usr/lib/blanket/shutdown.so \
    /etc/upstart/display /etc/upstart/x.conf; do
    [ -f "$arquivo" ] || continue
    cksum "$arquivo"
    rel=${arquivo#/}
    mkdir -p "$exportado/${rel%/*}"
    cp "$arquivo" "$exportado/$rel"
done
for arquivo in /usr/share/locale/pt*/LC_MESSAGES/blanket.mo \
    /usr/share/locale/en*/LC_MESSAGES/blanket.mo; do
    [ -f "$arquivo" ] || continue
    cksum "$arquivo"
    rel=${arquivo#/}
    mkdir -p "$exportado/${rel%/*}"
    cp "$arquivo" "$exportado/$rel"
done
for arquivo in /var/log/messages /var/log/messages.0; do
    [ -r "$arquivo" ] || continue
    grep -Ei 'bootSplashInit|bootSplashProgress|bootSplashCleanup|blanket.*module.*splash|start_splash' "$arquivo" | tail -n 35 || :
done

printf '\n%s\n' '=== Localização dos recursos e traduções ==='
awk '$2 == "/" || $2 ~ /^\/usr\/(share|lib)(\/|$)/ {print $1, $2, $3, $4}' /proc/mounts
ls -ld /usr/share/locale /usr/share/locale/pt /usr/share/locale/pt/LC_MESSAGES/blanket.mo
if [ -r /var/local/system/locale ]; then
    printf 'Locale ativo: '
    sed -n '1p' /var/local/system/locale
fi
for pasta in /usr/share/blanket /opt/amazon/low_level_screens /var/local/blanket /app; do
    [ -d "$pasta" ] || continue
    find -L "$pasta" -type f \( -iname '*.bpg' -o -iname 'bg_*default*' -o -iname 'bg_*logo*' \) -exec cksum '{}' \;
done
for arquivo in /usr/sbin/blanket /usr/lib/libblanket*.so* /usr/lib/blanket/lib*.so*; do
    [ -f "$arquivo" ] || continue
    rel=${arquivo#/}
    mkdir -p "$exportado/${rel%/*}"
    cp "$arquivo" "$exportado/$rel"
done

printf '\n%s\n' '=== Seleção do serviço de boot e recursos do BootActions ==='
if [ -e /var/local/decanter/ENABLE_KPP_BOOT ]; then
    printf '%s\n' 'ENABLE_KPP_BOOT presente: a configuração de X omite o módulo splash do Blanket.'
else
    printf '%s\n' 'ENABLE_KPP_BOOT ausente: a configuração de X carrega o módulo splash do Blanket.'
fi
awk '$2 ~ /^\/app(\/|$)/ {print $1, $2, $3, $4}' /proc/mounts
for caminho in /app /app/bin/BootActionsApplication /app/EinkBootActions/config; do
    ls -ld "$caminho" 2>/dev/null || :
done
if [ -d /app/EinkBootActions ]; then
    find /app/EinkBootActions -type f -print
    for arquivo in /app/EinkBootActions/config \
        /app/EinkBootActions/res/kindle_smile_logo.svg \
        /app/EinkBootActions/res/Kindle_TreeKid.svg \
        /app/EinkBootActions/js/BootActionsFrontEnd.js.hbc; do
        [ -f "$arquivo" ] || continue
        cksum "$arquivo"
        rel=${arquivo#/}
        mkdir -p "$exportado/${rel%/*}"
        cp "$arquivo" "$exportado/$rel"
    done
fi
for arquivo in /tmp/kppbootapp.err /var/log/messages /var/log/messages.0; do
    [ -r "$arquivo" ] || continue
    grep -Ei 'BootActionsApplication|BootActions|ENABLE_KPP_BOOT|blanket.*(Splash|Image)|bootSplash' "$arquivo" | tail -n 35 || :
done

printf '\n%s\n' '=== Dimensões usadas para renderizar os SVGs ==='
for arquivo in /tmp/kppbootapp.err /var/log/messages /var/log/messages.0; do
    [ -r "$arquivo" ] || continue
    grep -Ei 'Image Cache Hash:.*(kindle_smile_logo|Kindle_TreeKid)\.svg' "$arquivo" | tail -n 12 || :
done

printf '\n%s\n' '=== Orientação da tela e eventos de rotação ==='
for arquivo in /sys/class/graphics/fb0/rotate /sys/class/graphics/fb0/virtual_size; do
    [ -r "$arquivo" ] || continue
    printf '%s = ' "$arquivo"
    cat "$arquivo"
done
if command -v lipc-probe >/dev/null 2>&1; then
    for servico in com.lab126.winmgr com.lab126.deviced; do
        printf '\n--- %s ---\n' "$servico"
        lipc-probe "$servico" 2>/dev/null | grep -Ei 'orient|rotat|accel' || :
    done
fi
if command -v lipc-get-prop >/dev/null 2>&1; then
    for propriedade in orientation orientationLock setAccOrientation accelerometer; do
        valor=$(lipc-get-prop com.lab126.winmgr "$propriedade" 2>/dev/null) || continue
        printf '%s = %s\n' "$propriedade" "$valor"
    done
fi
for arquivo in /tmp/kppbootapp.err /var/log/messages /var/log/messages.0; do
    [ -r "$arquivo" ] || continue
    grep -Ei 'orientation|rotation|rotate|accelerometer|setAccOrientation' "$arquivo" | cut -c1-420 | tail -n 45 || :
done

for arquivo in /var/local/flipkin-boot/orientacao-desligamento.txt \
    /var/local/flipkin-boot/orientacao-carregamento.txt /var/local/flipkin-boot/tela-intermediaria-aplicacao.txt; do
    [ -r "$arquivo" ] || continue
    printf '\n--- %s ---\n' "$arquivo"
    tail -n 18 "$arquivo"
done
