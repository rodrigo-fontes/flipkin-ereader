local M = {}

local function texto(valor, limite)
    if type(valor) ~= "string" then return nil end
    valor = valor:gsub("[%z\1-\31\127<>]", " "):gsub("%s+", " "):match("^%s*(.-)%s*$")
    local n = 0
    for inicio in valor:gmatch("()[^\128-\191]") do
        n = n + 1
        if n > limite then return valor:sub(1, inicio - 1) end
    end
    if valor ~= "" then return valor end
end

local function isbn13(digitos)
    local soma = 0
    for i = 1, 12 do
        soma = soma + tonumber(digitos:sub(i, i)) * (i % 2 == 0 and 3 or 1)
    end
    return digitos:sub(1, 12) .. ((10 - soma % 10) % 10)
end

local function isbn(identificadores)
    if type(identificadores) ~= "string" then return nil end
    for linha in identificadores:gmatch("[^\r\n]+") do
        local valor = linha:lower():match("^%s*urn:isbn:(.+)$") or linha:lower():match("^%s*isbn:(.+)$")
        if valor then
            valor = valor:gsub("[%s%-]", "")
            if #valor == 13 and valor:match("^97[89]%d+$") and isbn13(valor) == valor then return valor end
            if #valor == 10 and valor:match("^%d+[%dx]$") then
                local soma = 0
                for i = 1, 10 do
                    local digito = valor:sub(i, i)
                    soma = soma + (tonumber(digito) or 10) * (11 - i)
                end
                if soma % 11 == 0 then return isbn13("978" .. valor:sub(1, 9)) end
            end
        end
    end
end

local function metadados(settings)
    -- doc_props contém a metadata original. A cópia de exibição do KOReader
    -- pode acrescentar o nome do arquivo como título ou personalizações.
    local props = settings:readSetting("doc_props")
    if type(props) ~= "table" then return nil end
    local titulo = texto(props.title, 280)
    if not titulo then return nil end
    local autor = type(props.authors) == "string" and props.authors:gsub("[\r\n]+", ", ") or nil
    return { titulo = titulo, autor = texto(autor, 200), isbn = isbn(props.identifiers) }
end

-- Consulta apenas a presença dos livros já conhecidos. Os caminhos ficam
-- no histórico do KOReader, sem entrar nos metadados do plugin.
function M.presenca(conhecidos, historico, settings, atributos)
    local estados = {}
    for _, item in ipairs(historico) do
        local caminho = item.file
        if type(caminho) == "string" and caminho:lower():match("%.epub$") then
            local sidecar = settings:findSidecarFile(caminho)
            if sidecar then
                local props = settings.openSettingsFile(sidecar)
                local marca = props:readSetting("partial_md5_checksum")
                local parcial = type(marca) == "string" and "md5p:" .. marca:lower()
                if parcial and conhecidos[parcial] and estados[parcial] ~= "no_aparelho" then
                    local modo, _, errno = atributos(caminho, "mode")
                    if modo == "file" then
                        estados[parcial] = "no_aparelho"
                    elseif errno == 2 then
                        estados[parcial] = "sem_arquivo"
                    end
                end
            end
        end
    end
    return estados
end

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
    }, metadados(ui.doc_settings)
end

return M
