local M = {}

function M.montar_lote(visao, limite_reg, limite_bytes, ack, livros_bloqueados)
    local lote, bytes, vistos, bloqueados = {}, 0, {}, {}
    for _, registro in ipairs(visao.pendentes) do
        local livro = registro.chave_livro
        if not ack[registro.id] and not vistos[registro.id] and not livros_bloqueados[livro]
            and not bloqueados[livro] then
            if registro.tipo_conhecido == false then
                bloqueados[livro] = true
            else
                if #lote >= limite_reg or bytes + registro.bytes > limite_bytes then break end
                lote[#lote + 1] = registro
                bytes = bytes + registro.bytes
                vistos[registro.id] = true
            end
        end
    end
    return lote
end

function M.lote_id(aparelho_id, primeiro_seq)
    return aparelho_id .. "-b-" .. primeiro_seq
end

return M
