local M = {}

-- Recupera a última versão confirmada antes de permitir novas escritas.
function M.carregar(fs, nome, ler, aviso)
    local existe = false
    for _, sufixo in ipairs({ "", ".bak", ".tmp" }) do
        local dados, erro = fs.ler(nome .. sufixo)
        if erro then return nil, erro end
        if dados then
            existe = true
            local valor = ler(dados)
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
    if existe then return nil, "arquivo_corrompido:" .. nome end
end

function M.objeto(codec, validar)
    return function(dados)
        local ok, objeto = pcall(codec.decode, dados)
        if ok and type(objeto) == "table" and validar(objeto) then return objeto end
    end
end

return M
