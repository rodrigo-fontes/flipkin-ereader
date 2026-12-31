# Matriz de controles do Oasis por geração

Levantamento da Issue flipkin#1933, fatia 1 da Decisão do CTO de 30/12/2026. **Capacidade desconhecida não libera controle extra.**

## Geração e evidência

O único aparelho observado é o **Kindle Oasis 9 com jailbreak, firmware 5.16.2.1.1**, o protótipo registrado em `docs/arquitetura.md`. Nenhuma outra geração foi observada. O código não detecta modelo nem geração: não lê `hwconfig`, `/proc/cpuinfo` nem tabela por dispositivo. Ele confirma capacidade em execução por dois caminhos:

1. **evdev** — `leitor/entrada_linux.go` classifica `/dev/input/event*` pelos bits de toque, teclas de página, power e acelerômetro.
2. **lipc** — `leitor/ajustes_linux.go` lê propriedades com limite de 1 s. Erro, ausência ou valor fora da faixa vira `-1`, e `-1` significa indisponível.

Neste documento, **observado** foi visto no protótipo; **simulado** foi provado em teste Go com respostas fingidas; **sem evidência** não libera o controle.

## Matriz

| Controle | Geração com evidência | Como o suporte é confirmado | Condição de exibição | Comportamento sem suporte | Evidência |
|---|---|---|---|---|---|
| Intensidade da luz | Oasis 9; demais sem evidência | lipc `com.lab126.powerd` `flIntensity`, inteiro 0–24; erro ou fora da faixa vira `-1` | Cartão de luz nos controles rápidos e em Ajustes → Iluminação | Valor “indisponível”; toques no nível são ignorados e botões/trilho não são pintados; a chave automática é avaliada separadamente | Observado no protótipo; bordas simuladas em `leitor/luz_test.go` |
| Luz automática | Oasis 9; demais sem evidência | lipc `com.lab126.powerd` `flAuto`, valor 0 ou 1 | Chave nos controles rápidos e em Ajustes → Iluminação | Chave desabilitada e toque ignorado; o nível manual segue disponível se `flIntensity` for válido | Observado no protótipo em modo automático; independência das falhas simulada em `leitor/luz_test.go` |
| Modo avião e Wi-Fi | Oasis 9; demais sem evidência | lipc `com.lab126.cmd` `wirelessEnable` e `com.lab126.wifid` `enable`, valores 0 ou 1 | Controles rápidos e tela de rede | Estado `-1` aparece como indisponível e `changeRadio` não escreve; ações de Wi-Fi ficam bloqueadas até leitura válida | Observado no protótipo nas provas de rede |
| Bluetooth | Nenhum suporte liberado; Oasis 9 observado com controle oculto | `oasisBluetooth` sabe tentar `btEnabled`/`BTstate`, mas `runOasis` fixa `discoverBluetooth = nil` | Nunca aparece no caminho atual do Oasis (`bluetooth == nil`) | Se uma descoberta futura falhar, o controle continua oculto; se existir e ler `-1`, a chave fica desabilitada e o toque é ignorado | Ocultamento registrado em `docs/telas-e-features.md` e `docs/ux-revisao-reader.md`; validação física pendente |
| Volume de áudio | Nenhum suporte liberado; Oasis 9 observado com controle oculto | `runOasis` fixa `volume = nil`; se injetado, `deviceVolume` só aceita 0–100 e suspende a leitura em modo avião | Faixa nos controles rápidos só com `volume != nil`, nível válido e fora do modo avião | Faixa oculta e toque ignorado | Ocultamento registrado em `docs/telas-e-features.md` e `docs/ux-revisao-reader.md`; validação física pendente |
| Orientação física e rotação automática | Oasis 9; demais sem evidência | Bit de acelerômetro no evdev e valores de `absPressure`; fallbacks: última orientação física salva e lipc `com.lab126.winmgr` `accelerometer`/`orientation` | Não há chave de hardware separada; a interface gira e a trava de rotação usa a orientação já obtida | Sem nenhuma fonte de orientação na abertura, o Reader falha fechado antes da interface; sem eventos de acelerômetro em execução, não há giro automático | Observado no protótipo, inclusive orientação `D`; demais gerações sem evidência |
| Toque | Oasis 9; demais sem evidência | evdev com eixos de toque simples ou multitoque | Toda a interface | `inputDevices` exige toque; sem ele o Reader sai antes da interface, sem fallback só por botões | Observado no protótipo |
| Botões físicos de página | Oasis 9; demais sem evidência | evdev com `keyForward` e `keyBack` | Virar página na leitura e seleção na Biblioteca | `inputDevices` exige as teclas; sem elas o Reader sai antes da interface, sem fallback só por toque | Observado no protótipo |
| Descanso e retomada | Oasis 9; demais sem evidência | Eventos `com.lab126.powerd` por `lipc-wait-event`; o bit evdev de power é classificado, mas não é exigido | Tela de descanso, suspensão e retomada | Se o monitor não iniciar, o Reader não abre; se ele encerrar em execução, o Reader sai com erro explícito | Observado no protótipo |
| Nível de bateria | Oasis 9; demais sem evidência | lipc `com.lab126.powerd` `battLevel`, inteiro 0–100 | Indicador na leitura e em Sobre o aparelho | Erro ou valor fora da faixa vira `-1` e o indicador deixa de ser pintado; não há ação de escrita | Observado no protótipo |

Modelo desconhecido não tem ramo especial: cada capacidade precisa responder em execução. Entradas essenciais ausentes abortam a abertura; propriedades lipc ausentes ficam indisponíveis, desabilitadas ou ocultas conforme a linha acima.

## O que a matriz mostra

- Luz e rádios já exigem leitura válida antes de escrever. Valor inválido não derruba o outro controle do mesmo serviço: `flIntensity` e `flAuto` são independentes nos testes.
- Bluetooth e volume não estão expostos no Oasis atual. A decisão de ocultar é mais forte que a inferência por lipc e só deve mudar depois de validação física.
- Toque, botões de página, orientação e monitor de energia falham fechado. O Reader não improvisa fallback que possa perder o controle do aparelho.
- Não há tabela por geração. Hoje só o Oasis 9 tem evidência; ampliar a matriz exige observação física de outras gerações.

## Prova física ainda pendente

1. Luz automática em outras gerações: existência de `flAuto`, resposta do sensor e efeito da escrita.
2. Iluminação na retomada de descanso profundo: `usbFrontlightState` só registra `/sys/class/backlight`; não prova o comportamento do `powerd`.
3. Bluetooth e volume: pareamento, saída de áudio e escrita de volume antes de reexibir os controles.
4. Acelerômetro em outras gerações: nome do dispositivo evdev, valores de `absPressure` e orientação inicial.
5. Toque, botões e eventos de energia em outras gerações: os bits evdev e os eventos lipc observados no Oasis 9 não foram confirmados fora dele.

*Documento da fatia 1: evidência e testes, sem mudar a configuração segura atual nem a saída de leitura por toque ou botões.*
