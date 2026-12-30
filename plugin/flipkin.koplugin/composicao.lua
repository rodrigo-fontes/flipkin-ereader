local arquivo = require("nucleo/arquivo")
local fichas = require("nucleo/fichas")
local cota = require("nucleo/cota")
local persistente = require("nucleo/fila_persistente")
local maquina = require("nucleo/maquina")
local pareamento = require("nucleo/pareamento")
local rede = require("adaptadores/a_rede")
local vinculos = require("nucleo/vinculos")

local M = {}
local Controle = {}
Controle.__index = Controle
local estado_nome, credencial_nome = "estado.json", "credencial.json"

function Controle:gravar(estado, ctx, reservado)
    local dados = {
        versao = 1, aparelho_id = self.aparelho.id, nome_aparelho = self.aparelho.nome,
        seq_reservado = reservado, pareamento = estado, bloqueado_ate = ctx.bloqueado_ate,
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
    end), aviso, true)
    if erro then return nil, erro end
    local id = estado and estado.aparelho_id
    local self = setmetatable({ deps = deps, estado = "NAO_PAREADO", ctx = {},
        reservado = estado and estado.seq_reservado }, Controle)
    local fila
    fila, erro = persistente.abrir({
        fs = deps.fs, codec = deps.codec, aviso = aviso,
        reservar = function(seq) return self:gravar(self.estado, self.ctx, seq) end,
    }, id, self.reservado)
    if not fila then return nil, erro end
    self.fila = fila
    local livros, falha = fichas.carregar(deps, aviso)
    if falha then aviso("livros_indisponiveis") end
    self.fichas = livros and livros.fichas or {}
    id = fila.visao.h.aparelho_id or pareamento.codigo(deps.aleatorio(), 10)
    if not id then return nil, "aleatoriedade_insuficiente" end
    fila.visao.h.aparelho_id = id
    self.aparelho = { id = id, nome = (estado and estado.nome_aparelho) or deps.nome }
    local ctx = self.ctx
    ctx.dono_fila = fila:dono()
    if estado and estado.aparelho_id == id then
        if estado.pareamento == "PAREADO" and credencial and credencial.token
            and type(estado.conta_ref) == "string" and estado.conta_ref ~= "" then
            self.estado, self.token, self.segredo_chave = "PAREADO", credencial.token, credencial.segredo_chave
            ctx.conta_ref = estado.conta_ref
            ctx.conta_pendente = estado.conta_pendente == true or ctx.dono_fila ~= ctx.conta_ref
        elseif credencial_corrompida or estado.pareamento == "PAREADO" or estado.pareamento == "CONEXAO_PERDIDA" then
            self.estado = "CONEXAO_PERDIDA"
        elseif estado.pareamento == "BLOQUEADO" and type(estado.bloqueado_ate) == "number" then
            self.estado, ctx.bloqueado_ate = estado.pareamento, estado.bloqueado_ate
        end
    end
    return self
end

function Controle:conectado()
    return not self.falhou and self.estado == "PAREADO" and self.token and not self.ctx.conta_pendente
end

function Controle:credencial(token, segredo_chave)
    local fs, codec = self.deps.fs, self.deps.codec
    local ok, erro = fs.gravar_atomico(credencial_nome, codec.encode({ v = 1, token = token or false, segredo_chave = segredo_chave }))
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
            self.cota_ate = nil
            token, segredo_chave = acao.token, acao.segredo_chave
            ok, erro = self:credencial(token, segredo_chave)
        elseif acao.k == "adotar_fila" then
            ok, erro = self.fila:adotar(acao.conta_ref)
        elseif acao.k == "fila_descartar" then
            ok, erro = fichas.limpar(deps)
            if ok then
                self.fichas = {}
                ok, erro = self.fila:descartar(acao.conta_ref)
            end
        elseif acao.k == "revogar_credencial" or acao.k == "apagar_credencial" then
            ok, erro = self:credencial(false)
            if ok and token and acao.k == "revogar_credencial" then
                pcall(deps.post, "/aparelho/desparear", {}, token, self.aparelho)
            end
            self.cota_ate = nil
            token, segredo_chave = nil, nil
        elseif acao.k == "gravar_estado" then
            ok, erro = self:gravar(estado, ctx, self.reservado)
        elseif acao.k == "trocar_codigo" then
            local resposta
            resposta, erro = rede.trocar_codigo(deps.post, self.aparelho, acao.segredo_espera)
            if not resposta then return nil, erro end
            self.estado, self.ctx = estado, ctx
            return self:evento("resposta_troca", resposta)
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
    if self.estado == "BLOQUEADO" and self.deps.agora() < self.ctx.bloqueado_ate then return true end
    if not self.deps.post then return nil, "servidor_indisponivel" end
    if not self.deps.conectado() then return nil, "sem_wifi" end
    -- O mesmo ID precisa sobreviver a uma reinicialização entre pedidos.
    local ok, erro = self:gravar(self.estado, self.ctx, self.reservado)
    if not ok then return nil, erro end
    local dados
    dados, erro = rede.iniciar(self.deps.post, self.aparelho)
    if not dados then return nil, erro end
    return self:evento("abrir_pareamento", dados)
end

function Controle:guardar_progresso(registro, ficha)
    if self.falhou then return nil, "reiniciar_plugin" end
    if self.ctx.conta_pendente then return nil, "conta_pendente" end
    local ok, erro, novas = fichas.guardar(self.deps, self.fichas, registro.chave_livro, ficha)
    if novas then self.fichas = novas end
    if not ok and self.deps.aviso then self.deps.aviso(erro) end
    return self.fila:acrescentar(registro)
end

local function lote_para_servidor(lote, chave_livro, segredo)
    if not chave_livro then return lote end
    local envio = { lote_id = lote.lote_id, registros = {} }
    for _, registro in ipairs(lote.registros) do
        local copia = {}
        for campo, valor in pairs(registro) do copia[campo] = valor end
        copia.chave_livro = chave_livro(registro.chave_livro, segredo)
        if not copia.chave_livro then return nil end
        envio.registros[#envio.registros + 1] = copia
    end
    return envio
end

function Controle:confirmar_fichas(lote, envio, confirmadas, bloqueados, prazo)
    local completas = true
    for i, registro in ipairs(lote.registros) do
        local parcial = registro.chave_livro
        if not confirmadas[parcial] and not bloqueados[parcial] then
            local ficha = self.fichas[parcial]
            if ficha then
                if self.deps.agora() >= prazo then return nil, "tempo_esgotado" end
                local corpo = {
                    chave_livro = envio.registros[i].chave_livro,
                    titulo = ficha.titulo, autor = ficha.autor, isbn = ficha.isbn, formato = "epub",
                }
                local ok, status, resposta = pcall(self.deps.post, "/livros/ficha", corpo, self.token, self.aparelho)
                if ok and status == 401 and type(resposta) == "table" and resposta.erro == "token_invalido" then
                    local limpo, erro = self:evento("token_invalido")
                    return nil, limpo and "conexao_perdida" or erro
                end
                if ok and status == 200 and type(resposta) == "table" and resposta.erro == nil
                    and type(resposta.ficha_id) == "string" and resposta.ficha_id ~= "" and type(resposta.na_estante) == "boolean" then
                    confirmadas[parcial] = true
                end
            end
            if not confirmadas[parcial] then
                bloqueados[parcial] = true
                completas = false
            end
        end
    end
    return completas
end

function Controle:espera_cota()
    if not self.cota_ate then return nil end
    local relogio = self.deps.mono or self.deps.agora
    local espera = self.cota_ate - relogio()
    if espera > 0 then return espera end
end

function Controle:guardar_cota(resposta, headers)
    local espera = cota.espera(resposta, headers and headers["retry-after"])
    local relogio = self.deps.mono or self.deps.agora
    if espera then self.cota_ate = relogio() + espera end
    return nil, "cota_diaria"
end

function Controle:sincronizar()
    local ok, falha = self:enviar_pendentes()
    local deps = self.deps
    if not self:conectado() or not deps.post or not deps.sha256 or not deps.conectado() then
        return ok, falha
    end
    local estados = {}
    if deps.presenca then
        local lido, encontrados = pcall(deps.presenca, self.fichas)
        if not lido then return nil, falha or "vinculos_pendentes" end
        estados = encontrados
    end
    local lista, erro = vinculos.montar(self.fichas, estados, self.aparelho.nome,
        self.segredo_chave, deps.chave_livro, deps.sha256, deps.agora())
    if not lista then return nil, falha or erro end
    local enviado
    enviado, erro = vinculos.enviar(deps, self.aparelho, self.token, lista)
    if erro == "token_invalido" then
        local limpo, motivo = self:evento("token_invalido")
        return nil, limpo and "conexao_perdida" or motivo
    end
    if not enviado then return nil, falha or erro end
    return ok, falha
end

function Controle:enviar_pendentes()
    self.cota_proxima = nil
    if not self:conectado() then return nil, "sem_conexao" end
    local deps = self.deps
    if not deps.post then return nil, "servidor_indisponivel" end
    if not deps.conectado() then return nil, "sem_wifi" end
    local bloqueados, limite, limite_bytes = {}, 100, 256 * 1024
    local confirmadas, ficha_pendente = {}, false
    local reduziu, prazo = false, deps.agora() + 120
    while deps.agora() < prazo do
        local lote, erro = self.fila:lote(limite, limite_bytes, bloqueados)
        if not lote then
            if erro then return nil, erro end
            local ok, falha = self.fila:compactar()
            if not ok then return nil, falha end
            if ficha_pendente then return nil, "ficha_pendente" end
            return true
        end
        if self:espera_cota() then return nil, "cota_diaria" end
        local envio = lote_para_servidor(lote, deps.chave_livro, self.segredo_chave)
        if not envio then return nil, "falha_de_contrato" end
        -- O limite vale para o envelope JSON completo, além dos registros.
        if #deps.codec.encode(envio) > limite_bytes then
            if #lote.registros == 1 then return nil, "lote_grande_demais" end
            limite = math.floor(#lote.registros / 2)
        else
            local completas, falha = self:confirmar_fichas(lote, envio, confirmadas, bloqueados, prazo)
            if completas == nil then return nil, falha end
            if not completas then
                ficha_pendente = true
            else
                local ok, status, resposta, headers = pcall(deps.post, "/lote", envio, self.token, self.aparelho)
                local detalhe = type(resposta) == "table" and resposta.erro
                if ok and status == 401 and detalhe == "token_invalido" then
                    local limpo, falha = self:evento("token_invalido")
                    if not limpo then return nil, falha end
                    return nil, "conexao_perdida"
                elseif ok and status == 429 and detalhe == "cota_diaria" then
                    return self:guardar_cota(resposta, headers)
                elseif ok and status == 413 and not reduziu and #lote.registros > 1 then
                    reduziu, limite = true, math.floor(#lote.registros / 2)
                elseif not ok or status ~= 200 then
                    return nil, "envio_interrompido"
                else
                    local dados = type(resposta) == "table" and resposta.erro == nil and resposta
                    if type(dados) ~= "table" or type(dados.resultados) ~= "table" then
                        return nil, "falha_de_contrato"
                    end
                    if type(dados.cota) == "table" and dados.cota.aviso == "cota_proxima" then
                        self.cota_proxima = true
                    end
                    local gravou, falha = self.fila:confirmar(lote, dados.resultados, bloqueados)
                    if not gravou then return nil, falha end
                    for _, resultado in ipairs(dados.resultados) do
                        if resultado.situacao == "retido" and (resultado.motivo == "cota_diaria" or resultado.motivo == "cota_cheia") then
                            local compactou, motivo = self.fila:compactar()
                            if not compactou then return nil, motivo end
                            return self:guardar_cota(dados, headers)
                        end
                    end
                end
            end
        end
    end
    return nil, "tempo_esgotado"
end

return M
