# Riscos

| Risco | O que pode acontecer | Mitigação proposta |
|---|---|---|
| Jailbreak e firmware | Uma atualização do fabricante fecha a brecha ou quebra o aparelho | Travar a versão e bloquear atualizações; manter a versão testada |
| Distribuição | Vender ou distribuir aparelho ou firmware modificado pode violar termos e licenças | Parecer do `advogado` antes de qualquer distribuição; uso pessoal até lá |
| Licença do KOReader | Versão alterada distribuída exige código-fonte público (AGPL) | Se houver distribuição, publicar o código das alterações |
| Marca | Associar o FlipKin ao hardware de terceiros contraria o manual da marca | Tratar o aparelho como uso pessoal até decisão do Rodrigo |
| Entrada automática | Uma retomada automática pode expor a biblioteca em um Kindle protegido por senha | O Kindle mantém a tela de bloqueio, sem exibir as telas de descanso do Reader. Por padrão, o Reader salva a leitura, tenta sincronizar as pendências por até 10 segundos se o envio automático estiver ativo e houver conexão, e encerra a sessão. O que ficar sem confirmação permanece na fila. Desbloqueie o aparelho e abra o Reader manualmente. A opção de entrada com senha no serviço é desativada por padrão e reduz essa proteção se habilitada. |
| Dados | Dados de leitura sincronizados e guardados no aparelho precisam de regra de privacidade | Revisão do `advogado` (LGPD); criptografia no aparelho a avaliar |
| Offline | Conflito entre aparelho e app pode apagar dados | Regra de conflito definida antes do código; nunca apagar sem registro |
| Custo | Sincronização frequente aumenta o gasto de banco e funções | Limite de sincronização e teste de custo antes de abrir |
| Tela e-Ink | Atualizações lentas e resíduos de imagem prejudicam a leitura | Revisão do `ux`; teste em aparelho real |
