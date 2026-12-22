# FlipKin Reader · revisão de experiência, versão 2

Versão de 18 de dezembro de 2026 para a tela de 1264 × 1680 px do Kindle Oasis. Substitui a proposta de 17/12 (no worktree `codex/1885-reader-oasis`). Parte da auditoria de 18/12 ([revisao-atual.md](revisao-atual.md)) e traz o novo desenho das telas.

Os desenhos são prévias HTML renderizadas no computador. As descrições vêm do código e da auditoria. As provas físicas realizadas estão registradas junto às mudanças correspondentes. Os demais critérios de aceitação ainda exigem conferência em e-ink.

A assinatura e os textos usam FlipKin Reader. Os formatos de dados, o contrato da API e os caminhos de manutenção usados por versões instaladas preservam a compatibilidade.

## Ajuste aprovado após a revisão v2

Na leitura, o rodapé de uma linha começa em y 1560, 72 px abaixo da referência v2. O destino permanece à esquerda. Tocar no progresso alterna entre tempo restante no capítulo, progresso no livro e páginas do capítulo. Os três pontos abrem **Ir para**. As áreas de toque do rodapé têm 120 px de altura.

Na prova física de 18/12/2026, o Kindle Oasis abriu o Reader por **Abrir FlipKin Reader**, na primeira tela do KUAL. Na página de leitura, o indicador alternou entre tempo no capítulo, progresso no livro e páginas do capítulo sem virar a página. Tocar nos três pontos abriu **Ir para**.

## Prévias

- [Folha de contato com as 29 telas](desenho/index.html), miniaturas a 25%, com link para cada tela cheia.
- Cada tela tem um HTML de 1264 × 1680 px em `desenho/` e um PNG em `desenho/png/`.
- Nomes, datas, redes, conta e o código `ABCD 1234` são fictícios. O pet é uma arte de exemplo do repositório.
- A tela [02](desenho/02-leitura-zonas-de-toque.html) é uma anotação das zonas de toque, não uma tela do aparelho.

## O que mudou desde 17/12 e o que segue aberto

Resumo da auditoria, que inventariou 43 telas e estados e avaliou 54 propostas do documento base: 22 implementadas, 19 parciais, 6 não implementadas, 5 divergentes, 2 sem como avaliar pelo código.

| Tema | Situação em 18/12 | O que esta versão faz |
| --- | --- | --- |
| Nome do produto | A marca FlipKin Reader foi aplicada aos textos e às artes. Foi a principal mudança visível. | Registra a regra de nomes no glossário. |
| Prioridade 1 · Transições | Laço de energia e USB retrabalhado. Sem como confirmar sem o aparelho. | Uma posição, um tamanho e um tom para a assinatura em todos os quadros. |
| Prioridade 2 · Acesso rápido | Aberta. A alça nasce oculta, pede dois toques e some em 5 s. Fechar tocando fora descarta o toque seguinte. | Alça sempre visível, um toque, painel com puxador próprio para fechar. |
| Prioridade 3 · Conexão | Parcial. Código em corpo 52, validade sem hora, três verbos para o mesmo ato. | Código em células de corpo 104, "Válido até HH:MM", um verbo só. |
| Prioridade 4 · Continuidade | Aberta. O rodapé diz "Biblioteca" e abre "Início". | O rótulo do rodapé passa a ser o destino real. |
| Achados novos P1 | Leitura sem sinal de que há controles (N1). Biblioteca vazia sem caminho (N2). | Telas [01](desenho/01-leitura.html) e [09](desenho/09-biblioteca-vazia-es.html). |
| Alvos abaixo de 9 mm | Lupa, engrenagem, abas de texto, teclas do Wi-Fi e outros dez alvos. | Tabela de alvos com os tamanhos novos. Nenhum abaixo de 106 px. |
| Nomes de lugares | "Todos os ajustes" abre "Configurações". "Conexão" abre "Conectividade". | Um nome por lugar: Ajustes e Conexão. |
| Provas no aparelho | Sem registro de execução. | Lista de provas atualizada no fim deste documento. |

Continua valendo do documento base, sem mudança: brilho com "12 / 24", − e +, trilho e automático ao lado; mostrar o último estado conhecido e aplicar a resposta só com o painel aberto; abrir no trecho salvo; regras de bloqueio e despertar; as três composições de descanso; seis livros por tela na Biblioteca; atualização parcial ao digitar e ao ajustar o brilho.

## Decisões de desenho

### Glossário

| Conceito | Português | English | Español | Regra |
| --- | --- | --- | --- | --- |
| O programa no aparelho | FlipKin Reader | FlipKin Reader | FlipKin Reader | Único nome de produto nas telas. |
| O app do celular e a conta | app FlipKin, conta FlipKin | FlipKin app, FlipKin account | app FlipKin, cuenta FlipKin | "FlipKin" sozinho nunca designa o aparelho. |
| O equipamento | aparelho | device | dispositivo | Substantivo genérico. Não usar "Kindle". |
| Ligar aparelho e app | Parear, Pareado com, Não pareado, Desparear | Pair, Paired with, Not paired, Unpair | Emparejar, Emparejado con, Sin emparejar, Desemparejar | Um verbo por idioma em botão, título, estado e instrução. Em espanhol, "Vincular" fica reservado para ligar o livro à edição do app (`app.vinculos_wing.vincular`). Decidido em 18/12. |
| Rede | Conectar, Conectada, Desconectar | Connect, Connected, Disconnect | Conectar, Conectada, Desconectar | "Conectar" fica reservado a Wi-Fi e USB. |
| Troca de dados | Sincronizar | Sync | Sincronizar | Nunca como sinônimo de parear. |
| Tela de preferências | Ajustes | Settings | Ajustes | Substitui "Todos os ajustes" e "Configurações". |
| Rede e modo avião | Conexão | Connection | Conexión | Substitui "Conectividade". |
| Painel superior | Controles rápidos | Quick controls | Controles rápidos | — |
| Último livro | Início | Home | Inicio | — |
| Grade de livros | Biblioteca | Library | Biblioteca | A paginação da grade é "Tela N de M" (Screen, Pantalla), nunca "Página". |

**Por que "Parear".** A instrução atual do aparelho manda escolher "Parear FlipKin Reader" no app (`leitor/tela_pareamento.go:38`). Manter o verbo do menu do app evita mudar o app, e separa o ato de "Conectar", que fica só para rede. O rótulo real do menu no app não foi conferido. Se for outro, vale o do app e o glossário muda junto. O botão final no app deveria dizer "Parear", não "Conectar".


### Escala tipográfica

Só corpos que o código já carrega em `newTypography` (`leitor/tela.go:92`), mais um corpo novo de Silkscreen.

| Papel | Fonte e corpo | Entrelinha | Onde |
| --- | --- | --- | --- |
| Código de pareamento | Inter Bold 104 | 120 | Células do código. |
| Título de arte | Inter Bold 77 | 92 | "USB conectado". |
| Título de tela e de estado | Inter Bold 52 | 64 | "Controles rápidos", nome da conta, nome do pet. |
| Ação | Inter SemiBold 45 | 56 | Botões principais, teclas, texto digitado. |
| Corpo | Inter Regular 38 | 48 | Instruções e valores. |
| Rótulo | Inter SemiBold 36 | 44 | Títulos de linha, rodapé, botões secundários. |
| Detalhe | Inter Regular 32 | 42 | Estado, valor atual, ajuda. Menor corpo de texto corrido. |
| Rótulo pixelado | Silkscreen 35 | 40 | Rótulos dos cartões do pet. |
| Rótulo de grupo | Silkscreen 28 (novo) | 32 | LUZ, CONEXÃO, AÇÕES, SALVAS, LENDO. Menor corpo do sistema. |
| Leitura | Fonte do EPUB, corpo da pessoa | — | Página do livro. |

Texto que a pessoa precisa ler para agir nunca usa cinza abaixo do nível 4.

### Grade e espaçamentos

| Item | Valor |
| --- | --- |
| Margem externa da interface | 64 px (hoje 94). Área útil de 1136 px, de x 64 a 1200. |
| Unidade | 8 px. Intervalos de 8, 16, 24 e 32. |
| Cabeçalho | Marca de 449 × 56 em y 88. Título à direita em Rótulo. Fio em y 184. |
| Rodapé | Fio em y 1488. Faixa de ação de y 1504 a 1624, com 120 px de altura. |
| Botão de tela cheia | 1136 × 120. |
| Linha de lista | 152 px em Ajustes, 128 em redes, 120 na conta. |
| Margem do texto do livro | Continua sendo a preferência da pessoa (aba Página). O desenho usa 94. |

A margem de 64 px existe para caber um teclado de dez teclas de 106 px. Aplicá-la a todas as telas dá uma grade só.

Exceção declarada à margem: a alça dos controles (y 24 a 64) e o relógio da leitura ficam acima da margem superior, porque marcam a borda de onde o painel desce.

### Tons de cinza

Cinco níveis dos dezesseis. Os três primeiros já existem em `leitor/tela.go:44-47`.

| Nível (0 a 15) | Valor | Uso |
| --- | --- | --- |
| 1 | `#111` | Tinta: texto, bordas de alvos, preenchimento do botão principal. |
| 4 | `#444` | Texto secundário e legendas. Limite mínimo para texto. |
| 9 | `#999` | Fios, contorno de áreas não tocáveis, trilho vazio, alvo desabilitado. Nunca em texto. |
| 13 | `#DDD` | Só em imagens e capas. A interface não usa. |
| 15 | `#FFF` | Fundo. |

Sem degradês, sem transparência, sem sombras suaves. A única sombra é a dura, deslocada 12 px, dos painéis do pet.

### Componentes

| Componente | Regra |
| --- | --- |
| Botão principal | Preenchido em tinta, texto branco. No máximo um por tela. |
| Botão secundário | Contorno de 3 px em tinta, canto de 8 px. |
| Alvo desabilitado | Contorno e ícone em nível 9, rótulo em nível 4. |
| Chave | Caixa de 104 × 56. Ligada: caixa em tinta com o pino branco à direita. Desligada: caixa branca com o pino em tinta à esquerda. O estado também aparece em texto. Resolve N19. |
| Seta | Só em quem abre outra tela. Ação imediata não tem seta. |
| Ícone | Grade de 24 × 24, traço de 2. Desenhado em 48 ou 56 px. Um ícone por função: elo para parear, setas em ciclo para sincronizar. Resolve N26. |
| Área que não é alvo | Contorno de 2 px em nível 9. Borda em tinta significa "tocável". |
| Painel do pet | Cantos em degraus de 8 px, borda de 6 px, sombra dura de 12 px. Só nas telas de descanso. |
| Seleção | Inversão em abas e opções de idioma. |

### Alvos de toque

9 mm são 106 px a 300 ppi. O padrão novo é 120 px de altura.

| Alvo | Antes (px) | Agora (px) |
| --- | --- | --- |
| Lupa e engrenagem | 96 × 78 | 120 × 120 cada, 8 entre elas |
| Alça dos controles | 104 × 46 visível por 5 s, zona de 504 × 144 | 120 × 40 sempre visível, zona de 1264 × 144 |
| Puxador de fechar o painel | não desenhado | 120 × 44 visível, zona de 504 × 106 |
| Fechar | ≈ 224 × 104 | 220 × 120 |
| − e + da luz | 110 × 100 | 120 × 120 |
| Brilho automático | cartão sem chave | 416 × 196 |
| Wi-Fi e Modo avião | cartões de ≈ 522 × 128 | 560 × 140 |
| Ações do painel | ≈ 340 × 130, rótulo em 2 linhas | 368 × 120 na leitura, 560 × 120 na Biblioteca |
| Detalhes do resultado | não existe | 190 × 106 |
| Início (Biblioteca) | 294 × 82 | 300 × 106 |
| Limpar busca | 275 × 87, sem moldura | 380 × 106 |
| Livro na grade | ≈ 336 × 526 | 360 × 556 |
| Anterior e Próximo | 295 × 103 | 320 × 120 |
| Destino no rodapé da leitura | 380 × 116 | 380 × 120 |
| Ir para | 288 × 105 | 288 × 120 |
| Virar página | duas faixas de 253 | 420 para voltar, 840 para avançar |
| Abas de Texto da leitura | 257 × 91 | 278 × 112 |
| Restaurar padrão | texto solto | 440 × 106 |
| A−, A+, − e + do texto | ≈ 257 × 108 | 280 × 120 |
| Cancelar e Concluir (texto) | 273 × 101 e 312 × 101 | 360 × 120 e 440 × 120 |
| Teclas de letra, número e símbolo | 100 × 97 no Wi-Fi (82 × 97 na 4ª linha), 102 × 110 na busca | 106 × 112 em todas |
| Maiúsculas e apagar | ≈ 165 × 100 e 191 × 100 | 165 × 112 |
| Troca de modo e espaço | ≈ 165 × 100 e 510 × 100 | 280 × 112 e 848 × 112 |
| Olho da senha | 98 × 88 | 120 × 120 |
| Cancelar da busca | 230 × 83 | virou "← Biblioteca" no rodapé, 120 de altura |
| Linha de Ajustes | 1076 × 152 | 1136 × 152 |
| Linha de rede | ≈ 1076 × 110 | 1136 × 128 |
| Buscar novamente, setas da lista | ≈ 1076 × 100, 295 × 103 | 520 × 120, 150 × 120 |
| Desparear (hoje "Desconectar conta") | ≈ 1076 × 110 | 360 × 120, no rodapé |

Os valores de "antes" vêm da tabela da auditoria. Os marcados com ≈ não estão nela: são estimativas tiradas dos quadros renderizados e servem só de ordem de grandeza.

## Telas redesenhadas

Cada item diz o que muda e por quê. As mudanças de código estão na tabela da seção seguinte.

### Leitura

- [01 · Leitura](desenho/01-leitura.html). A alça fica sempre visível no topo, discreta, só contorno. Um toque em qualquer ponto da faixa superior abre os controles. O rodapé mostra o destino real: **Início** quando leva ao último livro, **Biblioteca** quando leva à grade. O capítulo e o percentual passam a duas linhas para caber "Capítulo 12 de 24" nos três idiomas. Resolve N1 e a prioridade 4.
- [02 · Zonas de toque](desenho/02-leitura-zonas-de-toque.html). O terço esquerdo volta, o restante avança, a faixa de cima abre os controles. Nenhuma região fica sem resposta. Resolve N7. A barra contextual pelo centro, sugerida no documento base, fica descartada: o centro passa a virar página.
- [03 · Toque bloqueado](desenho/03-leitura-toque-bloqueado.html). Como os botões do rodapé não respondem nesse estado, o rodapé inteiro vira o aviso: cadeado, "Toque bloqueado" e como liberar. A alça some. Resolve N8.

### Controles rápidos

- [04 · Na leitura](desenho/04-controles-leitura.html). Três grupos com rótulo: LUZ, CONEXÃO, AÇÕES (N27). Chaves desenhadas em Brilho automático e Modo avião (N19). O Wi-Fi mostra o nome da rede. Ações com uma palavra: **Sincronizar**, **Texto**, **Ajustes** (N28). Abaixo das ações, três linhas reservadas para o estado e o resultado da sincronização (N3, N4). O painel termina em y 960. As linhas do livro que ficariam cortadas não são desenhadas (N20).
- **Fechar.** Três caminhos visíveis: o botão **Fechar**, o puxador preto pendurado na borda de baixo do painel, ou um toque fora. A zona do topo deixa de fechar o painel (N25). Depois de fechar por qualquer caminho, a alça volta ao repouso e o toque seguinte já age no livro.
- [05 · Sincronizando](desenho/05-controles-leitura-sincronizando.html). O botão vira **Cancelar** no mesmo lugar. O andamento aparece na área de resultado.
- [06 · Resultado longo, em inglês](desenho/06-controles-leitura-resultado-en.html). O resultado ocupa até três linhas. Quando o texto original tem mais de duas frases, aparece **Detalhes**, que abre a Conta FlipKin com o texto inteiro. O nome longo de rede é cortado com reticências.
- [07 · Na Biblioteca, em espanhol](desenho/07-controles-biblioteca-es.html). Duas ações largas. Sem pareamento, a primeira é **Parear** (Emparejar), com seta. Com o modo avião ligado, o Wi-Fi diz o que fazer: "Desative o modo avião". Na Biblioteca o painel cobre parte da segunda fileira; uma faixa branca de 56 px separa o puxador das capas.

### Biblioteca e Início

- [08 · Biblioteca](desenho/08-biblioteca.html). Lupa e engrenagem com 120 × 120. Uma faixa de contexto de 106 px sob o cabeçalho recebe **Início** e a contagem de livros (N16). Cada livro mostra o estado abaixo da capa: barra e percentual, "Novo" ou "Lido". A etiqueta LENDO aparece na capa do livro aberto (N15). Livros sem imagem usam uma capa tipográfica com título e autor. Quando o EPUB traz uma capa, o título e o autor aparecem abaixo dela. Um toque abre o livro. **Sair do FlipKin Reader** sai desta tela e vai para Sobre o aparelho, só no modo manual, longe de **Anterior**.
- [09 · Biblioteca vazia, em espanhol](desenho/09-biblioteca-vazia-es.html). O livro em pixel art, o título e três passos numerados para copiar EPUBs por USB, com a pasta escrita por extenso (N2).
- [10 · Resultado da busca](desenho/10-biblioteca-busca-resultado.html). A faixa de contexto mostra o termo, a quantidade de resultados e **Limpar busca** com moldura. Sem resultado, a mesma faixa e a frase "Nenhum livro com esse termo" no lugar da grade.
- [11 · Início](desenho/11-inicio.html). **Continuar leitura** é o botão principal. **Ver biblioteca** ganha moldura e seta (N17). O progresso vira "Página 2 de 4 · 26%" com barra (N29).

### Pareamento e conta

- [12 · Parear com o app, código válido](desenho/12-pareamento-codigo.html). Três passos numerados. O código fica em oito células de 112 × 152 com Inter Bold 104, em dois blocos (N9). As células dão o alinhamento de uma fonte monoespaçada sem carregar fonte nova. "Válido até 14:35" com relógio (N10). Um cartão diz com que nome o aparelho aparece no app. O botão principal é **Verificar pareamento**. **Cancelar** volta à leitura: ninguém é obrigado a parear.
- [13 · Código expirado, em espanhol](desenho/13-pareamento-expirado-es.html). As células ficam vazias e em cinza, o aviso diz a hora em que expirou, e o botão principal passa a **Gerar novo código**. O código vencido não fica na tela.
- [14 · Conta FlipKin, pareado](desenho/14-conta-pareada.html). O estado é o título: "Pareado com Leitora Exemplo" (N31). As linhas mostram última sincronização, livros sincronizados, registros aguardando envio e o envio automático. O resultado da última sincronização tem área própria de três linhas (N3). Sob **Sincronizar agora**, uma frase explica que ele também busca o progresso do app. **Desparear** vai para o rodapé, longe do botão principal.
- [15 · Conta FlipKin, não pareado, em inglês](desenho/15-conta-nao-pareada-en.html). "Not paired" como título, uma frase com o benefício e a garantia de que dá para ler sem parear, e o botão **Pair with app**.

### Ajustes, Wi-Fi e teclado

- [16 · Ajustes](desenho/16-ajustes.html). Título **Ajustes**, igual ao botão que abre a tela (N12). Ordem do documento base: Leitura e tela, Iluminação, Conexão, Conta FlipKin, Idioma, Sobre o aparelho. Cada linha mostra o valor atual no lugar da descrição fixa (N24). O rodapé continua dizendo o destino: "Leitura atual" ou "Biblioteca".
- [17 · Senha do Wi-Fi, letras](desenho/17-teclado-wifi-letras.html) e [18 · símbolos e erro](desenho/18-teclado-wifi-simbolos-erro.html). Um teclado único de dez colunas, teclas de 106 × 112 (N6). A tecla de maiúsculas é uma seta que fica preenchida quando ativa, e as próprias teclas mudam de caixa. A troca de modo se chama `#+=` e `abc` (N5). Os números ficam na primeira linha do modo de letras. Os 32 símbolos ficam em uma página só. O olho tem 120 × 120. O erro aparece logo abaixo do campo, com a digitação preservada. O título da tela passa a "Entrar na rede".
- [19 · Busca](desenho/19-teclado-busca.html). Mesmo teclado. **Cancelar** vira o rodapé "← Biblioteca".
- [20 · Redes Wi-Fi](desenho/20-redes-wifi.html). Três grupos: CONECTADA, SALVAS, OUTRAS REDES. Cada linha tem barras de sinal e cadeado quando a rede pede senha. A rede conectada tem um visto e não tem seta. A rede de segurança não suportada fica em cinza, sem seta, com o motivo escrito (N23).

### Texto da leitura

- [21 · Aba Tamanho](desenho/21-texto-da-leitura.html). Abas de 278 × 112 com uma palavra: **Fonte**, **Tamanho**, **Página**, **Composição**. "Intensidade" passa a **Espessura**. **Restaurar padrão** vira botão com ícone, e uma linha explica que Cancelar desfaz tudo (N18). **Concluir** é o botão principal. O painel não corta linha do livro (N20).

### USB, abertura e reinício

- [22 · USB conectado](desenho/22-usb.html) e [23 · em espanhol](desenho/23-usb-es.html) registram a proposta v2. Após a prova no Kindle, foi escolhida a ilustração anterior do cabo em traço suave, com textos em português, inglês e espanhol (N14).
- [24 · Primeiro quadro](desenho/24-primeiro-quadro.html), [25 · Carregamento](desenho/25-carregamento.html), [26 · Reiniciando](desenho/26-reiniciando.html). A assinatura fica sempre no mesmo lugar: 642 × 80, centrada, topo em y 420, em tinta (N22). O carregamento acrescenta a página em voo na versão pixelada. A arte não traz barra desenhada (N21). O reinício acrescenta uma frase só, abaixo da assinatura.

### Descanso com pet e modo escuro

- [27 · Com livro, sem estatísticas](desenho/27-descanso-pet-sem-dados.html). No lugar de três cartões com "—", um painel só, com uma frase. Com dados parciais, desenhar apenas os cartões que têm valor, alargados para ocupar a linha (N34).
- [28 · Sem livro](desenho/28-descanso-pet-sem-livro.html). Os dois painéis viram um: progresso geral em cima, horas, dias e saúde embaixo. Sem área vazia.
- [29 · Modo escuro](desenho/29-modo-escuro-biblioteca.html). A interface e o texto invertem. Capas e artes do pet ficam em positivo, com um contorno claro (N13). Descanso, abertura, reinício e USB nunca invertem.

O desenho base do descanso continua aprovado. Só os casos vazios mudam.

## Mudanças de código por tela

Tipo: **D** só desenho (coordenadas, tamanhos, textos), **C** comportamento, **N** dado que a tela ainda não recebe. Toda linha C ou N é uma proposta que exige mudança no código. Arquivos relativos a `leitor/`, salvo indicação.

| Tela | Mudança | Tipo | Onde |
| --- | --- | --- | --- |
| Todas | Margem de interface de 64 px, rodapé em 1488, botões de 120. | D | `tela.go:26-48` (`margin`, `footerTop`, `pageBack`, `pageNext`, `footerArea`) |
| Todas | Novo corpo Silkscreen 28 para rótulos de grupo. | D | `tela.go:92` `newTypography` |
| Todas | Botão principal preenchido. | D | `tela.go:698` `centeredButton`, `tela.go:631` `buttonPalette.paint` |
| Leitura | Alça sempre desenhada. Fim do temporizador de 5 s. | C | `ajustes_rapidos.go:37`, `:213` `paintQuickHandle`, `:258` `expireQuickHandle` |
| Leitura | Um toque na faixa superior abre o painel. A zona passa a 1264 × 144. | C | `ajustes_rapidos.go:40`, `:269` `touchQuickHandle`; `main.go:805-808`; teste em `ajustes_rapidos_test.go:33-35` |
| Leitura | Terço esquerdo volta, o restante avança. | C | `main.go:815-818` |
| Leitura | Rótulo do rodapé conforme o destino. | C | `main.go:401`, `:732`; `tela.go:664` `footer` |
| Leitura | Capítulo e percentual em duas linhas. | D | `tela.go:598-613`, `:709` `paintPageStatus` |
| Toque bloqueado | Rodapé substituído pelo aviso. Texto novo de estado. | D | `main.go:559-561`; `tela_texto_leitura.go:31` |
| Controles rápidos | Novo arranjo, rótulos de grupo, chaves, rótulos curtos. | D | `ajustes_rapidos.go:42-49`, `:446` `quickActions`, `:466` `quickCanvas`, `:539` `paintQuickTile` |
| Controles rápidos | Puxador na borda de baixo. A zona do topo não fecha o painel aberto. | C | `ajustes_rapidos.go:213`, `:579` `touchQuick`, `:586-587` |
| Controles rápidos | Fechar por toque externo não reexibe a alça temporária. | C | `ajustes_rapidos.go:279` `collapseQuick`; `main.go:807-808` |
| Controles rápidos | Não desenhar linhas do livro cortadas pela borda do painel. | C | `ajustes_rapidos.go:466`; `tela.go:580` `paintPage` |
| Controles rápidos | Nome da rede conectada no cartão do Wi-Fi. | N | `rede_aparelho.go:121` `wifiLabel` |
| Controles rápidos | "Desative o modo avião" no Wi-Fi. | D | texto `wifiInAirplane` em `tela.go:80` |
| Controles rápidos | Área de resultado de 3 linhas e botão Detalhes. | C | `ajustes_rapidos.go:54-58`, `:502-521`; `tela.go:793` `clippedLines` |
| Biblioteca | Cabeçalho com alvos de 120, faixa de contexto, slots de 360 × 556. | D | `tela_estante.go:37-48`, `:66` `paintShelf` |
| Biblioteca | Estado por livro. O percentual já existe em `shelfBook.progress`. | D | `tela_estante.go:161-175` |
| Biblioteca | Contagem de livros e de resultados. | D | `tela_estante.go:107-120` |
| Biblioteca | Estado vazio com arte e passos, nos três idiomas. | D | `tela_estante.go:116-117`; arte já embutida em `tela.go:52` |
| Biblioteca | "Sair do FlipKin Reader" vai para Sobre o aparelho. | C | `tela_estante.go:92-94`; `configuracoes.go:173-192` |
| Início | Botão secundário com moldura, frase curta, barra. | D | `tela_estante.go:139` `paintShelfPanel`, `:150-152`; texto `shelfPosition` |
| Pareamento | Células, passos, textos e botões novos. | D | `tela_pareamento.go:34` `pairCanvas` |
| Pareamento | "Válido até HH:MM" a partir de `pairingForm.expires`. | D | `tela_pareamento.go:22`, `:44` |
| Pareamento | Nome do aparelho na tela. O nome já é enviado no pedido. | N | `api_aparelho.go:188`; `tela_pareamento.go:34` |
| Pareamento | Estado expirado redesenha sozinho ao vencer, sem esperar o toque. | C | `tela_pareamento.go:81-85` |
| Conta | Estado como título, linhas novas, Desparear no rodapé. | D | `conta_aparelho.go:162` `accountCanvas`, `:187-222` |
| Conta | Quantidade de registros aguardando envio. | N | `fila_offline.go:119` `readOfflineQueue` |
| Conta | Guardar e mostrar o texto completo do último resultado. | N | `configuracoes.go:503-510` |
| Ajustes | Título, ordem, valor atual por linha. | D e N | `configuracoes.go:59-69`, `:211-227` |
| Teclado | Uma função de teclado para Wi-Fi e busca, com as medidas novas. | D | `redes_wifi_cadastro.go:82-98`, `:186-198`, `:285-290`; `tela_busca_estante.go:12-30` |
| Busca | Ignorar acentos e maiúsculas. Não conferi como a busca compara hoje. | C | `tela_estante.go:262-264` e a função de filtro |
| Redes Wi-Fi | Grupos, cadeado, linha sem seta para rede não suportada. A segurança já existe em `wifiNetwork.security`. | D | `redes_wifi.go:54` `wifiNetworksCanvas`, `:60-70`, `:229-244` |
| Redes Wi-Fi | Ordem conectada, salvas, demais. | C | `redes_wifi_linux.go:110-113` |
| Redes Wi-Fi | Força do sinal. `wifiNetwork` não guarda esse dado. Se a varredura não o fornecer, manter o ícone de Wi-Fi atual. | N | `redes_wifi.go:11-15`; `redes_wifi_lipc.go` |
| Texto da leitura | Abas, botões e rótulos novos. | D | `tela_texto_leitura.go:48-59`, `:74` `typographyCanvas`, `:80` |
| USB | Ilustração original do cabo com textos renderizados pelo Reader nos três idiomas. | C | `leitor/tela_usb.go` |
| Abertura e reinício | Artes regeradas com a assinatura na posição única e sem barra. | D | `kindle/extensions/flipkin-tela/arte-boot-wing.sh`, `abertura.png`, `wing/*.png`, `*.raw.gz` |
| Reinício | Frase única abaixo da assinatura, sem o cabeçalho de Ajustes. | D | `configuracoes.go:204-206` |
| Descanso com pet | Painel único nos casos sem dado. Cartões só com valor. | D | `tela_descanso_pet.go:57` `paintPetRest`, `:147-174` |
| Modo escuro | Guardar os retângulos de imagem e devolvê-los ao positivo depois de inverter. Não inverter descanso, abertura e USB. | C | `tela_controles_leitura.go:60` `displayFrame`; `oasis_linux.go:616` |

## Microtextos novos

A versão mais longa de cada um aparece em pelo menos uma tela desenhada.

| Onde | Português | English | Español |
| --- | --- | --- | --- |
| Ações do painel | Sincronizar · Texto · Ajustes · Parear · Cancelar | Sync · Text · Settings · Pair · Cancel | Sincronizar · Texto · Ajustes · Emparejar · Cancelar |
| Wi-Fi no modo avião | Desative o modo avião | Turn off airplane mode | Desactiva el modo avión |
| Toque bloqueado | Toque bloqueado. Bloqueie e acorde o aparelho para liberar. | Touch locked. Sleep and wake the device to unlock. | Toque bloqueado. Bloquea y despierta el dispositivo para liberarlo. |
| Rodapé da leitura | Capítulo 1 de 2 / 26% do livro | Chapter 1 of 2 / 26% of book | Capítulo 1 de 2 / 26% del libro |
| Estado do livro | Lendo · Novo · Lido | Reading · New · Read | Leyendo · Nuevo · Leído |
| Paginação da grade | Tela 1 de 2 | Screen 1 of 2 | Pantalla 1 de 2 |
| Biblioteca vazia | Nenhum livro ainda | No books yet | Aún no hay libros |
| Passo 1 | Conecte o aparelho ao computador pelo cabo USB. | Connect the device to a computer with the USB cable. | Conecta el dispositivo al ordenador con el cable USB. |
| Passo 2 | Copie arquivos EPUB para a pasta livros. | Copy EPUB files to the livros folder. | Copia archivos EPUB en la carpeta livros. |
| Passo 3 | Ejete o aparelho no computador. Os livros aparecem aqui. | Eject the device on the computer. Your books show up here. | Expulsa el dispositivo en el ordenador. Los libros aparecen aquí. |
| Busca | Limpar busca · 2 resultados | Clear search · 2 results | Borrar búsqueda · 2 resultados |
| Busca sem resultado | Nenhum livro com esse termo | No books match this search | Ningún libro con ese término |
| Livro removido por USB | O arquivo deste livro não está mais no aparelho. | This book's file is no longer on the device. | El archivo de este libro ya no está en el dispositivo. |
| Início | Página 2 de 4 · 26% | Page 2 of 4 · 26% | Página 2 de 4 · 26% |
| Pareamento, título | Parear com o app | Pair with app | Emparejar con la app |
| Pareamento, passo 1 | No celular, abra o app FlipKin e vá em Ajustes → Parear FlipKin Reader. | On your phone, open the FlipKin app and go to Settings → Pair FlipKin Reader. | En el móvil, abre la app FlipKin y ve a Ajustes → Emparejar FlipKin Reader. |
| Pareamento, passo 2 | Digite este código no app: | Enter this code in the app: | Introduce este código en la app: |
| Validade | Válido até 14:35 | Valid until 14:35 | Válido hasta las 14:35 |
| Nome do aparelho | Este aparelho aparece no app como | This device shows up in the app as | Este dispositivo aparece en la app como |
| Pareamento, passo 3 | Confirme no app e toque em Verificar pareamento. | Confirm in the app, then tap Check pairing. | Confirma en la app y toca Comprobar emparejamiento. |
| Expirado | Este código expirou às 14:35. Gere um novo código e digite-o no app. | This code expired at 14:35. Generate a new code and enter it in the app. | Este código caducó a las 14:35. Genera un código nuevo e introdúcelo en la app. |
| Botões do pareamento | Verificar pareamento · Gerar novo código | Check pairing · Generate new code | Comprobar emparejamiento · Generar código nuevo |
| Conta | Pareado com · Não pareado · Desparear · Aguardando envio | Paired with · Not paired · Unpair · Waiting to send | Emparejado con · Sin emparejar · Desemparejar · Pendiente de envío |
| Ajuda do Sincronizar | Envia sua leitura e busca o progresso salvo no app. | Sends your reading and fetches the progress saved in the app. | Envía tu lectura y trae el progreso guardado en la app. |
| Teclado | Espaço · Entrar na rede · De 8 a 63 caracteres. | Space · Join network · 8 to 63 characters. | Espacio · Unirse a la red · De 8 a 63 caracteres. |
| Redes | Conectada · Salvas · Outras redes · Protegida · Aberta · Tipo de segurança não suportado | Connected · Saved · Other networks · Secured · Open · Security type not supported | Conectada · Guardadas · Otras redes · Protegida · Abierta · Tipo de seguridad no compatible |
| Texto da leitura | Fonte · Tamanho · Página · Composição · Espessura · Restaurar padrão | Font · Size · Page · Layout · Weight · Restore defaults | Fuente · Tamaño · Página · Composición · Grosor · Restaurar valores |
| Aviso do texto | Cancelar desfaz tudo, inclusive Restaurar padrão. | Cancel undoes everything, including Restore defaults. | Cancelar deshace todo, incluido Restaurar valores. |
| USB | USB conectado. Ejete no computador para voltar à leitura. | USB connected. Eject on the computer to return to reading. | USB conectado. Expulsa el dispositivo en el ordenador para volver a la lectura. |
| Reinício | Reiniciando… A leitura volta na mesma página. | Restarting… Your reading resumes on the same page. | Reiniciando… La lectura vuelve en la misma página. |
| Pet sem dados | Horas, dias e saúde aparecem depois da próxima sincronização. | Hours, days and health show up after the next sync. | Horas, días y salud aparecen tras la próxima sincronización. |
| Sair | Sair do FlipKin Reader | Exit FlipKin Reader | Salir de FlipKin Reader |

O teclado do aparelho não tem acentos. Por isso a busca precisa ignorá-los.

## Telas sem novo desenho

Ir para, Iluminação, Conexão, Leitura e tela, Sobre o aparelho, Idioma e Descanso padrão mantêm o arranjo. Recebem a grade de 64 px, o rodapé novo, e estes ajustes da auditoria:

| Tela | Ajuste | Achado |
| --- | --- | --- |
| Ir para | Mostrar o intervalo válido antes da digitação. Centralizar o zero no modo Página. | N37 |
| Conexão | Título "Conexão". Mesmas chaves desenhadas do painel. | N12 |
| Leitura e tela | Ícones distintos para Refresco e Bloquear orientação, e para Capa no descanso. | N26 |
| Sobre o aparelho | Espaço livre como "2,1 GB", com vírgula em pt e es. Recebe **Sair do FlipKin Reader** no modo manual. | N32 |
| Reiniciar agora? | Acrescentar "A leitura volta na mesma página." e dois botões de 552 × 120. | N33 |
| Idioma | Opções em Ação (corpo 45), com visto na atual além da inversão. | N36 |
| Rede aberta | Botão **Conectar** logo abaixo de "Rede aberta". | N38 |
| Leitura | Relógio atualizado ao acordar; fora disso, aceitar que muda só ao virar a página. | N35 |
| Menu de manutenção | Um menu só, "FlipKin Reader". | N39 |

## Ligar, reiniciar, bloquear e acordar

As regras do documento base continuam. O que muda é a arte e o texto.

| Momento | Desenho e regra de transição |
| --- | --- |
| Pedido de reinício | Tela [26](desenho/26-reiniciando.html): assinatura na posição única, "Reiniciando…" e uma frase. Sem cabeçalho. Entregar o quadro ao sistema antes da etapa seguinte. |
| Primeiro quadro e intermediária | Tela [24](desenho/24-primeiro-quadro.html): só a assinatura. Mesma arte nas duas orientações, girada conforme o lado dos botões. |
| Carregamento e abertura | Tela [25](desenho/25-carregamento.html): assinatura e página em voo pixelada. A barra, se houver, é a do sistema, comandada pelo progresso real. A arte não desenha barra. |
| Entrada e retomada | Sem mudança: trecho salvo válido, senão Biblioteca. O pareamento nunca bloqueia a leitura; **Cancelar** e "dá para ler sem parear" cobrem o que o documento base chamava de "Ler sem conectar". |
| Bloqueio e despertar | Sem mudança de regra. O toque bloqueado é liberado ao entrar em descanso, e a tela [03](desenho/03-leitura-toque-bloqueado.html) passa a dizer isso. |
| USB | Telas [22](desenho/22-usb.html) e [23](desenho/23-usb-es.html), desenhadas pelo código. Se o livro aberto foi removido, avisar na Biblioteca: "O arquivo deste livro não está mais no aparelho." |

A página em voo usa a versão pixelada (`carregamento-pagina-em-voo.png`). A tela USB usa a ilustração anterior do cabo, em traço suave.

Na rodada com os botões à esquerda, a página e a tela USB apareceram invertidas. Depois de ajustar **Bloquear orientação**, em **Ajustes → Leitura e tela**, a página e a tela USB voltaram a ficar na posição correta. A tela USB apresenta **flipkin-reader/livros/** como o caminho dentro de **extensions**.

## Descanso

| Situação | Composição |
| --- | --- |
| Padrão | Sem mudança. |
| Pet ativo, com livro | Sem mudança quando há dados. Sem dados, tela [27](desenho/27-descanso-pet-sem-dados.html). |
| Pet ativo, sem livro | Tela [28](desenho/28-descanso-pet-sem-livro.html): um painel com progresso geral e os três totais. |
| Capa no descanso | Sem mudança. No modo escuro a capa fica em positivo. |

## Critérios de aceitação e provas no aparelho

As seis provas do documento base continuam, com os critérios ajustados, e entram quatro novas. A prova 9 foi executada parcialmente no Kindle Oasis. Com um livro aberto, após reconectar o USB, ejetar o volume no Mac e retirar o cabo, o Reader voltou ao mesmo trecho.

Em 18/12/2026, Rodrigo abriu o **FlipKin Reader Teste** pelo KUAL no Kindle Oasis e aprovou a Biblioteca com capas tipográficas, sem o contorno de seleção.

| # | Prova no aparelho | Critério de aprovação |
| --- | --- | --- |
| 1 | Ligar e reiniciar com os botões à esquerda e à direita. Trocar de mão na primeira etapa. | A assinatura aparece uma vez por quadro, na orientação certa, sempre na mesma posição e no mesmo tom. Nenhuma barra parada. |
| 2 | Na leitura e na Biblioteca: abrir os controles com um toque na faixa superior e puxando. Fechar por Fechar, pelo puxador e tocando fora. Virar a página em seguida. | O primeiro toque abre. Os três fechamentos funcionam. O toque seguinte vira a página de primeira. A alça continua visível depois de 10 s parado. |
| 3 | Tocar no terço esquerdo, no centro e à direita da página. | Esquerdo volta, centro e direita avançam. Nenhum toque fica sem resposta. |
| 4 | Com o painel aberto, olhar a primeira linha do livro abaixo dele, em três tamanhos de fonte. | Nenhuma linha cortada ao meio. |
| 5 | Bloquear em leitura e com o painel aberto. Girar durante o bloqueio, acordar, testar os dois botões. Repetir com a trava ativa e com o toque bloqueado. | Mesmo livro e progresso nos dois bloqueios. Com o toque bloqueado, o rodapé mostra o aviso e os botões físicos viram a página. Depois de acordar, o toque volta. |
| 6 | Percorrer os estados de descanso com e sem rede, com e sem dados do pet. Trocar o livro antes da próxima sincronização. | Arte e dados da conta e do livro certos. Sem dados, um painel com a frase, nunca três traços. |
| 7 | Parear: gerar o código, conferir no app, confirmar e verificar. Repetir deixando expirar e com o Wi-Fi desligado. | O código é legível a um braço de distância. A hora de validade confere com o relógio. Ao expirar, a tela muda sem toque. O nome mostrado no aparelho é o que o app exibe. Registrar ambiente, horário e etapa, sem anotar o código nem credenciais. |
| 8 | Digitar uma senha de 16 caracteres com maiúsculas, números e símbolos, com a senha oculta. Errar de propósito uma vez. | Nenhum toque em tecla vizinha em três tentativas. O erro aparece sob o campo e a digitação fica. |
| 9 | Ejetar o USB com um livro aberto, nos três idiomas. Repetir após remover o arquivo. Sair pelo modo manual. | A tela USB aparece no idioma escolhido. O trecho volta se o EPUB existir. Se foi removido, o aviso diz isso na Biblioteca. |
| 10 | Modo escuro na Biblioteca, no Início, na leitura e no descanso. | Texto e interface invertidos. Capas e pet reconhecíveis, em positivo. O descanso não inverte. |

Critérios que valem para qualquer tela:

- Nenhum alvo com menos de 106 px em qualquer dimensão.
- Nenhum texto fora da área de x 64 a 1200 e y 56 a 1624, salvo a alça e o relógio.
- Nenhum texto em cinza abaixo do nível 4, nenhum corpo abaixo de 28.
- O mesmo conceito tem o mesmo nome em todas as telas, nos três idiomas, conforme o glossário.
- Os rótulos mais longos de cada idioma cabem sem reticências. Só dados da pessoa (título, rede, conta) podem ser cortados.

## Fora do alcance desta revisão

- **Aparelho.** Nada foi visto em e-ink. Contraste dos níveis 4 e 9, fantasmas depois de botões preenchidos, tempo de refresco do painel de 960 px e legibilidade do Silkscreen 28 só se confirmam no Oasis.
- **Largura de texto.** Os HTML usam os mesmos arquivos de fonte do repositório, mas renderizados pelo Chrome. O rasterizador do Go pode medir alguns pixels de diferença. O rótulo com menos folga é "Sincronizar" no botão de 368 px. "Comprobar emparejamiento" é o mais longo, mas o botão tem 1136 px.
- **Idiomas.** Desenhei em inglês ou espanhol só as telas com risco de estouro (06, 07, 09, 13, 15, 23). As demais têm os três textos na tabela, mas não foram renderizadas em cada idioma.
- **App do celular.** Não conferi o rótulo do menu de pareamento nem o do botão final no app. O glossário depende disso.
- **Dados que o código talvez não tenha.** Força do sinal Wi-Fi, registros aguardando envio e o texto completo do último resultado estão marcados como N. Não verifiquei se a varredura do aparelho devolve sinal.
- **Estado de sincronização por livro.** A especificação pede; o leitor não guarda esse estado por livro. Ficou só o progresso.
- **Símbolo "Mistério"** para espécie sem arte: a arte chega do servidor. Sem como avaliar daqui.
- **Arquivos `.raw.gz`** das telas intermediárias não foram abertos. Qual arte está instalada no aparelho não foi verificado.
- **Paisagem.** Tudo foi desenhado em retrato, a única orientação que o código aceita segundo a auditoria.
- **Telas não redesenhadas.** Ir para, Iluminação, Conexão, Leitura e tela, Sobre, Idioma, Descanso padrão e as confirmações receberam só a lista de ajustes.
- **Bluetooth e volume** seguem ocultos no Oasis e não entraram.

## Referências

- Auditoria de 18/12: [revisao-atual.md](revisao-atual.md), com os quadros em `telas-atuais/`.
- Documento base de 17/12: versão anterior no worktree `codex/1885-reader-oasis`.
- Desenhos: [desenho/index.html](desenho/index.html). O script `desenho/gerar-telas.py` gera todos os HTML; os PNG saem do Chrome em modo headless.
- Artes usadas: `leitor/recursos/marca.png`, `leitor/recursos/descanso.png`, `kindle/extensions/flipkin-tela/carregamento-pagina-em-voo.png`, `assets/tela-descanso/pets/sapo_v2/`. Fontes Inter e Silkscreen copiadas de `leitor/recursos/`, com as licenças OFL.
