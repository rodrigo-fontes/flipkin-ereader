local M = {}

-- post recebe a rota e o corpo. O transporte é responsável por HTTPS e JSON.
function M.trocar_codigo(post, aparelho, codigo, gerado_em)
    local ok, status, resposta = pcall(post, "/pareamento/trocar", {
        codigo = codigo,
        aparelho_id = aparelho.id,
        nome_aparelho = aparelho.nome,
        gerado_em = gerado_em,
    }, nil, aparelho)
    if not ok or status ~= 200 or type(resposta) ~= "table" or resposta.ok ~= true
        or type(resposta.dados) ~= "table" then
        return nil, "falha_na_troca"
    end
    local dados = resposta.dados
    return {
        tipo = "resposta_troca",
        situacao = dados.situacao,
        token = dados.token,
        conta_ref = dados.conta_ref,
        bloqueado_ate = dados.bloqueado_ate,
    }
end

return M
