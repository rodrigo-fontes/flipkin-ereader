# Contrato proposto para a conclusão de livro · #1957

O Reader grava a confirmação local no PR #51. Com vínculo conhecido, guarda também a chave de integração e a hora na fila privada do pareamento. A confirmação do servidor e o Desfazer usam a API de conclusão.

## Do Reader para o servidor

`POST /functions/v1/aparelho/v1/livros/fim` usa o token Bearer do aparelho e os cabeçalhos v1 existentes. O token identifica a conta e o aparelho. `chave_livro` é a chave de integração `k1:` do EPUB. O banco resolve `livro_id`, a edição e o vínculo vigente a partir da conta autenticada.

```json
{
  "registros": [{
    "id": "027c263e-3315-42c5-ad5d-d23ce1bca247",
    "chave_livro": "k1:0123456789abcdef0123456789abcdef",
    "vinculo_ref": "9b1c4e8a-55f2-4d0e-8a51-3f0c2b7d6e11",
    "concluido_em": "2026-12-18T21:40:00Z",
    "relogio_incerto": false
  }]
}
```

- `id` é um UUID por confirmação explícita, gravado na fila antes da primeira tentativa e reutilizado em todos os reenvios. A idempotência é por conta e `id`, com verificação do aparelho e do conteúdo do evento. O mesmo ID nunca conclui uma releitura, inclusive depois de Desfazer.
- `vinculo_ref` é opcional para as entradas que já estão na fila. A versão nova do Reader guarda a referência opaca do vínculo (UUID) devolvida na consulta de progresso e inclui a referência conhecida no momento da confirmação. Ao receber uma fila antiga sem referência, o servidor só aplica a conclusão se conseguir confirmar pelo histórico que aquele vínculo já valia e que o ciclo correspondente ainda é o alvo. Uma consulta nova não deve reassociar uma confirmação antiga a outra edição.
- `concluido_em` é RFC 3339 em UTC com sufixo `Z`, com os milissegundos preservados quando disponíveis. Para a data local da conclusão, o servidor usa o fuso IANA do perfil FlipKin. Se `relogio_incerto` for verdadeiro e faltar evidência para associar a conclusão ao vínculo e ciclo corretos, o evento fica retido para revisão.
- Um pedido leva de 1 a 20 registros e até 8 KiB. O servidor valida token, vínculo, edição, ciclo e chave idempotente na mesma transação da conclusão. A operação reutiliza as regras de estado do livro do app e registra o ciclo efetivamente alterado.

## Resposta ao Reader

HTTP `200` devolve um resultado por item na ordem do pedido.

```json
{
  "resultados": [{
    "id": "027c263e-3315-42c5-ad5d-d23ce1bca247",
    "situacao": "aplicado",
    "conclusao_id": "4424ca15-13af-4c48-9601-2b75b9f044a4",
    "estado": "concluido",
    "versao": "referencia-opaca-da-revisao"
  }],
  "hora_servidor": "2026-12-18T21:42:00Z"
}
```

| Situação | Motivo, quando houver | Efeito no Reader |
| --- | --- | --- |
| `aplicado`, `ja_aplicado` | — | Retira da fila. O reenvio mantém a mesma conclusão, mesmo depois de Desfazer. |
| `retido` | `vinculo_pendente`, `conclusao_ambigua` | Mantém o registro na fila do Reader para reenviar com o mesmo ID. O servidor não guarda o registro retido. |
| `rejeitado` | `formato_invalido`, `id_conflitante`, `vinculo_substituido`, `ciclo_posterior` | Retira da fila de envio e preserva a conclusão local. |

O pedido inteiro pode retornar `400 requisicao_invalida`, `401 token_invalido`, `404 nao_encontrado` em servidores anteriores, `413 corpo_grande_demais`, `426 versao_nao_suportada`, `429 muitas_requisicoes` ou `503 indisponivel`. Falta de resposta, rota ausente ou falha transitória mantém a fila. Em despareamento explícito ou revogação, o Reader encerra o pareamento e descarta os pedidos de conclusão que ainda estavam na fila privada. Preserva a conclusão local e o ponto de leitura. Em pareamento novo, uma nova confirmação explícita pode gerar outra intenção para um livro vinculado. Conclusões locais anteriores não são reenviadas automaticamente. Quando houver envio de conclusões, antes de desparear o Reader avisa se existem conclusões pendentes e permite cancelar para sincronizar primeiro.

## Desfazer no app

A requisição à API `plataforma` usa a sessão do app.

```json
{
  "acao": "reader_conclusao_desfazer",
  "valor": {
    "conclusao_id": "4424ca15-13af-4c48-9601-2b75b9f044a4",
    "versao": "versao-opaca-do-aviso"
  }
}
```

O servidor valida a conta, a versão exibida e o estado atual. Devolve `resultado.ok: true` quando reverte a conclusão ou quando a mesma reversão já foi feita. Uma mudança posterior ou uma conclusão que não existe nesta conta retorna `resultado.erro: "conclusao_mudou"` para o app recarregar o estado. O Desfazer restaura o estado anterior ao término, preserva as sessões e o histórico de leitura já existentes e mantém a chave de idempotência da conclusão. A abertura do ritual usa o mesmo identificador de conclusão para guardar os três passos sem duplicar as respostas.


## Como o Reader recebe o Desfazer

Em `POST /progresso/consulta`, cada livro vinculado pode trazer o campo opcional `conclusao_reader`. O servidor devolve as três propriedades do exemplo quando há uma conclusão do Reader relevante para o livro consultado.

```json
{
  "conclusao_reader": {
    "conclusao_id": "4424ca15-13af-4c48-9601-2b75b9f044a4",
    "estado": "desfeito",
    "versao": "referencia-opaca-da-reversao"
  }
}
```

O Reader associa o identificador devolvido no recibo de `aplicado` ou `ja_aplicado` ao marcador local daquele livro. Uma resposta `desfeito` remove somente o marcador associado ao mesmo identificador e vínculo vigente, preserva a posição salva e reabre a possibilidade de confirmar o término. A consulta restringe `conclusao_reader` ao vínculo confirmado vigente. Para um recibo de fila antiga sem referência, a consulta com o mesmo ID e a referência vigente comprova o vínculo. O servidor deve conservar o registro de idempotência depois do Desfazer. Se a resposta do primeiro envio se perder e o reenvio chegar após a reversão, `ja_aplicado` traz `estado: "desfeito"` e o Reader encerra a fila e remove o marcador da própria intenção. Campo ausente ou nulo, outra conclusão ou um marcador local sem recibo preservam a marcação local. O estado `desfeito` é definitivo para aquele identificador, mesmo que chegue depois uma resposta anterior com `estado: "concluido"`.

## Extensões no app

`conclusoes_reader` no GET da plataforma e a ação `reader_conclusao_ritual` usam a sessão do app. O Reader não consome esses campos nem chama essa ação.
