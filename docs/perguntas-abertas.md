# Decisões e pendências

Respostas do Rodrigo em 11/12/2026, quando não marcado. Só o que falta está em "Pendências".

1. **Release:** a API de integração do aparelho é R1 do produto e o eReader a acompanha; a API paga de automação pessoal (webhook, #1505) é R4, conforme `docs/decisoes-api.md`. A Issue #1514, no `flipkin`, deve ser fechada ou reescrita conforme essa separação.
2. **Diferença por aparelho:** resolvida em 11/12/2026. O eReader é específico, então a regra de que o app funciona igual em todo aparelho não se aplica a ele.
3. **Uso ou venda:** protótipo. Hoje é para uso pessoal, como base para um eReader próprio no futuro. Venda ou distribuição a outras pessoas não está em escopo agora.
4. **Modo offline:** tudo o que for possível.
5. **Conflito:** progresso resolvido, notas e citações em `docs/regras-de-sincronizacao.md`.
   **Progresso:** resolvida em 11/12/2026 e refinada em 12/12/2026. O progresso é sincronizado pela porcentagem. Vale a posição mais avançada (porcentagem), não a data da última atualização. Exemplo: se o app está em 50% e o aparelho volta para 25%, o app pede confirmação, mostra os dois valores e a pessoa escolhe qual fica. Enquanto a confirmação estiver pendente, o aparelho abre na última posição local. Notas e citações seguem as regras próprias de `docs/regras-de-sincronizacao.md`. Multi-aparelho: futuro, R2 em diante.
6. **Pet e polvo:** o pet entra na fase 1; o polvo companheiro fica para depois da fase 1.
7. **Conta:** pareamento por código de 8 caracteres, mostrado no aparelho e digitado no app, na tela "Conectar aparelho" (decidido em 12/12/2026).
8. **Custo:** aprovado em 11/12/2026. Envio em lotes, 30 minutos depois de entrar na tela de descanso, com intervalo mínimo de 15 minutos entre envios (decidido em 12/12/2026); só o que mudou; sem capas nem imagens; limite de 2 MB e 1000 registros por dia por aparelho, revisar com o comercial antes do lançamento aberto. Ver `docs/regras-de-sincronizacao.md`.
9. **KOReader como plataforma:** opção A decidida pelo Rodrigo em 12/12/2026. O KOReader é a plataforma e o motor de exibição; o plugin do FlipKin é próprio, escrito do zero, sem copiar código. Ver "Fronteira com o KOReader" em `docs/projeto.md`.

## Pendências

- `comercial`: revisar o limite de 2 MB e 1000 registros por dia por aparelho (pergunta 8), em `docs/regras-de-sincronizacao.md`.
- `advogado`: pergunta 7 de `docs/parecer-advogado.md` (uso do KOReader como plataforma em runtime, GPL/AGPL, distribuição e nome na interface), pendente de parecer. A decisão de produto é do Rodrigo.
- `flipkin`: fechar ou reescrever a Issue #1514 (pergunta 1).

## Pareceres necessários

- `advogado` (ver `docs/parecer-advogado.md`): respondido pelas decisões do Rodrigo de 11/12/2026: licença do plugin (escrita do zero), bookorbit, limite de 280 caracteres, nomes KOReader e Kindle, jailbreak (uso de P&D). Dados de leitura e LGPD (item 4): ok do advogado humano, segundo o Rodrigo. O texto do parecer humano não está no repositório. Falta novo parecer antes de qualquer distribuição a outras pessoas.
- `comercial`: confirmar o limite de envio da pergunta 8, se o produto for vendido.
- `ux`: telas em e-Ink, contraste, atualização de tela e leitura com pouca luz.
