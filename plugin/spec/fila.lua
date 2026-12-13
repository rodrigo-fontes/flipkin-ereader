package.path = "flipkin.koplugin/?.lua;?.lua;" .. package.path
local fakes = require("spec/fakes")
local persistente = require("nucleo/fila_persistente")
assert(require("nucleo/crc32")("123456789") == "cbf43926")

local function progresso(livro)
    return { tipo = "progresso", chave_livro = livro, pos_bp = 100 }
end

for queda = 1, 16 do
    local disco, codec, reservado = {}, fakes.codec()
    local function abrir(fs, aviso)
        return assert(persistente.abrir({
            fs = fs, codec = codec, aviso = aviso,
            reservar = function(seq)
                reservado = seq
                return true
            end,
        }, "OASIS", reservado))
    end
    local fs = fakes.fs(disco)
    local fila = abrir(fs)
    local a = assert(fila:acrescentar(progresso("a")))
    local b = assert(fila:acrescentar(progresso("b")))
    local servidor = { [a] = true }
    local em_envio = abrir(fakes.fs(disco, queda))
    local lote = assert(em_envio:lote(2, 100, {}))
    local ok, erro = pcall(function()
        assert(em_envio:confirmar(lote, {
            { id = a, situacao = "aplicado" },
            { id = b, situacao = "retido" },
        }, {}))
        assert(em_envio:compactar())
    end)
    assert(ok or erro:find("queda simulada", 1, true))
    local recuperada = abrir(fs)
    local outra_carga = abrir(fs)
    local restou = assert(recuperada:lote(2, 100, {}))
    assert(restou.lote_id == outra_carga:lote(2, 100, {}).lote_id)
    assert(restou.registros[#restou.registros].id == b)
    if #restou.registros == 2 then assert(servidor[restou.registros[1].id]) end
    local novo = assert(recuperada:acrescentar(progresso("a")))
    assert(novo ~= a and novo ~= b and novo == "OASIS-000051")

    disco["fila.jsonl"] = disco["fila.jsonl"] .. "linha sem newline"
    local invalidas = 0
    recuperada = abrir(fs, function(evento)
        if evento == "fila_linha_invalida" then invalidas = invalidas + 1 end
    end)
    assert(invalidas == 1)
    assert(recuperada:acrescentar(progresso("c")))
    assert(#abrir(fs).visao.invalidas == 0)
end

print("OK: CRC32, reserva, FIFO, ACK, compactação e recuperação em 16 pontos")
