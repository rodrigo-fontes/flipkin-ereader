# Plugin FlipKin para KOReader

O plugin contém o núcleo Lua, a fila persistente e o menu de pareamento. O estado fica em `<dataDir>/flipkin/`, com a credencial em arquivo separado. A instalação para a prova S1 é manual, copiando `flipkin.koplugin/` para a pasta `plugins/` do KOReader.

O teste de pareamento injeta o transporte e simula as chamadas ao servidor. A instalação padrão ainda precisa do transporte HTTPS e do orquestrador de sincronização. O botão **Sincronizar** só chama o orquestrador quando há uma conta ativa e a troca de conta foi resolvida.

## Testes locais

Na pasta `plugin/`, com Lua instalado:

```sh
lua spec/nucleo.lua
lua spec/fila.lua
lua spec/pareamento.lua
```

As simulações de armazenamento e de widgets cobrem recuperação e fluxo de pareamento. As provas S1–S5 usam o Kindle Oasis 9 com jailbreak e KOReader.
