# Arquitetura do FlipKin Reader

O FlipKin Reader é um aplicativo independente em Go para o Kindle Oasis 9 com jailbreak. Ele tem entrada, interface e armazenamento próprios. O plugin KOReader existente serve como referência de comportamento e continua executável pelo seu ponto de entrada atual. O núcleo Lua contém os serviços do plugin de referência. O Reader implementa a leitura em Go e sincroniza com o app quando há pareamento e Wi-Fi.

## Experiência FlipKin

- **Ao ligar.** A partir do aparelho desligado, pressionar Power inicia o FlipKin automaticamente. O boot mostra a abertura com a marca FlipKin Reader. O leitor abre diretamente na página salva ou na Biblioteca se ainda não houver posição. Ao acordar do descanso, o aparelho volta à página em leitura. A interface normal do Reader não oferece uma ação de saída para o Kindle. A entrada manual e a recuperação pelo KUAL ficam disponíveis para desenvolvimento.

- **Biblioteca.** O livro selecionado aparece no painel superior com capa, título, autor, páginas no Reader e ação de leitura. A prateleira inferior mostra até três outros livros. Tocar numa capa ou usar os botões físicos muda a seleção. Com um único EPUB, a Biblioteca mostra apenas o painel e os comandos disponíveis. O [Bookshelf do KOReader](https://andyhazz.github.io/bookshelf-docs/customise/top-panel/) serviu de referência para o painel acima da prateleira.
- **Retomada.** O Reader guarda a posição por EPUB e abre o último livro ao ligar. Se o arquivo mudou de nome ou de caminho, o Reader procura pela chave do conteúdo entre os EPUBs da Biblioteca. Ao ejetar o USB durante a leitura, o Reader mantém a página aberta se encontrar o mesmo EPUB. Com a Biblioteca aberta, mantém selecionado o mesmo livro se o reencontrar. Se o livro foi removido, volta à Biblioteca com um aviso e guarda a posição para quando o arquivo voltar. Na Biblioteca, **Continuar leitura** abre o trecho salvo do livro selecionado, inclusive offline.
- **Roteiros.** Na tela Início, o Reader procura a chave do livro no arquivo local `posicoes/livros.json`. A indicação **No roteiro** mostra os nomes de `roteiros` separados por vírgulas. Se a lista não tiver nomes, o Reader usa o campo antigo `roteiro_nome`. Sem nome local, a indicação fica oculta mesmo que o livro esteja vinculado. A sincronização de progresso não traz os nomes dos roteiros do app.
- **Leitura.** A página prioriza o texto do EPUB. Um rodapé discreto mostra a posição e os botões físicos avançam e voltam. A interface usa ícones em pixel art, contraste em escala de cinza e a tipografia já definida para a marca. O protótipo usa a tela em pé de 1264 × 1680 px.
- **Retorno dos comandos.** Os botões do Reader têm contorno em repouso e ficam preenchidos ao receber o comando. O preenchimento usa a cor do texto do tema, com o rótulo em contraste. Assim, o botão pressionado fica preto no tema claro e branco quando houver tema escuro. Ao trocar de tela, o Reader exibe primeiro o botão pressionado.
- **Configurações.** Na Biblioteca, **Configurações** abre o painel com **Reiniciar aparelho**. Após a confirmação, o Reader grava qualquer posição pendente antes de solicitar o reinício normal do sistema. Se a gravação falhar, continua no painel e informa o problema.
- **Descanso.** O protótipo exibe a marca FlipKin Reader e, durante a leitura, o título, o autor quando disponível, a página e o progresso do EPUB aberto. A tela usa os dados em memória e preserva a suspensão do firmware. O descanso nativo fica disponível quando o aparelho usa senha, a tela de ofertas está ativa ou o Reader não consegue exibir o quadro. A cena do pet em pixel art, com o nome e a data da última sincronização, entra em uma etapa posterior com o último PNG disponível e a arte “Mistério” como fallback.

## Camadas e reaproveitamento

| Camada | Responsabilidade |
| --- | --- |
| Leitor em Go | Biblioteca e busca, composição do texto, navegação e retomada da posição local. |
| Adaptador de EPUB | Processa ZIP, XML e a ordem do `spine`. Renderiza e pagina o texto conforme as preferências do Reader. |
| Adaptador do Oasis | Apresentação e atualização e-ink, botões físicos, orientação, Wi-Fi, USB e ciclo de energia. A entrada automática usa Upstart e a manutenção manual usa KUAL. |
| Integração | Pareamento, inventário, vínculo de edições, progresso, sessões, envio opcional de notas e citações e consulta do pet pela API do FlipKin. |

## Posição e paginação

A posição local é uma âncora de texto com capítulo, parágrafo e deslocamento em bytes. O leitor grava por arquivo temporário e promoção atômica. Se a âncora continuar válida, mudanças de tipografia e paginação preservam o trecho em leitura.

O leitor grava o caminho do capítulo, o índice do parágrafo e o deslocamento em bytes sob uma chave local derivada do conteúdo do EPUB. Grava após renderizar a página com sucesso, por arquivo temporário e promoção atômica. Se a gravação falhar, o Reader mantém a posição em memória e tenta de novo ao abrir a Biblioteca ou entrar em descanso com o armazenamento disponível. Ao reabrir, exibe a página correspondente e preserva a âncora existente até a próxima mudança de página. Se a âncora não puder ser aplicada, abre no início e informa a falha de retomada.

O contrato de sincronização continua usando porcentagem do texto e segue as [regras de sincronização](regras-de-sincronizacao.md). O Reader calcula a porcentagem em centésimos com base no texto do EPUB. Na tela de leitura, a porcentagem inteira corresponde ao início da página. No diagnóstico `-epub-info`, o progresso corresponde à âncora salva, mesmo que o ponto fique no meio da página atual. A precisão do diagnóstico corresponde à unidade proposta no [protocolo](protocolo-comunicacao.md) para `pos_bp`. A âncora local fica no aparelho. As chaves provisórias `md5p:` e os IDs já gravados na fila são preservados. Qualquer importação de dados do plugin exige uma regra explícita de compatibilidade antes de habilitar envio pelo leitor independente.
A sincronização usa a porcentagem do texto em centésimos de ponto percentual. A página exibida no Reader depende dos ajustes do texto. O total editorial serve às estatísticas da edição e é tratado separadamente no FlipKin.

O Reader importa livros exclusivamente por USB. O vínculo associa o arquivo que já está no aparelho à edição da Biblioteca do app. O rótulo de roteiro usa os metadados locais descritos em [Telas do FlipKin Reader](telas-e-features.md).

As provas abaixo são o histórico de versões testadas, com os nomes e comandos daquela época. Elas não substituem a validação das telas ou do pacote atual.

## Primeira prova no Oasis 9

A prova usa o firmware 5.16.2.1.1 e o EPUB sem DRM **O mapa das marés**, gerado por `leitor/teste/gerar_epub.py`. O leitor usa as bibliotecas declaradas em `leitor/go.mod` e o utilitário `eips` do próprio firmware.

| Critério | Resultado no Oasis 9 |
| --- | --- |
| Entrada manual pelo KUAL e retorno ao Kindle | Exercitados no modo de desenvolvimento. |
| Entrada automática offline | Abriu diretamente no trecho salvo após reiniciar, com o Wi‑Fi desligado. |
| Navegação pelos botões físicos | Os logs confirmam a mudança de capítulo nos dois sentidos, entre 2/4 e 3/4, com os botões à esquerda e à direita. |
| Retomada local | A âncora foi preservada após voltar à estante, acordar do descanso e reiniciar. |
| Rotação | A página respondeu à rotação. O livro já abriu na posição física medida após girar durante a inicialização. |
| Telas de boot | A logo horizontal foi aprovada com os botões à esquerda. No novo teste com os botões à direita, as telas de boot apareceram na orientação correta. |
| Ejeção do USB | O Reader voltou sozinho à página salva, sem mostrar a interface do Kindle nem deixar resíduo da barra de busca. O log registrou a retomada e o segundo refresco de tela. O arquivo de posição ficou idêntico ao anterior ao teste. |

Na prova da Biblioteca revisada, o log mostrou que o quadro inicial ainda usava a arte para botões à direita, enquanto o carregamento e a leitura já usavam a orientação para botões à esquerda. Quando os registros divergem, a entrada automática pede à rotina instalada que prepare o quadro para o próximo boot. Rodrigo confirmou na tela do Oasis que a imagem inicial voltou à orientação correta.

## Prova da Biblioteca offline

A prova usou as edições em português de [Dom Casmurro](https://www.gutenberg.org/ebooks/55752) e [Memórias Póstumas de Brás Cubas](https://www.gutenberg.org/ebooks/54829), do Project Gutenberg. Os nomes de roteiros eram exemplos.

O simulador confirmou a seleção de cada capa, as posições independentes dos dois livros, a retomada automática do último livro e o rótulo com zero, um e vários roteiros.

Em 14/12/2026, no Oasis 9 com firmware 5.16.2.1.1, Rodrigo reiniciou por **Biblioteca → Configurações → Reiniciar aparelho**. A interface do Kindle apareceu brevemente antes de o Reader reabrir *Memórias Póstumas de Brás Cubas* offline. O log registrou a página 5 de 395, parágrafo 18, byte 50, nas duas rodadas conferidas pelo USB. Os três arquivos de posição, o registro do último livro e os metadados da Biblioteca permaneceram idênticos, byte por byte.

Rodrigo observou uma melhora na resposta dos botões e identificou uma demora na primeira volta do livro à Biblioteca. O Reader passou a reutilizar a paginação feita na retomada e a calcular as páginas dos demais livros quando forem selecionados. Rodrigo testou e aprovou a versão com esse ajuste no Oasis.

Em 14/12/2026, Rodrigo confirmou no Oasis 9 que o botão **Biblioteca** da tela de leitura escurece enquanto o dedo ainda está na tela. O Reader atualiza apenas a área do botão no contato e abre a Biblioteca ao soltar.

No mesmo dia, o Reader reencontrou *Memórias Póstumas de Brás Cubas* ao reiniciar após uma mudança de nome pelo USB. Também voltou à leitura ao despertar da tela de descanso própria, cuja marca Rodrigo pediu para ampliar. Nos dois retornos, o log registrou a página 5 de 395, parágrafo 18, byte 50. Os arquivos de posição e os metadados da Biblioteca ficaram idênticos. O registro do último livro passou a apontar para o novo nome, com a mesma chave de conteúdo. Em seguida, o nome original foi restaurado pelo USB com o Reader em execução. Depois da ejeção, a leitura continuou na mesma página e todos os arquivos de posição e metadados voltaram a conferir byte a byte com a cópia inicial.

Rodrigo conferiu no Oasis 9 a legibilidade da nova tela de descanso, com a assinatura ampliada e os dados da leitura atual, e validou o resultado.

Em 14/12/2026, a prova de captura offline no Oasis usou uma extensão KUAL e um EPUB separados. O log confirmou a tela de descanso e o retorno à leitura. A fila de teste gravou dois registros, em 0% e 26,10%, com sequências 1 e 2. O binário instalado e os arquivos de posição e metadados da Biblioteca ficaram idênticos às cópias feitas antes da prova.

Ao reconectar o USB nessa prova, o Mac montou o volume enquanto a execução manual ainda mantinha a tela do Reader. O leitor passou a monitorar a disponibilidade do volume também na entrada manual pelo KUAL, para ceder a tela ao firmware durante o USB. Rodrigo confirmou que a tela USB apareceu ao repetir a conexão no Oasis.

Após restaurar a entrada automática e reiniciar o Oasis com o USB desconectado, Rodrigo confirmou que a tela de descanso do Reader voltou a aparecer com o leitor aberto. Ao despertar, o Reader voltou à mesma página, com um único piscar observado durante a atualização da tela.

Rodrigo aprovou no Oasis a versão com menos contornos na Biblioteca, nas Configurações e no rodapé da leitura. A prova rodou pela extensão KUAL separada. Após reconectar o USB, a entrada automática foi restaurada e o binário do leitor normal e os cinco arquivos de posição e metadados conferiram byte a byte com as cópias de referência.

A versão aprovada foi instalada na extensão normal do Reader pelo USB, com cópia do executável e do script anteriores. Após a instalação, os dois arquivos instalados conferiram com o pacote, e a entrada automática e os cinco arquivos de posição e metadados ficaram idênticos às cópias de antes da instalação.

Em uma extensão de teste separada no KUAL, o Reader carregou a arte USB em RAM e a desenhou depois que o firmware assumiu a tela. Com *O mapa das marés* aberto, Rodrigo confirmou que a tela USB do FlipKin Reader apareceu enquanto o Mac montava a unidade. Depois da ejeção, o log registrou o retorno à página 2 de 4, parágrafo 3, byte 191, a mesma posição gravada antes da ejeção. Na montagem, os cinco arquivos de posição e metadados do Reader normal conferiram byte a byte com a cópia anterior e o marcador de abertura automática foi restaurado para o próximo reinício.

A arte foi incorporada ao executável da extensão normal. Após reativar a entrada automática pelo KUAL e reiniciar com o cabo desconectado, o Reader normal abriu *Memórias Póstumas de Brás Cubas* na página 5 de 395, parágrafo 18, byte 50. O Mac montou a unidade com o Reader em execução. Ao conectar, Rodrigo viu brevemente a tela de descanso do Kindle e depois a tela USB do Kindle, antes que a tela USB do Reader ficasse visível. O log confirmou o desenho do quadro do Reader e o retorno à mesma página, parágrafo e byte após a ejeção. Os cinco arquivos de posição e metadados conferiram byte a byte com a cópia anterior à instalação, inclusive na montagem seguinte.

Uma prova separada pelo KUAL comparou duas esperas entre a entrega da tela ao firmware e o desenho do quadro USB do Reader. Com espera de 1.200 ms, a chamada de desenho começou 1.253 ms após detectar a saída do volume e terminou em 2.168 ms. Com espera de 500 ms, a chamada começou em 532 ms e terminou em 1.846 ms. Em ambas as rodadas, Rodrigo viu a tela USB do Kindle seguida pela do Reader. O log registrou o retorno à página 2 de 4 de *O mapa das marés*, parágrafo 3, byte 191, nas duas ejeções. A posição da prova e os cinco arquivos de leitura do Reader normal permaneceram idênticos.

Na prova da tela USB direta pelo KUAL, o Reader manteve o controle da tela enquanto o firmware exportou o volume. O Mac montou a unidade, e Rodrigo confirmou que viu diretamente a tela USB do Reader e voltou à mesma página após a ejeção. Essa transição passou a ser usada quando o Reader em português está ativo e controla a tela. Em caso de falha ao desenhar ou ao pressionar o botão de ligar durante o USB, o Reader devolve a tela à interface nativa.

Na extensão normal, após reiniciar com o cabo desconectado, o Reader abriu automaticamente *Memórias Póstumas de Brás Cubas* na página 5 de 395. Rodrigo confirmou a transição direta para a tela USB do Reader, com a unidade montada no Mac. O log registrou que o Reader manteve o controle da tela até a ejeção e voltou à página 5 de 395, parágrafo 18, byte 50. Na montagem seguinte foi instalada a versão com a engrenagem antes de **Configurações** na Biblioteca, com cópia do executável anterior e verificação byte a byte dos cinco arquivos de posição e metadados.

Ao reiniciar essa versão, Rodrigo viu a barra de pesquisa do Kindle antes da abertura do livro. O log marcou cinco segundos entre o início do lançador e a primeira página. A versão seguinte usa apenas a engrenagem na Biblioteca e registra no log da entrada automática o gatilho do Upstart, a tomada da tela e a conclusão do primeiro quadro.

No reinício instrumentado, Rodrigo viu a tela inicial do Kindle por alguns segundos antes do livro. O gatilho do Upstart registrou espera pela interface nativa às 17:08:18 e iniciou o lançador do Reader às 17:09:12. A primeira página apareceu às 17:09:17, na posição 5 de 395, parágrafo 18, byte 50. A aquisição da tela levou 81 ms, e o primeiro quadro foi concluído em 1.869 ms desde o início da aquisição. Os cinco arquivos de posição e metadados conferiram com a cópia anterior.

A prova de abertura antecipada usa o arquivo `abertura-antecipada` na extensão do Reader. Com ele presente e sem senha configurada, o Upstart tenta abrir o leitor assim que o gerenciador de janelas e a orientação estão disponíveis. O log registra o estado do aplicativo inicial do Kindle no momento da tentativa. Se o lançador sair com erro, o job volta a esperar pela interface nativa. Remover o arquivo restaura o fluxo habitual no próximo boot.

A simulação do job confirmou a abertura com o aplicativo inicial do Kindle parado e a recuperação após erro. No Oasis, após reiniciar com o cabo desligado, Rodrigo viu o Reader abrir diretamente no livro. O gatilho e o lançador registraram 17:19:31, com `kppmainapp` ainda parado. A primeira página apareceu às 17:19:37, na posição 5 de 395, parágrafo 18, byte 50. Na montagem seguinte, Rodrigo viu diretamente a tela USB do Reader e os cinco arquivos de posição e metadados conferiram byte a byte. Com a entrada automática ativa, retirar o cabo sem ejetar devolveu o Reader à página do livro.

Na prova de conexão USB imediata no Oasis 9, a barra do Kindle apareceu sobre o livro durante a inicialização. Rodrigo confirmou que, ao conectar o cabo assim que o livro abriu, apareceu apenas a tela USB do Reader. Depois de ejetar o volume e retirar o cabo, a leitura voltou à página 5 de 395.

Na abertura antecipada, se o Reader controla a tela e encontra o marcador da barra com o BootActions ativo, ele solicita o encerramento pelo LIPC antes de mostrar o quadro USB. A chamada tem limite de 1 segundo dentro de um orçamento de 1,5 segundo que inclui a consulta ao serviço. Nas rodadas com esse limite, o BootActions ainda estava ativo na consulta imediatamente posterior à falha. Em uma conexão seguinte, o serviço já constava encerrado. O intervalo e a causa do encerramento seguem em aberto.

O diagnóstico registra a orientação, o framebuffer, o nível da luz frontal e os eventos de botão nos primeiros oito segundos do retorno antecipado por USB. Em uma rodada, a luz ficou em 0 nas três amostras. Em outra, com a iluminação em modo automático, Rodrigo viu a luz acender após retirar o cabo e o log registrou 309 nas três amostras, até 3,7 segundos após a volta do volume. Aos 6,8 segundos, o botão 109 foi registrado como avanço em orientação D, e Rodrigo confirmou que a página virou no sentido esperado. A inversão transitória relatada anteriormente segue sem reprodução.

Na primeira execução da versão publicada `96c52a7`, o Reader abriu na página 7 de 395 com o aplicativo nativo do Kindle ainda parado. Após Rodrigo abrir a Biblioteca e esperar, uma barra de progresso apareceu sobre a interface, antes de conectar o cabo. Ao conectar, apareceu a tela USB do Reader e a barra sumiu. Após ejetar e retirar o cabo, a Biblioteca voltou sem a sobreposição. O log registrou o retorno à estante e confirmou que o BootActions ainda estava ativo na consulta imediatamente posterior ao limite do LIPC. A origem da sobreposição anterior à conexão segue em investigação.

## Validações dos ajustes no Oasis 9

Rodrigo validou a proporção das capas, o botão **Voltar** e o alinhamento da engrenagem da Biblioteca. Em **Sobre o aparelho**, o Reader oculta a saúde da bateria quando o firmware não fornece uma medição válida.

Durante a leitura, um toque na margem superior revela a alça dos **Controles rápidos**. Toque na alça para abrir o painel e use **Fechar** para voltar à página. O leitor oferece tamanho, intensidade, alinhamento e fontes da seleção do Reader. Os controles de aparelho consultam os serviços do firmware.

Rodrigo confirmou no Oasis a conexão a uma rede salva, o cadastro de uma rede nova pelo Reader, o feedback das teclas, o olho de senha e a reconexão sem digitar a senha novamente. O Reader consulta os perfis do firmware e guarda a chave derivada de redes cadastradas nele em um diretório privado do armazenamento interno. As telas de conectividade permanecem no Reader durante o cadastro. O pareamento inicial de fones dentro do Reader e a validação física de Bluetooth e volume seguem pendentes.

O Reader preserva os mecanismos de recuperação do firmware. Em 15/12/2026, com a versão `8e8e474` instalada e a entrada automática habilitada, Rodrigo reiniciou o Oasis e confirmou que o Reader abriu direto na última página lida. As transições de suspensão e USB ainda precisam ser conferidas com essa versão no modo automático.

## Referência do plugin KOReader

As seções abaixo registram a arquitetura e o plano de validação do plugin. Para o aplicativo independente, as decisões sobre entrada, interface e dependências são as descritas acima. As regras de pareamento, fila e sincronização continuam sendo referência para a integração.

## 1. Situação e escopo da fase 1

- É: um plugin Lua próprio, escrito do zero, que roda dentro do KOReader no Oasis, lê progresso e anotações, mostra o pet e sincroniza com o flipkin pela API de integração.
- Não é: UI própria, multi-aparelho, capas, polvo, ajuda [?], restauração de apagados no aparelho nem geração de imagem no aparelho.

Decisões de 12/12/2026 que este documento registra (marcadas "decidido em 12/12/2026"):

- **D1, pareamento sem consulta automática:** o aparelho mostra o código e a pessoa toca em "Já digitei" para o aparelho verificar. Economiza Wi-Fi e bateria.
- **D2, imagem do pet:** o servidor entrega o PNG pronto (espécie, fase, nome e data já desenhados). O aparelho só guarda e mostra. Sem fonte nem desenho no aparelho.
- **D3, provas S1 a S5**, pré-requisitos dos módulos do aparelho:
  - S1: o plugin carrega no Oasis e acha a pasta de dados.
  - S2: eventos de abrir e fechar livro, e leitura de anotações pela API.
  - S3: o alarme RTC acorda o aparelho e permite ligar o Wi-Fi.
  - S4: imagem de descanso própria aceita pelo KOReader, em 1264 x 1680 em tons de cinza.
  - S5: escrita atômica sobrevive a queda de energia.

## 2. Camadas

```
+--------------------------------------------------+
| flipkin (servidor)                               |
|  API de integração, token do aparelho            |
+------------------------^-------------------------+
                         | contrato (seção 6)
+------------------------+-------------------------+
| Núcleo puro em Lua (sem KOReader, testável fora) |
|  estado posicao hash fila sync pareamento        |
|  vinculos descanso_img log json                  |
+------------------------^-------------------------+
                         | injeção: relógio, rede,
                         | sistema de arquivos, leitor de EPUB
+------------------------+-------------------------+
| Adaptadores (só no aparelho)                     |
|  a_reader a_ui a_rede a_alarme a_energia a_fs    |
+------------------------^-------------------------+
                         | API pública
+------------------------+-------------------------+
| KOReader (plataforma, não é nosso)               |
+--------------------------------------------------+
```

- **KOReader:** tela, renderização, anotações, ciclo de vida do plugin. Só se chama a API pública (fronteira em `docs/projeto.md`).
- **Adaptadores:** única camada que importa módulos do KOReader. Finos, sem regra de negócio.
- **Núcleo:** toda a regra. Não importa nada do KOReader.
- **Contrato:** chamadas HTTP autenticadas pelo token do aparelho.
- **Regra:** o núcleo recebe relógio, rede, sistema de arquivos e leitor de EPUB por injeção. Nunca os busca sozinho.

## 3. Módulos

Núcleo:

| Módulo | Responsabilidade | Depende de |
|---|---|---|
| estado | Ler e gravar `estado.json`, versão e migração | json, fs injetado |
| posicao | Porcentagem do texto do EPUB; recuo para a última posição local se o EPUB for malformado | leitor de EPUB injetado, log |
| hash | Chave do livro (hash do arquivo) | fs injetado |
| fila | Acrescentar registros, cota diária, ack, teto | estado, json, fs, relógio |
| sync | Máquina de sincronismo, gatilhos, plano B, conflito | fila, vinculos, pareamento, rede, relógio |
| pareamento | Máquina de pareamento, código de 8 caracteres | estado, rede, relógio |
| vinculos | Resumo com hash, lista completa, avisos, estados de livro | estado, hash, json |
| descanso_img | Guardar e validar o PNG, escolher o arquivo, fallback | fs, log |
| log | Log sem dados pessoais, rotação | fs, relógio |
| json | Codificar e decodificar | nenhuma |

Adaptadores: `a_reader` (eventos de livro, anotações, EPUB aberto), `a_ui` (telas e avisos), `a_rede` (Wi-Fi e HTTP), `a_alarme` (alarme RTC), `a_energia` (suspensão, bateria), `a_fs` (arquivos, fsync, rename).

Cortados da fase 1: capas, polvo, multi-aparelho, UI própria, ajuda [?], restauração de apagados no aparelho, geração de imagem no aparelho.

## 4. Modelo de dados local

Pasta na área de dados do plugin, que sobrevive a atualização do KOReader.

- `estado.json`: versao, aparelho_id, nome_aparelho (até 20 caracteres), pareamento, ultimo_envio_ts, contador_dia, ultimo_hash_vinculos, auto_sync, avisos_ignorados.
- `credencial.json`: token do aparelho, gravado separadamente com escrita atômica.
- `fila.jsonl`: cabeçalho com `aparelho_id`, `seq_max` e `conta_ref`, seguido de um registro por linha. Campos: id único, tipo, chave_livro, criado_em e os do tipo. Citação acima de 280 caracteres fica só no aparelho; comentário até 1000.
- `fila_ack.json`: ids já confirmados pelo servidor.
- `livros.json`: por chave do livro: título, autor, ISBN, formato, estado, última sincronização, ficha_id, posição local e sincronizada, confirmacao_pendente. O caminho do arquivo é marcado como não enviar.
- `log.txt` e `log.1.txt`: ver `docs/medicao-e-logs.md`.
- `descanso/`: PNG e `meta.json`.

Escrita sem corrupção:

- Gravar `arquivo.tmp`, `fsync`, `rename`. Manter `.bak` para leitura de recuperação.
- Fila: linha final truncada é descartada; checksum curto por linha.
- A fila libera registros confirmados pelo servidor. O descarte de pendências exige confirmação explícita.
- Envio idempotente pelo id do registro.

## 5. Máquinas de estado

Regras de origem: `docs/regras-de-sincronizacao.md`. Cada linha é uma transição.

### Pareamento

- NAO_PAREADO -> AGUARDANDO_CODIGO: a pessoa abre o pareamento; o aparelho gera e mostra o código.
- NAO_PAREADO -> NAO_PAREADO: "Ler sem conectar"; a fila guarda tudo.
- AGUARDANDO_CODIGO -> PAREADO: toque em "Já digitei" (D1), o servidor confirma e entrega o token.
- AGUARDANDO_CODIGO -> AGUARDANDO_CODIGO: toque em "Já digitei" e o app ainda não confirmou; nada é consultado sozinho (D1).
- AGUARDANDO_CODIGO -> SEM_WIFI: o toque ocorre sem Wi-Fi.
- SEM_WIFI -> AGUARDANDO_CODIGO: Wi-Fi ligado e novo toque.
- AGUARDANDO_CODIGO -> EXPIRADO: passaram 10 minutos.
- EXPIRADO -> AGUARDANDO_CODIGO: novo código só por toque, nunca automático.
- AGUARDANDO_CODIGO -> BLOQUEADO: 5 tentativas erradas.
- BLOQUEADO -> NAO_PAREADO: passaram 10 minutos.
- PAREADO -> CONEXAO_PERDIDA: o servidor recusa o token (revogado).
- CONEXAO_PERDIDA -> AGUARDANDO_CODIGO: a fila é preservada. A fila sem dono é adotada pela primeira conta. Com a mesma conta, o envio é retomado.
- PAREADO com outra conta: o envio fica bloqueado enquanto a pessoa decide. Confirmar descarta a fila anterior e limpa os dados de sincronização da conta antiga. “Agora não” desfaz o novo pareamento e preserva a fila (B6).
- PAREADO -> NAO_PAREADO: “Desparear” apaga o token. A fila só é descartada com confirmação explícita.

### Sincronismo

- OCIOSO -> ARMADO: entra na tela de descanso com dado novo e auto_sync ligado; alarme RTC para 30 minutos.
- OCIOSO -> AVALIANDO: toque em "Sincronizar" (ignora a exigência de dado novo).
- ARMADO -> OCIOSO: o aparelho volta a ser usado; o alarme é cancelado.
- ARMADO -> AVALIANDO: o alarme dispara.
- AVALIANDO -> OCIOSO: sem dado novo (automático), intervalo de 15 minutos não cumprido, ou já houve envio neste descanso.
- AVALIANDO -> CONECTANDO: tudo ok; liga o Wi-Fi.
- CONECTANDO -> OCIOSO: sem Wi-Fi; avisa e mantém a fila.
- CONECTANDO -> PEDINDO_FICHAS: conectado e com livros NOVO elegíveis. No automático, até cinco livros com registros na fila. No manual, até vinte.
- CONECTANDO -> ENVIANDO: conectado, sem livros elegíveis para ficha.
- PEDINDO_FICHAS -> PEDINDO_FICHAS: grava o `ficha_id` recebido e pede a ficha seguinte enquanto houver livro elegível, dentro do limite e com pelo menos 30 segundos de prazo.
- PEDINDO_FICHAS -> ENVIANDO: fim dos pedidos por limite, prazo, falta de livros elegíveis ou erro de rede. O lote exclui registros dos livros sem ficha (B2).
- ENVIANDO -> RESUMO_VINCULOS: lote enviado e confirmado por id.
- ENVIANDO -> OCIOSO: falha ou cota diária atingida; aviso curto, fila intacta.
- RESUMO_VINCULOS -> PUXANDO: só no botão "Sincronizar", depois de enviar o resumo (e a lista, se o hash mudou).
- RESUMO_VINCULOS -> OCIOSO: envio automático; desliga o Wi-Fi.
- PUXANDO -> OCIOSO: posição puxada e aplicada.
- PUXANDO -> CONFIRMACAO_PENDENTE: o app tem posição mais avançada que levaria para trás; aberto na última posição local.
- CONFIRMACAO_PENDENTE -> OCIOSO: o app resolve no próximo sincronismo.
- OCIOSO -> NOVO: livro sem chave conhecida no servidor.
- NOVO -> FICHA_PEDIDA: com Wi-Fi, pede a ficha privada a partir do EPUB.
- NOVO -> AGUARDANDO_FICHA: sem Wi-Fi; progresso e destaques ficam na fila pela chave do livro.
- FICHA_PEDIDA -> COM_FICHA: o servidor devolve ficha_id.
- AGUARDANDO_FICHA -> FICHA_PEDIDA: próximo sincronismo com Wi-Fi.

Os estados NOVO a COM_FICHA são por livro; os demais, do aparelho.

## 6. Contrato com o flipkin

Os nomes de endpoint não estão definidos; saem da Issue no `flipkin`. Não existe pareamento de aparelho nem token de aparelho.

| # | Chamada | Situação |
|---|---|---|
| 1 | Iniciar pareamento | Nova |
| 2 | Confirmar o código no app | Nova |
| 3 | Trocar código por token ("Já digitei") | Nova |
| 4 | Revogar e verificar token | Nova |
| 5 | Envio em lote, ack por id e cota | Nova por fora; por dentro reaproveita `app_registrar` e `bot_registrar` (página ou porcentagem), `app_anotar`, `app_nota_editar`, `app_nota_apagar`, `app_citacao_apagar` |
| 6 | Resumo de vínculos e lista completa | Nova; usa `livros_da_pessoa` |
| 7 | Leitura de progresso por chave de livro | Nova; apoia-se em `app_registrar` e `livros_da_pessoa` |
| 8 | Ficha e estante a partir de EPUB | Nova; reaproveita `ficha_livro_dados` e `app_livro_remover` só em parte |
| 9 | Estado do pet com PNG pronto (D2) | Nova por fora; reaproveita `pet_estado` |
| 10 | Contagem de apagados | Nova |

Lacunas que o servidor não cobre hoje:

- Idempotência por id de registro.
- Posição mais avançada com confirmação de recuo (`app_registrar` e `bot_registrar` não comparam nem pedem confirmação).
- Marca de apagado de 30 dias com restauração.
- Ficha privada a partir de EPUB.

## 7. Tela de descanso

- O servidor entrega o PNG pronto (D2, decidido em 12/12/2026), escolhido por espécie e fase.
- Arquivo ausente ou inválido: usa `interrogacao.png` ("Mistério").
- Sem sincronização: mantém o último PNG e a data.
- Ovo: pose parada. Sem animação.
- Troca atômica (tmp e rename).
- Dependência: S4.

## 8. Plano de testes

Fora do aparelho (LuaJIT com busted, relógio e rede falsos):

- Posição, com EPUBs de amostra.
- Fila e cota.
- Sincronismo com relógio falso: 30 e 15 minutos, plano B, conflito.
- Pareamento; vínculos.
- Log, com busca de strings proibidas (título, nota, citação, nome de arquivo, token).
- Escrita atômica com falha injetada.
- Servidor falso do contrato.

Só no Oasis: alarme RTC, Wi-Fi no despertar, bateria, refresco da e-Ink, queda de energia real, imagem de descanso real, leitura de anotações num livro real.

## 9. Ordem de construção

Sem prova no aparelho:

1. Esqueleto e testes.
2. Posição e hash.
3. Fila e cota.
4. Servidor falso e contrato.
5. Pareamento e sincronismo com relógio falso.
6. Vínculos e conflito.

Bloqueios no Oasis:

7. S1, carregar o plugin, com backup e aprovação do Rodrigo em cada cópia.
8. S2.
9. Interface: Pareamento, Estante, avisos.
10. S3.
11. S4, descanso.
12. S5, queda de energia.
13. Medição de uma semana (`docs/medicao-e-logs.md`); só propõe mudança futura.

## 10. Riscos e mitigação

Riscos gerais: `docs/riscos.md`. Específicos desta arquitetura:

- API do KOReader muda: fixar a versão, teste de fumaça.
- Alarme não acorda: plano B decidido; medir a taxa de falha.
- Porcentagem falha em EPUB malformado: cai para a última posição local e registra no log.
- Fila cresce offline: teto com aviso; nada descartado em silêncio.
- Idempotência e posição mais avançada não existem no servidor: maior risco de contrato; levar à Issue cedo.
- Disco cheio: aviso curto, sem perder texto.
- Parecer 7 pendente: não distribuir.
- Relógio do aparelho errado: usar a hora que o servidor devolve no pareamento e nos envios.

## 11. Pendências

- Parecer 7 do advogado (`docs/parecer-advogado.md`).
- Limite diário de 2 MB e 1000 registros, com o comercial.
- Issues no `flipkin` ainda não abertas (contrato, seção 6).
- Decisão sobre o nome KOReader visível no aparelho.
- Provas S1 a S5 ainda não executadas.
