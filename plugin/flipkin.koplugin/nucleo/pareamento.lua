local alfabeto = "ACDEFGHJKMNPQRTUWXY23456789"
local M = { inicial = "NAO_PAREADO", t = {} }
local T = M.t

-- bytes deve vir do gerador do sistema. O chamador solicita mais se for preciso.
function M.codigo(bytes, tamanho)
    tamanho = tamanho or 8
    local codigo = {}
    local limite = math.floor(256 / #alfabeto) * #alfabeto
    for i = 1, #bytes do
        local valor = bytes:byte(i)
        if valor < limite then
            local indice = valor % #alfabeto + 1
            codigo[#codigo + 1] = alfabeto:sub(indice, indice)
            if #codigo == tamanho then return table.concat(codigo) end
        end
    end
end

-- Contrato api_aparelho.md 4.1 (D5): o código vem do servidor. Abrir o pareamento
-- pede `iniciar` (precisa de Wi-Fi); a resposta chega como `resposta_iniciar`.
local function abrir(_, ev)
    if ev.sem_wifi then return nil, nil, { { k = "aviso", id = "sem_wifi" } } end
    return nil, nil, { { k = "iniciar_pareamento" } }
end

local function iniciado(_, ev)
    if ev.erro then
        return nil, nil, { { k = "aviso", id = ev.erro == "muitas_requisicoes" and "muitas_requisicoes" or "falha_na_troca" } }
    end
    if type(ev.codigo) ~= "string" or ev.codigo == "" or type(ev.segredo_espera) ~= "string"
        or ev.segredo_espera == "" then
        return nil, nil, { { k = "aviso", id = "falha_de_contrato" } }
    end
    return "AGUARDANDO_CODIGO", { codigo = ev.codigo, segredo_espera = ev.segredo_espera,
        inicio = ev.agora, mono = ev.mono },
        { { k = "gravar_estado" }, { k = "mostra_codigo", codigo = ev.codigo } }
end

local function toque(ctx, ev)
    if ev.agora - ctx.inicio >= 600
        or (ctx.mono and ev.mono and ev.mono - ctx.mono >= 600) then
        return "EXPIRADO", { codigo = false, segredo_espera = false }, { { k = "gravar_estado" } }
    end
    if ev.sem_wifi then return "SEM_WIFI", nil, { { k = "aviso", id = "sem_wifi" } } end
    return "AGUARDANDO_CODIGO", nil, { { k = "trocar_codigo", segredo_espera = ctx.segredo_espera } }
end

local function resposta(ctx, ev)
    if ev.situacao == "aguardando" then
        return nil, nil, { { k = "aviso", id = "ainda_nao_apareceu" } }
    end
    if ev.situacao == "expirado" or ev.situacao == "usado" then
        return "EXPIRADO", { codigo = false, segredo_espera = false }, { { k = "gravar_estado" } }
    end
    if ev.situacao == "bloqueado" then
        return "BLOQUEADO", { codigo = false, segredo_espera = false,
            bloqueado_ate = (ev.agora or ctx.inicio) + (type(ev.retry_em_s) == "number" and ev.retry_em_s or 600) },
            { { k = "gravar_estado" } }
    end
    if ev.situacao ~= "pareado" or type(ev.token) ~= "string" or not ev.token:match("^fkd_.+")
        or type(ev.segredo_chave) ~= "string" or #ev.segredo_chave ~= 64 or not ev.segredo_chave:match("^%x+$")
        or type(ev.conta_ref) ~= "string" or ev.conta_ref == "" then
        return nil, nil, { { k = "aviso", id = "falha_de_contrato" } }
    end
    local outra_conta = ctx.dono_fila and ctx.dono_fila ~= ev.conta_ref
    local acoes = { { k = "gravar_credencial", token = ev.token, segredo_chave = ev.segredo_chave:lower(), conta_ref = ev.conta_ref } }
    if not ctx.dono_fila then acoes[#acoes + 1] = { k = "adotar_fila", conta_ref = ev.conta_ref } end
    acoes[#acoes + 1] = { k = "gravar_estado" }
    acoes[#acoes + 1] = outra_conta and { k = "pergunta_conta_diferente", n = ctx.total_fila }
        or { k = "aviso", id = "pareado" }
    return "PAREADO", { codigo = false, segredo_espera = false, conta_pendente = outra_conta or false,
        conta_ref = ev.conta_ref, dono_fila = ctx.dono_fila or ev.conta_ref }, acoes
end

T.NAO_PAREADO = {
    abrir_pareamento = abrir, resposta_iniciar = iniciado,
    ler_sem_conectar = function() end,
}
T.CONEXAO_PERDIDA = { abrir_pareamento = abrir, resposta_iniciar = iniciado }
T.EXPIRADO = { abrir_pareamento = abrir, resposta_iniciar = iniciado }
T.AGUARDANDO_CODIGO = { toque_ja_digitei = toque, resposta_troca = resposta }
T.SEM_WIFI = { toque_ja_digitei = toque }
T.BLOQUEADO = {
    abrir_pareamento = function(ctx, ev)
        if ctx.bloqueado_ate and ev.agora >= ctx.bloqueado_ate then return abrir(ctx, ev) end
    end,
    resposta_iniciar = iniciado,
}
T.PAREADO = {
    conta_apagar_confirmado = function(ctx)
        if ctx.conta_pendente then
            return nil, { conta_pendente = false, dono_fila = ctx.conta_ref }, {
                { k = "fila_descartar", conta_ref = ctx.conta_ref },
                { k = "gravar_estado" },
            }
        end
    end,
    conta_agora_nao = function(ctx)
        if ctx.conta_pendente then
            return "NAO_PAREADO", { conta_pendente = false, conta_ref = false }, {
                { k = "revogar_credencial" }, { k = "gravar_estado" },
            }
        end
    end,
    token_invalido = function()
        return "CONEXAO_PERDIDA", { conta_pendente = false, conta_ref = false }, {
            { k = "apagar_credencial" }, { k = "gravar_estado" },
            { k = "aviso", id = "conexao_perdida" },
        }
    end,
}

return M
