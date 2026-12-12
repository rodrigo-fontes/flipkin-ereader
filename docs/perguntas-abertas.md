# Perguntas abertas

Respostas do Rodrigo em 11/12/2026, quando não marcado. O que ainda não foi decidido está marcado como pendente.

1. **Release:** R1, junto com a API com webhook (#1505, movida da R2 para a R1 pelo Rodrigo em 11/12/2026). Registro no `flipkin`: pendente, bloqueado pelo teto de tamanho do `docs/PRODUTO.md` (Issue #1514).
2. **Diferença por aparelho:** resolvida em 11/12/2026. O eReader é específico, então a regra de que o app funciona igual em todo aparelho não se aplica a ele.
3. **Uso ou venda:** protótipo. Hoje é para uso pessoal, como base para um eReader próprio no futuro. Venda ou distribuição a outras pessoas não está em escopo agora.
4. **Modo offline:** tudo o que for possível.
5. **Conflito:** progresso resolvido, notas e citações em `docs/regras-de-sincronizacao.md`.
   **Progresso:** resolvida em 11/12/2026 e refinada em 12/12/2026. O progresso é sincronizado pela porcentagem. Vale a posição mais avançada (porcentagem), não a data da última atualização. Exemplo: se o app está em 50% e o aparelho volta para 25%, o app pede confirmação, mostra os dois valores e a pessoa escolhe qual fica. Notas e citações seguem as regras próprias de `docs/regras-de-sincronizacao.md`. Multi-aparelho: futuro, R2 em diante.
6. **Pet e polvo:** sim, se for possível no aparelho.
7. **Conta:** pareamento por código de 8 caracteres, mostrado no aparelho e digitado no app, na tela "Conectar aparelho" (decidido em 12/12/2026).
8. **Custo:** aprovado em 11/12/2026, com limite diário decidido. Ver `docs/regras-de-sincronizacao.md`. Proposta: enviar os dados em lotes, 30 minutos depois de entrar na tela de descanso, com intervalo mínimo de 15 minutos entre envios (decidido em 12/12/2026, proposta do Sonnet, a validar pelo Rodrigo); enviar só o que mudou; não sincronizar capas nem imagens; e um limite diário de envio por aparelho, a definir com o `comercial`.

## Pareceres necessários

- `advogado`: jailbreak, distribuição, licença de software (o KOReader é AGPL), termos e privacidade dos dados sincronizados. Antes de qualquer distribuição, mesmo em protótipo para outras pessoas.
- `comercial`: confirmar o limite de envio da pergunta 8, se o produto for vendido.
- `ux`: telas em e-Ink, contraste, atualização de tela e leitura com pouca luz.
