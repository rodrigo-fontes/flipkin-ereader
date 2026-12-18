package.path = "flipkin.koplugin/?.lua;" .. package.path

local maquina = require("nucleo/maquina")
local fila = require("nucleo/fila")
local pareamento = require("nucleo/pareamento")
local sessao = require("nucleo/sessao")
local sync = require("nucleo/sync")
local rede = require("adaptadores/a_rede")
local interface = require("adaptadores/a_ui")

local ssl = { checkhostname = function() end, get_system_ca = function() return "teste.crt" end }
local ltn12 = { source = { string = function(data) return data end } }
local codec = {
    encode = function(body) assert(body.aparelho_id == "id"); return "{}" end,
    decode = function(body) assert(body == "{}"); return { situacao = "aguardando" } end,
}
local metodo_esperado = "POST"
local rota_esperada = "/pareamento/trocar"
local autorizacao_esperada
local https = { request = function(request)
    assert(request.url == "https://teste.example/functions/v1/aparelho/v1" .. rota_esperada)
    assert(request.method == metodo_esperado)
    assert(request.cafile == "teste.crt" and request.verify == "peer" and request.redirect == false)
    assert(request.headers.Authorization == autorizacao_esperada and request.headers["X-FK-Plugin"] == "1.0.0")
    assert(request.headers["X-FK-Cliente"] == "koreader")
    assert(request.source == "{}")
    assert(request.sink("{") and request.sink("}"))
    return 1, 200
end }
assert(not rede.https("http://teste.example/functions/v1/aparelho/v1", codec, ssl, https, ltn12))
local post = assert(rede.https("https://teste.example/functions/v1/aparelho/v1", codec, ssl, https, ltn12))
local status, payload = post("/pareamento/trocar", { aparelho_id = "id" })
assert(status == 200 and payload.situacao == "aguardando")
metodo_esperado = "PUT"
assert(post("/pareamento/trocar", { aparelho_id = "id" }, nil, nil, "PUT") == 200)
metodo_esperado, rota_esperada, autorizacao_esperada = "POST", "/lote", "Bearer fkd_teste"
assert(post("/lote", { aparelho_id = "id" }, "fkd_teste") == 200)

local estado, ctx, acoes = maquina.passo(pareamento, "NAO_PAREADO", { dono_fila = "conta-a" }, {
    tipo = "abrir_pareamento", agora = 100, mono = 1, codigo = "AAAAAAAA", segredo_espera = string.rep("a", 64),
})
assert(estado == "AGUARDANDO_CODIGO" and ctx.codigo == "AAAAAAAA")
assert(#acoes == 0 and ctx.segredo_espera == string.rep("a", 64))
local expirado = maquina.passo(pareamento, estado, ctx, {
    tipo = "toque_ja_digitei", agora = 700, mono = 2,
})
assert(expirado == "EXPIRADO" and ctx.codigo == "AAAAAAAA")
local _, _, toque = maquina.passo(pareamento, estado, ctx, {
    tipo = "toque_ja_digitei", agora = 101, mono = 2,
})
assert(toque[1].k == "trocar_codigo")

local evento = rede.trocar_codigo(function(rota, corpo)
    assert(rota == "/pareamento/trocar" and corpo.segredo_espera == string.rep("a", 64) and not corpo.codigo)
    assert(corpo.aparelho_id == "id" and not corpo.nome_aparelho)
    return 200, { situacao = "pareado", token = "fkd_exemplo", conta_ref = "conta-b", segredo_chave = string.rep("b", 64) }
end, { id = "id", nome = "Oasis" }, toque[1].segredo_espera)
evento.tipo = "resposta_troca"
local pareado, novo, troca = maquina.passo(pareamento, estado, ctx, evento)
assert(pareado == "PAREADO" and novo.conta_pendente and novo.dono_fila == "conta-a")
assert(troca[1].k == "gravar_credencial" and troca[3].k == "pergunta_conta_diferente")
local _, aceito, descarte = maquina.passo(pareamento, pareado, novo, { tipo = "conta_apagar_confirmado" })
assert(not aceito.conta_pendente and aceito.dono_fila == "conta-b" and descarte[1].k == "fila_descartar")
local recusado, preservado = maquina.passo(pareamento, pareado, novo, { tipo = "conta_agora_nao" })
assert(recusado == "NAO_PAREADO" and preservado.dono_fila == "conta-a")
evento.conta_ref = nil
assert(maquina.passo(pareamento, estado, ctx, evento) == estado)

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
