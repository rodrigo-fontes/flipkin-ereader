# FlipKin Wing

O FlipKin Wing é um eReader com a identidade do FlipKin, feito sobre um Kindle com jailbreak, integrado ao app do FlipKin, com modo online e offline.

Este repositório reúne a arquitetura, os protótipos e o código do eReader. Não mistura com o `flipkin` (sistema multiusuário, banco, bot e app), que continua sendo a fonte da verdade para o que já existe. Quando este produto precisar de algo do `flipkin` (sincronização, API, contas), a mudança entra como Issue no `flipkin`, com referência aqui.

## Status

- Fase: protótipo. O núcleo Lua e o plugin de referência já existem. No Oasis 9 com firmware 5.16.2.1.1, foram validadas a Biblioteca offline, a ativação pelo KUAL e a retomada após o reinício. A orientação das telas de boot e a retomada após ejetar o USB também foram validadas no aparelho.
- Decisão de produto: o Rodrigo confirmou (11/12/2026) que é um produto novo, separado do FlipKin atual.
- Release: o eReader acompanha a API de integração, que é R1 do produto. "Ideias sem release" fica só para o que não tem release, conforme o escopo de cada entrega.
- Nota: "KOReader" e "Kindle" são nome técnico interno; não usar em produto nem em comunicação externa.
- O leitor independente abre automaticamente ao ligar o aparelho pelo Power, tem interface própria do FlipKin e reaproveita componentes selecionados. O plugin KOReader é a implementação de referência. Multi-aparelho fica para R2 em diante.
- Pareamento por código de 8 caracteres, digitado na tela "Conectar aparelho" do app. Decisões de sincronização e de tela: `docs/regras-de-sincronizacao.md` e `docs/telas-e-features.md`. Glossário em `docs/projeto.md`.

## Publicação das validações

A cada validação aprovada pelo Rodrigo, atualize a `main` deste repositório no GitHub. Registre o resultado na documentação existente e versione o código, as telas, as imagens e os demais arquivos do projeto incluídos na aprovação. Se houver trabalho local em andamento, publique por uma worktree separada.

## Compilar o protótipo

Com Go e Python 3 instalados, execute a partir da raiz do repositório:

```sh
(cd leitor && go test ./...)
sh leitor/empacotar.sh /tmp/flipkin-wing-pacote
```

O pacote contém o executável ARM, o EPUB de prova e a extensão KUAL `flipkin-reader`. As artes e os scripts de instalação do boot ficam em `kindle/extensions/flipkin-tela`. Os backups das imagens originais do firmware são obtidos no aparelho e ficam fora do controle de versão.

Para adicionar livros à Biblioteca do Wing, copie os EPUBs sem DRM para a pasta `extensions/flipkin-reader/livros/` do aparelho enquanto ele estiver conectado por USB. Crie a pasta se ela ainda não existir.

Para inspecionar os dados que o Wing consegue ler de um EPUB, execute este comando a partir da raiz do repositório.

```sh
(cd leitor && go run . -epub-info -epub /caminho/livro.epub -data /caminho/posicoes)
```

A saída JSON inclui título, formato, total de páginas no Wing e `sha256_arquivo`, o SHA-256 dos bytes do EPUB em hexadecimal. Autor e ISBN aparecem quando disponíveis. Com uma posição salva válida, `progresso_local_bp` mostra a porcentagem do texto em centésimos de ponto percentual, calculada no ponto exato da âncora. Esse progresso independe da paginação. O comando lê as posições locais sem gravá-las nem enviar dados. O SHA-256 do arquivo serve para a prova de identificação da [ficha privada](https://github.com/rodrigo-fontes/flipkin/issues/1673). A chave usada para retomar a leitura continua derivada do conteúdo legível. O algoritmo de `chave_livro` da API segue em aberto.

## Índice

- [Código do leitor independente](leitor/)
- [Prévia da Biblioteca](assets/previas/biblioteca-wing.png)
- [Identidade visual do Wing](assets/marca/) e [prévias aprovadas](assets/previas/)

- [Escopo](docs/escopo.md): o que o produto faz e o que não faz
- [Parecer do advogado](docs/parecer-advogado.md): perguntas ao advogado, decisões do Rodrigo e o que o parecer humano cobre
- [Decisões e pendências](docs/perguntas-abertas.md): o que o Rodrigo decidiu e o que falta
- [Riscos](docs/riscos.md): jailbreak, distribuição, marca, dados e custo
- Arte: [assets/](assets/README.md) · Plugin: [plugin/](plugin/README.md)
- [Projeto](docs/projeto.md): integração, features, interface e pendências
- [Telas e features](docs/telas-e-features.md): telas da fase 1, pareamento, ajustes e features
- [Decisões sobre a API](docs/decisoes-api.md): API de integração (R1 do produto) separada da API paga (R4)
- [Regras de sincronização](docs/regras-de-sincronizacao.md)
- [Arquitetura](docs/arquitetura.md): leitor independente, experiência FlipKin, prova no Oasis 9 e referência do plugin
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
