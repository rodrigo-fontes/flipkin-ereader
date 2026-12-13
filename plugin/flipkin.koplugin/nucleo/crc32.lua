-- CRC-32 IEEE. Usa bit quando disponível e mantém compatibilidade com Lua puro.
local ok, bit = pcall(require, "bit")
local function xor_puro(a, b)
    local resultado, peso = 0, 1
    while a > 0 or b > 0 do
        if a % 2 ~= b % 2 then resultado = resultado + peso end
        a, b, peso = math.floor(a / 2), math.floor(b / 2), peso * 2
    end
    return resultado
end

local function xor(a, b)
    if not ok then return xor_puro(a, b) end
    return bit.bxor(a, b) % 4294967296
end

local tabela = {}
for indice = 0, 255 do
    local crc = indice
    for _ = 1, 8 do
        local impar = crc % 2 == 1
        crc = math.floor(crc / 2)
        if impar then crc = xor(crc, 3988292384) end
    end
    tabela[indice] = crc
end

return function(dados)
    local crc = 4294967295
    for i = 1, #dados do
        crc = xor(math.floor(crc / 256), tabela[xor(crc % 256, dados:byte(i))])
    end
    return string.format("%08x", xor(crc, 4294967295))
end
