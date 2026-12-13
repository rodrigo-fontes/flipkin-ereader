local M = {}

-- Recupera a última versão confirmada antes de permitir novas escritas.
function M.carregar(fs, nome, ler, aviso, recuperar_vazio, ler_linhas)
    local existe = false
    for _, sufixo in ipairs({ "", ".bak", ".tmp" }) do
        local dados, erro
        if ler_linhas then
            dados, erro = fs.ler_linhas(nome .. sufixo, ler)
        else
            dados, erro = fs.ler(nome .. sufixo)
        end
        if erro then return nil, erro end
        if dados ~= nil then
            existe = true
            local valor
            if ler_linhas then
                valor = dados
            else
                valor = ler(dados)
            end
            if valor == false then valor = nil end
            if valor then
                if sufixo ~= "" then
                    local ok, falha = fs.promover(nome .. sufixo, nome)
                    if not ok then return nil, falha end
                    aviso("arquivo_recuperado", nome)
                end
                return valor
            end
        end
    end
    if existe then
        if recuperar_vazio and fs.quarentenar then
            local ok, erro = fs.quarentenar(nome)
            if not ok then return nil, erro end
            aviso("arquivo_corrompido", nome)
            return nil, nil, true
        end
        return nil, "arquivo_corrompido:" .. nome
    end
end

function M.objeto(codec, validar)
    return function(dados)
        local ok, objeto = pcall(codec.decode, dados)
        if ok and type(objeto) == "table" and validar(objeto) then return objeto end
    end
end

return M
