package.path = "flipkin.koplugin/?.lua;?.lua;" .. package.path
local fakes = require("spec/fakes")
local dialogo, registrado, menu, sincronizou
local widget = { new = function(_, config) return config end }
package.loaded["ui/widget/container/widgetcontainer"] = { extend = function(_, class) return class end }
package.loaded["ui/widget/buttondialog"] = widget
package.loaded["ui/widget/infomessage"] = widget
package.loaded["ui/uimanager"] = {
    show = function(_, d) dialogo = d end,
    close = function(_, d) assert(dialogo == d); dialogo = nil end,
}
package.loaded.datastorage = {}
local plugin = require("main")
local function instancia(deps)
    local nova = setmetatable({ flipkin_deps = deps, ui = { menu = {
        registerToMainMenu = function(_, objeto) registrado = objeto end,
    } } }, { __index = plugin })
    nova:init()
    assert(registrado == nova)
    local itens = {}
    nova:addToMainMenu(itens)
    menu = itens.flipkin.sub_item_table
    return nova
end

local disco, codec = {}, fakes.codec()
local agora, wifi, trocas, revogacoes = 1000, true, 0, 0
local confirmado, destino = false, "conta-a"
local deps = {
    fs = fakes.fs(disco), codec = codec, nome = "Oasis",
    agora = function() return agora end,
    conectado = function() return wifi end,
    aleatorio = function() return string.rep(string.char(0), 32) end,
    sincronizar = function() sincronizou = true end,
    post = function(rota, corpo, token, aparelho)
        if rota == "/aparelho/desparear" then
            assert(token == "fkd_falso")
            revogacoes = revogacoes + 1
            return 200, { ok = true }
        end
        assert(rota == "/pareamento/trocar" and token == nil and aparelho.id == "AAAAAAAAAA")
        assert(corpo.codigo == "AAAAAAAA" and corpo.aparelho_id == aparelho.id and corpo.gerado_em)
        trocas = trocas + 1
        if not confirmado then return 200, { ok = true, dados = { situacao = "aguardando" } } end
        return 200, { ok = true, dados = {
            situacao = "pareado", conta_ref = destino, token = "fkd_falso",
        } }
    end,
}
local app = instancia(deps):obter_controle()
assert(menu[2].text_func() == "Sem conexão")
menu[1].callback()
assert(dialogo.title:find("AAAAAAAA", 1, true) and trocas == 0)
wifi = false
dialogo.buttons[1][1].callback()
assert(dialogo.text:find("Sem conexão", 1, true) and trocas == 0)
wifi = true
menu[1].callback()
dialogo.buttons[1][1].callback()
assert(dialogo.text:find("Ainda não apareceu", 1, true) and trocas == 1)
confirmado = true
menu[1].callback()
dialogo.buttons[1][1].callback()
assert(trocas == 2 and dialogo.text == "Conectado")
menu[3].callback()
assert(sincronizou)
assert(app.fila:acrescentar({ tipo = "progresso", chave_livro = "livro" }))
assert(app:evento("token_invalido"))
assert(menu[2].text_func() == "Sem conexão")

destino = "conta-b"
menu[1].callback()
dialogo.buttons[1][1].callback()
assert(dialogo.title:find("1 registros", 1, true))
local restaurado = instancia(deps):obter_controle()
assert(restaurado.ctx.conta_pendente and not restaurado:conectado())
sincronizou = false
menu[3].callback()
assert(not sincronizou)
menu[1].callback()
dialogo.buttons[1][1].callback()
assert(revogacoes == 1 and #restaurado.fila.visao.pendentes == 1 and restaurado.fila:dono() == "conta-a")

menu[1].callback()
dialogo.buttons[1][1].callback()
dialogo.buttons[2][1].callback()
assert(restaurado:conectado() and restaurado.fila:dono() == "conta-b")
assert(#restaurado.fila.visao.pendentes == 0 and not disco["fila.jsonl.bak"])
assert(instancia(deps):obter_controle():conectado())
print("OK: menu KOReader simulado, servidor falso, offline, pareamento, reinício e troca de conta")
