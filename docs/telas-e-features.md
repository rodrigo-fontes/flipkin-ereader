# Telas do FlipKin Reader

A interface é renderizada pelo leitor em Go para a tela e-ink do Oasis. Os estados abaixo descrevem o código do protótipo. O desenho aprovado e as provas em e-ink são acompanhados por etapa na revisão de UX.

| Tela | O que faz |
| --- | --- |
| Início e Biblioteca | Oferecem retomada da última leitura e navegação pelos EPUBs locais. A busca aceita título ou autor. |
| Biblioteca vazia | Orienta a copiar EPUBs por USB para `FlipKin/livros/`. |
| Leitura | Mostra o texto, a posição no livro e a paginação local. Aceita toque e botões físicos de página e permite ir a uma página ou porcentagem. |
| Controles rápidos e Ajustes | Reúnem controles de tela, texto, rede e sincronização disponíveis no dispositivo. |
| Pareamento | Solicita ao servidor um código de oito caracteres para usar em **Parear FlipKin Reader**, nos Ajustes do app. |
| Conta FlipKin | Mostra os dados de conta e sincronização disponíveis e oferece a opção de desparear. |
| Descanso | Mostra a arte de descanso. As informações disponíveis do pet e da leitura determinam a variante. |
| USB e abertura | Fazem parte do fluxo de inicialização e transferência do aparelho. A aparência depende da etapa instalada e da orientação. |

## Biblioteca e progresso

O app permite vincular individualmente ou em lote os arquivos que já estão no Reader. Na Biblioteca do Reader, ao abrir um EPUB sem vínculo, você pode começar a ler ou vincular esse livro. O arquivo entra no aparelho exclusivamente por USB. O Reader conserva sua posição offline e sincroniza o progresso pela rede quando está pareado.

## Cobertura

O Reader guarda a posição e os grifos no aparelho. Para livros vinculados, sincroniza o progresso e envia as sessões elegíveis. Os grifos ficam no Reader. Notas podem ficar locais ou entrar na fila de sincronização conforme a escolha feita ao salvar. Os testes de hardware estão registrados na [revisão de UX](ux-revisao-reader.md).

## Regras de E-Ink (valem para todas as telas)

- Alvos de toque de pelo menos 9 mm.
- Todo rótulo tem texto, nunca só ícone.
- Nomes longos: duas linhas com reticências nas listas; na caixa de detalhe, título inteiro com rolagem por página; nome do aparelho limitado a 20 caracteres.
- Refresco parcial nas viradas comuns e completo periodicamente. Ao abrir um livro pela Biblioteca, o primeiro quadro da leitura recebe um refresco completo para limpar resíduos das capas. No Oasis, o resultado da sincronização manual também recebe um refresco completo para limpar resíduos da interface do Kindle.
- Tamanho mínimo de 28 px para "nome do pet e data" na tela de descanso.
- Contraste alto e só cinza. Sem animação contínua.

## Dados locais e hardware

A indicação **No roteiro** vem do arquivo local `livros.json` guardado com as posições. O Reader procura a chave do livro e usa os nomes em `roteiros` ou, para registros antigos, em `roteiro_nome`. Sem esses dados, a indicação fica ausente. A tela não consulta o roteiro online.

## Limites da versão Go no Oasis

| Recurso | Comportamento no código |
| --- | --- |
| Relógio | Com a opção ligada, a leitura mostra a hora local quando o cabeçalho é redesenhado. O texto do relógio não tem atualização contínua a cada minuto. [Renderização da leitura](../leitor/main.go) |
| Wi-Fi | O Reader cadastra redes abertas e redes WPA ou WPA2 pessoais com chave pré-compartilhada. Redes apenas WPA3, empresariais ou de segurança desconhecida ficam indisponíveis no seletor do Reader. [Cadastro de redes](../leitor/redes_wifi_cadastro.go) |
| Bluetooth e volume | Os controles ficam ocultos no Oasis enquanto a integração de áudio aguarda nova validação. [Integração com o Oasis](../leitor/oasis_linux.go) |
| Descanso com senha ou anúncios | O Reader deixa o descanso com o firmware quando a senha do Kindle está ativa, o módulo de anúncios está carregado ou a consulta aos módulos falha. [Integração com o Oasis](../leitor/oasis_linux.go) |
| USB | O firmware monta a unidade que recebe os EPUBs. O Reader exibe seu quadro de USB, com arte embutida e textos localizados, quando mantém o controle da tela. Caso contrário, o firmware assume a tela. Ao ejetar, o Reader retoma o acesso à biblioteca local. [Quadro USB](../leitor/tela_usb.go) |
| Modo escuro | O Reader inverte a interface ativa, inclusive as imagens nela desenhadas. O reinício e os quadros próprios de descanso e USB ficam fora da inversão. Preservar as capas em positivo na Biblioteca é critério da revisão em e-ink. [Renderização do modo escuro](../leitor/tela_controles_leitura.go) |
| Bateria | O indicador aparece no Início, na Biblioteca e na leitura quando o firmware fornece um nível válido. Com 15% ou menos, mostra **Bateria fraca** no cabeçalho. [Indicador de bateria](../leitor/bateria_leitura.go) |

A [revisão de UX](ux-revisao-reader.md) registra os critérios de USB e modo escuro e o roteiro de prova física em e-ink nas verificações 9 e 10.

## Referência de estados e fluxos

A tabela abaixo registra os estados da especificação original. A cobertura do cliente em Go está na seção anterior.

| Tela | Vazio | Carregando | Sem conexão | Erro |
|---|---|---|---|---|
| Tela de descanso | Sem pet sincronizado: tela padrão do Reader | Não há | Mantém o último estado válido e a data dele | Sem imagem válida no cache: tela padrão do Reader |
| Pareamento | Gerar código | Gerando código ou aguardando confirmação no app | Consulte o aviso de conexão. Use Cancelar para voltar e ler offline. | Código expirado oferece Gerar novo código. O app indica código inválido ou bloqueado. |
| Ajustes | Fila 0, "Apagados recentemente: 0", sem "Avisos ignorados" | "Sincronizando..." no botão | Botão "Sincronizar" avisa "Sem Wi-Fi"; o resto funciona | "Falha ao sincronizar. Tentar de novo"; aviso "Conexão perdida" |
| Estante | Nenhum livro: "Nenhum livro no aparelho" | Rótulos de estado aparecem quando chegam | Rótulos mostram o último estado conhecido; livro sem ficha e sem Wi-Fi: "aguardando ficha" | Rótulo "erro", com detalhe na caixa |
| Progresso do livro | Livro nunca aberto: 0% | Não há | Mostra a posição local | Posição sincronizada ilegível: abre na última local |
| Destaques e notas | "Nenhum destaque neste livro" | Não há | Guarda na fila, sem aviso bloqueante | Falha ao gravar: aviso curto, sem perder o texto |
| Avisos de estado | Nenhum aviso: não aparece | Não há | É o próprio aviso "Sem Wi-Fi" | É o próprio aviso ("Conexão perdida", limite) |

## Telas

### 1. Tela de descanso

Em **Ajustes → Leitura e tela → Tela de descanso**, escolha uma das quatro opções:

| Opção | O que aparece |
|---|---|
| Pet e leitura | O pet e os dados de leitura quando disponíveis. Se faltar pareamento ou vínculo para o livro aberto, aparece Livro e estatísticas. |
| Livro e estatísticas | Capa, título, autor, página e progresso do livro atual ou último confirmado. A última sessão recente e os dados válidos da conta aparecem quando disponíveis. |
| Somente capa | Apenas a capa do livro. Se não houver capa disponível, aparece Em descanso. |
| Discreta | Tela Em descanso. |

Layouts aprovados para o Reader em 16/12/2026:

| Estado | Layout |
|---|---|
| Sem pet ativo | Tela padrão anterior do Reader. Com livro em leitura, mostra título, autor, página, barra de progresso e percentual. |
| Pet ativo, sem livro aberto | [Arte com dois painéis de estatísticas](../assets/tela-descanso/proposta-estatisticas.png). |
| Pet ativo, com livro aberto | [Arte com a faixa de progresso do livro e três cartões de estatísticas](../assets/tela-descanso/proposta-estatisticas-v2.png). |

As artes com o sapo são referências de layout. A espécie e a fase vêm do app, e os números das referências são exemplos. A API atual fornece uma única imagem pronta do pet, sem os dados de leitura necessários para preencher os cartões.

- Mostra o pet no estado atual do app: mesma espécie e fase, em pose de sono estática, preto e branco.
- Nome da fase no centro, com o pet.
- Nome do pet e data da última sincronização em letra de no mínimo 28 px.
- Sem sincronização por muito tempo: mantém o último estado e mostra a data dele. Sem pose de espera inventada.
- Sem arte para a espécie ou a fase: mostra o fallback "?" com o nome "Mistério" (`assets/tela-descanso/pets/interrogacao.png`). As 20 espécies das faixas R0 e R1 do eReader têm arte de descanso aprovada em todas as fases. Ver `assets/README.md`.
- A espécie vem sempre do app. O aparelho não troca de espécie.
- Formato da imagem: PNG de 8 bits em escala de cinza, no tamanho exato da tela.

Com dados de conta disponíveis no `GET /pet` (`X-FK-Descanso: 1`, `X-FK-Cliente: wing`), o descanso do pet sem leitura ativa também mostra, quando presentes: meta do dia (`hoje` e `metas.dia`, em páginas), semana de 7 dias (dias com páginas > 0), sequência e folgas disponíveis. Zero confirmado aparece como `0`; campo ausente some da tela, sem reaproveitar valor antigo de outra conta ou data. Sem pet, sem meta ou com servidor anterior, o descanso continua como hoje no que faltar; o Reader não concede folga.

Livro sem vínculo mostra convite em texto para vincular no app FlipKin (a leitura segue e nada é contado nem somado em dobro). Em descanso o convite é textual; sem toque no descanso, ações de "Ligar à conta"/"Agora não" dependem de tela com toque.

### 2. Pareamento

A leitura local está disponível desde a primeira abertura e o pareamento é opcional.

1. Conecte o Reader a uma rede Wi-Fi com acesso ao FlipKin e abra **Ajustes → Conta FlipKin → Parear com o app**. Ao abrir essa tela, o Reader solicita o código de oito caracteres e a hora de expiração ao servidor. Se a tela mostrar **Gerar código**, toque para tentar novamente.
2. No app FlipKin, abra **Ajustes → Parear FlipKin Reader**, digite o código e confirme o aparelho mostrado.
3. Deixe a tela de pareamento aberta no Reader. Ele verifica a confirmação automaticamente e guarda o token recebido. **Cancelar** sai do fluxo.

O código vale 10 minutos desde a emissão e só pode ser usado uma vez. A tela mostra **Válido até HH:MM**. Se vencer, toque em **Gerar novo código**. O token fica fora da tela e dos logs. As seções 3 e 4.1 a 4.4 do [contrato da API do aparelho](https://github.com/rodrigo-fontes/flipkin/blob/main/docs/especificacoes/api_aparelho.md) descrevem emissão, bloqueio e revogação.

Quando o servidor revoga o acesso, o Reader mostra **Pareamento revogado**, inclusive ao consultar ou confirmar o vínculo de um livro. A leitura e a fila local ficam salvas. Pareie de novo em Ajustes com a mesma conta para retomar o envio.

Em **Ajustes → Conta FlipKin → Desparear**, escolha entre **Só desparear (manter no aparelho)** e **Desparear e apagar meus dados**. Com Wi-Fi, o Reader remove a credencial após a confirmação do servidor ou a resposta de credencial inválida; se o pedido falhar, mantém o pareamento e os dados locais. Sem Wi-Fi, remove a credencial local (revogue também o acesso do aparelho no app). Ao só desparear, os livros, as leituras, os envios pendentes e os grifos e notas da conta continuam salvos no Reader (os grifos e notas ficam ocultos enquanto a conta não reconectar). Ao escolher apagar os dados (ou, já no estado **Não pareado**, tocar em **Apagar anotações e leituras deste Reader** e confirmar), o Reader alerta caso existam registros aguardando envio e remove de `posicoes/` todos os rastros pessoais de leitura — grifos, notas, dobras, vocabulário, Meu ano, coleções, recentes, último livro, posições, lembretes, marcações de conclusão e filas/caches locais, inclusive nos arquivos visíveis por cabo USB — mantendo os arquivos dos livros em `livros/`. Se a limpeza não terminar, o Reader a retoma na abertura e bloqueia um novo pareamento; o aviso que fica em `posicoes/` não contém token nem dados pessoais. Com o estado de pareamento ilegível, grifos e notas ficam ocultos.

Ao concluir o primeiro pareamento, a fila de progresso e os grifos e notas locais sem conta existentes no aparelho são adotados automaticamente pela conta conectada.

### 3. Biblioteca e vínculo

A Biblioteca do Reader mostra os EPUBs copiados por USB. É possível ler sem uma conta. Com o Reader pareado, abra um livro sem vínculo para ler ou escolher **Vincular este livro**. Confira o título e o autor antes de confirmar a edição. A retomada pelo Início abre a leitura diretamente.

O app recebe o inventário e os metadados do EPUB. Uma ficha reconhecida pelo servidor não adiciona o livro à estante por conta própria. Se o app indicar que um livro conhecido saiu da estante, o Reader guarda a última posição local sem acumular novos envios desse livro. Quando a consulta confirma a volta, o Reader pode enviar essa posição.

### 4. Ajustes

- Em **Conta FlipKin**, use **Sincronizar biblioteca** com Wi-Fi para enviar registros e consultar o progresso do app. A tela mostra o resultado da sincronização.
- **Envio automático** permite uma tentativa após 30 minutos de descanso, com registros pendentes, conexão disponível e intervalo mínimo de 15 minutos entre tentativas.
- **Exportar log** grava o diagnóstico local em `flipkin-reader/diagnostico-reader.txt`.
- Para desconectar o aparelho, siga [Pareamento](#2-pareamento).

### 5. Progresso do livro

A paginação depende da fonte, das margens e da tela. O Reader salva a posição no texto para retomar a leitura após uma mudança de layout. O app e o Reader sincronizam o percentual do texto. O número de páginas pode variar entre os dois.

Quando o app pede confirmação de recuo, a pessoa escolhe a posição no app. Enquanto a decisão estiver pendente, o Reader conserva a posição local.

### 6. Grifos, notas e citações

Segure um trecho e solte para selecionar a frase. Use **+ Frase** para incluir a seguinte se a seleção couber em 280 caracteres.

- **Grifar** guarda a seleção por livro no Reader. O grifo acompanha o texto quando a tipografia muda. Segure o grifo para removê-lo.
- **Nota** abre o teclado. Com a conta disponível, escolha **Salvar só no Reader** ou **Salvar para sincronizar**. Sem pareamento, use **Salvar no Reader**. Segure o trecho marcado para editar ou apagar a nota.
- A estrela permite enviar uma citação separadamente. Grifar um trecho não o envia ao app.
- Grifos e notas (tanto sincronizadas quanto salvas **só no Reader** com conta conectada) pertencem localmente à conta conectada: ficam ocultos na página, na seleção, no editor e no **Caderno** quando o Reader está sem conta ou com outra conta conectada, e voltam a aparecer se a mesma conta conectar de novo (desde que os dados locais não tenham sido apagados). Grifos e notas feitos antes do primeiro pareamento são adotados automaticamente pela primeira conta que parear o Reader.

### 7. Avisos de estado

- Sem Wi-Fi, sincronização pendente, limite diário atingido, "Pareamento revogado", "aguardando ficha".
- Texto curto, sem bloquear a leitura.

## Sessões e envio

O Reader mede a leitura no aparelho. Para enviar uma sessão, o vínculo da edição precisa permanecer confirmado durante a leitura. A fila mantém os registros que precisam de nova tentativa. O servidor informa a cota dos lotes. Consulte [Medição e logs](medicao-e-logs.md) para acompanhar a bateria e o diagnóstico.

## Espaço de leitura

Nas páginas que continuam na próxima tela, o Reader distribui uma pequena parte do espaço livre entre as linhas. A última página do capítulo mantém a entrelinha escolhida.

## Decisões pendentes

A distribuição do aparelho e o suporte a vários aparelhos por conta ficam fora da cobertura deste protótipo. A validação de orientação, transições e uso em e-ink está no [roteiro de UX](ux-revisao-reader.md).

## Rodapé da leitura

Por padrão, o canto inferior direito mostra a página atual, o total de páginas e a porcentagem do livro, como em **24 / 180 · 13%**. Toque no indicador para alternar entre o progresso do livro, as páginas do capítulo e o tempo restante estimado no capítulo. O indicador mostra **Medindo ritmo…** até a sessão ter pelo menos duas páginas cronometradas. Na última página, mostra **Fim do capítulo**.

## Leitura em paisagem no Oasis 9

O recurso entra desligado por padrão (`readerFeatureLandscape = false`) até a validação física no Oasis 9; enquanto desligado, a opção **Paisagem** não aparece no aparelho e o Reader permanece em retrato.

Quando ativado, o Reader abre em retrato por padrão. Em **Controles rápidos → Texto → Página**, escolha **Paisagem**, toque em **Concluir** e gire o aparelho um quarto de volta para a direita. Para desfazer, volte à mesma aba e escolha **Retrato**. A escolha vale para os livros seguintes. A quantidade de páginas pode mudar, mas o Reader mantém o trecho pela âncora do texto.

A página, a seleção e o cartão do dicionário usam 1680 × 1264 pixels. Os menus, a Biblioteca, o USB e o descanso continuam em retrato. Para abrir os controles, toque no topo da página e depois na alça central. Ao fechar o painel, a leitura volta à orientação escolhida.

O Reader gira o quadro em memória antes de enviá-lo ao painel de 1264 × 1680. A trava de rotação e a inversão dos botões mantêm a função anterior. A escolha de paisagem é manual. Ainda falta conferir no aparelho o sentido dos botões, os toques nas bordas, o refresco parcial e a retomada após USB e descanso.

## Alinhamento do texto

Em **Texto da leitura → Página**, escolha o alinhamento **À direita** para encostar as linhas na margem direita, inclusive quando o recuo de parágrafo está ativo. A posição de leitura é preservada ao alternar entre os alinhamentos à esquerda e à direita.

## Abertura dos Controles rápidos

Use **Travar rotação** para manter a orientação atual. Desative a opção para voltar a acompanhar a posição do aparelho. A preferência também está em **Leitura e tela**.

Durante a leitura, a alça fica oculta. Toque na margem acima do texto para revelá-la e depois toque na alça para abrir os Controles rápidos. Na primeira leitura, uma dica mostra o caminho. A alça e a dica se recolhem após cinco segundos. Fechar o painel ou virar a página oculta a alça novamente. Na Biblioteca e no Início, toque no topo para revelar a alça.

Ao abrir os Controles rápidos, o FlipKin Reader consulta luz, rede e Bluetooth antes de desenhar o painel. Enquanto o aparelho consulta os controles, a alça indica a atualização. Toques na alça mantêm a abertura em andamento. Toque fora do topo para cancelar. Se a consulta demorar, o painel abre com o último estado conhecido.


## Interface maior

Em **Ajustes → Leitura e tela**, ative **Interface maior**. A Biblioteca passa a mostrar três livros por tela, com linhas que podem ser tocadas de ponta a ponta. O Sumário e as Dobras mostram cinco itens por tela, com letras maiores. As listas de Ajustes também ganham rótulos maiores. O tamanho do texto dos livros e as posições de leitura são preservados.

## Hifenização

Em **Texto da leitura → Composição → Hifenização**, selecione **Automática** ou **Desligada**. A opção automática usa o idioma declarado no trecho ou no EPUB, com padrões para português, inglês e espanhol. Depois de confirmar uma mudança, o Reader recalcula as páginas e mantém o trecho em leitura.

## Dicionário offline

Durante a leitura, segure uma palavra e toque em **Dicionário**. **Voltar** retorna à mesma seleção. Definições longas ocupam mais de uma tela.

Copie o arquivo do idioma para `dicionarios/` dentro da extensão `flipkin-reader` pelo USB. Use um nome com o código do idioma do EPUB, por exemplo `pt.tsv`, `en.tsv`, `ja.tsv` ou `pt-BR.tsv`. O Reader procura o idioma da seção e do livro, depois os idiomas da interface e de fallback. É possível combinar arquivos do mesmo idioma em uma subpasta, como `dicionarios/pt/`. Cada linha do arquivo UTF-8 tem um verbete, um tabulador e uma definição. Repita o verbete em outra linha para acrescentar uma acepção. A busca preserva os acentos e aceita maiúsculas e minúsculas.

## Contexto e glossário da página

Segure uma palavra e toque em **Contexto**. Em **Menções anteriores**, o Reader mostra até 12 ocorrências da palavra inteira, da mais recente à mais antiga, com o número do trecho e do parágrafo. A consulta termina antes da palavra tocada, mesmo dentro de um grifo. Ela considera o texto anterior na ordem do livro, inclusive páginas que você possa ter pulado. Grafias diferentes e apelidos ficam de fora, e nomes iguais podem se referir a pessoas diferentes.

Abra **Glossário da página** para ver a primeira definição local de até 12 palavras inteiras da página visível. O Reader dá prioridade às palavras mais longas e exibe o início das definições extensas. Para ler todas as acepções, volte à seleção e use **Dicionário**. Sem um arquivo TSV instalado, ainda é possível consultar as menções anteriores.

As duas consultas funcionam no aparelho e só começam quando você as abre. Use os botões de página para percorrer a lista e **Voltar ao trecho** para retomar a mesma seleção. Na R1 o recurso entra desligado (`readerFeatureContext` em `leitor/recursos_flags.go`) até a validação no Oasis.

## Coleções e estados locais da Biblioteca

Na Biblioteca, toque em **Organizar**. Os filtros mostram os livros não iniciados, em leitura ou lidos, a partir da posição e da conclusão registradas no Reader.

Para criar uma coleção, toque em **Nova coleção**, dê um nome e marque os livros. Para mudar os livros de uma coleção existente, abra **Organizar** e toque em **Livros** ao lado dela. Desmarcar um título retira o livro da coleção e conserva o EPUB na Biblioteca. As coleções ficam neste aparelho.

## Foco

Durante a leitura, abra **Ir para → Foco** e escolha um alvo local de 10, 20 ou 30 minutos. O rodapé mostra o tempo atual e indica quando o alvo foi atingido. Para sair, toque no rodapé e escolha **Encerrar foco**. O modo também termina ao fechar a sessão de leitura e não altera os dados enviados ao app.

## Buscar no livro

Durante a leitura, abra **Ir para → Sumário → Buscar**. Digite uma palavra ou expressão do EPUB. A busca ignora maiúsculas e acentos, apresenta cada ocorrência com o capítulo e o trecho, e só altera a posição ao abrir um resultado. Use **Anterior** e **Próximo** quando houver mais de uma página de resultados.

### Interpretar uma seleção

Em um Reader pareado, toque em **Interpretar** na barra da seleção. A consulta envia só o trecho selecionado e o idioma da interface após autorização em **Ajustes → IA** no app. Voltar cancela a espera e preserva a seleção. O dicionário local continua disponível quando a IA ou a internet estiver indisponível.

### Sincronização automática vinculada ao pareamento
A preferência de envio automático registra `conta_ref` e `aparelho_id` do pareamento vigente. Com aparelho despareado, pareamento revogado/ilegível, troca de conta ou preferência legada sem vínculo, a chave aparece desligada e nenhum disparo automático ou em descanso ocorre até nova ativação explícita pela conta atual.
