# Roadmap do FlipKin Reader

## Em uso no protótipo

O leitor independente em Go abre EPUBs importados por USB e guarda a posição no aparelho. O pareamento por código e a sincronização de progresso e inventário usam a API do FlipKin. A Biblioteca do app permite associar os arquivos do Reader às edições, individualmente ou em lote.

Na Biblioteca do Reader, a pessoa pode vincular um EPUB por vez. O Reader guarda grifos locais e permite escolher quais notas enviar. O código também trata a versão mínima exigida pelo servidor, a revogação do acesso e o despareamento sem rede.

## Trabalho aprovado

- Alinhar os nomes do produto e os comandos de pareamento entre app e Reader.
- Conferir o vínculo da edição antes de atribuir metas e estatísticas.
- Aplicar e validar por etapas o desenho aprovado.

## Validação no aparelho

A prova no Oasis ainda precisa confirmar o despareamento sem Wi-Fi e o aviso de atualização obrigatória durante a sincronização. O [roteiro de UX](ux-revisao-reader.md) orienta as provas de transição, orientação e repouso.

## R2

- **Leitura em Companhia**. Convites privados pelo app para ler a mesma obra. Cada pessoa recebe apenas os marcos que ambas já alcançaram. A leitura individual continua disponível offline.

## Importação e validação

USB é o único caminho de importação. O app recebe identificadores e metadados para o vínculo de livros e a sincronização de progresso.

Cada entrega passa por testes e compilação ARM antes da revisão. A orientação, a qualidade das artes, a interação em e-ink e o comportamento após ejetar dependem de prova no aparelho.
