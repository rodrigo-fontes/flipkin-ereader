local M = {}

-- post recebe a rota (relativa a /functions/v1/aparelho/v1), o corpo, o token e o
-- aparelho. O transporte cuida de HTTPS, JSON, Authorization: Bearer e X-FK-Plugin.
-- Respostas sem envelope (api_aparelho.md 2): campos na raiz mais hora_servidor;
-- erro como { erro, mensagem }. Resposta sem JSON de objeto é falha de rede.

local function falha() return nil, "falha_na_troca" end

-- Pede o código ao servidor ao abrir o pareamento (4.1).
function M.iniciar(post, aparelho)
    local ok, status, resposta = pcall(post, "/pareamento/iniciar", {
        aparelho_id = aparelho.id,
        nome_aparelho = aparelho.nome,
    }, nil, aparelho)
    if not ok or type(resposta) ~= "table" then return falha() end
    if status ~= 200 then
        -- Limite de taxa é erro do servidor, não falha de rede.
        return { tipo = "resposta_iniciar", erro = type(resposta.erro) == "string" and resposta.erro or "falha" }
    end
    if type(resposta.codigo) ~= "string" or type(resposta.segredo_espera) ~= "string" then return falha() end
    return {
        tipo = "resposta_iniciar",
        codigo = resposta.codigo,
        segredo_espera = resposta.segredo_espera,
    }
end

-- Troca o pedido confirmado pelo token; o segredo_espera identifica o pedido (4.3).
function M.trocar(post, aparelho, segredo_espera)
    local ok, status, resposta = pcall(post, "/pareamento/trocar", {
        aparelho_id = aparelho.id,
        segredo_espera = segredo_espera,
    }, nil, aparelho)
    if not ok or status ~= 200 or type(resposta) ~= "table" or type(resposta.situacao) ~= "string" then
        return falha()
    end
    return {
        tipo = "resposta_troca",
        situacao = resposta.situacao,
        token = resposta.token,
        segredo_chave = resposta.segredo_chave,
        conta_ref = resposta.conta_ref,
        retry_em_s = resposta.retry_em_s,
    }
end

return M
