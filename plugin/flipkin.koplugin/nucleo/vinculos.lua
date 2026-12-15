local M = {}

function M.montar(fichas, estados, nome, segredo, chave_livro, sha256, agora)
    local livros = {}
    local ultima_sync = os.date("!%Y-%m-%dT%H:%M:%SZ", agora)
    for parcial, ficha in pairs(fichas) do
        local chave = chave_livro(parcial, segredo)
        if not chave then return nil, "falha_de_contrato" end
        livros[#livros + 1] = {
            chave_livro = chave, titulo = ficha.titulo, autor = ficha.autor, isbn = ficha.isbn,
            formato = "epub", estado = estados[parcial] or "revalidar", ultima_sync = ultima_sync,
        }
        if #livros > 5000 then return nil, "vinculos_pendentes" end
    end
    table.sort(livros, function(a, b) return a.chave_livro < b.chave_livro end)
    local linhas = {}
    for i, livro in ipairs(livros) do
        linhas[i] = table.concat({ livro.chave_livro, livro.estado, livro.titulo,
            livro.autor or "", livro.isbn or "", livro.formato }, "|")
    end
    return {
        hash_vinculos = "sha256:" .. sha256(table.concat(linhas, "\n")),
        nome_aparelho = nome, livros = livros,
    }
end

local function pedir(post, rota, corpo, token, aparelho, metodo)
    local ok, status, resposta = pcall(post, rota, corpo, token, aparelho, metodo)
    if not ok or type(resposta) ~= "table" then return nil, "vinculos_pendentes" end
    if status == 401 and resposta.erro == "token_invalido" then return nil, "token_invalido" end
    if status ~= 200 or resposta.erro ~= nil then return nil, "vinculos_pendentes" end
    return resposta
end

function M.enviar(deps, aparelho, token, lista)
    local quantidade = #lista.livros
    local resumo = { hash_vinculos = lista.hash_vinculos, quantidade = quantidade }
    local resposta, erro = pedir(deps.post, "/vinculos/resumo", resumo, token, aparelho, "POST")
    if not resposta then return nil, erro end
    if resposta.lista == "igual" then return true end
    if resposta.lista ~= "mande" then return nil, "vinculos_pendentes" end
    lista.livros = deps.codec.array(lista.livros) -- inclusive [] ao esvaziar a lista
    if #deps.codec.encode(lista) > 1024 * 1024 then return nil, "vinculos_pendentes" end
    resposta, erro = pedir(deps.post, "/vinculos/lista", lista, token, aparelho, "PUT")
    if not resposta then return nil, erro end
    if resposta.gravados ~= quantidade then return nil, "vinculos_pendentes" end
    return true
end

return M
