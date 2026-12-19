# FlipKin Reader · revisão de experiência

Proposta de 17 de dezembro de 2026 para a tela de 1264 × 1680 px. A revisão considera as fotos e os relatos de uso, as artes aprovadas, o código do leitor e os scripts de inicialização. Os critérios de aceitação abaixo ainda exigem conferência no aparelho.

## Prévias

- [Controles rápidos na biblioteca e durante a leitura](../assets/previas/revisao-wing/controles-rapidos.png)
- [Primeiro quadro e carregamento](../assets/previas/revisao-wing/inicializacao.png)
- [Três estados de descanso aprovados](../assets/previas/revisao-wing/descanso.png)

## O que deve mudar primeiro

| Prioridade | Atrito observado | Resultado esperado |
| --- | --- | --- |
| 1 · Transições | Aparecem uma assinatura antiga invertida ao ligar, a busca sobre o descanso e uma tela branca após sair. | Cada etapa tem um único responsável pelo desenho. Ao voltar, o usuário vê o mesmo trecho, na orientação correta. |
| 2 · Acesso rápido | A alça aparece depois de um toque e exige outro para abrir. O automático fica longe do brilho. Parte do painel fica vazia na Biblioteca. | Um gesto abre os controles. Luz e rede têm grupos próprios. Ações de leitura aparecem com um livro aberto. |
| 3 · Conexão | A indicação do caminho no FlipKin Reader difere do nome da tela no app. Um código recém-gerado foi recusado. | O usuário identifica onde digitar, até quando o código vale, qual aparelho vai conectar e onde concluir. A recusa precisa de diagnóstico de ponta a ponta. |
| 4 · Continuidade | O rodapé diz “Biblioteca”, mas pode abrir “Início”. A tela de repouso pode perder o título ao abrir um painel sobre o livro. | O rótulo antecipa o destino. Um painel temporário preserva o livro, a posição e o contexto de retorno. |

## Controles rápidos

Abrir com um toque na alça superior visível. Permitir também puxar a partir da borda superior. Fechar com **Fechar**, com a alça ou tocando na área externa. O toque externo termina no painel, sem virar a página por baixo. O toque seguinte já deve funcionar no livro. Preservar os gestos horizontais no corpo da leitura.

| Ordem visual | Conteúdo e comportamento |
| --- | --- |
| Cabeçalho | **Controles rápidos** e **Fechar**. Deixar o livro ou a Biblioteca visível abaixo do painel. |
| Brilho | Luz frontal, valor como “12 / 24”, botões − e + e trilho tocável e arrastável à esquerda. **Brilho automático** ao lado, com o estado visível. Ajustar manualmente com o automático ativo mantém essa preferência e exibe uma explicação curta. |
| Conexão | **Wi-Fi** abre as redes ou os controles para ligar. Mostrar “Desligado”, “Sem rede” ou o nome da rede conectada. **Modo avião** tem chave própria. Enquanto ativo, o Wi-Fi indica “Desative o modo avião”. |
| FlipKin | Exibir **Conectar app** antes do vínculo e **Sincronizar agora** depois. Durante o envio, manter “Sincronizando…” junto de **Cancelar**. Ao concluir, reservar a mesma região para o resultado. |
| Ações | Uma fileira de ações. Na biblioteca, **Conectar app** ou **Sincronizar agora** e **Todos os ajustes**. Durante a leitura, **Texto da leitura** ocupa a coluna central. |

Usar um ícone e um rótulo por ação. A seta indica uma próxima tela, a chave indica uma preferência e o preenchimento momentâneo confirma um toque. Uma ação em curso mantém seu lugar até terminar. Ao consultar o dispositivo, mostrar o último estado conhecido ou “Consultando…” e aplicar a resposta apenas se o painel ainda estiver aberto.

**Leitura em um toque.** Como evolução, uma barra contextual aberta pelo centro da página pode agrupar **Texto** e **Ir para**. Manter o acesso direto pelo número da página. Modo escuro e trava de rotação ficam em **Todos os ajustes → Leitura e tela**.

## Ligar, reiniciar, bloquear e acordar

O quadro anterior à barra usa uma imagem gravada separadamente. A rotina de atualização de carregamento seleciona apenas a marca e o carregamento. A imagem intermediária pode conservar outra versão. A seleção da orientação também pode partir de uma posição salva antes do movimento. Isso explica como as telas podem divergir. A identificação da imagem efetivamente instalada depende da comparação dos arquivos do aparelho.

| Momento | Desenho e regra de transição |
| --- | --- |
| Pedido de reinício | Exibir uma única mensagem “Reiniciando…” em área livre. Entregar o quadro ao sistema antes de iniciar a etapa seguinte. Reservar a região usada por mensagens do sistema. |
| Primeiro quadro | Usar a próxima arte aprovada do FlipKin Reader, acompanhada na [#1995](https://github.com/rodrigo-fontes/flipkin/issues/1995). Corrigir qual versão do quadro é exibida e aplicar a orientação correspondente ao lado dos botões. |
| Carregamento | Depois de definida a orientação, mostrar a assinatura horizontal aprovada, a página em voo e uma única barra comandada pelo progresso real. Concluir a barra e limpar o quadro inteiro ao entrar na leitura. |
| Entrada e retomada | Quando há trecho salvo válido, abrir nele. Caso contrário, abrir a Biblioteca. Dar acesso a **Ler sem conectar** na apresentação do pareamento. A abertura manual respeita o caminho de entrada escolhido. |
| Bloqueio | Capturar a orientação de leitura estável e o livro em uso antes de desenhar. Se o aparelho estiver de lado, conservar o último retrato válido. Aplicar a trava de orientação e descartar eventos de giro durante a suspensão. |
| Despertar | Com rotação livre, ler o sensor novamente. Desenhar a página inteira e alinhar toque e botões com o lado em uso. Evitar que a barra de busca ou um quadro pendente de carregamento apareçam sobre o livro. |
| USB e saída | Ao montar, mostrar **USB conectado** e “Ejete no computador para voltar à leitura”. Na ejeção, recuperar a seleção ou o trecho. Na saída manual, entregar o controle à interface de origem e registrar o resultado da entrega. Preservar o modo de recuperação do aparelho. |

Para validar a atualização, comparar em conjunto as artes de reinício, do quadro intermediário nas duas orientações, da marca, da página em voo e do carregamento. Registrar a versão que iniciou a sessão. Uma sessão em memória pode ter começado antes da troca do executável pelo USB.

## Descanso

As três composições aprovadas formam um conjunto. A leitura continua ativa sob Ajustes, busca de página ou edição de texto. Para definir o estado, considerar o livro realmente aberto e a última posição válida. Um título apenas selecionado na Biblioteca pode ser retomado, mas ainda não está aberto.

| Situação | Composição |
| --- | --- |
| Padrão | Com livro, assinatura horizontal, “Leitura atual”, título, autor, barra de progresso, página e percentual. Na biblioteca, manter título e progresso da última leitura confirmada. Sem posição válida, exibir o livro dormindo com “Em descanso”. |
| Pet ativo, sem livro | Balão “Em descanso”, pet dormindo e nome. Dois painéis mostram progresso geral e os totais de horas, dias e saúde. Mostrar a data da atualização. [Referência](../assets/tela-descanso/proposta-estatisticas.png) |
| Pet ativo, com livro | Balão “Leitura atual”, pet e nome, faixa com título e progresso local. Três cartões mostram horas e dias do livro e saúde do pet. Página e data fecham a composição. [Referência](../assets/tela-descanso/proposta-estatisticas-v2.png) |

Com **Capa no descanso** escolhida e uma capa válida disponível, usar a capa. Se a capa falhar, voltar à composição aplicável. Manter a última arte válida do pet da conta atual e sua data quando faltar rede. Usar “—” para valores ausentes. Mostrar os dados de horas e dias do livro somente quando a chave corresponder à edição aberta. O símbolo “Mistério” identifica uma espécie ou fase ainda sem arte. Reservar as ilustrações mais expressivas para esses momentos de pausa.

## Demais telas e fluxos

| Tela | Decisão de desenho e interação |
| --- | --- |
| Início | Mostrar o último livro com posição válida. A capa e **Continuar leitura** abrem o mesmo trecho. **Ver biblioteca** abre a coleção completa. O detalhe fica fora da contagem das páginas da coleção. |
| Biblioteca | Manter seis livros por tela em três colunas. Usar duas linhas para o título e uma para o autor. Exibir as capas do cache de imediato e preencher apenas as que faltam. Botões físicos e setas têm o mesmo comportamento nos limites. Reservar **Sair do Reader** ao modo manual, longe de **Anterior**. |
| Busca | **Buscar por título ou autor** abre o teclado. Mostrar o termo, a quantidade de resultados e **Limpar busca**. Limpar restaura a página anterior. Distinguir “Biblioteca vazia” de “Nenhum resultado”. No primeiro caso, explicar como transferir um EPUB por USB. |
| Leitura | Texto do livro em primeiro plano. Rodapé com **Início** quando leva ao detalhe, **Biblioteca** quando leva à grade, número da página com **Ir para**, capítulo e percentual. Reservar espaço próprio ao relógio e ao aviso “Toque bloqueado até despertar”. |
| Ir para | Escolha entre **Página** e **Porcentagem** acima do teclado numérico. Mostrar o intervalo válido antes da digitação e a vírgula decimal em português. **Cancelar** retorna ao trecho original. Ao confirmar, aplicar a âncora e conferir que o mesmo percentual aparece no descanso. |
| Texto da leitura | Manter o texto real visível acima das opções. Abas curtas **Fonte**, **Tamanho**, **Página** e **Composição**. Agrupar espessura com tamanho. **Concluir** aplica e volta à mesma frase. **Cancelar** descarta as mudanças. **Restaurar padrão** atualiza a amostra antes da confirmação. |
| Todos os ajustes | Ordem proposta **Leitura e tela**, **Iluminação**, **Conexão**, **Sincronização**, **Idioma**, **Sobre o Reader**. Cada linha mostra o valor atual mais útil. **Voltar** sobe um nível. Preservar a origem da navegação ao fechar. |
| Leitura e tela | Agrupar modo escuro, refresco, botões físicos, orientação, relógio e capa de descanso. **Bloquear toque até despertar** é uma ação temporária disponível durante a leitura. Manter botões físicos operantes. |
| Redes e senha | Primeiro a rede conectada, depois as salvas e as demais. **Buscar novamente** mantém o usuário na lista. Exibir o nome da rede ao pedir senha, permitir revelar e ocultar, preservar a digitação em caso de erro. Mostrar **Desconectar** como ação explícita. |
| Idioma | Mostrar Português, English e Español com a seleção atual. Aplicar a troca ao painel, à Biblioteca, às mensagens, ao USB e ao descanso. Conferir os rótulos mais longos em cada idioma. |
| Pareamento | No Reader, instruir “No FlipKin, abra Ajustes → Parear FlipKin Reader (eReader)”. Duas séries de quatro caracteres, “Válido até HH:MM” e **Verificar conexão**. No app, oito posições e hífen central, aceitando colagem. Exibir o nome do aparelho para confirmação. Gerar novo código só por ação da pessoa. |
| Sincronização | Mostrar o vínculo, os registros pendentes, o último envio confirmado e o controle de envio automático. Explicar que **Sincronizar agora** também busca o progresso do app. Quando houver recuo pendente, preservar a posição local e indicar “Escolha a posição no app”. |
| Sobre o Reader | Bateria, saúde quando disponível, espaço livre, versão e **Reiniciar** com confirmação. Se faltar espaço para salvar, avisar perto da ação afetada e oferecer caminho para liberar espaço por USB. Preservar a posição em memória até poder gravar. |

## Linguagem visual e validação

Usar o livro em pixel art como personagem nas pausas e nos estados vazios. Ele pode dormir no descanso e abrir as páginas ao receber o primeiro livro. Na leitura, reservar o centro ao texto. A assinatura horizontal identifica a abertura. Ícones monocromáticos em grade de 24 × 24, contraste alto, cantos em degraus nos painéis do pet e divisórias leves nas listas. Inter para comandos, Silkscreen para rótulos curtos e a fonte escolhida pela pessoa para o EPUB.

Dimensionar os alvos pelo toque real de pelo menos 9 mm. Conferir especialmente lupa e engrenagem, hoje com caixa de 96 × 78 px, e abas de texto com 91 px de altura na versão analisada. Preservar 28 px mínimos para nome do pet e data. Atualizar apenas a área alterada ao digitar, ajustar brilho ou carregar uma capa. Usar refresco completo nas transições de orientação e de energia.

| Prova no aparelho | Critério de aprovação |
| --- | --- |
| Ligar e reiniciar com botões à esquerda e à direita. Trocar de mão durante a primeira etapa. | A arte aprovada do início aparece na orientação correta. A assinatura aparece uma vez por quadro, na orientação certa, com a barra livre de sobreposição. |
| Abrir e fechar controles na Biblioteca e na leitura. Alterar brilho, voltar ao livro e virar a página. | A primeira interação abre o painel. O toque de fechar termina nele. O comando seguinte responde de primeira. |
| Bloquear em leitura e com o painel aberto. Girar durante o bloqueio, acordar e testar os dois botões. Repetir com trava ativa. | O mesmo livro e progresso aparecem nos dois bloqueios. A leitura retorna ao trecho salvo. A orientação e a direção dos botões respeitam a preferência. |
| Percorrer os três estados de descanso com e sem rede. Trocar o livro antes da próxima sincronização. | Arte e dados correspondem à conta e ao livro corretos. A data indica a última atualização. Os números do livro anterior ficam fora da nova tela. |
| Parear no mesmo ambiente, conferir, confirmar no app e verificar no Reader. Repetir com expiração e Wi-Fi desligado. | O código novo localiza o aparelho. Cada falha indica uma ação possível. A fila local sobrevive à tentativa. Registrar ambiente, horário e etapa, preservando o sigilo do código e das credenciais. |
| Ejetar o USB com um livro aberto. Repetir após renomear ou remover o arquivo. Sair pelo modo manual. | Recuperar o mesmo trecho se o EPUB existir. Se removido, informar na Biblioteca. Na saída, a tela de destino responde e o espaço livre fica registrado para diagnóstico. |

### Referências da revisão

O comportamento observado está distribuído entre os [controles rápidos](../leitor/ajustes_rapidos.go), a [navegação](../leitor/main.go), a [Biblioteca](../leitor/tela_estante.go), o [pareamento](../leitor/tela_pareamento.go), o [descanso com pet](../leitor/tela_descanso_pet.go) e as [transições de energia e USB](../leitor/oasis_linux.go). As decisões anteriores de produto estão em [Telas e features](telas-e-features.md) e [Arquitetura](arquitetura.md).
