local M = {}

-- Serialização determinística para as provas de disco. Não executa texto lido.
function M.codec()
    local objetos, total = {}, 0
    local function copiar(obj)
        if type(obj) ~= "table" then return obj end
        local copia = {}
        for k, v in pairs(obj) do copia[k] = copiar(v) end
        return copia
    end
    return {
        encode = function(obj)
            total = total + 1
            local chave = tostring(total)
            objetos[chave] = copiar(obj)
            return chave
        end,
        decode = function(chave) return copiar(objetos[chave]) end,
    }
end

function M.fs(disco, falhar)
    local passo = 0
    local function barreira()
        passo = passo + 1
        if passo == falhar then error("queda simulada") end
    end
    local fs = {
        ler = function(nome)
            assert(not nome:match("^fila%.jsonl"), "a fila deve ser lida em linhas")
            return disco[nome]
        end,
        ler_linhas = function(nome, ler)
            local dados = disco[nome]
            if not dados then return nil end
            local inicio = 1
            return ler(function()
                if inicio > #dados then return nil end
                local fim = dados:find("\n", inicio, true) or #dados
                local linha = dados:sub(inicio, fim)
                inicio = fim + 1
                return linha
            end) or false
        end,
        promover = function(de, para)
            disco[para], disco[de] = disco[de], nil
            barreira()
            return true
        end,
        remover = function(nome) disco[nome] = nil; barreira(); return true end,
        acrescentar = function(nome, linha)
            disco[nome] = disco[nome] .. linha
            barreira()
            return true
        end,
    }
    function fs.gravar_atomico(nome, dados)
        disco[nome .. ".tmp"] = dados
        barreira()
        if disco[nome] then fs.promover(nome, nome .. ".bak") end
        return fs.promover(nome .. ".tmp", nome)
    end
    return fs
end

return M
