# Telas do FlipKin Reader

A interface é renderizada pelo leitor em Go para a tela e-ink do Oasis. Os estados abaixo descrevem o código do protótipo. O desenho aprovado e as provas em e-ink são acompanhados por etapa na revisão de UX.

| Tela | O que faz |
| --- | --- |
| Início e Biblioteca | Oferecem retomada da última leitura e navegação pelos EPUBs locais. A busca aceita título ou autor. |
| Biblioteca vazia | Orienta a copiar EPUBs por USB para `extensions/flipkin-reader/livros/`. |
| Leitura | Mostra o texto, a posição no livro e a paginação local. Aceita toque e botões físicos de página e permite ir a uma página ou porcentagem. |
| Controles rápidos e Ajustes | Reúnem controles de tela, texto, rede e sincronização disponíveis no dispositivo. |
| Pareamento | Exibe um código de oito caracteres para usar em **Parear FlipKin Reader (eReader)**, nos Ajustes do FlipKin. |
| Conta FlipKin | Mostra os dados de conta e sincronização disponíveis e oferece a opção de desparear. |
| Descanso | Mostra a arte de descanso. As informações disponíveis do pet e da leitura determinam a variante. |
| USB e abertura | Fazem parte do fluxo de inicialização e transferência do aparelho. A aparência depende da etapa instalada e da orientação. |

## Biblioteca e progresso

O app permite vincular individualmente ou em lote os arquivos que já estão no Reader. O arquivo entra no aparelho exclusivamente por USB. O Reader conserva sua posição offline e sincroniza o progresso pela rede quando está pareado.

## Cobertura

O Reader guarda a posição, os grifos e as sessões no aparelho. A posição de um livro vinculado pode ser sincronizada com o app. Grifos e sessões ficam no aparelho. Notas podem ficar locais ou entrar na fila de sincronização conforme a escolha feita ao salvar. Os testes de hardware estão registrados na [revisão de UX](ux-revisao-reader.md).

## Regras de E-Ink (valem para todas as telas)

- Alvos de toque de pelo menos 9 mm.
- Todo rótulo tem texto, nunca só ícone.
- Nomes longos: duas linhas com reticências nas listas; na caixa de detalhe, título inteiro com rolagem por página; nome do aparelho limitado a 20 caracteres.
- Refresco parcial nas viradas comuns e completo periodicamente. Ao abrir um livro pela Biblioteca, o primeiro quadro da leitura recebe um refresco completo para limpar resíduos das capas. No Oasis, o resultado da sincronização manual também recebe um refresco completo para limpar resíduos da interface do Kindle.
- Tamanho mínimo de 28 px para "nome do pet e data" na tela de descanso.
- Contraste alto e só cinza. Sem animação contínua.

## Dados locais e hardware

A indicação **No roteiro** vem do arquivo local `livros.json` guardado com as posições. O Reader procura a chave do livro e usa os nomes em `roteiros` ou, para registros antigos, em `roteiro_nome`. Sem esses dados, a indicação fica ausente. A tela não consulta o roteiro online.

## Referência de estados e fluxos

A tabela abaixo registra os estados da especificação original. A cobertura do cliente em Go está na seção anterior.

| Tela | Vazio | Carregando | Sem conexão | Erro |
|---|---|---|---|---|
| Tela de descanso | Sem pet sincronizado: tela padrão do Reader | Não há | Mantém o último estado válido e a data dele | Sem imagem válida no cache: tela padrão do Reader |
| Pareamento | Código novo aguardando digitação | "Conectando..." depois da digitação no app | "Sem Wi-Fi. Ligue o Wi-Fi para parear" e botão "Ler sem conectar" | Código inválido, expirado ou bloqueado, com a instrução do que fazer |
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
- Sem arte para a espécie ou a fase: mostra o fallback "?" com o nome "Mistério" (`assets/tela-descanso/pets/interrogacao.png`). Isso acontece nas 12 espécies pendentes do beta aberto (faixa R1 do eReader). Só 8 espécies têm arte aprovada (faixa R0 do eReader, beta fechado). Ver `assets/README.md`.
- A espécie vem sempre do app. O aparelho não troca de espécie.
- Formato da imagem: PNG de 8 bits em escala de cinza, no tamanho exato da tela.

### 2. Pareamento

Igual ao pareamento de TV e apps de streaming, sem digitar um código longo no aparelho:

1. O aparelho gera o código de 8 caracteres e o mostra, com a instrução para digitá-lo no FlipKin.
2. A pessoa digita o código no app do FlipKin, na tela "Conectar aparelho".
3. O servidor passa a conhecer o código no momento em que o app o envia; então associa o código ao aparelho e entrega um token, guardado no aparelho.
4. O código expira depois de 10 minutos e não pode ser reutilizado.

Valores decididos pelo Rodrigo (12/12/2026):

- Código de 8 caracteres, em maiúsculas e números. Alfabeto: A C D E F G H J K M N P Q R T U W X Y e 2 3 4 5 6 7 8 9 (sem 0, O, 1, I, L, S, Z, B, V). Quem gera o código é o aparelho; o app só recebe o que foi digitado.
- Validade de 10 minutos.
- Digitação no app do FlipKin, e não em página web, para não criar uma segunda superfície de produto.

Exibição em E-Ink:

- Código em tamanho grande, fonte monoespaçada, em dois blocos de 4 com espaço entre eles.
- "Válido até HH:MM" em vez de contagem regressiva, para não atualizar a tela por tempo.
- O alfabeto evita letras que se confundem em fonte pixel (pares 5/S, 2/Z, 8/B e U/V: ficam 5, 2, 8 e U).

Decidido em 12/12/2026:

- Código expirado: novo código por toque, nunca automático.
- Limite de 5 tentativas erradas, depois bloqueio de 10 minutos.
- Token revogado: o aparelho mostra "Conexão perdida" e volta ao pareamento. A fila local é preservada, e o que não foi enviado é enviado depois do novo pareamento.

Estados da tela: aguardando código, pareado, código expirado, código inválido, bloqueado.

Desparear apaga o token do aparelho. O token não aparece na tela nem em log.

Esta mudança mexe na API. Entra como Issue no `flipkin`, com referência aqui (ver `docs/decisoes-api.md`).

### 3. Estante

- Cada livro tem um rótulo de estado, com texto. Tocar no rótulo abre uma caixa de detalhe.
- Com arquivo: nome do aparelho, formato, título, autor, ISBN, estado e última sincronização.
- Sem vínculo: instrução de como vincular.
- Sem arquivo: botão "Ignorar aviso".
- "Ignorar aviso" não apaga nada. O aviso fica escondido até o estado mudar. Se o livro for vinculado de novo, ou se o arquivo voltar e sair de novo, o aviso reaparece.
- Livro sem ficha: o app cria uma ficha privada com os dados do EPUB e adiciona o livro à estante da pessoa automaticamente.
- Sem ficha e sem Wi-Fi: o rótulo mostra "aguardando ficha" e o livro fica na fila até a ficha existir (regras em `docs/regras-de-sincronizacao.md`).
- O nome do arquivo não vai ao app. Vão só título, autor, ISBN e formato do EPUB, nome do aparelho, estado e data da última sincronização.

### 4. Ajustes

- Sincronizar: botão que envia agora, mesmo sem dado novo, e também puxa o progresso do app. O envio automático continua só com dado novo. Fica nos Ajustes do aparelho, sempre disponível. É a única forma de puxar o progresso do app.
- Sincronização automática: liga ou desliga o envio depois de 30 minutos na tela de descanso (um envio por período de descanso, intervalo mínimo de 15 minutos entre envios).
- Fila offline: quantidade de registros pendentes e data do último envio. Apagar entra na fila como marca de apagado, enviada como qualquer mudança.
- Apagados recentemente: mostra só a contagem. A lista e o restaurar ficam no app, que é a fonte da verdade.
- Avisos ignorados: lista dos avisos escondidos na Estante, com opção de reativar.
- Exportar log: envia o arquivo de log para conferência.
- Desparear.

### 5. Progresso do livro

- Porcentagem lida, mostrada dentro do KOReader. A página é só exibição, com o total de páginas de cada pessoa.
- Sincronizado pela porcentagem. Vale sempre a posição mais avançada (porcentagem).
- Se uma sincronização levar para trás, o app pede confirmação e mostra os dois valores. A pessoa escolhe qual fica.
- O aparelho abre sempre na posição sincronizada. Com a confirmação pendente (por exemplo, aparelho desligado), abre na última posição local.

### 6. Destaques e notas

- Criar destaque ou nota no KOReader. Vai para a fila de envio.
- Citação acima de 280 caracteres fica só no aparelho.
- Apagar marca o registro como apagado, sem remover de imediato (regra em `docs/regras-de-sincronizacao.md`).
- No FlipKin Reader, o grifo local é guardado por livro. A marcação usa a posição do trecho no EPUB e reaparece após reabrir o livro ou alterar a tipografia. Durante a leitura, segure um trecho e solte para selecionar a frase. **+ Frase** acrescenta a próxima, quando a seleção total cabe em 280 caracteres. Use **Grifar** para guardar a seleção ou segure um grifo para removê-lo. Na seleção, **Nota** abre o teclado. **Só no Reader** mantém a nota local; **Salvar para sincronizar** envia o comentário e a posição na próxima sincronização com a conta escolhida. Segure o trecho marcado para editar ou apagar a nota. A estrela para enviar uma citação segue separadamente.

### 7. Avisos de estado

- Sem Wi-Fi, sincronização pendente, limite diário atingido, "Conexão perdida" (token revogado), "aguardando ficha".
- Texto curto, sem bloquear a leitura.

## Features

- **Sessão de leitura:** começa ao abrir um livro e termina ao sair dele ou pausar. O aparelho mede o tempo, mas não mostra cronômetro nem atualiza a tela por tempo.
- **Pet:** alimentado pelas sessões de leitura, do mesmo jeito que o app.
- **Fila local:** tudo o que muda fica guardado no aparelho e é enviado em lotes, pelo gatilho da tela de descanso (30 minutos, um envio por período, intervalo mínimo de 15 minutos) ou pelo botão "Sincronizar".
- **Envio em lote:** só o que mudou. Sem capas nem imagens. Limite diário de 2 MB e 1000 registros, a revisar com o `comercial`. O envio dos vínculos fica fora desse limite.
- **Medição:** bateria com a sincronização ligada e desligada, e log local sem dados pessoais (título, nota ou citação). Ver `docs/medicao-e-logs.md`.

## Espaço de leitura

Nas páginas que continuam na próxima tela, o Reader distribui uma pequena parte do espaço livre entre as linhas. A última página do capítulo mantém a entrelinha escolhida.

## Depois (fora da fase 1)

- Polvo companheiro: depois.
- Capas e imagens de livros.
- UI própria do FlipKin, com os dados do app (fase 2).
- Multi-aparelho (mais de um aparelho por pessoa): R2 em diante.
- Venda ou distribuição do aparelho.

## Pendências

- Elementos do layout do app que entram na tela de descanso: somente os do layout aprovado do sapo, por enquanto.
- Parecer do `advogado` e do `comercial`, conforme `docs/projeto.md`.

## Rodapé da leitura

Toque no indicador no canto inferior direito para alternar entre **Páginas**, **Progresso** e **Ritmo**. O ritmo mostra páginas por hora após duas viradas de página com tempo de leitura observado. Viradas rápidas e pausas acima do limite de inatividade ficam fora da estimativa. A medição fica em memória e é reiniciada ao mudar de livro ou repaginar o texto.

## Leitura em paisagem no Oasis 9

O Reader abre em retrato por padrão. Em **Controles rápidos → Texto → Página**, escolha **Paisagem**, toque em **Concluir** e gire o aparelho um quarto de volta para a direita. Para desfazer, volte à mesma aba e escolha **Retrato**. A escolha vale para os livros seguintes. A quantidade de páginas pode mudar, mas o Reader mantém o trecho pela âncora do texto.

A página, a seleção e o cartão do dicionário usam 1680 × 1264 pixels. Os menus, a Biblioteca, o USB e o descanso continuam em retrato. Para abrir os controles, toque no topo da página e depois na alça central. Ao fechar o painel, a leitura volta à orientação escolhida.

O Reader gira o quadro em memória antes de enviá-lo ao painel de 1264 × 1680. A trava de rotação e a inversão dos botões mantêm a função anterior. A escolha de paisagem é manual. Ainda falta conferir no aparelho o sentido dos botões, os toques nas bordas, o refresco parcial e a retomada após USB e descanso.

## Alinhamento do texto

Em **Texto da leitura → Página**, escolha o alinhamento **À direita** para encostar as linhas na margem direita, inclusive quando o recuo de parágrafo está ativo. A posição de leitura é preservada ao alternar entre os alinhamentos à esquerda e à direita.

## Abertura dos Controles rápidos

Use **Travar rotação** para manter a orientação atual. Desative a opção para voltar a acompanhar a posição do aparelho. A preferência também está em **Leitura e tela**.

Durante a leitura, a alça fica oculta. Toque na margem acima do texto para revelá-la e depois toque na alça para abrir os Controles rápidos. Na primeira leitura, uma dica mostra o caminho. A alça e a dica se recolhem após cinco segundos. Fechar o painel ou virar a página oculta a alça novamente. Na Biblioteca e no Início, toque no topo para revelar a alça.

Ao abrir os Controles rápidos, o FlipKin Reader consulta luz e rede antes de desenhar o painel. A alça escurece ao pressionar e clareia ao soltar. Toques na alça mantêm a abertura em andamento. Toque fora do topo para cancelar. Se a consulta demorar, o painel abre com o último estado conhecido.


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

As duas consultas funcionam no aparelho e só começam quando você as abre. Use os botões de página para percorrer a lista e **Voltar ao trecho** para retomar a mesma seleção.

## Coleções e estados locais da Biblioteca

Na Biblioteca, toque em **Organizar**. Os filtros mostram os livros não iniciados, em leitura ou lidos, a partir da posição e da conclusão registradas no Reader.

Para criar uma coleção, toque em **Nova coleção**, dê um nome e marque os livros. Para mudar os livros de uma coleção existente, abra **Organizar** e toque em **Livros** ao lado dela. Desmarcar um título retira o livro da coleção e conserva o EPUB na Biblioteca. As coleções ficam neste aparelho.

## Postais e Meu ano

Em **Sugestões**, abra **Postais do pet** para guardar um postal da última sessão ou **Meu ano em leituras** para ver dias de leitura, livros concluídos e postais. **Ativar registro** começa a registrar dias e livros localmente.

Se quiser consultar uma cópia no app FlipKin, abra **Envio privado ao app** em uma dessas telas com o Reader pareado e conectado ao Wi-Fi. Leia o aviso e toque em **Ativar envio**. A partir desse momento, o Reader marca os novos registros para a conta pareada. Os registros anteriores continuam disponíveis localmente. Quando quiser enviar, abra o ano em **Meu ano em leituras** e toque em **Enviar [ano] ao app**. No app, entre na mesma conta e abra **Retrospectiva → Meu ano e Postais do Reader**.

**Desativar envio** impede novos envios e mantém tanto o registro local quanto a cópia já enviada. Um novo pareamento exige nova ativação.

## Foco

Durante a leitura, abra **Ir para → Foco** e escolha um alvo local de 10, 20 ou 30 minutos. O rodapé mostra o tempo atual e indica quando o alvo foi atingido. Para sair, toque no rodapé e escolha **Encerrar foco**. O modo também termina ao fechar a sessão de leitura e não altera os dados enviados ao app.

## Buscar no livro

Durante a leitura, abra **Ir para → Sumário → Buscar**. Digite uma palavra ou expressão do EPUB. A busca ignora maiúsculas e acentos, apresenta cada ocorrência com o capítulo e o trecho, e só altera a posição ao abrir um resultado. Use **Anterior** e **Próximo** quando houver mais de uma página de resultados.

### Interpretar uma seleção

Em um Reader pareado, toque em **Interpretar** na barra da seleção. A consulta envia só o trecho selecionado e o idioma da interface após autorização em **Ajustes → IA** no app. Voltar cancela a espera e preserva a seleção. O dicionário local continua disponível quando a IA ou a internet estiver indisponível.

### Traduzir uma seleção

Com o Reader pareado e conectado ao Wi-Fi, selecione até 280 caracteres e toque em **Traduzir**. Escolha **Português**, **English** ou **Español** e leia o aviso. O trecho só segue ao Gemini gratuito após **Aceito e quero traduzir** e com a IA autorizada nos Ajustes do app. Traduções e interpretações compartilham a cota de 10 tentativas por conta a cada dia, no horário de Brasília. Use **Voltar ao trecho** para fechar a tradução e voltar à seleção.
