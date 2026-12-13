local M = {}

function M.abrir(pasta, lfs, ffi, aviso)
    local modo = lfs.attributes(pasta, "mode")
    if not modo then
        local ok = lfs.mkdir(pasta)
        if not ok and lfs.attributes(pasta, "mode") ~= "directory" then
            return nil, "pasta_indisponivel"
        end
    elseif modo ~= "directory" then
        return nil, "pasta_indisponivel"
    end

    local fs = {}
    local function sincronizar_pasta()
        if not ffi.fsyncDirectory(pasta) then aviso("fsync_pasta_falhou") end
    end

    function fs.ler(nome)
        local f, _, errno = io.open(pasta .. "/" .. nome, "rb")
        if not f then
            if errno == 2 then return nil end
            return nil, "leitura_falhou"
        end
        local dados = f:read("*a")
        f:close()
        if dados == nil then return nil, "leitura_falhou" end
        return dados
    end

    function fs.ler_linhas(nome, ler)
        local f, _, errno = io.open(pasta .. "/" .. nome, "rb")
        if not f then
            if errno == 2 then return nil end
            return nil, "leitura_falhou"
        end
        local ok, valor = pcall(ler, function()
            local linha, erro = f:read("*L")
            if erro then error("leitura_falhou") end
            return linha
        end)
        f:close()
        if not ok then return nil, "leitura_falhou" end
        return valor or false
    end

    local function gravar(nome, modo_abertura, dados)
        local f = io.open(pasta .. "/" .. nome, modo_abertura)
        if not f then return nil, "abertura_falhou" end
        local ok = f:write(dados) and f:flush() and ffi.fsyncOpenedFile(f, true)
        local fechou = f:close()
        if not ok or not fechou then return nil, "escrita_falhou" end
        return true
    end

    function fs.promover(de, para)
        if not os.rename(pasta .. "/" .. de, pasta .. "/" .. para) then
            return nil, "rename_falhou"
        end
        sincronizar_pasta()
        return true
    end

    function fs.remover(nome)
        local ok, _, errno = os.remove(pasta .. "/" .. nome)
        if not ok and errno ~= 2 then return nil, "remocao_falhou" end
        sincronizar_pasta()
        return true
    end

    function fs.gravar_atomico(nome, dados)
        local temporario = nome .. ".tmp"
        local ok, erro = gravar(temporario, "wb", dados)
        if not ok then return nil, erro end
        local existe, _, errno = lfs.attributes(pasta .. "/" .. nome, "mode")
        if existe then
            ok, erro = fs.promover(nome, nome .. ".bak")
            if not ok then return nil, erro end
        elseif errno ~= 2 then
            return nil, "leitura_falhou"
        end
        return fs.promover(temporario, nome)
    end

    function fs.quarentenar(nome)
        local dir = pasta .. "/quarentena"
        if not lfs.mkdir(dir) and lfs.attributes(dir, "mode") ~= "directory" then
            return nil, "quarentena_indisponivel"
        end
        for _, sufixo in ipairs({ ".tmp", ".bak", "" }) do
            local fonte = pasta .. "/" .. nome .. sufixo
            local existe, _, errno = lfs.attributes(fonte, "mode")
            if existe then
                for i = 3, 2, -1 do
                    local ok, _, falha = os.rename(dir .. "/" .. (i - 1), dir .. "/" .. i)
                    if not ok and falha ~= 2 then return nil, "quarentena_falhou" end
                end
                if not os.rename(fonte, dir .. "/1") then return nil, "quarentena_falhou" end
                if not ffi.fsyncDirectory(dir) then aviso("fsync_pasta_falhou") end
                sincronizar_pasta()
            elseif errno ~= 2 then
                return nil, "quarentena_falhou"
            end
        end
        return true
    end

    function fs.acrescentar(nome, dados)
        return gravar(nome, "ab", dados)
    end

    return fs
end

return M
