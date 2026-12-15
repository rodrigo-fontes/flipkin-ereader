local M = {}

local function hex32(valor)
    return type(valor) == "string" and #valor == 64 and valor:match("^[0-9a-f]+$") ~= nil
end

function M.https(base, codec, ssl, https, ltn12)
    if type(base) ~= "string" or not base:match("^https://[%w.%-]+/functions/v1/aparelho/v1/?$")
        or type(ssl.checkhostname) ~= "function" then
        return nil
    end
    local ca = ssl.get_system_ca()
    if not ca then return nil end
    base = base:gsub("/$", "")
    return function(rota, corpo, token, _, metodo)
        local data = codec.encode(corpo)
        local headers = {
            ["Content-Type"] = "application/json",
            ["Content-Length"] = tostring(#data),
            ["X-FK-Plugin"] = "1.0.0",
            ["X-FK-Cliente"] = "koreader",
        }
        if token then headers.Authorization = "Bearer " .. token end
        local chunks, size = {}, 0
        local ok, status, response_headers = https.request {
            url = base .. rota, method = metodo or "POST", headers = headers,
            cafile = ca, verify = "peer", redirect = false,
            source = ltn12.source.string(data),
            sink = function(chunk)
                if chunk then
                    size = size + #chunk
                    if size > 1024 * 1024 then return nil, "resposta_grande_demais" end
                    chunks[#chunks + 1] = chunk
                end
                return 1
            end,
        }
        if not ok then return end
        local decoded, resposta = pcall(codec.decode, table.concat(chunks))
        return tonumber(status), decoded and resposta or nil, response_headers
    end
end

function M.chave_livro(sha, chave, segredo)
    local parcial = type(chave) == "string" and chave:match("^md5p:([0-9a-f]+)$")
    if not parcial or #parcial ~= 32 or not hex32(segredo) then return nil end
    local bytes = segredo:gsub("..", function(par) return string.char(tonumber(par, 16)) end)
    return "k1:" .. sha.hmac(sha.sha256, bytes, parcial):sub(1, 32)
end

local function post_json(post, rota, corpo)
    local ok, status, resposta = pcall(post, rota, corpo)
    if ok and status == 200 and type(resposta) == "table" and resposta.erro == nil then
        return resposta
    end
end



function M.iniciar(post, aparelho)
    local dados = post_json(post, "/pareamento/iniciar", {
        aparelho_id = aparelho.id,
        nome_aparelho = aparelho.nome,
    })
    if not dados or not hex32(dados.segredo_espera)
        or type(dados.codigo) ~= "string" or #dados.codigo ~= 8
        or not dados.codigo:match("^[ACDEFGHJKMNPQRTUWXY23456789]+$") then
        return nil, "falha_na_troca"
    end
    return dados
end

function M.trocar_codigo(post, aparelho, segredo_espera)
    local dados = post_json(post, "/pareamento/trocar", {
        aparelho_id = aparelho.id,
        segredo_espera = segredo_espera,
    })
    if not dados or (dados.situacao == "pareado" and not hex32(dados.segredo_chave)) then
        return nil, "falha_na_troca"
    end
    return dados
end

return M
