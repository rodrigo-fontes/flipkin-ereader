local arquivo = require("nucleo/arquivo")

local M = {}
local nome = "livros.json"
local limite_bytes = 1024 * 1024

function M.carregar(deps, aviso)
    return arquivo.carregar(deps.fs, nome, arquivo.objeto(deps.codec, function(d)
        if d.v ~= 1 or type(d.fichas) ~= "table" then return false end
        for chave, ficha in pairs(d.fichas) do
            if type(chave) ~= "string" or type(ficha) ~= "table" or type(ficha.titulo) ~= "string"
                or (ficha.autor ~= nil and type(ficha.autor) ~= "string")
                or (ficha.isbn ~= nil and type(ficha.isbn) ~= "string") then return false end
        end
        return true
    end), aviso, true)
end

local function gravar(deps, dados)
    local json = deps.codec.encode({ v = 1, fichas = dados })
    if #json > limite_bytes then return nil, "livros_grande_demais" end
    return deps.fs.gravar_atomico(nome, json)
end

function M.guardar(deps, atuais, chave, ficha)
    if not ficha then return true end
    local anterior = atuais[chave]
    if anterior and anterior.titulo == ficha.titulo and anterior.autor == ficha.autor
        and anterior.isbn == ficha.isbn then return true end
    local proximas = {}
    for parcial, existente in pairs(atuais) do proximas[parcial] = existente end
    proximas[chave] = ficha
    local ok, erro = gravar(deps, proximas)
    if not ok then return nil, erro end
    return true, nil, proximas
end

function M.limpar(deps)
    local ok, erro = gravar(deps, {})
    if not ok then return nil, erro end
    return deps.fs.remover(nome .. ".bak")
end

return M
