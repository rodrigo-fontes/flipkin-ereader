local M = {}

function M.progresso(ui, agora)
    local doc = ui.document
    if not doc or type(doc.file) ~= "string" or not doc.file:lower():match("%.epub$") then return end
    if not ui.doc_settings then return end
    local hash = ui.doc_settings:readSetting("partial_md5_checksum")
    if type(hash) ~= "string" or #hash ~= 32 or not hash:match("^%x+$") then return end
    local leitor = doc.info.has_pages and ui.paging or ui.rolling
    local posicao = leitor and leitor:getLastPercent()
    if type(posicao) ~= "number" or posicao ~= posicao or posicao < 0 or posicao > 1 then return end
    return {
        tipo = "progresso", chave_livro = "md5p:" .. hash:lower(),
        criado_em = os.date("!%Y-%m-%dT%H:%M:%SZ", agora),
        pos_bp = math.floor(posicao * 10000 + 0.5),
    }
end

return M
