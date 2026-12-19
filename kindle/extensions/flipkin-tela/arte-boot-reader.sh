#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec > arte-boot-reader.log 2>&1

acao=${1-}
arte=wing
raiz_boot=/app/EinkBootActions/res
raiz_blanket=/usr/share/blanket
compartilhado=$raiz_blanket/bg_default.png
persistente=/var/local/flipkin-boot
fundo=/mnt/wfm/images/splash.raw.gz
trava_wfm=/tmp/flipkin-splash-wfm.lock
trava_boot=/tmp/flipkin-bootactions.lock
trava_blanket=/tmp/flipkin-blanket-wing.lock
lista='marca ave reinicio carregamento intermediaria'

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
        local-esquerda) printf '%s\n' "$persistente/intermediaria-pagina-em-voo.raw.gz" ;;
        local-direita) printf '%s\n' "$persistente/intermediaria-botoes-direita.raw.gz" ;;
        local-script) printf '%s\n' "$persistente/tela-intermediaria.sh" ;;
        *) return 1 ;;
    esac
}

fonte() {
    case "$1" in
        marca) printf '%s\n' "$arte/bootactions-marca.svg" ;;
        ave) printf '%s\n' "$arte/bootactions-ave.svg" ;;
        reinicio|carregamento) printf '%s/%s.png\n' "$arte" "$1" ;;
        intermediaria) printf '%s/intermediaria-%s.raw.gz\n' "$arte" "$lado" ;;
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
        'reinicio:1347861142 7507'|'reinicio:310848686 15398'|'reinicio:1221758359 8568'|'reinicio:4256019975 7184'|'reinicio:158339899 9575'|'reinicio:3200310260 9571'|'reinicio:1605093114 16441'|'reinicio:3199350647 15398') ;;
        'carregamento:4114673346 19876'|'carregamento:2926097627 28738'|'carregamento:3347813843 27538'|'carregamento:2841658928 29908'|'carregamento:1527943574 25827'|'carregamento:341380921 34252') ;;
        'intermediaria:3126030626 32446'|'intermediaria:2280790960 24565'|'intermediaria:2524216984 24664'|'intermediaria:127774286 18362'|'intermediaria:2464867470 25914'|'intermediaria:52640958 18352'|'intermediaria:1988713613 25675'|'intermediaria:104861565 32300'|'intermediaria:1299772278 34247'|'intermediaria:765318347 32224'|'intermediaria:2145574981 33965') ;;
        'local-esquerda:127774286 18362'|'local-esquerda:2464867470 25914'|'local-esquerda:104861565 32300'|'local-esquerda:1299772278 34247') ;;
        'local-direita:52640958 18352'|'local-direita:1988713613 25675'|'local-direita:765318347 32224'|'local-direita:2145574981 33965') ;;
        'local-script:3824293741 2393'|'local-script:3737029007 2539') ;;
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
        aceita_arquivo "$id" "$(cksum < "$pacote.file")"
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
    elif [ "$dest" = "$fundo" ]; then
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
    if [ -f "$pacote.link" ]; then
        [ -L "$dest" ] && [ "$(readlink "$dest")" = "$(cat "$pacote.link")" ]
    else
        [ ! -L "$dest" ] && cmp -s "$pacote.file" "$dest"
    fi
}

trabalho=$(mktemp -d /tmp/flipkin-reader-arte.XXXXXX)
montou=0
raiz_rw=0
travas=
alterados=
tmp_alvo=
pendente_novo=0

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
            if [ "$pendente_novo" -eq 1 ]; then rm -f "$arte/pendente"; fi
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
    rm -rf "$trabalho"
    exit "$codigo"
}
trap limpar EXIT
trap 'exit 1' HUP INT TERM
for lock in "$trava_wfm" "$trava_boot" "$trava_blanket"; do
    mkdir "$lock" || falhar 'Outra operação de tela de inicialização está em andamento.'
    travas="$lock $travas"
done

[ "$(cksum < "$arte/bootactions-marca.svg")" = '2848908701 5737' ] &&
    [ "$(cksum < "$arte/bootactions-ave.svg")" = '2581526643 136034' ] &&
    [ "$(cksum < "$arte/reinicio.png")" = '3199350647 15398' ] &&
    [ "$(cksum < "$arte/carregamento.png")" = '341380921 34252' ] &&
    [ "$(cksum < "$arte/intermediaria-esquerda.raw.gz")" = '1299772278 34247' ] &&
    [ "$(cksum < "$arte/intermediaria-direita.raw.gz")" = '2145574981 33965' ] ||
    falhar 'Os arquivos FlipKin Reader divergem das versões verificadas.'
for nome in reinicio carregamento; do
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
if [ -s "$arte/ativo" ] || [ -s "$arte/pendente" ]; then
    marca_estado=$arte/ativo
    if [ -s "$arte/pendente" ]; then
        [ "$acao" = restaurar ] || falhar 'Há instalação pendente. Recupere a arte anterior primeiro.'
        marca_estado=$arte/pendente
    fi
    ref=$(cat "$marca_estado")
    case "$ref" in backup.*) ;; *) falhar 'Nome de backup inválido.' ;; esac
    case "$ref" in *[!a-zA-Z0-9.]*|*..*) falhar 'Nome de backup inválido.' ;; esac
    backup="$arte/$ref"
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

for item in $lista; do
    destino=$(alvo "$item")
    [ -f "$destino" ] || falhar "Alvo de boot indisponível: $destino."
    guardar "$destino" "$trabalho/$item.anterior"
    validar "$item" "$trabalho/$item.anterior" || falhar "Conteúdo instalado desconhecido: $destino."
    if [ "$acao" = restaurar ]; then
        validar "$item" "$backup/$item" || falhar "Backup inválido: $item."
    else
        cp "$(fonte "$item")" "$trabalho/$item.novo.file"
        chmod 644 "$trabalho/$item.novo.file"
    fi
done

if [ "$acao" = instalar ] && [ -z "$backup" ]; then
    backup=$(mktemp -d "$arte/backup.XXXXXX")
    for item in $lista; do
        for extensao in file link mode; do
            if [ -f "$trabalho/$item.anterior.$extensao" ]; then
                cp "$trabalho/$item.anterior.$extensao" "$backup/$item.$extensao"
                cmp "$trabalho/$item.anterior.$extensao" "$backup/$item.$extensao"
            fi
        done
    done
    case "$lista" in *local-script) touch "$backup/persistente" ;; esac
    printf '%s\n' "${backup##*/}" > "$arte/pendente"
    pendente_novo=1
    sync
fi

raiz_rw=1
mntroot rw
raiz_em_modo rw || falhar 'Raiz do firmware não abriu para gravação.'
for item in $lista; do
    destino=$(alvo "$item")
    if [ "$acao" = restaurar ]; then
        pacote="$backup/$item"
    else
        pacote="$trabalho/$item.novo"
    fi
    alterados="$item $alterados"
    aplicar "$destino" "$pacote" || falhar "A gravação falhou: $destino."
    printf '%s: ' "$item"
    cksum "$destino"
done

sync
mntroot ro
raiz_em_modo ro || falhar 'A raiz não voltou para somente leitura.'
raiz_rw=0
case "$acao" in
    restaurar)
        rm -f "$arte/ativo" "$arte/pendente" "$arte/carregamento-pendente"
        printf 'As artes anteriores foram restauradas.\n'
        ;;
    instalar)
        if [ "$pendente_novo" -eq 1 ]; then mv -f "$arte/pendente" "$arte/ativo"; fi
        rm -f "$arte/carregamento-pendente"
        printf 'Artes FlipKin Reader instaladas e verificadas.\n'
        ;;
    atualizar-carregamento)
        rm -f "$arte/carregamento-pendente"
        printf 'Assinatura horizontal instalada nas telas de carregamento.\n'
        ;;
esac
