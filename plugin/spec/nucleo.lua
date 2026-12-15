package.path = "flipkin.koplugin/?.lua;?.lua;" .. package.path

local maquina = require("nucleo/maquina")
local fila = require("nucleo/fila")
local pareamento = require("nucleo/pareamento")
local sessao = require("nucleo/sessao")
local sync = require("nucleo/sync")
local rede = require("adaptadores/a_rede")
local interface = require("adaptadores/a_ui")
local leitor = require("adaptadores/a_reader")
local sha256 = require("spec/sha256")

-- chave_livro k1: vetor calculado fora do Lua e igual ao do Go (leitor_test.go).
local segredo = string.rep("0123456789abcdef", 4)
local impressao = "02dcc651d0ffb2e1aa7974d8295cea39"
assert(leitor.chave_livro(impressao, segredo, sha256.hmac_hex) == "k1:4f8711610d00f499ae8cda6fb2b140a3")
assert(leitor.chave_livro(impressao:upper(), segredo, sha256.hmac_hex) == "k1:4f8711610d00f499ae8cda6fb2b140a3")
assert(not leitor.chave_livro(impressao, nil, sha256.hmac_hex) and not leitor.chave_livro("curta", segredo, sha256.hmac_hex))
assert(not leitor.chave_livro(impressao, segredo:sub(1, 62), sha256.hmac_hex))

local SEGREDO = string.rep("0123456789abcdef", 4)
-- Abrir o pareamento pede o código ao servidor (iniciar); sem Wi-Fi só avisa.
local _, _, sem_rede = maquina.passo(pareamento, "NAO_PAREADO", {}, { tipo = "abrir_pareamento", agora = 99, sem_wifi = true })
assert(sem_rede[1].k == "aviso" and sem_rede[1].id == "sem_wifi")
local _, _, pedir = maquina.passo(pareamento, "NAO_PAREADO", { dono_fila = "conta-a" }, {
    tipo = "abrir_pareamento", agora = 99,
})
assert(pedir[1].k == "iniciar_pareamento")
local iniciou = rede.iniciar(function(rota, corpo, token)
    assert(rota == "/pareamento/iniciar" and token == nil)
    assert(corpo.aparelho_id == "id" and corpo.nome_aparelho == "Oasis" and next(corpo, next(corpo, next(corpo))) == nil)
    return 200, { codigo = "AAAAAAAA", segredo_espera = string.rep("9d", 32),
        expira_em = "2026-12-12T15:05:10Z", hora_servidor = "2026-12-12T14:55:10Z" }
end, { id = "id", nome = "Oasis" })
iniciou.agora, iniciou.mono = 100, 1
local estado, ctx, acoes = maquina.passo(pareamento, "NAO_PAREADO", { dono_fila = "conta-a" }, iniciou)
assert(estado == "AGUARDANDO_CODIGO" and ctx.codigo == "AAAAAAAA" and ctx.segredo_espera == string.rep("9d", 32))
assert(acoes[2].k == "mostra_codigo")
local _, _, limite = maquina.passo(pareamento, "NAO_PAREADO", {}, rede.iniciar(function()
    return 429, { erro = "muitas_requisicoes", mensagem = "x", retry_em_s = 60, hora_servidor = "2026-12-12T14:55:10Z" }
end, { id = "id", nome = "Oasis" }))
assert(limite[1].k == "aviso" and limite[1].id == "muitas_requisicoes")
assert(not rede.iniciar(function() return 200, "<html>" end, { id = "id", nome = "Oasis" }))
local expirado = maquina.passo(pareamento, estado, ctx, {
    tipo = "toque_ja_digitei", agora = 700, mono = 2,
})
assert(expirado == "EXPIRADO" and ctx.codigo == "AAAAAAAA")
local _, _, toque = maquina.passo(pareamento, estado, ctx, {
    tipo = "toque_ja_digitei", agora = 101, mono = 2,
})
assert(toque[1].k == "trocar_codigo" and toque[1].segredo_espera == ctx.segredo_espera)

local evento = rede.trocar(function(rota, corpo)
    assert(rota == "/pareamento/trocar" and corpo.segredo_espera == ctx.segredo_espera)
    assert(corpo.aparelho_id == "id" and corpo.codigo == nil)
    return 200, { situacao = "pareado", token = "fkd_exemplo", segredo_chave = SEGREDO,
        conta_ref = "conta-b", cota = {}, hora_servidor = "2026-12-12T14:56:40Z" }
end, { id = "id", nome = "Oasis" }, toque[1].segredo_espera)
local pareado, novo, troca = maquina.passo(pareamento, estado, ctx, evento)
assert(pareado == "PAREADO" and novo.conta_pendente and novo.dono_fila == "conta-a")
assert(troca[1].k == "gravar_credencial" and troca[1].segredo_chave == SEGREDO and troca[3].k == "pergunta_conta_diferente")
local _, aceito, descarte = maquina.passo(pareamento, pareado, novo, { tipo = "conta_apagar_confirmado" })
assert(not aceito.conta_pendente and aceito.dono_fila == "conta-b" and descarte[1].k == "fila_descartar")
local recusado, preservado = maquina.passo(pareamento, pareado, novo, { tipo = "conta_agora_nao" })
assert(recusado == "NAO_PAREADO" and preservado.dono_fila == "conta-a")
evento.conta_ref = nil
assert(maquina.passo(pareamento, estado, ctx, evento) == estado)
evento.conta_ref = "conta-b"
evento.segredo_chave = nil
assert(maquina.passo(pareamento, estado, ctx, evento) == estado)
local bloqueado, bloqueio = maquina.passo(pareamento, estado, ctx, { tipo = "resposta_troca", situacao = "bloqueado", retry_em_s = 300, agora = 200 })
assert(bloqueado == "BLOQUEADO" and bloqueio.bloqueado_ate == 500)

local registros = { pendentes = {
    { id = "a-1", chave_livro = "x", bytes = 10 },
    { id = "a-2", chave_livro = "x", bytes = 10 },
    { id = "a-3", chave_livro = "y", bytes = 10 },
    { id = "a-3", chave_livro = "y", bytes = 10 },
    { id = "a-4", chave_livro = "z", bytes = 10 },
} }
local lote = fila.montar_lote(registros, 10, 20, { ["a-1"] = true }, { x = true })
assert(#lote == 2 and lote[1].id == "a-3" and lote[2].id == "a-4")
lote = fila.montar_lote(registros, 1, 20, { ["a-1"] = true }, {})
assert(#lote == 1 and lote[1].id == "a-2")
assert(fila.lote_id("a", 3) == "a-b-3")

local ligando = maquina.passo(sessao, "DESLIGADA", {}, { tipo = "abrir" })
assert(ligando == "LIGANDO")
local encerrando, _, restaurar = maquina.passo(sessao, ligando, {}, { tipo = "wifi_falhou" })
assert(encerrando == "ENCERRANDO" and restaurar[1].k == "wifi_restaurar")
assert(maquina.passo(sessao, encerrando, {}, { tipo = "wifi_restaurado" }) == "DESLIGADA")

local pedindo, envio = maquina.passo(sync, "CONECTANDO", { origem = "automatico" }, {
    tipo = "wifi_ok", proxima_ficha = "livro-1", prazo_s = 80,
})
assert(pedindo == "PEDINDO_FICHAS" and envio.fichas_pedidas == 1)
for n = 2, 5 do
    pedindo, envio = maquina.passo(sync, pedindo, envio, {
        tipo = "resposta_ficha", ficha = "ficha", proxima_ficha = "livro-" .. n, prazo_s = 80,
    })
    assert(pedindo == "PEDINDO_FICHAS" and envio.fichas_pedidas == n)
end
local enviando, _, limite = maquina.passo(sync, pedindo, envio, {
    tipo = "resposta_ficha", ficha = "ficha", proxima_ficha = "livro-6", prazo_s = 80,
})
assert(enviando == "ENVIANDO" and limite[1].k == "gravar_ficha" and limite[2].k == "enviar_lote")
assert(maquina.passo(sync, "OCIOSO", {}, {
    tipo = "toque_sincronizar", pareado = true, conta_pendente = true,
}) == "OCIOSO")

local aberta, clicou
local widget = { new = function(_, config) return config end }
local ui = {
    ButtonDialog = widget,
    InfoMessage = widget,
    manager = {
        show = function(_, dialogo) aberta = dialogo end,
        close = function(_, dialogo) assert(aberta == dialogo); aberta = nil end,
    },
}
interface.mostrar_codigo(ui, "AAAAAAAA", function() clicou = true end, function() end)
assert(aberta.title:find("AAAAAAAA", 1, true))
aberta.buttons[1][1].callback()
assert(clicou and not aberta)
interface.mostrar_status(ui, false)
assert(aberta.text == "Sem conexão")

print("OK: máquina, pareamento B6, fila, sessão, sincronismo B2 e adaptadores com fakes")
