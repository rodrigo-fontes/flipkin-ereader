#!/bin/sh
set -eu

pasta=${2-}
if [ -z "$pasta" ]; then
    pasta=$(CDPATH='' cd -- "$(dirname "$0")" && pwd)
fi
modo=${1:-manual}
case "$modo" in
    manual|automatico) ;;
    *) exit 2 ;;
esac

trava=/tmp/flipkin-reader-em-execucao
log=$trava/leitor.log
marcos=$trava/marcos-manual.log
destino_log=$pasta/leitor-$modo.log
if ! mkdir "$trava" 2>> "$destino_log"; then
    printf 'Outra execução está ativa ou deixou uma trava temporária.\n' >> "$destino_log"
    exit 1
fi
if ! printf 'FlipKin Reader (%s): %s\n' "$modo" "$(date)" > "$destino_log"; then
    rmdir "$trava"
    exit 1
fi
exec > "$log" 2>&1

pid=
vigia=
voltar_interface=0
gravar_orientacao() {
    temporario=$(mktemp "$orientacao_local/.reader-orientacao.XXXXXX") || return 1
    if ! cp "$1" "$temporario" || ! cmp -s "$1" "$temporario" || ! mv -f "$temporario" "$2"; then
        rm -f "$temporario"
        return 1
    fi
}

atualizar_orientacao() {
    arte_boot=$pasta/../flipkin-tela
    confirmado=$arte_boot/orientacao-confirmada
    [ -r "$confirmado" ] || return 0
    orientacao_local=/var/local/flipkin-boot
    nova_rotina=$arte_boot/wing/ori.sh
    rotina=$orientacao_local/orientacao-boot.sh

    # Jobs do FlipKin Reader copiados de flipkin-tela e validados no Oasis 5.16.2.1.1.
    [ "$(cksum < /etc/upstart/flipkin-orientacao-guardar.conf)" = '2263462141 316' ] || return 1
    [ "$(cksum < /etc/upstart/flipkin-orientacao-aplicar.conf)" = '3763137926 402' ] || return 1
    # wing/ori.sh no pacote; o outro checksum aceita a revisão instalada anterior.
    [ "$(cksum < "$nova_rotina")" = '2869798751 3092' ] || return 1
    case "$(cat "$confirmado")" in U|D) ;; *) return 1 ;; esac
    case "$(cksum < "$rotina")" in
        '1605365743 2713'|'2869798751 3092') ;;
        *) return 1 ;;
    esac
    gravar_orientacao "$confirmado" "$orientacao_local/orientacao-leitor" || return 1
    gravar_orientacao "$nova_rotina" "$rotina" || return 1
    cmp -s "$confirmado" "$orientacao_local/orientacao-leitor" || return 1
    cmp -s "$nova_rotina" "$rotina" || return 1
    touch "$orientacao_local/orientacao-ativa" || return 1
    printf '%s · orientação de partida atualizada: %s\n' "$(date)" "$(cat "$confirmado")" >> "$destino_log" || return 1
    rm -f "$confirmado" || return 1
    sync
}

preparar_imagem_inicial() {
    local_boot=$1
    [ -f "$local_boot/orientacao-ativa" ] || return 0
    [ -r "$local_boot/orientacao-leitor" ] || return 0
    # O quadro local pode ser de uma instalação anterior ou do pacote Editorial.
    case "$(cat "$local_boot/orientacao-leitor")" in
        U) arte_local=$local_boot/intermediaria-botoes-direita.raw.gz ;;
        D) arte_local=$local_boot/intermediaria-pagina-em-voo.raw.gz ;;
        *) return 0 ;;
    esac
    [ -r "$arte_local" ] || return 1
    soma_quadro=$(cksum < "$arte_local") || return 1
    case "$soma_quadro" in
        '765318347 32224'|'104861565 32300'|'2145574981 33965'|'1299772278 34247') ;;
        *) return 1 ;;
    esac
    quadro="$soma_quadro /mnt/wfm/images/splash.raw.gz"
    aplicacao=$local_boot/tela-intermediaria-aplicacao.txt
    if [ -r "$aplicacao" ] && grep -Fxq "$quadro" "$aplicacao"; then
        return 0
    fi

    rotina_boot=$local_boot/orientacao-boot.sh
    [ -r "$rotina_boot" ] && [ -r "$local_boot/tela-intermediaria.sh" ] || return 1
    # Cópias locais de wing/ori.sh e wing/wfm.sh para o Oasis 5.16.2.1.1.
    [ "$(cksum < "$rotina_boot")" = '2869798751 3092' ] || return 1
    case "$(cksum < "$local_boot/tela-intermediaria.sh")" in
        '3737029007 2539'|'786039924 2653'|'2364185376 2691') ;;
        *) return 1 ;;
    esac
    # Reinícios que pulam o job de desligamento deixam o quadro anterior no firmware.
    timeout 10 /bin/sh "$rotina_boot" guardar > "$local_boot/orientacao-desligamento.txt" 2>&1 || return 1
    grep -Fxq "$quadro" "$aplicacao" || return 1
    printf '%s · imagem inicial preparada para o próximo boot.\n' "$(date)" >> "$destino_log"
    cat "$aplicacao" >> "$destino_log"
}

atualizar_carregamento() {
    pasta_boot=$pasta/../flipkin-tela
    pendente=$pasta_boot/wing/carregamento-pendente
    [ -f "$pendente" ] || return 0
    rotina_arte=$pasta_boot/arte-boot-reader.sh
    if [ ! -r "$rotina_arte" ]; then
        rotina_arte=$pasta_boot/arte-boot-wing.sh
    fi
    if [ "$(cat "$pendente")" = horizontal-v1 ] &&
       /bin/sh "$rotina_arte" atualizar-carregamento; then
        printf '%s · assinatura horizontal do carregamento instalada.\n' "$(date)" >> "$destino_log" || :
    else
        mv "$pendente" "$pasta_boot/wing/carregamento-falhou" || :
        printf '%s · atualização do carregamento falhou.\n' "$(date)" >> "$destino_log" || :
    fi
}

restaurar_interface() {
    if [ -r "$trava/awesome-pid" ]; then
        read -r wm_pid < "$trava/awesome-pid" || wm_pid=
        case "$wm_pid" in
            ''|*[!0-9]*) ;;
            *)
                if [ "$(cat "/proc/$wm_pid/comm" 2>/dev/null)" = awesome ]; then
                    kill -CONT "$wm_pid" 2>/dev/null || :
                fi
                ;;
        esac
    fi
    if [ -f "$trava/pillow-oculto" ]; then
        timeout 5 lipc-set-prop com.lab126.pillow disableEnablePillow enable || :
    fi
}
parar_leitor() {
    alvo=$1
    [ "$(readlink "/proc/$alvo/exe" 2>/dev/null)" = "$trava/leitor" ] || return 0
    kill -TERM "$alvo" 2>/dev/null || return 0
    for tentativa in 1 2 3 4 5; do
        [ "$(readlink "/proc/$alvo/exe" 2>/dev/null)" = "$trava/leitor" ] || return 0
        sleep 1
    done
    if [ "$(readlink "/proc/$alvo/exe" 2>/dev/null)" = "$trava/leitor" ]; then
        kill -KILL "$alvo" 2>/dev/null || :
    fi
}

vigiar_leitor() {
    trap - EXIT HUP INT TERM
    alvo=$1
    ultimo=
    inalterado=0
    # Conta amostras sem avanço, em vez de impor uma duração à sessão.
    # Durante a suspensão, o vigia também para de amostrar.
    while kill -0 "$alvo" 2>/dev/null; do
        sleep 30
        [ "$(readlink "/proc/$alvo/exe" 2>/dev/null)" = "$trava/leitor" ] || return 0
        pulso=$(stat -c '%Y' "$trava/pulso-leitor" 2>/dev/null) || pulso=
        if [ "$pulso" != "$ultimo" ]; then
            ultimo=$pulso
            inalterado=0
        else
            inalterado=$((inalterado + 1))
        fi
        if [ "$inalterado" -ge 20 ]; then
            printf '%s\n' 'O leitor parou de responder. Restaurando a interface.' >> "$log"
            parar_leitor "$alvo"
            return 0
        fi
    done
}

parar_vigia() {
    if [ -n "$vigia" ]; then
        kill -TERM "$vigia" 2>/dev/null || :
        wait "$vigia" || :
        vigia=
    fi
}

limpar() {
    parar_vigia
    if [ -n "$pid" ]; then
        parar_leitor "$pid"
        wait "$pid" || :
    fi
    restaurar_interface
    if [ "$modo" = manual ] || [ "$voltar_interface" -eq 1 ]; then
        if timeout 5 lipc-set-prop com.lab126.appmgrd start app://com.lab126.booklet.home; then
            printf 'Retorno à interface solicitado.\n'
        fi
    fi
    if [ -s "$marcos" ]; then
        cat "$marcos" >> "$destino_log" || :
    fi
    cat "$log" >> "$destino_log" || :
    rm -f "$trava/leitor" "$trava/awesome-pid" "$trava/pillow-oculto" "$trava/pulso-leitor" "$log" "$marcos"
    rmdir "$trava"
}
trap limpar EXIT
trap 'exit 1' HUP INT TERM

# Executa em RAM para que o binário e o diretório de trabalho não retenham
# a partição de livros quando o firmware a exportar por USB.
cd /tmp
cp "$pasta/leitor" "$trava/leitor"
chmod 700 "$trava/leitor"
set -- -epub "$pasta/o-mapa-das-mares.epub" -library "$pasta/livros" -data "$pasta/posicoes" -display-lease "$trava" -integracao-oasis
for registro in orientacao-desligamento.txt tela-intermediaria-aplicacao.txt orientacao-carregamento.txt; do
    arquivo=/var/local/flipkin-boot/$registro
    if [ -s "$arquivo" ]; then
        printf '\n%s (época de gravação %s)\n' "$registro" "$(stat -c '%Y' "$arquivo" || printf 'indisponível')" >> "$destino_log" || :
        cat "$arquivo" >> "$destino_log" || :
    fi
done
if [ "$modo" = automatico ]; then
    set -- "$@" -automatic -launch-log "$destino_log" -boot-marker "$pasta/automatico" \
        -orientation-state /var/local/flipkin-boot/orientacao-leitor
    if [ -s /tmp/flipkin-reader-boot.log ]; then
        printf '\nGatilho da entrada automática\n' >> "$destino_log" || :
        tail -n 12 /tmp/flipkin-reader-boot.log >> "$destino_log" || :
    fi
    if ! atualizar_orientacao; then
        printf '%s · não foi possível atualizar a orientação de partida.\n' "$(date)" >> "$destino_log" || :
    fi
else
    : > "$marcos"
    set -- "$@" -volume-marker "$pasta/iniciar.sh" -launch-log "$marcos"
    if [ -f /var/local/flipkin-boot/orientacao-ativa ]; then
        set -- "$@" -orientation-state /var/local/flipkin-boot/orientacao-leitor
    fi
    sleep 1
fi

# Os testes pelo KUAL também deixam pronto o quadro que o firmware desenha
# antes do carregamento, usando a última orientação de retrato registrada.
if ! preparar_imagem_inicial /var/local/flipkin-boot; then
    printf '%s · não foi possível preparar a imagem inicial para o próximo boot.\n' "$(date)" >> "$destino_log" || :
fi
if [ "$modo" = automatico ]; then
    atualizar_carregamento
fi

printf 'FlipKin Reader (%s): %s\n' "$modo" "$(date)"
uname -smr
if command -v lipc-get-prop >/dev/null 2>&1; then
    wifi=$(timeout 2 lipc-get-prop com.lab126.wifid enable) || wifi=indisponivel
    if [ "$modo" = automatico ]; then
        printf 'Wi-Fi: %s\n' "$wifi" >> "$destino_log" || :
    else
        printf 'Wi-Fi: %s\n' "$wifi"
    fi
fi
"$trava/leitor" "$@" &
pid=$!
if [ "$modo" = manual ]; then
    vigiar_leitor "$pid" &
    vigia=$!
fi
status=0
wait "$pid" || status=$?
pid=
parar_vigia
if [ "$modo" = automatico ] && [ "$status" -eq 0 ] &&
   [ -f "$pasta/iniciar.sh" ] && [ ! -f "$pasta/automatico" ]; then
    # Ao desativar pelo USB, restaura também o quadro visível do Kindle.
    voltar_interface=1
fi
if [ "$modo" = manual ] && [ "$status" -eq 0 ] && [ -r "$pasta/iniciar.sh" ]; then
    # A leitura pode ter mudado de lado desde a abertura do KUAL.
    if ! preparar_imagem_inicial /var/local/flipkin-boot; then
        printf '%s · não foi possível preparar a imagem inicial ao sair.\n' "$(date)" >> "$destino_log" || :
    fi
fi
printf 'Processo do leitor encerrado com status %s.\n' "$status"
exit "$status"
