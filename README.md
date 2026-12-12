# FlipKin eReader

Produto novo: um eReader com a identidade do FlipKin, feito sobre um Kindle com jailbreak, integrado ao app do FlipKin, com modo online e offline.

Este repositório é só para a especificação deste produto. Não mistura com o `flipkin` (sistema multiusuário, banco, bot e app), que continua sendo a fonte da verdade para o que já existe. Quando este produto precisar de algo do `flipkin` (sincronização, API, contas), a mudança entra como Issue no `flipkin`, com referência aqui.

## Status

- Fase: especificação. Nenhum código de produção aqui ainda.
- Decisão de produto: o Rodrigo confirmou (11/12/2026) que é um produto novo, separado do FlipKin atual.
- Release: ainda não definida. Por enquanto fica em "Ideias sem release" no `flipkin`, até o Rodrigo decidir.

## Índice

- [Escopo](docs/escopo.md): o que o produto faz e o que não faz
- [Perguntas abertas](docs/perguntas-abertas.md): o que o Rodrigo ainda precisa decidir
- [Riscos](docs/riscos.md): jailbreak, distribuição, marca, dados e custo
- Arte: [assets/](assets/README.md) · Plugin: [plugin/](plugin/README.md)
- [Projeto](docs/projeto.md): integração, features, interface e pendências
- [Telas e features](docs/telas-e-features.md): telas da fase 1, pareamento, ajustes e features
- [Decisões sobre a API](docs/decisoes-api.md): API de integração (R1) separada da API paga (R4)
- [Regras de sincronização](docs/regras-de-sincronizacao.md)
- [Referências](docs/referencias.md): projetos estudados, com licenças e pontos para o `advogado`

## Regras herdadas do FlipKin

Valem aqui também, salvo decisão em contrário do Rodrigo:

- Português com o Rodrigo; textos do produto em pt, en e es.
- Toda tela ou função nova leva ajuda [?] no mesmo PR.
- E-mails usam o molde da marca FlipKin.
- Telegram é opcional; nenhum caminho pode exigir o bot.
- Nunca chave, senha, token ou e-mail do Rodrigo em arquivo, commit ou comentário.
- Propostas são mostradas ao Rodrigo por inteiro no chat antes de virar Issue ou documento.
