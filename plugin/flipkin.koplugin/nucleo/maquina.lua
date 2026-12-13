local M = {}

function M.passo(def, estado, contexto, evento)
    local transicoes = def.t[estado] or {}
    local transicao = transicoes[evento.tipo]
    local novo, patch, acoes
    if transicao then
        novo, patch, acoes = transicao(contexto, evento)
    elseif def.global and def.global[evento.tipo] then
        novo, patch, acoes = def.global[evento.tipo](estado, contexto, evento)
    else
        return estado, contexto, {
            { k = "log", ev = "evento_ignorado", kv = { e = estado, t = evento.tipo } },
        }
    end
    local atualizado = {}
    for campo, valor in pairs(contexto) do atualizado[campo] = valor end
    for campo, valor in pairs(patch or {}) do atualizado[campo] = valor end
    return novo or estado, atualizado, acoes or {}
end

return M
