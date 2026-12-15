local M = {}
local limite = 25 * 60 * 60

local function segundos(valor)
    if type(valor) == "string" then
        if not valor:match("^%d+$") then return nil end
        valor = tonumber(valor)
    end
    if type(valor) == "number" and valor > 0 and valor <= limite and valor % 1 == 0 then
        return valor
    end
end

local function instante(valor)
    if type(valor) ~= "string" then return nil end
    local ano, mes, dia, hora, minuto, segundo =
        valor:match("^(%d%d%d%d)%-(%d%d)%-(%d%d)T(%d%d):(%d%d):(%d%d)Z$")
    if not ano then return nil end
    -- As duas datas estão em UTC. Usar o mesmo desvio sem horário de verão
    -- permite calcular a diferença com os.time no fuso local do aparelho.
    local ok, tempo = pcall(os.time, {
        year = tonumber(ano), month = tonumber(mes), day = tonumber(dia),
        hour = tonumber(hora), min = tonumber(minuto), sec = tonumber(segundo), isdst = false,
    })
    return ok and tempo or nil
end

function M.espera(resposta, cabecalho)
    local espera = segundos(resposta.retry_em_s)
    if espera then return espera end
    local cota = resposta.cota
    local agora = instante(resposta.hora_servidor)
    local reinicio = type(cota) == "table" and instante(cota.reinicia_em)
    return (agora and reinicio and segundos(reinicio - agora)) or segundos(cabecalho)
end

return M
