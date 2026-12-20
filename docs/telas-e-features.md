# Telas e features · fase 1 (protótipo pessoal)

Status: especificação. Nenhum código de produção.
Decisões do Rodrigo em 11/12/2026 e 12/12/2026. Itens de 12/12/2026 estão decididos. Termos: ver o glossário em `docs/projeto.md`.

## Base

Nota: KOReader e Kindle são nome técnico interno; não usar em produto nem em comunicação externa.

- Interface da fase 1: KOReader, com plugin Lua, no Kindle Oasis 9 com jailbreak. A UI própria do FlipKin, com os dados do app, é a fase 2.
- Tela: e-Ink, só cinza, sem animação contínua.
- Resolução: 1264 × 1680 px em pé, medida em 11/12/2026 (ver `assets/README.md`).
- Primeira abertura sem pareamento (decidido em 12/12/2026): a tela de pareamento abre primeiro, com a opção "Ler sem conectar". A leitura funciona e a fila guarda tudo até o pareamento.
- Ajuda [?] por tela: fora da regra (decisão do Rodrigo, 12/12/2026). Os textos em pt, en e es continuam.

## Regras de E-Ink (valem para todas as telas)

- Alvos de toque de pelo menos 9 mm.
- Todo rótulo tem texto, nunca só ícone.
- Nomes longos: duas linhas com reticências nas listas; na caixa de detalhe, título inteiro com rolagem por página; nome do aparelho limitado a 20 caracteres.
- Refresco parcial nas viradas comuns e completo periodicamente. Ao abrir um livro pela Biblioteca, o primeiro quadro da leitura recebe um refresco completo para limpar resíduos das capas. No Oasis, o resultado da sincronização manual também recebe um refresco completo para limpar resíduos da interface do Kindle.
- Tamanho mínimo de 28 px para "nome do pet e data" na tela de descanso.
- Contraste alto e só cinza. Sem animação contínua.

## Estados de cada tela

Legenda: vazio, carregando, sem conexão, erro e o que a pessoa vê.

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
- No FlipKin Reader, o grifo local é guardado por livro. A marcação usa a posição do trecho no EPUB e reaparece após reabrir o livro ou alterar a tipografia. Durante a leitura, segure um trecho e solte para selecionar a frase. **+ Frase** acrescenta a próxima, quando a seleção total cabe em 280 caracteres. Use **Grifar** para guardar a seleção ou segure um grifo para removê-lo. A estrela para enviar uma citação segue separadamente.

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

## Hifenização

Em **Texto da leitura → Composição → Hifenização**, selecione **Automática** ou **Desligada**. A opção automática usa o idioma declarado no trecho ou no EPUB, com padrões para português, inglês e espanhol. Depois de confirmar uma mudança, o Reader recalcula as páginas e mantém o trecho em leitura.

## Buscar no livro

Durante a leitura, abra **Ir para → Sumário → Buscar**. Digite uma palavra ou expressão do EPUB. A busca ignora maiúsculas e acentos, apresenta cada ocorrência com o capítulo e o trecho, e só altera a posição ao abrir um resultado. Use **Anterior** e **Próximo** quando houver mais de uma página de resultados.

## Rodapé da leitura

Por padrão, o canto inferior direito mostra a página atual, o total de páginas e a porcentagem do livro, como em **24 / 180 · 13%**. Toque no indicador para alternar entre o progresso do livro, as páginas do capítulo e o tempo restante estimado no capítulo.

## Foco

Durante a leitura, abra **Ir para → Foco** e escolha um alvo local de 10, 20 ou 30 minutos. O rodapé mostra o tempo atual e indica quando o alvo foi atingido. Para sair, toque no rodapé e escolha **Encerrar foco**. O modo também termina ao fechar a sessão de leitura e não altera os dados enviados ao app.

## Alinhamento do texto

Em **Texto da leitura → Página**, escolha o alinhamento **À direita** para encostar as linhas na margem direita, inclusive quando o recuo de parágrafo está ativo. A posição de leitura é preservada ao alternar entre os alinhamentos à esquerda e à direita.

## Abertura dos Controles rápidos

Use **Travar rotação** para manter a orientação atual. Desative a opção para voltar a acompanhar a posição do aparelho. O ajuste também vale em **Leitura e tela**.

Durante a leitura, a alça fica oculta. Toque na margem acima do texto para revelá-la e depois toque na alça para abrir os Controles rápidos. Na primeira leitura, uma dica mostra o caminho. A alça e a dica se recolhem após cinco segundos. Fechar o painel ou virar a página oculta a alça novamente. Na Biblioteca e no Início, ela fica visível.

Ao abrir os Controles rápidos, o FlipKin Reader consulta luz, rede e Bluetooth antes de desenhar o painel. Durante a consulta, a alça continua visível. Um toque fora da área superior cancela a abertura.


## Interface maior

Em **Ajustes → Leitura e tela**, ative **Interface maior**. A Biblioteca passa a mostrar três livros por tela, com linhas que podem ser tocadas de ponta a ponta. O Sumário e as Dobras mostram cinco itens por tela, com letras maiores. As listas de Ajustes também ganham rótulos maiores. O tamanho do texto dos livros e as posições de leitura são preservados.

## Dicionário offline

Durante a leitura, segure uma palavra e toque em **Dicionário**. **Voltar** retorna à mesma seleção. Definições longas ocupam mais de uma tela.

Copie o arquivo do idioma para `dicionarios/` dentro da extensão `flipkin-reader` pelo USB. Use `pt.tsv`, `en.tsv` ou `es.tsv`, conforme o idioma do EPUB. Se o livro não indicar um desses idiomas, o Reader usa o idioma da interface. Cada linha do arquivo UTF-8 tem um verbete, um tabulador e uma definição. Repita o verbete em outra linha para acrescentar uma acepção. A busca preserva os acentos e aceita maiúsculas e minúsculas.

## Coleções e estados locais da Biblioteca

Na Biblioteca, toque em **Organizar**. Os filtros mostram os livros não iniciados, em leitura ou lidos, a partir da posição e da conclusão registradas no Reader.

Para criar uma coleção, toque em **Nova coleção**, dê um nome e marque os livros. Para mudar os livros de uma coleção existente, abra **Organizar** e toque em **Livros** ao lado dela. Desmarcar um título retira o livro da coleção e conserva o EPUB na Biblioteca. As coleções ficam neste aparelho.
