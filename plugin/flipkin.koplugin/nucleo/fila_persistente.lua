local arquivo = require("nucleo/arquivo")
local crc32 = require("nucleo/crc32")
local fila = require("nucleo/fila")

local M = {}
local Fila = { __index = {} }
local metodos = Fila.__index
local nome_fila, nome_ack = "fila.jsonl", "fila_ack.json"
local tipos = {
    progresso = true, sessao = true, nota = true, citacao = true,
    nota_editar = true, citacao_editar = true, apagado = true,
}
local confirmados = { aplicado = true, confirmado = true, ja_aplicado = true }
local rejeicoes = {
    formato_invalido = true, campo_grande_demais = true,
    tipo_desconhecido = true, alvo_inexistente = true, campo_desconhecido = true,
}

local function inteiro(valor)
    return type(valor) == "number" and valor >= 0 and valor < 2^53 and valor % 1 == 0
end

local function linha(json)
    return crc32(json) .. " " .. json .. "\n"
end

local function decodificar(codec, texto)
    local crc, json = texto:match("^(%x%x%x%x%x%x%x%x) (.+)$")
    if not crc or crc:lower() ~= crc32(json) then return end
    local objeto = arquivo.objeto(codec, function() return true end)(json)
    return objeto, json
end

local function ler_fila(codec, proxima)
    local cabecalho = proxima()
    if not cabecalho or cabecalho:sub(-1) ~= "\n" then return end
    local h = decodificar(codec, cabecalho:sub(1, -2))
    if not h or h.h ~= 1 or type(h.aparelho_id) ~= "string" or h.aparelho_id == ""
        or not inteiro(h.seq_max)
        or (h.conta_ref ~= nil and h.conta_ref ~= codec.null and type(h.conta_ref) ~= "string") then return end
    local visao = { h = h, pendentes = {}, invalidas = {}, bytes = #cabecalho }
    local anterior, numero = 0, 1
    for bruta in proxima do
        local completa = bruta:sub(-1) == "\n"
        local texto = completa and bruta:sub(1, -2) or bruta
        numero = numero + 1
        visao.bytes = visao.bytes + #bruta
        local registro, json = decodificar(codec, texto)
        local id = registro and registro.id
        local seq = type(id) == "string" and id:sub(1, #h.aparelho_id + 1) == h.aparelho_id .. "-"
            and tonumber(id:sub(#h.aparelho_id + 2))
        if completa and inteiro(seq) and seq > anterior
            and type(registro.chave_livro) == "string" and type(registro.tipo) == "string" then
            h.seq_max = math.max(h.seq_max, seq)
            anterior = seq
            visao.pendentes[#visao.pendentes + 1] = {
                id = id, seq = seq, chave_livro = registro.chave_livro, registro = registro,
                tipo_conhecido = tipos[registro.tipo] == true, bytes = #json, linha = bruta,
            }
        else
            visao.invalidas[#visao.invalidas + 1] = numero
        end
    end
    return visao
end

function M.abrir(deps, aparelho_id, seq_reservado)
    local fs, codec = deps.fs, deps.codec
    local aviso = deps.aviso or function() end
    local visao, erro = arquivo.carregar(fs, nome_fila, function(proxima)
        return ler_fila(codec, proxima)
    end, aviso, false, true)
    if erro then return nil, erro end
    if not visao then
        visao = { h = { h = 1, aparelho_id = aparelho_id, seq_max = 0 }, pendentes = {},
            invalidas = {}, bytes = 0 }
    end
    local ack
    ack, erro = arquivo.carregar(fs, nome_ack, arquivo.objeto(codec, function(obj)
        if obj.versao ~= 1 or type(obj.ids) ~= "table" then return false end
        for id, marcado in pairs(obj.ids) do
            if type(id) ~= "string" or marcado ~= true then return false end
        end
        return true
    end), aviso)
    if erro then return nil, erro end
    local maior = visao.h.seq_max
    local base = seq_reservado and math.max(maior, seq_reservado) or maior + (maior > 0 and 50 or 0)
    local self = setmetatable({
        visao = visao, ack = ack and ack.ids or {}, fs = fs, codec = codec,
        reservar = deps.reservar, aviso = aviso, seq = base, reservado = base,
    }, Fila)
    for _, numero in ipairs(visao.invalidas) do aviso("fila_linha_invalida", numero) end
    if next(self.ack) then
        local ok
        ok, erro = self:compactar()
        if not ok then return nil, erro end
    end
    return self
end

function metodos:dono()
    local conta = self.visao.h.conta_ref
    if conta ~= self.codec.null then return conta end
end

function metodos:reescrever(pendentes, conta)
    local h = self.visao.h
    local novo = {
        h = 1, aparelho_id = h.aparelho_id, seq_max = math.max(h.seq_max, self.reservado),
        conta_ref = conta or self.codec.null,
    }
    local linhas = { linha(self.codec.encode(novo)) }
    for _, item in ipairs(pendentes) do linhas[#linhas + 1] = item.linha end
    local dados = table.concat(linhas)
    local ok, erro = self.fs.gravar_atomico(nome_fila, dados)
    if not ok then return nil, erro end
    self.visao = { h = novo, pendentes = pendentes, invalidas = {}, bytes = #dados }
    return true
end

function metodos:adotar(conta)
    if self.falhou then return nil, "recarregar_fila" end
    if self:dono() and self:dono() ~= conta then return nil, "conta_diferente" end
    return self:reescrever(self.visao.pendentes, conta)
end

function metodos:descartar(conta)
    if self.falhou then return nil, "recarregar_fila" end
    local ok, erro = self:reescrever({}, conta)
    if not ok then return nil, erro end
    return self.fs.remover(nome_fila .. ".bak")
end

function metodos:acrescentar(registro)
    if self.falhou then return nil, "recarregar_fila" end
    if type(registro.chave_livro) ~= "string" or not tipos[registro.tipo] then
        return nil, "registro_invalido"
    end
    local h = self.visao.h
    if not h.aparelho_id then return nil, "aparelho_indefinido" end
    local seq = self.seq + 1
    local novo = {}
    for chave, valor in pairs(registro) do novo[chave] = valor end
    novo.id = h.aparelho_id .. "-" .. string.format("%06d", seq)
    local json = self.codec.encode(novo)
    local texto = linha(json)
    if #texto > 4096 then return nil, "registro_grande" end
    if self.visao.bytes == 0 or #self.visao.invalidas > 0 then
        local ok, erro = self:reescrever(self.visao.pendentes, self:dono())
        if not ok then return nil, erro end
    end
    if #self.visao.pendentes >= 5000 or self.visao.bytes + #texto > 4 * 1024 * 1024 then
        return nil, "fila_cheia"
    end
    if seq > self.reservado then
        local ok, erro = self.reservar(seq + 49, h.aparelho_id)
        if not ok then return nil, erro end
        self.reservado = seq + 49
    end
    self.seq = seq
    local ok, erro = self.fs.acrescentar(nome_fila, texto)
    if not ok then
        -- A linha pode ter chegado ao disco antes de uma falha de flush/fsync.
        self.falhou = true
        return nil, erro
    end
    self.visao.bytes = self.visao.bytes + #texto
    self.visao.h.seq_max = math.max(self.visao.h.seq_max, seq)
    local pendentes = self.visao.pendentes
    pendentes[#pendentes + 1] = {
        id = novo.id, seq = seq, registro = novo, chave_livro = novo.chave_livro,
        bytes = #json, linha = texto,
    }
    return novo.id
end

function metodos:lote(limite_reg, limite_bytes, bloqueados)
    if self.falhou then return nil, "recarregar_fila" end
    local itens = fila.montar_lote(self.visao, limite_reg, limite_bytes, self.ack, bloqueados)
    if #itens == 0 then return nil end
    local registros = {}
    for i, item in ipairs(itens) do registros[i] = item.registro end
    return { lote_id = fila.lote_id(self.visao.h.aparelho_id, string.format("%06d", itens[1].seq)),
        registros = registros }
end

function metodos:confirmar(lote, resultados, bloqueados)
    local enviados, ack, retidos = {}, {}, {}
    for id in pairs(self.ack) do ack[id] = true end
    for _, registro in ipairs(lote.registros) do enviados[registro.id] = registro.chave_livro end
    for _, resultado in ipairs(resultados) do
        if type(resultado) ~= "table" or type(resultado.id) ~= "string"
            or type(resultado.situacao) ~= "string"
            or (resultado.motivo ~= nil and type(resultado.motivo) ~= "string") then
            return nil, "falha_de_contrato"
        end
        local livro = enviados[resultado.id]
        -- Um ID alheio ou repetido invalida a resposta antes de gravar qualquer ACK.
        if not livro then return nil, "falha_de_contrato" end
        if resultado.motivo ~= "livro_sem_ficha" and (confirmados[resultado.situacao]
            or (resultado.situacao == "rejeitado" and rejeicoes[resultado.motivo])) then
            ack[resultado.id] = true
        else
            retidos[livro] = true
        end
        enviados[resultado.id] = nil
    end
    for _, livro in pairs(enviados) do retidos[livro] = true end
    local ok, erro = self.fs.gravar_atomico(nome_ack, self.codec.encode({ versao = 1, ids = ack }))
    if not ok then return nil, erro end
    self.ack = ack
    for livro in pairs(retidos) do bloqueados[livro] = true end
    return true
end

function metodos:compactar()
    if self.falhou then return nil, "recarregar_fila" end
    if not next(self.ack) then return true end
    local pendentes = {}
    for _, item in ipairs(self.visao.pendentes) do
        if not self.ack[item.id] then pendentes[#pendentes + 1] = item end
    end
    local ok, erro = self:reescrever(pendentes, self:dono())
    if not ok then return nil, erro end
    -- Uma recuperação pela cópia anterior não pode ressuscitar registros confirmados.
    ok, erro = self:reescrever(pendentes, self:dono())
    if not ok then return nil, erro end
    ok, erro = self.fs.gravar_atomico(nome_ack, self.codec.encode({ versao = 1, ids = {} }))
    if not ok then return nil, erro end
    self.ack = {}
    return true
end

return M
