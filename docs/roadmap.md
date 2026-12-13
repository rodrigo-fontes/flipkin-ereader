# Roadmap — Fase 1 (MVP)

O desenvolvimento começa após a finalização dos documentos. O núcleo puro e a UI de pareamento avançam em paralelo.

## Módulo 1 · Núcleo puro (1–2 semanas)

- Implementar as máquinas de pareamento, sincronismo e sessão em Lua.
- Implementar fila FIFO com idempotência, carga e recuperação.
- Testar as transições e a fila fora do aparelho.

## Módulo 2 · UI e pareamento (1–2 semanas, em paralelo)

- Usar a UI do KOReader no adaptador `a_ui`.
- Exibir o código de oito caracteres, os estados Conectado e Sem conexão e o botão Sincronizar.
- S1, carregar o plugin no Oasis e localizar a pasta de dados.

## Módulo 3 · Sincronização de progresso (1–2 semanas)

- Integrar `a_reader` (progresso), `a_rede` (HTTP) e `a_alarme` (RTC).
- Ao fechar um livro, enfileirar o progresso. No descanso, armar o alarme de 30 minutos se houver dado novo.
- S3, verificar que o RTC acorda o aparelho e permite ligar o Wi-Fi.

## Módulo 4 · Livros e vínculos (1–2 semanas)

- Pedir a ficha pela chave derivada do EPUB e enviar o ISBN disponível. Gravar os metadados em `livros.json`.
- Sincronizar edições e apagados da fila.
- S2, verificar eventos de abertura e fechamento de livro e leitura de anotações.

## Módulo 5 · Tela de descanso e pet (1 semana)

- Exibir o PNG do servidor em 1264 × 1680, em tons de cinza, com nome e data e hora da última sincronização.
- Exibir “Mistério” quando o pet não tiver arte.
- S4, verificar a imagem de descanso. S5, verificar a escrita atômica sob queda de energia.

## Entrega e validação

O desenvolvimento segue a ordem dos módulos acima. A arquitetura revisa cada módulo e QA executa as provas aplicáveis ao fim de cada módulo. A aceitação do MVP exige S1–S5 no Kindle Oasis 9 com jailbreak e KOReader. Os commits de implementação são feitos quando o módulo estiver pronto.

A instalação é manual via USB. O instalador automático fica para a fase 2.

## Antes de desenvolver

- [ ] Publicar os três documentos aprovados e o README.
- [x] Alinhar a arquitetura.
- [x] Registrar o PED-15 no canal de pedidos.
- [x] Criar o roadmap.
- [ ] Confirmar o acesso do dev ao repositório.

## Documentos

- [Protocolo de comunicação](protocolo-comunicacao.md)
- [Estrutura de dados local](estrutura-dados-local.md)
- [Framework de código](framework-codigo.md)
- [Arquitetura](arquitetura.md)
