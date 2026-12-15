package.path = "flipkin.koplugin/?.lua;?.lua;" .. package.path

local cota = require("nucleo/cota")
local fakes = require("spec/fakes")
local Composicao = require("composicao")
local disco, codec = {}, fakes.codec()
local agora, mono = 1000, 100
local lotes, resumos = 0, 0
local horario = { hora_servidor = "2026-12-15T23:58:00Z", cota = { reinicia_em = "2026-12-16T00:00:00Z" } }
assert(cota.espera(horario) == 120)
assert(cota.espera({ retry_em_s = -1 }, "30") == 30)
assert(not cota.espera({ retry_em_s = 999999 }))

disco["estado.json"] = codec.encode({
    versao = 1, aparelho_id = "AAAAAAAAAA", nome_aparelho = "Oasis", pareamento = "PAREADO", conta_ref = "conta",
})
disco["credencial.json"] = codec.encode({ v = 1, token = "fkd_teste", segredo_chave = string.rep("c", 64) })
local parcial = "md5p:" .. string.rep("a", 32)
local ids = {}
local deps = {
    fs = fakes.fs(disco), codec = codec, nome = "Oasis",
    agora = function() return agora end,
    mono = function() return mono end,
    conectado = function() return true end,
    aleatorio = function() return string.rep(string.char(0), 32) end,
    sha256 = function() return string.rep("1", 64) end,
    chave_livro = function() return "k1:" .. string.rep("a", 32) end,
    post = function(rota)
        if rota == "/vinculos/resumo" then
            resumos = resumos + 1
            return 200, { lista = "igual" }
        end
        if rota == "/livros/ficha" then return 200, { ficha_id = "ficha", na_estante = true } end
        assert(rota == "/lote")
        lotes = lotes + 1
        if lotes == 1 then return 429, { erro = "cota_diaria", retry_em_s = 120 } end
        if lotes == 2 then
            return 200, {
                hora_servidor = horario.hora_servidor, cota = horario.cota,
                resultados = {
                    { id = ids[1], situacao = "aplicado" },
                    { id = ids[2], situacao = "retido", motivo = "cota_cheia" },
                },
            }
        end
        assert(lotes == 3)
        return 200, { resultados = { { id = ids[2], situacao = "aplicado" } }, cota = { aviso = "cota_proxima" } }
    end,
}

local controle = assert(Composicao.abrir(deps))
assert(controle.fila:adotar("conta"))
controle = assert(Composicao.abrir(deps))
for i = 1, 2 do
    ids[i] = assert(controle:guardar_progresso({
        chave_livro = parcial, tipo = "progresso", pos_bp = i, criado_em = "2026-12-15T12:00:00Z",
    }, { titulo = "Livro" }))
end

local function esperar(registros, esperados, vinculos)
    local ok, erro = controle:sincronizar()
    assert(not ok and erro == "cota_diaria" and controle:espera_cota() == 120)
    assert(#controle.fila.visao.pendentes == registros and resumos == vinculos and lotes == esperados)
end

esperar(2, 1, 1)
agora = agora + 3600
esperar(2, 1, 2) -- mudar a hora local não adianta a liberação
mono = mono + 120
esperar(1, 2, 3)
esperar(1, 2, 4)
assert(controle.fila.visao.pendentes[1].id == ids[2])
mono = mono + 120
assert(controle:sincronizar() and controle.cota_proxima)
assert(lotes == 3 and resumos == 5 and #controle.fila.visao.pendentes == 0)
print("OK: 429, espera monotônica, confirmação parcial, aviso e vínculos fora da cota")
