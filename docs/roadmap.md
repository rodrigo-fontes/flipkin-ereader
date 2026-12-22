# Roadmap do FlipKin Reader

## Em uso no protótipo

O leitor independente em Go abre EPUBs importados por USB e guarda a posição no aparelho. O pareamento por código e a sincronização de progresso e inventário usam a API do FlipKin. A Biblioteca do app permite associar os arquivos do Reader às edições, individualmente ou em lote.

## Trabalho aprovado

1. Proteger credenciais, tratar a versão mínima e disponibilizar diagnóstico sem dados pessoais.
2. Alinhar os nomes do produto e os comandos de pareamento no app e no Reader.
3. Usar o vínculo confirmado como critério de confiança para metas e estatísticas.
4. Aplicar o desenho aprovado por etapas e validar as transições, a orientação e o repouso no aparelho. As provas numeradas ficam no documento aprovado de revisão de UX.

## R2

- **Leitura em Companhia**. Convites privados pelo app para ler a mesma obra. Cada pessoa recebe apenas os marcos que ambas já alcançaram. A leitura individual continua disponível offline.

## Importação e validação

USB é o único caminho de importação. O app recebe identificadores e metadados para o vínculo de livros e a sincronização de progresso.

Cada entrega passa por testes e compilação ARM antes da revisão. A orientação, a qualidade das artes, a interação em e-ink e o comportamento após ejetar dependem de prova no aparelho.
