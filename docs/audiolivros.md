# Audiolivros locais e fones Bluetooth

A compatibilidade física do Oasis de 9ª geração ainda precisa de confirmação. A versão da pilha Bluetooth e a presença do servidor de áudio dependem do firmware. Esta implementação não instala serviços, não altera o rádio nem substitui a interface nativa.

1. Copie arquivos MP3 ou WAV PCM de 16 bits, mono ou estéreo, para `extensions/flipkin-reader/audiolivros/` na unidade USB. Cada livro pode ocupar uma subpasta. Numere as partes com zeros à esquerda para ordená-las. Cada faixa tem sua própria posição e a troca de faixa é manual. M4B e arquivos protegidos ficam de fora.
2. Ligue o Bluetooth nos ajustes do Kindle e desative o modo avião. Em **Configurações → Audiolivros → Fones Bluetooth**, escolha um fone salvo ou coloque um fone novo em modo de pareamento e toque em **Buscar fones**. A busca leva dez segundos. Toque no fone para parear ou reconectar.
3. Se a descoberta estiver indisponível, toque em **Ir ao Kindle** e confirme. Após salvar a posição da leitura, o Reader encerra a sessão e solicita a tela inicial. A entrada automática no próximo boot continua como está. Faça o pareamento nos ajustes Bluetooth do Kindle, abra o FlipKin Reader pelo KUAL e volte a **Fones Bluetooth**. Uma conexão Bluetooth por si só não habilita a reprodução. É preciso escolher uma saída A2DP, mesmo que haja apenas uma.
4. Toque na faixa para tocar, pausar ou retomar. Voltar, dormir, entrar em USB ou perder a saída interrompe o áudio. O Reader não retoma sozinho. A indicação de reprodução exige que o servidor esteja consumindo as amostras. A audição no fone precisa ser verificada pela pessoa.

## Dependências e privacidade

- A busca usa [BlueZ Adapter1](https://bluez.readthedocs.io/en/latest/adapter-api/) em uma conexão D-Bus privada. O Reader usa [Device1](https://bluez.readthedocs.io/en/latest/device-api/) e o agente padrão para parear, ou solicita apenas o perfil de áudio de um vínculo existente. Não apaga dispositivos, confirma PINs ou concede confiança permanente.
- A saída usa PulseAudio local pelo socket UNIX, protocolo 19 ou superior. O Reader reconhece saídas BlueZ com endereço e perfil A2DP explícitos. Não depende de paplay. Pode consultar pactl info para localizar o socket. Não tenta outros protocolos do firmware. Se faltar essa saída, o pareamento nativo sozinho não resolve a reprodução.
- O fluxo é preso à saída selecionada. A cada meio segundo o Reader confere a identidade, o índice do fluxo, o volume, o estado de reprodução e o avanço do índice de leitura menos a latência. A interface atualiza a posição em intervalos de dez segundos. Trechos finais muito curtos recebem silêncio para permitir a verificação do fluxo.
- A posição é gravada em milissegundos por arquivo, a cada dez segundos e na interrupção, em `/var/local/flipkin-wing/audiolivros/`. A chave depende do caminho relativo, tamanho e data de modificação. O fim natural volta ao início. A pasta é privada e independente da conta, das posições de EPUB e da sincronização. A seleção do fone fica na memória. O Reader abre o arquivo USB em blocos de 128 KiB e fecha antes de aguardar o próximo bloco.
- O decodificador MP3 cria um índice na abertura de cada faixa. Faixas muito longas exigem mais tempo e memória. As licenças de godbus, go-mp3 e pulse acompanham a extensão em `licencas/`.

## Verificação

Execute `go test ./...` em `leitor/`. O teste adicional `TestPulseAudiolivro` exige um contêiner descartável com PulseAudio local, uma gravação MP3 ou WAV de 32 segundos em `/fixtures` e duas saídas virtuais. Defina `FLIPKIN_PULSE_QA_SINK=bluez_output.00_11_22_33_44_55.a2dp_sink` e `FLIPKIN_PULSE_QA_OTHER_SINK=reader_qa_alternative` somente nesse ambiente. A prova silencia a primeira saída, verifica a pausa e volta a habilitá-la.

No aparelho, conferir descoberta, pareamento, reconexão, áudio audível no fone escolhido, pausa ao desligar o fone, retomada após descanso, entrada USB e custo de abrir MP3 longo. Não substituir a validação física por resultados do servidor virtual.

Para conferir a compatibilidade do aparelho, use **KUAL → Manutenção do FlipKin Reader → Diagnosticar áudio**. O resultado fica em `extensions/flipkin-reader/audio-oasis.log` e registra capacidades e contagens, sem nomes ou endereços de fones.
