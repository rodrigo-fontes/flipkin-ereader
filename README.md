# FlipKin eReader

Produto novo: um eReader com a identidade do FlipKin, feito sobre um Kindle com jailbreak, integrado ao app do FlipKin, com modo online e offline.

Este repositório é só para a especificação deste produto. Não mistura com o `flipkin` (sistema multiusuário, banco, bot e app), que continua sendo a fonte da verdade para o que já existe. Quando este produto precisar de algo do `flipkin` (sincronização, API, contas), a mudança entra como Issue no `flipkin`, com referência aqui.

## Status

- Fase: especificação. Nenhum código de produção aqui ainda.
- Decisão de produto: o Rodrigo confirmou (11/12/2026) que é um produto novo, separado do FlipKin atual.
- Release: o eReader acompanha a API de integração, que é R1 do produto. "Ideias sem release" fica só para o que não tem release, como a UI própria da fase 2.
- Nota: "KOReader" e "Kindle" são nome técnico interno; não usar em produto nem em comunicação externa.
- Fase 1: o KOReader é a interface de leitura. A UI própria do FlipKin, com os dados do app, é a fase 2. Multi-aparelho: futuro, R2 em diante.
- Pareamento por código de 8 caracteres, digitado na tela "Conectar aparelho" do app. Decisões de sincronização e de tela: `docs/regras-de-sincronizacao.md` e `docs/telas-e-features.md`. Glossário em `docs/projeto.md`.

## Índice

- [Escopo](docs/escopo.md): o que o produto faz e o que não faz
- [Parecer do advogado](docs/parecer-advogado.md): perguntas ao advogado, decisões do Rodrigo e o que o parecer humano cobre
- [Decisões e pendências](docs/perguntas-abertas.md): o que o Rodrigo decidiu e o que falta
- [Riscos](docs/riscos.md): jailbreak, distribuição, marca, dados e custo
- Arte: [assets/](assets/README.md) · Plugin: [plugin/](plugin/README.md)
- [Projeto](docs/projeto.md): integração, features, interface e pendências
- [Telas e features](docs/telas-e-features.md): telas da fase 1, pareamento, ajustes e features
- [Decisões sobre a API](docs/decisoes-api.md): API de integração (R1 do produto) separada da API paga (R4)
- [Regras de sincronização](docs/regras-de-sincronizacao.md)
- [Arquitetura](docs/arquitetura.md): camadas, módulos, dados locais, máquinas de estado, contrato e ordem de construção
- [Protocolo de comunicação](docs/protocolo-comunicacao.md)
- [Estrutura de dados local](docs/estrutura-dados-local.md)
- [Framework de código](docs/framework-codigo.md)
- [Pedidos ao FlipKin](docs/pedidos-ao-flipkin.md): canal entre o gerente do eReader e o do FlipKin, com os pedidos de mudança no app
- [Roadmap da fase 1](docs/roadmap.md)
- [Referências](docs/referencias.md): projetos estudados, com licenças e pontos para o `advogado`

## Regras herdadas do FlipKin

Valem aqui também, salvo decisão em contrário do Rodrigo:

- Português com o Rodrigo; textos do produto em pt, en e es.
- E-mails usam o molde da marca FlipKin.
- Telegram é opcional; nenhum caminho pode exigir o bot.
- Nunca senha, token ou e-mail do Rodrigo em arquivo, commit ou comentário.
- Propostas são mostradas ao Rodrigo por inteiro no chat antes de virar Issue ou documento.
