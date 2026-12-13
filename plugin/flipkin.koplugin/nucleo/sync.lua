local M = { inicial = "OCIOSO", t = {} }

local function avaliar(origem)
    return function(ctx, ev)
        if ev.pareado and not ev.conta_pendente then
            return "AVALIANDO", { origem = origem }, { { k = "avaliar", origem = origem } }
        end
        if origem == "automatico" then return "OCIOSO" end
    end
end

local function fichas(ctx, ev, acoes)
    local total = ctx.fichas_pedidas or 0
    local limite = ctx.origem == "automatico" and 5 or 20
    if ev.proxima_ficha and total < limite and ev.prazo_s >= 30 then
        acoes[#acoes + 1] = { k = "pedir_ficha", chave_livro = ev.proxima_ficha }
        return "PEDINDO_FICHAS", { fichas_pedidas = total + 1 }, acoes
    end
    acoes[#acoes + 1] = { k = "enviar_lote" }
    return "ENVIANDO", nil, acoes
end

M.t.OCIOSO = {
    descanso_entrou = function(_, ev)
        if ev.em_s then return "ARMADO", nil, { { k = "alarme_armar", em_s = ev.em_s } } end
    end,
    toque_sincronizar = avaliar("manual"),
}
M.t.ARMADO = {
    despertou = function() return "OCIOSO", nil, { { k = "alarme_cancelar" } } end,
    alarme = avaliar("automatico"),
}
M.t.AVALIANDO = {
    avaliado = function(_, ev)
        if ev.permitido then
            return "CONECTANDO", { fichas_pedidas = 0 }, { { k = "abrir_sessao" } }
        end
        return "OCIOSO"
    end,
}
M.t.CONECTANDO = {
    wifi_ok = function(ctx, ev) return fichas(ctx, ev, {}) end,
    wifi_falhou = function() return "OCIOSO", nil, { { k = "fechar_sessao" } } end,
}
M.t.PEDINDO_FICHAS = {
    resposta_ficha = function(ctx, ev)
        return fichas(ctx, ev, { { k = "gravar_ficha", ficha = ev.ficha } })
    end,
    rede_falhou = function() return "ENVIANDO", nil, { { k = "enviar_lote" } } end,
}
M.t.ENVIANDO = {
    resposta_lote = function(_, ev)
        local acoes = { { k = "gravar_ack", resultados = ev.resultados } }
        if ev.tem_proximo then
            acoes[2] = { k = "enviar_lote" }
            return nil, nil, acoes
        end
        acoes[2] = { k = "compactar_fila" }
        acoes[3] = { k = "resumir_vinculos" }
        return "RESUMO_VINCULOS", nil, acoes
    end,
}
M.t.RESUMO_VINCULOS = {
    fim_resumo = function(ctx)
        if ctx.origem == "manual" then return "PUXANDO", nil, { { k = "consultar_progresso" } } end
        return "OCIOSO", nil, { { k = "fechar_sessao" }, { k = "dormir" } }
    end,
}
M.t.PUXANDO = {
    resposta_consulta = function(_, ev)
        return "OCIOSO", nil, { { k = "aplicar_progresso", dados = ev.dados }, { k = "fechar_sessao" } }
    end,
}
M.global = {
    token_invalido = function()
        return "OCIOSO", nil, { { k = "avisar_pareamento_token_invalido" }, { k = "fechar_sessao" } }
    end,
}

return M
