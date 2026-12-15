local WidgetContainer = require("ui/widget/container/widgetcontainer")
local UIManager = require("ui/uimanager")
local ButtonDialog = require("ui/widget/buttondialog")
local InfoMessage = require("ui/widget/infomessage")
local DataStorage = require("datastorage")
local Fs = require("adaptadores/a_fs")
local UI = require("adaptadores/a_ui")
local Composicao = require("composicao")
local Reader = require("adaptadores/a_reader")
local Rede = require("adaptadores/a_rede")

local FlipKin = WidgetContainer:extend{ name = "flipkin" }
local widgets = { manager = UIManager, ButtonDialog = ButtonDialog, InfoMessage = InfoMessage }
local controle

local textos = {
    ainda_nao_apareceu = "Ainda não apareceu no app. Tente novamente.",
    aleatoriedade_insuficiente = "Não foi possível gerar o código.",
    falha_de_contrato = "Não foi possível confirmar o pareamento.",
    falha_na_troca = "Não foi possível falar com o FlipKin. Tente novamente.",
    servidor_indisponivel = "Servidor do FlipKin indisponível nesta instalação.",
    sem_wifi = "Sem conexão. Ative o Wi-Fi no KOReader e tente novamente.",
}

local function aleatorio()
    local fonte = io.open("/dev/urandom", "rb")
    if not fonte then return "" end
    local bytes = fonte:read(32)
    fonte:close()
    return bytes or ""
end

local function dependencias()
    local aviso = function(evento)
        require("logger").warn("FlipKin", evento)
    end
    local lfs = require("libs/libkoreader-lfs")
    local fs, erro = Fs.abrir(DataStorage:getDataDir() .. "/flipkin",
        lfs, require("ffi/util"), aviso)
    if not fs then return nil, erro end
    local network = require("ui/network/manager")
    local codec = require("rapidjson")
    local base = G_reader_settings:readSetting("flipkin_api_aparelho")
    local post, chave_livro, sha256
    if base then
        local ok, transport = pcall(function()
            return Rede.https(base, codec, require("ssl"), require("ssl.https"), require("ltn12"))
        end)
        local tem_sha, sha = pcall(require, "ffi/sha2")
        if ok and tem_sha and type(sha.hmac) == "function" then
            post, sha256 = transport, sha.sha256
            chave_livro = function(chave, segredo) return Rede.chave_livro(sha, chave, segredo) end
        end
    end
    return {
        fs = fs, codec = codec, aviso = aviso, nome = "Kindle",
        post = post, chave_livro = chave_livro, sha256 = sha256,
        presenca = function(conhecidos)
            return Reader.presenca(conhecidos, require("readhistory").hist, require("docsettings"), lfs.attributes)
        end,
        aleatorio = aleatorio, agora = os.time,
        mono = function() return require("ui/time").to_s(UIManager:getElapsedTimeSinceBoot()) end,
        conectado = function() return network:isConnected() end,
    }
end

function FlipKin:init()
    self.ui.menu:registerToMainMenu(self)
end

function FlipKin:mensagem(texto)
    widgets.manager:show(InfoMessage:new{ text = texto })
end

function FlipKin:obter_controle()
    if self.flipkin_deps then
        if not self.flipkin_controle then self.flipkin_controle = Composicao.abrir(self.flipkin_deps) end
        return self.flipkin_controle
    end
    if not controle then
        local deps = dependencias()
        if deps then controle = Composicao.abrir(deps) end
    end
    return controle
end

function FlipKin:mostrar_pareamento()
    local app = self:obter_controle()
    if not app or app.falhou then
        return self:mensagem("Os dados do FlipKin estão indisponíveis.")
    end
    if app.ctx.conta_pendente then
        return UI.perguntar_conta(widgets, #app.fila.visao.pendentes, function(aceito)
            local ok = app:evento(aceito and "conta_apagar_confirmado" or "conta_agora_nao")
            if not ok then return self:mensagem("Não foi possível salvar a decisão.") end
            UI.mostrar_status(widgets, app:conectado())
        end)
    end
    if app:conectado() then return UI.mostrar_status(widgets, true) end
    app.ultimo_aviso = nil
    local ok, erro = app:abrir_codigo()
    if not ok then return self:mensagem(textos[erro] or "Não foi possível salvar o pareamento.") end
    if app.estado == "BLOQUEADO" then return self:mensagem("Pareamento bloqueado. Tente mais tarde.") end
    if not app.ctx.codigo then return self:mensagem(textos[app.ultimo_aviso] or "Sem conexão") end
    UI.mostrar_codigo(widgets, app.ctx.codigo, function()
        if not app.deps.post then return self:mensagem("Servidor do FlipKin indisponível nesta instalação.") end
        app.ultimo_aviso = nil
        local sucesso, erro = app:evento("toque_ja_digitei", { sem_wifi = not app.deps.conectado() })
        if not sucesso then return self:mensagem(textos[erro] or "Não foi possível salvar o pareamento.") end
        if app.estado == "PAREADO" then return self:mostrar_pareamento() end
        if app.estado == "EXPIRADO" then
            return self:mensagem("O código expirou. Abra Parear aparelho para gerar outro.")
        end
        if app.estado == "BLOQUEADO" then return self:mensagem("Pareamento bloqueado. Tente mais tarde.") end
        self:mensagem(textos[app.ultimo_aviso] or "Sem conexão")
    end, function() app:evento("ler_sem_conectar") end)
end

function FlipKin:onCloseDocument()
    if not self.ui.document then return end
    local app = self:obter_controle()
    if not app then return end
    local registro, ficha = Reader.progresso(self.ui, app.deps.agora())
    if not registro then return end
    local id, erro = app:guardar_progresso(registro, ficha)
    if not id and app.deps.aviso then app.deps.aviso(erro) end
end

function FlipKin:addToMainMenu(itens)
    itens.flipkin = {
        text = "FlipKin",
        sorting_hint = "more_tools",
        sub_item_table = {
            { text = "Parear aparelho", callback = function() self:mostrar_pareamento() end },
            { text_func = function()
                local app = self:obter_controle()
                return app and app:conectado() and "Conectado" or "Sem conexão"
            end, callback = function()
                local app = self:obter_controle()
                UI.mostrar_status(widgets, app and app:conectado())
            end },
            { text = "Sincronizar", callback = function()
                local app = self:obter_controle()
                if app and app:conectado() and app.deps.sincronizar then
                    return app.deps.sincronizar(app)
                end
                if not app then return self:mensagem("Sem conexão") end
                local ok, erro = app:sincronizar()
                if ok then
                    if app.cota_proxima then return self:mensagem("Cota diária perto do limite.") end
                    local total = #app.fila.visao.pendentes
                    return self:mensagem(total == 0 and "Fila em dia."
                        or ("Registros ainda pendentes: %d."):format(total))
                end
                if erro == "cota_diaria" then
                    local espera = app:espera_cota()
                    if espera then
                        return self:mensagem(("Cota diária atingida. Tente de novo em %d min."):format(math.ceil(espera / 60)))
                    end
                end
                self:mensagem(textos[erro] or ({
                    servidor_indisponivel = "Servidor do FlipKin indisponível nesta instalação.",
                    conexao_perdida = "Conexão perdida. Pareie o aparelho novamente.",
                    vinculos_pendentes = "Não foi possível sincronizar a lista de livros. Tente novamente.",
                    ficha_pendente = "Ainda há livros sem ficha. Abra o EPUB novamente ou tente sincronizar mais tarde.",
                    cota_diaria = "Cota diária atingida. Os registros pendentes serão preservados.",
                    sem_conexao = "Sem conexão",
                })[erro] or "Envio interrompido. Tente sincronizar novamente.")
            end },
        },
    }
end

return FlipKin
