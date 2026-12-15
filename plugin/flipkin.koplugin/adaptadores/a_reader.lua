local M = {}

local function binario(hex)
    return (hex:gsub("%x%x", function(par) return string.char(tonumber(par, 16)) end))
end

-- chave_livro do contrato (api_aparelho.md 1.1): "k1:" e os 32 primeiros dígitos
-- hexadecimais do HMAC-SHA256 da impressão parcial (texto hexadecimal minúsculo)
-- com o segredo_chave da conta. hmac_hex(chave_binaria, mensagem) devolve hexadecimal.
function M.chave_livro(impressao, segredo_chave, hmac_hex)
    if type(impressao) ~= "string" or #impressao ~= 32 or not impressao:match("^%x+$") then return end
    if type(segredo_chave) ~= "string" or #segredo_chave ~= 64 or not segredo_chave:match("^%x+$") then return end
    if type(hmac_hex) ~= "function" then return end
    local saida = hmac_hex(binario(segredo_chave), impressao:lower())
    if type(saida) ~= "string" or #saida < 32 then return end
    return "k1:" .. saida:sub(1, 32):lower()
end

function M.progresso(ui, agora, segredo_chave, hmac_hex)
    local doc = ui.document
    if not doc or type(doc.file) ~= "string" or not doc.file:lower():match("%.epub$") then return end
    if not ui.doc_settings then return end
    local hash = ui.doc_settings:readSetting("partial_md5_checksum")
    local chave = M.chave_livro(hash, segredo_chave, hmac_hex)
    if not chave then return end
    local leitor = doc.info.has_pages and ui.paging or ui.rolling
    local posicao = leitor and leitor:getLastPercent()
    if type(posicao) ~= "number" or posicao ~= posicao or posicao < 0 or posicao > 1 then return end
    return {
        tipo = "progresso", chave_livro = chave,
        criado_em = os.date("!%Y-%m-%dT%H:%M:%SZ", agora),
        pos_bp = math.floor(posicao * 10000 + 0.5),
    }
end

return M
