# Escopo

## O que é

Um eReader próprio do FlipKin, para ler os livros da biblioteca do usuário e registrar a leitura no mesmo sistema do app. O aparelho é um Kindle com jailbreak, usado como hardware. A experiência, a interface e a identidade são do FlipKin.

## O que faz (proposta inicial, a confirmar)

- Ler livros no aparelho, com progresso sincronizado com o app.
- Registrar sessões de leitura e a porcentagem do livro lido.
- Guardar notas e citações feitas no aparelho e enviá-las ao app.
- Mostrar o pet e o polvo companheiro, como no app.
- Funcionar em dois modos:
  - **Online:** sincroniza com o app pelo gatilho da tela de descanso e pelo botão "Sincronizar" (ver `docs/regras-de-sincronizacao.md`). Não é tempo real.
  - **Offline:** guarda as leituras e registros no aparelho e sincroniza quando houver conexão.

## O que não faz (proposta inicial)

- Não vende nem distribui o aparelho modificado ou o firmware. Isso depende de parecer do `advogado`.
- Não usa a marca do fabricante do aparelho em materiais do FlipKin.
- Não depende do Telegram.

## Sincronização (a definir)

O modo offline exige regra clara para conflito entre o aparelho e o app. As regras decididas estão em `docs/regras-de-sincronizacao.md`: identificador único por registro criado no aparelho, edição mais recente por campo, apagar vence, e progresso pela posição mais avançada (porcentagem). Precisa de revisão antes de qualquer código no `flipkin`. Multi-aparelho: futuro, R2 em diante.

## Referências

- Regras de produto do FlipKin: `flipkin/docs/PRODUTO.md`.
- Regras de protocolo: `flipkin/PROJETO.md`.
