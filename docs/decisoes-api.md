# Decisões sobre a API (11/12/2026)

Separação proposta pelo gerente e aceita pelo Rodrigo ("siga sua sugestão sobre a API").

## 1. API de integração do aparelho (R1)

- Uso: só o FlipKin eReader e o plugin do KOReader (#1511) se conectam por ela.
- Sem cobrança.
- Autenticação: pareamento por código de 24 caracteres gerado no app; o aparelho troca o código por um token próprio, revogável no app.
- Escopo: somente a própria pessoa. Nenhum dado de outra pessoa.
- Limite técnico de envio: o mesmo de sincronização, 2 MB e 1000 registros por aparelho por dia.

## 2. API paga de automação pessoal (R4)

- Continua como está na Issue #1505: webhook de eventos primeiro, API de leitura depois.
- Preço, limites e cobrança: `comercial`, com decisão do Rodrigo. Hoje não há valor.
- Menores de 18 anos: fora, com revisão na R4.

## Pendências de outras Issues (no `flipkin`, só para o Rodrigo ou o gerente)

- #1505: o título ainda diz "R1" e a Issue tem um comentário de movimentação para R1, que ficou desatualizado. Precisa voltar para R4.
- #1514: continua aberta com o registro da decisão antiga na R1. Deve ser fechada ou reescrita conforme esta separação.
- #1511: diz que o plugin envia pela API da R2. Com a API de integração na R1, o plugin pode usar essa API na R2.
