package.path = "flipkin.koplugin/?.lua;?.lua;" .. package.path

local fakes = require("spec/fakes")
local Controle = require("composicao")
local Reader = require("adaptadores/a_reader")

local a, b = "md5p:" .. string.rep("a", 32), "md5p:" .. string.rep("b", 32)
local agora = 1000
local esperados = {
    ["k1:" .. string.rep("a", 32) .. "|no_aparelho|Livro A|Autora||epub\n"
        .. "k1:" .. string.rep("b", 32) .. "|sem_arquivo|Livro B|||epub"] = string.rep("1", 64),
    [""] = string.rep("2", 64),
}
local disco, codec = {}, fakes.codec()
local arrays, resumos, listas = 0, 0, 0
codec.array = function(lista)
    arrays = arrays + 1
    return lista
end
local recebi, falhar, revogado
local deps = {
    fs = fakes.fs(disco), codec = codec, nome = "Oasis",
    agora = function() return agora end,
    conectado = function() return true end,
    aleatorio = function() return string.rep(string.char(0), 32) end,
    sha256 = function(texto) return assert(esperados[texto], texto) end,
    chave_livro = function(parcial, segredo)
        assert(segredo == string.rep("c", 64))
        return "k1:" .. parcial:sub(6)
    end,
    presenca = function(conhecidos)
        return Reader.presenca(conhecidos, {
            { file = "/privado/b.epub" }, { file = "/privado/a.epub" },
        }, {
            findSidecarFile = function(_, caminho) return caminho .. ".sdr" end,
            openSettingsFile = function(sidecar)
                return { readSetting = function(_, campo)
                    assert(campo == "partial_md5_checksum")
                    return sidecar:find("/a.epub", 1, true) and a:sub(6) or b:sub(6)
                end }
            end,
        }, function(caminho)
            if caminho == "/privado/a.epub" then return "file" end
            return nil, "ausente", 2
        end)
    end,
    post = function(rota, corpo, token, aparelho, metodo)
        assert(token == "fkd_teste" and aparelho.nome == "Oasis")
        if revogado then return 401, { erro = "token_invalido" } end
        if rota == "/vinculos/resumo" then
            assert(metodo == "POST")
            assert(corpo.quantidade == 0 or corpo.quantidade == 2)
            resumos = resumos + 1
            return 200, { lista = recebi == corpo.hash_vinculos and "igual" or "mande" }
        end
        assert(rota == "/vinculos/lista" and metodo == "PUT")
        listas = listas + 1
        assert(corpo.nome_aparelho == "Oasis")
        for i, livro in ipairs(corpo.livros) do
            assert(livro.chave_livro == "k1:" .. (i == 1 and a or b):sub(6))
            assert(livro.ultima_sync == os.date("!%Y-%m-%dT%H:%M:%SZ", agora))
            assert(not livro.file and not livro.caminho and not livro.impressao)
        end
        if falhar then return 503, { erro = "indisponivel" } end
        recebi = corpo.hash_vinculos
        return 200, { gravados = #corpo.livros }
    end,
}
disco["estado.json"] = codec.encode({
    versao = 1, aparelho_id = "AAAAAAAAAA", nome_aparelho = "Oasis", pareamento = "PAREADO", conta_ref = "conta",
})
disco["credencial.json"] = codec.encode({ v = 1, token = "fkd_teste", segredo_chave = string.rep("c", 64) })
disco["livros.json"] = codec.encode({ v = 1, fichas = {
    [b] = { titulo = "Livro B" }, [a] = { titulo = "Livro A", autor = "Autora" },
} })

local controle = assert(Controle.abrir(deps))
assert(controle.fila:adotar("conta"))
controle = assert(Controle.abrir(deps))
assert(#controle.fila.visao.pendentes == 0)
falhar = true
local ok, erro = controle:sincronizar()
assert(not ok and erro == "vinculos_pendentes")
falhar = false
assert(controle:sincronizar())
agora = agora + 3600
assert(controle:sincronizar())
assert(resumos == 3 and listas == 2 and arrays == 2, "a hora não deve alterar o hash")
controle.fichas = {}
assert(controle:sincronizar())
assert(resumos == 4 and listas == 3 and arrays == 3, "envia a lista vazia como array")
revogado = true
ok, erro = controle:sincronizar()
assert(not ok and erro == "conexao_perdida" and not controle:conectado())
print("OK: vínculos com fila vazia, presença, reenvio seletivo, lista vazia e token revogado")
