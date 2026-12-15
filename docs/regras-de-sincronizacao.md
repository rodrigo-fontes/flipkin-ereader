# Regras de sincronização

Decisões de 11/12/2026 e 12/12/2026, tomadas pelo Rodrigo, com a sugestão de custo aprovada. Itens de 12/12/2026 estão decididos. Termos: ver o glossário em `docs/projeto.md`.

## Gatilho de envio

Decidido em 12/12/2026:

- Ao entrar na tela de descanso, o aparelho espera 30 minutos e envia (com alarme RTC). No máximo um envio por período de descanso.
- Intervalo mínimo de 15 minutos entre dois envios, qualquer que seja a origem.
- A espera na tela de descanso é o único gatilho automático. Não existe gatilho de envio por conexão ao Wi-Fi.
- Além disso, o botão "Sincronizar", nos Ajustes do aparelho, envia na hora, mesmo sem dado novo, e também puxa o progresso do app.
- O envio automático só ocorre se houver dado novo. Sem dado, o Wi-Fi não liga. O botão "Sincronizar" é a exceção: envia mesmo sem dado novo.

## Sentidos da sincronização

- Aparelho para o app: automático (gatilho acima) e pelo botão "Sincronizar".
- App para o aparelho: só pelo botão "Sincronizar" (decisão do Rodrigo, 12/12/2026). Nada é puxado sozinho.

## Notas e citações

1. **Criar:** cada nota ou citação recebe um código único gerado no aparelho. Criações em aparelhos diferentes nunca colidem, mesmo offline.
2. **Editar:** vale a edição mais recente, campo por campo. Mudanças em campos diferentes são mantidas.
3. **Apagar:** o apagamento não remove o registro. Ele fica marcado como apagado (a marca de apagado) e a marca viaja na fila offline como qualquer outra mudança, até chegar ao app. Depois de 30 dias, a marca vira remoção definitiva.
4. **Apagar contra editar (decidido):** apagar vence. Se um aparelho apaga e outro edita o mesmo registro depois, o registro continua apagado. Não volta sozinho.
5. **Recuperação (decidido em 12/12/2026):** a lista de "Apagados recentemente" fica no app, que é a fonte da verdade, com restaurar no app. No aparelho, os Ajustes mostram só a contagem, sem restaurar.

## Progresso de leitura

- O progresso é sincronizado pela porcentagem (posição). A página é só exibição, calculada com o total de páginas de cada pessoa. Decidido pelo Rodrigo em 12/12/2026.
- Conflito: vale sempre a posição mais avançada (porcentagem), não a data da última atualização.
- Se uma sincronização levar a posição para trás, o app pede confirmação e mostra os dois valores. O usuário escolhe qual fica.
- O aparelho abre sempre na posição sincronizada, exceto com confirmação pendente: abre na última posição local.
- Conflito com o aparelho desligado (decidido em 12/12/2026): a pergunta de confirmação fica pendente no app até o próximo sincronismo. Enquanto não há confirmação, o aparelho abre na última posição local, e a pergunta continua pendente.

## Livros e vínculos

- Livro sem ficha: o app cria uma ficha privada com os dados do EPUB e adiciona o livro à estante da pessoa automaticamente.
- Livro sem ficha e sem Wi-Fi (decidido em 12/12/2026): o livro fica com estado "aguardando ficha". Progresso e destaques ficam na fila, chaveados pela `chave_livro` (`k1:`, HMAC da impressão parcial com o `segredo_chave` da conta), e são enviados quando a ficha existir.
- O nome do arquivo não vai ao app. Vão só metadados: título, autor, ISBN e formato do EPUB, nome do aparelho, estado e data da última sincronização.
- Envio dos vínculos: um resumo com hash em cada sincronização; a lista completa só quando o resumo muda. Esse envio fica fora do limite diário de 2 MB e 1000 registros.
- Aviso ignorado: "Ignorar aviso" não apaga nada. O aviso fica escondido até o estado mudar. "Mudar" é voltar a ser vinculado, ou o arquivo reaparecer e depois sair de novo (decidido em 12/12/2026).

## Pareamento e token

- Pareamento por código de 8 caracteres, validade de 10 minutos. Detalhes em `docs/telas-e-features.md`.
- Código expirado (decidido em 12/12/2026): novo código só por toque, nunca automático. Limite de 5 tentativas erradas, depois bloqueio de 10 minutos.
- Token revogado: o aparelho mostra "Conexão perdida" e volta ao pareamento. A fila local é preservada, e o que não foi enviado é enviado depois do novo pareamento.

## Custo (sugestão aprovada)

- Envio em lotes, pelo gatilho descrito no início deste documento.
- Envio só do que mudou.
- Capas e imagens não são sincronizadas.
- Limite por aparelho, por dia: **2 MB** e **1000 registros**. Estimativa inicial, a revisar com o `comercial` quando houver custo real medido. O envio de vínculos fica fora desse limite.

## Multi-aparelho (futuro, R2 em diante)

Mais de um aparelho por pessoa fica para a R2 em diante. Na fase 1 há um aparelho por pessoa. As regras acima de criar, editar, apagar e conflito já foram escritas para esse futuro e valem sem mudança.

## Pendente

- Limite de 2 MB e 1000 registros por aparelho por dia: revisar com o comercial antes do lançamento aberto. Ainda não foi consultado.
