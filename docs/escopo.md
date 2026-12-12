# Escopo

## O que é

Um eReader próprio do FlipKin, para ler os livros da biblioteca do usuário e registrar a leitura no mesmo sistema do app. O aparelho é um Kindle com jailbreak, usado como hardware. A experiência e a identidade são do FlipKin; a interface própria vem na fase 2.

## O que faz (decidido, ver `docs/perguntas-abertas.md`)

- Ler livros no aparelho, com progresso sincronizado com o app.
- Registrar sessões de leitura e a porcentagem do livro lido.
- Guardar notas e citações feitas no aparelho e enviá-las ao app.
- Mostrar o pet, como no app.
- Funcionar em dois modos:
  - **Online:** sincroniza com o app pelo gatilho da tela de descanso e pelo botão "Sincronizar" (ver `docs/regras-de-sincronizacao.md`). Não é tempo real.
  - **Offline:** guarda as leituras e registros no aparelho e sincroniza quando houver conexão.

## O que não faz (decidido, ver `docs/perguntas-abertas.md`)

- Não vende nem distribui o aparelho modificado ou o firmware. Vale para o protótipo (decisão do Rodrigo, 11/12/2026). A distribuição a outras pessoas fica a confirmar com o `advogado`, ver `docs/parecer-advogado.md`.
- Não usa a marca do fabricante do aparelho em materiais do FlipKin.
- Não depende do Telegram.
- Não usar os nomes KOReader e Kindle no produto e nas comunicações externas (decisão do Rodrigo, 11/12/2026, em `docs/parecer-advogado.md`).
  - Nota: o KOReader aparece como plataforma técnica (opção A, 12/12/2026, ver `docs/projeto.md`), sem uso no nome do produto.

## Sincronização

O modo offline tem regra para conflito entre o aparelho e o app, em `docs/regras-de-sincronizacao.md`: identificador único por registro criado no aparelho, edição mais recente por campo, apagar vence, e progresso pela posição mais avançada (porcentagem). Detalhes completos em `docs/regras-de-sincronizacao.md`. Multi-aparelho: futuro, R2 em diante.

## Referências

- Regras de produto do FlipKin: `flipkin/docs/PRODUTO.md`.
- Regras de protocolo: `flipkin/PROJETO.md`.
