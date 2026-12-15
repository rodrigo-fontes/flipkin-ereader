local arquivo = require("nucleo/arquivo")
local persistente = require("nucleo/fila_persistente")
local maquina = require("nucleo/maquina")
local pareamento = require("nucleo/pareamento")
local rede = require("adaptadores/a_rede")

local M = {}
local Controle = {}
Controle.__index = Controle
local estado_nome, credencial_nome = "estado.json", "credencial.json"

function Controle:gravar(estado, ctx, reservado)
    local dados = {
        versao = 1, aparelho_id = self.aparelho.id, nome_aparelho = self.aparelho.nome,
        seq_reservado = reservado, pareamento = estado, codigo = ctx.codigo or nil, segredo_espera = ctx.segredo_espera or nil,
        gerado_em = ctx.codigo and ctx.inicio or nil, bloqueado_ate = ctx.bloqueado_ate,
        conta_ref = ctx.conta_ref or nil, conta_pendente = ctx.conta_pendente == true,
    }
    local ok, erro = self.deps.fs.gravar_atomico(estado_nome, self.deps.codec.encode(dados))
    if ok then self.reservado = reservado end
    return ok, erro
end

function M.abrir(deps)
    local aviso = deps.aviso or function() end
    local estado, erro = arquivo.carregar(deps.fs, estado_nome, arquivo.objeto(deps.codec, function(d)
        return d.versao == 1 and type(d.aparelho_id) == "string" and d.aparelho_id ~= ""
            and (d.seq_reservado == nil or (type(d.seq_reservado) == "number"
                and d.seq_reservado >= 0 and d.seq_reservado < 2^53 and d.seq_reservado % 1 == 0))
    end), aviso, true)
    if erro then return nil, erro end
    local credencial, credencial_corrompida
    credencial, erro, credencial_corrompida = arquivo.carregar(deps.fs, credencial_nome, arquivo.objeto(deps.codec, function(d)
        return d.v == 1 and (d.token == false or (type(d.token) == "string" and d.token:match("^fkd_.+")))
            and (d.segredo_chave == nil or d.segredo_chave == false
                or (type(d.segredo_chave) == "string" and #d.segredo_chave == 64 and d.segredo_chave:match("^%x+$")))
    end), aviso, true)
    if erro then return nil, erro end
    local id = estado and estado.aparelho_id
    local segredo_chave = credencial and type(credencial.segredo_chave) == "string" and credencial.segredo_chave or nil
    local self = setmetatable({ deps = deps, estado = "NAO_PAREADO", ctx = {},
        reservado = estado and estado.seq_reservado,
        segredo_chave = segredo_chave }, Controle)
    local fila
    fila, erro = persistente.abrir({
        fs = deps.fs, codec = deps.codec, aviso = aviso,
        reservar = function(seq) return self:gravar(self.estado, self.ctx, seq) end,
    }, id, self.reservado)
    if not fila then return nil, erro end
    self.fila = fila
    id = fila.visao.h.aparelho_id or pareamento.codigo(deps.aleatorio(), 10)
    if not id then return nil, "aleatoriedade_insuficiente" end
    fila.visao.h.aparelho_id = id
    self.aparelho = { id = id, nome = (estado and estado.nome_aparelho) or deps.nome }
    local ctx = self.ctx
    ctx.dono_fila = fila:dono()
    if estado and estado.aparelho_id == id then
        if estado.pareamento == "PAREADO" and credencial and credencial.token and segredo_chave
            and type(estado.conta_ref) == "string" and estado.conta_ref ~= "" then
            self.estado, self.token = "PAREADO", credencial.token
            ctx.conta_ref = estado.conta_ref
            ctx.conta_pendente = estado.conta_pendente == true or ctx.dono_fila ~= ctx.conta_ref
        elseif credencial_corrompida or estado.pareamento == "PAREADO" or estado.pareamento == "CONEXAO_PERDIDA" then
            self.estado = "CONEXAO_PERDIDA"
        elseif estado.pareamento == "AGUARDANDO_CODIGO" and type(estado.codigo) == "string"
            and type(estado.segredo_espera) == "string" and estado.segredo_espera ~= ""
            and type(estado.gerado_em) == "number" and deps.agora() >= estado.gerado_em
            and deps.agora() - estado.gerado_em < 600 then
            self.estado, ctx.codigo, ctx.inicio = estado.pareamento, estado.codigo, estado.gerado_em
            ctx.segredo_espera = estado.segredo_espera
        elseif estado.pareamento == "BLOQUEADO" and type(estado.bloqueado_ate) == "number" then
            self.estado, ctx.bloqueado_ate = estado.pareamento, estado.bloqueado_ate
        end
    end
    return self
end

function Controle:conectado()
    return not self.falhou and self.estado == "PAREADO" and self.token and not self.ctx.conta_pendente
end

-- O segredo_chave pertence à conta e sobrevive à revogação do token (contrato 3);
-- só some ao desfazer o vínculo com a conta (revogar_credencial).
function Controle:credencial(token, segredo_chave)
    local fs, codec = self.deps.fs, self.deps.codec
    local ok, erro = fs.gravar_atomico(credencial_nome,
        codec.encode({ v = 1, token = token or false, segredo_chave = segredo_chave or false }))
    if not ok then return nil, erro end
    if not token then return fs.remover(credencial_nome .. ".bak") end
    return true
end

function Controle:evento(tipo, evento)
    if self.falhou then return nil, "reiniciar_plugin" end
    local deps = self.deps
    evento = evento or {}
    evento.tipo, evento.agora = tipo, deps.agora()
    if deps.mono then evento.mono = deps.mono() end
    self.ctx.total_fila = #self.fila.visao.pendentes
    local estado, ctx, acoes = maquina.passo(pareamento, self.estado, self.ctx, evento)
    local token, segredo_chave = self.token, self.segredo_chave
    for _, acao in ipairs(acoes) do
        local ok, erro = true
        if acao.k == "gravar_credencial" then
            token, segredo_chave = acao.token, acao.segredo_chave
            ok, erro = self:credencial(token, segredo_chave)
        elseif acao.k == "adotar_fila" then
            ok, erro = self.fila:adotar(acao.conta_ref)
        elseif acao.k == "fila_descartar" then
            ok, erro = self.fila:descartar(acao.conta_ref)
        elseif acao.k == "revogar_credencial" or acao.k == "apagar_credencial" then
            if acao.k == "revogar_credencial" then segredo_chave = nil end
            ok, erro = self:credencial(false, segredo_chave)
            if ok and token and acao.k == "revogar_credencial" then
                pcall(deps.post, "/aparelho/desparear", {}, token, self.aparelho)
            end
            token = nil
        elseif acao.k == "gravar_estado" then
            ok, erro = self:gravar(estado, ctx, self.reservado)
        elseif acao.k == "iniciar_pareamento" or acao.k == "trocar_codigo" then
            local resposta
            if acao.k == "iniciar_pareamento" then
                resposta, erro = rede.iniciar(deps.post, self.aparelho)
            else
                resposta, erro = rede.trocar(deps.post, self.aparelho, acao.segredo_espera)
            end
            if not resposta then return nil, erro end
            self.estado, self.ctx = estado, ctx
            return self:evento(resposta.tipo, resposta)
        elseif acao.k == "aviso" then
            self.ultimo_aviso = acao.id
        end
        if not ok then
            self.falhou = true
            return nil, erro
        end
    end
    self.estado, self.ctx, self.token, self.segredo_chave = estado, ctx, token, segredo_chave
    return true
end

function Controle:abrir_codigo()
    if self.ctx.codigo and self.deps.agora() - self.ctx.inicio < 600
        and (not self.ctx.mono or not self.deps.mono or self.deps.mono() - self.ctx.mono < 600) then
        return true
    end
    if self.ctx.codigo then
        local ok, erro = self:evento("toque_ja_digitei", { sem_wifi = true })
        if not ok then return nil, erro end
    end
    if not self.deps.post then return nil, "servidor_indisponivel" end
    return self:evento("abrir_pareamento", { sem_wifi = not self.deps.conectado() })
end

function Controle:guardar_progresso(registro)
    if self.falhou then return nil, "reiniciar_plugin" end
    if self.ctx.conta_pendente then return nil, "conta_pendente" end
    return self.fila:acrescentar(registro)
end

function Controle:enviar_pendentes()
    if not self:conectado() then return nil, "sem_conexao" end
    local deps = self.deps
    if not deps.post then return nil, "servidor_indisponivel" end
    if not deps.conectado() then return nil, "sem_wifi" end
    local bloqueados, limite, limite_bytes = {}, 100, 256 * 1024
    local reduziu, inicio = false, deps.agora()
    while deps.agora() - inicio < 120 do
        local lote, erro = self.fila:lote(limite, limite_bytes, bloqueados)
        if not lote then
            if erro then return nil, erro end
            return self.fila:compactar()
        end
        -- O limite vale para o corpo JSON completo, além dos registros.
        if #deps.codec.encode(lote) > limite_bytes then
            if #lote.registros == 1 then return nil, "lote_grande_demais" end
            limite = math.floor(#lote.registros / 2)
        else
            local ok, status, resposta = pcall(deps.post, "/lote", lote, self.token, self.aparelho)
            -- Contrato 2.2: erro é { erro, mensagem }; o aparelho decide pelo campo `erro`.
            local erro_api = type(resposta) == "table" and resposta.erro
            if ok and status == 401 and erro_api == "token_invalido" then
                local limpo, falha = self:evento("token_invalido")
                if not limpo then return nil, falha end
                return nil, "conexao_perdida"
            elseif ok and status == 413 and not reduziu and #lote.registros > 1 then
                reduziu, limite = true, math.floor(#lote.registros / 2)
            elseif ok and status == 429 and erro_api == "cota_diaria" then
                return nil, "cota_diaria"
            elseif not ok or status ~= 200 then
                return nil, "envio_interrompido"
            else
                if type(resposta) ~= "table" or resposta.erro ~= nil or type(resposta.resultados) ~= "table" then
                    return nil, "falha_de_contrato"
                end
                local gravou, falha = self.fila:confirmar(lote, resposta.resultados, bloqueados)
                if not gravou then return nil, falha end
                for _, resultado in ipairs(resposta.resultados) do
                    if resultado.situacao == "retido" and resultado.motivo == "cota_cheia" then
                        return nil, "cota_diaria"
                    end
                end
            end
        end
    end
    return nil, "tempo_esgotado"
end

return M
