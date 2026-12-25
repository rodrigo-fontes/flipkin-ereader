#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > arte-boot-reader.log 2>&1

acao=${1-}
arte=reader
estado_boot=$(/bin/sh ./estado-boot.sh)
raiz_boot=/app/EinkBootActions/res
raiz_blanket=/usr/share/blanket
compartilhado=$raiz_blanket/bg_default.png
persistente=/var/local/flipkin-boot
fundo=/mnt/wfm/images/splash.raw.gz
reinicio_wfm=/mnt/wfm/images/reboot.raw.gz
trava_wfm=/tmp/flipkin-splash-wfm.lock
trava_boot=/tmp/flipkin-bootactions.lock
# A versão anterior usa a mesma trava durante a atualização.
trava_blanket=/tmp/flipkin-blanket-wing.lock
lista='marca ave reinicio carregamento intermediaria'
lista_reserva='marca-reserva carregamento-reserva reinicio-reserva reinicio-local reinicio-wfm'

falhar() { printf '%s\n' "$*" >&2; exit 1; }

case "$acao" in
    instalar|restaurar) ;;
    atualizar-carregamento) lista='marca carregamento' ;;
    *) falhar 'Escolha instalar, atualizar-carregamento ou restaurar.' ;;
esac
grep -Eq '^Kindle 5\.16\.2\.1\.1([^0-9]|$)' /etc/prettyversion.txt ||
    falhar 'Firmware fora da versão verificada.'
[ -e /var/local/decanter/ENABLE_KPP_BOOT ] || falhar 'BootActions indisponível.'
[ "$(cksum < "$compartilhado")" = '3550773242 18645' ] || falhar 'Fundo comum do Blanket desconhecido.'

raiz_em_modo() {
    awk -v modo="$1" '$2 == "/" && $4 ~ ("(^|,)" modo "(,|$)") { ok = 1 } END { exit !ok }' /proc/mounts
}

alvo() {
    case "$1" in
        marca) printf '%s\n' "$raiz_boot/kindle_smile_logo.svg" ;;
        ave) printf '%s\n' "$raiz_boot/Kindle_TreeKid.svg" ;;
        reinicio) printf '%s\n' "$raiz_blanket/shutdown/bg_reboot.png" ;;
        carregamento) printf '%s\n' "$raiz_blanket/splash/bg_default.png" ;;
        intermediaria) printf '%s\n' "$fundo" ;;
        marca-reserva) printf '%s\n' "$raiz_blanket/splash/bg_logo.png" ;;
        carregamento-reserva) printf '%s\n' /opt/amazon/low_level_screens/splash.png ;;
        reinicio-reserva) printf '%s\n' /opt/amazon/low_level_screens/reboot.png ;;
        reinicio-local) printf '%s\n' /var/local/blanket/low_level_screens/images/reboot.raw.gz ;;
        reinicio-wfm) printf '%s\n' "$reinicio_wfm" ;;
        local-esquerda) printf '%s\n' "$persistente/intermediaria-pagina-em-voo.raw.gz" ;;
        local-direita) printf '%s\n' "$persistente/intermediaria-botoes-direita.raw.gz" ;;
        local-script) printf '%s\n' "$persistente/tela-intermediaria.sh" ;;
        *) return 1 ;;
    esac
}

# PT e ES compartilham a mesma arte. O idioma do Oasis é lido na instalação.
quadro_reinicio() {
    case "$1" in
        en|en[-_.]*|LANG=en|LANG=en[-_.]*) printf '%s\n' reinicio-en ;;
        *) printf '%s\n' reinicio ;;
    esac
}
reinicio=$(quadro_reinicio "$(sed -n '1p' /var/local/system/locale 2>/dev/null || :)")

fonte() {
    case "$1" in
        marca) printf '%s\n' "$arte/bootactions-marca.svg" ;;
        ave) printf '%s\n' "$arte/bootactions-ave.svg" ;;
        reinicio) printf '%s/%s.png\n' "$arte" "$reinicio" ;;
        carregamento) printf '%s/barra.png\n' "$arte" ;;
        intermediaria) printf '%s/intermediaria-%s.raw.gz\n' "$arte" "$lado" ;;
        marca-reserva|carregamento-reserva) printf '%s\n' marca-firmware.png ;;
        reinicio-reserva) printf '%s\n' "$arte/$reinicio-reserva.png" ;;
        reinicio-local|reinicio-wfm) printf '%s\n' "$arte/$reinicio.raw.gz" ;;
        local-esquerda) printf '%s\n' "$arte/intermediaria-esquerda.raw.gz" ;;
        local-direita) printf '%s\n' "$arte/intermediaria-direita.raw.gz" ;;
        local-script) printf '%s\n' "$arte/wfm.sh" ;;
        *) return 1 ;;
    esac
}

aceita_arquivo() {
    case "$1:$2" in
        'marca:3957993443 9607'|'marca:1872130295 3960'|'marca:3082091225 5721'|'marca:2036247427 3029'|'marca:3580151663 3960'|'marca:1013604764 3981'|'marca:3929909195 4309'|'marca:2815437473 4314'|'marca:621940594 4436'|'marca:2848908701 5737') ;;
        'ave:498085067 480668'|'ave:231532908 70226'|'ave:2581526643 136034') ;;
        'reinicio:1347861142 7507'|'reinicio:310848686 15398'|'reinicio:1221758359 8568'|'reinicio:4256019975 7184'|'reinicio:158339899 9575'|'reinicio:3200310260 9571'|'reinicio:1605093114 16441'|'reinicio:3199350647 15398'|'reinicio:3762045261 13456'|'reinicio:1077857041 12097'|'reinicio:2458329048 11964') ;;
        'carregamento:4114673346 19876'|'carregamento:2926097627 28738'|'carregamento:3347813843 27538'|'carregamento:2841658928 29908'|'carregamento:1527943574 25827'|'carregamento:341380921 34252'|'carregamento:2026949655 23288'|'carregamento:3034393578 10440') ;;
        'intermediaria:3126030626 32446'|'intermediaria:2280790960 24565'|'intermediaria:2524216984 24664'|'intermediaria:127774286 18362'|'intermediaria:2464867470 25914'|'intermediaria:52640958 18352'|'intermediaria:1988713613 25675'|'intermediaria:104861565 32300'|'intermediaria:1299772278 34247'|'intermediaria:4016339532 15595'|'intermediaria:765318347 32224'|'intermediaria:2145574981 33965'|'intermediaria:4080805226 13990'|'intermediaria:2303421520 30041'|'intermediaria:1011885648 29651') ;;
        'marca-reserva:3061495642 9643'|'marca-reserva:1628806932 16844'|'marca-reserva:2037529236 19354'|'marca-reserva:38218780 17081'|'marca-reserva:3021632209 30646') ;;
        'carregamento-reserva:528532315 31105'|'carregamento-reserva:1628806932 16844'|'carregamento-reserva:2037529236 19354'|'carregamento-reserva:38218780 17081'|'carregamento-reserva:3021632209 30646') ;;
        'reinicio-reserva:1050774084 45823'|'reinicio-reserva:4061581371 11405'|'reinicio-reserva:3387816083 18642'|'reinicio-reserva:2357738826 21438'|'reinicio-reserva:3168904861 19752'|'reinicio-reserva:2043286881 19709') ;;
        'reinicio-local:3038019679 27465'|'reinicio-local:432955602 18177'|'reinicio-local:728964045 20300'|'reinicio-local:2795728915 16003'|'reinicio-local:4228647279 19096'|'reinicio-local:4152594258 17755'|'reinicio-local:2964545468 17602') ;;
        'reinicio-wfm:3038019679 27465'|'reinicio-wfm:2795728915 16003'|'reinicio-wfm:4228647279 19096'|'reinicio-wfm:4152594258 17755'|'reinicio-wfm:2964545468 17602') ;;
        'local-esquerda:127774286 18362'|'local-esquerda:2464867470 25914'|'local-esquerda:104861565 32300'|'local-esquerda:1299772278 34247'|'local-esquerda:4016339532 15595'|'local-esquerda:2303421520 30041') ;;
        'local-direita:52640958 18352'|'local-direita:1988713613 25675'|'local-direita:765318347 32224'|'local-direita:2145574981 33965'|'local-direita:4080805226 13990'|'local-direita:1011885648 29651') ;;
        'local-script:786039924 2653'|'local-script:2364185376 2691'|'local-script:3824293741 2393'|'local-script:3737029007 2539'|'local-script:2449369883 2729'|'local-script:494604069 2767') ;;
        local-script:*) [ "$2" = "$(cksum < "$arte/wfm.sh")" ] || [ "$2" = "$(cksum < tela-intermediaria.sh)" ] ;;
        *) return 1 ;;
    esac
}

aceita_link() {
    case "$1" in
        reinicio|carregamento) [ "$2" = "$compartilhado" ] ;;
        *) return 1 ;;
    esac
}

guardar() {
    origem=$1
    copia=$2
    if [ -L "$origem" ]; then
        readlink "$origem" > "$copia.link"
    else
        cp -p "$origem" "$copia.file"
        cmp "$origem" "$copia.file"
        stat -c '%a' "$origem" > "$copia.mode"
    fi
}

validar() {
    id=$1
    pacote=$2
    if [ -f "$pacote.link" ]; then
        [ ! -e "$pacote.file" ] && aceita_link "$id" "$(cat "$pacote.link")"
    elif [ -f "$pacote.file" ] && [ ! -L "$pacote.file" ]; then
        soma=$(cksum < "$pacote.file") || return 1
        case "$id:$soma" in
            # Quadros com a marca anterior exportados do Oasis 5.16.2.1.1.
            'intermediaria:2463397122 17185') esperado=98a3b0affcea58740fcb78de414f47cc069221a7c02bab93276db92444090dad ;;
            'reinicio-local:320859583 18635'|'reinicio-wfm:320859583 18635') esperado=c7fcd38f73d4f18d120d967893929c870b499439ae828f084df77df61c423a8f ;;
            *) aceita_arquivo "$id" "$soma"; return $? ;;
        esac
        hash=$(sha256sum < "$pacote.file") || return 1
        [ "${hash%% *}" = "$esperado" ]
    else
        return 1
    fi
}

aplicar() {
    dest=$1
    pacote=$2
    tmp_alvo=$(mktemp -d "${dest%/*}/.reader.XXXXXX") || return 1
    if [ -f "$pacote.link" ]; then
        ln -s "$(cat "$pacote.link")" "$tmp_alvo/novo" || return 1
    elif [ "$dest" = "$fundo" ] || [ "$dest" = "$reinicio_wfm" ]; then
        # A partição VFAT aplica as permissões da montagem.
        cp "$pacote.file" "$tmp_alvo/novo" || return 1
        cmp -s "$pacote.file" "$tmp_alvo/novo" || return 1
    else
        cp -p "$pacote.file" "$tmp_alvo/novo" || return 1
        if [ -r "$pacote.mode" ]; then
            permissao=$(cat "$pacote.mode")
            case "$permissao" in
                [0-7][0-7][0-7]) chmod "$permissao" "$tmp_alvo/novo" || return 1 ;;
                *) return 1 ;;
            esac
        fi
        cmp -s "$pacote.file" "$tmp_alvo/novo" || return 1
    fi
    mv -f "$tmp_alvo/novo" "$dest" || return 1
    rmdir "$tmp_alvo" || return 1
    tmp_alvo=
    conferir_gravacao "$dest" "$pacote"
}

conferir_gravacao() {
    dest=$1
    pacote=$2
    if [ -f "$pacote.link" ]; then
        [ -L "$dest" ] && [ "$(readlink "$dest")" = "$(cat "$pacote.link")" ]
    else
        [ ! -L "$dest" ] && cmp -s "$pacote.file" "$dest"
    fi
}

copiar_backup() {
    for id_backup in $1; do
        for extensao in file link mode; do
            arquivo_backup=$trabalho/$id_backup.anterior.$extensao
            if [ -f "$arquivo_backup" ]; then
                cp "$arquivo_backup" "$2/$id_backup.$extensao" || return 1
                cmp "$arquivo_backup" "$2/$id_backup.$extensao" || return 1
            fi
        done
    done
}

pacote_da_operacao() {
    if [ "$acao" != restaurar ]; then
        printf '%s/%s.novo\n' "$trabalho" "$1"
    else
        case " $lista_reserva " in
            *" $1 "*) printf '%s/reserva/%s\n' "$backup" "$1" ;;
            *) printf '%s/%s\n' "$backup" "$1" ;;
        esac
    fi
}

trabalho=$(mktemp -d /tmp/flipkin-reader-arte.XXXXXX)
montou=0
raiz_rw=0
travas=
alterados=
tmp_alvo=
pendente_novo=0
backup_temporario=

limpar() {
    codigo=$?
    trap - EXIT HUP INT TERM
    if [ -n "$tmp_alvo" ]; then
        rm -f "$tmp_alvo/novo" || :
        rmdir "$tmp_alvo" || :
        tmp_alvo=
    fi
    if [ "$codigo" -ne 0 ]; then
        falha_restauracao=0
        if [ -n "$alterados" ]; then
            if ! raiz_em_modo rw; then
                raiz_rw=1
                mntroot rw || falha_restauracao=1
            fi
            if [ "$falha_restauracao" -eq 0 ]; then
                for item in $alterados; do
                    aplicar "$(alvo "$item")" "$trabalho/$item.anterior" || falha_restauracao=1
                done
            fi
        fi
        if [ "$falha_restauracao" -eq 0 ]; then
            if [ "$pendente_novo" -eq 1 ]; then rm -f "$estado_boot/pendente"; fi
            printf 'Operação interrompida. Estado anterior recuperado.\n' >&2
        else
            printf 'Recuperação incompleta. Backup disponível em %s.\n' "$backup" >&2
        fi
    fi
    sync
    if [ "$raiz_rw" -eq 1 ]; then
        mntroot ro || codigo=1
        raiz_em_modo ro || codigo=1
    fi
    if [ "$montou" -eq 1 ]; then
        umount /mnt/wfm || codigo=1
    fi
    for lock in $travas; do rmdir "$lock" || codigo=1; done
    if [ -n "$backup_temporario" ]; then rm -rf "$backup_temporario"; fi
    rm -rf "$trabalho"
    exit "$codigo"
}
trap limpar EXIT
trap 'exit 1' HUP INT TERM
for lock in "$trava_wfm" "$trava_boot" "$trava_blanket"; do
    mkdir "$lock" || falhar 'Outra operação de tela de inicialização está em andamento.'
    travas="$lock $travas"
done

# O quadro intermediário mostra o pássaro antes da barra do Blanket (#1940).
[ "$(cksum < "$arte/bootactions-marca.svg")" = '2848908701 5737' ] &&
    [ "$(cksum < "$arte/bootactions-ave.svg")" = '2581526643 136034' ] &&
    [ "$(cksum < "$arte/reinicio.png")" = '1077857041 12097' ] &&
    [ "$(cksum < "$arte/reinicio-en.png")" = '2458329048 11964' ] &&
    [ "$(cksum < "$arte/barra.png")" = '3034393578 10440' ] &&
    [ "$(cksum < "$arte/intermediaria-esquerda.raw.gz")" = '2303421520 30041' ] &&
    [ "$(cksum < "$arte/intermediaria-direita.raw.gz")" = '1011885648 29651' ] ||
    falhar 'Os arquivos FlipKin Reader divergem das versões verificadas.'
for nome in reinicio reinicio-en barra; do
    [ "$(od -An -tx1 -N29 "$arte/$nome.png")" = "$(od -An -tx1 -N29 "$compartilhado")" ] ||
        falhar "PNG incompatível: $nome."
done
for nome in esquerda direita; do
    gzip -t "$arte/intermediaria-$nome.raw.gz"
    [ "$(gzip -dc "$arte/intermediaria-$nome.raw.gz" | wc -c)" -eq 2150400 ] ||
        falhar "Quadro intermediário incompatível: $nome."
done

if [ "$acao" != atualizar-carregamento ]; then
    if ! awk '$2 == "/mnt/wfm" { ok = 1 } END { exit !ok }' /proc/mounts; then
        mount -t vfat -o rw /dev/mmcblk2p4 /mnt/wfm
        montou=1
    fi
    awk '$1 == "/dev/mmcblk2p4" && $2 == "/mnt/wfm" && $3 == "vfat" && $4 ~ /(^|,)rw(,|$)/ { ok = 1 } END { exit !ok }' /proc/mounts ||
        falhar 'Partição de quadros do aparelho desconhecida.'
fi
raiz_em_modo ro || falhar 'A raiz do firmware deve estar em somente leitura antes da operação.'

backup=
if [ -s "$estado_boot/ativo" ] || [ -s "$estado_boot/pendente" ]; then
    marca_estado=$estado_boot/ativo
    if [ -s "$estado_boot/pendente" ]; then
        [ "$acao" = restaurar ] || falhar 'Há instalação pendente. Recupere a arte anterior primeiro.'
        marca_estado=$estado_boot/pendente
    fi
    ref=$(cat "$marca_estado")
    case "$ref" in backup.*) ;; *) falhar 'Nome de backup inválido.' ;; esac
    case "$ref" in *[!a-zA-Z0-9.]*|*..*) falhar 'Nome de backup inválido.' ;; esac
    backup="$estado_boot/$ref"
    [ -d "$backup" ] || falhar 'Backup anterior ausente.'
fi

if [ "$acao" = atualizar-carregamento ]; then
    [ -n "$backup" ] || falhar 'Instale as artes FlipKin Reader antes de atualizar o carregamento.'
elif [ "$acao" = restaurar ]; then
    [ -n "$backup" ] || falhar 'Nenhuma instalação FlipKin Reader registrada para restaurar.'
    [ ! -f "$backup/persistente" ] || lista="$lista local-esquerda local-direita local-script"
else
    if [ -d "$persistente" ]; then
        lista="$lista local-esquerda local-direita local-script"
    fi
    orientacao=$(timeout 2 lipc-get-prop com.lab126.winmgr accelerometer 2>/dev/null) || orientacao=
    case "$orientacao" in
        U) lado=direita ;;
        D) lado=esquerda ;;
        *) falhar 'Coloque o Oasis em pé e repita a instalação.' ;;
    esac
    printf 'Orientação antes da atualização: %s (%s).\n' "$orientacao" "$lado"
fi

lista_base=$lista
if [ "$acao" = instalar ] || { [ "$acao" = restaurar ] && [ -d "$backup/reserva" ]; }; then
    lista="$lista $lista_reserva"
fi
if [ "$acao" = instalar ]; then
    [ "$(cksum < marca-firmware.png)" = '3021632209 30646' ] &&
        [ "$(cksum < "$arte/reinicio-reserva.png")" = '3168904861 19752' ] &&
        [ "$(cksum < "$arte/reinicio-en-reserva.png")" = '2043286881 19709' ] &&
        [ "$(cksum < "$arte/reinicio.raw.gz")" = '4152594258 17755' ] &&
        [ "$(cksum < "$arte/reinicio-en.raw.gz")" = '2964545468 17602' ] ||
        falhar 'Os arquivos de reserva divergem do pacote FlipKin Reader.'
    gzip -t "$arte/$reinicio.raw.gz"
    [ "$(gzip -dc "$arte/$reinicio.raw.gz" | wc -c)" -eq 2150400 ] ||
        falhar 'O quadro de reserva do reinício tem tamanho incompatível.'
fi

preparacao_falhou=0
for item in $lista; do
    destino=$(alvo "$item")
    if [ ! -f "$destino" ]; then
        printf 'Alvo de boot indisponível: %s.\n' "$destino" >&2
        preparacao_falhou=1
        continue
    fi
    guardar "$destino" "$trabalho/$item.anterior"
    if ! validar "$item" "$trabalho/$item.anterior"; then
        printf 'Conteúdo instalado desconhecido: %s (%s).\n' "$destino" "$(cksum < "$destino")" >&2
        preparacao_falhou=1
        continue
    fi
    if [ "$acao" = restaurar ]; then
        validar "$item" "$(pacote_da_operacao "$item")" || falhar "Backup inválido: $item."
    else
        cp "$(fonte "$item")" "$trabalho/$item.novo.file"
        if [ -f "$trabalho/$item.anterior.mode" ]; then
            cp "$trabalho/$item.anterior.mode" "$trabalho/$item.novo.mode"
        else
            chmod 644 "$trabalho/$item.novo.file"
        fi
    fi
done
[ "$preparacao_falhou" -eq 0 ] || falhar 'A verificação encontrou alvos incompatíveis. Nenhuma tela foi alterada.'

if [ "$acao" = instalar ] && [ -z "$backup" ]; then
    backup=$(mktemp -d "$estado_boot/backup.XXXXXX")
    copiar_backup "$lista_base" "$backup"
    case "$lista_base" in *local-script) touch "$backup/persistente" ;; esac
    printf '%s\n' "${backup##*/}" > "$estado_boot/pendente"
    pendente_novo=1
    sync
fi
if [ "$acao" = instalar ] && [ ! -d "$backup/reserva" ]; then
    backup_temporario=$(mktemp -d "$backup/.reserva.XXXXXX")
    copiar_backup "$lista_reserva" "$backup_temporario"
    mv "$backup_temporario" "$backup/reserva"
    backup_temporario=
    sync
fi

raiz_rw=1
mntroot rw
raiz_em_modo rw || falhar 'Raiz do firmware não abriu para gravação.'
for item in $lista; do
    destino=$(alvo "$item")
    pacote=$(pacote_da_operacao "$item")
    alterados="$item $alterados"
    aplicar "$destino" "$pacote" || falhar "A gravação falhou: $destino."
    printf '%s: ' "$item"
    cksum "$destino"
done

sync
mntroot ro
raiz_em_modo ro || falhar 'A raiz não voltou para somente leitura.'
raiz_rw=0
for item in $lista; do
    pacote=$(pacote_da_operacao "$item")
    destino=$(alvo "$item")
    conferir_gravacao "$destino" "$pacote" || falhar "O arquivo gravado diverge após sincronizar: $destino."
done
case "$acao" in
    restaurar)
        rm -f "$estado_boot/ativo" "$estado_boot/pendente" "$estado_boot/carregamento-pendente"
        printf 'As artes anteriores foram restauradas.\n'
        ;;
    instalar)
        if [ "$pendente_novo" -eq 1 ]; then mv -f "$estado_boot/pendente" "$estado_boot/ativo"; fi
        rm -f "$estado_boot/carregamento-pendente"
        printf 'Artes FlipKin Reader instaladas e verificadas.\n'
        ;;
    atualizar-carregamento)
        rm -f "$estado_boot/carregamento-pendente"
        printf 'Assinatura horizontal instalada nas telas de carregamento.\n'
        ;;
esac
