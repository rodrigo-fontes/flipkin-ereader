local function transicao(estado, acao)
    return function()
        return estado, nil, acao and { { k = acao } } or {}
    end
end

return {
    inicial = "DESLIGADA",
    t = {
        DESLIGADA = { abrir = transicao("LIGANDO", "wifi_conectar") },
        LIGANDO = {
            wifi_ok = transicao("CONECTADA"),
            wifi_falhou = transicao("ENCERRANDO", "wifi_restaurar"),
        },
        CONECTADA = { fechar = transicao("ENCERRANDO", "wifi_restaurar") },
        ENCERRANDO = { wifi_restaurado = transicao("DESLIGADA") },
    },
}
