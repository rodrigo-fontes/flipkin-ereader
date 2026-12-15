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

local function provar_lote_wing(chave, pos_bp, criado_em, id_wing, lote_wing)
    local disco, codec, reservado = {}, fakes.codec(), 119
    local fs = fakes.fs(disco)
    local deps = {
        fs = fs, codec = codec,
        reservar = function(seq)
            reservado = seq
            return true
        end,
    }
    local function abrir()
        return assert(persistente.abrir(deps, "K7MQ3TW4XA", reservado))
    end
    local fila = abrir()
    local a = assert(fila:acrescentar({
        tipo = "progresso", chave_livro = chave, criado_em = criado_em, pos_bp = pos_bp,
    }))
    local b = assert(fila:acrescentar(progresso("outro_livro")))
    local lote = assert(fila:lote(100, 256 * 1024, {}))
    assert(a == id_wing and lote.lote_id == lote_wing)

    -- Reabra sem a confirmação, como após uma queda entre o envio e a resposta.
    fila = abrir()
    local reenvio = assert(fila:lote(100, 256 * 1024, {}))
    assert(reenvio.lote_id == lote_wing and #reenvio.registros == 2)
    assert(reenvio.registros[1].id == a and reenvio.registros[2].id == b)
    assert(reenvio.registros[1].chave_livro == chave and reenvio.registros[1].pos_bp == pos_bp)
    assert(reenvio.registros[1].criado_em == criado_em)

    local estado, ack = disco["fila.jsonl"], disco["fila_ack.json"]
    for _, id_invalido in ipairs({ "outro-lote", a }) do
        local bloqueados = {}
        local ok, erro = fila:confirmar(reenvio, {
            { id = a, situacao = "confirmado" }, { id = id_invalido, situacao = "ja_aplicado" },
        }, bloqueados)
        assert(not ok and erro == "falha_de_contrato")
        assert(next(bloqueados) == nil and disco["fila.jsonl"] == estado and disco["fila_ack.json"] == ack)
    end

    local bloqueados = {}
    assert(fila:confirmar(reenvio, { { id = a, situacao = "confirmado" } }, bloqueados))
    assert(bloqueados.outro_livro)
    fila = abrir()
    local parcial = assert(fila:lote(100, 256 * 1024, {}))
    assert(#parcial.registros == 1 and parcial.registros[1].id == b)
    assert(fila:confirmar(parcial, { { id = b, situacao = "rejeitado", motivo = "livro_sem_ficha" } }, {}))
    fila = abrir()
    parcial = assert(fila:lote(100, 256 * 1024, {}))
    assert(#parcial.registros == 1 and parcial.registros[1].id == b)
    assert(fila:confirmar(parcial, { { id = b, situacao = "rejeitado", motivo = "desconhecido" } }, {}))
    fila = abrir()
    parcial = assert(fila:lote(100, 256 * 1024, {}))
    assert(#parcial.registros == 1 and parcial.registros[1].id == b)
    assert(fila:confirmar(parcial, { { id = b, situacao = "retido", motivo = "livro_sem_ficha" } }, {}))
    fila = abrir()
    parcial = assert(fila:lote(100, 256 * 1024, {}))
    assert(#parcial.registros == 1 and parcial.registros[1].id == b)
    assert(fila:confirmar(parcial, { { id = b, situacao = "retido", motivo = "cota_cheia" } }, {}))
    fila = abrir()
    parcial = assert(fila:lote(100, 256 * 1024, {}))
    assert(#parcial.registros == 1 and parcial.registros[1].id == b)
    assert(fila:confirmar(parcial, { { id = b, situacao = "rejeitado", motivo = "formato_invalido" } }, {}))
    fila = abrir()
    assert(fila:lote(100, 256 * 1024, {}) == nil)
    assert(fila:acrescentar(progresso("novo")) == "K7MQ3TW4XA-000170")
end

if arg[1] then
    provar_lote_wing(arg[1], assert(tonumber(arg[2])), assert(arg[3]), assert(arg[4]), assert(arg[5]))
else
    provar_lote_wing("k1:3f2a9c0b508b41aaab32f820d24685fa", 4231, "2026-12-12T14:20:00Z", "K7MQ3TW4XA-000120", "K7MQ3TW4XA-b-000120")
end
print("OK: reenvio com os IDs do Wing, resposta parcial, rejeição definitiva e validação dos IDs")
