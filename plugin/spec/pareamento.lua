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
local inicios = 0
local confirmado, destino = false, "conta-a"
local entregas, aplicados, reenviados, primeiro_lote = 0, 0, 0
local pedidos_ficha = 0
local deps = {
    fs = fakes.fs(disco), codec = codec, nome = "Oasis",
    agora = function() return agora end,
    conectado = function() return wifi end,
    aleatorio = function() return string.rep(string.char(0), 32) end,
    sincronizar = function() sincronizou = true end,
    chave_livro = function(chave, segredo)
        assert(chave == "md5p:" .. string.rep("a", 32) and segredo == string.rep("b", 64))
        return "k1:" .. string.rep("c", 32)
    end,
    post = function(rota, corpo, token, aparelho)
        if rota == "/livros/ficha" then
            assert(token == "fkd_falso")
            assert(corpo.chave_livro == "k1:" .. string.rep("c", 32))
            assert(corpo.titulo == "Livro do EPUB" and corpo.formato == "epub")
            assert(corpo.autor == "Autora A, Autor B" and corpo.isbn == "9780306406157")
            local contagem = 0
            for _ in pairs(corpo) do contagem = contagem + 1 end
            assert(contagem == 5 and not corpo.file and not corpo.pos_bp and not corpo.description)
            pedidos_ficha = pedidos_ficha + 1
            if pedidos_ficha == 1 then return 503, { erro = "indisponivel" } end
            return 200, { ficha_id = "f_teste", na_estante = false, criada = pedidos_ficha == 2 }
        end
        if rota == "/lote" then
            assert(pedidos_ficha > 1)
            assert(token == "fkd_falso")
            assert(#corpo.registros == 1)
            local registro = corpo.registros[1]
            assert(registro.tipo == "progresso" and registro.pos_bp == 4231)
            assert(registro.chave_livro == "k1:" .. string.rep("c", 32))
            assert(not registro.file and not registro.titulo)
            entregas = entregas + 1
            if not primeiro_lote then
                primeiro_lote = { lote = corpo.lote_id, id = registro.id }
                aplicados = aplicados + 1
                error("resposta perdida após aplicação")
            end
            assert(corpo.lote_id == primeiro_lote.lote and registro.id == primeiro_lote.id)
            reenviados = reenviados + 1
            return 200, { resultados = {
                { id = registro.id, situacao = "ja_aplicado" },
            } }
        end
        if rota == "/aparelho/desparear" then
            assert(token == "fkd_falso")
            revogacoes = revogacoes + 1
            return 200, { ok = true }
        end
        assert(token == nil and corpo.aparelho_id == "AAAAAAAAAA")
        if rota == "/pareamento/iniciar" then
            assert(corpo.nome_aparelho == "Oasis")
            inicios = inicios + 1
            return 200, { codigo = "ACDEFGHJ", segredo_espera = string.rep("a", 64) }
        end
        assert(rota == "/pareamento/trocar")
        assert(corpo.segredo_espera == string.rep("a", 64) and not corpo.codigo and not corpo.gerado_em)
        trocas = trocas + 1
        if not confirmado then return 200, { situacao = "aguardando" } end
        return 200, {
            situacao = "pareado", conta_ref = destino, token = "fkd_falso",
            segredo_chave = string.rep("b", 64),
        }
    end,
}
local tela = instancia(deps)
local app = tela:obter_controle()
tela.ui.document = { file = "/livros/exemplo.epub", info = { has_pages = false } }
tela.ui.doc_settings = { readSetting = function(_, chave)
    if chave == "partial_md5_checksum" then return string.rep("A", 32) end
    assert(chave == "doc_props")
    return {
        title = " Livro do EPUB ", authors = "Autora A\nAutor B",
        identifiers = "urn:uuid:1234\nISBN:0-306-40615-2",
        display_title = "exemplo.epub", description = "não transmitir",
    }
end }
tela.ui.rolling = { getLastPercent = function() return 0.4231 end }
tela:onCloseDocument()
assert(#app.fila.visao.pendentes == 1)
assert(app.fila.visao.pendentes[1].chave_livro == "md5p:" .. string.rep("a", 32))
assert(not app.fila.visao.pendentes[1].registro.titulo)
assert(menu[2].text_func() == "Sem conexão")
wifi = false
menu[1].callback()
assert(dialogo.text:find("Sem conexão", 1, true) and inicios == 0)
wifi = true
menu[1].callback()
assert(dialogo.title:find("ACDEFGHJ", 1, true) and inicios == 1 and trocas == 0)
wifi = false
dialogo.buttons[1][1].callback()
assert(dialogo.text:find("Sem conexão", 1, true) and trocas == 0)
wifi = true
menu[1].callback()
dialogo.buttons[1][1].callback()
assert(dialogo.text:find("Ainda não apareceu", 1, true) and trocas == 1 and inicios == 1)
confirmado = true
menu[1].callback()
dialogo.buttons[1][1].callback()
assert(trocas == 2 and dialogo.text == "Conectado")
assert(app.segredo_chave == string.rep("b", 64))
menu[3].callback()
assert(sincronizou)
deps.sincronizar = nil
wifi = false
menu[3].callback()
assert(entregas == 0 and #app.fila.visao.pendentes == 1)
wifi = true
menu[3].callback()
assert(pedidos_ficha == 1 and entregas == 0 and #app.fila.visao.pendentes == 1)
assert(dialogo.text:find("sem ficha", 1, true))
menu[3].callback()
assert(entregas == 1 and aplicados == 1 and #app.fila.visao.pendentes == 1)
tela = instancia(deps)
app = tela:obter_controle()
menu[3].callback()
assert(pedidos_ficha == 3 and entregas == 2 and aplicados == 1 and reenviados == 1)
assert(dialogo.text == "Fila em dia." and #app.fila.visao.pendentes == 0)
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
assert(restaurado:conectado() and restaurado.fila:dono() == "conta-b" and not next(restaurado.fichas))
assert(#restaurado.fila.visao.pendentes == 0 and not disco["fila.jsonl.bak"])
local reaberto = instancia(deps):obter_controle()
assert(reaberto:conectado() and reaberto.segredo_chave == string.rep("b", 64))
print("OK: menu KOReader simulado, ficha antes do lote, retenção na falha, reinício, reenvio idempotente e troca de conta")

-- Um livro antigo sem metadados não impede outro livro de sincronizar.
local parcial_a = "md5p:" .. string.rep("a", 32)
local parcial_b = "md5p:" .. string.rep("b", 32)
deps.chave_livro = function(parcial, segredo)
    assert(segredo == string.rep("b", 64))
    return "k1:" .. parcial:sub(6)
end
local function progresso(chave)
    return { tipo = "progresso", chave_livro = chave, pos_bp = 1, criado_em = "2026-12-15T12:00:00Z" }
end
local antigo = assert(reaberto:guardar_progresso(progresso(parcial_a)))
local novo = assert(reaberto:guardar_progresso(progresso(parcial_b), { titulo = "Livro novo" }))
local servidor = {}
deps.post = function(rota, corpo, token)
    assert(token == "fkd_falso")
    if rota == "/livros/ficha" then
        servidor[corpo.chave_livro] = true
        return 200, { ficha_id = "f_teste", na_estante = true }
    end
    assert(rota == "/lote" and #corpo.registros == 1)
    local registro = corpo.registros[1]
    assert(servidor[registro.chave_livro] and registro.id == novo)
    assert(corpo.lote_id == novo:gsub("-", "-b-", 1))
    return 200, { resultados = { { id = registro.id, situacao = "aplicado" } } }
end
local ok, falha = reaberto:enviar_pendentes()
assert(not ok and falha == "ficha_pendente")
assert(#reaberto.fila.visao.pendentes == 1 and reaberto.fila.visao.pendentes[1].id == antigo)
print("OK: livro sem metadados fica na fila e os demais são enviados com seus próprios IDs")
