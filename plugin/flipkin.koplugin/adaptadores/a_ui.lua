local M = {}

function M.mostrar_codigo(ui, codigo, ja_digitei, ler_sem_conectar)
    local dialogo
    dialogo = ui.ButtonDialog:new{
        title = "Digite no app FlipKin: " .. codigo,
        buttons = {
            {{
                text = "Já digitei",
                callback = function()
                    ui.manager:close(dialogo)
                    ja_digitei()
                end,
            }},
            {{
                text = "Ler sem conectar",
                callback = function()
                    ui.manager:close(dialogo)
                    ler_sem_conectar()
                end,
            }},
        },
    }
    ui.manager:show(dialogo)
end

function M.mostrar_status(ui, conectado)
    ui.manager:show(ui.InfoMessage:new{
        text = conectado and "Conectado" or "Sem conexão",
    })
end

function M.perguntar_conta(ui, total, decidir)
    local dialogo
    local function concluir(aceito)
        ui.manager:close(dialogo)
        decidir(aceito)
    end
    dialogo = ui.ButtonDialog:new{
        title = ("Outra conta. Apagar %d registros pendentes para continuar?"):format(total),
        buttons = {
            {{ text = "Agora não", callback = function() concluir(false) end }},
            {{ text = "Apagar e continuar", callback = function() concluir(true) end }},
        },
    }
    ui.manager:show(dialogo)
end

return M
